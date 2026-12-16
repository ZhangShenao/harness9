// Package dataset — 前后端分离 AgentEngine 的黄金评估用例。
//
// 这些用例直接运行 internal/agentengine（而不是旧 internal/engine），
// 覆盖新链路的文本收敛、工具调用/Observation 注入、取消与失败终态。
// 与既有 dataset 用例一样使用 ScriptedProvider + SetupHermeticEnv，完全离线确定性。
package dataset

import (
	"context"
	"errors"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/ZhangShenao/harness9/v2/internal/agentengine"
	"github.com/ZhangShenao/harness9/v2/internal/agentevent"
	"github.com/ZhangShenao/harness9/v2/internal/evals"
	"github.com/ZhangShenao/harness9/v2/internal/modelprovider"
	"github.com/ZhangShenao/harness9/v2/internal/schema"
	"github.com/ZhangShenao/harness9/v2/internal/tools"
)

// runAgentEngine 在 hermetic 临时工作区中运行一次新引擎，返回事件与错误。
func runAgentEngine(t *testing.T, ctx context.Context, provider modelprovider.Provider, prompt string, maxTurns int) ([]agentevent.Event, error) {
	t.Helper()
	workDir := t.TempDir()
	registry := tools.NewRegistry()
	for _, tool := range []tools.BaseTool{
		tools.NewReadFileTool(workDir),
		tools.NewWriteFileTool(workDir),
		tools.NewBashTool(workDir),
	} {
		if err := registry.Register(tool); err != nil {
			t.Fatalf("注册工具 %s 失败: %v", tool.Name(), err)
		}
	}

	engine := agentengine.New(provider, registry, agentengine.Config{
		Model:              "eval-model",
		WorkDir:            workDir,
		MaxTurns:           maxTurns,
		ToolTimeout:        5 * time.Second,
		MaxConcurrentTools: 2,
	})

	var mu sync.Mutex
	var events []agentevent.Event
	err := engine.Run(ctx, agentengine.Request{
		RunID:  "eval_run",
		Prompt: prompt,
	}, func(ev agentevent.Event) {
		mu.Lock()
		events = append(events, ev)
		mu.Unlock()
	})
	mu.Lock()
	out := append([]agentevent.Event(nil), events...)
	mu.Unlock()
	return out, err
}

func eventTypes(events []agentevent.Event) []agentevent.Type {
	out := make([]agentevent.Type, len(events))
	for i, ev := range events {
		out[i] = ev.Type
	}
	return out
}

func countTerminal(events []agentevent.Event) int {
	count := 0
	for _, ev := range events {
		if ev.Type.Terminal() {
			count++
		}
	}
	return count
}

func TestAgentEngineGoldenTextCompletion(t *testing.T) {
	evals.SetupHermeticEnv(t)
	provider := evals.NewScriptedProvider(evals.ScriptedTurn{Text: "harness9 是一个通用 Agent 框架。"})
	events, err := runAgentEngine(t, context.Background(), modelprovider.New(provider), "介绍一下 harness9", 5)
	if err != nil {
		t.Fatalf("Run: %v", err)
	}

	types := eventTypes(events)
	for _, want := range []agentevent.Type{
		agentevent.TaskStarted,
		agentevent.ModelFinished,
		agentevent.RunCompleted,
	} {
		found := false
		for _, typ := range types {
			if typ == want {
				found = true
				break
			}
		}
		if !found {
			t.Errorf("缺少事件 %s: %v", want, types)
		}
	}
	if countTerminal(events) != 1 {
		t.Errorf("终止事件数量 = %d, want 1", countTerminal(events))
	}
	completed := events[len(events)-1].Data.(agentevent.RunCompletedData)
	if !strings.Contains(completed.Output, "harness9") {
		t.Errorf("最终输出 = %q, want contains harness9", completed.Output)
	}
}

func TestAgentEngineGoldenToolObservation(t *testing.T) {
	evals.SetupHermeticEnv(t)
	provider := evals.NewScriptedProvider(
		evals.ScriptedTurn{
			ToolCalls: []schema.ToolCall{
				evals.MakeToolCall("tc1", "bash", `{"command":"echo harness9-eval"}`),
			},
		},
		evals.ScriptedTurn{Text: "工具执行完成。"},
	)
	events, err := runAgentEngine(t, context.Background(), modelprovider.New(provider), "运行 echo 并汇报", 5)
	if err != nil {
		t.Fatalf("Run: %v", err)
	}

	var toolStarted, toolCompleted bool
	for _, ev := range events {
		switch ev.Type {
		case agentevent.ToolStarted:
			toolStarted = true
		case agentevent.ToolCompleted:
			toolCompleted = true
			data := ev.Data.(agentevent.ToolCompletedData)
			if data.IsError || !strings.Contains(data.Output, "harness9-eval") {
				t.Errorf("tool.completed 载荷错误：%+v", data)
			}
		}
	}
	if !toolStarted || !toolCompleted {
		t.Errorf("缺少工具事件: %v", eventTypes(events))
	}
	if countTerminal(events) != 1 || events[len(events)-1].Type != agentevent.RunCompleted {
		t.Errorf("终态事件错误: %v", eventTypes(events))
	}

	// 第二次 LLM 调用必须拿到上一条工具输出作为 Observation。
	calls := provider.Calls()
	if len(calls) != 2 {
		t.Fatalf("LLM 调用次数 = %d, want 2", len(calls))
	}
	var observed bool
	for _, msg := range calls[1].Messages {
		if msg.Role == schema.RoleUser && msg.ToolCallID == "tc1" && strings.Contains(msg.Content, "harness9-eval") {
			observed = true
		}
	}
	if !observed {
		t.Errorf("第二 Turn 未注入 tool observation: %+v", calls[1].Messages)
	}
}

// blockingProvider 返回一个直到 ctx 取消才关闭的模型流，用于验证取消路径。
type blockingProvider struct{}

func (blockingProvider) Stream(ctx context.Context, _ []schema.Message, _ []schema.ToolDefinition) (<-chan modelprovider.Event, error) {
	ch := make(chan modelprovider.Event)
	go func() {
		<-ctx.Done()
		close(ch)
	}()
	return ch, nil
}

func TestAgentEngineGoldenCancellation(t *testing.T) {
	evals.SetupHermeticEnv(t)
	workDir := t.TempDir()
	registry := tools.NewRegistry()
	for _, tool := range []tools.BaseTool{
		tools.NewReadFileTool(workDir),
		tools.NewWriteFileTool(workDir),
		tools.NewBashTool(workDir),
	} {
		if err := registry.Register(tool); err != nil {
			t.Fatalf("注册工具 %s 失败: %v", tool.Name(), err)
		}
	}
	engine := agentengine.New(blockingProvider{}, registry, agentengine.Config{
		Model:              "eval-model",
		WorkDir:            workDir,
		MaxTurns:           5,
		ToolTimeout:        5 * time.Second,
		MaxConcurrentTools: 2,
	})

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	var mu sync.Mutex
	var events []agentevent.Event
	done := make(chan error, 1)
	go func() {
		done <- engine.Run(ctx, agentengine.Request{
			RunID:  "eval_cancel",
			Prompt: "长时间任务",
		}, func(ev agentevent.Event) {
			mu.Lock()
			events = append(events, ev)
			mu.Unlock()
		})
	}()

	// 等待 task.started 后再取消，避免在启动前提前结束。
	deadline := time.Now().Add(2 * time.Second)
	for {
		mu.Lock()
		started := len(events) > 0
		mu.Unlock()
		if started {
			break
		}
		if time.Now().After(deadline) {
			t.Fatal("等待 task.started 超时")
		}
		time.Sleep(time.Millisecond)
	}
	cancel()
	var runErr error
	select {
	case runErr = <-done:
	case <-time.After(2 * time.Second):
		t.Fatal("取消后 AgentEngine 未退出")
	}

	mu.Lock()
	snapshot := append([]agentevent.Event(nil), events...)
	mu.Unlock()
	if !errors.Is(runErr, context.Canceled) {
		t.Errorf("Run 返回 %v, want context.Canceled", runErr)
	}
	if len(snapshot) == 0 || snapshot[len(snapshot)-1].Type != agentevent.RunCancelled {
		t.Fatalf("最后事件 = %v, want run.cancelled", eventTypes(snapshot))
	}
	if countTerminal(snapshot) != 1 {
		t.Errorf("终止事件数量 = %d, want 1", countTerminal(snapshot))
	}
}
