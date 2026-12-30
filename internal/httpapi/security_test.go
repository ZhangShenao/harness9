package httpapi

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/ZhangShenao/harness9/v2/internal/agentengine"
)

func TestHostHeaderValidation(t *testing.T) {
	ts := newTestServer(t, runnerFunc(func(context.Context, agentengine.Request, agentengine.EmitFunc) error {
		return nil
	}), Config{})

	allowed := []string{
		"localhost",
		"localhost:8787",
		"127.0.0.1",
		"127.0.0.1:8787",
		"[::1]",
		"[::1]:8787",
		"LOCALHOST:5173",
	}
	for _, host := range allowed {
		req, err := http.NewRequest(http.MethodGet, ts.http.URL+"/healthz", nil)
		if err != nil {
			t.Fatal(err)
		}
		req.Host = host
		resp, err := ts.client.Do(req)
		if err != nil {
			t.Fatalf("Host %q: %v", host, err)
		}
		resp.Body.Close()
		if resp.StatusCode != http.StatusOK {
			t.Errorf("Host %q 状态 = %d, want 200", host, resp.StatusCode)
		}
	}

	rejected := []string{"evil.example", "evil.example:8787", "127.0.0.1.evil.example", "localhost.evil.example"}
	for _, host := range rejected {
		req, err := http.NewRequest(http.MethodGet, ts.http.URL+"/runs", nil)
		if err != nil {
			t.Fatal(err)
		}
		req.Host = host
		resp, err := ts.client.Do(req)
		if err != nil {
			t.Fatalf("Host %q: %v", host, err)
		}
		raw, _ := io.ReadAll(resp.Body)
		resp.Body.Close()
		if resp.StatusCode != http.StatusForbidden {
			t.Errorf("Host %q 状态 = %d, want 403, body=%s", host, resp.StatusCode, raw)
		}
	}

	api, err := New(Config{Manager: ts.manager})
	if err != nil {
		t.Fatal(err)
	}
	req := httptest.NewRequest(http.MethodGet, "/runs", nil)
	req.Host = ""
	rec := httptest.NewRecorder()
	api.Handler().ServeHTTP(rec, req)
	if rec.Code != http.StatusForbidden {
		t.Fatalf("空 Host 状态 = %d, want 403", rec.Code)
	}
}

func TestConfiguredAllowedHosts(t *testing.T) {
	ts := newTestServer(t, runnerFunc(func(context.Context, agentengine.Request, agentengine.EmitFunc) error {
		return nil
	}), Config{AllowedHosts: []string{"Harness.Internal", "192.168.10.8"}})

	for _, host := range []string{"harness.internal:8787", "192.168.10.8:9000"} {
		req, _ := http.NewRequest(http.MethodGet, ts.http.URL+"/healthz", nil)
		req.Host = host
		resp, err := ts.client.Do(req)
		if err != nil {
			t.Fatalf("Host %q: %v", host, err)
		}
		resp.Body.Close()
		if resp.StatusCode != http.StatusOK {
			t.Errorf("配置 Host %q 状态 = %d, want 200", host, resp.StatusCode)
		}
	}
}

func TestOriginRejectedOnAllMethods(t *testing.T) {
	ts := newTestServer(t, runnerFunc(func(context.Context, agentengine.Request, agentengine.EmitFunc) error {
		return nil
	}), Config{})

	cases := []struct {
		method string
		path   string
		body   string
	}{
		{http.MethodGet, "/runs", ""},
		{http.MethodGet, "/api/info", ""},
		{http.MethodPost, "/runs", `{"prompt":"hi"}`},
		{http.MethodOptions, "/runs", ""},
	}
	for _, tc := range cases {
		var body io.Reader
		if tc.body != "" {
			body = strings.NewReader(tc.body)
		}
		req, _ := http.NewRequest(tc.method, ts.http.URL+tc.path, body)
		req.Header.Set("Origin", "http://evil.example")
		if tc.body != "" {
			req.Header.Set("Content-Type", "application/json")
		}
		resp, err := ts.client.Do(req)
		if err != nil {
			t.Fatalf("%s %s: %v", tc.method, tc.path, err)
		}
		raw, _ := io.ReadAll(resp.Body)
		resp.Body.Close()
		if resp.StatusCode != http.StatusForbidden {
			t.Errorf("%s %s 非法 Origin 状态 = %d, want 403, body=%s", tc.method, tc.path, resp.StatusCode, raw)
		}
		if got := resp.Header.Get("Access-Control-Allow-Origin"); got != "" {
			t.Errorf("%s %s 不应回写 CORS 头, got %q", tc.method, tc.path, got)
		}
	}
}

func TestSameOriginAndAllowlistedOrigin(t *testing.T) {
	ts := newTestServer(t, runnerFunc(func(context.Context, agentengine.Request, agentengine.EmitFunc) error {
		return nil
	}), Config{})

	req, _ := http.NewRequest(http.MethodPost, ts.http.URL+"/runs", strings.NewReader(`{"prompt":"hi"}`))
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Origin", ts.http.URL)
	resp, err := ts.client.Do(req)
	if err != nil {
		t.Fatalf("同源 POST: %v", err)
	}
	resp.Body.Close()
	if resp.StatusCode != http.StatusAccepted {
		t.Fatalf("同源 POST 状态 = %d, want 202", resp.StatusCode)
	}

	req, _ = http.NewRequest(http.MethodGet, ts.http.URL+"/api/info", nil)
	req.Header.Set("Origin", "http://localhost:5173")
	resp, err = ts.client.Do(req)
	if err != nil {
		t.Fatalf("白名单 Origin: %v", err)
	}
	resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("白名单 Origin 状态 = %d, want 200", resp.StatusCode)
	}
	if got := resp.Header.Get("Access-Control-Allow-Origin"); got != "http://localhost:5173" {
		t.Errorf("Allow-Origin = %q", got)
	}
}

func TestAPITokenRequiredWhenConfigured(t *testing.T) {
	const token = "test-token-value"
	ts := newTestServer(t, runnerFunc(func(context.Context, agentengine.Request, agentengine.EmitFunc) error {
		return nil
	}), Config{APIToken: token})

	resp, err := ts.client.Get(ts.http.URL + "/healthz")
	if err != nil {
		t.Fatalf("healthz: %v", err)
	}
	resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("healthz 应保持匿名, 状态 = %d", resp.StatusCode)
	}

	resp, err = ts.client.Get(ts.http.URL + "/runs")
	if err != nil {
		t.Fatalf("GET /runs: %v", err)
	}
	resp.Body.Close()
	if resp.StatusCode != http.StatusUnauthorized {
		t.Fatalf("无 token 的 GET /runs 状态 = %d, want 401", resp.StatusCode)
	}

	resp, err = ts.client.Post(ts.http.URL+"/runs", "application/json", strings.NewReader(`{"prompt":"hi"}`))
	if err != nil {
		t.Fatalf("POST /runs: %v", err)
	}
	resp.Body.Close()
	if resp.StatusCode != http.StatusUnauthorized {
		t.Fatalf("无 token 的 POST /runs 状态 = %d, want 401", resp.StatusCode)
	}

	req, _ := http.NewRequest(http.MethodGet, ts.http.URL+"/api/info", nil)
	req.Header.Set("Authorization", "Bearer wrong-token")
	resp, err = ts.client.Do(req)
	if err != nil {
		t.Fatalf("错误 token: %v", err)
	}
	resp.Body.Close()
	if resp.StatusCode != http.StatusUnauthorized {
		t.Fatalf("错误 token 状态 = %d, want 401", resp.StatusCode)
	}

	req, _ = http.NewRequest(http.MethodPost, ts.http.URL+"/runs", strings.NewReader(`{"prompt":"hi"}`))
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Authorization", "Bearer "+token)
	resp, err = ts.client.Do(req)
	if err != nil {
		t.Fatalf("Bearer token: %v", err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusAccepted {
		raw, _ := io.ReadAll(resp.Body)
		t.Fatalf("Bearer token 状态 = %d, want 202, body=%s", resp.StatusCode, raw)
	}
	var created createRunResponse
	if err := json.NewDecoder(resp.Body).Decode(&created); err != nil {
		t.Fatalf("解析创建响应: %v", err)
	}

	resp, err = ts.client.Get(ts.http.URL + created.EventsURL + "?token=" + token)
	if err != nil {
		t.Fatalf("query token SSE: %v", err)
	}
	frames := readSSEFrames(t, resp)
	if len(frames) == 0 {
		t.Fatal("query token 应能订阅 SSE")
	}

	req, _ = http.NewRequest(http.MethodOptions, ts.http.URL+"/runs", nil)
	req.Header.Set("Origin", "http://localhost:5173")
	req.Header.Set("Access-Control-Request-Method", "POST")
	req.Header.Set("Access-Control-Request-Headers", "authorization,content-type")
	resp, err = ts.client.Do(req)
	if err != nil {
		t.Fatalf("预检: %v", err)
	}
	resp.Body.Close()
	if resp.StatusCode != http.StatusNoContent {
		t.Fatalf("带 Origin 的预检状态 = %d, want 204", resp.StatusCode)
	}
	if got := resp.Header.Get("Access-Control-Allow-Headers"); !strings.Contains(strings.ToLower(got), "authorization") {
		t.Errorf("预检应允许 Authorization, got %q", got)
	}
}

func TestNewAPIToken(t *testing.T) {
	first, err := NewAPIToken()
	if err != nil {
		t.Fatal(err)
	}
	second, err := NewAPIToken()
	if err != nil {
		t.Fatal(err)
	}
	if len(first) != apiTokenBytes*2 || first == second {
		t.Fatalf("token 不符合预期: %q %q", first, second)
	}
}
