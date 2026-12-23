// 内置工具：GitDiff（只读 git 差异查询工具）。
//
// 在 workDir 范围内查看未暂存或已暂存的改动，加固方式见 git_status.go 的 runGit。
// 未暂存改动使用 plumbing 命令 `git diff-files -p`：porcelain `git diff` 即使带
// --no-optional-locks 也会回写 index 刷新 stat 信息，而 diff-files 从不写 index。
// 可选 path 经 safePath 校验后以相对路径放在 "--" 之后，并启用 --literal-pathspecs，
// 不会被解析为选项或 pathspec magic。
// --submodule=short 防止仓库配置 diff.submodule=diff 时 `diff --cached` 在子模块内启动
// 不带 --no-ext-diff/--no-textconv 的子 git 进程；--relative 使输出路径与 read_file 一致（相对 workDir）。
package tools

import (
	"context"
	"encoding/json"
	"fmt"
	"path/filepath"

	"github.com/ZhangShenao/harness9/v2/internal/sandbox"
	"github.com/ZhangShenao/harness9/v2/internal/schema"
)

// GitDiffTool 实现 BaseTool 接口，只读查看 workDir 的 git 差异。
type GitDiffTool struct {
	workDir string
	env     sandbox.Environment // nil = 宿主机执行；非 nil = 在沙箱内执行 git
}

// GitDiffOption 是 GitDiffTool 的功能选项函数。
type GitDiffOption func(*GitDiffTool)

// GitDiffWithEnvironment 注入执行环境，git 将在沙箱内执行；env 为 nil 时在宿主机执行。
func GitDiffWithEnvironment(env sandbox.Environment) GitDiffOption {
	return func(t *GitDiffTool) { t.env = env }
}

// NewGitDiffTool 创建绑定到指定工作区的 git 差异查询工具。
func NewGitDiffTool(workDir string, opts ...GitDiffOption) *GitDiffTool {
	t := &GitDiffTool{workDir: filepath.Clean(workDir)}
	for _, opt := range opts {
		opt(t)
	}
	return t
}

// Name 返回工具标识符 "git_diff"。
func (t *GitDiffTool) Name() string { return "git_diff" }

// Definition 返回工具元信息，包含描述和 JSON Schema 参数定义。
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

// Execute 执行 git 差异查询，默认只覆盖 workDir 范围内的文件。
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
