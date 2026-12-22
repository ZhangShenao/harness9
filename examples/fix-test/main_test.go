package main

import (
	"os/exec"
	"strings"
	"testing"
)

func TestFixTest(t *testing.T) {
	if _, err := exec.LookPath("bash"); err != nil {
		t.Skip("the built-in bash tool requires bash")
	}
	var output strings.Builder
	if err := run(&output); err != nil {
		t.Fatal(err)
	}
	rest := output.String()
	for _, want := range []string{
		"bash\n", "got 15, want 36", "FAIL: TestTotal",
		"read_file\n", "return price + qty",
		"edit_file\n", "return price * qty",
		"bash\n", "PASS: TestTotal",
		`run.completed turns=5 output="TestTotal passed. Total(12, 3) = 36"`,
	} {
		_, after, ok := strings.Cut(rest, want)
		if !ok {
			t.Fatalf("missing or out of order: %q\n%s", want, output.String())
		}
		rest = after
	}
}
