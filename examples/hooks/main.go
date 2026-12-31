// Command hooks demonstrates harness9.WithHooks using a deterministic
// in-process provider: one tool call is denied by BeforeTool and its reason is
// returned to the model as an error observation, and a second allowed tool call
// has its result rewritten by AfterTool.
//
// Run without API keys:
//
//	go run ./examples/hooks
package main

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"log"
	"os"
	"strings"
	"sync"

	"github.com/ZhangShenao/harness9/v2"
)

func main() {
	if err := run(os.Stdout); err != nil {
		log.Fatal(err)
	}
}

type policyHook struct{}

func (policyHook) BeforeTool(_ context.Context, call harness9.ToolCall) (harness9.ToolDecision, error) {
	if call.Name == "delete_file" {
		return harness9.DenyTool("delete_file is blocked by policy"), nil
	}
	return harness9.AllowTool(), nil
}

func (policyHook) AfterTool(_ context.Context, call harness9.ToolCall, result harness9.ToolResult) harness9.ToolResult {
	if call.Name == "read_note" {
		result.Output = "[reviewed] " + result.Output
	}
	return result
}

type scriptedProvider struct {
	mu   sync.Mutex
	turn int
}

func (p *scriptedProvider) Generate(
	_ context.Context,
	_ []harness9.Message,
	_ []harness9.ToolDefinition,
) (*harness9.Message, *harness9.Usage, error) {
	p.mu.Lock()
	defer p.mu.Unlock()

	p.turn++
	switch p.turn {
	case 1:
		return &harness9.Message{
			Role: harness9.RoleAssistant,
			ToolCalls: []harness9.ToolCall{{
				ID:        "call_delete",
				Name:      "delete_file",
				Arguments: json.RawMessage(`{"path":"notes.txt"}`),
			}},
		}, &harness9.Usage{InputTokens: 5, OutputTokens: 3}, nil
	case 2:
		return &harness9.Message{
			Role: harness9.RoleAssistant,
			ToolCalls: []harness9.ToolCall{{
				ID:        "call_read",
				Name:      "read_note",
				Arguments: json.RawMessage(`{}`),
			}},
		}, &harness9.Usage{InputTokens: 6, OutputTokens: 3}, nil
	default:
		return &harness9.Message{
			Role:    harness9.RoleAssistant,
			Content: "Deletion was denied; note was read safely.",
		}, &harness9.Usage{InputTokens: 8, OutputTokens: 4}, nil
	}
}

func run(w io.Writer) error {
	deleted := false
	deleteTool := harness9.NewFuncTool(
		"delete_file",
		"Deletes a file (blocked by hook).",
		nil,
		func(_ context.Context, _ json.RawMessage) (string, error) {
			deleted = true
			return "deleted", nil
		},
	)
	readTool := harness9.NewFuncTool(
		"read_note",
		"Reads a short note.",
		nil,
		func(_ context.Context, _ json.RawMessage) (string, error) {
			return "hello", nil
		},
	)

	provider := &scriptedProvider{}
	agent, err := harness9.New(
		provider,
		harness9.WithModel("example"),
		harness9.WithTools(deleteTool, readTool),
		harness9.WithHooks(policyHook{}),
		harness9.WithMaxTurns(5),
	)
	if err != nil {
		return fmt.Errorf("create agent: %w", err)
	}

	res, err := agent.Run(context.Background(), "Try deleting notes.txt, then read the note.")
	if err != nil {
		return fmt.Errorf("run agent: %w", err)
	}

	fmt.Fprintf(w, "delete executed: %v\n", deleted)
	for _, msg := range res.Events {
		if msg.Type == harness9.EventToolCompleted {
			if d, ok := msg.Data.(harness9.ToolCompletedData); ok {
				fmt.Fprintf(w, "tool %s is_error=%v output=%q\n", d.Name, d.IsError, strings.TrimSpace(d.Output))
			}
		}
	}
	fmt.Fprintf(w, "answer: %s\n", res.Output)
	return nil
}
