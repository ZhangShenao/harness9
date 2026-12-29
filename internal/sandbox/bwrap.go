package sandbox

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
)

// BwrapPolicy 是 bubblewrap 沙箱的访问策略档位，语义与 SeatbeltPolicy 一致。
type BwrapPolicy string

const (
	// BwrapReadOnly 只读探索档：禁写、禁网。
	BwrapReadOnly BwrapPolicy = "read-only"
	// BwrapWorkspaceWrite 工作区写档：workDir/TMPDIR/~/.harness9 可写，允许网络。
	BwrapWorkspaceWrite BwrapPolicy = "workspace-write"
)

// ErrBwrapUnavailable 表示 bwrap 在当前系统上无法使用（非 Linux、未安装，
// 或内核/安全策略禁止创建沙箱）。
var ErrBwrapUnavailable = errors.New("sandbox: bubblewrap (bwrap) 不可用")

// ErrBwrapWorkDirChanged 表示工作目录在环境创建后被替换或重定向。
var ErrBwrapWorkDirChanged = errors.New("sandbox: 工作目录在沙箱创建后发生了变化，已拒绝执行（确认目录无误后重启 harness9）")

// BwrapEnvironment 是基于 bubblewrap 的 Linux 原生沙箱环境。
// 每次 RunBash 都在独立的 mount/PID/IPC/UTS namespace 中拉起子进程：
// 整个文件系统只读挂载，再按策略叠加可写根。
//
// 与 Seatbelt 相同，沙箱只约束 bash 子进程，ReadFile/WriteFile 走宿主 IO
// （路径校验由工具层 safePath 负责）；定位是行为护栏而非安全边界：
// 全盘可读，且 /run 之外的 Unix socket 仍可连接。
type BwrapEnvironment struct {
	id     string
	bin    string
	policy BwrapPolicy
	// workDir 是创建时解析掉符号链接的真实路径，之后固定不变。
	workDir string
	// configuredDir 是调用方给出的路径（可能是符号链接），workDirInfo 是创建时
	// 目录的身份；两者用于在每次执行前发现目录被调包。
	configuredDir string
	workDirInfo   os.FileInfo
	// extraWritableRoots 是 workspace-write 档在默认可写根之外追加的目录。
	extraWritableRoots []string
}

// WithExtraWritableRoots 追加可写根目录（read-only 档下忽略）。
func (e *BwrapEnvironment) WithExtraWritableRoots(roots ...string) *BwrapEnvironment {
	e.extraWritableRoots = append(e.extraWritableRoots, roots...)
	return e
}

// ID 返回环境唯一标识（bwrap 前缀）。
func (e *BwrapEnvironment) ID() string { return e.id }

// Policy 返回当前策略档位。
func (e *BwrapEnvironment) Policy() BwrapPolicy { return e.policy }

// Close 释放资源（bwrap 无持外部资源，no-op）。
func (e *BwrapEnvironment) Close(_ context.Context) error { return nil }

// ReadFile 从宿主文件系统读取文件（由工具层 safePath 负责路径校验）。
func (e *BwrapEnvironment) ReadFile(ctx context.Context, path string) ([]byte, error) {
	return NewLocalEnvironment().ReadFile(ctx, path)
}

// WriteFile 向宿主文件系统写入文件，自动创建父目录。
func (e *BwrapEnvironment) WriteFile(ctx context.Context, path string, data []byte) error {
	return NewLocalEnvironment().WriteFile(ctx, path, data)
}

// buildArgs 生成沙箱部分的 bwrap 参数（不含要执行的命令）。
// 挂载按出现顺序叠加，因此整盘只读必须排在最前。
//
// 不使用 --die-with-parent：命令正常结束后，它主动放到后台的进程应继续运行，
// 与本地执行和 Seatbelt 的语义一致。
func (e *BwrapEnvironment) buildArgs() []string {
	args := []string{
		"--ro-bind", "/", "/",
		"--dev", "/dev",
		"--proc", "/proc",
		"--unshare-pid",
		"--unshare-ipc",
		"--unshare-uts",
		"--unshare-cgroup-try",
	}

	if e.policy == BwrapReadOnly {
		// /run 下是 docker.sock、D-Bus 等控制面 socket，只读挂载拦不住 connect，
		// 因此用空目录遮住；工作目录恰好位于 /run 下时原样挂回。
		args = append(args, "--unshare-net", "--tmpfs", "/run")
		if dir := resolveSubpath(e.workDir); strings.HasPrefix(filepath.ToSlash(dir), "/run/") {
			args = append(args, "--ro-bind", dir, dir)
		}
		return append(args, "--remount-ro", "/run")
	}

	for i, root := range e.writableRoots() {
		// workDir 必须存在；其余可写根不存在时跳过。
		flag := "--bind-try"
		if i == 0 {
			flag = "--bind"
		}
		args = append(args, flag, root, root)
	}
	return args
}

// verifyWorkDir 确认工作目录仍是创建时的那一个。可写根之内的符号链接或父目录
// 可以被沙箱内的命令替换；若跟随替换后的路径挂载，可写范围会随之扩大。
func (e *BwrapEnvironment) verifyWorkDir() error {
	for _, path := range []string{e.configuredDir, e.workDir} {
		resolved, err := filepath.EvalSymlinks(path)
		if err != nil || resolved != e.workDir {
			return ErrBwrapWorkDirChanged
		}
	}
	info, err := os.Stat(e.workDir)
	if err != nil || !os.SameFile(info, e.workDirInfo) {
		return ErrBwrapWorkDirChanged
	}
	return nil
}

// writableRoots 返回去重、符号链接解析后的可写根列表，首项总是 workDir。
// /dev 不在其中：沙箱使用 --dev 提供的最小设备树，不暴露宿主设备。
func (e *BwrapEnvironment) writableRoots() []string {
	candidates := []string{e.workDir, os.TempDir()}
	if home, err := os.UserHomeDir(); err == nil {
		candidates = append(candidates, filepath.Join(home, ".harness9"))
	}
	candidates = append(candidates, e.extraWritableRoots...)

	seen := make(map[string]bool, len(candidates))
	roots := make([]string, 0, len(candidates))
	for _, c := range candidates {
		if c == "" {
			continue
		}
		resolved := resolveSubpath(c)
		if seen[resolved] {
			continue
		}
		seen[resolved] = true
		roots = append(roots, resolved)
	}
	return roots
}
