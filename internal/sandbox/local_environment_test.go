package sandbox

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"syscall"
	"testing"
	"time"
)

func TestLocalEnvironment_ID(t *testing.T) {
	env := NewLocalEnvironment()
	if env.ID() == "" {
		t.Error("ID() 不应为空")
	}
}

func TestLocalEnvironment_RunBash_Success(t *testing.T) {
	env := NewLocalEnvironment()
	out, err := env.RunBash(context.Background(), "echo hello", t.TempDir())
	if err != nil {
		t.Fatalf("RunBash 不应返回 Go error: %v", err)
	}
	if out != "hello\n" {
		t.Errorf("RunBash = %q, 期望 %q", out, "hello\n")
	}
}

func TestLocalEnvironment_RunBash_Failure(t *testing.T) {
	env := NewLocalEnvironment()
	out, err := env.RunBash(context.Background(), "exit 1", t.TempDir())
	if err != nil {
		t.Fatalf("RunBash 失败时不应返回 Go error（Self-Correction Loopback）: %v", err)
	}
	if out == "" {
		t.Error("RunBash 失败时应返回非空错误字符串")
	}
}

func TestLocalEnvironment_ReadWriteFile(t *testing.T) {
	env := NewLocalEnvironment()
	dir := t.TempDir()
	path := filepath.Join(dir, "test.txt")

	if err := env.WriteFile(context.Background(), path, []byte("hello")); err != nil {
		t.Fatalf("WriteFile: %v", err)
	}
	data, err := env.ReadFile(context.Background(), path)
	if err != nil {
		t.Fatalf("ReadFile: %v", err)
	}
	if string(data) != "hello" {
		t.Errorf("ReadFile = %q, 期望 hello", data)
	}
}

func TestLocalEnvironment_WriteFile_AutoMkdir(t *testing.T) {
	env := NewLocalEnvironment()
	path := filepath.Join(t.TempDir(), "nested", "dir", "file.txt")

	if err := env.WriteFile(context.Background(), path, []byte("data")); err != nil {
		t.Fatalf("WriteFile（自动创建目录）: %v", err)
	}
	if _, err := os.Stat(path); err != nil {
		t.Errorf("WriteFile 后文件应存在: %v", err)
	}
}

func TestLocalEnvironment_Close(t *testing.T) {
	env := NewLocalEnvironment()
	if err := env.Close(context.Background()); err != nil {
		t.Errorf("LocalEnvironment.Close() 不应返回 error: %v", err)
	}
}

// TestLocalEnvironment_RunBash_ContextCancel 验证 Environment 接口契约：
// ctx 取消后正在运行的命令必须被终止（exec.CommandContext 绑定），
// RunBash 及时返回而非无限阻塞。修复前此用例失败（exec.Command 不感知 ctx）。
func TestLocalEnvironment_RunBash_ContextCancel(t *testing.T) {
	env := NewLocalEnvironment()
	ctx, cancel := context.WithCancel(context.Background())

	done := make(chan struct{})
	var out string
	go func() {
		defer close(done)
		out, _ = env.RunBash(ctx, "sleep 30 && echo never", t.TempDir())
	}()

	cancel() // 立即取消：sleep 应被 SIGKILL 终止

	select {
	case <-done:
		// RunBash 已返回；失败语义通过 Self-Correction Loopback 以文本承载（err==nil）
		if out == "" {
			t.Error("取消后返回的输出不应为空（应包含终止错误信息）")
		}
	case <-time.After(5 * time.Second):
		t.Fatal("ctx 取消后 RunBash 应及时返回，命令未被终止（未绑定 ctx）")
	}
}

// TestLocalEnvironment_RunBash_CancelKillsBackgroundChildren 验证 ctx 取消时
// 终止整个进程组，避免后台子进程变成孤儿并继续持有输出管道。
func TestLocalEnvironment_RunBash_CancelKillsBackgroundChildren(t *testing.T) {
	skipIfWindowsProcessGroup(t)
	env := NewLocalEnvironment()
	dir := t.TempDir()
	bashPIDFile := filepath.Join(dir, "bash.pid")
	childPIDFile := filepath.Join(dir, "child.pid")
	cmd := fmt.Sprintf(`echo $$ > %s; sleep 60 >/dev/null 2>&1 & echo $! > %s; wait`, bashPIDFile, childPIDFile)

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	done := make(chan struct{})
	go func() {
		defer close(done)
		_, _ = env.RunBash(ctx, cmd, dir)
	}()

	bashPID := waitForPIDFile(t, bashPIDFile)
	childPID := waitForPIDFile(t, childPIDFile)
	t.Cleanup(func() {
		_ = syscall.Kill(childPID, syscall.SIGKILL)
		_ = syscall.Kill(bashPID, syscall.SIGKILL)
	})

	cancel()
	select {
	case <-done:
	case <-time.After(5 * time.Second):
		t.Fatal("ctx 取消后 RunBash 应及时返回")
	}

	waitUntilProcessGone(t, bashPID, "bash")
	waitUntilProcessGone(t, childPID, "后台子进程")
}

// TestLocalEnvironment_RunBash_TimeoutKillsBackgroundChildren 验证超时同样终止整个进程组。
func TestLocalEnvironment_RunBash_TimeoutKillsBackgroundChildren(t *testing.T) {
	skipIfWindowsProcessGroup(t)
	env := NewLocalEnvironment()
	dir := t.TempDir()
	bashPIDFile := filepath.Join(dir, "bash.pid")
	childPIDFile := filepath.Join(dir, "child.pid")
	cmd := fmt.Sprintf(`echo $$ > %s; sleep 60 >/dev/null 2>&1 & echo $! > %s; wait`, bashPIDFile, childPIDFile)

	ctx, cancel := context.WithTimeout(context.Background(), time.Second)
	defer cancel()

	done := make(chan struct{})
	go func() {
		defer close(done)
		_, _ = env.RunBash(ctx, cmd, dir)
	}()

	bashPID := waitForPIDFile(t, bashPIDFile)
	childPID := waitForPIDFile(t, childPIDFile)
	t.Cleanup(func() {
		_ = syscall.Kill(childPID, syscall.SIGKILL)
		_ = syscall.Kill(bashPID, syscall.SIGKILL)
	})

	select {
	case <-done:
	case <-time.After(5 * time.Second):
		t.Fatal("超时后 RunBash 应及时返回")
	}

	waitUntilProcessGone(t, bashPID, "bash")
	waitUntilProcessGone(t, childPID, "后台子进程")
}

func skipIfWindowsProcessGroup(t *testing.T) {
	t.Helper()
	if runtime.GOOS == "windows" {
		t.Skip("进程组终止仅在 Unix 上实现")
	}
}

func waitForPIDFile(t *testing.T, path string) int {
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

func waitUntilProcessGone(t *testing.T, pid int, label string) {
	t.Helper()
	deadline := time.Now().Add(2 * time.Second)
	for time.Now().Before(deadline) {
		if processTerminated(pid) {
			return
		}
		time.Sleep(20 * time.Millisecond)
	}
	t.Errorf("%s (PID %d) 在取消/超时后仍在运行", label, pid)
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
