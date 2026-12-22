// Package sandbox provides the Docker container-level execution environment
// abstraction, giving agent tool calls OS-level isolation (network, process
// space, filesystem).
package sandbox

import "context"

// Environment represents the complete execution environment agent tools run
// in. LocalEnvironment gives process-level isolation (the default when the
// sandbox is disabled); DockerEnvironment gives OS-level container isolation
// (when the sandbox is enabled).
type Environment interface {
	// RunBash runs a bash command and returns the combined stdout+stderr.
	// A failing command (non-zero exit) returns (errorString, nil) so the
	// self-correction loopback semantics are preserved.
	RunBash(ctx context.Context, cmd, workDir string) (string, error)
	// ReadFile reads a file's contents.
	ReadFile(ctx context.Context, path string) ([]byte, error)
	// WriteFile writes a file, creating parent directories as needed.
	WriteFile(ctx context.Context, path string, data []byte) error
	// ID returns the environment's unique identifier (a UUID, or "local").
	ID() string
	// Close releases every resource held by the environment.
	Close(ctx context.Context) error
}
