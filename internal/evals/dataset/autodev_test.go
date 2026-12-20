package dataset

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"

	"github.com/ZhangShenao/harness9/v2/internal/evals"
	"github.com/ZhangShenao/harness9/v2/internal/memory"
	"github.com/ZhangShenao/harness9/v2/internal/provider"
	"github.com/ZhangShenao/harness9/v2/internal/provider/providertest"
	"github.com/ZhangShenao/harness9/v2/internal/schema"
	"github.com/ZhangShenao/harness9/v2/internal/skills"
	"github.com/ZhangShenao/harness9/v2/internal/subagent"
	"github.com/ZhangShenao/harness9/v2/internal/tools"
)

func repoSkillsDir(t *testing.T) string {
	t.Helper()
	_, file, _, ok := runtime.Caller(0)
	if !ok {
		t.Fatal("failed to locate autodev_test.go")
	}
	return filepath.Clean(filepath.Join(filepath.Dir(file), "..", "..", "..", "skills"))
}

func initTempGitRepo(t *testing.T) (string, string) {
	t.Helper()
	dir := t.TempDir()
	runGit := func(args ...string) string {
		t.Helper()
		cmd := exec.Command("git", args...)
		cmd.Dir = dir
		cmd.Env = append(os.Environ(),
			"GIT_AUTHOR_NAME=Eval",
			"GIT_AUTHOR_EMAIL=eval@example.com",
			"GIT_COMMITTER_NAME=Eval",
			"GIT_COMMITTER_EMAIL=eval@example.com",
		)
		out, err := cmd.CombinedOutput()
		if err != nil {
			t.Fatalf("git %v failed: %v\n%s", args, err, out)
		}
		return strings.TrimSpace(string(out))
	}
	runGit("init", "-b", "main")
	if err := os.WriteFile(filepath.Join(dir, "README.md"), []byte("# demo\n"), 0644); err != nil {
		t.Fatalf("write README: %v", err)
	}
	runGit("add", "README.md")
	runGit("commit", "-m", "init")
	return dir, runGit("rev-parse", "HEAD")
}

func newStreamingMock(msgs ...schema.Message) provider.LLMProvider {
	idx := 0
	return providertest.NewMockWithCallback(func(_ []schema.Message, _ []schema.ToolDefinition) schema.Message {
		if idx >= len(msgs) {
			return schema.Message{Role: schema.RoleAssistant, Content: "done"}
		}
		m := msgs[idx]
		idx++
		return m
	})
}

func newRealAutoDevTaskTool(t *testing.T, workDir string, idx *skills.Index, childProvider provider.LLMProvider) *subagent.TaskTool {
	t.Helper()
	settingsDir := filepath.Join(workDir, ".harness9")
	if err := os.MkdirAll(settingsDir, 0755); err != nil {
		t.Fatalf("mkdir .harness9: %v", err)
	}
	settingsPath := filepath.Join(settingsDir, "settings.json")
	if err := os.WriteFile(settingsPath, []byte(`{"permissions":{"allow":["bash(*)","read_file(*)","write_file(*)","edit_file(*)"]}}`), 0644); err != nil {
		t.Fatalf("write settings.json: %v", err)
	}
	reg := subagent.NewRegistry()
	if err := reg.Register(subagent.SubAgentDefinition{
		Name:         "general-purpose",
		Description:  "General-purpose built-in sub-agent",
		SystemPrompt: "You are a general-purpose coding sub-agent.",
		Source:       "builtin",
	}); err != nil {
		t.Fatalf("register general-purpose: %v", err)
	}
	tracker := subagent.NewTaskTracker()
	runner := subagent.NewRunner(subagent.RunnerConfig{
		BaseTools: []tools.BaseTool{
			tools.NewBashTool(workDir),
			tools.NewReadFileTool(workDir),
			tools.NewWriteFileTool(workDir),
			tools.NewEditFileTool(workDir),
		},
		SettingsPath:       settingsPath,
		SkillsIndex:        idx,
		WorkDir:            workDir,
		DefaultMaxTurns:    10,
		ToolTimeout:        30 * time.Second,
		MaxConcurrentTools: 2,
		ProviderFor: func(string) (provider.LLMProvider, int, error) {
			return childProvider, 128000, nil
		},
		CompactorFor: func(provider.LLMProvider, int) memory.Compactor {
			return nil
		},
		BaseCtx: context.Background(),
	})
	return subagent.NewTaskTool(reg, runner, tracker)
}

func lastToolObservation(messages []schema.Message, callID string) (schema.Message, bool) {
	for i := len(messages) - 1; i >= 0; i-- {
		if messages[i].ToolCallID == callID {
			return messages[i], true
		}
	}
	return schema.Message{}, false
}

func assertAutoDevSkillLoaded(t *testing.T, calls []evals.RecordedCall, turnIdx int, callID string) {
	t.Helper()
	if len(calls) <= turnIdx {
		t.Fatalf("expected at least %d provider calls, got %d", turnIdx+1, len(calls))
	}
	obs, ok := lastToolObservation(calls[turnIdx].Messages, callID)
	if !ok || obs.IsError {
		t.Fatalf("use_skill observation failed: ok=%v isErr=%v content=%q", ok, obs.IsError, obs.Content)
	}
	for _, want := range []string{"Phase 2", `task("general-purpose"`, "git worktree add", "AUTODEV_RESULT: SUCCESS"} {
		if !strings.Contains(obs.Content, want) {
			t.Errorf("loaded autodev skill missing expected contract %q", want)
		}
	}
}

// TestAutoDev_ConfirmationGateBlocksDispatch 验证 /autodev 加载真实 skills/autodev/SKILL.md 后，
// 在 Spec 确认关卡前仅展示 Spec 与确认提示，不得提前触发 task / bash / write_file。
func TestAutoDev_ConfirmationGateBlocksDispatch(t *testing.T) {
	evals.SetupHermeticEnv(t)

	workDir, _ := initTempGitRepo(t)
	idx, err := skills.LoadSkills(repoSkillsDir(t))
	if err != nil {
		t.Fatalf("LoadSkills: %v", err)
	}
	taskTool := newRealAutoDevTaskTool(t, workDir, idx, evals.NewScriptedProvider())

	p := evals.NewScriptedProvider(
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
		WorkDir:  workDir,
		Prompt:   "/autodev add healthz endpoint",
		Provider: p,
		AdditionalTools: []tools.BaseTool{
			skills.NewUseSkillTool(idx),
			taskTool,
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
	assertAutoDevSkillLoaded(t, p.Calls(), 1, "call-skill-1")
}

// TestAutoDev_DispatchGeneralPurposeSuccess 端到端验证：加载真实 skills/autodev/SKILL.md、
// 创建真实 git worktree、经由真实 subagent.TaskTool 委派 general-purpose 子代理提交代码、
// 验证 task Observation 返回 AUTODEV_RESULT: SUCCESS、合并回主分支并清理 worktree。
func TestAutoDev_DispatchGeneralPurposeSuccess(t *testing.T) {
	evals.SetupHermeticEnv(t)

	workDir, initSHA := initTempGitRepo(t)
	idx, err := skills.LoadSkills(repoSkillsDir(t))
	if err != nil {
		t.Fatalf("LoadSkills: %v", err)
	}
	childProvider := newStreamingMock(
		schema.Message{
			Role: schema.RoleAssistant,
			ToolCalls: []schema.ToolCall{
				evals.MakeToolCall("child-commit", "bash", `{"command":"cd .autodev/add-healthz && printf 'ok\n' > healthz.txt && git add healthz.txt && git -c user.name=Eval -c user.email=eval@example.com commit -m 'feat: add healthz'"}`),
			},
		},
		schema.Message{
			Role:    schema.RoleAssistant,
			Content: "AUTODEV_RESULT: SUCCESS\nBRANCH: feature/autodev-add-healthz",
		},
	)
	taskTool := newRealAutoDevTaskTool(t, workDir, idx, childProvider)

	wtPath := filepath.Join(workDir, ".autodev", "add-healthz")
	taskArgs, _ := json.Marshal(map[string]string{
		"subagent_type": "general-purpose",
		"description":   "implement healthz",
		"prompt":        fmt.Sprintf("Implement healthz in worktree %s on branch feature/autodev-add-healthz", wtPath),
	})
	p := evals.NewScriptedProvider(
		evals.ScriptedTurn{ToolCalls: []schema.ToolCall{evals.MakeToolCall("ad-skill", "use_skill", `{"skill_name":"autodev"}`)}},
		evals.ScriptedTurn{ToolCalls: []schema.ToolCall{evals.MakeToolCall("ad-wt", "bash", `{"command":"git worktree add .autodev/add-healthz -b feature/autodev-add-healthz"}`)}},
		evals.ScriptedTurn{ToolCalls: []schema.ToolCall{evals.MakeToolCall("ad-task", "task", string(taskArgs))}},
		evals.ScriptedTurn{ToolCalls: []schema.ToolCall{evals.MakeToolCall("ad-merge", "bash", `{"command":"git merge feature/autodev-add-healthz && git worktree remove .autodev/add-healthz"}`)}},
		evals.ScriptedTurn{Text: "✓ 已合并到当前分支：feature/autodev-add-healthz"},
	)

	res := evals.RunCase(context.Background(), &evals.Case{
		ID:       "autodev/dispatch_success",
		Category: "autodev",
		WorkDir:  workDir,
		Prompt:   "确认，请按 /autodev 流程创建 worktree、委派 general-purpose 实现并合并。",
		Provider: p,
		AdditionalTools: []tools.BaseTool{
			skills.NewUseSkillTool(idx),
			taskTool,
		},
		Assertions: []evals.Assertion{
			&evals.ToolCalledAssertion{ToolName: "use_skill"},
			&evals.ToolCalledAssertion{ToolName: "bash"},
			&evals.ToolCalledAssertion{ToolName: "task"},
			&evals.OutputContainsAssertion{Expected: "已合并到当前分支"},
			&evals.NoErrorAssertion{},
		},
	})
	if !res.Passed {
		t.Fatalf("autodev dispatch success eval failed: %v (runErr=%v)", res.Failures, res.RunError)
	}

	// 验证每一步真实工具 Observation。
	calls := p.Calls()
	assertAutoDevSkillLoaded(t, calls, 1, "ad-skill")
	if obs, ok := lastToolObservation(calls[2].Messages, "ad-wt"); !ok || obs.IsError {
		t.Fatalf("worktree creation observation failed: ok=%v isErr=%v content=%q", ok, obs.IsError, obs.Content)
	}
	taskObs, ok := lastToolObservation(calls[3].Messages, "ad-task")
	if !ok || taskObs.IsError || !strings.Contains(taskObs.Content, "AUTODEV_RESULT: SUCCESS") || !strings.Contains(taskObs.Content, "BRANCH: feature/autodev-add-healthz") {
		t.Fatalf("task observation did not report AUTODEV_RESULT: SUCCESS: ok=%v isErr=%v content=%q", ok, taskObs.IsError, taskObs.Content)
	}
	if obs, ok := lastToolObservation(calls[4].Messages, "ad-merge"); !ok || obs.IsError {
		t.Fatalf("merge/cleanup observation failed: ok=%v isErr=%v content=%q", ok, obs.IsError, obs.Content)
	}

	// 验证真实仓库副作用：提交文件已合并到当前分支，worktree 已清理，HEAD 已推进。
	if _, err := os.Stat(filepath.Join(workDir, "healthz.txt")); err != nil {
		t.Fatalf("expected merged file healthz.txt in main worktree: %v", err)
	}
	if _, err := os.Stat(wtPath); !os.IsNotExist(err) {
		t.Fatalf("expected .autodev/add-healthz worktree to be removed after merge, err=%v", err)
	}
	headOut, err := exec.Command("git", "-C", workDir, "rev-parse", "HEAD").Output()
	if err != nil {
		t.Fatalf("git rev-parse HEAD: %v", err)
	}
	if strings.TrimSpace(string(headOut)) == initSHA {
		t.Fatalf("expected HEAD to advance after merge, still at %s", initSHA)
	}
}

// TestAutoDev_DispatchFailurePreservesWorktree 端到端验证：当真实 general-purpose 子代理返回
// AUTODEV_RESULT: FAILED 时，验证真实 task Observation 携带失败信号、不执行合并、
// 不推进主分支 HEAD、且保留 .autodev/<slug> worktree 供排查。
func TestAutoDev_DispatchFailurePreservesWorktree(t *testing.T) {
	evals.SetupHermeticEnv(t)

	workDir, initSHA := initTempGitRepo(t)
	idx, err := skills.LoadSkills(repoSkillsDir(t))
	if err != nil {
		t.Fatalf("LoadSkills: %v", err)
	}
	childProvider := newStreamingMock(
		schema.Message{
			Role:    schema.RoleAssistant,
			Content: "AUTODEV_RESULT: FAILED\nREASON: go test ./internal/tools failed after 3 attempts",
		},
	)
	taskTool := newRealAutoDevTaskTool(t, workDir, idx, childProvider)

	wtPath := filepath.Join(workDir, ".autodev", "add-healthz")
	taskArgs, _ := json.Marshal(map[string]string{
		"subagent_type": "general-purpose",
		"description":   "implement healthz",
		"prompt":        fmt.Sprintf("Implement healthz in worktree %s on branch feature/autodev-add-healthz", wtPath),
	})
	p := evals.NewScriptedProvider(
		evals.ScriptedTurn{ToolCalls: []schema.ToolCall{evals.MakeToolCall("ad-skill", "use_skill", `{"skill_name":"autodev"}`)}},
		evals.ScriptedTurn{ToolCalls: []schema.ToolCall{evals.MakeToolCall("ad-wt", "bash", `{"command":"git worktree add .autodev/add-healthz -b feature/autodev-add-healthz"}`)}},
		evals.ScriptedTurn{ToolCalls: []schema.ToolCall{evals.MakeToolCall("ad-task", "task", string(taskArgs))}},
		evals.ScriptedTurn{Text: "实现未通过测试（go test ./internal/tools 失败）。worktree 保留在 .autodev/add-healthz，可用 `cd .autodev/add-healthz` 进入排查。"},
	)

	res := evals.RunCase(context.Background(), &evals.Case{
		ID:       "autodev/dispatch_failure",
		Category: "autodev",
		WorkDir:  workDir,
		Prompt:   "确认，请按 /autodev 流程创建 worktree 并委派 general-purpose 实现。",
		Provider: p,
		AdditionalTools: []tools.BaseTool{
			skills.NewUseSkillTool(idx),
			taskTool,
		},
		Assertions: []evals.Assertion{
			&evals.ToolCalledAssertion{ToolName: "use_skill"},
			&evals.ToolCalledAssertion{ToolName: "bash"},
			&evals.ToolCalledAssertion{ToolName: "task"},
			&evals.OutputContainsAssertion{Expected: "worktree 保留在"},
			&evals.NoErrorAssertion{},
		},
	})
	if !res.Passed {
		t.Fatalf("autodev dispatch failure eval failed: %v (runErr=%v)", res.Failures, res.RunError)
	}

	// 验证真实工具 Observation 携带失败信号。
	calls := p.Calls()
	assertAutoDevSkillLoaded(t, calls, 1, "ad-skill")
	taskObs, ok := lastToolObservation(calls[3].Messages, "ad-task")
	if !ok || taskObs.IsError || !strings.Contains(taskObs.Content, "AUTODEV_RESULT: FAILED") {
		t.Fatalf("task observation did not report AUTODEV_RESULT: FAILED: ok=%v isErr=%v content=%q", ok, taskObs.IsError, taskObs.Content)
	}

	// 验证真实仓库副作用：未合并（无 healthz.txt、HEAD 未变）且 worktree 保留。
	if _, err := os.Stat(filepath.Join(workDir, "healthz.txt")); !os.IsNotExist(err) {
		t.Fatalf("healthz.txt must not exist on main branch when sub-agent fails")
	}
	if _, err := os.Stat(wtPath); err != nil {
		t.Fatalf("expected .autodev/add-healthz worktree to be preserved on failure: %v", err)
	}
	headOut, err := exec.Command("git", "-C", workDir, "rev-parse", "HEAD").Output()
	if err != nil {
		t.Fatalf("git rev-parse HEAD: %v", err)
	}
	if strings.TrimSpace(string(headOut)) != initSHA {
		t.Fatalf("HEAD must remain %s on failure, got %s", initSHA, strings.TrimSpace(string(headOut)))
	}
}
