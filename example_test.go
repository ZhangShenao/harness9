package harness9_test

import (
	"context"
	"encoding/json"
	"fmt"
	"log"
	"sort"

	"github.com/ZhangShenao/harness9/v2"
	sdktrace "go.opentelemetry.io/otel/sdk/trace"
	"go.opentelemetry.io/otel/sdk/trace/tracetest"
)

// echoProvider makes these examples runnable without credentials or a network.
type echoProvider struct{}

func (echoProvider) Generate(_ context.Context, messages []harness9.Message, _ []harness9.ToolDefinition) (*harness9.Message, *harness9.Usage, error) {
	prompt := messages[len(messages)-1].Content
	return &harness9.Message{Role: harness9.RoleAssistant, Content: prompt}, nil, nil
}

func ExampleAgent_Run() {
	agent, err := harness9.New(echoProvider{})
	if err != nil {
		log.Fatal(err)
	}
	result, err := agent.Run(context.Background(), "Hello, Go!")
	if err != nil {
		log.Fatal(err)
	}
	fmt.Println(result.Output, result.Turns)
	// Output: Hello, Go! 1
}

func ExampleNewFuncTool() {
	tool := harness9.NewFuncTool(
		"echo",
		"Returns the given text unchanged.",
		[]byte(`{"type":"object","properties":{"text":{"type":"string"}},"required":["text"]}`),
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
	out, err := tool.Execute(context.Background(), json.RawMessage(`{"text":"hi!"}`))
	if err != nil {
		log.Fatal(err)
	}
	fmt.Println(tool.Name(), out)
	// Output: echo hi!
}

func ExampleAgent_RunStream() {
	agent, err := harness9.New(echoProvider{})
	if err != nil {
		log.Fatal(err)
	}
	err = agent.RunStream(context.Background(), "Hello, stream!", func(event harness9.Event) {
		if delta, ok := event.Data.(harness9.TextDeltaData); ok && delta.Kind == harness9.TextKindContent {
			fmt.Print(delta.Text)
		}
	})
	if err != nil {
		log.Fatal(err)
	}
	// Output: Hello, stream!
}

type denyDeleteHook struct{}

func (denyDeleteHook) BeforeTool(_ context.Context, call harness9.ToolCall) (harness9.ToolDecision, error) {
	if call.Name == "delete_file" {
		return harness9.DenyTool("delete_file is blocked by policy"), nil
	}
	return harness9.AllowTool(), nil
}

func (denyDeleteHook) AfterTool(_ context.Context, _ harness9.ToolCall, result harness9.ToolResult) harness9.ToolResult {
	return result
}

type hookExampleProvider struct{ turn int }

func (p *hookExampleProvider) Generate(
	_ context.Context,
	_ []harness9.Message,
	_ []harness9.ToolDefinition,
) (*harness9.Message, *harness9.Usage, error) {
	p.turn++
	if p.turn == 1 {
		return &harness9.Message{
			Role: harness9.RoleAssistant,
			ToolCalls: []harness9.ToolCall{{
				ID:        "delete",
				Name:      "delete_file",
				Arguments: json.RawMessage(`{"path":"notes.txt"}`),
			}},
		}, nil, nil
	}
	return &harness9.Message{Role: harness9.RoleAssistant, Content: "delete denied"}, nil, nil
}

func ExampleWithHooks() {
	executed := false
	deleteTool := harness9.NewFuncTool(
		"delete_file",
		"Deletes a file.",
		nil,
		func(_ context.Context, _ json.RawMessage) (string, error) {
			executed = true
			return "deleted", nil
		},
	)
	agent, err := harness9.New(
		&hookExampleProvider{},
		harness9.WithTools(deleteTool),
		harness9.WithHooks(denyDeleteHook{}),
		harness9.WithMaxTurns(3),
	)
	if err != nil {
		log.Fatal(err)
	}
	result, err := agent.Run(context.Background(), "Delete notes.txt.")
	if err != nil {
		log.Fatal(err)
	}
	fmt.Printf("tool executed: %v\nanswer: %s\n", executed, result.Output)
	// Output:
	// tool executed: false
	// answer: delete denied
}

func ExampleWithTelemetry() {
	recorder := tracetest.NewSpanRecorder()
	tp := sdktrace.NewTracerProvider(sdktrace.WithSpanProcessor(recorder))
	agent, err := harness9.New(
		echoProvider{},
		harness9.WithTelemetry(tp),
	)
	if err != nil {
		log.Fatal(err)
	}
	if _, err := agent.Run(context.Background(), "telemetry"); err != nil {
		log.Fatal(err)
	}
	if err := tp.Shutdown(context.Background()); err != nil {
		log.Fatal(err)
	}
	spans := recorder.Ended()
	names := make([]string, 0, len(spans))
	for _, span := range spans {
		names = append(names, span.Name())
	}
	sort.Strings(names)
	fmt.Println(names)
	// Output: [harness9.interaction harness9.llm_request harness9.turn]
}
