package main

import (
	"testing"

	"github.com/ZhangShenao/harness9/v2"
)

func TestAppendTurnAlternatesRoles(t *testing.T) {
	var history []harness9.Message
	history = appendTurn(history, "hi", "hello")
	history = appendTurn(history, "again", "sure")

	want := []struct {
		role    harness9.Role
		content string
	}{
		{harness9.RoleUser, "hi"},
		{harness9.RoleAssistant, "hello"},
		{harness9.RoleUser, "again"},
		{harness9.RoleAssistant, "sure"},
	}
	if len(history) != len(want) {
		t.Fatalf("history length = %d, want %d", len(history), len(want))
	}
	for i, w := range want {
		if history[i].Role != w.role || history[i].Content != w.content {
			t.Errorf("history[%d] = {%s %q}, want {%s %q}",
				i, history[i].Role, history[i].Content, w.role, w.content)
		}
	}
}
