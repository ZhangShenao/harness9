package main

import (
	"bytes"
	"strings"
	"testing"
)

func TestHooksExample(t *testing.T) {
	var buf bytes.Buffer
	if err := run(&buf); err != nil {
		t.Fatal(err)
	}
	out := buf.String()

	for _, want := range []string{
		"delete executed: false\n",
		`tool delete_file is_error=true output="`,
		"delete_file is blocked by policy",
		`tool read_note is_error=false output="[reviewed] hello"`,
		"answer: Deletion was denied; note was read safely.\n",
	} {
		if !strings.Contains(out, want) {
			t.Fatalf("missing %q in output:\n%s", want, out)
		}
	}
}
