// Command chat is an interactive multi-turn CLI built on the public harness9
// Go SDK. It keeps the conversation in a history slice, streams assistant
// text (content and thinking separately), shows tool and token-usage events,
// and cancels the in-flight turn on Ctrl+C. Type /quit or press Ctrl+C at the
// prompt to exit.
//
// Required environment variables (same as examples/quickstart):
//
//	OPENAI_API_KEY   API key for the OpenAI-compatible endpoint
//	OPENAI_BASE_URL  Endpoint base URL, e.g. https://api.openai.com/v1
//	LLM_MODEL        Model name, e.g. gpt-4o-mini
//
// Run with:
//
//	OPENAI_API_KEY=... OPENAI_BASE_URL=https://api.openai.com/v1 LLM_MODEL=gpt-4o-mini \
//	  go run ./examples/chat
package main

import (
	"bufio"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"os"
	"os/signal"
	"strings"
	"sync"
	"time"

	"github.com/ZhangShenao/harness9/v2"
)

func main() {
	model := os.Getenv("LLM_MODEL")
	p, err := harness9.NewProviderFromEnv(model)
	if err != nil {
		log.Fatalf("create provider: %v", err)
	}

	agent, err := harness9.New(
		p,
		harness9.WithModel(model),
		harness9.WithTools(currentTimeTool()),
		harness9.WithMaxTurns(10),
	)
	if err != nil {
		log.Fatalf("create agent: %v", err)
	}

	// turnCancel is non-nil only while a turn is running. Ctrl+C cancels the
	// turn if one is running; otherwise it exits the program.
	var (
		mu         sync.Mutex
		turnCancel context.CancelFunc
	)
	sigs := make(chan os.Signal, 1)
	signal.Notify(sigs, os.Interrupt)
	defer signal.Stop(sigs)
	go func() {
		for range sigs {
			mu.Lock()
			cancel := turnCancel
			mu.Unlock()
			if cancel == nil {
				fmt.Fprintln(os.Stderr, "\nbye")
				os.Exit(0)
			}
			fmt.Fprintln(os.Stderr, "\n[interrupt] cancelling turn...")
			cancel()
		}
	}()

	var history []harness9.Message
	scanner := bufio.NewScanner(os.Stdin)
	fmt.Fprintln(os.Stderr, "harness9 chat. Type /quit or press Ctrl+C to exit.")
	for {
		fmt.Fprint(os.Stderr, "\nyou> ")
		if !scanner.Scan() {
			break
		}
		line := strings.TrimSpace(scanner.Text())
		if line == "" {
			continue
		}
		if line == "/quit" {
			break
		}

		ctx, cancel := context.WithCancel(context.Background())
		mu.Lock()
		turnCancel = cancel
		mu.Unlock()

		var reply strings.Builder
		fmt.Print("\nassistant> ")
		err := agent.RunStream(ctx, line, func(ev harness9.Event) {
			handleEvent(ev, &reply)
		}, history...)

		mu.Lock()
		turnCancel = nil
		mu.Unlock()
		cancel()
		fmt.Println()

		switch {
		case err == nil:
			history = appendTurn(history, line, reply.String())
		case errors.Is(err, context.Canceled):
			fmt.Fprintln(os.Stderr, "[cancelled] this turn was not added to history")
		default:
			fmt.Fprintf(os.Stderr, "[error] %v\n", err)
		}
	}
	if err := scanner.Err(); err != nil {
		log.Fatalf("read input: %v", err)
	}
}

// handleEvent renders one SDK event. Assistant content goes to stdout and is
// also accumulated in reply so it can be stored in history; thinking text,
// tool badges, and usage go to stderr.
func handleEvent(ev harness9.Event, reply *strings.Builder) {
	switch ev.Type {
	case harness9.EventTextDelta:
		d, ok := ev.Data.(harness9.TextDeltaData)
		if !ok {
			return
		}
		if d.Kind == harness9.TextKindThinking {
			fmt.Fprintf(os.Stderr, "\x1b[2m%s\x1b[0m", d.Text)
			return
		}
		fmt.Print(d.Text)
		reply.WriteString(d.Text)
	case harness9.EventToolStarted:
		if d, ok := ev.Data.(harness9.ToolStartedData); ok {
			fmt.Fprintf(os.Stderr, "\n[tool] %s running...\n", d.Name)
		}
	case harness9.EventToolCompleted:
		if d, ok := ev.Data.(harness9.ToolCompletedData); ok {
			status := "done"
			if d.IsError {
				status = "error"
			}
			fmt.Fprintf(os.Stderr, "[tool] %s %s (%dms)\n", d.Name, status, d.DurationMs)
		}
	case harness9.EventModelUsage:
		if d, ok := ev.Data.(harness9.ModelUsageData); ok {
			fmt.Fprintf(os.Stderr, "\n[usage] turn %d: in=%d out=%d total=%d\n",
				d.Turn, d.InputTokens, d.OutputTokens, d.TotalTokens)
		}
	}
}

// appendTurn returns history extended with one user message and the assistant
// reply. Both are appended together so user/assistant alternation holds.
func appendTurn(history []harness9.Message, user, assistant string) []harness9.Message {
	return append(history,
		harness9.Message{Role: harness9.RoleUser, Content: user},
		harness9.Message{Role: harness9.RoleAssistant, Content: assistant},
	)
}

// currentTimeTool gives the model a simple local tool so tool badges appear.
func currentTimeTool() harness9.Tool {
	return harness9.NewFuncTool(
		"current_time",
		"Returns the current UTC timestamp in RFC3339 format.",
		nil,
		func(_ context.Context, _ json.RawMessage) (string, error) {
			return time.Now().UTC().Format(time.RFC3339), nil
		},
	)
}
