package main

import (
	"os/exec"
	"testing"
)

func TestConsoleRunningTracksExitBeforeCleanup(t *testing.T) {
	app := NewApp(t.TempDir(), "test")
	if app.ConsoleRunning() {
		t.Fatal("unexpected console before start")
	}
	done := make(chan struct{})
	app.sse.cmd = &exec.Cmd{}
	app.sse.url = "http://127.0.0.1:10000/"
	app.sse.done = done
	if !app.ConsoleRunning() {
		t.Fatal("running process reported as stopped")
	}
	close(done)
	if app.ConsoleRunning() {
		t.Fatal("exited process still reported as running")
	}
	if _, err := app.OpenSSEConsole(); err == nil {
		t.Fatal("opened a stale console address")
	}
}
