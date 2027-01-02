package main

import (
	"fmt"
	"log"
	"net"
	"net/http"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"
	"syscall"
	"time"

	"github.com/ZhangShenao/harness9/v2/internal/appservice"
	"github.com/ZhangShenao/harness9/v2/internal/httpapi"
	"github.com/ZhangShenao/harness9/v2/internal/logfmt"
	wailsruntime "github.com/wailsapp/wails/v2/pkg/runtime"
)

// sseConsoleState 持有内置 SSE 控制台子进程的运行时状态。
//
// 设计取舍：SSE 控制台是独立进程（cmd/harness9-server），而不是在 Wails
// 进程内再装配一套 Provider/Tool/Engine。这样：
//   - 桌面前端（Wails 绑定）与 Web 前端（HTTP/SSE）可以并行存在，互不污染；
//   - SSE 服务崩溃不会拖垮桌面客户端；
//   - 用户关闭 SSE 控制台或退出 App 时可直接终止子进程。
type sseConsoleState struct {
	mu         sync.Mutex
	cmd        *exec.Cmd
	done       chan struct{}
	logFile    *os.File
	url        string
	mock       bool
	workDir    string
	autoOpen   bool
	activeDir  string
	activeMock bool
}

// configureSSE 由 main 在启动前注入命令行配置。
func (a *App) configureSSE(mock bool, workDir string, autoOpen bool) {
	a.sse.mu.Lock()
	defer a.sse.mu.Unlock()
	a.sse.mock = mock
	a.sse.workDir = workDir
	a.sse.autoOpen = autoOpen
}

func (a *App) showConsole() {
	if a.ctx != nil {
		wailsruntime.EventsEmit(a.ctx, "app:console")
	}
}

func (a *App) ConsoleAutoOpen() bool { return a.sse.autoOpen }

func (a *App) StopConsole() { a.stopSSEConsole() }

func (a *App) ConsoleRunning() bool {
	a.sse.mu.Lock()
	defer a.sse.mu.Unlock()
	return a.sse.runningLocked()
}

func (s *sseConsoleState) runningLocked() bool {
	if s.cmd == nil {
		return false
	}
	// Wait closes done before taking the lock, including during startup.
	select {
	case <-s.done:
		return false
	default:
		return true
	}
}

// OpenSSEConsole opens the existing session in an external browser.
func (a *App) OpenSSEConsole() (string, error) {
	a.sse.mu.Lock()
	if !a.sse.runningLocked() {
		a.sse.mu.Unlock()
		return "", fmt.Errorf("请先启动控制台")
	}
	url := a.sse.url
	a.sse.mu.Unlock()

	if a.ctx != nil {
		wailsruntime.BrowserOpenURL(a.ctx, url)
	}
	return url, nil
}

// StartConsole waits for the bundled server before exposing its loopback URL.
func (a *App) StartConsole(demo bool) (string, error) {
	a.sse.mu.Lock()
	defer a.sse.mu.Unlock()

	workDir := a.sseWorkDirPath(a.sse.workDir)
	mock := a.sse.mock || demo
	if demo {
		workDir = filepath.Join(a.homeDir, ".harness9", "desktop", "demo")
		if err := os.MkdirAll(workDir, 0700); err != nil {
			return "", err
		}
	}
	if a.sse.runningLocked() {
		if a.sse.activeDir != workDir || a.sse.activeMock != mock {
			return "", fmt.Errorf("请先停止其他工作目录或模式的控制台")
		}
		return a.sse.url, nil
	}
	if a.sse.cmd != nil {
		a.clearConsoleLocked()
	}
	resources, err := a.sseResourcesDir()
	if err != nil {
		return "", err
	}
	serverBin := filepath.Join(resources, "harness9-server")
	webDir := filepath.Join(resources, "web")
	if _, err := os.Stat(serverBin); err != nil {
		return "", fmt.Errorf("找不到内置 SSE 服务 %s：%w", serverBin, err)
	}
	if _, err := os.Stat(filepath.Join(webDir, "index.html")); err != nil {
		return "", fmt.Errorf("找不到内置 SSE 前端 %s：%w", webDir, err)
	}

	if _, err := os.Stat(workDir); err != nil {
		return "", fmt.Errorf("SSE 工作目录不可用 %s：%w", workDir, err)
	}
	port, err := freeLoopbackPort()
	if err != nil {
		return "", fmt.Errorf("分配 SSE 端口失败：%w", err)
	}
	addr := fmt.Sprintf("127.0.0.1:%d", port)
	token, err := httpapi.NewAPIToken()
	if err != nil {
		return "", fmt.Errorf("生成 SSE API token 失败：%w", err)
	}
	consoleURL := sseConsoleURL(addr, token)

	logDir := filepath.Join(a.homeDir, ".harness9", "desktop", "logs")
	if err := os.MkdirAll(logDir, 0o700); err != nil {
		return "", fmt.Errorf("创建 SSE 日志目录失败：%w", err)
	}
	logPath := filepath.Join(logDir, "sse-server.log")
	logFile, err := os.OpenFile(logPath, os.O_CREATE|os.O_WRONLY|os.O_APPEND, 0o600)
	if err != nil {
		return "", fmt.Errorf("打开 SSE 日志失败：%w", err)
	}
	_, _ = fmt.Fprintf(logFile, "\n[%s] 启动 SSE 控制台 │ addr=%s workdir=%s mock=%v\n",
		time.Now().Format(time.RFC3339), addr, workDir, mock)

	args := []string{"--addr", addr, "--workdir", workDir, "--static", webDir}
	if mock {
		args = append(args, "--mock")
	}
	cmd := exec.Command(serverBin, args...)
	cmd.Dir = workDir
	cmd.Env = upsertEnv(a.initialEnv, "HARNESS9_API_TOKEN", token)
	cmd.Env = upsertEnv(cmd.Env, "HARNESS9_DESKTOP_CONSOLE", "1")
	cmd.Stdout = logFile
	cmd.Stderr = logFile
	if err := cmd.Start(); err != nil {
		_ = logFile.Close()
		return "", fmt.Errorf("启动 SSE 服务失败：%w", err)
	}

	done := make(chan struct{})
	a.sse.activeDir, a.sse.activeMock = workDir, mock
	a.sse.cmd = cmd
	a.sse.done = done
	a.sse.logFile = logFile
	a.sse.url = consoleURL

	go func() {
		waitErr := cmd.Wait()
		close(done)
		a.sse.mu.Lock()
		unexpected := a.sse.cmd == cmd
		if unexpected {
			a.clearConsoleLocked()
		}
		a.sse.mu.Unlock()
		if unexpected && a.ctx != nil {
			wailsruntime.EventsEmit(a.ctx, "app:console-exited")
		}
		log.Print(logfmt.FormatMsg("desktop-sse", fmt.Sprintf("SSE 服务退出 │ err=%v log=%s", waitErr, logPath)))
	}()

	if err := waitForHealth("http://"+addr+"/", done, 10*time.Second); err != nil {
		a.stopSSEConsoleLocked(cmd, done)
		a.clearConsoleLocked()
		return "", fmt.Errorf("%w（日志：%s）", err, logPath)
	}

	// 写一个 URL 文件，便于用户/脚本在浏览器里直接打开控制台。
	_ = os.WriteFile(filepath.Join(logDir, "sse-console.url"), []byte(consoleURL+"\n"), 0o600)
	log.Print(logfmt.FormatMsg("desktop-sse", fmt.Sprintf("SSE 控制台已启动 │ %s", addr)))
	return consoleURL, nil
}

func sseConsoleURL(addr, token string) string {
	return "http://" + addr + "/?token=" + url.QueryEscape(token)
}

func upsertEnv(env []string, key, value string) []string {
	prefix := key + "="
	out := make([]string, 0, len(env)+1)
	replaced := false
	for _, item := range env {
		if strings.HasPrefix(item, prefix) {
			if !replaced {
				out = append(out, prefix+value)
				replaced = true
			}
			continue
		}
		out = append(out, item)
	}
	if !replaced {
		out = append(out, prefix+value)
	}
	return out
}

// Another app instance may already have replaced the shortcut.
func (a *App) removeConsoleURLLocked() {
	if a.sse.url == "" {
		return
	}
	path := filepath.Join(a.homeDir, ".harness9", "desktop", "logs", "sse-console.url")
	if data, err := os.ReadFile(path); err == nil && strings.TrimSpace(string(data)) == a.sse.url {
		_ = os.Remove(path)
	}
}

func (a *App) clearConsoleLocked() {
	a.removeConsoleURLLocked()
	if a.sse.logFile != nil {
		_ = a.sse.logFile.Close()
	}
	a.sse.cmd = nil
	a.sse.done = nil
	a.sse.logFile = nil
	a.sse.url = ""
}

// stopSSEConsole 终止内置 SSE 子进程。
func (a *App) stopSSEConsole() {
	a.sse.mu.Lock()
	cmd, done := a.sse.cmd, a.sse.done
	a.clearConsoleLocked()
	a.sse.mu.Unlock()
	a.stopSSEConsoleLocked(cmd, done)
}

func (a *App) stopSSEConsoleLocked(cmd *exec.Cmd, done chan struct{}) {
	if cmd == nil || cmd.Process == nil {
		return
	}
	_ = cmd.Process.Signal(syscall.SIGTERM)
	if done != nil {
		select {
		case <-done:
			return
		case <-time.After(2 * time.Second):
		}
	}
	_ = cmd.Process.Kill()
}

// sseResourcesDir 定位 App 包内的 SSE 资源目录（Contents/Resources）。
func (a *App) sseResourcesDir() (string, error) {
	exe, err := os.Executable()
	if err != nil {
		return "", fmt.Errorf("获取可执行文件路径失败：%w", err)
	}
	if resolved, err := filepath.EvalSymlinks(exe); err == nil {
		exe = resolved
	}
	resources := filepath.Clean(filepath.Join(filepath.Dir(exe), "..", "Resources"))
	if _, err := os.Stat(filepath.Join(resources, "harness9-server")); err == nil {
		return resources, nil
	}
	// 开发模式（go run / wails dev）兜底：允许通过环境变量指向仓库构建产物。
	if override := os.Getenv("HARNESS9_SSE_RESOURCES"); override != "" {
		if _, err := os.Stat(override); err == nil {
			return override, nil
		}
	}
	return "", fmt.Errorf("应用资源目录不存在：%s（请使用 scripts/package-sse-console.sh 重新打包）", resources)
}

// sseWorkDirPath 解析 SSE 控制台使用的工作目录：
// 命令行参数 > 当前桌面会话 workDir > 最近工作目录 > home。
func (a *App) sseWorkDirPath(configured string) string {
	if configured != "" {
		return configured
	}
	a.mu.Lock()
	workDir := a.workDir
	a.mu.Unlock()
	if workDir != "" {
		return workDir
	}
	if st, err := appservice.LoadSettings(a.homeDir); err == nil && len(st.RecentWorkDirs) > 0 {
		return st.RecentWorkDirs[0]
	}
	return a.homeDir
}

// freeLoopbackPort 向内核申请一个空闲的 127.0.0.1 端口。
func freeLoopbackPort() (int, error) {
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		return 0, err
	}
	defer listener.Close()
	addr, ok := listener.Addr().(*net.TCPAddr)
	if !ok {
		return 0, fmt.Errorf("unexpected listener address %T", listener.Addr())
	}
	return addr.Port, nil
}

// waitForHealth 轮询 /healthz，直到 SSE 服务就绪或超时。
func waitForHealth(baseURL string, done <-chan struct{}, timeout time.Duration) error {
	client := &http.Client{Timeout: 500 * time.Millisecond}
	deadline := time.Now().Add(timeout)
	var lastErr error
	for time.Now().Before(deadline) {
		resp, err := client.Get(baseURL + "healthz")
		if err == nil {
			_ = resp.Body.Close()
			if resp.StatusCode == http.StatusOK {
				return nil
			}
			lastErr = fmt.Errorf("healthz 返回 %d", resp.StatusCode)
		} else {
			lastErr = err
		}
		select {
		case <-done:
			return fmt.Errorf("SSE 服务提前退出，请检查模型配置")
		case <-time.After(100 * time.Millisecond):
		}
	}
	if lastErr == nil {
		lastErr = fmt.Errorf("等待超时")
	}
	return fmt.Errorf("SSE 服务未在 %s 内就绪：%w", timeout, lastErr)
}
