//go:build windows

package proc

import (
	"os"
	"os/exec"
)

// setProcessGroup 在 Windows 上为空操作（不支持 POSIX 进程组）。
func setProcessGroup(_ *exec.Cmd) {}

// cancelCommand 在 Windows 上回退为终止直接子进程，与 CommandContext 默认行为一致。
func cancelCommand(cmd *exec.Cmd) error {
	if cmd.Process == nil {
		return os.ErrProcessDone
	}
	return cmd.Process.Kill()
}
