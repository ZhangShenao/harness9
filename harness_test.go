package harness9

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"sync"
	"testing"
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
