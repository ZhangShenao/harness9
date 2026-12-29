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

// bwrapProbeTimeout 是构造时试运行沙箱的超时。
const bwrapProbeTimeout = 10 * time.Second

// NewBwrapEnvironment 构造 bubblewrap 沙箱环境。
// 会按目标策略试运行一次：未安装 bwrap、或系统禁止非特权 user namespace 时
// 返回包装了 ErrBwrapUnavailable 的错误，由调用方决定如何提示和降级。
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

// RunBash 在 bubblewrap 沙箱中执行 bash 命令。
// 语义与 LocalEnvironment 一致：非零退出返回 (错误文本，nil)。
// 输出经临时文件承接，原因同 SeatbeltEnvironment.RunBash。
func (e *BwrapEnvironment) RunBash(ctx context.Context, cmd, workDir string) (string, error) {
	if err := e.verifyWorkDir(); err != nil {
		return "", err
	}
	tmp, err := os.CreateTemp("", "harness9-bwrap-*.log")
	if err != nil {
		return "", fmt.Errorf("创建临时输出文件失败：%w", err)
	}
	defer os.Remove(tmp.Name())
	defer tmp.Close()

	args := e.buildArgs()
	if workDir != "" {
		// 显式 --chdir：目录在沙箱内不可见时报错，而不是静默换到别处执行。
		abs, err := filepath.Abs(workDir)
		if err != nil {
			return "", fmt.Errorf("解析工作目录失败：%w", err)
		}
		args = append(args, "--chdir", abs)
	}
	args = append(args, "--", "bash", "-c", cmd)

	c := exec.CommandContext(ctx, e.bin, args...)
	proc.ConfigureCommand(c)
	// 用新会话代替新进程组：沙箱内进程拿不到控制终端（防 TIOCSTI 注入），
	// pgid 仍等于 pid，取消时依旧整组终止。
	c.SysProcAttr = &syscall.SysProcAttr{Setsid: true}
	c.Stdout = tmp
	c.Stderr = tmp
	runErr := c.Run()

	out, readErr := os.ReadFile(tmp.Name())
	if readErr != nil {
		return "", fmt.Errorf("读取命令输出失败：%w", readErr)
	}
	if runErr != nil {
		return fmt.Sprintf("执行报错: %v\n输出:\n%s", runErr, out), nil
	}
	return string(out), nil
}
