package sandbox

import (
	"context"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"

	"github.com/ZhangShenao/harness9/v2/internal/proc"
)

// SeatbeltPolicy selects the access policy level for a Seatbelt sandbox.
//
// Two policy levels are supported:
//   - SeatbeltReadOnly: read-only exploration; allows reading the filesystem
//     and executing processes, but denies writes and network access.
//   - SeatbeltWorkspaceWrite: extends read-only with write access to workDir,
//     TMPDIR, and ~/.harness9 plus network access for normal coding tasks.
//
// Seatbelt is intended as a behavioral guardrail rather than a hard security
// boundary. Use the Docker backend for adversarial code execution.
type SeatbeltPolicy string

const (
	// SeatbeltReadOnly disallows filesystem writes and network access.
	SeatbeltReadOnly SeatbeltPolicy = "read-only"
	// SeatbeltWorkspaceWrite allows writes under workDir, TMPDIR, and
	// ~/.harness9, and permits network access.
	SeatbeltWorkspaceWrite SeatbeltPolicy = "workspace-write"
)

// SeatbeltEnvironment is a macOS native sandbox environment backed by
// sandbox-exec. Each RunBash call spawns a child process under a
// deny-by-default Seatbelt profile. ReadFile and WriteFile use host I/O
// directly (path validation is enforced by the tools layer).
//
// Unlike DockerEnvironment, SeatbeltEnvironment has no container lifecycle,
// requires no daemon, and is instantiated directly without Manager.
type SeatbeltEnvironment struct {
	id      string
	policy  SeatbeltPolicy
	workDir string
	// extraWritableRoots lists optional writable roots added beyond the default
	// workspace-write paths.
	extraWritableRoots []string
}

// NewSeatbeltEnvironment constructs a SeatbeltEnvironment for workDir using
// the given policy. Unrecognized policy values default to SeatbeltWorkspaceWrite.
func NewSeatbeltEnvironment(workDir string, policy SeatbeltPolicy) *SeatbeltEnvironment {
	if policy != SeatbeltReadOnly && policy != SeatbeltWorkspaceWrite {
		policy = SeatbeltWorkspaceWrite
	}
	return &SeatbeltEnvironment{
		id:      "seatbelt-" + generateID(),
		policy:  policy,
		workDir: workDir,
	}
}

// WithExtraWritableRoots appends additional writable root directories.
func (e *SeatbeltEnvironment) WithExtraWritableRoots(roots ...string) *SeatbeltEnvironment {
	e.extraWritableRoots = append(e.extraWritableRoots, roots...)
	return e
}

// ID returns the environment's unique identifier (prefixed with "seatbelt-").
func (e *SeatbeltEnvironment) ID() string { return e.id }

// Policy returns the active SeatbeltPolicy.
func (e *SeatbeltEnvironment) Policy() SeatbeltPolicy { return e.policy }

// Close is a no-op because SeatbeltEnvironment holds no external resources.
func (e *SeatbeltEnvironment) Close(_ context.Context) error { return nil }

// RunBash executes a bash command under the generated Seatbelt profile.
// A non-zero exit returns (errorString, nil) to preserve self-correction
// loopback semantics. Output is captured via a temporary file rather than a
// pipe so backgrounded child processes cannot block Wait after bash exits.
func (e *SeatbeltEnvironment) RunBash(ctx context.Context, cmd, workDir string) (string, error) {
	out, _, err := e.RunBashWithStatus(ctx, cmd, workDir)
	return out, err
}

// RunBashWithStatus also reports a failed command without parsing its output.
func (e *SeatbeltEnvironment) RunBashWithStatus(ctx context.Context, cmd, workDir string) (string, bool, error) {
	profile := e.buildProfile()
	tmp, err := os.CreateTemp("", "harness9-seatbelt-*.log")
	if err != nil {
		return "", false, fmt.Errorf("创建临时输出文件失败：%w", err)
	}
	defer os.Remove(tmp.Name())
	defer tmp.Close()

	c := exec.CommandContext(ctx, "sandbox-exec", "-p", profile, "bash", "-c", cmd)
	proc.ConfigureCommand(c)
	c.Dir = workDir
	c.Stdout = tmp
	c.Stderr = tmp
	runErr := c.Run()

	out, readErr := os.ReadFile(tmp.Name())
	if readErr != nil {
		return "", false, fmt.Errorf("读取命令输出失败：%w", readErr)
	}
	if runErr != nil {
		return fmt.Sprintf("执行报错: %v\n输出:\n%s", runErr, out), true, nil
	}
	return string(out), false, nil
}

// ReadFile reads a file from the host filesystem (path validation is enforced
// by the tools layer).
func (e *SeatbeltEnvironment) ReadFile(_ context.Context, path string) ([]byte, error) {
	return os.ReadFile(path)
}

// WriteFile writes data to the host filesystem, creating parent directories
// as needed.
func (e *SeatbeltEnvironment) WriteFile(_ context.Context, path string, data []byte) error {
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return err
	}
	return os.WriteFile(path, data, 0o644)
}

// buildProfile generates the inline Seatbelt profile passed to sandbox-exec -p.
//
// Structure (deny-by-default):
//
//	(version 1)
//	(deny default)
//	(import "system.sb")   // allow core macOS system services
//	(allow process-exec*)  // allow executing readable binaries
//	(allow process-fork)
//	(allow file-read*)     // allow reading host files and toolchains
//	(allow sysctl-read)    // allow basic system info queries
//	(allow mach-lookup)    // allow DNS and logging user-space services
//	[workspace-write additions]
//	(allow file-write* <writable roots>...)
//	(allow network*)
func (e *SeatbeltEnvironment) buildProfile() string {
	var b strings.Builder
	b.WriteString("(version 1)\n")
	b.WriteString("(deny default)\n")
	b.WriteString(`(import "system.sb")` + "\n")
	b.WriteString("(allow process-exec*)\n")
	b.WriteString("(allow process-fork)\n")
	b.WriteString("(allow file-read*)\n")
	b.WriteString("(allow sysctl-read)\n")
	b.WriteString("(allow mach-lookup)\n")

	if e.policy == SeatbeltWorkspaceWrite {
		b.WriteString("(allow file-write*\n")
		for _, root := range e.writableRoots() {
			b.WriteString(fmt.Sprintf("    (subpath %q)\n", root))
		}
		b.WriteString(")\n")
		b.WriteString("(allow network*)\n")
	}
	return b.String()
}

// writableRoots returns the deduplicated, symlink-resolved list of writable
// roots. Resolving symlinks is required on macOS because /tmp and /var point
// into /private and Seatbelt matches resolved real paths.
func (e *SeatbeltEnvironment) writableRoots() []string {
	candidates := []string{"/dev", e.workDir}
	if tmp := os.TempDir(); tmp != "" {
		candidates = append(candidates, tmp)
	}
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

// resolveSubpath resolves symlinks on a best-effort basis, falling back to
// resolving the parent directory when the target path does not yet exist.
func resolveSubpath(path string) string {
	if resolved, err := filepath.EvalSymlinks(path); err == nil {
		return resolved
	}
	// Resolve the existing parent directory and re-join the base name.
	parent := filepath.Dir(path)
	if resolvedParent, err := filepath.EvalSymlinks(parent); err == nil {
		return filepath.Join(resolvedParent, filepath.Base(path))
	}
	return filepath.Clean(path)
}
