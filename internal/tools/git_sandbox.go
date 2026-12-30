package tools

import (
	"context"
	"crypto/rand"
	"fmt"
	"strconv"
	"strings"

	"github.com/ZhangShenao/harness9/v2/internal/sandbox"
)

// gitRunner executes git with the given arguments and returns stdout.
type gitRunner func(ctx context.Context, args ...string) (string, error)

// newGitRunner returns execGit when env is nil, or a runner that executes git
// inside env via RunBash.
func newGitRunner(env sandbox.Environment, workDir string) gitRunner {
	if env == nil {
		return execGit
	}
	return func(ctx context.Context, args ...string) (string, error) {
		return sandboxGit(ctx, env, workDir, args)
	}
}

// gitExitError represents a non-zero exit code from git inside a sandbox.
type gitExitError struct{ code int }

func (e *gitExitError) Error() string { return fmt.Sprintf("exit status %d", e.code) }

func (e *gitExitError) ExitCode() int { return e.code }

// sandboxGit runs git inside env via RunBash, demultiplexing stdout, stderr,
// and exit status using a random delimiter marker.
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

// gitShellScript builds a bash script that unsets gitLocalEnvVars, applies
// gitEnvOverrides, invokes `builtin command git` with single-quoted arguments,
// and frames stdout, exit code, and stderr with marker.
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

// shellQuote encodes s as a bash single-quoted string literal.
func shellQuote(s string) string {
	return "'" + strings.ReplaceAll(s, "'", `'\''`) + "'"
}
