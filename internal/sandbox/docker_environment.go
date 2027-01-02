package sandbox

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
)

// DockerEnvironment executes bash commands inside a Docker container via
// docker exec, providing OS-level process isolation (separate namespaces and
// capability restrictions). File reads and writes share workDir with the host
// through a bind mount so both sides see the same filesystem view.
type DockerEnvironment struct {
	containerID string // Full Docker container ID
	id          string // Sandbox UUID
	run         cmdRunner
}

func newDockerEnvironment(containerID, id, _ string, run cmdRunner) *DockerEnvironment {
	// workDir is not stored because file reads and writes operate on the
	// bind-mounted host path directly.
	return &DockerEnvironment{
		containerID: containerID,
		id:          id,
		run:         run,
	}
}

// ID returns the sandbox UUID for this environment.
func (e *DockerEnvironment) ID() string { return e.id }

// Close is a no-op because container lifecycle is owned by Manager and Container.
func (e *DockerEnvironment) Close(_ context.Context) error { return nil }

// RunBash executes a bash command inside the container via docker exec.
// A non-zero exit returns (errorString, nil) to preserve self-correction
// loopback semantics.
func (e *DockerEnvironment) RunBash(ctx context.Context, cmd, workDir string) (string, error) {
	out, _, err := e.RunBashWithStatus(ctx, cmd, workDir)
	return out, err
}

// RunBashWithStatus also reports a failed command without parsing its output.
func (e *DockerEnvironment) RunBashWithStatus(ctx context.Context, cmd, workDir string) (string, bool, error) {
	out, err := e.run(ctx,
		"exec", "-w", workDir, e.containerID,
		"bash", "-c", cmd,
	)
	if err != nil {
		return fmt.Sprintf("执行报错: %v\n输出:\n%s", err, out), true, nil
	}
	return out, false, nil
}

// ReadFile reads a file from the bind-mounted host filesystem, matching the
// view inside the container.
func (e *DockerEnvironment) ReadFile(_ context.Context, path string) ([]byte, error) {
	return os.ReadFile(path)
}

// WriteFile writes data to the bind-mounted host filesystem, creating parent
// directories as needed.
func (e *DockerEnvironment) WriteFile(_ context.Context, path string, data []byte) error {
	if err := os.MkdirAll(filepath.Dir(path), 0755); err != nil {
		return err
	}
	return os.WriteFile(path, data, 0644)
}
