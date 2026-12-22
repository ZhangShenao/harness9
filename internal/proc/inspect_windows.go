//go:build windows

package proc

// Alive 在 Windows 上不提供 POSIX 进程状态探测。
func Alive(_ int) bool { return false }

// Terminated 在 Windows 上不提供 POSIX 进程状态探测。
func Terminated(_ int) bool { return true }
