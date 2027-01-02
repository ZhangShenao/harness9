package main

import (
	"context"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"syscall"
	"time"

	"github.com/ZhangShenao/harness9/v2/internal/appservice"
	"github.com/ZhangShenao/harness9/v2/internal/proc"
)

// Checks are explicit user actions, separate from model-controlled tools.
// Never accept a shell command or shell-expand an argument from the webview.
type CheckOptions struct {
	Dir      string `json:"dir"`
	Kind     string `json:"kind"`
	Dataset  string `json:"dataset"`
	Sample   int    `json:"sample"`
	Parallel int    `json:"parallel"`
	Timeout  int    `json:"timeout"`
	Model    string `json:"model"`
}

type CheckStatus struct {
	Running bool   `json:"running"`
	State   string `json:"state"`
	Output  string `json:"output"`
}

type checkRunner struct {
	mu     sync.Mutex
	status CheckStatus
	stop   context.CancelFunc
	done   chan struct{}
}

// Retain the tail of the output without sending one bridge event per line.
func (r *checkRunner) Write(p []byte) (int, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	const limit = 64 << 10
	text := r.status.Output + string(p)
	if len(text) > limit {
		text = text[len(text)-limit:]
	}
	r.status.Output = text
	return len(p), nil
}

func (a *App) CheckStatus() CheckStatus {
	a.checks.mu.Lock()
	defer a.checks.mu.Unlock()
	return a.checks.status
}

func (a *App) checkCommand(ctx context.Context, opt CheckOptions) (*exec.Cmd, error) {
	if !filepath.IsAbs(opt.Dir) {
		return nil, fmt.Errorf("请选择项目目录")
	}
	if info, err := os.Stat(opt.Dir); err != nil || !info.IsDir() {
		return nil, fmt.Errorf("项目目录不可用")
	}
	var cmd *exec.Cmd
	switch opt.Kind {
	case "test", "eval", "vet":
		args := []string{"test", "./..."}
		if opt.Kind == "eval" {
			args = []string{"test", "-count=1", "./internal/evals/dataset"}
		}
		if opt.Kind == "vet" {
			args[0] = "vet"
		}
		goPath, err := exec.LookPath("go")
		if err != nil {
			for _, path := range []string{"/usr/local/go/bin/go", "/opt/homebrew/bin/go", "/usr/local/bin/go"} {
				if _, err := os.Stat(path); err == nil {
					goPath = path
					break
				}
			}
		}
		if !filepath.IsAbs(goPath) {
			return nil, fmt.Errorf("请先安装 Go 工具链")
		}
		cmd = exec.CommandContext(ctx, goPath, args...)
		proc.ConfigureCommand(cmd)
	case "benchmark", "export":
		resources, err := a.sseResourcesDir()
		if err != nil {
			return nil, err
		}
		binary := filepath.Join(resources, "harness9-swebench")
		if _, err := os.Stat(binary); err != nil {
			return nil, fmt.Errorf("缺少内置评测程序，请重新打包")
		}
		if opt.Kind == "export" {
			if _, err := os.Stat(filepath.Join(opt.Dir, "swebench-results", "predictions.jsonl")); err != nil {
				return nil, err
			}
			dest, err := os.MkdirTemp(opt.Dir, "swebench-export-")
			if err != nil {
				return nil, err
			}
			cmd = exec.CommandContext(ctx, binary, "--mode=export", "--from=swebench-results", "--out="+dest)
		} else {
			if !filepath.IsLocal(opt.Dataset) || filepath.Ext(opt.Dataset) != ".jsonl" {
				return nil, fmt.Errorf("请填写项目内的 JSONL 相对路径")
			}
			if opt.Sample < 1 || opt.Parallel < 1 || opt.Timeout < 1 {
				return nil, fmt.Errorf("采样数、并发数和超时必须大于零")
			}
			cmd = exec.CommandContext(ctx, binary, "--dataset="+opt.Dataset, "--sample="+strconv.Itoa(opt.Sample),
				"--parallel="+strconv.Itoa(opt.Parallel), "--timeout="+strconv.Itoa(opt.Timeout),
				"--model="+strings.TrimSpace(opt.Model), "--output=swebench-results", "--resume", "--skip-reap")
			// The runner handles SIGTERM and cleans up its own Docker containers.
			cmd.Cancel = func() error { return cmd.Process.Signal(syscall.SIGTERM) }
		}
	default:
		return nil, fmt.Errorf("未知检查类型")
	}
	cmd.Dir = opt.Dir
	cmd.Env = a.initialEnv
	for _, entry := range a.initialEnv {
		if path, ok := strings.CutPrefix(entry, "PATH="); ok {
			cmd.Env = upsertEnv(cmd.Env, "PATH", path+":/usr/local/bin:/opt/homebrew/bin:/usr/local/go/bin")
			break
		}
	}
	cmd.WaitDelay = 10 * time.Second
	return cmd, nil
}

func (a *App) StartCheck(opt CheckOptions) error {
	a.mu.Lock()
	defer a.mu.Unlock()
	if a.svc != nil && a.svc.IsRunning() {
		return appservice.ErrRunInProgress
	}
	r := &a.checks
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.status.Running {
		return fmt.Errorf("已有检查在运行")
	}
	ctx, cancel := context.WithCancel(context.Background())
	cmd, err := a.checkCommand(ctx, opt)
	if err != nil {
		cancel()
		return err
	}
	cmd.Stdout, cmd.Stderr = r, r
	if err := cmd.Start(); err != nil {
		cancel()
		return err
	}
	r.status = CheckStatus{Running: true, State: "执行中", Output: cmd.String() + "\n"}
	r.stop = cancel
	r.done = make(chan struct{})
	go func() {
		err := cmd.Wait()
		r.mu.Lock()
		defer r.mu.Unlock()
		r.status.Running = false
		switch {
		case ctx.Err() != nil:
			r.status.State = "已停止"
		case err != nil:
			r.status.State = "执行失败 · " + err.Error()
		default:
			r.status.State = "进程已结束，请核对输出"
		}
		cancel()
		r.stop = nil
		close(r.done)
	}()
	return nil
}

func (a *App) StopCheck() {
	r := &a.checks
	r.mu.Lock()
	if r.stop != nil {
		r.status.State = "正在停止…"
		r.stop()
	}
	r.mu.Unlock()
}
