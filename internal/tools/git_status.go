// 内置工具：GitStatus（只读 git 状态查询工具）。
//
// 在 workDir 范围内执行 `git status --porcelain=v1 --branch`，返回机器可读的工作区状态。
// 所有 git 调用都经过 runGit 加固，保证只读，且不会执行仓库配置中声明的外部程序：
//  1. --no-optional-locks：status 不回写 index（因此也不会触发 post-index-change 钩子）
//  2. core.fsmonitor 置空：不运行仓库配置的 fsmonitor 钩子
//  3. 清空所有 filter.<name>.clean/process：不运行 clean 过滤器
//  4. GIT_ALLOW_PROTOCOL 置空：禁止任何传输协议，且优先于仓库配置的 protocol.<name>.allow；
//     GIT_NO_LAZY_FETCH=1（识别该变量的 git，如 2.45+ 及 Ubuntu 回移该修复的 2.43）不启动 partial clone 的按需拉取，
//     否则被拒绝的拉取仍会先写入 remote.<name>.partialclonefilter
//  5. --ignore-submodules=dirty：不进入子模块工作区再启动 git 进程
//
// git 实际读取的仓库由 .git 文件、core.worktree 与 GIT_DIR 等环境变量决定，
// 因此 runGit 会剔除继承的仓库定位环境变量，并拒绝 .git 文件或 core.worktree 指向其他仓库等常见情形；
// 这不是完整边界（workDir 内的 .git 仍可借 commondir、符号链接等读取其他仓库）。
// 过滤器列表与实际命令分两次读取配置，无法与并发改写 .git/config 的进程原子化；
// 注入 sandbox.Environment 时 git 在沙箱内执行（见 git_sandbox.go），竞态的后果不超出沙箱。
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

// gitLocalEnvVars 是 `git rev-parse --local-env-vars` 列出的仓库定位变量，继承自宿主进程时会把 git 引向其他仓库。
var gitLocalEnvVars = []string{
	"GIT_ALTERNATE_OBJECT_DIRECTORIES", "GIT_CONFIG", "GIT_CONFIG_PARAMETERS", "GIT_CONFIG_COUNT",
	"GIT_OBJECT_DIRECTORY", "GIT_DIR", "GIT_WORK_TREE", "GIT_IMPLICIT_WORK_TREE", "GIT_GRAFT_FILE",
	"GIT_INDEX_FILE", "GIT_NO_REPLACE_OBJECTS", "GIT_REPLACE_REF_BASE", "GIT_PREFIX",
	"GIT_SHALLOW_FILE", "GIT_COMMON_DIR",
}

// gitEnvOverrides 追加到 git 的环境：禁止一切传输协议与 partial clone 的按需拉取。
var gitEnvOverrides = []string{"GIT_ALLOW_PROTOCOL=", "GIT_NO_LAZY_FETCH=1"}

// GitStatusTool 实现 BaseTool 接口，只读查询 workDir 的 git 状态。
type GitStatusTool struct {
	workDir string
	env     sandbox.Environment // nil = 宿主机执行；非 nil = 在沙箱内执行 git
}

// GitStatusOption 是 GitStatusTool 的功能选项函数。
type GitStatusOption func(*GitStatusTool)

// GitStatusWithEnvironment 注入执行环境，git 将在沙箱内执行；env 为 nil 时在宿主机执行。
func GitStatusWithEnvironment(env sandbox.Environment) GitStatusOption {
	return func(t *GitStatusTool) { t.env = env }
}

// NewGitStatusTool 创建绑定到指定工作区的 git 状态查询工具。
func NewGitStatusTool(workDir string, opts ...GitStatusOption) *GitStatusTool {
	t := &GitStatusTool{workDir: filepath.Clean(workDir)}
	for _, opt := range opts {
		opt(t)
	}
	return t
}

// Name 返回工具标识符 "git_status"。
func (t *GitStatusTool) Name() string { return "git_status" }

// Definition 返回工具元信息，包含描述和 JSON Schema 参数定义。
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

// Execute 执行 git status，仅列出 workDir 范围内的变更。
func (t *GitStatusTool) Execute(ctx context.Context, _ json.RawMessage) (string, error) {
	return runGit(ctx, newGitRunner(t.env, t.workDir), t.workDir, "status", "--porcelain=v1", "--branch", "--ignore-submodules=dirty", "--", ".")
}

// runGit 经 run 在 workDir 下以只读加固参数执行 git 子命令，返回截断后的 stdout。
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

// runGitOutput 与 runGit 加固方式相同，返回未截断的 stdout。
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

// checkGitRepoInScope 要求 git 的工作区根目录是 workDir 或其上级，且仓库目录是
// <工作区根>/.git、上级仓库 .git/modules 下的目录（子模块），或指回本工作区的 linked worktree。
// 由此拒绝指向其他仓库的 .git 文件与指向其他目录的 core.worktree。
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

// pathWithin 判断 path 是否等于 parent 或位于其下。
func pathWithin(parent, path string) bool {
	rel, err := filepath.Rel(parent, path)
	return err == nil && rel != ".." && !strings.HasPrefix(rel, ".."+string(filepath.Separator))
}

// gitFilterOverrides 列出所有已配置的 filter 驱动，返回把其 clean/process 置空的 -c 参数，
// 使 status/diff 计算工作区文件哈希时不运行任何过滤器程序。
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
		// git -c 以第一个 '=' 分隔键值，含 '=' 的驱动名无法被安全覆盖。
		if strings.Contains(key, "=") {
			return nil, fmt.Errorf("git 配置中的 filter 驱动名 %q 含 '='，无法安全禁用，拒绝执行", key[:i])
		}
		driver := key[:i]
		overrides = append(overrides,
			"-c", driver+".clean=", "-c", driver+".process=", "-c", driver+".required=false")
	}
	return overrides, nil
}

// execGit 以参数列表（不经 shell）执行 git，返回 stdout；失败时附带截断后的 stderr。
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

// gitEnv 返回去掉仓库定位变量、禁止一切传输协议与按需拉取的环境。
func gitEnv() []string {
	env := slices.DeleteFunc(os.Environ(), func(kv string) bool {
		name, _, _ := strings.Cut(kv, "=")
		return slices.Contains(gitLocalEnvVars, name)
	})
	return append(env, gitEnvOverrides...)
}
