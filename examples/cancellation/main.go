// Command cancellation shows how Agent.Run honors context cancellation.
//
// An already-cancelled context ends the run before the model is called.
// Cancelling while a tool is executing is forwarded to that tool; the tool's
// error is reported, and the run still terminates with context.Canceled and
// a single run.cancelled event.
//
// The provider is in-process and deterministic, so this runs without an API key:
//
//	go run ./examples/cancellation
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
	"sync"
	"sync/atomic"
	"time"

	"github.com/ZhangShenao/harness9/v2"
)

func main() {
	if err := run(os.Stdout); err != nil {
		log.Fatal(err)
	}
}

func run(w io.Writer) error {
	if err := showAlreadyCancelled(w); err != nil {
		return err
	}
	fmt.Fprintln(w)
	return showCancelDuringTool(w)
}

// countingProvider records Generate calls. A cancelled context should keep
// the count at zero because the engine returns before streaming a turn.
type countingProvider struct {
	calls atomic.Int32
}

func (p *countingProvider) Generate(
	ctx context.Context,
	_ []harness9.Message,
	_ []harness9.ToolDefinition,
) (*harness9.Message, *harness9.Usage, error) {
	p.calls.Add(1)
	if err := ctx.Err(); err != nil {
		return nil, nil, err
	}
	return &harness9.Message{Role: harness9.RoleAssistant, Content: "should not run"}, nil, nil
}

func showAlreadyCancelled(w io.Writer) error {
	ctx, cancel := context.WithCancel(context.Background())
	cancel()

	provider := &countingProvider{}
	agent, err := harness9.New(provider, harness9.WithModel("example"))
	if err != nil {
		return fmt.Errorf("create agent: %w", err)
	}

	res, err := agent.Run(ctx, "Summarize the repository.")
	if !errors.Is(err, context.Canceled) {
		return fmt.Errorf("already cancelled run: %v", err)
	}

	fmt.Fprintf(w, "already cancelled: %v\n", err)
	fmt.Fprintf(w, "provider calls: %d\n", provider.calls.Load())
	fmt.Fprintf(w, "events: %s\n", eventTypes(res.Events))
	reason, err := cancelledReason(res.Events)
	if err != nil {
		return err
	}
	fmt.Fprintf(w, "reason: %s\n", reason)
	if provider.calls.Load() != 0 {
		return fmt.Errorf("provider calls = %d, want 0", provider.calls.Load())
	}
	return nil
}

// lookupProvider asks for slow_lookup once. A second call means the run kept
// going after cancellation.
type lookupProvider struct {
	mu sync.Mutex
	n  int
}

func (p *lookupProvider) Generate(
	ctx context.Context,
	_ []harness9.Message,
	_ []harness9.ToolDefinition,
) (*harness9.Message, *harness9.Usage, error) {
	if err := ctx.Err(); err != nil {
		return nil, nil, err
	}
	p.mu.Lock()
	p.n++
	n := p.n
	p.mu.Unlock()
	if n > 1 {
		return nil, nil, errors.New("model called after the tool was cancelled")
	}
	return &harness9.Message{
		Role: harness9.RoleAssistant,
		ToolCalls: []harness9.ToolCall{{
			ID:        "call_lookup",
			Name:      "slow_lookup",
			Arguments: json.RawMessage(`{"id":"42"}`),
		}},
	}, &harness9.Usage{InputTokens: 5, OutputTokens: 3}, nil
}

func showCancelDuringTool(w io.Writer) error {
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	started := make(chan struct{})
	var startOnce sync.Once
	tool := harness9.NewFuncTool(
		"slow_lookup",
		"Looks up a record. Returns when the context is cancelled.",
		json.RawMessage(`{"type":"object","properties":{"id":{"type":"string"}},"required":["id"]}`),
		func(ctx context.Context, _ json.RawMessage) (string, error) {
			startOnce.Do(func() { close(started) })
			<-ctx.Done()
			return "", ctx.Err()
		},
	)

	agent, err := harness9.New(
		&lookupProvider{},
		harness9.WithModel("example"),
		harness9.WithTools(tool),
		harness9.WithMaxTurns(3),
	)
	if err != nil {
		return fmt.Errorf("create agent: %w", err)
	}

	go func() {
		timer := time.NewTimer(5 * time.Second)
		defer timer.Stop()
		select {
		case <-started:
			cancel()
		case <-timer.C:
			cancel()
		}
	}()

	res, err := agent.Run(ctx, "Look up customer 42.")
	if !errors.Is(err, context.Canceled) {
		return fmt.Errorf("cancel during tool: %v", err)
	}

	fmt.Fprintf(w, "cancelled during tool: %v\n", err)
	fmt.Fprintf(w, "events: %s\n", eventTypes(res.Events))
	var toolLine string
	for _, ev := range res.Events {
		if ev.Type != harness9.EventToolCompleted {
			continue
		}
		data, ok := ev.Data.(harness9.ToolCompletedData)
		if !ok {
			return fmt.Errorf("tool.completed payload %T", ev.Data)
		}
		toolLine = fmt.Sprintf("tool %s is_error=%t output=%q", data.Name, data.IsError, data.Output)
	}
	if toolLine == "" {
		return errors.New("missing tool.completed after cancellation")
	}
	fmt.Fprintln(w, toolLine)
	reason, err := cancelledReason(res.Events)
	if err != nil {
		return err
	}
	fmt.Fprintf(w, "reason: %s\n", reason)
	if toolLine != `tool slow_lookup is_error=true output="Error executing slow_lookup: context canceled"` {
		return fmt.Errorf("tool observation = %s", toolLine)
	}
	return nil
}

func cancelledReason(events []harness9.Event) (string, error) {
	if len(events) == 0 || events[len(events)-1].Type != harness9.EventRunCancelled {
		return "", fmt.Errorf("terminal event = %s, want %s", eventTypes(events), harness9.EventRunCancelled)
	}
	data, ok := events[len(events)-1].Data.(harness9.RunCancelledData)
	if !ok {
		return "", fmt.Errorf("run.cancelled payload %T", events[len(events)-1].Data)
	}
	if data.Reason == "" {
		return "", errors.New("run.cancelled reason is empty")
	}
	return data.Reason, nil
}

func eventTypes(events []harness9.Event) string {
	parts := make([]string, len(events))
	for i, ev := range events {
		parts[i] = string(ev.Type)
	}
	return strings.Join(parts, " ")
}
