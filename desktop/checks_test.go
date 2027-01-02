package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func waitCheck(t *testing.T, a *App) CheckStatus {
	t.Helper()
	select {
	case <-a.checks.done:
		return a.CheckStatus()
	case <-time.After(15 * time.Second):
		a.StopCheck()
		t.Fatal("check timeout")
		return CheckStatus{}
	}
}

func TestChecks(t *testing.T) {
	dir := t.TempDir()
	goBin := filepath.Join(dir, "go")
	if err := os.WriteFile(goBin, []byte("#!/bin/sh\nif [ \"$1\" = vet ]; then exec /bin/sleep 60; fi\necho \"$@\"\n"), 0700); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", dir)
	a := NewApp(t.TempDir(), "test")
	if a.StartCheck(CheckOptions{Dir: dir, Kind: "unknown"}) == nil {
		t.Fatal("accepted invalid operation")
	}
	if err := a.StartCheck(CheckOptions{Dir: dir, Kind: "eval"}); err != nil {
		t.Fatal(err)
	}
	if got := waitCheck(t, a); got.Running || !strings.HasSuffix(got.Output, "\ntest -count=1 ./internal/evals/dataset\n") {
		t.Fatal(got)
	}
	if err := a.StartCheck(CheckOptions{Dir: dir, Kind: "vet"}); err != nil {
		t.Fatal(err)
	}
	if a.StartCheck(CheckOptions{Dir: dir, Kind: "test"}) == nil {
		t.Fatal("started overlapping tests")
	}
	a.StopCheck()
	if got := waitCheck(t, a); got.State != "已停止" || got.Running {
		t.Fatal(got)
	}
	a.checks.Write([]byte(strings.Repeat("x", 70000)))
	if len(a.CheckStatus().Output) != 64<<10 {
		t.Fatal("unbounded check log")
	}
}

func TestBenchmarkOptions(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("HARNESS9_SSE_RESOURCES", dir)
	for _, file := range []string{"harness9-server", "harness9-swebench"} {
		if err := os.WriteFile(filepath.Join(dir, file), nil, 0700); err != nil {
			t.Fatal(err)
		}
	}
	a := NewApp(t.TempDir(), "test")
	opt := CheckOptions{Kind: "benchmark", Dir: dir, Dataset: "a b.jsonl", Sample: 1, Parallel: 2, Timeout: 10}
	cmd, err := a.checkCommand(t.Context(), opt)
	if err != nil {
		t.Fatal(err)
	}
	if cmd.Args[1] != "--dataset=a b.jsonl" || !strings.Contains(cmd.String(), "--resume --skip-reap") {
		t.Fatal(cmd.Args)
	}
	opt.Dataset = "../other.jsonl"
	if _, err := a.checkCommand(t.Context(), opt); err == nil {
		t.Fatal("expected project-relative path")
	}
}
