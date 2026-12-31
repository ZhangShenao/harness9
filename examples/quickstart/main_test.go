package main

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/ZhangShenao/harness9/v2"
)

// scriptedProvider calls current_time first, then answers with the tool output.
type scriptedProvider struct {
	toolOutput string
}

func (p *scriptedProvider) Generate(
	ctx context.Context,
	messages []harness9.Message,
	_ []harness9.ToolDefinition,
) (*harness9.Message, *harness9.Usage, error) {
	if err := ctx.Err(); err != nil {
		return nil, nil, err
	}
	for _, msg := range messages {
		if msg.ToolCallID == "call_time" {
			p.toolOutput = msg.Content
			return &harness9.Message{
				Role:    harness9.RoleAssistant,
				Content: "It is " + msg.Content + " UTC.",
			}, &harness9.Usage{InputTokens: 12, OutputTokens: 8}, nil
		}
	}
	return &harness9.Message{
		Role: harness9.RoleAssistant,
		ToolCalls: []harness9.ToolCall{{
			ID:        "call_time",
			Name:      "current_time",
			Arguments: json.RawMessage(`{}`),
		}},
	}, &harness9.Usage{InputTokens: 10, OutputTokens: 5}, nil
}

func TestQuickstartRunsToolAndStreamsText(t *testing.T) {
	p := &scriptedProvider{}
	var stdout, stderr bytes.Buffer
	if err := run(context.Background(), &stdout, &stderr, p, "example"); err != nil {
		t.Fatal(err)
	}

	if p.toolOutput == "" {
		t.Fatal("custom tool current_time did not run")
	}
	ts, err := time.Parse(time.RFC3339, p.toolOutput)
	if err != nil {
		t.Fatalf("tool output = %q, want RFC3339: %v", p.toolOutput, err)
	}
	if !ts.Equal(ts.UTC()) {
		t.Fatalf("tool output = %q, want UTC", p.toolOutput)
	}

	wantOut := fmt.Sprintf("It is %s UTC.\n", p.toolOutput)
	if got := stdout.String(); got != wantOut {
		t.Fatalf("stdout = %q, want %q", got, wantOut)
	}
	if got := stderr.String(); !strings.Contains(got, "[tool] running current_time...") {
		t.Fatalf("stderr = %q, want tool line", got)
	}
}
