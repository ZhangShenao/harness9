package observability_test

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"reflect"
	"testing"

	"go.opentelemetry.io/otel/codes"
	sdktrace "go.opentelemetry.io/otel/sdk/trace"
	"go.opentelemetry.io/otel/sdk/trace/tracetest"

	"github.com/ZhangShenao/harness9/v2/internal/engine"
	"github.com/ZhangShenao/harness9/v2/internal/hooks"
	"github.com/ZhangShenao/harness9/v2/internal/observability"
	"github.com/ZhangShenao/harness9/v2/internal/provider"
	"github.com/ZhangShenao/harness9/v2/internal/provider/providertest"
	"github.com/ZhangShenao/harness9/v2/internal/schema"
	"github.com/ZhangShenao/harness9/v2/internal/tools"
)

// newRecordedProviders 返回 Tracer 接到内存 SpanRecorder 的 Providers（Meter 仍为 noop）。
func newRecordedProviders() (*observability.Providers, *tracetest.SpanRecorder) {
	sr := tracetest.NewSpanRecorder()
	tp := sdktrace.NewTracerProvider(sdktrace.WithSpanProcessor(sr))
	p := observability.NewNoopProviders()
	p.Tracer = tp.Tracer("harness9-test")
	return p, sr
}

// spanAttrs 按结束顺序返回所有名为 name 的 Span 的属性表。
func spanAttrs(spans []sdktrace.ReadOnlySpan, name string) []map[string]any {
	var out []map[string]any
	for _, s := range spans {
		if s.Name() != name {
			continue
		}
		attrs := map[string]any{}
		for _, kv := range s.Attributes() {
			attrs[string(kv.Key)] = kv.Value.AsInterface()
		}
		out = append(out, attrs)
	}
	return out
}

// TestGenAIAttributes_ModelSpan 验证两种装配下每次模型调用只有一个 Span 带
// gen_ai.operation.name=chat（Langfuse 据此归为 GENERATION），且原有属性名与取值不变：
//   - server_* 用例：手动让 engine observer 的 model Span 包裹 TracingProvider Span，GenAI 属性只在内层。
//     appservice 装配目前不会产生这层外层 Span（internal/engine 不调用 OnModelStart，
//     见 TestGenAIAttributes_AppserviceWiring）；这些用例保证即使出现嵌套也只算一个 Generation
//   - 公共 Go SDK（WithTelemetry）：只有 engine observer Span，由它自带 GenAI 属性
func TestGenAIAttributes_ModelSpan(t *testing.T) {
	const (
		input  = `[{"role":"user","content":"hi"}]`
		output = "ok"
	)
	// tracingSpan 是 TracingProvider Span 在配置了模型名时的完整属性表。
	tracingSpan := map[string]any{
		"langfuse.observation.input":  input,
		"langfuse.observation.output": output,
		"gen_ai.operation.name":       "chat",
		"gen_ai.request.model":        "gpt-4o",
		"llm.tokens.input":            int64(100),
		"llm.tokens.output":           int64(50),
		"gen_ai.usage.input_tokens":   int64(100),
		"gen_ai.usage.output_tokens":  int64(50),
	}
	tests := []struct {
		name     string
		sdk      bool // true：WithTelemetry 装配，无 TracingProvider
		stream   bool
		model    string
		tpModel  string
		wantLLM  []map[string]any // 按 Span 结束顺序：内层在前，外层在后
		wantChat int
	}{
		{
			name:    "server_generate",
			model:   "gpt-4o",
			tpModel: "gpt-4o",
			wantLLM: []map[string]any{
				tracingSpan,
				{"llm.model": "gpt-4o"},
			},
			wantChat: 1,
		},
		{
			name:    "server_stream",
			stream:  true,
			model:   "gpt-4o",
			tpModel: "gpt-4o",
			wantLLM: []map[string]any{
				tracingSpan,
				{"llm.model": "gpt-4o"},
			},
			wantChat: 1,
		},
		{
			name:  "server_empty_model_name",
			model: "gpt-4o",
			wantLLM: []map[string]any{
				{
					"langfuse.observation.input":  input,
					"langfuse.observation.output": output,
					"gen_ai.operation.name":       "chat",
					"llm.tokens.input":            int64(100),
					"llm.tokens.output":           int64(50),
					"gen_ai.usage.input_tokens":   int64(100),
					"gen_ai.usage.output_tokens":  int64(50),
				},
				{"llm.model": "gpt-4o"},
			},
			wantChat: 1,
		},
		{
			name:  "sdk_with_telemetry",
			sdk:   true,
			model: "gpt-4o",
			wantLLM: []map[string]any{
				{
					"llm.model":             "gpt-4o",
					"gen_ai.operation.name": "chat",
					"gen_ai.request.model":  "gpt-4o",
				},
			},
			wantChat: 1,
		},
		{
			name: "sdk_with_telemetry_empty_model",
			sdk:  true,
			wantLLM: []map[string]any{
				{"gen_ai.operation.name": "chat"},
			},
			wantChat: 1,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			p, sr := newRecordedProviders()

			var llm provider.LLMProvider = &usageProvider{
				msg:   schema.Message{Role: schema.RoleAssistant, Content: output},
				usage: &schema.Usage{InputTokens: 100, OutputTokens: 50},
			}
			var obs *observability.OTELEngineObserver
			if tt.sdk {
				obs = observability.NewOTELEngineObserverFromTracer(p.Tracer)
			} else {
				var err error
				if obs, err = observability.NewOTELEngineObserver(p); err != nil {
					t.Fatalf("NewOTELEngineObserver: %v", err)
				}
				if llm, err = observability.NewTracingProvider(llm, p, tt.tpModel); err != nil {
					t.Fatalf("NewTracingProvider: %v", err)
				}
			}

			messages := []schema.Message{{Role: schema.RoleUser, Content: "hi"}}
			ctx := obs.OnInteractionStart(context.Background(), "sess-1", "hi")
			turnCtx := obs.OnTurnStart(ctx, 1)
			modelCtx := obs.OnModelStart(turnCtx, tt.model)
			if tt.stream {
				ch, err := llm.GenerateStream(modelCtx, messages, nil)
				if err != nil {
					t.Fatalf("GenerateStream: %v", err)
				}
				for range ch {
				}
			} else if _, _, err := llm.Generate(modelCtx, messages, nil); err != nil {
				t.Fatalf("Generate: %v", err)
			}
			obs.OnModelEnd(modelCtx, nil)
			obs.OnTurnEnd(turnCtx, 1, false)
			obs.OnInteractionEnd(ctx, 1, nil)

			spans := sr.Ended()
			gotLLM := spanAttrs(spans, observability.SpanLLMRequest)
			if !reflect.DeepEqual(gotLLM, tt.wantLLM) {
				t.Errorf("%s attributes mismatch:\n got  %v\n want %v", observability.SpanLLMRequest, gotLLM, tt.wantLLM)
			}
			chat := 0
			for _, s := range spans {
				for _, kv := range s.Attributes() {
					if string(kv.Key) == "gen_ai.operation.name" && kv.Value.AsString() == "chat" {
						chat++
					}
				}
			}
			if chat != tt.wantChat {
				t.Errorf("spans with gen_ai.operation.name=chat = %d, want %d", chat, tt.wantChat)
			}

			wantTurn := []map[string]any{{"agent.turn": int64(1), "turn.has_tool_calls": false}}
			if got := spanAttrs(spans, observability.SpanTurn); !reflect.DeepEqual(got, wantTurn) {
				t.Errorf("%s attributes mismatch:\n got  %v\n want %v", observability.SpanTurn, got, wantTurn)
			}
			wantInteraction := []map[string]any{{"session.id": "sess-1", "langfuse.trace.input": "hi", "agent.turn": int64(1)}}
			if got := spanAttrs(spans, observability.SpanInteraction); !reflect.DeepEqual(got, wantInteraction) {
				t.Errorf("%s attributes mismatch:\n got  %v\n want %v", observability.SpanInteraction, got, wantInteraction)
			}
		})
	}
}

// TestGenAIAttributes_ToolSpan 验证两个工具 Span 来源（engine observer 与 ObservabilityHook）
// 都带 gen_ai.operation.name=execute_tool 与 gen_ai.tool.name，且原有属性名与取值不变。
func TestGenAIAttributes_ToolSpan(t *testing.T) {
	const args = `{"command":"ls"}`
	tests := []struct {
		name    string
		hook    bool // true：ObservabilityHook；false：engine observer
		isError bool
		want    map[string]any
	}{
		{
			name: "engine_observer_ok",
			want: map[string]any{
				"tool.name":             "bash",
				"tool.success":          true,
				"gen_ai.operation.name": "execute_tool",
				"gen_ai.tool.name":      "bash",
			},
		},
		{
			name:    "engine_observer_error",
			isError: true,
			want: map[string]any{
				"tool.name":             "bash",
				"tool.success":          false,
				"gen_ai.operation.name": "execute_tool",
				"gen_ai.tool.name":      "bash",
				"error.type":            "_OTHER",
			},
		},
		{
			name: "hook_ok",
			hook: true,
			want: map[string]any{
				"tool.name":                   "bash",
				"tool.success":                true,
				"langfuse.observation.input":  args,
				"langfuse.observation.output": "out",
				"gen_ai.operation.name":       "execute_tool",
				"gen_ai.tool.name":            "bash",
			},
		},
		{
			name:    "hook_error",
			hook:    true,
			isError: true,
			want: map[string]any{
				"tool.name":                   "bash",
				"tool.success":                false,
				"langfuse.observation.input":  args,
				"langfuse.observation.output": "out",
				"gen_ai.operation.name":       "execute_tool",
				"gen_ai.tool.name":            "bash",
				"error.type":                  "_OTHER",
			},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			p, sr := newRecordedProviders()

			if tt.hook {
				hook, err := observability.NewObservabilityHook(p)
				if err != nil {
					t.Fatalf("NewObservabilityHook: %v", err)
				}
				tc := schema.ToolCall{ID: "tc1", Name: "bash", Arguments: json.RawMessage(args)}
				ctx, _, err := hook.BeforeExecute(context.Background(), tc)
				if err != nil {
					t.Fatalf("BeforeExecute: %v", err)
				}
				hook.AfterExecute(ctx, tc, schema.ToolResult{ToolCallID: "tc1", Output: "out", IsError: tt.isError})
			} else {
				obs, err := observability.NewOTELEngineObserver(p)
				if err != nil {
					t.Fatalf("NewOTELEngineObserver: %v", err)
				}
				ctx := obs.OnToolStart(context.Background(), "bash")
				obs.OnToolEnd(ctx, "bash", tt.isError)
			}

			want := []map[string]any{tt.want}
			if got := spanAttrs(sr.Ended(), observability.SpanToolExecution); !reflect.DeepEqual(got, want) {
				t.Errorf("%s attributes mismatch:\n got  %v\n want %v", observability.SpanToolExecution, got, want)
			}
		})
	}
}

// TestGenAIAttributes_AppserviceWiring 按 internal/appservice 的装配方式
// （TracingProvider + ObservabilityHook + NewOTELEngineObserver 接到 engine.NewAgentEngine）跑一次完整循环，
// 验证每次模型调用恰好一个带 chat 的 llm_request Span、每次工具调用恰好一个带 execute_tool 的 tool Span，
// 且都直接挂在 turn Span 下。
func TestGenAIAttributes_AppserviceWiring(t *testing.T) {
	tests := []struct {
		name   string
		stream bool
	}{
		{name: "run"},
		{name: "run_stream", stream: true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			p, sr := newRecordedProviders()
			llm, err := observability.NewTracingProvider(providertest.NewMock(), p, "gpt-4o")
			if err != nil {
				t.Fatalf("NewTracingProvider: %v", err)
			}
			hook, err := observability.NewObservabilityHook(p)
			if err != nil {
				t.Fatalf("NewObservabilityHook: %v", err)
			}
			obs, err := observability.NewOTELEngineObserver(p)
			if err != nil {
				t.Fatalf("NewOTELEngineObserver: %v", err)
			}
			dir := t.TempDir()
			reg := tools.NewRegistry()
			if err := reg.Register(tools.NewBashTool(dir)); err != nil {
				t.Fatalf("Register: %v", err)
			}
			eng := engine.NewAgentEngine(llm, hooks.NewHookRegistry(reg, hook), dir, engine.WithEngineObserver(obs))
			if tt.stream {
				ch, err := eng.RunStream(context.Background(), "hi")
				if err != nil {
					t.Fatalf("RunStream: %v", err)
				}
				for range ch {
				}
			} else if err := eng.Run(context.Background(), "hi"); err != nil {
				t.Fatalf("Run: %v", err)
			}

			spans := sr.Ended()
			names := map[string]string{}
			for _, s := range spans {
				names[s.SpanContext().SpanID().String()] = s.Name()
			}
			// providertest.NewMock：两次模型调用（工具调用 + 最终回复）、一次 bash 工具调用。
			wantCount := map[string]int{observability.SpanLLMRequest: 2, observability.SpanToolExecution: 1}
			wantOp := map[string]string{observability.SpanLLMRequest: "chat", observability.SpanToolExecution: "execute_tool"}
			gotCount := map[string]int{}
			for _, s := range spans {
				op, ok := wantOp[s.Name()]
				if !ok {
					continue
				}
				gotCount[s.Name()]++
				if parent := names[s.Parent().SpanID().String()]; parent != observability.SpanTurn {
					t.Errorf("%s parent = %q, want %q", s.Name(), parent, observability.SpanTurn)
				}
				attrs := map[string]any{}
				for _, kv := range s.Attributes() {
					attrs[string(kv.Key)] = kv.Value.AsInterface()
				}
				if attrs["gen_ai.operation.name"] != op {
					t.Errorf("%s gen_ai.operation.name = %v, want %q", s.Name(), attrs["gen_ai.operation.name"], op)
				}
				if s.Name() == observability.SpanToolExecution && attrs["gen_ai.tool.name"] != "bash" {
					t.Errorf("%s gen_ai.tool.name = %v, want %q", s.Name(), attrs["gen_ai.tool.name"], "bash")
				}
			}
			if !reflect.DeepEqual(gotCount, wantCount) {
				t.Errorf("span counts = %v, want %v", gotCount, wantCount)
			}
		})
	}
}

type testModelError struct{ msg string }

func (e *testModelError) Error() string { return e.msg }

// TestErrorType_ModelSpan 验证失败的模型调用 Span（TracingProvider 阻塞/流式及 WithTelemetry observer）
// 记录低基数 error.type 并保留原有属性（含阻塞调用的 error.message），成功 Span 不设置 error.type。
func TestErrorType_ModelSpan(t *testing.T) {
	const input = `[{"role":"user","content":"hi"}]`
	tests := []struct {
		name      string
		sdk       bool
		stream    bool
		err       error
		wantAttrs map[string]any
		wantErr   bool
	}{
		{
			name: "tracing_generate_generic_error",
			err:  errors.New("api error"),
			wantAttrs: map[string]any{
				"langfuse.observation.input": input,
				"gen_ai.operation.name":      "chat",
				"gen_ai.request.model":       "gpt-4o",
				"error.message":              "api error",
				"error.type":                 "_OTHER",
			},
			wantErr: true,
		},
		{
			name: "tracing_generate_typed_error",
			err:  &testModelError{msg: "rate limit"},
			wantAttrs: map[string]any{
				"langfuse.observation.input": input,
				"gen_ai.operation.name":      "chat",
				"gen_ai.request.model":       "gpt-4o",
				"error.message":              "rate limit",
				"error.type":                 "observability_test.testModelError",
			},
			wantErr: true,
		},
		{
			name: "tracing_generate_wrapped_deadline",
			err:  fmt.Errorf("upstream: %w", context.DeadlineExceeded),
			wantAttrs: map[string]any{
				"langfuse.observation.input": input,
				"gen_ai.operation.name":      "chat",
				"gen_ai.request.model":       "gpt-4o",
				"error.message":              "upstream: context deadline exceeded",
				"error.type":                 "context.DeadlineExceeded",
			},
			wantErr: true,
		},
		{
			name:   "tracing_stream_typed_error",
			stream: true,
			err:    &testModelError{msg: "stream failed"},
			wantAttrs: map[string]any{
				"langfuse.observation.input": input,
				"gen_ai.operation.name":      "chat",
				"gen_ai.request.model":       "gpt-4o",
				"error.type":                 "observability_test.testModelError",
			},
			wantErr: true,
		},
		{
			name: "sdk_with_telemetry_error",
			sdk:  true,
			err:  &testModelError{msg: "sdk failed"},
			wantAttrs: map[string]any{
				"llm.model":             "gpt-4o",
				"gen_ai.operation.name": "chat",
				"gen_ai.request.model":  "gpt-4o",
				"error.type":            "observability_test.testModelError",
			},
			wantErr: true,
		},
		{
			name: "sdk_with_telemetry_ok",
			sdk:  true,
			wantAttrs: map[string]any{
				"llm.model":             "gpt-4o",
				"gen_ai.operation.name": "chat",
				"gen_ai.request.model":  "gpt-4o",
			},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			p, sr := newRecordedProviders()
			messages := []schema.Message{{Role: schema.RoleUser, Content: "hi"}}

			if tt.sdk {
				obs := observability.NewOTELEngineObserverFromTracer(p.Tracer)
				ctx := obs.OnModelStart(context.Background(), "gpt-4o")
				obs.OnModelEnd(ctx, tt.err)
			} else {
				tp, err := observability.NewTracingProvider(&errorProvider{err: tt.err}, p, "gpt-4o")
				if err != nil {
					t.Fatalf("NewTracingProvider: %v", err)
				}
				if tt.stream {
					if _, err := tp.GenerateStream(context.Background(), messages, nil); err == nil {
						t.Fatal("expected GenerateStream error, got nil")
					}
				} else {
					if _, _, err := tp.Generate(context.Background(), messages, nil); err == nil {
						t.Fatal("expected Generate error, got nil")
					}
				}
			}

			spans := sr.Ended()
			want := []map[string]any{tt.wantAttrs}
			if got := spanAttrs(spans, observability.SpanLLMRequest); !reflect.DeepEqual(got, want) {
				t.Errorf("%s attributes mismatch:\n got  %v\n want %v", observability.SpanLLMRequest, got, want)
			}
			var gotErrEvent bool
			for _, s := range spans {
				if s.Name() != observability.SpanLLMRequest {
					continue
				}
				for _, ev := range s.Events() {
					if ev.Name == "exception" {
						gotErrEvent = true
					}
				}
			}
			if gotErrEvent != tt.wantErr {
				t.Errorf("exception event present = %v, want %v", gotErrEvent, tt.wantErr)
			}
		})
	}
}

type midStreamProvider struct {
	chunks []schema.StreamChunk
}

func (m *midStreamProvider) Generate(_ context.Context, _ []schema.Message, _ []schema.ToolDefinition) (*schema.Message, *schema.Usage, error) {
	return nil, nil, nil
}

func (m *midStreamProvider) GenerateStream(_ context.Context, _ []schema.Message, _ []schema.ToolDefinition) (<-chan schema.StreamChunk, error) {
	ch := make(chan schema.StreamChunk, len(m.chunks))
	for _, c := range m.chunks {
		ch <- c
	}
	close(ch)
	return ch, nil
}

func TestTracingProvider_GenerateStreamMidStreamError(t *testing.T) {
	p, sr := newRecordedProviders()
	messages := []schema.Message{{Role: schema.RoleUser, Content: "hi"}}
	input := `[{"content":"hi","role":"user"}]`

	tp, err := observability.NewTracingProvider(&midStreamProvider{
		chunks: []schema.StreamChunk{
			{Type: schema.StreamChunkTextDelta, Delta: "partial"},
			{Type: schema.StreamChunkError, Error: "stream broke"},
		},
	}, p, "gpt-4o")
	if err != nil {
		t.Fatalf("NewTracingProvider: %v", err)
	}

	ch, err := tp.GenerateStream(context.Background(), messages, nil)
	if err != nil {
		t.Fatalf("GenerateStream: %v", err)
	}
	var gotTypes []schema.StreamChunkType
	for c := range ch {
		gotTypes = append(gotTypes, c.Type)
	}
	wantTypes := []schema.StreamChunkType{schema.StreamChunkTextDelta, schema.StreamChunkError}
	if !reflect.DeepEqual(gotTypes, wantTypes) {
		t.Fatalf("chunk types = %v, want %v", gotTypes, wantTypes)
	}

	spans := sr.Ended()
	wantAttrs := []map[string]any{{
		"langfuse.observation.input": input,
		"gen_ai.operation.name":      "chat",
		"gen_ai.request.model":       "gpt-4o",
		"error.message":              "stream broke",
		"error.type":                 "_OTHER",
	}}
	if got := spanAttrs(spans, observability.SpanLLMRequest); !reflect.DeepEqual(got, wantAttrs) {
		t.Errorf("%s attributes mismatch:\n got  %v\n want %v", observability.SpanLLMRequest, got, wantAttrs)
	}
	var found bool
	for _, s := range spans {
		if s.Name() != observability.SpanLLMRequest {
			continue
		}
		found = true
		if s.Status().Code != codes.Error {
			t.Errorf("span status code = %v, want %v", s.Status().Code, codes.Error)
		}
		var gotErrEvent bool
		for _, ev := range s.Events() {
			if ev.Name == "exception" {
				gotErrEvent = true
			}
		}
		if !gotErrEvent {
			t.Errorf("expected exception event on %s span", observability.SpanLLMRequest)
		}
	}
	if !found {
		t.Fatalf("missing %s span", observability.SpanLLMRequest)
	}
}

func TestTracingProvider_GenerateStreamSuccessLeavesErrorTypeUnset(t *testing.T) {
	p, sr := newRecordedProviders()
	messages := []schema.Message{{Role: schema.RoleUser, Content: "hi"}}

	tp, err := observability.NewTracingProvider(&midStreamProvider{
		chunks: []schema.StreamChunk{
			{Type: schema.StreamChunkTextDelta, Delta: "ok"},
			{Type: schema.StreamChunkDone, Message: &schema.Message{Role: schema.RoleAssistant, Content: "ok"}},
		},
	}, p, "gpt-4o")
	if err != nil {
		t.Fatalf("NewTracingProvider: %v", err)
	}

	ch, err := tp.GenerateStream(context.Background(), messages, nil)
	if err != nil {
		t.Fatalf("GenerateStream: %v", err)
	}
	for range ch {
	}

	for _, attrs := range spanAttrs(sr.Ended(), observability.SpanLLMRequest) {
		if _, ok := attrs["error.type"]; ok {
			t.Errorf("unexpected error.type on successful stream: %v", attrs)
		}
	}
}
