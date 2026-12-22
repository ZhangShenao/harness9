// gemini_test.go - Gemini Provider 单元测试与本地 HTTP 线协议测试。
// 覆盖环境变量解析、默认 Base URL / 模型、请求体映射（systemInstruction / tools /
// functionResponse）、并行函数调用、thinking 增量、token 用量与错误状态。
// 全部使用 httptest.NewServer，不需要真实 API Key。
package provider

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/tidwall/gjson"

	"github.com/ZhangShenao/harness9/v2/internal/schema"
)

func TestNewGeminiProvider(t *testing.T) {
	tests := []struct {
		name            string
		env             map[string]string
		model           string
		opts            []GeminiOption
		wantErrContains string
		wantModel       string
		wantBaseURL     string
		wantThoughts    bool
		wantBudget      int
	}{
		{
			name:            "缺少 GEMINI_API_KEY 报错",
			env:             map[string]string{},
			wantErrContains: "GEMINI_API_KEY",
		},
		{
			name:            "仅 Key 为空白也报错",
			env:             map[string]string{"GEMINI_API_KEY": "   "},
			wantErrContains: "GEMINI_API_KEY",
		},
		{
			name:        "仅配置 Key 时使用默认端点与显式模型",
			env:         map[string]string{"GEMINI_API_KEY": "gm-test"},
			model:       "gemini-2.5-pro",
			wantModel:   "gemini-2.5-pro",
			wantBaseURL: DefaultGeminiBaseURL,
		},
		{
			name:        "空模型名回退到 DefaultGeminiModel",
			env:         map[string]string{"GEMINI_API_KEY": "gm-test"},
			model:       "",
			wantModel:   DefaultGeminiModel,
			wantBaseURL: DefaultGeminiBaseURL,
		},
		{
			name: "自定义 GEMINI_BASE_URL 覆盖默认值并去掉尾部斜杠",
			env: map[string]string{
				"GEMINI_API_KEY":  "gm-test",
				"GEMINI_BASE_URL": "https://proxy.example.com/v1beta/",
			},
			model:       "gemini-2.5-flash",
			wantModel:   "gemini-2.5-flash",
			wantBaseURL: "https://proxy.example.com/v1beta",
		},
		{
			name:         "WithGeminiThinking 打开 includeThoughts 并设置预算",
			env:          map[string]string{"GEMINI_API_KEY": "gm-test"},
			model:        "gemini-2.5-flash",
			opts:         []GeminiOption{WithGeminiThinking(2048)},
			wantModel:    "gemini-2.5-flash",
			wantBaseURL:  DefaultGeminiBaseURL,
			wantThoughts: true,
			wantBudget:   2048,
		},
		{
			name:         "负预算归零但仍启用 thinking",
			env:          map[string]string{"GEMINI_API_KEY": "gm-test"},
			opts:         []GeminiOption{WithGeminiThinking(-1)},
			wantModel:    DefaultGeminiModel,
			wantBaseURL:  DefaultGeminiBaseURL,
			wantThoughts: true,
			wantBudget:   0,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			clearProviderEnv(t)
			for k, v := range tt.env {
				t.Setenv(k, v)
			}

			p, err := NewGeminiProvider(tt.model, tt.opts...)
			if tt.wantErrContains != "" {
				if err == nil || !strings.Contains(err.Error(), tt.wantErrContains) {
					t.Fatalf("期望报错包含 %q，实际 %v", tt.wantErrContains, err)
				}
				return
			}
			if err != nil {
				t.Fatalf("NewGeminiProvider 意外报错: %v", err)
			}
			if p.model != tt.wantModel {
				t.Errorf("model = %q, 期望 %q", p.model, tt.wantModel)
			}
			if p.baseURL != tt.wantBaseURL {
				t.Errorf("baseURL = %q, 期望 %q", p.baseURL, tt.wantBaseURL)
			}
			if p.includeThoughts != tt.wantThoughts || p.thinkingBudget != tt.wantBudget {
				t.Errorf("thinking = (%v, %d), 期望 (%v, %d)",
					p.includeThoughts, p.thinkingBudget, tt.wantThoughts, tt.wantBudget)
			}
		})
	}
}

func TestNewFromEnvGemini(t *testing.T) {
	tests := []struct {
		name            string
		env             map[string]string
		wantErrContains string
	}{
		{
			name: "显式 LLM_PROVIDER=gemini 且 Key 就绪",
			env: map[string]string{
				"LLM_PROVIDER":   "gemini",
				"GEMINI_API_KEY": "gm-test",
			},
		},
		{
			name: "LLM_PROVIDER 大小写不敏感",
			env: map[string]string{
				"LLM_PROVIDER":   " Gemini ",
				"GEMINI_API_KEY": "gm-test",
			},
		},
		{
			name:            "显式 LLM_PROVIDER=gemini 但缺少 Key",
			env:             map[string]string{"LLM_PROVIDER": "gemini"},
			wantErrContains: "GEMINI_API_KEY",
		},
		{
			name: "自动探测：仅有 GEMINI_API_KEY 时走 Gemini",
			env:  map[string]string{"GEMINI_API_KEY": "gm-test"},
		},
		{
			name: "自动探测：OPENAI 与 Gemini Key 并存时保持 OPENAI_* 优先",
			env: map[string]string{
				"GEMINI_API_KEY": "gm-test",
				"OPENAI_API_KEY": "sk-openai-test",
			},
			wantErrContains: "OPENAI_BASE_URL",
		},
		{
			name: "自动探测：OrcaRouter 与 Gemini Key 并存时要求显式 LLM_PROVIDER",
			env: map[string]string{
				"ORCAROUTER_API_KEY": "sk-orca-test",
				"GEMINI_API_KEY":     "gm-test",
			},
			wantErrContains: "LLM_PROVIDER",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			clearProviderEnv(t)
			for k, v := range tt.env {
				t.Setenv(k, v)
			}

			p, err := NewFromEnv("")
			if tt.wantErrContains != "" {
				if err == nil || !strings.Contains(err.Error(), tt.wantErrContains) {
					t.Fatalf("期望报错包含 %q，实际 %v", tt.wantErrContains, err)
				}
				return
			}
			if err != nil {
				t.Fatalf("NewFromEnv 意外报错: %v", err)
			}
			gp, ok := p.(*GeminiProvider)
			if !ok {
				t.Fatalf("返回类型 %T 不是 *GeminiProvider", p)
			}
			if gp.model != DefaultGeminiModel || gp.includeThoughts {
				t.Errorf("unexpected gemini config: model=%q thinking=%v", gp.model, gp.includeThoughts)
			}
			if gp.apiKey != "gm-test" {
				t.Errorf("apiKey = %q, 期望 gm-test", gp.apiKey)
			}
		})
	}
}

func TestDefaultModelFromEnvGemini(t *testing.T) {
	tests := []struct {
		name string
		env  map[string]string
		want string
	}{
		{"无环境变量时保持 openai/gpt-4o-mini", map[string]string{}, "openai/gpt-4o-mini"},
		{"显式 LLM_PROVIDER=gemini 返回 DefaultGeminiModel", map[string]string{"LLM_PROVIDER": "gemini"}, DefaultGeminiModel},
		{"仅配置 GEMINI_API_KEY 返回 DefaultGeminiModel", map[string]string{"GEMINI_API_KEY": "gm-test"}, DefaultGeminiModel},
		{"OPENAI 与 Gemini Key 并存时保持 openai/gpt-4o-mini", map[string]string{
			"OPENAI_API_KEY": "sk-openai-test",
			"GEMINI_API_KEY": "gm-test",
		}, "openai/gpt-4o-mini"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			clearProviderEnv(t)
			for k, v := range tt.env {
				t.Setenv(k, v)
			}
			if got := DefaultModelFromEnv(); got != tt.want {
				t.Errorf("DefaultModelFromEnv() = %q, 期望 %q", got, tt.want)
			}
		})
	}
}

// TestGeminiGenerateWireProtocol 校验阻塞式请求的 URL、认证头、请求体映射与响应解析：
// systemInstruction、functionDeclarations、历史 functionCall/functionResponse（按函数名关联）、
// 并行函数调用与含 thoughts 的 token 用量。
func TestGeminiGenerateWireProtocol(t *testing.T) {
	clearProviderEnv(t)

	var gotPath, gotKey, gotMethod string
	var gotBody map[string]any

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotMethod = r.Method
		gotPath = r.URL.Path
		gotKey = r.Header.Get("x-goog-api-key")
		raw, _ := io.ReadAll(r.Body)
		_ = json.Unmarshal(raw, &gotBody)

		w.Header().Set("Content-Type", "application/json")
		_, _ = io.WriteString(w, `{
			"candidates":[{"content":{"role":"model","parts":[
				{"text":"checking weather"},
				{"functionCall":{"name":"get_weather","args":{"city":"Paris"}}},
				{"functionCall":{"name":"get_time","args":{"zone":"CET"}}}
			]},"finishReason":"STOP"}],
			"usageMetadata":{"promptTokenCount":21,"candidatesTokenCount":9,"thoughtsTokenCount":4,"totalTokenCount":34}
		}`)
	}))
	defer srv.Close()

	t.Setenv("GEMINI_API_KEY", "gm-wire-test")
	t.Setenv("GEMINI_BASE_URL", srv.URL+"/v1beta")

	p, err := NewGeminiProvider("gemini-2.5-flash")
	if err != nil {
		t.Fatalf("NewGeminiProvider 失败: %v", err)
	}

	history := []schema.Message{
		{Role: schema.RoleSystem, Content: "be terse"},
		{Role: schema.RoleUser, Content: "weather?"},
		{Role: schema.RoleAssistant, ToolCalls: []schema.ToolCall{
			{ID: "call-a", Name: "get_weather", Arguments: json.RawMessage(`{"city":"Paris"}`)},
			{ID: "call-b", Name: "get_time", Arguments: json.RawMessage(`{"zone":"CET"}`)},
		}},
		{Role: schema.RoleUser, ToolCallID: "call-a", Content: "sunny"},
		{Role: schema.RoleUser, ToolCallID: "call-b", Content: "boom", IsError: true},
	}
	tools := []schema.ToolDefinition{{
		Name:        "get_weather",
		Description: "look up weather",
		InputSchema: map[string]any{"type": "object", "properties": map[string]any{"city": map[string]any{"type": "string"}}},
	}}

	msg, usage, err := p.Generate(context.Background(), history, tools)
	if err != nil {
		t.Fatalf("Generate 失败: %v", err)
	}

	if gotMethod != http.MethodPost {
		t.Errorf("method = %q, 期望 POST", gotMethod)
	}
	if gotPath != "/v1beta/models/gemini-2.5-flash:generateContent" {
		t.Errorf("path = %q, 期望 /v1beta/models/gemini-2.5-flash:generateContent", gotPath)
	}
	if gotKey != "gm-wire-test" {
		t.Errorf("x-goog-api-key = %q, 期望 gm-wire-test", gotKey)
	}

	body := gjson.ParseBytes(mustJSON(t, gotBody))
	if got := body.Get("systemInstruction.parts.0.text").String(); got != "be terse" {
		t.Errorf("systemInstruction = %q, 期望 be terse", got)
	}
	if got := body.Get("contents.0.role").String(); got != "user" {
		t.Errorf("contents.0.role = %q, 期望 user", got)
	}
	if got := body.Get("contents.1.role").String(); got != "model" {
		t.Errorf("contents.1.role = %q, 期望 model", got)
	}
	if got := body.Get("contents.1.parts.0.functionCall.name").String(); got != "get_weather" {
		t.Errorf("functionCall.name = %q, 期望 get_weather", got)
	}
	if got := body.Get("contents.1.parts.0.functionCall.args.city").String(); got != "Paris" {
		t.Errorf("functionCall.args.city = %q, 期望 Paris", got)
	}
	// 工具结果必须以函数名（而非 tool_call_id）回传。
	if got := body.Get("contents.2.parts.0.functionResponse.name").String(); got != "get_weather" {
		t.Errorf("functionResponse.name = %q, 期望 get_weather", got)
	}
	if got := body.Get("contents.2.parts.0.functionResponse.response.output").String(); got != "sunny" {
		t.Errorf("functionResponse.output = %q, 期望 sunny", got)
	}
	// 并行工具结果合并进同一个 user turn（contents 只有 3 条，不是 4 条）。
	if n := len(body.Get("contents").Array()); n != 3 {
		t.Errorf("contents = %d 条, 期望 3（并行结果合并）", n)
	}
	if got := body.Get("contents.2.parts.1.functionResponse.name").String(); got != "get_time" {
		t.Errorf("parallel functionResponse.name = %q, 期望 get_time", got)
	}
	// 失败的 observation 以 error 字段结构化回传，而非塞进 output。
	if got := body.Get("contents.2.parts.1.functionResponse.response.error").String(); got != "boom" {
		t.Errorf("functionResponse.error = %q, 期望 boom", got)
	}
	if got := body.Get("tools.0.functionDeclarations.0.name").String(); got != "get_weather" {
		t.Errorf("tools.0.functionDeclarations.0.name = %q, 期望 get_weather", got)
	}
	if got := body.Get("tools.0.functionDeclarations.0.parameters.type").String(); got != "object" {
		t.Errorf("tool parameters.type = %q, 期望 object", got)
	}
	if body.Get("generationConfig").Exists() {
		t.Errorf("未启用 thinking 时不应发送 generationConfig")
	}

	if msg.Content != "checking weather" {
		t.Errorf("content = %q, 期望 checking weather", msg.Content)
	}
	if len(msg.ToolCalls) != 2 {
		t.Fatalf("toolCalls = %d, 期望 2（并行调用）", len(msg.ToolCalls))
	}
	if msg.ToolCalls[0].Name != "get_weather" || msg.ToolCalls[1].Name != "get_time" {
		t.Errorf("unexpected tool call order: %+v", msg.ToolCalls)
	}
	if string(msg.ToolCalls[0].Arguments) != `{"city":"Paris"}` {
		t.Errorf("arguments = %s, 期望 {\"city\":\"Paris\"}", msg.ToolCalls[0].Arguments)
	}
	// Gemini 不返回调用 ID，适配器必须合成唯一 ID 供引擎关联结果。
	if msg.ToolCalls[0].ID == "" || msg.ToolCalls[0].ID == msg.ToolCalls[1].ID {
		t.Errorf("synthesized IDs must be non-empty and unique: %+v", msg.ToolCalls)
	}
	if usage == nil || usage.InputTokens != 21 || usage.OutputTokens != 13 {
		t.Errorf("usage = %+v, 期望 {21 13}（输出含 4 个 thoughts token）", usage)
	}
}

// TestGeminiStreamWireProtocol 校验 SSE 流式解析：文本增量、thought 增量、
// 工具调用累积与末尾 usage。
func TestGeminiStreamWireProtocol(t *testing.T) {
	clearProviderEnv(t)

	var gotPath string
	var gotBody map[string]any

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotPath = r.URL.Path + "?" + r.URL.RawQuery
		raw, _ := io.ReadAll(r.Body)
		_ = json.Unmarshal(raw, &gotBody)

		w.Header().Set("Content-Type", "text/event-stream")
		flusher, _ := w.(http.Flusher)
		events := []string{
			`{"candidates":[{"content":{"role":"model","parts":[{"text":"weighing options","thought":true}]}}]}`,
			`{"candidates":[{"content":{"role":"model","parts":[{"text":"hello "}]}}]}`,
			`{"candidates":[{"content":{"role":"model","parts":[{"text":"world"}]}}]}`,
			`{"candidates":[{"content":{"role":"model","parts":[{"functionCall":{"name":"lookup","args":{"id":7}}}]},"finishReason":"STOP"}],"usageMetadata":{"promptTokenCount":11,"candidatesTokenCount":6,"thoughtsTokenCount":2,"totalTokenCount":19}}`,
		}
		for _, e := range events {
			_, _ = io.WriteString(w, "data: "+e+"\n\n")
			if flusher != nil {
				flusher.Flush()
			}
		}
	}))
	defer srv.Close()

	t.Setenv("GEMINI_API_KEY", "gm-stream-test")
	t.Setenv("GEMINI_BASE_URL", srv.URL+"/v1beta")

	p, err := NewGeminiProvider(DefaultGeminiModel, WithGeminiThinking(1024))
	if err != nil {
		t.Fatalf("NewGeminiProvider 失败: %v", err)
	}

	ch, err := p.GenerateStream(context.Background(), []schema.Message{
		{Role: schema.RoleUser, Content: "hi"},
	}, []schema.ToolDefinition{{Name: "lookup", InputSchema: map[string]any{"type": "object"}}})
	if err != nil {
		t.Fatalf("GenerateStream 失败: %v", err)
	}

	var thinking, text strings.Builder
	var done *schema.StreamChunk
	for chunk := range ch {
		switch chunk.Type {
		case schema.StreamChunkThinkingDelta:
			thinking.WriteString(chunk.Delta)
		case schema.StreamChunkTextDelta:
			text.WriteString(chunk.Delta)
		case schema.StreamChunkDone:
			c := chunk
			done = &c
		case schema.StreamChunkError:
			t.Fatalf("流式错误: %s", chunk.Error)
		}
	}

	if gotPath != "/v1beta/models/"+DefaultGeminiModel+":streamGenerateContent?alt=sse" {
		t.Errorf("path = %q, 期望流式 SSE 端点", gotPath)
	}
	body := gjson.ParseBytes(mustJSON(t, gotBody))
	if !body.Get("generationConfig.thinkingConfig.includeThoughts").Bool() ||
		body.Get("generationConfig.thinkingConfig.thinkingBudget").Int() != 1024 {
		t.Errorf("thinkingConfig = %s, 期望 includeThoughts=true budget=1024",
			body.Get("generationConfig.thinkingConfig").Raw)
	}

	if thinking.String() != "weighing options" {
		t.Errorf("thinking = %q, 期望 weighing options", thinking.String())
	}
	if text.String() != "hello world" {
		t.Errorf("text = %q, 期望 hello world", text.String())
	}
	if done == nil || done.Message == nil {
		t.Fatal("缺少 StreamChunkDone")
	}
	if done.Message.Content != "hello world" || len(done.Message.ToolCalls) != 1 {
		t.Errorf("done message = %+v, 期望正文与 1 个工具调用", done.Message)
	}
	if tc := done.Message.ToolCalls[0]; tc.Name != "lookup" || string(tc.Arguments) != `{"id":7}` || tc.ID == "" {
		t.Errorf("tool call = %+v, 期望 lookup{id:7} 且 ID 非空", tc)
	}
	if done.Usage == nil || done.Usage.InputTokens != 11 || done.Usage.OutputTokens != 8 {
		t.Errorf("usage = %+v, 期望 {11 8}", done.Usage)
	}
}

// TestGeminiErrorStatus 校验非 2xx 响应被转换为携带状态码与响应体的错误。
func TestGeminiErrorStatus(t *testing.T) {
	clearProviderEnv(t)

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusForbidden)
		_, _ = io.WriteString(w, `{"error":{"code":403,"message":"API key not valid","status":"PERMISSION_DENIED"}}`)
	}))
	defer srv.Close()

	t.Setenv("GEMINI_API_KEY", "gm-bad")
	t.Setenv("GEMINI_BASE_URL", srv.URL+"/v1beta")

	p, err := NewGeminiProvider(DefaultGeminiModel)
	if err != nil {
		t.Fatalf("NewGeminiProvider 失败: %v", err)
	}
	_, _, err = p.Generate(context.Background(), []schema.Message{{Role: schema.RoleUser, Content: "hi"}}, nil)
	if err == nil || !strings.Contains(err.Error(), "403") || !strings.Contains(err.Error(), "API key not valid") {
		t.Fatalf("期望包含 403 与错误信息的错误，实际 %v", err)
	}
	if strings.Contains(err.Error(), "gm-bad") {
		t.Error("错误信息不应泄露 API Key")
	}
}

// TestGeminiErrorInBody 校验 HTTP 200 但 body 携带 error 对象时也返回错误。
func TestGeminiErrorInBody(t *testing.T) {
	clearProviderEnv(t)

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_, _ = io.WriteString(w, `{"error":{"code":400,"message":"bad schema","status":"INVALID_ARGUMENT"}}`)
	}))
	defer srv.Close()

	t.Setenv("GEMINI_API_KEY", "gm-test")
	t.Setenv("GEMINI_BASE_URL", srv.URL+"/v1beta")

	p, err := NewGeminiProvider(DefaultGeminiModel)
	if err != nil {
		t.Fatalf("NewGeminiProvider 失败: %v", err)
	}
	_, _, err = p.Generate(context.Background(), []schema.Message{{Role: schema.RoleUser, Content: "hi"}}, nil)
	if err == nil || !strings.Contains(err.Error(), "bad schema") {
		t.Fatalf("期望包含 bad schema 的错误，实际 %v", err)
	}
}

// TestGeminiEmptyCandidates 校验空 candidates 被当作错误而非返回空消息。
func TestGeminiEmptyCandidates(t *testing.T) {
	clearProviderEnv(t)

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_, _ = io.WriteString(w, `{"candidates":[],"usageMetadata":{"promptTokenCount":3}}`)
	}))
	defer srv.Close()

	t.Setenv("GEMINI_API_KEY", "gm-test")
	t.Setenv("GEMINI_BASE_URL", srv.URL+"/v1beta")

	p, err := NewGeminiProvider(DefaultGeminiModel)
	if err != nil {
		t.Fatalf("NewGeminiProvider 失败: %v", err)
	}
	if _, _, err := p.Generate(context.Background(), []schema.Message{{Role: schema.RoleUser, Content: "hi"}}, nil); err == nil {
		t.Fatal("期望空 candidates 报错")
	}
}

// mustJSON 把已解析的 map 重新编码为字节，便于用 gjson 断言字段路径。
func mustJSON(t *testing.T, v any) []byte {
	t.Helper()
	raw, err := json.Marshal(v)
	if err != nil {
		t.Fatalf("marshal: %v", err)
	}
	return raw
}
