package sandbox

import (
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

var _ Environment = (*BwrapEnvironment)(nil)

// hasArgs 判断 want 是否作为连续子序列出现在 args 中。
func hasArgs(args []string, want ...string) bool {
	for i := 0; i+len(want) <= len(args); i++ {
		if slices.Equal(args[i:i+len(want)], want) {
			return true
		}
	}
	return false
}

func TestBwrapBuildArgs_WorkspaceWrite(t *testing.T) {
	workDir := resolveSubpath(t.TempDir())
	extra := resolveSubpath(t.TempDir())
	env := (&BwrapEnvironment{policy: BwrapWorkspaceWrite, workDir: workDir}).WithExtraWritableRoots(extra, workDir, "")
	args := env.buildArgs()

	if !hasArgs(args[:3], "--ro-bind", "/", "/") {
		t.Fatalf("整盘只读挂载必须排在最前: %v", args)
	}
	for _, want := range [][]string{
		{"--dev", "/dev"},
		{"--proc", "/proc"},
		{"--unshare-pid"},
		{"--bind", workDir, workDir},
		{"--bind-try", extra, extra},
		{"--bind-try", resolveSubpath(os.TempDir()), resolveSubpath(os.TempDir())},
	} {
		if !hasArgs(args, want...) {
			t.Errorf("缺少 %v: %v", want, args)
		}
	}
	if hasArgs(args, "--unshare-net") {
		t.Errorf("workspace-write 应保留网络: %v", args)
	}
	if hasArgs(args, "--bind-try", workDir, workDir) {
		t.Errorf("workDir 不应重复挂载: %v", args)
	}
	if hasArgs(args, "--die-with-parent") {
		t.Errorf("正常结束时不应杀掉后台进程: %v", args)
	}
}

func TestBwrapBuildArgs_ReadOnly(t *testing.T) {
	workDir := t.TempDir()
	env := (&BwrapEnvironment{policy: BwrapReadOnly, workDir: workDir}).WithExtraWritableRoots(workDir)
	args := env.buildArgs()

	for _, want := range [][]string{{"--unshare-net"}, {"--tmpfs", "/run"}, {"--remount-ro", "/run"}} {
		if !hasArgs(args, want...) {
			t.Errorf("缺少 %v: %v", want, args)
		}
	}
	if hasArgs(args, "--bind") || hasArgs(args, "--bind-try") {
		t.Errorf("read-only 不应包含任何可写挂载: %v", args)
	}
}

func TestBwrapBuildArgs_ReadOnlyWorkDirUnderRun(t *testing.T) {
	const workDir = "/run/harness9-test-missing/project"
	env := &BwrapEnvironment{policy: BwrapReadOnly, workDir: workDir}
	args := env.buildArgs()

	dir := resolveSubpath(workDir)
	if !strings.HasPrefix(filepath.ToSlash(dir), "/run/") {
		t.Skip("当前系统无法保留 /run 前缀")
	}
	mask := slices.Index(args, "--tmpfs")
	back := slices.Index(args, dir)
	seal := slices.Index(args, "--remount-ro")
	if !(mask >= 0 && mask < back && back < seal) {
		t.Fatalf("工作目录应在遮住 /run 之后、重新挂为只读之前挂回: %v", args)
	}
}

func TestBwrapVerifyWorkDir(t *testing.T) {
	mustDo := func(t *testing.T, err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}
	tests := []struct {
		name    string
		change  func(t *testing.T, base string)
		changed bool
	}{
		{name: "unchanged", change: func(*testing.T, string) {}},
		{name: "link retargeted", changed: true, change: func(t *testing.T, base string) {
			link := filepath.Join(base, "link")
			mustDo(t, os.Remove(link))
			mustDo(t, os.Symlink(string(filepath.Separator), link))
		}},
		{name: "directory replaced by a link", changed: true, change: func(t *testing.T, base string) {
			real := filepath.Join(base, "real")
			mustDo(t, os.Rename(real, filepath.Join(base, "moved")))
			mustDo(t, os.Symlink(string(filepath.Separator), real))
		}},
		{name: "directory replaced by another one", changed: true, change: func(t *testing.T, base string) {
			real := filepath.Join(base, "real")
			mustDo(t, os.Rename(real, filepath.Join(base, "moved")))
			mustDo(t, os.Mkdir(real, 0o755))
		}},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			base := resolveSubpath(t.TempDir())
			real := filepath.Join(base, "real")
			link := filepath.Join(base, "link")
			mustDo(t, os.Mkdir(real, 0o755))
			if err := os.Symlink(real, link); err != nil {
				t.Skipf("当前系统无法创建符号链接: %v", err)
			}
			info, err := os.Stat(real)
			mustDo(t, err)
			env := &BwrapEnvironment{workDir: real, configuredDir: link, workDirInfo: info}

			tc.change(t, base)
			if err := env.verifyWorkDir(); errors.Is(err, ErrBwrapWorkDirChanged) != tc.changed {
				t.Fatalf("verifyWorkDir() = %v, 期望发生变化 = %v", err, tc.changed)
			}
		})
	}
}
