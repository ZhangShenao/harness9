// Command fix-test runs a failing Go test, fixes one line and verifies the fix.
// The provider is scripted. The SDK's bash, read_file and edit_file tools are real.
package main

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"log"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/ZhangShenao/harness9/v2"
)

func main() {
	if err := run(os.Stdout); err != nil {
		log.Fatal(err)
	}
}

func run(w io.Writer) error {
	dir, err := os.MkdirTemp("", "harness9-cart-*")
	if err != nil {
		return err
	}
	defer os.RemoveAll(dir)

	for name, content := range map[string]string{
		"go.mod": "module cart\n\ngo 1.25\n",
		"cart.go": `package cart

func Total(price, qty int) int {
	return price + qty
}
`,
		"cart_test.go": `package cart

import "testing"

func TestTotal(t *testing.T) {
	if got := Total(12, 3); got != 36 {
		t.Fatalf("got %d, want 36", got)
	}
}
`,
	} {
		if err := os.WriteFile(filepath.Join(dir, name), []byte(content), 0600); err != nil {
			return err
		}
	}

	// The working directory is not a sandbox. Only run the fixed command below.
	agent, err := harness9.New(repairProvider{}, harness9.WithWorkDir(dir),
		harness9.WithDefaultTools(dir), harness9.WithMaxTurns(5),
		harness9.WithToolTimeout(time.Minute))
	if err != nil {
		return err
	}
	result, err := agent.Run(context.Background(), "Fix the failing TestTotal without changing the test.")
	if err != nil {
		return err
	}
	for _, event := range result.Events {
		switch data := event.Data.(type) {
		case harness9.ToolCompletedData:
			fmt.Fprintf(w, "%s\n%s\n\n", data.Name, strings.TrimSpace(data.Output))
		case harness9.RunCompletedData:
			fmt.Fprintf(w, "run.completed turns=%d output=%q\n", data.Turns, data.Output)
			return nil
		}
	}
	return fmt.Errorf("run ended without run.completed")
}

type repairProvider struct{}

// Generate checks each observation before deciding what to call next.
func (repairProvider) Generate(_ context.Context, messages []harness9.Message, _ []harness9.ToolDefinition) (*harness9.Message, *harness9.Usage, error) {
	const test = `{"command":"GOWORK=off go test -v ."}`
	last := messages[len(messages)-1]
	reply := &harness9.Message{Role: harness9.RoleAssistant}
	call := func(id, tool, args string) {
		reply.ToolCalls = []harness9.ToolCall{{ID: id, Name: tool, Arguments: json.RawMessage(args)}}
	}
	switch {
	case last.ToolCallID == "":
		call("reproduce", "bash", test)
	case last.ToolCallID == "reproduce" && strings.Contains(last.Content, "got 15, want 36"):
		call("inspect", "read_file", `{"path":"cart.go"}`)
	case last.ToolCallID == "inspect" && !last.IsError && strings.Contains(last.Content, "return price + qty"):
		call("patch", "edit_file", `{"path":"cart.go","source_text":"price + qty","target_text":"price * qty"}`)
	case last.ToolCallID == "patch" && !last.IsError:
		call("verify", "bash", test)
	case last.ToolCallID == "verify" && !last.IsError && strings.Contains(last.Content, "\nPASS\n"):
		reply.Content = "TestTotal passed. Total(12, 3) = 36"
	default:
		return nil, nil, fmt.Errorf("unexpected result for %s: %s", last.ToolCallID, last.Content)
	}
	return reply, nil, nil
}
