package tools

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"

	"github.com/ZhangShenao/harness9/v2/internal/sandbox"
	"github.com/ZhangShenao/harness9/v2/internal/schema"
)

// gitLocalEnvVars lists repository-locating environment variables reported by
// `git rev-parse --local-env-vars` that are stripped before running git.
var gitLocalEnvVars = []string{
	"GIT_ALTERNATE_OBJECT_DIRECTORIES", "GIT_CONFIG", "GIT_CONFIG_PARAMETERS", "GIT_CONFIG_COUNT",
	"GIT_OBJECT_DIRECTORY", "GIT_DIR", "GIT_WORK_TREE", "GIT_IMPLICIT_WORK_TREE", "GIT_GRAFT_FILE",
	"GIT_INDEX_FILE", "GIT_NO_REPLACE_OBJECTS", "GIT_REPLACE_REF_BASE", "GIT_PREFIX",
	"GIT_SHALLOW_FILE", "GIT_COMMON_DIR",
}

// gitEnvOverrides disables all git transport protocols and partial-clone lazy fetches.
var gitEnvOverrides = []string{"GIT_ALLOW_PROTOCOL=", "GIT_NO_LAZY_FETCH=1"}

// GitStatusTool implements BaseTool to inspect the git status of workDir in
// read-only hardened mode.
type GitStatusTool struct {
	workDir string
	env     sandbox.Environment // nil = run git on host; non-nil = run git in sandbox
}

// GitStatusOption configures a GitStatusTool.
type GitStatusOption func(*GitStatusTool)

// GitStatusWithEnvironment sets the sandbox.Environment used to run git.
// Passing nil runs git on the host.
func GitStatusWithEnvironment(env sandbox.Environment) GitStatusOption {
	return func(t *GitStatusTool) { t.env = env }
}

// NewGitStatusTool creates a GitStatusTool restricted to the cleaned workDir.
func NewGitStatusTool(workDir string, opts ...GitStatusOption) *GitStatusTool {
	t := &GitStatusTool{workDir: filepath.Clean(workDir)}
	for _, opt := range opts {
		opt(t)
	}
	return t
}

// Name returns the tool identifier "git_status".
func (t *GitStatusTool) Name() string { return "git_status" }

// Definition returns the tool metadata and JSON Schema parameters for git_status.
func (t *GitStatusTool) Definition() schema.ToolDefinition {
	return schema.ToolDefinition{
		Name: t.Name(),
		Description: "只读查看当前工作区的 git 状态（git status --porcelain=v1 --branch），不会修改仓库。" +
			"首行 `## ` 为分支信息；其余每行为 `XY 路径`：X 为暂存区状态，Y 为工作区状态，`??` 表示未跟踪文件。" +
			"路径相对于仓库根目录（不是工作区）。" +
			"使用 clean 过滤器（如 Git LFS、git-crypt）的文件可能被误报为已修改。",
		InputSchema: map[string]interface{}{
			"type":       "object",
			"properties": map[string]interface{}{},
		},
	}
}

// Execute runs hardened `git status --porcelain=v1 --branch` scoped to workDir.
func (t *GitStatusTool) Execute(ctx context.Context, _ json.RawMessage) (string, error) {
	return runGit(ctx, newGitRunner(t.env, t.workDir), t.workDir, "status", "--porcelain=v1", "--branch", "--ignore-submodules=dirty", "--", ".")
}

// runGit runs a read-only hardened git subcommand in workDir and returns
// truncated stdout.
func runGit(ctx context.Context, run gitRunner, workDir string, args ...string) (string, error) {
	out, err := runGitOutput(ctx, run, workDir, args...)
	if err != nil {
		return "", err
	}
	if out == "" {
		return "无改动。", nil
	}
	return truncateOutput(out), nil
}

// runGitOutput runs a read-only hardened git subcommand in workDir and returns
// raw untruncated stdout.
func runGitOutput(ctx context.Context, run gitRunner, workDir string, args ...string) (string, error) {
	if err := checkGitRepoInScope(ctx, run, workDir); err != nil {
		return "", err
	}
	filterOverrides, err := gitFilterOverrides(ctx, run, workDir)
	if err != nil {
		return "", err
	}
	full := append([]string{
		"-C", workDir, "--no-pager", "--no-optional-locks", "--literal-pathspecs", "-c", "core.fsmonitor=",
	}, filterOverrides...)
	return run(ctx, append(full, args...)...)
}

// checkGitRepoInScope verifies that the git top-level directory is workDir or
// an ancestor of it and that the git directory belongs to that repository,
// a parent submodule, or a linked worktree pointing back to it.
func checkGitRepoInScope(ctx context.Context, run gitRunner, workDir string) error {
	out, err := run(ctx, "-C", workDir, "rev-parse", "--show-toplevel", "--absolute-git-dir")
	if err != nil {
		return err
	}
	lines := strings.Split(strings.TrimSpace(out), "\n")
	if len(lines) != 2 {
		return fmt.Errorf("无法解析 git rev-parse 输出：%q", out)
	}
	top, gitDir := filepath.Clean(lines[0]), filepath.Clean(lines[1])
	realWorkDir, err := filepath.EvalSymlinks(workDir)
	if err != nil {
		return fmt.Errorf("解析工作区路径失败：%w", err)
	}
	if !pathWithin(top, realWorkDir) {
		return fmt.Errorf("git 工作区 %s 不在工作区 %s 范围内，拒绝执行", top, workDir)
	}
	if gitDir == filepath.Join(top, ".git") {
		return nil
	}
	if back, err := os.ReadFile(filepath.Join(gitDir, "gitdir")); err == nil {
		if gitFile, err := filepath.EvalSymlinks(strings.TrimSpace(string(back))); err == nil && gitFile == filepath.Join(top, ".git") {
			return nil
		}
	}
	for dir := filepath.Dir(top); ; dir = filepath.Dir(dir) {
		if pathWithin(filepath.Join(dir, ".git", "modules"), gitDir) {
			return nil
		}
		if dir == filepath.Dir(dir) {
			break
		}
	}
	return fmt.Errorf("git 仓库 %s 不在工作区 %s 范围内，拒绝执行", gitDir, workDir)
}

// pathWithin reports whether path equals parent or is located inside parent.
func pathWithin(parent, path string) bool {
	rel, err := filepath.Rel(parent, path)
	return err == nil && rel != ".." && !strings.HasPrefix(rel, ".."+string(filepath.Separator))
}

// gitFilterOverrides enumerates configured git filter drivers and returns -c
// flags that disable their clean and process commands.
func gitFilterOverrides(ctx context.Context, run gitRunner, workDir string) ([]string, error) {
	out, err := run(ctx, "-C", workDir, "config", "--null", "--name-only", "--get-regexp", `^filter\.`)
	var exitErr interface{ ExitCode() int }
	if errors.As(err, &exitErr) && exitErr.ExitCode() == 1 {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	var overrides []string
	for _, key := range strings.Split(out, "\x00") {
		i := strings.LastIndex(key, ".")
		if i < 0 {
			continue
		}
		// git -c splits key/value on the first '=', so driver names containing
		// '=' cannot be safely overridden.
		if strings.Contains(key, "=") {
			return nil, fmt.Errorf("git 配置中的 filter 驱动名 %q 含 '='，无法安全禁用，拒绝执行", key[:i])
		}
		driver := key[:i]
		overrides = append(overrides,
			"-c", driver+".clean=", "-c", driver+".process=", "-c", driver+".required=false")
	}
	return overrides, nil
}

// execGit invokes git directly without a shell and returns stdout, attaching
// truncated stderr on error.
func execGit(ctx context.Context, args ...string) (string, error) {
	var stdout, stderr bytes.Buffer
	cmd := exec.CommandContext(ctx, "git", args...)
	cmd.Env = gitEnv()
	cmd.Stdout = &stdout
	cmd.Stderr = &stderr
	if err := cmd.Run(); err != nil {
		if errors.Is(err, exec.ErrNotFound) {
			return "", fmt.Errorf("未找到 git 可执行文件：%w", err)
		}
		return "", fmt.Errorf("git 执行失败：%w\n%s", err, truncateOutput(strings.TrimSpace(stderr.String())))
	}
	return stdout.String(), nil
}

// gitEnv returns the host environment stripped of gitLocalEnvVars with
// gitEnvOverrides appended.
func gitEnv() []string {
	env := slices.DeleteFunc(os.Environ(), func(kv string) bool {
		name, _, _ := strings.Cut(kv, "=")
		return slices.Contains(gitLocalEnvVars, name)
	})
	return append(env, gitEnvOverrides...)
}
