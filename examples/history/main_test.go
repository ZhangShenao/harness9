package main

import (
	"bytes"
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
	if !strings.Contains(out, "turn 2 history messages: 2\n") {
		t.Fatalf("missing history message count in output:\n%s", out)
	}
}

func TestRunRecordsSecondTurnMessages(t *testing.T) {
	var buf bytes.Buffer
	provider := &historyProvider{}
	if err := runWithProvider(&buf, provider); err != nil {
		t.Fatalf("runWithProvider() error = %v", err)
	}

	provider.mu.Lock()
	requests := provider.requests
	provider.mu.Unlock()
	if len(requests) != 2 {
		t.Fatalf("recorded %d requests, want 2", len(requests))
	}

	type message struct {
		role    harness9.Role
		content string
	}
	withoutSystem := func(messages []harness9.Message) []message {
		var got []message
		for _, m := range messages {
			if m.Role != harness9.RoleSystem {
				got = append(got, message{role: m.Role, content: m.Content})
			}
		}
		return got
	}
	tests := []struct {
		name string
		got  []harness9.Message
		want []message
	}{
		{
			name: "first turn",
			got:  requests[0],
			want: []message{
				{harness9.RoleUser, "My project is called Orbit."},
			},
		},
		{
			name: "second turn",
			got:  requests[1],
			want: []message{
				{harness9.RoleUser, "My project is called Orbit."},
				{harness9.RoleAssistant, "Noted. I will remember that your project is called Orbit."},
				{harness9.RoleUser, "What is my project called?"},
			},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := withoutSystem(tt.got)
			if len(got) != len(tt.want) {
				t.Fatalf("recorded %d conversation messages, want %d: %+v", len(got), len(tt.want), got)
			}
			for i := range tt.want {
				if got[i] != tt.want[i] {
					t.Errorf("message %d = %+v, want %+v", i, got[i], tt.want[i])
				}
			}
		})
	}
}
