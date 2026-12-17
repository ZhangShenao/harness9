// Command tool-failure shows what a custom tool error does to a run.
//
// NewFuncTool returns that error to the engine. The engine records it as a
// tool.completed event with is_error set, and hands the same text back to
// Provider.Generate as an observation (Message.IsError). The run stays open,
// so the model can call the tool again with corrected arguments and finish
// with run.completed.
//
// The provider is in-process and deterministic, so this runs without an API key:
//
//	go run ./examples/tool-failure
package main

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log"
	"os"
	"strings"

	"github.com/ZhangShenao/harness9/v2"
)

func main() {
	if err := run(os.Stdout); err != nil {
		log.Fatal(err)
	}
}

// retryProvider calls divide with a zero divisor first. Once that observation
// comes back with IsError, it retries with a non-zero divisor, then answers.
type retryProvider struct{}

func (retryProvider) Generate(
	ctx context.Context,
	messages []harness9.Message,
	_ []harness9.ToolDefinition,
) (*harness9.Message, *harness9.Usage, error) {
	if err := ctx.Err(); err != nil {
		return nil, nil, err
	}
	if content, isErr, ok := observation(messages, "call_div_ok"); ok && !isErr && content == "5" {
		return &harness9.Message{
			Role:    harness9.RoleAssistant,
			Content: "10 / 2 = 5",
		}, &harness9.Usage{InputTokens: 12, OutputTokens: 6}, nil
	}
	if _, isErr, ok := observation(messages, "call_div"); ok && isErr {
		return &harness9.Message{
			Role: harness9.RoleAssistant,
			ToolCalls: []harness9.ToolCall{{
				ID:        "call_div_ok",
				Name:      "divide",
				Arguments: json.RawMessage(`{"a":10,"b":2}`),
			}},
		}, &harness9.Usage{InputTokens: 11, OutputTokens: 5}, nil
	}
	return &harness9.Message{
		Role: harness9.RoleAssistant,
		ToolCalls: []harness9.ToolCall{{
			ID:        "call_div",
			Name:      "divide",
			Arguments: json.RawMessage(`{"a":10,"b":0}`),
		}},
	}, &harness9.Usage{InputTokens: 10, OutputTokens: 5}, nil
}

func observation(messages []harness9.Message, toolCallID string) (string, bool, bool) {
	for _, msg := range messages {
		if msg.ToolCallID == toolCallID {
			return msg.Content, msg.IsError, true
		}
	}
	return "", false, false
}

func divide(_ context.Context, args json.RawMessage) (string, error) {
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
}

func run(w io.Writer) error {
	tool := harness9.NewFuncTool(
		"divide",
		"Divide integer a by integer b.",
		json.RawMessage(`{"type":"object","properties":{"a":{"type":"integer"},"b":{"type":"integer"}},"required":["a","b"]}`),
		divide,
	)
	agent, err := harness9.New(
		retryProvider{},
		harness9.WithModel("example"),
		harness9.WithTools(tool),
		harness9.WithMaxTurns(4),
	)
	if err != nil {
		return fmt.Errorf("create agent: %w", err)
	}

	res, err := agent.Run(context.Background(), "What is 10 divided by 2?")
	if err != nil {
		return fmt.Errorf("run: %w", err)
	}

	fmt.Fprintf(w, "events: %s\n", eventTypes(res.Events))
	var toolLines []string
	for _, ev := range res.Events {
		if ev.Type != harness9.EventToolCompleted {
			continue
		}
		data, ok := ev.Data.(harness9.ToolCompletedData)
		if !ok {
			return fmt.Errorf("tool.completed payload %T", ev.Data)
		}
		line := fmt.Sprintf("tool %s is_error=%t output=%q", data.Name, data.IsError, data.Output)
		toolLines = append(toolLines, line)
		fmt.Fprintln(w, line)
	}
	if len(res.Events) == 0 || res.Events[len(res.Events)-1].Type != harness9.EventRunCompleted {
		return fmt.Errorf("terminal event = %s, want %s", eventTypes(res.Events), harness9.EventRunCompleted)
	}
	done, ok := res.Events[len(res.Events)-1].Data.(harness9.RunCompletedData)
	if !ok {
		return fmt.Errorf("run.completed payload %T", res.Events[len(res.Events)-1].Data)
	}
	fmt.Fprintf(w, "run.completed turns=%d output=%q\n", done.Turns, done.Output)

	wantTools := []string{
		`tool divide is_error=true output="Error executing divide: division by zero"`,
		`tool divide is_error=false output="5"`,
	}
	if strings.Join(toolLines, "\n") != strings.Join(wantTools, "\n") {
		return fmt.Errorf("tool observations:\n%s", strings.Join(toolLines, "\n"))
	}
	if done.Turns != 3 || done.Output != "10 / 2 = 5" {
		return fmt.Errorf("completed turns=%d output=%q", done.Turns, done.Output)
	}
	return nil
}

func eventTypes(events []harness9.Event) string {
	parts := make([]string, len(events))
	for i, ev := range events {
		parts[i] = string(ev.Type)
	}
	return strings.Join(parts, " ")
}
