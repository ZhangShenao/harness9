// Command quickstart demonstrates embedding the public harness9 Go SDK
// with a custom tool and real-time event streaming.
//
// Run with:
//
//	OPENAI_API_KEY=... OPENAI_BASE_URL=https://api.openai.com/v1 \
//	  go run ./examples/quickstart
package main

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"log"
	"os"
	"time"

	"github.com/ZhangShenao/harness9/v2"
)

func main() {
	model := os.Getenv("LLM_MODEL")
	p, err := harness9.NewProviderFromEnv(model)
	if err != nil {
		log.Fatalf("create provider: %v", err)
	}
	if err := run(context.Background(), os.Stdout, os.Stderr, p, model); err != nil {
		log.Fatal(err)
	}
}

func run(ctx context.Context, stdout, stderr io.Writer, p harness9.Provider, model string) error {
	timeTool := harness9.NewFuncTool(
		"current_time",
		"Returns the current UTC timestamp in RFC3339 format.",
		nil,
		func(_ context.Context, _ json.RawMessage) (string, error) {
			return time.Now().UTC().Format(time.RFC3339), nil
		},
	)

	agent, err := harness9.New(
		p,
		harness9.WithModel(model),
		harness9.WithTools(timeTool),
		harness9.WithMaxTurns(10),
	)
	if err != nil {
		return fmt.Errorf("create agent: %w", err)
	}

	err = agent.RunStream(ctx, "What time is it in UTC right now?", func(ev harness9.Event) {
		switch ev.Type {
		case harness9.EventTextDelta:
			if d, ok := ev.Data.(harness9.TextDeltaData); ok && d.Kind == harness9.TextKindContent {
				fmt.Fprint(stdout, d.Text)
			}
		case harness9.EventToolStarted:
			if d, ok := ev.Data.(harness9.ToolStartedData); ok {
				fmt.Fprintf(stderr, "\n[tool] running %s...\n", d.Name)
			}
		case harness9.EventRunCompleted:
			fmt.Fprintln(stdout)
		}
	})
	if err != nil {
		return fmt.Errorf("agent run: %w", err)
	}
	return nil
}
