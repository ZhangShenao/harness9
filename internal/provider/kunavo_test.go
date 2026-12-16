package provider

import (
	"context"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/openai/openai-go/v3"
	"github.com/openai/openai-go/v3/option"
	"github.com/tidwall/gjson"

	"github.com/ZhangShenao/harness9/v2/internal/schema"
)

func TestKunavoProviderSelection(t *testing.T) {
	const fallback = "openai/gpt-4o-mini"
	for _, tc := range []struct {
		name, provider, otherKey, wantDefault, wantError string
	}{
		{"only key", "", "", DefaultKunavoModel, ""},
		{"explicit", " Kunavo ", "OPENAI_API_KEY", DefaultKunavoModel, ""},
		{"OpenAI first", "", "OPENAI_API_KEY", fallback, "OPENAI_BASE_URL"},
		{"OrcaRouter conflict", "", "ORCAROUTER_API_KEY", fallback, "LLM_PROVIDER"},
		{"Nodecode conflict", "", "NODECODE_API_KEY", fallback, "LLM_PROVIDER"},
		{"Atlara conflict", "", "ATLARA_API_KEY", fallback, "LLM_PROVIDER"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			clearProviderEnv(t)
			t.Setenv("LLM_PROVIDER", tc.provider)
			t.Setenv("KUNAVO_API_KEY", "fixture-only")
			if tc.otherKey != "" {
				t.Setenv(tc.otherKey, "other-fixture")
			}
			if got := DefaultModelFromEnv(); got != tc.wantDefault {
				t.Fatalf("default model = %q, want %q", got, tc.wantDefault)
			}
			llm, err := NewFromEnv("")
			if tc.wantError != "" {
				if err == nil || !strings.Contains(err.Error(), tc.wantError) || strings.Contains(err.Error(), "fixture") {
					t.Fatalf("expected a configuration error mentioning %s without key values", tc.wantError)
				}
				return
			}
			if err != nil {
				t.Fatal(err)
			}
			p, ok := llm.(*OpenAIProvider)
			if !ok || p.model != "claude-haiku-4-5" || p.includeReasoning {
				t.Fatal("expected the Kunavo default model without include_reasoning")
			}
			if GetModelLimits(p.model).ContextTokens != 200_000 {
				t.Fatal("Kunavo default should use the registered Haiku context window")
			}
		})
	}
}

func TestNewKunavoProvider(t *testing.T) {
	clearProviderEnv(t)
	t.Setenv("LLM_PROVIDER", "kunavo")
	t.Setenv("OPENAI_API_KEY", "other-fixture")
	for _, value := range []string{"", "  "} {
		t.Setenv("KUNAVO_API_KEY", value)
		if _, err := NewFromEnv(""); err == nil || !strings.Contains(err.Error(), "KUNAVO_API_KEY") {
			t.Fatal("explicit Kunavo selection must require its own key")
		}
	}
	t.Setenv("KUNAVO_API_KEY", "fixture-only")
	p, err := NewKunavoProvider("claude-sonnet-4-6", WithIncludeReasoning())
	if err != nil {
		t.Fatal(err)
	}
	if p.model != "claude-sonnet-4-6" || !p.includeReasoning {
		t.Fatal("expected explicit model and option")
	}
	// 在 SDK 中间件中拦截默认 URL，任何情况下都不发出真实请求。
	p.client.Options = append(p.client.Options, option.WithMiddleware(func(r *http.Request, _ option.MiddlewareNext) (*http.Response, error) {
		if r.URL.String() != "https://api.kunavo.com/v1/chat/completions" {
			t.Errorf("unexpected default URL %s", r.URL)
		}
		return &http.Response{
			StatusCode: http.StatusUnauthorized,
			Header:     http.Header{"Content-Type": {"application/json"}},
			Body:       io.NopCloser(strings.NewReader(`{"error":{"message":"unauthorized"}}`)),
			Request:    r,
		}, nil
	}))
	_, _, err = p.Generate(t.Context(), []schema.Message{{Role: schema.RoleUser, Content: "hello"}}, nil)
	var apiErr *openai.Error
	if !errors.As(err, &apiErr) || apiErr.StatusCode != http.StatusUnauthorized || strings.Contains(err.Error(), "fixture") {
		t.Fatal("expected a 401 error without credentials")
	}
}

// 先接收分段工具参数，再用阻塞式请求回传同一个 tool_call_id。两次请求都只能使用 Kunavo 配置。
func TestKunavoToolRoundTrip(t *testing.T) {
	clearProviderEnv(t)
	t.Setenv("LLM_PROVIDER", "kunavo")
	t.Setenv("KUNAVO_API_KEY", "fixture-only")
	t.Setenv("OPENAI_API_KEY", "other-fixture")
	t.Setenv("OPENAI_BASE_URL", "://invalid")
	t.Setenv("OPENAI_ORG_ID", "other-org")
	t.Setenv("OPENAI_PROJECT_ID", "other-project")
	t.Setenv("LLM_MAX_RETRIES", "0")
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost || r.URL.Path != "/v1/chat/completions" {
			t.Errorf("unexpected route %s %s", r.Method, r.URL.Path)
		}
		if r.Header.Get("Authorization") != "Bearer fixture-only" ||
			r.Header.Get("OpenAI-Organization") != "" || r.Header.Get("OpenAI-Project") != "" {
			t.Error("unexpected credentials or OpenAI account headers")
		}
		body, err := io.ReadAll(r.Body)
		if err != nil {
			t.Error(err)
			return
		}
		req := gjson.ParseBytes(body)
		if req.Get("model").String() != DefaultKunavoModel || req.Get("include_reasoning").Exists() {
			t.Error("unexpected model or reasoning option")
		}
		if req.Get("stream").Bool() {
			if !req.Get("stream_options.include_usage").Bool() ||
				req.Get("tools.0.function.name").String() != "lookup" ||
				req.Get("tools.0.function.parameters.type").String() != "object" {
				t.Error("missing tool definition or stream usage")
			}
			w.Header().Set("Content-Type", "text/event-stream")
			if _, err := io.WriteString(w, `data: {"choices":[{"index":0,"delta":{"role":"assistant","content":"Checking"}}]}

data: {"choices":[{"index":0,"delta":{"tool_calls":[{"index":0,"id":"call_1","type":"function","function":{"name":"lookup","arguments":"{\"id\":"}}]}}]}

data: {"choices":[{"index":0,"delta":{"tool_calls":[{"index":0,"function":{"arguments":"7}"}}]},"finish_reason":"tool_calls"}]}

data: {"choices":[],"usage":{"prompt_tokens":11,"completion_tokens":6,"total_tokens":17}}

data: [DONE]

`); err != nil {
				t.Error(err)
			}
			return
		}
		if req.Get("messages.1.tool_calls.0.id").String() != "call_1" ||
			req.Get("messages.2.role").String() != "tool" ||
			req.Get("messages.2.tool_call_id").String() != "call_1" ||
			req.Get("messages.2.content").String() != "found" || req.Get("tools").Exists() {
			t.Error("tool result did not match the streamed call")
		}
		w.Header().Set("Content-Type", "application/json")
		if _, err := io.WriteString(w, `{"choices":[{"message":{"role":"assistant","content":"OK"}}],"usage":{"prompt_tokens":19,"completion_tokens":1}}`); err != nil {
			t.Error(err)
		}
	}))
	defer server.Close()
	t.Setenv("KUNAVO_BASE_URL", server.URL+"/v1/")
	p, err := NewFromEnv("")
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithTimeout(t.Context(), 5*time.Second)
	defer cancel()
	history := []schema.Message{{Role: schema.RoleUser, Content: "Look up 7"}}
	tools := []schema.ToolDefinition{{Name: "lookup", InputSchema: map[string]any{"type": "object"}}}
	stream, err := p.GenerateStream(ctx, history, tools)
	if err != nil {
		t.Fatal(err)
	}
	var done schema.StreamChunk
	var text string
	for chunk := range stream {
		switch chunk.Type {
		case schema.StreamChunkTextDelta:
			text += chunk.Delta
		case schema.StreamChunkDone:
			done = chunk
		default:
			t.Fatalf("unexpected stream event %q", chunk.Type)
		}
	}
	if text != "Checking" || done.Message == nil || done.Message.Content != text || len(done.Message.ToolCalls) != 1 {
		t.Fatal("missing streamed text or tool call")
	}
	call := done.Message.ToolCalls[0]
	if call.ID != "call_1" || call.Name != "lookup" || string(call.Arguments) != `{"id":7}` {
		t.Fatalf("incorrectly assembled tool call: %+v", call)
	}
	if done.Usage == nil || done.Usage.InputTokens != 11 || done.Usage.OutputTokens != 6 {
		t.Fatalf("stream usage = %+v", done.Usage)
	}
	history = append(history, *done.Message, schema.Message{Role: schema.RoleUser, ToolCallID: call.ID, Content: "found"})
	reply, usage, err := p.Generate(ctx, history, nil)
	if err != nil {
		t.Fatal(err)
	}
	if reply == nil || reply.Content != "OK" || usage == nil || usage.InputTokens != 19 || usage.OutputTokens != 1 {
		t.Fatal("unexpected completion or usage")
	}
}
