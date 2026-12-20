package dataset

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"github.com/ZhangShenao/harness9/v2/internal/evals"
	"github.com/ZhangShenao/harness9/v2/internal/schema"
	"github.com/ZhangShenao/harness9/v2/internal/skills"
	"github.com/ZhangShenao/harness9/v2/internal/tools"
)

// stubTaskTool 模拟 appservice 默认仅注册 general-purpose 子代理的 task 工具，
// 用于在 hermetic eval 中验证 /autodev 的委派类型与成功/失败结果处理。
type stubTaskTool struct {
	registered map[string]bool
	reply      string
	gotType    string
}

func (s *stubTaskTool) Name() string { return "task" }

func (s *stubTaskTool) Definition() schema.ToolDefinition {
	return schema.ToolDefinition{
		Name:        "task",
		Description: "Delegate a scoped task to a registered sub-agent.",
		InputSchema: map[string]any{
			"type": "object",
			"properties": map[string]any{
				"subagent_type": map[string]any{"type": "string"},
				"description":   map[string]any{"type": "string"},
				"prompt":        map[string]any{"type": "string"},
			},
			"required": []string{"subagent_type", "prompt"},
		},
	}
}

func (s *stubTaskTool) Execute(_ context.Context, args json.RawMessage) (string, error) {
	var in struct {
		SubagentType string `json:"subagent_type"`
		Prompt       string `json:"prompt"`
	}
	if err := json.Unmarshal(args, &in); err != nil {
		return "", fmt.Errorf("invalid task args: %w", err)
	}
	s.gotType = in.SubagentType
	if !s.registered[in.SubagentType] {
		return "", errors.New("unknown subagent_type: " + in.SubagentType)
	}
	return s.reply, nil
}

func repoSkillsDir(t *testing.T) string {
	t.Helper()
	_, file, _, ok := runtime.Caller(0)
	if !ok {
		t.Fatal("failed to locate autodev_test.go")
	}
	return filepath.Clean(filepath.Join(filepath.Dir(file), "..", "..", "..", "skills"))
}

// TestAutoDev_ConfirmationGateBlocksDispatch 验证 /autodev 加载真实 skills/autodev/SKILL.md 后，
// 在 Spec 确认关卡前仅展示 Spec 与确认提示，不得提前触发 task / bash / write_file。
func TestAutoDev_ConfirmationGateBlocksDispatch(t *testing.T) {
	evals.SetupHermeticEnv(t)

	idx, err := skills.LoadSkills(repoSkillsDir(t))
	if err != nil {
		t.Fatalf("LoadSkills: %v", err)
	}
	body, err := idx.GetFullContent("autodev")
	if err != nil {
		t.Fatalf("autodev skill not loaded: %v", err)
	}
	if !strings.Contains(body, `task("general-purpose"`) {
		t.Fatalf("autodev skill must delegate to registered general-purpose sub-agent")
	}

	taskStub := &stubTaskTool{
		registered: map[string]bool{"general-purpose": true},
		reply:      "AUTODEV_RESULT: SUCCESS\nBRANCH: feature/autodev-demo",
	}
	provider := evals.NewScriptedProvider(
		evals.ScriptedTurn{
			ToolCalls: []schema.ToolCall{
				evals.MakeToolCall("call-skill-1", "use_skill", `{"skill_name":"autodev"}`),
			},
		},
		evals.ScriptedTurn{
			Text: "## Feature Spec: Add Healthz Endpoint\n\n### 验收标准\n- [ ] go test ./...\n\n> **请确认 spec（输入「确认」继续实现），或告知需要修改的地方。**",
		},
	)

	res := evals.RunCase(context.Background(), &evals.Case{
		ID:       "autodev/confirmation_gate",
		Category: "autodev",
		Prompt:   "/autodev add healthz endpoint",
		Provider: provider,
		AdditionalTools: []tools.BaseTool{
			skills.NewUseSkillTool(idx),
			taskStub,
		},
		Assertions: []evals.Assertion{
			&evals.ToolCalledAssertion{ToolName: "use_skill"},
			&evals.ToolNotCalledAssertion{ToolName: "task"},
			&evals.ToolNotCalledAssertion{ToolName: "bash"},
			&evals.ToolNotCalledAssertion{ToolName: "write_file"},
			&evals.OutputContainsAssertion{Expected: "请确认 spec"},
			&evals.NoErrorAssertion{},
		},
	})
	if !res.Passed {
		t.Fatalf("autodev confirmation gate eval failed: %v (runErr=%v)", res.Failures, res.RunError)
	}
	calls := provider.Calls()
	if len(calls) != 2 {
		t.Fatalf("provider calls = %d, want 2", len(calls))
	}
	obs, ok := findMCPObservation(calls[1].Messages, "call-skill-1")
	if !ok || obs.IsError || !strings.Contains(obs.Content, "Phase 2") {
		t.Fatalf("use_skill observation failed to load autodev skill: ok=%v isErr=%v", ok, obs.IsError)
	}
}

// TestAutoDev_DispatchGeneralPurposeSuccess 验证用户确认 Spec 后，/autodev 委派给
// 已注册的 general-purpose 子代理并在收到 AUTODEV_RESULT: SUCCESS 后汇报合并完成。
func TestAutoDev_DispatchGeneralPurposeSuccess(t *testing.T) {
	evals.SetupHermeticEnv(t)

	taskStub := &stubTaskTool{
		registered: map[string]bool{"general-purpose": true},
		reply:      "AUTODEV_RESULT: SUCCESS\nBRANCH: feature/autodev-add-healthz",
	}
	provider := evals.NewScriptedProvider(
		evals.ScriptedTurn{
			ToolCalls: []schema.ToolCall{
				evals.MakeToolCall("call-task-1", "task", `{"subagent_type":"general-purpose","description":"implement healthz","prompt":"Implement healthz per confirmed spec"}`),
			},
		},
		evals.ScriptedTurn{
			Text: "✓ 已合并到当前分支：feature/autodev-add-healthz",
		},
	)

	res := evals.RunCase(context.Background(), &evals.Case{
		ID:              "autodev/dispatch_success",
		Category:        "autodev",
		Prompt:          "确认，请按 spec 委派实现并合并。",
		Provider:        provider,
		AdditionalTools: []tools.BaseTool{taskStub},
		Assertions: []evals.Assertion{
			&evals.ToolCalledAssertion{ToolName: "task"},
			&evals.OutputContainsAssertion{Expected: "已合并到当前分支"},
			&evals.NoErrorAssertion{},
		},
	})
	if !res.Passed {
		t.Fatalf("autodev dispatch success eval failed: %v (runErr=%v)", res.Failures, res.RunError)
	}
	if taskStub.gotType != "general-purpose" {
		t.Errorf("dispatched subagent_type = %q, want %q", taskStub.gotType, "general-purpose")
	}
}

// TestAutoDev_DispatchFailurePreservesWorktree 验证子代理返回 AUTODEV_RESULT: FAILED 时，
// /autodev 保留 worktree 供排查并向用户输出清晰错误摘要，不引发引擎异常终止。
func TestAutoDev_DispatchFailurePreservesWorktree(t *testing.T) {
	evals.SetupHermeticEnv(t)

	taskStub := &stubTaskTool{
		registered: map[string]bool{"general-purpose": true},
		reply:      "AUTODEV_RESULT: FAILED\nREASON: go test ./internal/tools failed after 3 attempts",
	}
	provider := evals.NewScriptedProvider(
		evals.ScriptedTurn{
			ToolCalls: []schema.ToolCall{
				evals.MakeToolCall("call-task-fail-1", "task", `{"subagent_type":"general-purpose","description":"implement healthz","prompt":"Implement healthz per confirmed spec"}`),
			},
		},
		evals.ScriptedTurn{
			Text: "实现未通过测试（go test ./internal/tools 失败）。worktree 保留在 .autodev/add-healthz，可用 `cd .autodev/add-healthz` 进入排查。",
		},
	)

	res := evals.RunCase(context.Background(), &evals.Case{
		ID:              "autodev/dispatch_failure",
		Category:        "autodev",
		Prompt:          "确认，请按 spec 委派实现。",
		Provider:        provider,
		AdditionalTools: []tools.BaseTool{taskStub},
		Assertions: []evals.Assertion{
			&evals.ToolCalledAssertion{ToolName: "task"},
			&evals.OutputContainsAssertion{Expected: "worktree 保留在"},
			&evals.NoErrorAssertion{},
		},
	})
	if !res.Passed {
		t.Fatalf("autodev dispatch failure eval failed: %v (runErr=%v)", res.Failures, res.RunError)
	}
}
