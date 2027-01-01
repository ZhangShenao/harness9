// Command history shows how to run a multi-turn conversation with the public
// harness9 Go SDK by passing earlier messages through the history argument of
// Agent.Run.
//
// The provider is in-process and deterministic, so this runs without an API key:
//
//	go run ./examples/history
package main

import (
	"context"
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

// historyProvider records every message slice it receives and uses prior
// conversation history to answer follow-up questions deterministically.
type historyProvider struct {
	mu       sync.Mutex
	requests [][]harness9.Message
}

func (p *historyProvider) Generate(
	ctx context.Context,
	messages []harness9.Message,
	_ []harness9.ToolDefinition,
) (*harness9.Message, *harness9.Usage, error) {
	if err := ctx.Err(); err != nil {
		return nil, nil, err
	}

	snapshot := append([]harness9.Message(nil), messages...)
	p.mu.Lock()
	p.requests = append(p.requests, snapshot)
	turn := len(p.requests)
	p.mu.Unlock()

	usage := &harness9.Usage{InputTokens: 10 * turn, OutputTokens: 8}
	if turn == 1 {
		return &harness9.Message{
			Role:    harness9.RoleAssistant,
			Content: "Noted. I will remember that your project is called Orbit.",
		}, usage, nil
	}

	project := findProjectName(messages)
	if project == "" {
		return &harness9.Message{
			Role:    harness9.RoleAssistant,
			Content: "I do not see a project name in the conversation history.",
		}, usage, nil
	}

	return &harness9.Message{
		Role:    harness9.RoleAssistant,
		Content: fmt.Sprintf("Your project is called %s (found across %d messages).", project, len(messages)),
	}, usage, nil
}

func findProjectName(messages []harness9.Message) string {
	const prefix = "My project is called "
	for _, m := range messages {
		if m.Role != harness9.RoleUser {
			continue
		}
		if idx := strings.Index(m.Content, prefix); idx >= 0 {
			rest := strings.TrimSpace(m.Content[idx+len(prefix):])
			return strings.TrimRight(rest, ".!?")
		}
	}
	return ""
}

func run(w io.Writer) error {
	provider := &historyProvider{}
	agent, err := harness9.New(provider, harness9.WithModel("example"))
	if err != nil {
		return fmt.Errorf("create agent: %w", err)
	}

	var history []harness9.Message

	turn1Prompt := "My project is called Orbit."
	res1, err := agent.Run(context.Background(), turn1Prompt, history...)
	if err != nil {
		return fmt.Errorf("turn 1: %w", err)
	}
	fmt.Fprintf(w, "turn 1 user: %s\n", turn1Prompt)
	fmt.Fprintf(w, "turn 1 assistant: %s\n", res1.Output)

	history = append(history,
		harness9.Message{Role: harness9.RoleUser, Content: turn1Prompt},
		harness9.Message{Role: harness9.RoleAssistant, Content: res1.Output},
	)

	turn2Prompt := "What is my project called?"
	res2, err := agent.Run(context.Background(), turn2Prompt, history...)
	if err != nil {
		return fmt.Errorf("turn 2: %w", err)
	}
	fmt.Fprintf(w, "turn 2 user: %s\n", turn2Prompt)
	fmt.Fprintf(w, "turn 2 assistant: %s\n", res2.Output)
	return nil
}
