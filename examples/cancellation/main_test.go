package main

import (
	"bytes"
	"testing"
)

func TestCancellation(t *testing.T) {
	var buf bytes.Buffer
	if err := run(&buf); err != nil {
		t.Fatal(err)
	}
	const want = `already cancelled: context canceled
provider calls: 0
events: task.started run.cancelled
reason: 任务已取消

cancelled during tool: context canceled
events: task.started model.finished model.usage tool.started tool.completed run.cancelled
tool slow_lookup is_error=true output="Error executing slow_lookup: context canceled"
reason: 任务已取消
`
	if got := buf.String(); got != want {
		t.Fatalf("output:\n%s\nwant:\n%s", got, want)
	}
}
