// Package proc 提供跨平台的子进程启动与取消辅助函数。
//
// Unix 上将命令放入独立进程组，并在 CommandContext 取消时向整个进程组发送
// SIGKILL，避免 bash 拉起的后台子进程在超时或 run 取消后变成孤儿。
// Windows 不支持 POSIX 进程组：保持 CommandContext 默认行为，只终止直接子进程。
package proc

import "os/exec"

// ConfigureCommand 配置 cmd，使其在 Unix 上以独立进程组运行，并在 ctx 取消时
// 终止整个进程组。必须在 Start/Run 之前调用，且 cmd 应由 exec.CommandContext 创建。
//
// 正常完成路径不会杀进程组：命令若主动把子进程放到后台并自行退出，后台进程继续运行。
func ConfigureCommand(cmd *exec.Cmd) {
	if cmd == nil {
		return
	}
	setProcessGroup(cmd)
	cmd.Cancel = func() error {
		return cancelCommand(cmd)
	}
}
