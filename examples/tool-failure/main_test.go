package main

import (
	"bytes"
	"testing"
)

func TestToolFailure(t *testing.T) {
	var buf bytes.Buffer
	if err := run(&buf); err != nil {
		t.Fatal(err)
	}
	const want = `events: task.started model.finished model.usage tool.started tool.completed model.finished model.usage tool.started tool.completed text.delta model.finished model.usage run.completed
tool divide is_error=true output="Error executing divide: division by zero"
tool divide is_error=false output="5"
run.completed turns=3 output="10 / 2 = 5"
`
	if got := buf.String(); got != want {
		t.Fatalf("output:\n%s\nwant:\n%s", got, want)
	}
}
