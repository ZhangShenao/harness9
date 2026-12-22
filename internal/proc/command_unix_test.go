//go:build !windows

package proc

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"
	"testing"
	"time"
)

func TestConfigureCommand_CancelKillsProcessGroup(t *testing.T) {
	dir := t.TempDir()
	childPIDFile := filepath.Join(dir, "child.pid")
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	cmd := exec.CommandContext(ctx, "bash", "-c", "sleep 60 >/dev/null 2>&1 & echo $! > "+childPIDFile+"; wait")
	ConfigureCommand(cmd)
	if err := cmd.Start(); err != nil {
		t.Fatalf("Start: %v", err)
	}

	childPID := waitForPID(t, childPIDFile)
	t.Cleanup(func() {
		_ = syscall.Kill(childPID, syscall.SIGKILL)
		if cmd.Process != nil {
			_ = cmd.Process.Kill()
		}
	})

	cancel()
	_ = cmd.Wait()

	deadline := time.Now().Add(2 * time.Second)
	for time.Now().Before(deadline) {
		if processTerminated(childPID) {
			return
		}
		time.Sleep(20 * time.Millisecond)
	}
	t.Errorf("后台子进程 (PID %d) 在取消后仍在运行", childPID)
}

// processTerminated 把已退出但尚未被 PID 1 回收的僵尸进程视为已终止。
// syscall.Kill(pid, 0) 对僵尸进程仍返回成功，在不回收孤儿的容器里会误判。
func processTerminated(pid int) bool {
	if err := syscall.Kill(pid, 0); err != nil {
		return true
	}
	data, err := os.ReadFile("/proc/" + strconv.Itoa(pid) + "/stat")
	if err != nil {
		return false
	}
	stat := string(data)
	end := strings.LastIndex(stat, ")")
	if end < 0 || end+2 >= len(stat) {
		return false
	}
	fields := strings.Fields(stat[end+2:])
	return len(fields) > 0 && fields[0] == "Z"
}

func waitForPID(t *testing.T, path string) int {
	t.Helper()
	deadline := time.Now().Add(3 * time.Second)
	for time.Now().Before(deadline) {
		data, err := os.ReadFile(path)
		if err == nil {
			pid, convErr := strconv.Atoi(strings.TrimSpace(string(data)))
			if convErr == nil && pid > 0 {
				return pid
			}
		}
		time.Sleep(20 * time.Millisecond)
	}
	t.Fatalf("等待 PID 文件超时: %s", path)
	return 0
}
