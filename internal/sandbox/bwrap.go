package sandbox

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
)

// BwrapPolicy selects the access policy level for a bubblewrap sandbox,
// matching the semantics of SeatbeltPolicy.
type BwrapPolicy string

const (
	// BwrapReadOnly disallows filesystem writes and network access.
	BwrapReadOnly BwrapPolicy = "read-only"
	// BwrapWorkspaceWrite allows writes under workDir, TMPDIR, and ~/.harness9,
	// and permits network access.
	BwrapWorkspaceWrite BwrapPolicy = "workspace-write"
)

// ErrBwrapUnavailable reports that bubblewrap (bwrap) cannot be used on this
// host (non-Linux OS, missing binary, or kernel/AppArmor user-namespace
// restriction).
var ErrBwrapUnavailable = errors.New("sandbox: bubblewrap (bwrap) 不可用")

// ErrBwrapWorkDirChanged reports that the working directory was replaced or
// redirected after the sandbox environment was created.
var ErrBwrapWorkDirChanged = errors.New("sandbox: 工作目录在沙箱创建后发生了变化，已拒绝执行（确认目录无误后重启 harness9）")

// BwrapEnvironment is a Linux native sandbox environment backed by bubblewrap.
// Each RunBash call spawns a child process in isolated mount, PID, IPC, and UTS
// namespaces with a read-only root filesystem and policy-selected writable
// bind mounts.
//
// Like SeatbeltEnvironment, BwrapEnvironment constrains bash child processes
// only; ReadFile and WriteFile use host I/O (path validation is enforced by
// the tools layer). It serves as a behavioral guardrail rather than a hard
// security boundary.
type BwrapEnvironment struct {
	id     string
	bin    string
	policy BwrapPolicy
	// workDir is the symlink-resolved path captured at creation time.
	workDir string
	// configuredDir is the caller-supplied path (possibly a symlink) and
	// workDirInfo records its identity to detect directory swaps before execution.
	configuredDir string
	workDirInfo   os.FileInfo
	// extraWritableRoots lists optional writable directories added under
	// BwrapWorkspaceWrite.
	extraWritableRoots []string
}

// WithExtraWritableRoots appends additional writable root directories
// (ignored under BwrapReadOnly).
func (e *BwrapEnvironment) WithExtraWritableRoots(roots ...string) *BwrapEnvironment {
	e.extraWritableRoots = append(e.extraWritableRoots, roots...)
	return e
}

// ID returns the environment's unique identifier (prefixed with "bwrap-").
func (e *BwrapEnvironment) ID() string { return e.id }

// Policy returns the active BwrapPolicy.
func (e *BwrapEnvironment) Policy() BwrapPolicy { return e.policy }

// Close is a no-op because BwrapEnvironment holds no external resources.
func (e *BwrapEnvironment) Close(_ context.Context) error { return nil }

// ReadFile reads a file from the host filesystem (path validation is enforced
// by the tools layer).
func (e *BwrapEnvironment) ReadFile(ctx context.Context, path string) ([]byte, error) {
	return NewLocalEnvironment().ReadFile(ctx, path)
}

// WriteFile writes data to the host filesystem, creating parent directories
// as needed.
func (e *BwrapEnvironment) WriteFile(ctx context.Context, path string, data []byte) error {
	return NewLocalEnvironment().WriteFile(ctx, path, data)
}

// buildArgs constructs the sandbox portion of the bwrap command-line arguments
// (excluding the command to run). Mounts are applied in order, so the
// read-only root bind comes first. --die-with-parent is intentionally omitted
// so detached background processes behave consistently with local execution.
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
		// Mask /run with an empty tmpfs so control-plane sockets such as
		// docker.sock or D-Bus cannot be connected to; re-bind workDir
		// read-only if it happens to live under /run.
		args = append(args, "--unshare-net", "--tmpfs", "/run")
		if dir := resolveSubpath(e.workDir); strings.HasPrefix(filepath.ToSlash(dir), "/run/") {
			args = append(args, "--ro-bind", dir, dir)
		}
		return append(args, "--remount-ro", "/run")
	}

	for i, root := range e.writableRoots() {
		// workDir must exist; optional writable roots are skipped if absent.
		flag := "--bind-try"
		if i == 0 {
			flag = "--bind"
		}
		args = append(args, flag, root, root)
	}
	return args
}

// verifyWorkDir checks that the working directory still refers to the same
// directory captured at creation time, preventing symlink-swap escalation.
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

// writableRoots returns the deduplicated, symlink-resolved list of writable
// roots with workDir first. /dev is omitted because --dev mounts a minimal
// device tree.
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
