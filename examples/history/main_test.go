package main

import (
	"bytes"
	"context"
	"strings"
	"testing"

	"github.com/ZhangShenao/harness9/v2"
)

func TestRunPassesHistoryAcrossTurns(t *testing.T) {
	var buf bytes.Buffer
	if err := run(&buf); err != nil {
		t.Fatalf("run() error = %v", err)
	}

	out := buf.String()
	if !strings.Contains(out, "turn 1 assistant: Noted. I will remember that your project is called Orbit.") {
		t.Fatalf("missing turn 1 reply in output:\n%s", out)
	}
	if !strings.Contains(out, "turn 2 assistant: Your project is called Orbit") {
		t.Fatalf("turn 2 reply did not recall project name from history:\n%s", out)
	}
}

func TestSecondTurnReceivesPriorMessagesInOrder(t *testing.T) {
	provider := &historyProvider{}
	agent, err := harness9.New(provider, harness9.WithModel("example"))
	if err != nil {
		t.Fatalf("harness9.New() error = %v", err)
	}

	firstPrompt := "My project is called Orbit."
	res1, err := agent.Run(context.Background(), firstPrompt)
	if err != nil {
		t.Fatalf("turn 1 error = %v", err)
	}

	history := []harness9.Message{
		{Role: harness9.RoleUser, Content: firstPrompt},
		{Role: harness9.RoleAssistant, Content: res1.Output},
	}
	secondPrompt := "What is my project called?"
	res2, err := agent.Run(context.Background(), secondPrompt, history...)
	if err != nil {
		t.Fatalf("turn 2 error = %v", err)
	}

	if len(provider.requests) != 2 {
		t.Fatalf("provider requests = %d, want 2", len(provider.requests))
	}
	secondReq := provider.requests[1]
	if len(secondReq) < 3 {
		t.Fatalf("second request had %d messages, want at least 3 (history + new prompt)", len(secondReq))
	}

	// Verify the prior user and assistant messages precede the second user prompt.
	var userIdx, assistantIdx, followUpIdx = -1, -1, -1
	for i, m := range secondReq {
		switch {
		case m.Role == harness9.RoleUser && m.Content == firstPrompt:
			userIdx = i
		case m.Role == harness9.RoleAssistant && m.Content == res1.Output:
			assistantIdx = i
		case m.Role == harness9.RoleUser && m.Content == secondPrompt:
			followUpIdx = i
		}
	}
	if userIdx < 0 || assistantIdx < 0 || followUpIdx < 0 {
		t.Fatalf("missing expected messages in second request: userIdx=%d assistantIdx=%d followUpIdx=%d", userIdx, assistantIdx, followUpIdx)
	}
	if !(userIdx < assistantIdx && assistantIdx < followUpIdx) {
		t.Fatalf("unexpected message order: userIdx=%d assistantIdx=%d followUpIdx=%d", userIdx, assistantIdx, followUpIdx)
	}
	if !strings.Contains(res2.Output, "Orbit") {
		t.Fatalf("turn 2 output = %q, want it to contain Orbit", res2.Output)
	}
}
