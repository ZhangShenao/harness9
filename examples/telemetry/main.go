// Command telemetry shows how to observe an embedded Agent with OpenTelemetry
// using harness9.WithTelemetry and an in-memory span recorder.
//
// In the public Go SDK, WithTelemetry attaches spans through the engine
// observer rather than wrapping the provider in TracingProvider, so the
// emitted model-call span is harness9.llm_request.
//
// The provider is in-process and deterministic, so this runs without an API key:
//
//	go run ./examples/telemetry
package main

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"log"
	"os"
	"sync"

	sdktrace "go.opentelemetry.io/otel/sdk/trace"
	"go.opentelemetry.io/otel/sdk/trace/tracetest"

	"github.com/ZhangShenao/harness9/v2"
)

func main() {
	if err := run(os.Stdout); err != nil {
		log.Fatal(err)
	}
}

type staticProvider struct {
	mu    sync.Mutex
	calls int
}

func (p *staticProvider) Generate(
	_ context.Context,
	_ []harness9.Message,
	_ []harness9.ToolDefinition,
) (*harness9.Message, *harness9.Usage, error) {
	p.mu.Lock()
	p.calls++
	n := p.calls
	p.mu.Unlock()

	if n == 1 {
		return &harness9.Message{
			Role: harness9.RoleAssistant,
			ToolCalls: []harness9.ToolCall{{
				ID:        "call_echo",
				Name:      "echo",
				Arguments: json.RawMessage(`{"text":"hello"}`),
			}},
		}, &harness9.Usage{InputTokens: 6, OutputTokens: 3}, nil
	}
	return &harness9.Message{
		Role:    harness9.RoleAssistant,
		Content: "Echoed hello.",
	}, &harness9.Usage{InputTokens: 8, OutputTokens: 4}, nil
}

func run(w io.Writer) error {
	recorder := tracetest.NewSpanRecorder()
	tp := sdktrace.NewTracerProvider(sdktrace.WithSpanProcessor(recorder))

	echoTool := harness9.NewFuncTool(
		"echo",
		"Returns the supplied text.",
		nil,
		func(_ context.Context, args json.RawMessage) (string, error) {
			var in struct {
				Text string `json:"text"`
			}
			if err := json.Unmarshal(args, &in); err != nil {
				return "", err
			}
			return in.Text, nil
		},
	)

	agent, err := harness9.New(
		&staticProvider{},
		harness9.WithModel("example"),
		harness9.WithTools(echoTool),
		harness9.WithMaxTurns(5),
		harness9.WithTelemetry(tp),
	)
	if err != nil {
		return fmt.Errorf("create agent: %w", err)
	}

	res, err := agent.Run(context.Background(), "Echo hello.")
	if err != nil {
		return fmt.Errorf("run agent: %w", err)
	}
	if err := tp.Shutdown(context.Background()); err != nil {
		return fmt.Errorf("shutdown tracer provider: %w", err)
	}

	fmt.Fprintf(w, "answer: %s\n", res.Output)
	for _, s := range recorder.Ended() {
		fmt.Fprintf(w, "span: %s\n", s.Name())
	}
	return nil
}
