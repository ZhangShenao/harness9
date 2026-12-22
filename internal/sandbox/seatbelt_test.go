package sandbox

import (
	"context"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"syscall"
	"testing"
	"time"
)

// 本文件是 SeatbeltEnvironment 的真实沙箱冒烟测试（依赖 macOS sandbox-exec）。
// 非 darwin 或缺少 sandbox-exec 时自动跳过。

func skipNoSeatbelt(t *testing.T) {
	t.Helper()
	if runtime.GOOS != "darwin" {
		t.Skip("Seatbelt 仅在 macOS 上可用")
	}
	if _, err := exec.LookPath("sandbox-exec"); err != nil {
		t.Skip("sandbox-exec 不可用")
	}
}

// isDarwin 供纯函数用例判断平台语义。
var isDarwin = runtime.GOOS == "darwin"

// TestSeatbeltWorkspaceWrite 验证工作区写档：workDir 可写、全盘可读。
func TestSeatbeltWorkspaceWrite(t *testing.T) {
	skipNoSeatbelt(t)
	env := NewSeatbeltEnvironment(t.TempDir(), SeatbeltWorkspaceWrite)
	ctx := context.Background()

	out, err := env.RunBash(ctx, `echo -n ok > inside.txt && cat inside.txt`, env.workDir)
	if err != nil {
		t.Fatalf("RunBash: %v", err)
	}
	if strings.TrimSpace(out) != "ok" {
		t.Fatalf("工作区写入+回读失败: %q", out)
	}

	out, err = env.RunBash(ctx, `cat /etc/hosts | head -1`, env.workDir)
	if err != nil {
		t.Fatalf("RunBash(读系统文件): %v", err)
	}
	if strings.TrimSpace(out) == "" {
		t.Fatalf("/etc/hosts 读取结果为空")
	}

	// 可写根之外（HOME 根目录）应被拒绝
	out, _ = env.RunBash(ctx, `echo leak > $HOME/seatbelt_leak_test.txt 2>&1; echo exit=$?`, env.workDir)
	if !strings.Contains(out, "exit=1") || !strings.Contains(out, "not permitted") {
		t.Fatalf("可写根之外写入应被拒绝: %q", out)
	}
}

// TestSeatbeltReadOnly 验证只读档：写操作被拒绝。
func TestSeatbeltReadOnly(t *testing.T) {
	skipNoSeatbelt(t)
	env := NewSeatbeltEnvironment(t.TempDir(), SeatbeltReadOnly)
	ctx := context.Background()

	if env.Policy() != SeatbeltReadOnly {
		t.Fatalf("策略档位不符: %s", env.Policy())
	}

	out, _ := env.RunBash(ctx, `touch write_test.txt 2>&1; echo exit=$?`, env.workDir)
	if !strings.Contains(out, "exit=1") || !strings.Contains(out, "not permitted") {
		t.Fatalf("只读档下 workDir 写入应被拒绝: %q", out)
	}

	// 读操作不受影响
	out, err := env.RunBash(ctx, `cat /etc/hosts | head -1`, env.workDir)
	if err != nil || strings.TrimSpace(out) == "" {
		t.Fatalf("只读档下读取应放行: out=%q err=%v", out, err)
	}
}

// TestSeatbeltNetworkPolicy 验证网络策略：只读禁网、工作区写允许网络访问。
// 用本机回环端口区分"被沙箱拒绝"（not permitted）与"正常拒绝连接"（refused）。
func TestSeatbeltNetworkPolicy(t *testing.T) {
	skipNoSeatbelt(t)
	ctx := context.Background()

	// 只读档：连接尝试被沙箱拦截
	ro := NewSeatbeltEnvironment(t.TempDir(), SeatbeltReadOnly)
	out, _ := ro.RunBash(ctx, `echo > /dev/tcp/127.0.0.1/65530 2>&1; echo exit=$?`, ro.workDir)
	if strings.Contains(out, "exit=0") {
		t.Fatalf("只读档不应有网络出站: %q", out)
	}
	if !strings.Contains(out, "not permitted") && !strings.Contains(out, "exit=1") {
		t.Fatalf("只读档网络拒绝形态不符: %q", out)
	}

	// 工作区写档：允许网络（连未监听端口应得到 refused 而非 not permitted）
	ww := NewSeatbeltEnvironment(t.TempDir(), SeatbeltWorkspaceWrite)
	out, _ = ww.RunBash(ctx, `echo > /dev/tcp/127.0.0.1/65530 2>&1; echo exit=$?`, ww.workDir)
	if strings.Contains(out, "not permitted") {
		t.Fatalf("工作区写档不应拦截网络: %q", out)
	}
}

// TestSeatbeltProfileBuild 纯函数校验 profile 生成规则（无需 sandbox-exec）。
func TestSeatbeltProfileBuild(t *testing.T) {
	if !isDarwin {
		t.Skip("仅验证 darwin 语义")
	}
	workDir := "/tmp/proj"
	ww := NewSeatbeltEnvironment(workDir, SeatbeltWorkspaceWrite)
	profile := ww.buildProfile()
	for _, want := range []string{"(deny default)", "system.sb", "(allow file-read*)", "(allow network*)", "(allow file-write*"} {
		if !strings.Contains(profile, want) {
			t.Fatalf("workspace-write profile 缺少 %q:\n%s", want, profile)
		}
	}

	ro := NewSeatbeltEnvironment(workDir, SeatbeltReadOnly)
	roProfile := ro.buildProfile()
	if strings.Contains(roProfile, "(allow network") || strings.Contains(roProfile, "(allow file-write") {
		t.Fatalf("read-only profile 不应包含写/网络放行:\n%s", roProfile)
	}

	// 可写根必须做符号链接解析（macOS /tmp → /private/tmp）
	roots := ww.writableRoots()
	foundWorkDir := false
	for _, r := range roots {
		if strings.HasSuffix(r, "proj") {
			foundWorkDir = true
		}
	}
	if !foundWorkDir {
		t.Fatalf("可写根应包含 workDir: %v", roots)
	}
}

// TestSeatbeltEnvironment_RunBash_CancelKillsBackgroundChildren 验证 Seatbelt
// 路径在 ctx 取消时终止 sandbox-exec 及其 bash 后代进程。
func TestSeatbeltEnvironment_RunBash_CancelKillsBackgroundChildren(t *testing.T) {
	skipNoSeatbelt(t)
	env := NewSeatbeltEnvironment(t.TempDir(), SeatbeltWorkspaceWrite)
	bashPIDFile := filepath.Join(env.workDir, "bash.pid")
	childPIDFile := filepath.Join(env.workDir, "child.pid")
	cmd := fmt.Sprintf(`echo $$ > %s; sleep 60 >/dev/null 2>&1 & echo $! > %s; wait`, bashPIDFile, childPIDFile)

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	done := make(chan struct{})
	go func() {
		defer close(done)
		_, _ = env.RunBash(ctx, cmd, env.workDir)
	}()

	bashPID := waitForSeatbeltPIDFile(t, bashPIDFile)
	childPID := waitForSeatbeltPIDFile(t, childPIDFile)
	t.Cleanup(func() {
		_ = syscall.Kill(childPID, syscall.SIGKILL)
		_ = syscall.Kill(bashPID, syscall.SIGKILL)
	})

	cancel()
	select {
	case <-done:
	case <-time.After(5 * time.Second):
		t.Fatal("ctx 取消后 Seatbelt RunBash 应及时返回")
	}

	waitUntilSeatbeltProcessGone(t, bashPID, "bash")
	waitUntilSeatbeltProcessGone(t, childPID, "后台子进程")
}

// TestSeatbeltEnvironment_RunBash_TimeoutKillsBackgroundChildren 验证超时同样终止进程组。
func TestSeatbeltEnvironment_RunBash_TimeoutKillsBackgroundChildren(t *testing.T) {
	skipNoSeatbelt(t)
	env := NewSeatbeltEnvironment(t.TempDir(), SeatbeltWorkspaceWrite)
	bashPIDFile := filepath.Join(env.workDir, "bash.pid")
	childPIDFile := filepath.Join(env.workDir, "child.pid")
	cmd := fmt.Sprintf(`echo $$ > %s; sleep 60 >/dev/null 2>&1 & echo $! > %s; wait`, bashPIDFile, childPIDFile)

	ctx, cancel := context.WithTimeout(context.Background(), time.Second)
	defer cancel()

	done := make(chan struct{})
	go func() {
		defer close(done)
		_, _ = env.RunBash(ctx, cmd, env.workDir)
	}()

	bashPID := waitForSeatbeltPIDFile(t, bashPIDFile)
	childPID := waitForSeatbeltPIDFile(t, childPIDFile)
	t.Cleanup(func() {
		_ = syscall.Kill(childPID, syscall.SIGKILL)
		_ = syscall.Kill(bashPID, syscall.SIGKILL)
	})

	select {
	case <-done:
	case <-time.After(5 * time.Second):
		t.Fatal("超时后 Seatbelt RunBash 应及时返回")
	}

	waitUntilSeatbeltProcessGone(t, bashPID, "bash")
	waitUntilSeatbeltProcessGone(t, childPID, "后台子进程")
}

// TestSeatbeltEnvironment_RunBash_BackgroundedProcessDoesNotHang 验证正常完成后台任务
// 仍立即返回，且不会误杀后台进程。
func TestSeatbeltEnvironment_RunBash_BackgroundedProcessDoesNotHang(t *testing.T) {
	skipNoSeatbelt(t)
	env := NewSeatbeltEnvironment(t.TempDir(), SeatbeltWorkspaceWrite)
	cmd := fmt.Sprintf(`nohup sleep 20 > %s 2>&1 & echo "PID:$!"`, filepath.Join(env.workDir, "bg.log"))

	start := time.Now()
	out, err := env.RunBash(context.Background(), cmd, env.workDir)
	elapsed := time.Since(start)
	if err != nil {
		t.Fatalf("RunBash: %v", err)
	}
	if elapsed > 3*time.Second {
		t.Fatalf("应在后台进程退出前就返回，实际耗时 %v", elapsed)
	}
	pidLine := strings.TrimSpace(out)
	if !strings.HasPrefix(pidLine, "PID:") {
		t.Fatalf("应捕获后台进程 PID，got %q", out)
	}
	pid, err := strconv.Atoi(strings.TrimPrefix(pidLine, "PID:"))
	if err != nil {
		t.Fatalf("解析后台进程 PID 失败: %v, 原始输出: %q", err, out)
	}
	t.Cleanup(func() {
		_ = syscall.Kill(pid, syscall.SIGKILL)
	})
	time.Sleep(200 * time.Millisecond)
	if err := syscall.Kill(pid, 0); err != nil {
		t.Errorf("后台进程（PID %d）应仍在运行: %v", pid, err)
	}
}

func waitForSeatbeltPIDFile(t *testing.T, path string) int {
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

func waitUntilSeatbeltProcessGone(t *testing.T, pid int, label string) {
	t.Helper()
	deadline := time.Now().Add(2 * time.Second)
	for time.Now().Before(deadline) {
		if seatbeltProcessTerminated(pid) {
			return
		}
		time.Sleep(20 * time.Millisecond)
	}
	t.Errorf("%s (PID %d) 在取消/超时后仍在运行", label, pid)
}

// seatbeltProcessTerminated 把僵尸进程视为已终止。macOS 通常没有 /proc，
// 此时回退到 kill(pid, 0)；Linux 容器里再读 /proc/<pid>/stat 识别状态 Z。
func seatbeltProcessTerminated(pid int) bool {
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
