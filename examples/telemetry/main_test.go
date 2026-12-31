package main

import (
	"bytes"
	"strings"
	"testing"
)

func TestTelemetryExample(t *testing.T) {
	var buf bytes.Buffer
	if err := run(&buf); err != nil {
		t.Fatal(err)
	}
	out := buf.String()

	if !strings.Contains(out, "answer: Echoed hello.\n") {
		t.Fatalf("missing expected answer in output:\n%s", out)
	}

	for _, want := range []string{
		"span: harness9.interaction\n",
		"span: harness9.turn\n",
		"span: harness9.llm_request\n",
		"span: harness9.tool\n",
	} {
		if !strings.Contains(out, want) {
			t.Fatalf("missing %q in output:\n%s", want, out)
		}
	}
}
