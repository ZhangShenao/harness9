package tools

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"time"
	"unicode/utf8"

	"github.com/ZhangShenao/harness9/v2/internal/proc"
	"github.com/ZhangShenao/harness9/v2/internal/sandbox"
	"github.com/ZhangShenao/harness9/v2/internal/schema"
)

const maxOutputLen = 16000

// defaultBashTimeout is the default per-command timeout for bash execution.
// It can be overridden via WithBashTimeout or per call via timeout_secs.
const defaultBashTimeout = 120 * time.Second

// maxBashTimeout is the upper bound for per-call timeout_secs requests.
const maxBashTimeout = 600 * time.Second

// BashTool implements BaseTool to execute bash commands in workDir.
// When a sandbox.Environment is configured via WithEnvironment, commands run
// inside that environment; otherwise they execute in a local child process.
type BashTool struct {
	workDir string
	env     sandbox.Environment // nil = local execution; non-nil = sandboxed execution
	timeout time.Duration       // per-command timeout; 0 uses defaultBashTimeout
}

// BashOption configures a BashTool.
type BashOption func(*BashTool)

// WithEnvironment sets the sandbox.Environment used to execute bash commands.
// Passing nil leaves local execution enabled.
func WithEnvironment(env sandbox.Environment) BashOption {
	return func(t *BashTool) { t.env = env }
}

// WithBashTimeout sets the default timeout for bash commands, overriding
// defaultBashTimeout. Non-positive durations are ignored.
func WithBashTimeout(d time.Duration) BashOption {
	return func(t *BashTool) {
		if d > 0 {
			t.timeout = d
		}
	}
}

// NewBashTool creates a BashTool bound to workDir with optional settings.
func NewBashTool(workDir string, opts ...BashOption) *BashTool {
	t := &BashTool{workDir: workDir}
	for _, opt := range opts {
		opt(t)
	}
	return t
}

// effectiveTimeout resolves the timeout for a single invocation: perCallSecs
// (clamped to maxBashTimeout) takes precedence, then t.timeout, then
// defaultBashTimeout.
func (t *BashTool) effectiveTimeout(perCallSecs int) time.Duration {
	if perCallSecs > 0 {
		d := time.Duration(perCallSecs) * time.Second
		if d > maxBashTimeout {
			d = maxBashTimeout
		}
		return d
	}
	if t.timeout > 0 {
		return t.timeout
	}
	return defaultBashTimeout
}

// Name returns the tool identifier "bash".
func (t *BashTool) Name() string { return "bash" }

// Definition returns the tool metadata and JSON Schema parameters for bash.
func (t *BashTool) Definition() schema.ToolDefinition {
	return schema.ToolDefinition{
		Name:        t.Name(),
		Description: "在当前工作区执行任意的 bash 命令。支持链式命令 (如 &&)。返回标准输出 (stdout) 和标准错误 (stderr) 的合并内容。",
		InputSchema: map[string]interface{}{
			"type": "object",
			"properties": map[string]interface{}{
				"command": map[string]interface{}{
					"type":        "string",
					"description": "要执行的 bash 命令，例如：ls -la 或 go test ./... 等等",
				},
				"timeout_secs": map[string]interface{}{
					"type":        "integer",
					"description": fmt.Sprintf("可选：本次命令的超时秒数（默认 %d，上限 %d）。运行较慢的测试套件或安装命令时可适当调大。", int(defaultBashTimeout.Seconds()), int(maxBashTimeout.Seconds())),
				},
			},
			"required": []string{"command"},
		},
	}
}

type bashArgs struct {
	Command     string `json:"command"`
	TimeoutSecs int    `json:"timeout_secs,omitempty"`
}

// Execute runs the requested bash command in the configured sandbox or local
// process and returns its truncated combined output.
func (t *BashTool) Execute(ctx context.Context, args json.RawMessage) (string, error) {
	out, _, err := t.executeWithStatus(ctx, args)
	return out, err
}

// Optional extension for environments that fold exit failures into text.
type bashStatusRunner interface {
	RunBashWithStatus(context.Context, string, string) (output string, failed bool, err error)
}

func (t *BashTool) executeWithStatus(ctx context.Context, args json.RawMessage) (string, bool, error) {
	var input bashArgs
	if err := json.Unmarshal(args, &input); err != nil {
		return "", false, fmt.Errorf("参数解析失败：%w", err)
	}
	if input.Command == "" {
		return "Error: 命令为空字符串", true, nil
	}

	timeout := t.effectiveTimeout(input.TimeoutSecs)
	timeoutCtx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()

	if t.env != nil {
		return t.runInSandbox(timeoutCtx, input.Command, timeout)
	}
	return t.runLocal(timeoutCtx, input.Command, timeout)
}

// runInSandbox executes cmd through the configured sandbox.Environment.
// Because Environment.RunBash folds non-zero exits into the returned output,
// this method checks ctx.Err() explicitly and appends timeoutBanner on timeout.
func (t *BashTool) runInSandbox(ctx context.Context, cmd string, timeout time.Duration) (string, bool, error) {
	var out string
	var err error
	var failed bool
	if env, ok := t.env.(bashStatusRunner); ok {
		out, failed, err = env.RunBashWithStatus(ctx, cmd, t.workDir)
	} else {
		out, err = t.env.RunBash(ctx, cmd, t.workDir)
	}
	if ctx.Err() == context.DeadlineExceeded {
		return truncateOutput(out) + timeoutBanner(timeout), true, nil
	}
	if err != nil {
		return fmt.Sprintf("执行报错: %v", err), true, nil
	}
	if out == "" && !failed {
		return "命令执行成功，无终端输出。", false, nil
	}
	return truncateOutput(out), failed, nil
}

// runLocal executes cmd in a local child process. Output is redirected to a
// temporary file rather than a pipe so detached background child processes
// cannot keep the pipe open and block Wait after bash exits. On Unix, the
// command runs in its own process group so cancellation or timeout terminates
// the whole group without killing background processes on normal completion.
func (t *BashTool) runLocal(ctx context.Context, cmd string, timeout time.Duration) (string, bool, error) {
	tmp, err := os.CreateTemp("", "harness9-bash-*.log")
	if err != nil {
		return "", false, fmt.Errorf("创建临时输出文件失败：%w", err)
	}
	defer os.Remove(tmp.Name())
	defer tmp.Close()

	c := exec.CommandContext(ctx, "bash", "-c", cmd)
	proc.ConfigureCommand(c)
	c.Dir = t.workDir
	c.Stdout = tmp
	c.Stderr = tmp
	runErr := c.Run()

	out, readErr := os.ReadFile(tmp.Name())
	if readErr != nil {
		return "", false, fmt.Errorf("读取命令输出失败：%w", readErr)
	}
	outputStr := string(out)

	if ctx.Err() == context.DeadlineExceeded {
		// Truncate first so the timeout banner is never cut off.
		return truncateOutput(outputStr) + timeoutBanner(timeout), true, nil
	}
	if runErr != nil {
		return fmt.Sprintf("执行报错: %v\n输出:\n%s", runErr, truncateOutput(outputStr)), true, nil
	}
	if outputStr == "" {
		return "命令执行成功，无终端输出。", false, nil
	}
	return truncateOutput(outputStr), false, nil
}

// timeoutBanner returns a machine-readable notice indicating the command timed out.
func timeoutBanner(timeout time.Duration) string {
	return fmt.Sprintf("\n\n[TIMEOUT %s: 命令超时被强制终止，这不是代码错误。"+
		"如在跑测试/安装：尝试只跑单个测试、或用 timeout_secs 调大超时。]", timeout)
}

// truncateOutput trims s to maxOutputLen while preserving both the head (1/3)
// and tail (2/3) on valid UTF-8 rune boundaries so trailing diagnostics such as
// test failure summaries remain visible.
func truncateOutput(s string) string {
	if len(s) <= maxOutputLen {
		return s
	}
	// Keep 1/3 head and 2/3 tail because trailing error summaries are more useful.
	headLen := maxOutputLen / 3
	tailLen := maxOutputLen - headLen
	head := trimToValidUTF8Suffix(s[:headLen])
	tail := trimToValidUTF8Prefix(s[len(s)-tailLen:])
	elided := len(s) - len(head) - len(tail)
	return fmt.Sprintf("%s\n\n...[输出过长，中间 %d 字节已截断，保留首尾；如需完整内容请缩小命令范围]...\n\n%s", head, elided, tail)
}

// trimToValidUTF8Suffix strips trailing incomplete UTF-8 bytes from s.
func trimToValidUTF8Suffix(s string) string {
	for len(s) > 0 && !utf8.ValidString(s) {
		s = s[:len(s)-1]
	}
	return s
}

// trimToValidUTF8Prefix strips leading incomplete UTF-8 bytes from s.
func trimToValidUTF8Prefix(s string) string {
	for len(s) > 0 && !utf8.ValidString(s) {
		s = s[1:]
	}
	return s
}
