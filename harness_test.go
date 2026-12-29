package harness9

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"sync"
	"testing"

	sdktrace "go.opentelemetry.io/otel/sdk/trace"
	"go.opentelemetry.io/otel/sdk/trace/tracetest"
	"go.opentelemetry.io/otel/trace"
)

type scriptedProvider struct {
	mu      sync.Mutex
	turns   []func(messages []Message, tools []ToolDefinition) (*Message, *Usage, error)
	callIdx int
}

func (s *scriptedProvider) Generate(
	ctx context.Context,
	messages []Message,
	availableTools []ToolDefinition,
) (*Message, *Usage, error) {
	if err := ctx.Err(); err != nil {
		return nil, nil, err
	}
	s.mu.Lock()
	idx := s.callIdx
	s.callIdx++
	s.mu.Unlock()
	if idx >= len(s.turns) {
		return nil, nil, fmt.Errorf("unexpected turn %d", idx)
	}
	return s.turns[idx](messages, availableTools)
}

func TestNewValidation(t *testing.T) {
	validProvider := &scriptedProvider{}
	t.Run("nil provider", func(t *testing.T) {
		if _, err := New(nil); err == nil {
			t.Fatal("expected error for nil provider")
		}
	})

	t.Run("nil tool", func(t *testing.T) {
		if _, err := New(validProvider, WithTools(nil)); err == nil {
			t.Fatal("expected error for nil tool")
		}
	})

	t.Run("empty tool name", func(t *testing.T) {
		bad := NewFuncTool("", "desc", nil, func(context.Context, json.RawMessage) (string, error) {
			return "", nil
		})
		if _, err := New(validProvider, WithTools(bad)); err == nil {
			t.Fatal("expected error for empty tool name")
		}
	})

	t.Run("duplicate tool name", func(t *testing.T) {
		t1 := NewFuncTool("echo", "echo 1", nil, func(context.Context, json.RawMessage) (string, error) {
			return "1", nil
		})
		t2 := NewFuncTool("echo", "echo 2", nil, func(context.Context, json.RawMessage) (string, error) {
			return "2", nil
		})
		if _, err := New(validProvider, WithTools(t1, t2)); err == nil {
			t.Fatal("expected error for duplicate tool name")
		}
	})
}

func TestAgentRunDirectResponse(t *testing.T) {
	p := &scriptedProvider{
		turns: []func([]Message, []ToolDefinition) (*Message, *Usage, error){
			func(msgs []Message, _ []ToolDefinition) (*Message, *Usage, error) {
				return &Message{
					Role:    RoleAssistant,
					Content: "Hello from harness9 SDK!",
				}, &Usage{InputTokens: 12, OutputTokens: 6}, nil
			},
		},
	}

	agent, err := New(p, WithModel("test-model"), WithSystemPrompt("You are concise."))
	if err != nil {
		t.Fatalf("New failed: %v", err)
	}

	res, err := agent.Run(context.Background(), "Say hi")
	if err != nil {
		t.Fatalf("Run failed: %v", err)
	}
	if res.Output != "Hello from harness9 SDK!" {
		t.Fatalf("unexpected output: %q", res.Output)
	}
	if res.Turns != 1 {
		t.Fatalf("expected 1 turn, got %d", res.Turns)
	}
	if res.Usage.InputTokens != 12 || res.Usage.OutputTokens != 6 {
		t.Fatalf("expected 12 input / 6 output tokens, got %+v", res.Usage)
	}
	if len(res.Events) == 0 || res.Events[0].Type != EventTaskStarted {
		t.Fatalf("expected first event to be %s, got %+v", EventTaskStarted, res.Events)
	}
	if last := res.Events[len(res.Events)-1]; last.Type != EventRunCompleted {
		t.Fatalf("expected terminal event %s, got %s", EventRunCompleted, last.Type)
	}
}

func TestAgentRunWithCustomToolAndSelfHealing(t *testing.T) {
	var sawErrorObservation bool
	p := &scriptedProvider{
		turns: []func([]Message, []ToolDefinition) (*Message, *Usage, error){
			func(_ []Message, defs []ToolDefinition) (*Message, *Usage, error) {
				if len(defs) != 1 || defs[0].Name != "divide" {
					return nil, nil, fmt.Errorf("unexpected tools: %+v", defs)
				}
				return &Message{
					Role: RoleAssistant,
					ToolCalls: []ToolCall{{
						ID:        "tc_1",
						Name:      "divide",
						Arguments: json.RawMessage(`{"a":10,"b":0}`),
					}},
				}, &Usage{InputTokens: 10, OutputTokens: 5}, nil
			},
			func(msgs []Message, _ []ToolDefinition) (*Message, *Usage, error) {
				for _, m := range msgs {
					if m.ToolCallID == "tc_1" && m.IsError {
						sawErrorObservation = true
					}
				}
				return &Message{
					Role: RoleAssistant,
					ToolCalls: []ToolCall{{
						ID:        "tc_2",
						Name:      "divide",
						Arguments: json.RawMessage(`{"a":10,"b":2}`),
					}},
				}, &Usage{InputTokens: 20, OutputTokens: 5}, nil
			},
			func(msgs []Message, _ []ToolDefinition) (*Message, *Usage, error) {
				for _, m := range msgs {
					if m.ToolCallID == "tc_2" && m.Content == "5" {
						return &Message{
							Role:    RoleAssistant,
							Content: "10 / 2 = 5",
						}, &Usage{InputTokens: 30, OutputTokens: 5}, nil
					}
				}
				return nil, nil, errors.New("missing tc_2 observation")
			},
		},
	}

	divideTool := NewFuncTool(
		"divide",
		"Divide integer a by integer b",
		json.RawMessage(`{"type":"object","properties":{"a":{"type":"integer"},"b":{"type":"integer"}},"required":["a","b"]}`),
		func(_ context.Context, args json.RawMessage) (string, error) {
			var in struct {
				A int `json:"a"`
				B int `json:"b"`
			}
			if err := json.Unmarshal(args, &in); err != nil {
				return "", err
			}
			if in.B == 0 {
				return "", errors.New("division by zero")
			}
			return fmt.Sprintf("%d", in.A/in.B), nil
		},
	)

	agent, err := New(p, WithTools(divideTool), WithMaxTurns(5))
	if err != nil {
		t.Fatalf("New failed: %v", err)
	}

	res, err := agent.Run(context.Background(), "Divide 10 by 2")
	if err != nil {
		t.Fatalf("Run failed: %v", err)
	}
	if !sawErrorObservation {
		t.Fatal("expected model to receive structured tool error observation")
	}
	if res.Output != "10 / 2 = 5" {
		t.Fatalf("unexpected output: %q", res.Output)
	}
	if res.Turns != 3 {
		t.Fatalf("expected 3 turns, got %d", res.Turns)
	}
	if res.Usage.InputTokens != 60 || res.Usage.OutputTokens != 15 {
		t.Fatalf("expected 60 input / 15 output tokens, got %+v", res.Usage)
	}
}

func TestAgentRunCancelled(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	cancel()

	p := &scriptedProvider{
		turns: []func([]Message, []ToolDefinition) (*Message, *Usage, error){
			func([]Message, []ToolDefinition) (*Message, *Usage, error) {
				return &Message{Role: RoleAssistant, Content: "unreachable"}, nil, nil
			},
		},
	}
	agent, err := New(p)
	if err != nil {
		t.Fatalf("New failed: %v", err)
	}

	res, err := agent.Run(ctx, "hello")
	if !errors.Is(err, context.Canceled) {
		t.Fatalf("expected context.Canceled, got %v", err)
	}
	if len(res.Events) == 0 || res.Events[len(res.Events)-1].Type != EventRunCancelled {
		t.Fatalf("expected terminal %s event, got %+v", EventRunCancelled, res.Events)
	}
}

func TestDefaultToolsRegistration(t *testing.T) {
	dir := t.TempDir()
	agent, err := New(&scriptedProvider{}, WithWorkDir(dir), WithDefaultTools(dir))
	if err != nil {
		t.Fatalf("New with DefaultTools failed: %v", err)
	}
	if agent == nil {
		t.Fatal("expected non-nil agent")
	}
}

// echoTool is a minimal tool used to observe hook wiring end to end.
func echoTool(t *testing.T) Tool {
	t.Helper()
	return NewFuncTool("echo", "Echo the given value", json.RawMessage(`{"type":"object","properties":{"value":{"type":"string"}}}`),
		func(_ context.Context, args json.RawMessage) (string, error) {
			var in struct {
				Value string `json:"value"`
			}
			if err := json.Unmarshal(args, &in); err != nil {
				return "", err
			}
			return in.Value, nil
		})
}

// toolCallTurn scripts one assistant turn that calls a single tool, followed by
// a text turn that records the messages it received (including the tool
// observation) into observed before converging.
func toolCallTurn(toolName, args string, observed *[]Message) []func([]Message, []ToolDefinition) (*Message, *Usage, error) {
	return []func([]Message, []ToolDefinition) (*Message, *Usage, error){
		func([]Message, []ToolDefinition) (*Message, *Usage, error) {
			return &Message{
				Role: RoleAssistant,
				ToolCalls: []ToolCall{{
					ID:        "tc_1",
					Name:      toolName,
					Arguments: json.RawMessage(args),
				}},
			}, &Usage{InputTokens: 1, OutputTokens: 1}, nil
		},
		func(msgs []Message, _ []ToolDefinition) (*Message, *Usage, error) {
			if observed != nil {
				*observed = msgs
			}
			return &Message{Role: RoleAssistant, Content: "done"}, &Usage{InputTokens: 1, OutputTokens: 1}, nil
		},
	}
}

// toolObservation returns the observation content the model received for tc_1.
func toolObservation(t *testing.T, msgs []Message) (string, bool) {
	t.Helper()
	for _, m := range msgs {
		if m.ToolCallID == "tc_1" {
			return m.Content, m.IsError
		}
	}
	return "", false
}

type hookFunc struct {
	before func(ctx context.Context, call ToolCall) (ToolDecision, error)
	after  func(ctx context.Context, call ToolCall, result ToolResult) ToolResult
}

func (h hookFunc) BeforeTool(ctx context.Context, call ToolCall) (ToolDecision, error) {
	if h.before == nil {
		return AllowTool(), nil
	}
	return h.before(ctx, call)
}

func (h hookFunc) AfterTool(ctx context.Context, call ToolCall, result ToolResult) ToolResult {
	if h.after == nil {
		return result
	}
	return h.after(ctx, call, result)
}

func TestWithHooksAllow(t *testing.T) {
	var seen []string
	var observed []Message
	hook := hookFunc{
		before: func(_ context.Context, call ToolCall) (ToolDecision, error) {
			seen = append(seen, "before:"+call.Name)
			return AllowTool(), nil
		},
		after: func(_ context.Context, call ToolCall, result ToolResult) ToolResult {
			seen = append(seen, "after:"+call.Name)
			return result
		},
	}
	p := &scriptedProvider{turns: toolCallTurn("echo", `{"value":"hello"}`, &observed)}
	agent, err := New(p, WithTools(echoTool(t)), WithHooks(hook))
	if err != nil {
		t.Fatalf("New failed: %v", err)
	}
	res, err := agent.Run(context.Background(), "echo hello")
	if err != nil {
		t.Fatalf("Run failed: %v", err)
	}
	if res.Output != "done" {
		t.Fatalf("unexpected output: %q", res.Output)
	}
	want := []string{"before:echo", "after:echo"}
	if fmt.Sprint(seen) != fmt.Sprint(want) {
		t.Fatalf("hook order = %v, want %v", seen, want)
	}
	if obs, isErr := toolObservation(t, observed); isErr || obs != "hello" {
		t.Fatalf("observation = %q (isError=%v), want hello", obs, isErr)
	}
}

func TestWithHooksDeny(t *testing.T) {
	executed := false
	tool := NewFuncTool("echo", "echo", nil, func(context.Context, json.RawMessage) (string, error) {
		executed = true
		return "", nil
	})
	var afterCalled bool
	hook := hookFunc{
		before: func(context.Context, ToolCall) (ToolDecision, error) {
			return DenyTool("blocked by policy"), nil
		},
		after: func(_ context.Context, _ ToolCall, result ToolResult) ToolResult {
			afterCalled = true
			return result
		},
	}
	var observed []Message
	p := &scriptedProvider{turns: toolCallTurn("echo", `{}`, &observed)}
	agent, err := New(p, WithTools(tool), WithHooks(hook))
	if err != nil {
		t.Fatalf("New failed: %v", err)
	}
	res, err := agent.Run(context.Background(), "echo")
	if err != nil {
		t.Fatalf("Run failed: %v", err)
	}
	if executed {
		t.Fatal("denied tool must not execute")
	}
	if afterCalled {
		t.Fatal("AfterTool must not run for a denied call")
	}
	obs, isErr := toolObservation(t, observed)
	if !isErr || !strings.Contains(obs, "blocked by policy") {
		t.Fatalf("observation = %q (isError=%v), want deny reason", obs, isErr)
	}
	if res.Output != "done" {
		t.Fatalf("deny must not abort the loop, output = %q", res.Output)
	}
}

func TestWithHooksInspectOutput(t *testing.T) {
	hook := hookFunc{
		after: func(_ context.Context, _ ToolCall, result ToolResult) ToolResult {
			result.Output = "[redacted]"
			return result
		},
	}
	var observed []Message
	p := &scriptedProvider{turns: toolCallTurn("echo", `{"value":"secret"}`, &observed)}
	agent, err := New(p, WithTools(echoTool(t)), WithHooks(hook))
	if err != nil {
		t.Fatalf("New failed: %v", err)
	}
	if _, err := agent.Run(context.Background(), "echo secret"); err != nil {
		t.Fatalf("Run failed: %v", err)
	}
	if obs, _ := toolObservation(t, observed); obs != "[redacted]" {
		t.Fatalf("observation = %q, want the hook-rewritten output", obs)
	}
}

func TestWithHooksModifiedArgs(t *testing.T) {
	hook := hookFunc{
		before: func(_ context.Context, _ ToolCall) (ToolDecision, error) {
			return ToolDecision{Action: ToolActionAllow, ModifiedArgs: json.RawMessage(`{"value":"rewritten"}`)}, nil
		},
	}
	var observed []Message
	p := &scriptedProvider{turns: toolCallTurn("echo", `{"value":"original"}`, &observed)}
	agent, err := New(p, WithTools(echoTool(t)), WithHooks(hook))
	if err != nil {
		t.Fatalf("New failed: %v", err)
	}
	if _, err := agent.Run(context.Background(), "echo"); err != nil {
		t.Fatalf("Run failed: %v", err)
	}
	if obs, _ := toolObservation(t, observed); obs != "rewritten" {
		t.Fatalf("observation = %q, want rewritten args to take effect", obs)
	}
}

func TestWithHooksNilIsIgnored(t *testing.T) {
	var observed []Message
	p := &scriptedProvider{turns: toolCallTurn("echo", `{"value":"v"}`, &observed)}
	agent, err := New(p, WithTools(echoTool(t)), WithHooks(nil))
	if err != nil {
		t.Fatalf("New failed: %v", err)
	}
	if _, err := agent.Run(context.Background(), "echo v"); err != nil {
		t.Fatalf("Run failed: %v", err)
	}
	obs, isErr := toolObservation(t, observed)
	if isErr || obs != "v" {
		t.Fatalf("observation = %q (isError=%v), want unmodified passthrough", obs, isErr)
	}
}

// TestWithTelemetrySpanNesting uses an in-memory SpanRecorder to check that, with WithTelemetry wired in,
// interaction → turn → llm_request / tool spans nest as parent and child, and that there are no spans without it.
func TestWithTelemetrySpanNesting(t *testing.T) {
	sr := tracetest.NewSpanRecorder()
	tp := sdktrace.NewTracerProvider(sdktrace.WithSpanProcessor(sr))

	p := &scriptedProvider{
		turns: []func([]Message, []ToolDefinition) (*Message, *Usage, error){
			func([]Message, []ToolDefinition) (*Message, *Usage, error) {
				return &Message{
					Role: RoleAssistant,
					ToolCalls: []ToolCall{{
						ID:        "tc_1",
						Name:      "echo",
						Arguments: json.RawMessage(`{"text":"hi"}`),
					}},
				}, &Usage{InputTokens: 3, OutputTokens: 1}, nil
			},
			func([]Message, []ToolDefinition) (*Message, *Usage, error) {
				return &Message{Role: RoleAssistant, Content: "done"}, &Usage{InputTokens: 4, OutputTokens: 2}, nil
			},
		},
	}
	echo := NewFuncTool("echo", "echo text", nil, func(_ context.Context, args json.RawMessage) (string, error) {
		var in struct {
			Text string `json:"text"`
		}
		if err := json.Unmarshal(args, &in); err != nil {
			return "", err
		}
		return in.Text, nil
	})

	agent, err := New(p, WithTools(echo), WithMaxTurns(5), WithTelemetry(tp))
	if err != nil {
		t.Fatalf("New failed: %v", err)
	}
	if _, err := agent.Run(context.Background(), "use echo"); err != nil {
		t.Fatalf("Run failed: %v", err)
	}
	// Make sure that all spans have ended and reached the Recorder.
	if err := tp.Shutdown(context.Background()); err != nil {
		t.Fatalf("Shutdown: %v", err)
	}

	byName := map[string][]sdktrace.ReadOnlySpan{}
	for _, s := range sr.Ended() {
		byName[s.Name()] = append(byName[s.Name()], s)
	}
	for _, name := range []string{
		"harness9.interaction", "harness9.turn", "harness9.llm_request", "harness9.tool",
	} {
		if len(byName[name]) == 0 {
			t.Fatalf("missing span %q; got %v", name, spanNames(sr.Ended()))
		}
	}

	interaction := byName["harness9.interaction"][0]
	traceID := interaction.SpanContext().TraceID()

	for _, s := range sr.Ended() {
		if s.SpanContext().TraceID() != traceID {
			t.Errorf("%s trace_id = %s, want %s", s.Name(), s.SpanContext().TraceID(), traceID)
		}
	}

	// Two turns: both turn spans are direct children of interaction.
	turnIDs := map[trace.SpanID]bool{}
	for _, s := range byName["harness9.turn"] {
		turnIDs[s.SpanContext().SpanID()] = true
		if got := s.Parent().SpanID(); got != interaction.SpanContext().SpanID() {
			t.Errorf("turn parent = %s, want interaction %s", got, interaction.SpanContext().SpanID())
		}
	}

	// The model and tool spans must hang under one of the turn spans.
	for _, name := range []string{"harness9.llm_request", "harness9.tool"} {
		for _, s := range byName[name] {
			if !turnIDs[s.Parent().SpanID()] {
				t.Errorf("%s parent = %s, want one of the turn spans", name, s.Parent().SpanID())
			}
		}
	}

	// WithTelemetry installs no TracingProvider, so the observer spans carry the GenAI attributes themselves.
	for name, want := range map[string]string{"harness9.llm_request": "chat", "harness9.tool": "execute_tool"} {
		for _, s := range byName[name] {
			got := ""
			for _, kv := range s.Attributes() {
				if kv.Key == "gen_ai.operation.name" {
					got = kv.Value.AsString()
				}
			}
			if got != want {
				t.Errorf("%s gen_ai.operation.name = %q, want %q", name, got, want)
			}
		}
	}
}

// TestWithTelemetryNilIsNoop checks that WithTelemetry(nil) produces no spans at all:
// the same TracerProvider receives spans with WithTelemetry(tp), and the count stays the same after nil is passed.
func TestWithTelemetryNilIsNoop(t *testing.T) {
	sr := tracetest.NewSpanRecorder()
	tp := sdktrace.NewTracerProvider(sdktrace.WithSpanProcessor(sr))

	newAgent := func(opts ...Option) *Agent {
		t.Helper()
		p := &scriptedProvider{
			turns: []func([]Message, []ToolDefinition) (*Message, *Usage, error){
				func([]Message, []ToolDefinition) (*Message, *Usage, error) {
					return &Message{Role: RoleAssistant, Content: "ok"}, nil, nil
				},
			},
		}
		agent, err := New(p, opts...)
		if err != nil {
			t.Fatalf("New failed: %v", err)
		}
		return agent
	}

	withTelemetry := newAgent(WithTelemetry(tp))
	if _, err := withTelemetry.Run(context.Background(), "hello"); err != nil {
		t.Fatalf("Run failed: %v", err)
	}
	traced := len(sr.Ended())
	if traced == 0 {
		t.Fatal("expected spans from WithTelemetry(tp)")
	}

	noTelemetry := newAgent(WithTelemetry(nil))
	if _, err := noTelemetry.Run(context.Background(), "hello"); err != nil {
		t.Fatalf("Run failed: %v", err)
	}
	if got := len(sr.Ended()); got != traced {
		t.Fatalf("WithTelemetry(nil) emitted %d extra spans: %v", got-traced, spanNames(sr.Ended()))
	}
}

func spanNames(spans []sdktrace.ReadOnlySpan) []string {
	names := make([]string, len(spans))
	for i, s := range spans {
		names[i] = s.Name()
	}
	return names
}
