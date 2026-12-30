package tools

import (
	"context"
	"encoding/json"
	"fmt"
	"path/filepath"

	"github.com/ZhangShenao/harness9/v2/internal/sandbox"
	"github.com/ZhangShenao/harness9/v2/internal/schema"
)

// GitDiffTool implements BaseTool to inspect unstaged or staged git diffs
// within workDir in read-only hardened mode.
type GitDiffTool struct {
	workDir string
	env     sandbox.Environment // nil = run git on host; non-nil = run git in sandbox
}

// GitDiffOption configures a GitDiffTool.
type GitDiffOption func(*GitDiffTool)

// GitDiffWithEnvironment sets the sandbox.Environment used to run git.
// Passing nil runs git on the host.
func GitDiffWithEnvironment(env sandbox.Environment) GitDiffOption {
	return func(t *GitDiffTool) { t.env = env }
}

// NewGitDiffTool creates a GitDiffTool restricted to the cleaned workDir.
func NewGitDiffTool(workDir string, opts ...GitDiffOption) *GitDiffTool {
	t := &GitDiffTool{workDir: filepath.Clean(workDir)}
	for _, opt := range opts {
		opt(t)
	}
	return t
}

// Name returns the tool identifier "git_diff".
func (t *GitDiffTool) Name() string { return "git_diff" }

// Definition returns the tool metadata and JSON Schema parameters for git_diff.
func (t *GitDiffTool) Definition() schema.ToolDefinition {
	return schema.ToolDefinition{
		Name: t.Name(),
		Description: "只读查看当前工作区的 git 差异（unified diff），不会修改仓库。" +
			"默认显示未暂存的改动；staged=true 时显示已暂存（git add 后）的改动。未跟踪文件不出现在 diff 中，请用 git_status 查看。" +
			"路径相对于工作区。使用 clean 过滤器（如 Git LFS、git-crypt）的文件可能被误报为已修改。",
		InputSchema: map[string]interface{}{
			"type": "object",
			"properties": map[string]interface{}{
				"path": map[string]interface{}{
					"type":        "string",
					"description": "可选：只显示该文件或目录的差异，如 src/main.go；必须位于工作区内",
				},
				"staged": map[string]interface{}{
					"type":        "boolean",
					"description": "可选：true 显示已暂存的改动（相当于 git diff --cached），默认 false",
				},
			},
		},
	}
}

type gitDiffArgs struct {
	Path   string `json:"path,omitempty"`
	Staged bool   `json:"staged,omitempty"`
}

// Execute returns the unified diff for workDir (or the validated optional path)
// using plumbing diff-files for unstaged changes and diff --cached for staged
// changes.
func (t *GitDiffTool) Execute(ctx context.Context, args json.RawMessage) (string, error) {
	var input gitDiffArgs
	if err := json.Unmarshal(args, &input); err != nil {
		return "", fmt.Errorf("参数解析失败：%w", err)
	}

	pathspec := "."
	if input.Path != "" {
		fullPath, err := safePath(t.workDir, input.Path)
		if err != nil {
			return "", err
		}
		if pathspec, err = filepath.Rel(t.workDir, fullPath); err != nil {
			return "", fmt.Errorf("解析路径失败：%w", err)
		}
	}

	gitArgs := []string{"diff-files", "-p"}
	if input.Staged {
		gitArgs = []string{"diff", "--cached"}
	}
	return runGit(ctx, newGitRunner(t.env, t.workDir), t.workDir, append(gitArgs,
		"--no-ext-diff", "--no-textconv", "--no-color", "--submodule=short", "--ignore-submodules=dirty",
		"--relative", "--", pathspec)...)
}
