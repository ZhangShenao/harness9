package sandbox

import (
	"context"
	"errors"
	"fmt"
	"net"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// newTestBwrap 在 bwrap 不可用的环境（未安装、容器内禁止 user namespace）下跳过测试。
func newTestBwrap(t *testing.T, workDir string, policy BwrapPolicy) *BwrapEnvironment {
	t.Helper()
	env, err := NewBwrapEnvironment(context.Background(), workDir, policy)
	if errors.Is(err, ErrBwrapUnavailable) {
		t.Skipf("跳过: %v", err)
	}
	if err != nil {
		t.Fatal(err)
	}
	return env
}

func runBwrap(t *testing.T, env *BwrapEnvironment, cmd string) string {
	t.Helper()
	out, err := env.RunBash(context.Background(), cmd, env.workDir)
	if err != nil {
		t.Fatalf("RunBash(%q): %v", cmd, err)
	}
	return out
}

func TestNewBwrapEnvironment_NotInstalled(t *testing.T) {
	t.Setenv("PATH", t.TempDir())
	_, err := NewBwrapEnvironment(context.Background(), t.TempDir(), BwrapWorkspaceWrite)
	if !errors.Is(err, ErrBwrapUnavailable) || !strings.Contains(err.Error(), "bubblewrap") {
		t.Fatalf("应返回可读的 ErrBwrapUnavailable，实际: %v", err)
	}
}

func TestBwrapEnvironment_WorkspaceWrite(t *testing.T) {
	// TMPDIR 指向独立目录，使 outside 不落在任何可写根内。
	base := t.TempDir()
	workDir := filepath.Join(base, "work")
	outside := filepath.Join(base, "outside")
	tmpDir := filepath.Join(base, "tmp")
	for _, dir := range []string{workDir, outside, tmpDir} {
		if err := os.Mkdir(dir, 0o755); err != nil {
			t.Fatal(err)
		}
	}
	t.Setenv("TMPDIR", tmpDir)
	env := newTestBwrap(t, workDir, BwrapWorkspaceWrite)

	runBwrap(t, env, "echo hi > inside.txt")
	if data, err := os.ReadFile(filepath.Join(workDir, "inside.txt")); err != nil || string(data) != "hi\n" {
		t.Fatalf("workDir 应可写: %q, %v", data, err)
	}
	out := runBwrap(t, env, fmt.Sprintf("echo no > %q", filepath.Join(outside, "f")))
	if !strings.Contains(out, "Read-only file system") {
		t.Fatalf("越界写入应失败: %q", out)
	}
	if _, err := os.Stat(filepath.Join(outside, "f")); !os.IsNotExist(err) {
		t.Fatalf("越界文件不应出现在宿主机: %v", err)
	}
}

func TestBwrapEnvironment_ReadOnly(t *testing.T) {
	workDir := t.TempDir()
	if err := os.WriteFile(filepath.Join(workDir, "a.txt"), []byte("content"), 0o644); err != nil {
		t.Fatal(err)
	}
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer listener.Close()
	env := newTestBwrap(t, workDir, BwrapReadOnly)

	if out := runBwrap(t, env, "cat a.txt"); out != "content" {
		t.Fatalf("应可读: %q", out)
	}
	if out := runBwrap(t, env, "echo no > b.txt"); !strings.Contains(out, "Read-only file system") {
		t.Fatalf("应禁止写入: %q", out)
	}
	connect := fmt.Sprintf("exec 3<>/dev/tcp/127.0.0.1/%d", listener.Addr().(*net.TCPAddr).Port)
	if out := runBwrap(t, env, connect); !strings.Contains(out, "执行报错") {
		t.Fatalf("应禁止网络: %q", out)
	}
	if out := runBwrap(t, env, "echo no > /run/f"); !strings.Contains(out, "Read-only file system") {
		t.Fatalf("/run 应为只读空目录: %q", out)
	}
}

func TestBwrapEnvironment_WorkDirSymlinkReplaced(t *testing.T) {
	base := resolveSubpath(t.TempDir())
	tmpDir := filepath.Join(base, "tmp")
	workDir := filepath.Join(base, "work")
	outside := filepath.Join(base, "outside")
	link := filepath.Join(tmpDir, "project")
	for _, dir := range []string{tmpDir, workDir, outside} {
		if err := os.Mkdir(dir, 0o755); err != nil {
			t.Fatal(err)
		}
	}
	// 配置的工作目录是一个位于可写根内的符号链接，沙箱内的命令可以改写它。
	if err := os.Symlink(workDir, link); err != nil {
		t.Fatal(err)
	}
	t.Setenv("TMPDIR", tmpDir)
	env := newTestBwrap(t, link, BwrapWorkspaceWrite)

	if out, err := env.RunBash(context.Background(), fmt.Sprintf("ln -sfn / %q", link), link); err != nil || out != "" {
		t.Fatalf("替换链接: %q, %v", out, err)
	}
	target := filepath.Join(outside, "f")
	_, err := env.RunBash(context.Background(), fmt.Sprintf("echo no > %q", target), link)
	if !errors.Is(err, ErrBwrapWorkDirChanged) {
		t.Fatalf("链接被替换后应拒绝执行: %v", err)
	}
	if _, err := os.Stat(target); !os.IsNotExist(err) {
		t.Fatalf("越界文件不应出现在宿主机: %v", err)
	}
}

// waitForFile 轮询等待文件出现非空内容。
func waitForFile(t *testing.T, path string) {
	t.Helper()
	deadline := time.Now().Add(5 * time.Second)
	for time.Now().Before(deadline) {
		if data, err := os.ReadFile(path); err == nil && len(data) > 0 {
			return
		}
		time.Sleep(20 * time.Millisecond)
	}
	t.Fatalf("等待 %s 超时", path)
}

func TestBwrapEnvironment_CancelKillsBackgroundChildren(t *testing.T) {
	env := newTestBwrap(t, t.TempDir(), BwrapWorkspaceWrite)
	started := filepath.Join(env.workDir, "started")
	late := filepath.Join(env.workDir, "late")
	// setsid 让子进程脱离进程组，验证 PID namespace 仍能把它一起终止。
	cmd := "setsid bash -c 'sleep 2; echo x > late' >/dev/null 2>&1 & echo ok > started; sleep 60"

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	done := make(chan struct{})
	go func() {
		defer close(done)
		_, _ = env.RunBash(ctx, cmd, env.workDir)
	}()
	waitForFile(t, started)
	cancel()

	select {
	case <-done:
	case <-time.After(5 * time.Second):
		t.Fatal("ctx 取消后 RunBash 应及时返回")
	}
	time.Sleep(3 * time.Second)
	if _, err := os.Stat(late); !os.IsNotExist(err) {
		t.Fatalf("取消后后台子进程仍在运行: %v", err)
	}
}

func TestBwrapEnvironment_NormalExitKeepsBackgroundChildren(t *testing.T) {
	env := newTestBwrap(t, t.TempDir(), BwrapWorkspaceWrite)
	start := time.Now()
	runBwrap(t, env, "(sleep 1; echo x > later) >/dev/null 2>&1 &")
	if elapsed := time.Since(start); elapsed > 900*time.Millisecond {
		t.Fatalf("RunBash 不应等待后台进程: %v", elapsed)
	}
	waitForFile(t, filepath.Join(env.workDir, "later"))
}
