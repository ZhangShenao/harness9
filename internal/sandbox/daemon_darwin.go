//go:build darwin

package sandbox

import "os/exec"

// tryStartDaemon attempts to launch Docker Desktop on macOS.
// open -a Docker is idempotent when Docker Desktop is already running or
// starting. Returning false indicates Docker Desktop could not be started
// (typically not installed), so the caller uses a short wait and fails fast.
func tryStartDaemon() bool {
	return exec.Command("open", "-a", "Docker").Run() == nil
}
