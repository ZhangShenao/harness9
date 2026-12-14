package main

import "testing"

func TestResolveListenAddr(t *testing.T) {
	t.Setenv("HARNESS9_ADDR", "127.0.0.1:9911")
	if got := resolveListenAddr(""); got != "127.0.0.1:9911" {
		t.Fatalf("resolveListenAddr(\"\") = %q, want env value", got)
	}
	if got := resolveListenAddr("127.0.0.1:9922"); got != "127.0.0.1:9922" {
		t.Fatalf("explicit --addr 应优先，got %q", got)
	}

	t.Setenv("HARNESS9_ADDR", "")
	if got := resolveListenAddr(""); got != "127.0.0.1:8787" {
		t.Fatalf("default address = %q, want 127.0.0.1:8787", got)
	}
}
