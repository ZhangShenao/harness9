// git_status / git_diff / list_tree 的沙箱执行路径。
//
// 注入 sandbox.Environment 后，runGit 与 runGitOutput 的每次 git 调用（仓库位置检查、filter 列表与实际命令）
// 都经 RunBash 在沙箱内执行，参数与环境变量和宿主机路径同源（gitLocalEnvVars、gitEnvOverrides），
// 沙箱内没有 git 或调用失败时返回错误，不回退到宿主机。
// RunBash 只接受 shell 字符串并合并 stdout/stderr，因此每个参数都以单引号转义，
// git 的 stdout 原样输出在随机标记之后，退出码与 stderr 附在第二个标记之后。
package tools

import (
	"context"
	"crypto/rand"
	"fmt"
	"strconv"
	"strings"

	"github.com/ZhangShenao/harness9/v2/internal/sandbox"
)

// gitRunner 以完整参数执行一次 git，返回 stdout。
type gitRunner func(ctx context.Context, args ...string) (string, error)

// newGitRunner 未注入沙箱时返回在宿主机执行的 execGit，否则返回在沙箱内执行的 runner。
func newGitRunner(env sandbox.Environment, workDir string) gitRunner {
	if env == nil {
		return execGit
	}
	return func(ctx context.Context, args ...string) (string, error) {
		return sandboxGit(ctx, env, workDir, args)
	}
}

// gitExitError 表示沙箱内的 git 以非零码退出，ExitCode 与 *exec.ExitError 同义。
type gitExitError struct{ code int }

func (e *gitExitError) Error() string { return fmt.Sprintf("exit status %d", e.code) }

func (e *gitExitError) ExitCode() int { return e.code }

// sandboxGit 在沙箱内执行 git，返回 stdout；失败时与 execGit 一样附带截断后的 stderr。
func sandboxGit(ctx context.Context, env sandbox.Environment, workDir string, args []string) (string, error) {
	marker := rand.Text()
	script, err := gitShellScript(marker, args)
	if err != nil {
		return "", err
	}
	out, err := env.RunBash(ctx, script, workDir)
	if err != nil {
		return "", fmt.Errorf("沙箱内执行 git 失败：%w", err)
	}
	body, ok := strings.CutPrefix(out, marker+"\n")
	end := strings.LastIndex(body, "\n"+marker+" ")
	if !ok || end < 0 {
		return "", fmt.Errorf("沙箱内执行 git 失败：%s", truncateOutput(strings.TrimSpace(out)))
	}
	codeText, stderr, _ := strings.Cut(body[end+len(marker)+2:], "\n")
	code, err := strconv.Atoi(codeText)
	if err != nil {
		return "", fmt.Errorf("沙箱内执行 git 失败：无法解析退出码 %q", codeText)
	}
	stderr = truncateOutput(strings.TrimSpace(stderr))
	switch code {
	case 0:
		return body[:end], nil
	case 127:
		return "", fmt.Errorf("沙箱内未找到 git 可执行文件：%s", stderr)
	default:
		return "", fmt.Errorf("git 执行失败：%w\n%s", &gitExitError{code}, stderr)
	}
}

// gitShellScript 生成在沙箱内执行 git 的 bash 脚本：剔除仓库定位变量、设置 gitEnvOverrides，
// 以 builtin command 跳过名为 git 或 command 的 shell 函数，每个参数单引号转义；stdout 直接输出，stderr 经命令替换捕获后与退出码一起附在标记之后。
func gitShellScript(marker string, args []string) (string, error) {
	var cmd strings.Builder
	for _, kv := range gitEnvOverrides {
		name, value, _ := strings.Cut(kv, "=")
		cmd.WriteString(name + "=" + shellQuote(value) + " ")
	}
	cmd.WriteString("builtin command git")
	for _, arg := range args {
		if strings.ContainsRune(arg, 0) {
			return "", fmt.Errorf("git 执行失败：参数含 NUL 字符")
		}
		cmd.WriteString(" " + shellQuote(arg))
	}
	m := shellQuote(marker)
	return fmt.Sprintf(`unset %s; printf '%%s\n' %s; { e=$(%s 2>&1 1>&3 3>&-); s=$?; } 3>&1; printf '\n%%s %%d\n%%s' %s "$s" "$e"`,
		strings.Join(gitLocalEnvVars, " "), m, cmd.String(), m), nil
}

// shellQuote 把 s 转为 bash 单引号字面量，引号内的任何字符都不会被 shell 解释。
func shellQuote(s string) string {
	return "'" + strings.ReplaceAll(s, "'", `'\''`) + "'"
}
