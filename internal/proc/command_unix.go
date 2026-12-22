//go:build !windows

package proc

import (
	"os"
	"os/exec"
	"syscall"
)

// setProcessGroup 将子进程放入独立进程组（pgid == child pid）。
// 与 internal/mcp/transport_proc_unix.go 的 setPgid 约定一致。
func setProcessGroup(cmd *exec.Cmd) {
	cmd.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}
}

// cancelCommand 向以 child pid 为 pgid 的整个进程组发送 SIGKILL。
// 组 kill 失败时回退到终止直接子进程，与 MCP Close() 的兜底策略一致。
func cancelCommand(cmd *exec.Cmd) error {
	if cmd.Process == nil {
		return os.ErrProcessDone
	}
	if err := syscall.Kill(-cmd.Process.Pid, syscall.SIGKILL); err != nil {
		return cmd.Process.Kill()
	}
	return nil
}
