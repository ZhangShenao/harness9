package sandbox

import (
	"context"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"

	"github.com/ZhangShenao/harness9/v2/internal/proc"
)

// LocalEnvironment runs tool calls in the local host process without
// container isolation. It is used when SandboxConfig.Enabled is false.
type LocalEnvironment struct{}

// NewLocalEnvironment creates a local process execution environment.
func NewLocalEnvironment() *LocalEnvironment { return &LocalEnvironment{} }

// ID returns "local".
func (e *LocalEnvironment) ID() string { return "local" }

// Close is a no-op because LocalEnvironment holds no external resources.
func (e *LocalEnvironment) Close(_ context.Context) error { return nil }

// RunBash executes a bash command in a local child process bound to ctx.
// On Unix, the command runs in its own process group so cancellation or
// timeout terminates the whole group without leaving orphaned children;
// on Windows it terminates the direct bash process. Normal completion does
// not kill detached background processes.
func (e *LocalEnvironment) RunBash(ctx context.Context, cmd, workDir string) (string, error) {
	out, _, err := e.RunBashWithStatus(ctx, cmd, workDir)
	return out, err
}

// RunBashWithStatus also reports a failed command without parsing its output.
func (e *LocalEnvironment) RunBashWithStatus(ctx context.Context, cmd, workDir string) (string, bool, error) {
	c := exec.CommandContext(ctx, "bash", "-c", cmd)
	proc.ConfigureCommand(c)
	c.Dir = workDir
	out, err := c.CombinedOutput()
	if err != nil {
		return fmt.Sprintf("执行报错: %v\n输出:\n%s", err, out), true, nil
	}
	return string(out), false, nil
}

// ReadFile reads a file from the local filesystem.
func (e *LocalEnvironment) ReadFile(_ context.Context, path string) ([]byte, error) {
	return os.ReadFile(path)
}

// WriteFile writes data to the local filesystem, creating parent directories
// as needed.
func (e *LocalEnvironment) WriteFile(_ context.Context, path string, data []byte) error {
	if err := os.MkdirAll(filepath.Dir(path), 0755); err != nil {
		return err
	}
	return os.WriteFile(path, data, 0644)
}
