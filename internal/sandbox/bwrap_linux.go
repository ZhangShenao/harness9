package sandbox

import (
	"context"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"syscall"
	"time"

	"github.com/ZhangShenao/harness9/v2/internal/proc"
)

// bwrapProbeTimeout is the timeout for probing bwrap during construction.
const bwrapProbeTimeout = 10 * time.Second

// NewBwrapEnvironment constructs a bubblewrap sandbox environment on Linux.
// It runs a probe command under the requested policy and returns an error
// wrapping ErrBwrapUnavailable if bwrap is missing or unprivileged user
// namespaces are disallowed by the kernel or security policy.
func NewBwrapEnvironment(ctx context.Context, workDir string, policy BwrapPolicy) (*BwrapEnvironment, error) {
	if policy != BwrapReadOnly && policy != BwrapWorkspaceWrite {
		policy = BwrapWorkspaceWrite
	}
	bin, err := exec.LookPath("bwrap")
	if err != nil {
		return nil, fmt.Errorf("%w：PATH 中找不到 bwrap，请先安装 bubblewrap（如 apt install bubblewrap）", ErrBwrapUnavailable)
	}
	abs, err := filepath.Abs(workDir)
	if err != nil {
		return nil, fmt.Errorf("解析工作目录失败：%w", err)
	}
	env := &BwrapEnvironment{
		id:            "bwrap-" + generateID(),
		bin:           bin,
		policy:        policy,
		workDir:       resolveSubpath(abs),
		configuredDir: abs,
	}

	probeCtx, cancel := context.WithTimeout(ctx, bwrapProbeTimeout)
	defer cancel()
	out, err := exec.CommandContext(probeCtx, bin, append(env.buildArgs(), "--", "true")...).CombinedOutput()
	if err != nil {
		return nil, fmt.Errorf("%w：试运行失败（常见原因：内核或 AppArmor 限制了非特权 user namespace）：%v %s",
			ErrBwrapUnavailable, err, strings.TrimSpace(string(out)))
	}
	if env.workDirInfo, err = os.Stat(env.workDir); err != nil {
		return nil, fmt.Errorf("%w：无法访问工作目录：%v", ErrBwrapUnavailable, err)
	}
	return env, nil
}

// RunBash executes a bash command inside the bubblewrap sandbox.
// A non-zero exit returns (errorString, nil), matching LocalEnvironment.
// Output is captured via a temporary file for the same reason as
// SeatbeltEnvironment.RunBash.
func (e *BwrapEnvironment) RunBash(ctx context.Context, cmd, workDir string) (string, error) {
	out, _, err := e.RunBashWithStatus(ctx, cmd, workDir)
	return out, err
}

// RunBashWithStatus also reports a failed command without parsing its output.
func (e *BwrapEnvironment) RunBashWithStatus(ctx context.Context, cmd, workDir string) (string, bool, error) {
	if err := e.verifyWorkDir(); err != nil {
		return "", false, err
	}
	tmp, err := os.CreateTemp("", "harness9-bwrap-*.log")
	if err != nil {
		return "", false, fmt.Errorf("创建临时输出文件失败：%w", err)
	}
	defer os.Remove(tmp.Name())
	defer tmp.Close()

	args := e.buildArgs()
	if workDir != "" {
		// Pass --chdir explicitly so an inaccessible directory fails instead of
		// silently falling back to another directory.
		abs, err := filepath.Abs(workDir)
		if err != nil {
			return "", false, fmt.Errorf("解析工作目录失败：%w", err)
		}
		args = append(args, "--chdir", abs)
	}
	args = append(args, "--", "bash", "-c", cmd)

	c := exec.CommandContext(ctx, e.bin, args...)
	proc.ConfigureCommand(c)
	// Start a new session so sandboxed processes cannot access the controlling
	// terminal (prevents TIOCSTI injection) while still keeping pgid == pid.
	c.SysProcAttr = &syscall.SysProcAttr{Setsid: true}
	c.Stdout = tmp
	c.Stderr = tmp
	runErr := c.Run()

	out, readErr := os.ReadFile(tmp.Name())
	if readErr != nil {
		return "", false, fmt.Errorf("读取命令输出失败：%w", readErr)
	}
	if runErr != nil {
		return fmt.Sprintf("执行报错: %v\n输出:\n%s", runErr, out), true, nil
	}
	return string(out), false, nil
}
