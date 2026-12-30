package sandbox

import (
	"context"
	"fmt"
	"time"
)

// Daemon readiness wait parameters, declared as variables so unit tests can
// shorten wait durations.
var (
	// daemonProbeInterval is the polling interval for docker info.
	daemonProbeInterval = 500 * time.Millisecond
	// daemonRestartGrace is the wait limit when auto-start is not attempted
	// (covers brief daemon restarts).
	daemonRestartGrace = 2 * time.Second
	// daemonStartTimeout is the wait limit after auto-start succeeds (cold
	// starts on Docker Desktop can take longer).
	daemonStartTimeout = 90 * time.Second
)

// startDaemonHook allows unit tests to replace the platform-specific daemon
// launch implementation.
var startDaemonHook = tryStartDaemon

// ensureDaemonReady waits until the Docker daemon responds to docker info so
// docker run can proceed safely.
//
// Flow:
//  1. Probe with docker info and return immediately if ready.
//  2. Attempt to launch the daemon via tryStartDaemon (platform-specific).
//  3. Poll up to daemonStartTimeout if launched, or daemonRestartGrace
//     otherwise.
//
// Context cancellation interrupts the wait immediately.
func ensureDaemonReady(ctx context.Context, run cmdRunner) error {
	probe := func() error {
		_, err := run(ctx, "info", "--format", "{{.ServerVersion}}")
		return err
	}
	if probe() == nil {
		return nil
	}

	started := startDaemonHook()
	maxWait := daemonRestartGrace
	if started {
		maxWait = daemonStartTimeout
	}

	deadline := time.Now().Add(maxWait)
	for {
		select {
		case <-ctx.Done():
			return fmt.Errorf("等待 docker daemon 就绪时被取消：%w", ctx.Err())
		case <-time.After(daemonProbeInterval):
		}
		if probe() == nil {
			return nil
		}
		if time.Now().After(deadline) {
			return fmt.Errorf("docker daemon 在 %v 内仍不可用（自动拉起=%v）", maxWait, started)
		}
	}
}
