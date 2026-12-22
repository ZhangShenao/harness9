// Package dataset — MCP 适配器边界场景黄金数据集。
//
// 补充 mcp_test.go 已覆盖的“路由 / 结构化错误 / 失败回退”三条主路径，聚焦
// 适配器在失败与并发边界上的行为：工具超时、同名工具跨 Server 路由、
// 非法 inputSchema 的降级、同一 Turn 内并行调用。全部使用 mock MCPCallerFn，
// 不启动任何外部进程、不访问网络。
package dataset

import (
	"context"
	"encoding/json"
	"strings"
	"testing"
	"time"

	"github.com/ZhangShenao/harness9/v2/internal/engine"
	"github.com/ZhangShenao/harness9/v2/internal/evals"
	"github.com/ZhangShenao/harness9/v2/internal/schema"
	"github.com/ZhangShenao/harness9/v2/internal/tools"
)

// TestMCPEvalTimeoutIsStructuredObservation 验证 MCP Server 迟迟不返回时，
// 工具级超时（engine.WithToolTimeout）会以 IsError=true 的 Observation 回传，
// 而不是让整个 ReAct 循环挂起或报错。
func TestMCPEvalTimeoutIsStructuredObservation(t *testing.T) {
	evals.SetupHermeticEnv(t)

	const (
		toolName = "mcp__slow__query"
		callID   = "mcp-timeout-1"
	)
	adapter := tools.NewMCPToolAdapter(
		"slow", "query", "Query a slow MCP server", nil,
		func(ctx context.Context, _ json.RawMessage) (string, error) {
			// 模拟 MCP Server 无响应：阻塞直到引擎的超时取消 context。
			<-ctx.Done()
			return "", ctx.Err()
		},
	)
	provider := evals.NewScriptedProvider(
		evals.ScriptedTurn{ToolCalls: []schema.ToolCall{evals.MakeToolCall(callID, toolName, `{}`)}},
		evals.ScriptedTurn{Text: "The MCP server timed out, so I stopped waiting for it."},
	)

	runMCPCase(t, &evals.Case{
		ID:              "mcp/tool_timeout",
		Category:        "mcp",
		Prompt:          "Query the slow MCP server.",
		Provider:        provider,
		AdditionalTools: []tools.BaseTool{adapter},
		EngineOptions:   []engine.Option{engine.WithToolTimeout(50 * time.Millisecond)},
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
		t.Fatal("timed-out MCP tool observation was not returned to the provider")
	}
	if !observation.IsError {
		t.Fatalf("timed-out MCP observation IsError = false, want true: %+v", observation)
	}
	if !strings.Contains(observation.Content, "deadline exceeded") {
		t.Errorf("timed-out MCP observation = %q, want the context deadline error", observation.Content)
	}
}

// TestMCPEvalRoutesToOwningServer 验证两个 Server 暴露同名工具时，调用只落到
// 名称匹配的那个适配器（mcp__{server}__{tool} 中的 server 段参与路由）。
func TestMCPEvalRoutesToOwningServer(t *testing.T) {
	evals.SetupHermeticEnv(t)

	const (
		primaryName = "mcp__primary__lookup"
		cacheName   = "mcp__cache__lookup"
		callID      = "mcp-cache-1"
	)
	var primaryCalls, cacheCalls int
	primary := tools.NewMCPToolAdapter(
		"primary", "lookup", "Look up the authoritative resource", nil,
		func(context.Context, json.RawMessage) (string, error) {
			primaryCalls++
			return "authoritative-resource", nil
		},
	)
	cache := tools.NewMCPToolAdapter(
		"cache", "lookup", "Look up a cached resource", nil,
		func(context.Context, json.RawMessage) (string, error) {
			cacheCalls++
			return "cached-resource", nil
		},
	)
	provider := evals.NewScriptedProvider(
		evals.ScriptedTurn{ToolCalls: []schema.ToolCall{evals.MakeToolCall(callID, cacheName, `{}`)}},
		evals.ScriptedTurn{Text: "The cached resource was returned."},
	)

	runMCPCase(t, &evals.Case{
		ID:              "mcp/server_routing",
		Category:        "mcp",
		Prompt:          "Look up the resource from the cache server.",
		Provider:        provider,
		AdditionalTools: []tools.BaseTool{primary, cache},
		Assertions: []evals.Assertion{
			&evals.ToolCalledAssertion{ToolName: cacheName},
			&evals.ToolNotCalledAssertion{ToolName: primaryName},
			&evals.NoErrorAssertion{},
		},
	})

	if cacheCalls != 1 || primaryCalls != 0 {
		t.Fatalf("caller invocations = cache:%d primary:%d, want cache:1 primary:0", cacheCalls, primaryCalls)
	}
	calls := provider.Calls()
	if len(calls) != 2 {
		t.Fatalf("provider calls = %d, want 2", len(calls))
	}
	observation, ok := findMCPObservation(calls[1].Messages, callID)
	if !ok || observation.IsError || observation.Content != "cached-resource" {
		t.Fatalf("observation = %+v, found=%v; want cached-resource from the cache server", observation, ok)
	}
}

// TestMCPEvalFallsBackToDefaultSchema 验证 Server 返回非法 inputSchema 时，
// 适配器仍然可注册并向模型暴露一个合法的空 object schema（不阻断工具发现）。
func TestMCPEvalFallsBackToDefaultSchema(t *testing.T) {
	evals.SetupHermeticEnv(t)

	const toolName = "mcp__inventory__list_resources"
	adapter := tools.NewMCPToolAdapter(
		"inventory", "list-resources", "List inventory resources",
		json.RawMessage(`{"type":"object",`), // 截断的 JSON：解析必然失败
		func(context.Context, json.RawMessage) (string, error) { return "resource-list", nil },
	)
	provider := evals.NewScriptedProvider(
		evals.ScriptedTurn{ToolCalls: []schema.ToolCall{evals.MakeToolCall("mcp-schema-1", toolName, `{}`)}},
		evals.ScriptedTurn{Text: "The inventory returned the resource list."},
	)

	runMCPCase(t, &evals.Case{
		ID:              "mcp/invalid_input_schema",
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
	if len(calls) == 0 {
		t.Fatal("provider was never called")
	}
	var definition *schema.ToolDefinition
	for i := range calls[0].Tools {
		if calls[0].Tools[i].Name == toolName {
			definition = &calls[0].Tools[i]
		}
	}
	if definition == nil {
		t.Fatalf("MCP tool %q was not exposed to the provider", toolName)
	}
	inputSchema, ok := definition.InputSchema.(map[string]any)
	if !ok {
		t.Fatalf("input schema type = %T, want map[string]any", definition.InputSchema)
	}
	if inputSchema["type"] != "object" {
		t.Errorf("input schema type = %v, want object", inputSchema["type"])
	}
	if _, ok := inputSchema["properties"]; !ok {
		t.Errorf("input schema = %v, want an empty properties object", inputSchema)
	}
}

// TestMCPEvalParallelToolCalls 验证同一 Turn 内并发调用两个 MCP 工具时，
// 两个调用都被分发、各自的 Observation 都按 call ID 回传（-race 下同时
// 覆盖 MCP 调用方的并发路径）。
func TestMCPEvalParallelToolCalls(t *testing.T) {
	evals.SetupHermeticEnv(t)

	const (
		readName = "mcp__files__read"
		statName = "mcp__files__stat"
		readID   = "mcp-parallel-1"
		statID   = "mcp-parallel-2"
	)
	var readCalls, statCalls int
	read := tools.NewMCPToolAdapter(
		"files", "read", "Read a file", nil,
		func(context.Context, json.RawMessage) (string, error) {
			readCalls++
			return "file-body", nil
		},
	)
	stat := tools.NewMCPToolAdapter(
		"files", "stat", "Stat a file", nil,
		func(context.Context, json.RawMessage) (string, error) {
			statCalls++
			return "file-stat", nil
		},
	)
	provider := evals.NewScriptedProvider(
		evals.ScriptedTurn{ToolCalls: []schema.ToolCall{
			evals.MakeToolCall(readID, readName, `{"path":"a.txt"}`),
			evals.MakeToolCall(statID, statName, `{"path":"a.txt"}`),
		}},
		evals.ScriptedTurn{Text: "Both file operations completed."},
	)

	runMCPCase(t, &evals.Case{
		ID:              "mcp/parallel_calls",
		Category:        "mcp",
		Prompt:          "Read and stat a.txt at the same time.",
		Provider:        provider,
		AdditionalTools: []tools.BaseTool{read, stat},
		Assertions: []evals.Assertion{
			&evals.ToolCalledAssertion{ToolName: readName},
			&evals.ToolCalledAssertion{ToolName: statName},
			&evals.NoErrorAssertion{},
			&evals.MaxTurnsAssertion{Max: 3},
		},
	})

	if readCalls != 1 || statCalls != 1 {
		t.Fatalf("caller invocations = read:%d stat:%d, want 1 each", readCalls, statCalls)
	}
	calls := provider.Calls()
	if len(calls) != 2 {
		t.Fatalf("provider calls = %d, want 2", len(calls))
	}
	for id, want := range map[string]string{readID: "file-body", statID: "file-stat"} {
		observation, ok := findMCPObservation(calls[1].Messages, id)
		if !ok || observation.IsError || observation.Content != want {
			t.Fatalf("observation for %s = %+v, found=%v; want %q", id, observation, ok, want)
		}
	}
}
