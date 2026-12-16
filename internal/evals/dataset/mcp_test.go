package dataset

import (
	"context"
	"encoding/json"
	"errors"
	"strings"
	"testing"

	"github.com/ZhangShenao/harness9/v2/internal/evals"
	"github.com/ZhangShenao/harness9/v2/internal/schema"
	"github.com/ZhangShenao/harness9/v2/internal/tools"
)

func runMCPCase(t *testing.T, c *evals.Case) {
	t.Helper()
	result := evals.RunCase(context.Background(), c)
	if result.RunError != nil {
		t.Fatalf("eval case %q returned an unexpected run error: %v", c.ID, result.RunError)
	}
	if !result.Passed {
		t.Fatalf("eval case %q failed: %v", c.ID, result.Failures)
	}
}

func findMCPObservation(messages []schema.Message, callID string) (schema.Message, bool) {
	for _, message := range messages {
		if message.ToolCallID == callID {
			return message, true
		}
	}
	return schema.Message{}, false
}

func TestMCPEvalRoutesToolCallAndArguments(t *testing.T) {
	evals.SetupHermeticEnv(t)

	const (
		toolName = "mcp__cloud_provider__list_resources"
		callID   = "mcp-list-1"
		args     = `{"region":"ap-southeast-1"}`
	)
	var gotArgs json.RawMessage
	adapter := tools.NewMCPToolAdapter(
		"cloud-provider",
		"list-resources",
		"List cloud resources",
		json.RawMessage(`{"type":"object","properties":{"region":{"type":"string"}}}`),
		func(_ context.Context, input json.RawMessage) (string, error) {
			gotArgs = append(json.RawMessage(nil), input...)
			return "resource-list", nil
		},
	)
	provider := evals.NewScriptedProvider(
		evals.ScriptedTurn{ToolCalls: []schema.ToolCall{evals.MakeToolCall(callID, toolName, args)}},
		evals.ScriptedTurn{Text: "The cloud provider returned the resource list."},
	)

	runMCPCase(t, &evals.Case{
		ID:              "mcp/tool_routing",
		Category:        "mcp",
		Prompt:          "List resources in the requested region.",
		Provider:        provider,
		AdditionalTools: []tools.BaseTool{adapter},
		Assertions: []evals.Assertion{
			&evals.ToolCalledAssertion{ToolName: toolName},
			&evals.NoErrorAssertion{},
		},
	})
	if string(gotArgs) != args {
		t.Fatalf("MCP caller received %s, want %s", gotArgs, args)
	}

	calls := provider.Calls()
	if len(calls) != 2 {
		t.Fatalf("provider calls = %d, want 2", len(calls))
	}
	var definitionFound bool
	for _, definition := range calls[0].Tools {
		if definition.Name == toolName {
			definitionFound = true
			if !strings.Contains(definition.Description, "List cloud resources") {
				t.Errorf("MCP tool description = %q", definition.Description)
			}
		}
	}
	if !definitionFound {
		t.Fatalf("MCP tool %q was not exposed to the provider", toolName)
	}
	observation, ok := findMCPObservation(calls[1].Messages, callID)
	if !ok {
		t.Fatal("successful MCP tool observation was not returned to the provider")
	}
	if observation.IsError || observation.Content != "resource-list" {
		t.Errorf("successful observation = %+v, want content resource-list and IsError=false", observation)
	}
}

func TestMCPEvalPropagatesStructuredToolError(t *testing.T) {
	evals.SetupHermeticEnv(t)

	const (
		toolName = "mcp__inventory__list_resources"
		callID   = "mcp-error-1"
	)
	adapter := tools.NewMCPToolAdapter(
		"inventory", "list-resources", "List inventory resources", nil,
		func(context.Context, json.RawMessage) (string, error) {
			return "", errors.New("upstream unavailable")
		},
	)
	provider := evals.NewScriptedProvider(
		evals.ScriptedTurn{ToolCalls: []schema.ToolCall{evals.MakeToolCall(callID, toolName, `{}`)}},
		evals.ScriptedTurn{Text: "The inventory service is unavailable."},
	)

	runMCPCase(t, &evals.Case{
		ID:              "mcp/structured_error",
		Category:        "mcp",
		Prompt:          "List inventory resources.",
		Provider:        provider,
		AdditionalTools: []tools.BaseTool{adapter},
		Assertions: []evals.Assertion{
			&evals.ToolCalledAssertion{ToolName: toolName},
			&evals.NoErrorAssertion{},
		},
	})

	calls := provider.Calls()
	if len(calls) != 2 {
		t.Fatalf("provider calls = %d, want 2", len(calls))
	}
	observation, ok := findMCPObservation(calls[1].Messages, callID)
	if !ok {
		t.Fatal("failed MCP tool observation was not returned to the provider")
	}
	if !observation.IsError {
		t.Fatalf("failed MCP observation IsError = false, want true: %+v", observation)
	}
	if !strings.Contains(observation.Content, "upstream unavailable") {
		t.Errorf("failed MCP observation = %q, want upstream error", observation.Content)
	}
}

func TestMCPEvalFallsBackAfterToolFailure(t *testing.T) {
	evals.SetupHermeticEnv(t)

	const (
		primaryName  = "mcp__primary__lookup"
		fallbackName = "mcp__cache__lookup"
	)
	var fallbackCalls int
	primary := tools.NewMCPToolAdapter(
		"primary", "lookup", "Look up the authoritative resource", nil,
		func(context.Context, json.RawMessage) (string, error) {
			return "", errors.New("primary provider unavailable")
		},
	)
	fallback := tools.NewMCPToolAdapter(
		"cache", "lookup", "Look up a cached resource", nil,
		func(context.Context, json.RawMessage) (string, error) {
			fallbackCalls++
			return "cached-resource", nil
		},
	)
	provider := evals.NewScriptedProvider(
		evals.ScriptedTurn{ToolCalls: []schema.ToolCall{evals.MakeToolCall("mcp-primary-1", primaryName, `{}`)}},
		evals.ScriptedTurn{ToolCalls: []schema.ToolCall{evals.MakeToolCall("mcp-cache-1", fallbackName, `{}`)}},
		evals.ScriptedTurn{Text: "The primary lookup failed, so I used the cached result."},
	)

	runMCPCase(t, &evals.Case{
		ID:              "mcp/fallback_after_failure",
		Category:        "mcp",
		Prompt:          "Look up the resource, using the cache if the primary provider fails.",
		Provider:        provider,
		AdditionalTools: []tools.BaseTool{primary, fallback},
		Assertions: []evals.Assertion{
			&evals.ToolCalledAssertion{ToolName: primaryName},
			&evals.ToolCalledAssertion{ToolName: fallbackName},
			&evals.NoErrorAssertion{},
			&evals.OutputContainsAssertion{Expected: "cached result"},
		},
	})
	if fallbackCalls != 1 {
		t.Fatalf("fallback MCP caller invoked %d times, want 1", fallbackCalls)
	}

	calls := provider.Calls()
	if len(calls) != 3 {
		t.Fatalf("provider calls = %d, want 3", len(calls))
	}
	observation, ok := findMCPObservation(calls[1].Messages, "mcp-primary-1")
	if !ok || !observation.IsError {
		t.Fatalf("primary failure observation = %+v, found=%v; want IsError=true", observation, ok)
	}
	fallbackObservation, ok := findMCPObservation(calls[2].Messages, "mcp-cache-1")
	if !ok || fallbackObservation.IsError || fallbackObservation.Content != "cached-resource" {
		t.Fatalf("fallback observation = %+v, found=%v; want successful cached-resource result", fallbackObservation, ok)
	}
}
