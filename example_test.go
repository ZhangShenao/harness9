package harness9_test

import (
	"context"
	"fmt"
	"log"

	"github.com/ZhangShenao/harness9/v2"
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
