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
		log.Fatalf("create agent: %v", err)
	}

	err = agent.RunStream(context.Background(), "What time is it in UTC right now?", func(ev harness9.Event) {
		switch ev.Type {
		case harness9.EventTextDelta:
			if d, ok := ev.Data.(harness9.TextDeltaData); ok && d.Kind == harness9.TextKindContent {
				fmt.Print(d.Text)
			}
		case harness9.EventToolStarted:
			if d, ok := ev.Data.(harness9.ToolStartedData); ok {
				fmt.Fprintf(os.Stderr, "\n[tool] running %s...\n", d.Name)
			}
		case harness9.EventRunCompleted:
			fmt.Println()
		}
	})
	if err != nil {
		log.Fatalf("agent run: %v", err)
	}
}
