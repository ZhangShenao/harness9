//go:build !windows

package proc

import (
	"os/exec"
	"syscall"
	"testing"
	"time"
)

func TestTerminated_ZombieCountsAsGone(t *testing.T) {
	cmd := exec.Command("sleep", "60")
	if err := cmd.Start(); err != nil {
		t.Fatalf("Start: %v", err)
	}
	pid := cmd.Process.Pid
	t.Cleanup(func() {
		_ = cmd.Process.Kill()
		_ = cmd.Wait()
	})

	if !Alive(pid) {
		t.Fatalf("sleep (PID %d) 启动后应处于存活状态", pid)
	}

	if err := syscall.Kill(pid, syscall.SIGKILL); err != nil {
		t.Fatalf("Kill: %v", err)
	}

	deadline := time.Now().Add(2 * time.Second)
	for time.Now().Before(deadline) {
		// 故意不 Wait：让子进程保持僵尸，复现 PID 1 不回收孤儿的容器环境。
		if syscall.Kill(pid, 0) == nil && Terminated(pid) {
			if Alive(pid) {
				t.Fatal("僵尸进程不应被 Alive 视为仍在运行")
			}
			return
		}
		if Terminated(pid) && syscall.Kill(pid, 0) != nil {
			// 某些环境会立刻回收，同样算通过。
			return
		}
		time.Sleep(20 * time.Millisecond)
	}
	t.Fatalf("被杀死的进程 (PID %d) 应被视为已终止", pid)
}
