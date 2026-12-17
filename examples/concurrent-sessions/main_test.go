package main

import (
	"bytes"
	"testing"
)

func TestConcurrentSessions(t *testing.T) {
	var buf bytes.Buffer
	if err := run(&buf); err != nil {
		t.Fatal(err)
	}
	const want = `billing session: billing: invoice 1042
billing events: task.started text.delta model.finished model.usage run.completed
support session: support: ticket 88
support events: task.started text.delta model.finished model.usage run.completed
distinct runs: true
concurrent: overlapped
`
	if got := buf.String(); got != want {
		t.Fatalf("output:\n%s\nwant:\n%s", got, want)
	}
}
