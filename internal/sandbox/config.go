package sandbox

import (
	"os"
	"strconv"
	"strings"
	"time"
)

// SandboxConfig holds global configuration for the sandbox subsystem.
// It is populated from environment variables via DefaultConfig and supports
// .env overrides loaded earlier by internal/env.
type SandboxConfig struct {
	// Backend selects the sandbox backend implementation:
	//   - "docker" (default): DockerEnvironment, container-level isolation
	//     whose lifecycle is managed by Manager;
	//   - "seatbelt": SeatbeltEnvironment, macOS sandbox-exec native sandbox
	//     instantiated directly without Manager;
	//   - "bwrap": BwrapEnvironment, Linux bubblewrap native sandbox, also
	//     instantiated directly without Manager.
	// Configured via the SANDBOX_BACKEND environment variable.
	Backend string
	// Enabled controls whether the Docker sandbox is enabled. When false, tools
	// run in the local process with no container isolation.
	Enabled bool
	// Image is the Docker image name used for sandbox containers.
	Image string
	// CPUs is the CPU limit passed to docker --cpus.
	CPUs string
	// Memory is the memory limit passed to docker --memory.
	Memory string
	// PidsLimit is the process limit passed to docker --pids-limit to guard
	// against fork bombs.
	PidsLimit int
	// StartTimeout is the maximum time to wait for a container to become ready.
	StartTimeout time.Duration
	// StopTimeout is the grace period for docker stop before SIGKILL.
	StopTimeout time.Duration
	// BootstrapCmd is an optional one-time initialization command run after the
	// container is ready and before the agent starts, using BootstrapTimeout
	// rather than the per-command bash timeout. An empty string disables it.
	// Typical uses include installing repository dependencies or activating a
	// pre-configured environment.
	BootstrapCmd string
	// BootstrapTimeout is the timeout for BootstrapCmd (default 600s).
	BootstrapTimeout time.Duration
	// NetworkBlockedHosts is a list of hostnames blocked inside the container
	// via docker --add-host <host>:0.0.0.0 so DNS resolution fails. Used in
	// benchmarks such as SWE-bench to block upstream patch sources like
	// github.com while keeping dependency channels such as PyPI reachable.
	// This is a behavioral guardrail rather than a hard security boundary.
	// Configured via the comma-separated SANDBOX_BLOCKED_HOSTS environment
	// variable.
	NetworkBlockedHosts []string
}

// DefaultConfig reads SandboxConfig from environment variables, falling back
// to safe built-in defaults when unset.
func DefaultConfig() SandboxConfig {
	return SandboxConfig{
		Backend:   getenvOr("SANDBOX_BACKEND", "docker"),
		Enabled:   strings.ToLower(os.Getenv("SANDBOX_ENABLED")) != "false",
		Image:     getenvOr("SANDBOX_IMAGE", "ubuntu:22.04"),
		CPUs:      getenvOr("SANDBOX_CPUS", "1.0"),
		Memory:    getenvOr("SANDBOX_MEMORY", "512m"),
		PidsLimit: 256,
		// Default StartTimeout to 60s because cold starts and initial VirtioFS
		// mounts on macOS Docker Desktop can exceed 30s; paired with
		// Manager.CreateWithRetry as a retry fallback.
		StartTimeout:        60 * time.Second,
		StopTimeout:         10 * time.Second,
		BootstrapCmd:        os.Getenv("SANDBOX_BOOTSTRAP_CMD"),
		BootstrapTimeout:    time.Duration(getenvIntOr("SANDBOX_BOOTSTRAP_TIMEOUT_SECS", 600)) * time.Second,
		NetworkBlockedHosts: splitCSV(os.Getenv("SANDBOX_BLOCKED_HOSTS")),
	}
}

// splitCSV splits a comma-separated string into trimmed non-empty items,
// returning nil for an empty or whitespace-only input.
func splitCSV(s string) []string {
	if strings.TrimSpace(s) == "" {
		return nil
	}
	var out []string
	for _, part := range strings.Split(s, ",") {
		if p := strings.TrimSpace(part); p != "" {
			out = append(out, p)
		}
	}
	return out
}

// getenvOr returns the value of the environment variable key, or fallback if
// unset or empty.
func getenvOr(key, fallback string) string {
	if v := os.Getenv(key); v != "" {
		return v
	}
	return fallback
}

// getenvIntOr parses a positive integer from the environment variable key,
// returning fallback if unset or invalid.
func getenvIntOr(key string, fallback int) int {
	if v := os.Getenv(key); v != "" {
		if n, err := strconv.Atoi(v); err == nil && n > 0 {
			return n
		}
	}
	return fallback
}
