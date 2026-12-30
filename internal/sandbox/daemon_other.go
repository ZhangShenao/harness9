//go:build !darwin

package sandbox

// tryStartDaemon is a no-op on non-darwin platforms because starting the
// Docker daemon (for example via systemd on Linux) typically requires root
// privileges. Returning false causes ensureDaemonReady to fail fast after a
// short grace period.
func tryStartDaemon() bool { return false }
