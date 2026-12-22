// Package dataset — 公共 SDK 工具钩子（WithHooks）的黄金评估用例。
//
// 这些用例从包外（harness9_test）驱动公开 SDK：只使用 harness9.Hook /
// harness9.WithHooks 等导出契约，不触碰 internal/hooks。覆盖允许、拒绝、
// 输出改写与参数改写四条路径，全部离线确定性（ScriptedProvider + hermetic env）。
package dataset

import (
	"context"
	"encoding/json"
	"strings"
	"testing"

	harness9 "github.com/ZhangShenao/harness9/v2"
	"github.com/ZhangShenao/harness9/v2/internal/evals"
	"github.com/ZhangShenao/harness9/v2/internal/schema"
)

// sdkEchoTool 是评估用的最小工具：原样返回 value 参数。
func sdkEchoTool(executed *bool) harness9.Tool {
	return harness9.NewFuncTool("echo", "Echo the given value", nil,
		func(_ context.Context, args json.RawMessage) (string, error) {
			if executed != nil {
				*executed = true
			}
			var in struct {
				Value string `json:"value"`
			}
			if err := json.Unmarshal(args, &in); err != nil {
				return "", err
			}
			return in.Value, nil
		})
}

// sdkEvalHook 是用函数字段实现的 harness9.Hook，便于逐例定制行为。
type sdkEvalHook struct {
	before func(ctx context.Context, call harness9.ToolCall) (harness9.ToolDecision, error)
	after  func(ctx context.Context, call harness9.ToolCall, result harness9.ToolResult) harness9.ToolResult
}

func (h sdkEvalHook) BeforeTool(ctx context.Context, call harness9.ToolCall) (harness9.ToolDecision, error) {
	if h.before == nil {
		return harness9.AllowTool(), nil
	}
	return h.before(ctx, call)
}

func (h sdkEvalHook) AfterTool(ctx context.Context, call harness9.ToolCall, result harness9.ToolResult) harness9.ToolResult {
	if h.after == nil {
		return result
	}
	return h.after(ctx, call, result)
}

// runSDKWithHooks 执行一次「调用 echo 工具后收敛」的 SDK 运行，
// 返回第二 Turn 收到的消息（含工具 Observation）与运行结果。
func runSDKWithHooks(t *testing.T, hook harness9.Hook, args string, tool harness9.Tool) ([]harness9.Message, *harness9.RunResult) {
	t.Helper()
	var observed []harness9.Message
	provider := evals.NewScriptedProvider(
		evals.ScriptedTurn{
			ToolCalls: []schema.ToolCall{evals.MakeToolCall("tc1", "echo", args)},
		},
	)
	// ScriptedProvider 超出脚本序列后返回默认终止文本；用自定义 Provider
	// 才能捕获第二 Turn 的消息，因此这里包装一层记录器。
	rec := &recordingProvider{inner: provider, observed: &observed}
	agent, err := harness9.New(rec, harness9.WithTools(tool), harness9.WithHooks(hook), harness9.WithMaxTurns(3))
	if err != nil {
		t.Fatalf("New: %v", err)
	}
	res, err := agent.Run(context.Background(), "call echo")
	if err != nil {
		t.Fatalf("Run: %v", err)
	}
	return observed, res
}

// recordingProvider 记录最后一次 Generate 的消息并委托给 ScriptedProvider。
type recordingProvider struct {
	inner    *evals.ScriptedProvider
	observed *[]harness9.Message
}

func (r *recordingProvider) Generate(ctx context.Context, messages []harness9.Message, tools []harness9.ToolDefinition) (*harness9.Message, *harness9.Usage, error) {
	*r.observed = append([]harness9.Message(nil), messages...)
	return r.inner.Generate(ctx, messages, tools)
}

// sdkObservation 返回 tc1 对应的工具 Observation。
func sdkObservation(t *testing.T, msgs []harness9.Message) (string, bool) {
	t.Helper()
	for _, m := range msgs {
		if m.ToolCallID == "tc1" {
			return m.Content, m.IsError
		}
	}
	t.Fatal("no observation for tc1")
	return "", false
}

func TestSDKHooksAllow(t *testing.T) {
	evals.SetupHermeticEnv(t)
	var before, after bool
	hook := sdkEvalHook{
		before: func(context.Context, harness9.ToolCall) (harness9.ToolDecision, error) {
			before = true
			return harness9.AllowTool(), nil
		},
		after: func(_ context.Context, _ harness9.ToolCall, result harness9.ToolResult) harness9.ToolResult {
			after = true
			return result
		},
	}
	msgs, res := runSDKWithHooks(t, hook, `{"value":"hello"}`, sdkEchoTool(nil))
	if !before || !after {
		t.Fatalf("hook lifecycle incomplete: before=%v after=%v", before, after)
	}
	if obs, isErr := sdkObservation(t, msgs); isErr || obs != "hello" {
		t.Fatalf("observation = %q (isError=%v), want hello", obs, isErr)
	}
	if res.Output == "" {
		t.Fatal("expected a final output")
	}
}

func TestSDKHooksDeny(t *testing.T) {
	evals.SetupHermeticEnv(t)
	var executed, after bool
	hook := sdkEvalHook{
		before: func(context.Context, harness9.ToolCall) (harness9.ToolDecision, error) {
			return harness9.DenyTool("denied by sdk hook"), nil
		},
		after: func(_ context.Context, _ harness9.ToolCall, result harness9.ToolResult) harness9.ToolResult {
			after = true
			return result
		},
	}
	msgs, res := runSDKWithHooks(t, hook, `{}`, sdkEchoTool(&executed))
	if executed {
		t.Fatal("denied tool must not run")
	}
	if after {
		t.Fatal("AfterTool must not run when the call is denied")
	}
	obs, isErr := sdkObservation(t, msgs)
	if !isErr || !strings.Contains(obs, "denied by sdk hook") {
		t.Fatalf("observation = %q (isError=%v), want deny reason", obs, isErr)
	}
	if res == nil {
		t.Fatal("deny must not abort the ReAct loop")
	}
}

func TestSDKHooksInspectOutput(t *testing.T) {
	evals.SetupHermeticEnv(t)
	hook := sdkEvalHook{
		after: func(_ context.Context, _ harness9.ToolCall, result harness9.ToolResult) harness9.ToolResult {
			result.Output = strings.ToUpper(result.Output)
			return result
		},
	}
	msgs, _ := runSDKWithHooks(t, hook, `{"value":"lower"}`, sdkEchoTool(nil))
	if obs, _ := sdkObservation(t, msgs); obs != "LOWER" {
		t.Fatalf("observation = %q, want LOWER", obs)
	}
}
