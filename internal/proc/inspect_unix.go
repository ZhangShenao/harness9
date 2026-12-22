//go:build !windows

package proc

import (
	"os"
	"os/exec"
	"strconv"
	"strings"
	"syscall"
)

// Alive 报告 pid 是否仍是真正在运行的进程。
// 僵尸进程（已退出但尚未被回收）视为不存活：syscall.Kill(pid, 0) 对它们仍返回成功。
func Alive(pid int) bool {
	if pid <= 0 {
		return false
	}
	if err := syscall.Kill(pid, 0); err != nil {
		return false
	}
	state, ok := processState(pid)
	if !ok {
		// 读不到状态时保守地认为仍存活，避免把探测失败误判成已退出。
		return true
	}
	return !strings.HasPrefix(state, "Z")
}

// Terminated 报告 pid 已退出或已成为僵尸进程。
func Terminated(pid int) bool {
	return !Alive(pid)
}

// processState 返回进程状态字母。Linux 优先读 /proc/<pid>/stat；
// 其他 Unix（如 macOS）回退到 ps -o state= -p <pid>。
func processState(pid int) (string, bool) {
	if data, err := os.ReadFile("/proc/" + strconv.Itoa(pid) + "/stat"); err == nil {
		stat := string(data)
		end := strings.LastIndex(stat, ")")
		if end >= 0 && end+2 < len(stat) {
			fields := strings.Fields(stat[end+2:])
			if len(fields) > 0 {
				return fields[0], true
			}
		}
	}

	out, err := exec.Command("ps", "-o", "state=", "-p", strconv.Itoa(pid)).Output()
	if err != nil {
		return "", false
	}
	state := strings.TrimSpace(string(out))
	if state == "" {
		return "", false
	}
	return state, true
}
