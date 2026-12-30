package httpapi

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/ZhangShenao/harness9/v2/internal/agentengine"
	"github.com/ZhangShenao/harness9/v2/internal/agentevent"
	"github.com/ZhangShenao/harness9/v2/internal/runs"
)

type runnerFunc func(ctx context.Context, req agentengine.Request, emit agentengine.EmitFunc) error

func (f runnerFunc) Run(ctx context.Context, req agentengine.Request, emit agentengine.EmitFunc) error {
	return f(ctx, req, emit)
}

type sseFrame struct {
	ID   string
	Type string
	Data agentevent.Event
}

// readSSEFrames 读取完整 SSE 响应直到服务端关闭连接。
func readSSEFrames(t *testing.T, resp *http.Response) []sseFrame {
	t.Helper()
	defer resp.Body.Close()
	if ct := resp.Header.Get("Content-Type"); !strings.HasPrefix(ct, "text/event-stream") {
		t.Fatalf("Content-Type = %q, want text/event-stream", ct)
	}
	scanner := bufio.NewScanner(resp.Body)
	scanner.Buffer(make([]byte, 64*1024), 4*1024*1024)

	var frames []sseFrame
	var current sseFrame
	var dataLines []string
	reset := func() {
		current = sseFrame{}
		dataLines = nil
	}
	flush := func() {
		if current.Type == "" && len(dataLines) == 0 {
			reset()
			return
		}
		raw := strings.Join(dataLines, "\n")
		if raw != "" {
			if err := json.Unmarshal([]byte(raw), &current.Data); err != nil {
				t.Fatalf("SSE data 不是合法 AgentEvent: %v (%s)", err, raw)
			}
		}
		frames = append(frames, current)
		reset()
	}
	for scanner.Scan() {
		line := scanner.Text()
		if line == "" {
			flush()
			continue
		}
		if strings.HasPrefix(line, ":") {
			continue
		}
		field, value, _ := strings.Cut(line, ":")
		value = strings.TrimPrefix(value, " ")
		switch field {
		case "id":
			current.ID = value
		case "event":
			current.Type = value
		case "data":
			dataLines = append(dataLines, value)
		}
	}
	if err := scanner.Err(); err != nil {
		t.Fatalf("读取 SSE 失败: %v", err)
	}
	return frames
}

type testServer struct {
	http    *httptest.Server
	manager *runs.Manager
	client  *http.Client
}

func newTestServer(t *testing.T, runner runs.Runner, cfg Config) *testServer {
	t.Helper()
	manager := runs.NewManager(runner, runs.Config{MaxRetainedRuns: 20})
	cfg.Manager = manager
	if cfg.Version == "" {
		cfg.Version = "test"
	}
	api, err := New(cfg)
	if err != nil {
		t.Fatalf("New: %v", err)
	}
	ts := httptest.NewServer(api.Handler())
	t.Cleanup(ts.Close)
	return &testServer{
		http:    ts,
		manager: manager,
		client:  &http.Client{Timeout: 5 * time.Second},
	}
}

func (ts *testServer) createRun(t *testing.T, body string) createRunResponse {
	t.Helper()
	resp, err := ts.client.Post(ts.http.URL+"/runs", "application/json", strings.NewReader(body))
	if err != nil {
		t.Fatalf("POST /runs: %v", err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusAccepted {
		raw, _ := io.ReadAll(resp.Body)
		t.Fatalf("POST /runs 状态 = %d, body=%s", resp.StatusCode, raw)
	}
	var out createRunResponse
	if err := json.NewDecoder(resp.Body).Decode(&out); err != nil {
		t.Fatalf("解析创建响应: %v", err)
	}
	if out.RunID == "" {
		t.Fatal("响应缺少 run_id")
	}
	return out
}

func TestCreateAndSubscribeLifecycle(t *testing.T) {
	runner := runnerFunc(func(_ context.Context, req agentengine.Request, emit agentengine.EmitFunc) error {
		emit(agentevent.Event{Type: agentevent.TaskStarted, Data: agentevent.TaskStartedData{Prompt: req.Prompt, Model: "test"}})
		emit(agentevent.Event{Type: agentevent.TextDelta, Data: agentevent.TextDeltaData{Text: "你", Kind: agentevent.TextKindContent}})
		emit(agentevent.Event{Type: agentevent.TextDelta, Data: agentevent.TextDeltaData{Text: "好", Kind: agentevent.TextKindContent}})
		emit(agentevent.Event{Type: agentevent.RunCompleted, Data: agentevent.RunCompletedData{Turns: 1, Output: "你好"}})
		return nil
	})
	ts := newTestServer(t, runner, Config{Model: "test", WorkDir: "/tmp"})
	created := ts.createRun(t, `{"prompt":"hi"}`)
	if created.EventsURL != "/runs/"+created.RunID+"/events" {
		t.Errorf("events_url = %q", created.EventsURL)
	}

	resp, err := ts.client.Get(ts.http.URL + created.EventsURL)
	if err != nil {
		t.Fatalf("GET events: %v", err)
	}
	frames := readSSEFrames(t, resp)
	if len(frames) != 4 {
		t.Fatalf("SSE 帧数量 = %d, want 4: %+v", len(frames), frames)
	}
	wantTypes := []string{"task.started", "text.delta", "text.delta", "run.completed"}
	for i, frame := range frames {
		if frame.Type != wantTypes[i] {
			t.Errorf("frame[%d].event = %s, want %s", i, frame.Type, wantTypes[i])
		}
		if frame.ID != fmt.Sprintf("%d", i+1) || frame.Data.SeqID != uint64(i+1) {
			t.Errorf("frame[%d] id/seq 错误: id=%s seq=%d", i, frame.ID, frame.Data.SeqID)
		}
		if frame.Type != string(frame.Data.Type) {
			t.Errorf("SSE event 名与 data.type 不一致: %s / %s", frame.Type, frame.Data.Type)
		}
	}
	// 验证 text.delta 的 data 载荷可以还原。
	var delta agentevent.TextDeltaData
	raw, _ := json.Marshal(frames[1].Data.Data)
	if err := json.Unmarshal(raw, &delta); err != nil || delta.Text != "你" {
		t.Fatalf("text.delta 载荷错误: %+v err=%v", delta, err)
	}

	// 查询任务状态。
	resp, err = ts.client.Get(ts.http.URL + "/runs/" + created.RunID)
	if err != nil {
		t.Fatalf("GET run: %v", err)
	}
	defer resp.Body.Close()
	var snap runs.Snapshot
	if err := json.NewDecoder(resp.Body).Decode(&snap); err != nil {
		t.Fatalf("解析 run 快照: %v", err)
	}
	if snap.Status != runs.StatusCompleted || snap.LastSeqID != 4 {
		t.Fatalf("run 快照错误：%+v", snap)
	}
	if snap.Model != "test" {
		t.Errorf("未显式传 model 时快照应记录服务端模型，got %q", snap.Model)
	}
}

func TestResumeFromLastEventIDAndQuery(t *testing.T) {
	runner := runnerFunc(func(_ context.Context, _ agentengine.Request, emit agentengine.EmitFunc) error {
		for i := 0; i < 4; i++ {
			emit(agentevent.Event{Type: agentevent.TextDelta, Data: agentevent.TextDeltaData{Text: "x"}})
		}
		emit(agentevent.Event{Type: agentevent.RunCompleted})
		return nil
	})
	ts := newTestServer(t, runner, Config{})
	created := ts.createRun(t, `{"prompt":"hi"}`)

	// 先完整订阅一次，确保 run 已结束。
	resp, err := ts.client.Get(ts.http.URL + created.EventsURL)
	if err != nil {
		t.Fatalf("GET events: %v", err)
	}
	if got := len(readSSEFrames(t, resp)); got != 5 {
		t.Fatalf("首次订阅帧数 = %d, want 5", got)
	}

	// Header 断点续传：只要 seq 4、5。
	req, _ := http.NewRequest(http.MethodGet, ts.http.URL+created.EventsURL, nil)
	req.Header.Set("Last-Event-ID", "3")
	resp, err = ts.client.Do(req)
	if err != nil {
		t.Fatalf("GET events with Last-Event-ID: %v", err)
	}
	frames := readSSEFrames(t, resp)
	if len(frames) != 2 || frames[0].Data.SeqID != 4 || frames[1].Data.SeqID != 5 {
		t.Fatalf("Header 续传错误：%+v", frames)
	}

	// Query 断点续传：只要 seq 4、5。
	resp, err = ts.client.Get(ts.http.URL + created.EventsURL + "?last_event_id=3")
	if err != nil {
		t.Fatalf("GET events with query: %v", err)
	}
	if frames = readSSEFrames(t, resp); len(frames) != 2 || frames[0].Data.SeqID != 4 {
		t.Fatalf("Query 续传错误：%+v", frames)
	}

	// Header 与 query 同时存在时取较大值。
	req, _ = http.NewRequest(http.MethodGet, ts.http.URL+created.EventsURL+"?last_event_id=1", nil)
	req.Header.Set("Last-Event-ID", "4")
	resp, err = ts.client.Do(req)
	if err != nil {
		t.Fatalf("GET events mixed: %v", err)
	}
	if frames = readSSEFrames(t, resp); len(frames) != 1 || frames[0].Data.SeqID != 5 {
		t.Fatalf("混合游标续传错误：%+v", frames)
	}
}

func TestCancelRun(t *testing.T) {
	started := make(chan struct{})
	var once sync.Once
	runner := runnerFunc(func(ctx context.Context, _ agentengine.Request, emit agentengine.EmitFunc) error {
		emit(agentevent.Event{Type: agentevent.TaskStarted})
		once.Do(func() { close(started) })
		<-ctx.Done()
		emit(agentevent.Event{Type: agentevent.RunCancelled, Data: agentevent.RunCancelledData{Reason: "cancel"}})
		return ctx.Err()
	})
	ts := newTestServer(t, runner, Config{})
	created := ts.createRun(t, `{"prompt":"long task"}`)
	select {
	case <-started:
	case <-time.After(2 * time.Second):
		t.Fatal("等待任务启动超时")
	}

	resp, err := ts.client.Post(ts.http.URL+"/runs/"+created.RunID+"/cancel", "application/json", nil)
	if err != nil {
		t.Fatalf("POST cancel: %v", err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusAccepted {
		t.Fatalf("取消状态 = %d, want 202", resp.StatusCode)
	}
	var snap runs.Snapshot
	if err := json.NewDecoder(resp.Body).Decode(&snap); err != nil {
		t.Fatalf("解析取消响应: %v", err)
	}
	if !snap.CancelRequested {
		t.Error("取消响应未标记 cancel_requested")
	}

	resp, err = ts.client.Get(ts.http.URL + created.EventsURL)
	if err != nil {
		t.Fatalf("GET events: %v", err)
	}
	frames := readSSEFrames(t, resp)
	if len(frames) < 2 {
		t.Fatalf("取消后事件不足：%+v", frames)
	}
	last := frames[len(frames)-1]
	if last.Type != string(agentevent.RunCancelled) {
		t.Fatalf("最后事件 = %s, want run.cancelled", last.Type)
	}

	// 幂等取消：已结束返回 200。
	resp, err = ts.client.Post(ts.http.URL+"/runs/"+created.RunID+"/cancel", "application/json", nil)
	if err != nil {
		t.Fatalf("POST cancel again: %v", err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("重复取消状态 = %d, want 200", resp.StatusCode)
	}
}

func TestValidationAndNotFound(t *testing.T) {
	ts := newTestServer(t, runnerFunc(func(context.Context, agentengine.Request, agentengine.EmitFunc) error {
		return nil
	}), Config{})

	cases := []struct {
		name string
		body string
		code int
	}{
		{"empty prompt", `{"prompt":"   "}`, http.StatusBadRequest},
		{"bad json", `{`, http.StatusBadRequest},
		{"bad role", `{"prompt":"hi","history":[{"role":"system","content":"x"}]}`, http.StatusBadRequest},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			resp, err := ts.client.Post(ts.http.URL+"/runs", "application/json", strings.NewReader(tc.body))
			if err != nil {
				t.Fatalf("POST: %v", err)
			}
			defer resp.Body.Close()
			if resp.StatusCode != tc.code {
				raw, _ := io.ReadAll(resp.Body)
				t.Fatalf("状态 = %d, want %d, body=%s", resp.StatusCode, tc.code, raw)
			}
		})
	}

	// 创建接口必须与取消接口一样拒绝非 JSON 简单请求。
	resp, err := ts.client.Post(ts.http.URL+"/runs", "text/plain", strings.NewReader(`{"prompt":"hi"}`))
	if err != nil {
		t.Fatalf("POST non-json: %v", err)
	}
	resp.Body.Close()
	if resp.StatusCode != http.StatusUnsupportedMediaType {
		t.Errorf("非 JSON 创建状态 = %d, want 415", resp.StatusCode)
	}

	for _, path := range []string{
		"/runs/missing/events",
		"/runs/missing",
	} {
		resp, err := ts.client.Get(ts.http.URL + path)
		if err != nil {
			t.Fatalf("GET %s: %v", path, err)
		}
		resp.Body.Close()
		if resp.StatusCode != http.StatusNotFound {
			t.Errorf("GET %s 状态 = %d, want 404", path, resp.StatusCode)
		}
	}

	resp, err = ts.client.Post(ts.http.URL+"/runs/missing/cancel", "application/json", nil)
	if err != nil {
		t.Fatalf("POST cancel: %v", err)
	}
	resp.Body.Close()
	if resp.StatusCode != http.StatusNotFound {
		t.Errorf("取消不存在 run 状态 = %d, want 404", resp.StatusCode)
	}

	resp, err = ts.client.Post(ts.http.URL+"/runs/missing/cancel", "text/plain", strings.NewReader(""))
	if err != nil {
		t.Fatalf("POST cancel with text/plain: %v", err)
	}
	resp.Body.Close()
	if resp.StatusCode != http.StatusUnsupportedMediaType {
		t.Errorf("非 JSON 取消状态 = %d, want 415", resp.StatusCode)
	}
}

func TestInvalidLastEventID(t *testing.T) {
	ts := newTestServer(t, runnerFunc(func(context.Context, agentengine.Request, agentengine.EmitFunc) error {
		return nil
	}), Config{})
	created := ts.createRun(t, `{"prompt":"hi"}`)
	req, _ := http.NewRequest(http.MethodGet, ts.http.URL+created.EventsURL, nil)
	req.Header.Set("Last-Event-ID", "abc")
	resp, err := ts.client.Do(req)
	if err != nil {
		t.Fatalf("GET: %v", err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusBadRequest {
		t.Fatalf("状态 = %d, want 400", resp.StatusCode)
	}
}

func TestCORS(t *testing.T) {
	ts := newTestServer(t, runnerFunc(func(context.Context, agentengine.Request, agentengine.EmitFunc) error {
		return nil
	}), Config{})

	req, _ := http.NewRequest(http.MethodOptions, ts.http.URL+"/runs", nil)
	req.Header.Set("Origin", "http://localhost:5173")
	req.Header.Set("Access-Control-Request-Method", "POST")
	resp, err := ts.client.Do(req)
	if err != nil {
		t.Fatalf("预检请求: %v", err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusNoContent {
		t.Fatalf("预检状态 = %d, want 204", resp.StatusCode)
	}
	if got := resp.Header.Get("Access-Control-Allow-Origin"); got != "http://localhost:5173" {
		t.Errorf("Allow-Origin = %q", got)
	}

	req, _ = http.NewRequest(http.MethodOptions, ts.http.URL+"/runs", nil)
	req.Header.Set("Origin", "http://evil.example")
	resp, err = ts.client.Do(req)
	if err != nil {
		t.Fatalf("非法预检: %v", err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusForbidden {
		t.Fatalf("非法 Origin 状态 = %d, want 403", resp.StatusCode)
	}

	req, _ = http.NewRequest(http.MethodPost, ts.http.URL+"/runs", strings.NewReader(`{"prompt":"hi"}`))
	req.Header.Set("Origin", "http://evil.example")
	req.Header.Set("Content-Type", "application/json")
	resp, err = ts.client.Do(req)
	if err != nil {
		t.Fatalf("非法 Origin POST: %v", err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusForbidden {
		t.Fatalf("非法 Origin POST 状态 = %d, want 403", resp.StatusCode)
	}
}

func TestInfoAndHealth(t *testing.T) {
	ts := newTestServer(t, runnerFunc(func(context.Context, agentengine.Request, agentengine.EmitFunc) error {
		return nil
	}), Config{Version: "v9", Model: "m", WorkDir: "/w", Provider: "openai"})

	resp, err := ts.client.Get(ts.http.URL + "/api/info")
	if err != nil {
		t.Fatalf("GET info: %v", err)
	}
	defer resp.Body.Close()
	var info map[string]any
	if err := json.NewDecoder(resp.Body).Decode(&info); err != nil {
		t.Fatalf("解析 info: %v", err)
	}
	if info["model"] != "m" || info["version"] != "v9" {
		t.Errorf("info 错误：%+v", info)
	}
	types, ok := info["event_types"].([]any)
	if !ok || len(types) != 9 {
		t.Errorf("event_types 数量错误：%+v", info["event_types"])
	}

	resp, err = ts.client.Get(ts.http.URL + "/healthz")
	if err != nil {
		t.Fatalf("GET healthz: %v", err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("healthz 状态 = %d", resp.StatusCode)
	}
}

func TestStaticSPAFallback(t *testing.T) {
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "index.html"), []byte("<!doctype html><title>app</title>"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Join(dir, "assets"), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "assets", "app.js"), []byte("console.log('ok')"), 0o600); err != nil {
		t.Fatal(err)
	}
	ts := newTestServer(t, runnerFunc(func(context.Context, agentengine.Request, agentengine.EmitFunc) error {
		return nil
	}), Config{StaticDir: dir})

	for _, path := range []string{"/", "/chat/123"} {
		resp, err := ts.client.Get(ts.http.URL + path)
		if err != nil {
			t.Fatalf("GET %s: %v", path, err)
		}
		body, _ := io.ReadAll(resp.Body)
		resp.Body.Close()
		if resp.StatusCode != http.StatusOK || !bytes.Contains(body, []byte("<!doctype html>")) {
			t.Errorf("GET %s 未回退到 index.html: %d %s", path, resp.StatusCode, body)
		}
	}

	resp, err := ts.client.Get(ts.http.URL + "/assets/app.js")
	if err != nil {
		t.Fatalf("GET asset: %v", err)
	}
	body, _ := io.ReadAll(resp.Body)
	resp.Body.Close()
	if !bytes.Contains(body, []byte("console.log")) {
		t.Errorf("静态资源内容错误: %s", body)
	}
}
