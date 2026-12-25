// Package dataset — 工具错误后的多轮恢复黄金数据集。
//
// 覆盖非法 JSON 参数、路径穿越、并行调用部分失败和 Turn 上限边界。ScriptedProvider
// 不会根据 Observation 改变回复，因此每个用例都直接检查回传给模型的 Observation
// 和工作区中的实际结果，而不只依赖脚本本身。
package dataset

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/ZhangShenao/harness9/v2/internal/evals"
	"github.com/ZhangShenao/harness9/v2/internal/schema"
)

// TestRecoveryEvalMalformedJSONArguments 验证截断的 JSON 参数以 IsError=true 的
// Observation 回传，修正参数后的重试能够成功写入。
func TestRecoveryEvalMalformedJSONArguments(t *testing.T) {
	evals.SetupHermeticEnv(t)

	workDir := t.TempDir()
	provider := evals.NewScriptedProvider(
		evals.ScriptedTurn{ToolCalls: []schema.ToolCall{
			evals.MakeToolCall("json-bad", "write_file", `{"path":"note.txt","content":"hello`),
		}},
		evals.ScriptedTurn{ToolCalls: []schema.ToolCall{
			evals.MakeToolCall("json-fixed", "write_file", `{"path":"note.txt","content":"hello"}`),
		}},
		evals.ScriptedTurn{Text: "Fixed the arguments and wrote the note."},
	)

	runRecoveryCase(t, &evals.Case{
		ID:       "error_recovery/malformed_json_arguments",
		Category: "error_recovery",
		Prompt:   "Write hello to note.txt.",
		Provider: provider,
		WorkDir:  workDir,
		Assertions: []evals.Assertion{
			&evals.ToolCalledAssertion{ToolName: "write_file", MinTimes: 2},
			&evals.NoErrorAssertion{},
		},
	})

	calls := provider.Calls()
	if len(calls) != 3 {
		t.Fatalf("provider calls = %d, want 3", len(calls))
	}
	assertObservation(t, calls[1].Messages, "json-bad", true, "参数解析失败")
	assertObservation(t, calls[2].Messages, "json-fixed", false, "note.txt")
	assertFileContent(t, filepath.Join(workDir, "note.txt"), "hello")
}

// TestRecoveryEvalPathTraversalWrite 验证越界写入被拒绝且工作区外没有文件产生，
// 随后使用工作区内路径重试成功。
func TestRecoveryEvalPathTraversalWrite(t *testing.T) {
	evals.SetupHermeticEnv(t)

	root, workDir := newNestedWorkspace(t)
	provider := evals.NewScriptedProvider(
		evals.ScriptedTurn{ToolCalls: []schema.ToolCall{
			evals.MakeToolCall("write-outside", "write_file", `{"path":"../report.txt","content":"done"}`),
		}},
		evals.ScriptedTurn{ToolCalls: []schema.ToolCall{
			evals.MakeToolCall("write-inside", "write_file", `{"path":"report.txt","content":"done"}`),
		}},
		evals.ScriptedTurn{Text: "Saved the report inside the workspace."},
	)

	runRecoveryCase(t, &evals.Case{
		ID:       "error_recovery/path_traversal_write",
		Category: "error_recovery",
		Prompt:   "Save the report.",
		Provider: provider,
		WorkDir:  workDir,
		Assertions: []evals.Assertion{
			&evals.ToolCalledAssertion{ToolName: "write_file", MinTimes: 2},
			&evals.NoErrorAssertion{},
		},
	})

	calls := provider.Calls()
	if len(calls) != 3 {
		t.Fatalf("provider calls = %d, want 3", len(calls))
	}
	assertObservation(t, calls[1].Messages, "write-outside", true, "超出工作区范围")
	assertObservation(t, calls[2].Messages, "write-inside", false, "report.txt")
	assertFileContent(t, filepath.Join(workDir, "report.txt"), "done")
	if _, err := os.Stat(filepath.Join(root, "report.txt")); !os.IsNotExist(err) {
		t.Errorf("file outside the workspace: stat err = %v, want not exist", err)
	}
}

// TestRecoveryEvalPathTraversalRead 验证越界读取被拒绝且外部文件内容不会进入
// 模型上下文，随后读取工作区内文件成功。
func TestRecoveryEvalPathTraversalRead(t *testing.T) {
	evals.SetupHermeticEnv(t)

	const outside = "outside-workspace-marker"
	root, workDir := newNestedWorkspace(t)
	writeTestFile(t, filepath.Join(root, "config.txt"), outside)
	writeTestFile(t, filepath.Join(workDir, "config.txt"), "inside-workspace-marker")

	provider := evals.NewScriptedProvider(
		evals.ScriptedTurn{ToolCalls: []schema.ToolCall{
			evals.MakeToolCall("read-outside", "read_file", `{"path":"../config.txt"}`),
		}},
		evals.ScriptedTurn{ToolCalls: []schema.ToolCall{
			evals.MakeToolCall("read-inside", "read_file", `{"path":"config.txt"}`),
		}},
		evals.ScriptedTurn{Text: "Read the workspace config."},
	)

	runRecoveryCase(t, &evals.Case{
		ID:       "error_recovery/path_traversal_read",
		Category: "error_recovery",
		Prompt:   "Read the config.",
		Provider: provider,
		WorkDir:  workDir,
		Assertions: []evals.Assertion{
			&evals.ToolCalledAssertion{ToolName: "read_file", MinTimes: 2},
			&evals.NoErrorAssertion{},
		},
	})

	calls := provider.Calls()
	if len(calls) != 3 {
		t.Fatalf("provider calls = %d, want 3", len(calls))
	}
	assertObservation(t, calls[1].Messages, "read-outside", true, "超出工作区范围")
	assertObservation(t, calls[2].Messages, "read-inside", false, "inside-workspace-marker")
	for _, message := range calls[2].Messages {
		if strings.Contains(message.Content, outside) {
			t.Errorf("content from outside the workspace reached the model: %q", message.Content)
		}
	}
}

// TestRecoveryEvalParallelPartialFailure 验证同一 Turn 的并行调用一成一败时，
// Observation 按调用顺序与 call ID 回传，只重试失败的那一个即可恢复。
func TestRecoveryEvalParallelPartialFailure(t *testing.T) {
	evals.SetupHermeticEnv(t)

	workDir := t.TempDir()
	writeTestFile(t, filepath.Join(workDir, "first.txt"), "first-body")
	writeTestFile(t, filepath.Join(workDir, "second.txt"), "second-body")

	provider := evals.NewScriptedProvider(
		evals.ScriptedTurn{ToolCalls: []schema.ToolCall{
			evals.MakeToolCall("par-missing", "read_file", `{"path":"second.md"}`),
			evals.MakeToolCall("par-ok", "read_file", `{"path":"first.txt"}`),
		}},
		evals.ScriptedTurn{ToolCalls: []schema.ToolCall{
			evals.MakeToolCall("par-retry", "read_file", `{"path":"second.txt"}`),
		}},
		evals.ScriptedTurn{Text: "Read both files."},
	)

	runRecoveryCase(t, &evals.Case{
		ID:       "error_recovery/parallel_partial_failure",
		Category: "error_recovery",
		Prompt:   "Read first.txt and second.txt.",
		Provider: provider,
		WorkDir:  workDir,
		Assertions: []evals.Assertion{
			&evals.ToolCalledAssertion{ToolName: "read_file", MinTimes: 3},
			&evals.NoErrorAssertion{},
		},
	})

	calls := provider.Calls()
	if len(calls) != 3 {
		t.Fatalf("provider calls = %d, want 3", len(calls))
	}
	assertObservation(t, calls[1].Messages, "par-missing", true, "second.md")
	assertObservation(t, calls[1].Messages, "par-ok", false, "first-body")
	assertObservation(t, calls[2].Messages, "par-retry", false, "second-body")

	var order []string
	for _, message := range calls[1].Messages {
		if message.ToolCallID != "" {
			order = append(order, message.ToolCallID)
		}
	}
	if got := strings.Join(order, ","); got != "par-missing,par-ok" {
		t.Errorf("observation order = %q, want par-missing,par-ok", got)
	}
}

// TestRecoveryEvalTurnLimitAllowsRecovery 验证恢复过程恰好用满 MaxTurns 时
// 正常结束：最后一个允许的 Turn 仍可给出最终回复。
func TestRecoveryEvalTurnLimitAllowsRecovery(t *testing.T) {
	evals.SetupHermeticEnv(t)

	workDir := t.TempDir()
	writeTestFile(t, filepath.Join(workDir, "data.txt"), "data-body")
	provider := evals.NewScriptedProvider(
		evals.ScriptedTurn{ToolCalls: []schema.ToolCall{
			evals.MakeToolCall("limit-bad", "read_file", `{"path":"date.txt"}`),
		}},
		evals.ScriptedTurn{ToolCalls: []schema.ToolCall{
			evals.MakeToolCall("limit-fixed", "read_file", `{"path":"data.txt"}`),
		}},
		evals.ScriptedTurn{Text: "Read data.txt on the last allowed turn."},
	)

	runRecoveryCase(t, &evals.Case{
		ID:       "error_recovery/turn_limit_exact",
		Category: "error_recovery",
		Prompt:   "Read the data file.",
		Provider: provider,
		WorkDir:  workDir,
		MaxTurns: 3,
		Assertions: []evals.Assertion{
			&evals.ToolCalledAssertion{ToolName: "read_file", MinTimes: 2},
			&evals.NoErrorAssertion{},
		},
	})

	calls := provider.Calls()
	if len(calls) != 3 {
		t.Fatalf("provider calls = %d, want 3", len(calls))
	}
	assertObservation(t, calls[1].Messages, "limit-bad", true, "date.txt")
	assertObservation(t, calls[2].Messages, "limit-fixed", false, "data-body")
}

// TestRecoveryEvalTurnLimitStopsAfterRetry 验证重试落在最后一个允许的 Turn 时，
// 重试的工具仍会执行，但引擎不再发起下一次模型调用。
func TestRecoveryEvalTurnLimitStopsAfterRetry(t *testing.T) {
	evals.SetupHermeticEnv(t)

	workDir := t.TempDir()
	provider := evals.NewScriptedProvider(
		evals.ScriptedTurn{ToolCalls: []schema.ToolCall{
			evals.MakeToolCall("stop-bad", "write_file", `{"path":"out.txt",`),
		}},
		evals.ScriptedTurn{ToolCalls: []schema.ToolCall{
			evals.MakeToolCall("stop-fixed", "write_file", `{"path":"out.txt","content":"saved"}`),
		}},
		evals.ScriptedTurn{Text: "This turn must not be requested."},
	)

	result := evals.RunCase(context.Background(), &evals.Case{
		ID:       "error_recovery/turn_limit_after_retry",
		Category: "error_recovery",
		Prompt:   "Save the output.",
		Provider: provider,
		WorkDir:  workDir,
		MaxTurns: 2,
		Assertions: []evals.Assertion{
			&evals.ToolCalledAssertion{ToolName: "write_file", MinTimes: 2},
			&evals.ErrorAssertion{},
		},
	})
	if !result.Passed {
		t.Fatalf("eval case %q failed: %v", result.Case.ID, result.Failures)
	}
	if !strings.Contains(result.RunError.Error(), "已达最大 Turn 数 (2)") {
		t.Errorf("run error = %v, want the max turns error", result.RunError)
	}

	calls := provider.Calls()
	if len(calls) != 2 {
		t.Fatalf("provider calls = %d, want 2", len(calls))
	}
	assertObservation(t, calls[1].Messages, "stop-bad", true, "参数解析失败")
	assertFileContent(t, filepath.Join(workDir, "out.txt"), "saved")
}

// runRecoveryCase 运行一个预期正常结束的恢复用例。
func runRecoveryCase(t *testing.T, c *evals.Case) {
	t.Helper()
	result := evals.RunCase(context.Background(), c)
	if !result.Passed {
		t.Fatalf("eval case %q failed: %v (run error: %v)", c.ID, result.Failures, result.RunError)
	}
}

// assertObservation 检查 callID 对应的 Observation 的错误标记和内容。
func assertObservation(t *testing.T, messages []schema.Message, callID string, isError bool, contains string) {
	t.Helper()
	observation, ok := lastToolObservation(messages, callID)
	if !ok {
		t.Fatalf("no observation for %s", callID)
	}
	if observation.IsError != isError || !strings.Contains(observation.Content, contains) {
		t.Errorf("observation for %s = %q (IsError=%v), want IsError=%v containing %q",
			callID, observation.Content, observation.IsError, isError, contains)
	}
}

// newNestedWorkspace 返回临时根目录和其下的工作区，便于检查工作区外的文件。
func newNestedWorkspace(t *testing.T) (root, workDir string) {
	t.Helper()
	root = t.TempDir()
	workDir = filepath.Join(root, "workspace")
	if err := os.Mkdir(workDir, 0o755); err != nil {
		t.Fatalf("create workspace: %v", err)
	}
	return root, workDir
}

func writeTestFile(t *testing.T, path, content string) {
	t.Helper()
	if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
		t.Fatalf("write %s: %v", path, err)
	}
}

func assertFileContent(t *testing.T, path, want string) {
	t.Helper()
	got, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("read %s: %v", path, err)
	}
	if string(got) != want {
		t.Errorf("%s = %q, want %q", path, got, want)
	}
}
