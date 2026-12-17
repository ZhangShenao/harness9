// Command concurrent-sessions shows one Agent serving overlapping sessions.
//
// Each Agent.Run call keeps the history, context, and run id of that call.
// Sessions can sit inside Provider.Generate at the same time; a session sees
// only the messages passed to its own Run.
//
// The provider is in-process and deterministic, so this runs without an API key:
//
//	go run ./examples/concurrent-sessions
package main

import (
	"context"
	"errors"
	"fmt"
	"io"
	"log"
	"os"
	"strings"
	"sync"
	"time"

	"github.com/ZhangShenao/harness9/v2"
)

func main() {
	if err := run(os.Stdout); err != nil {
		log.Fatal(err)
	}
}

// sessionProvider answers from the history of the call it is serving.
// It blocks until two Generate calls overlap, which is what makes the
// concurrent part of the example observable.
type sessionProvider struct {
	mu         sync.Mutex
	inflight   int
	overlapped bool
	release    chan struct{}
}

func newSessionProvider() *sessionProvider {
	return &sessionProvider{release: make(chan struct{})}
}

func (p *sessionProvider) Generate(
	ctx context.Context,
	messages []harness9.Message,
	_ []harness9.ToolDefinition,
) (*harness9.Message, *harness9.Usage, error) {
	p.mu.Lock()
	p.inflight++
	if p.inflight >= 2 && !p.overlapped {
		p.overlapped = true
		close(p.release)
	}
	p.mu.Unlock()

	select {
	case <-ctx.Done():
		return nil, nil, ctx.Err()
	case <-p.release:
	}

	reply, err := replyForSession(messages)
	if err != nil {
		return nil, nil, err
	}
	return &harness9.Message{
		Role:    harness9.RoleAssistant,
		Content: reply,
	}, &harness9.Usage{InputTokens: 8, OutputTokens: 4}, nil
}

func (p *sessionProvider) didOverlap() bool {
	p.mu.Lock()
	defer p.mu.Unlock()
	return p.overlapped
}

func replyForSession(messages []harness9.Message) (string, error) {
	var billing, support bool
	for _, msg := range messages {
		if strings.Contains(msg.Content, "invoice 1042") {
			billing = true
		}
		if strings.Contains(msg.Content, "ticket 88") {
			support = true
		}
	}
	switch {
	case billing && support:
		return "", errors.New("session history leaked across runs")
	case billing:
		return "billing: invoice 1042", nil
	case support:
		return "support: ticket 88", nil
	default:
		return "", errors.New("session history was not delivered to the provider")
	}
}

type sessionSpec struct {
	name    string
	history []harness9.Message
}

func run(w io.Writer) error {
	provider := newSessionProvider()
	agent, err := harness9.New(
		provider,
		harness9.WithModel("example"),
		harness9.WithSystemPrompt("Answer from the history of this session only."),
	)
	if err != nil {
		return fmt.Errorf("create agent: %w", err)
	}

	sessions := []sessionSpec{
		{
			name: "billing",
			history: []harness9.Message{
				{Role: harness9.RoleUser, Content: "We are looking at invoice 1042."},
				{Role: harness9.RoleAssistant, Content: "Acknowledged invoice 1042."},
			},
		},
		{
			name: "support",
			history: []harness9.Message{
				{Role: harness9.RoleUser, Content: "We are looking at ticket 88."},
				{Role: harness9.RoleAssistant, Content: "Acknowledged ticket 88."},
			},
		},
	}

	results := make([]*harness9.RunResult, len(sessions))
	errs := make([]error, len(sessions))
	var wg sync.WaitGroup
	for i, session := range sessions {
		wg.Add(1)
		go func() {
			defer wg.Done()
			ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
			defer cancel()
			results[i], errs[i] = agent.Run(ctx, "Which record is this session working on?", session.history...)
		}()
	}
	wg.Wait()

	for i, session := range sessions {
		if errs[i] != nil {
			return fmt.Errorf("%s session: %w", session.name, errs[i])
		}
		if results[i] == nil || results[i].Output == "" {
			return fmt.Errorf("%s session returned no output", session.name)
		}
		fmt.Fprintf(w, "%s session: %s\n", session.name, results[i].Output)
		fmt.Fprintf(w, "%s events: %s\n", session.name, eventTypes(results[i].Events))
	}

	billingID := results[0].Events[0].RunID
	supportID := results[1].Events[0].RunID
	if billingID == "" || supportID == "" || billingID == supportID {
		return fmt.Errorf("run ids = %q and %q, want two distinct ids", billingID, supportID)
	}
	fmt.Fprintln(w, "distinct runs: true")
	if !provider.didOverlap() {
		return errors.New("sessions did not overlap inside Generate")
	}
	fmt.Fprintln(w, "concurrent: overlapped")
	return nil
}

func eventTypes(events []harness9.Event) string {
	parts := make([]string, len(events))
	for i, ev := range events {
		parts[i] = string(ev.Type)
	}
	return strings.Join(parts, " ")
}
