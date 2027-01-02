// Command harness9-server 启动 harness9 的前后端分离 HTTP/SSE 服务。
//
// 客户端通过三个核心接口与 Agent 交互：
//
//	POST /runs                    创建任务，立即返回 run_id
//	GET  /runs/{run_id}/events    订阅 SSE 事件
//	POST /runs/{run_id}/cancel    取消任务
//
// 同一进程可选择托管 web/dist 前端构建产物，实现单端口部署；
// 开发阶段则由 Vite dev server 代理 /runs 与 /api 到本服务。
package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"log"
	"net"
	"net/http"
	"net/url"
	"os"
	"os/signal"
	"path/filepath"
	"strings"
	"syscall"
	"time"

	"github.com/ZhangShenao/harness9/v2/internal/agentengine"
	"github.com/ZhangShenao/harness9/v2/internal/env"
	"github.com/ZhangShenao/harness9/v2/internal/httpapi"
	"github.com/ZhangShenao/harness9/v2/internal/logfmt"
	"github.com/ZhangShenao/harness9/v2/internal/modelprovider"
	"github.com/ZhangShenao/harness9/v2/internal/provider"
	"github.com/ZhangShenao/harness9/v2/internal/runs"
	"github.com/ZhangShenao/harness9/v2/internal/tools"
)

// version 由 -ldflags 注入；本地构建显示 dev。
var version = "dev"

func main() {
	addr := flag.String("addr", "", "HTTP 监听地址（默认 HARNESS9_ADDR 或 127.0.0.1:8787）")
	workDir := flag.String("workdir", "", "Agent 工作目录（默认当前目录）")
	model := flag.String("model", "", "模型名称（默认读取 LLM_MODEL / Provider 默认值）")
	staticDir := flag.String("static", "", "前端构建产物目录（默认自动探测 web/dist）")
	maxTurns := flag.Int("max-turns", 50, "单次任务最大 Turn 数")
	toolTimeout := flag.Duration("tool-timeout", 120*time.Second, "单个工具执行超时")
	maxConcurrent := flag.Int("max-concurrent-tools", 4, "同一 Turn 内最大并发工具数")
	systemPromptFile := flag.String("system-prompt-file", "", "覆盖 system prompt 的文本文件")
	mockMode := flag.Bool("mock", false, "使用确定性 Mock Provider 启动（无需 API Key，仅供前端联调）")
	tokenFlag := flag.String("token", "", "API token（默认 HARNESS9_API_TOKEN；为空时启动时随机生成）")
	versionFlag := flag.Bool("version", false, "打印版本号并退出")
	flag.Parse()

	if *versionFlag {
		fmt.Println("harness9-server " + version)
		return
	}

	cwd, err := os.Getwd()
	if err != nil {
		log.Fatal(logfmt.FormatMsg("server", fmt.Sprintf("获取当前目录失败：%v", err)))
	}
	if *workDir == "" {
		*workDir = cwd
	}
	absWorkDir, err := filepath.Abs(*workDir)
	if err != nil {
		log.Fatal(logfmt.FormatMsg("server", fmt.Sprintf("解析工作目录失败：%v", err)))
	}

	// .env 只补缺，系统环境变量优先；文件不存在不算错误。
	if err := env.Load(filepath.Join(absWorkDir, ".env")); err != nil {
		log.Print(logfmt.FormatMsg("server", fmt.Sprintf("加载 .env 失败（忽略）：%v", err)))
	}
	// 地址必须在 .env 加载后解析：HARNESS9_ADDR 可能只存在于 workspace/.env。
	// 显式 --addr 仍然优先。
	*addr = resolveListenAddr(*addr)
	warnNonLoopbackAddr(*addr)

	if *model == "" {
		*model = os.Getenv("LLM_MODEL")
	}
	if *model == "" {
		*model = provider.DefaultModelFromEnv()
	}
	var rawProvider provider.LLMProvider
	if *mockMode {
		rawProvider = newMockProvider()
		if *model == "" || *model == provider.DefaultModelFromEnv() {
			*model = "mock-model"
		}
		log.Print(logfmt.FormatMsg("server", "已启用 --mock：使用确定性 Mock Provider（不会调用真实 LLM）"))
	} else {
		rawProvider, err = provider.NewFromEnv(*model)
		if err != nil {
			log.Fatal(logfmt.FormatMsg("server", fmt.Sprintf("创建 LLM Provider 失败：%v", err)))
		}
	}

	registry := tools.NewRegistry()
	for _, tool := range []tools.BaseTool{
		tools.NewReadFileTool(absWorkDir),
		tools.NewWriteFileTool(absWorkDir),
		tools.NewEditFileTool(absWorkDir),
		tools.NewBashTool(absWorkDir),
		tools.NewGitStatusTool(absWorkDir),
		tools.NewGitDiffTool(absWorkDir),
		tools.NewListTreeTool(absWorkDir),
		tools.NewWebFetchTool(),
		tools.NewWebSearchTool(),
	} {
		if err := registry.Register(tool); err != nil {
			log.Fatal(logfmt.FormatMsg("server", fmt.Sprintf("注册工具 %s 失败：%v", tool.Name(), err)))
		}
	}

	systemPrompt := ""
	if *systemPromptFile != "" {
		data, err := os.ReadFile(*systemPromptFile)
		if err != nil {
			log.Fatal(logfmt.FormatMsg("server", fmt.Sprintf("读取 system prompt 失败：%v", err)))
		}
		systemPrompt = string(data)
	}

	limits := provider.GetModelLimits(*model)
	engine := agentengine.New(modelprovider.New(rawProvider), registry, agentengine.Config{
		Model:              *model,
		WorkDir:            absWorkDir,
		SystemPrompt:       systemPrompt,
		MaxTurns:           *maxTurns,
		ToolTimeout:        *toolTimeout,
		MaxConcurrentTools: *maxConcurrent,
		ContextWindow:      limits.ContextTokens,
	})
	manager := runs.NewManager(engine, runs.Config{
		MaxRetainedRuns: 100,
		MaxEventsPerRun: 100000,
	})
	defer manager.Close()

	resolvedStatic := resolveStaticDir(*staticDir, absWorkDir)
	providerName := providerLabel()
	if *mockMode {
		providerName = "mock"
	}
	apiToken, generatedToken, err := resolveAPIToken(*tokenFlag)
	if err != nil {
		log.Fatal(logfmt.FormatMsg("server", fmt.Sprintf("生成 API token 失败：%v", err)))
	}
	api, err := httpapi.New(httpapi.Config{
		Manager:        manager,
		Version:        version,
		Model:          *model,
		WorkDir:        absWorkDir,
		Provider:       providerName,
		StaticDir:      resolvedStatic,
		AllowedOrigins: parseCSV(os.Getenv("CORS_ORIGINS")),
		AllowedHosts:   allowedHostsForListen(*addr, parseCSV(os.Getenv("HARNESS9_ALLOWED_HOSTS"))),
		APIToken:       apiToken,
		Heartbeat:      15 * time.Second,
	})
	if err != nil {
		log.Fatal(logfmt.FormatMsg("server", fmt.Sprintf("初始化 HTTP API 失败：%v", err)))
	}

	server := &http.Server{
		Addr:              *addr,
		Handler:           api.Handler(),
		ReadHeaderTimeout: 10 * time.Second,
		IdleTimeout:       120 * time.Second,
	}

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	log.Print(logfmt.FormatMsg("server", fmt.Sprintf(
		"harness9-server 启动 │ addr=http://%s model=%s provider=%s workdir=%s static=%s",
		*addr, *model, providerName, absWorkDir, displayOrDash(resolvedStatic),
	)))
	logAPIAccess(*addr, apiToken, generatedToken)
	if resolvedStatic == "" {
		log.Print(logfmt.FormatMsg("server", "未找到 web/dist；开发模式请运行 cd web && npm run dev，生产模式请先 npm run build"))
	}

	serverErr := make(chan error, 1)
	go func() {
		serverErr <- server.ListenAndServe()
	}()

	select {
	case err := <-serverErr:
		if err != nil && !errors.Is(err, http.ErrServerClosed) {
			log.Fatal(logfmt.FormatMsg("server", fmt.Sprintf("HTTP 服务退出：%v", err)))
		}
	case <-ctx.Done():
		log.Print(logfmt.FormatMsg("server", "收到退出信号，正在关闭服务"))
		// 先取消所有 run，让活跃的 SSE handler 收到终止信号并退出，
		// 再等待 HTTP 连接排空；否则 Shutdown 会一直等到超时。
		manager.Close()
		shutdownCtx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		if err := server.Shutdown(shutdownCtx); err != nil {
			log.Print(logfmt.FormatMsg("server", fmt.Sprintf("优雅关闭失败：%v", err)))
		}
	}
	log.Print(logfmt.FormatMsg("server", "harness9-server 已退出"))
}

// resolveStaticDir 在未显式指定时探测常见的 web/dist 位置。
func resolveStaticDir(explicit, workDir string) string {
	if explicit != "" {
		return explicit
	}
	candidates := []string{
		filepath.Join(workDir, "web", "dist"),
		filepath.Join("web", "dist"),
	}
	for _, candidate := range candidates {
		if _, err := os.Stat(filepath.Join(candidate, "index.html")); err == nil {
			return candidate
		}
	}
	return ""
}

// parseCSV 解析逗号分隔配置。空值时返回 nil。
func parseCSV(raw string) []string {
	if strings.TrimSpace(raw) == "" {
		return nil
	}
	var out []string
	for _, item := range strings.Split(raw, ",") {
		if item = strings.TrimSpace(item); item != "" {
			out = append(out, item)
		}
	}
	return out
}

func resolveAPIToken(explicit string) (string, bool, error) {
	if value := strings.TrimSpace(explicit); value != "" {
		return value, false, nil
	}
	if value := strings.TrimSpace(os.Getenv("HARNESS9_API_TOKEN")); value != "" {
		return value, false, nil
	}
	token, err := httpapi.NewAPIToken()
	if err != nil {
		return "", false, err
	}
	return token, true, nil
}

func allowedHostsForListen(addr string, extra []string) []string {
	hosts := append([]string{}, extra...)
	host, _, err := net.SplitHostPort(addr)
	if err != nil {
		return hosts
	}
	host = strings.TrimSpace(host)
	if host == "" || host == "0.0.0.0" || host == "::" {
		return hosts
	}
	if host == "localhost" {
		return hosts
	}
	if ip := net.ParseIP(host); ip != nil && ip.IsLoopback() {
		return hosts
	}
	return append(hosts, host)
}

func consoleBaseURL(addr string) string {
	host, port, err := net.SplitHostPort(addr)
	if err != nil {
		return "http://" + addr
	}
	if host == "" || host == "0.0.0.0" || host == "::" {
		host = "127.0.0.1"
	}
	return "http://" + net.JoinHostPort(host, port)
}

func logAPIAccess(addr, token string, generated bool) {
	source := "已配置"
	if generated {
		source = "已随机生成"
	}
	base := consoleBaseURL(addr)
	log.Print(logfmt.FormatMsg("server", fmt.Sprintf("API token %s；请求 /runs 与 /api 时携带 Authorization: Bearer <token>", source)))
	// Desktop passes an explicit token and opens the console itself.
	if os.Getenv("HARNESS9_DESKTOP_CONSOLE") == "1" && !generated {
		return
	}
	log.Print(logfmt.FormatMsg("server", "API token: "+token))
	log.Print(logfmt.FormatMsg("server", "Web 控制台："+consoleURLWithToken(base, token)))
	log.Print(logfmt.FormatMsg("server", "Vite 开发控制台："+consoleURLWithToken("http://localhost:5173", token)))
}

func consoleURLWithToken(base, token string) string {
	return strings.TrimRight(base, "/") + "/?token=" + url.QueryEscape(token)
}

// providerLabel 推断当前 Provider 名称，仅用于 /api/info 展示。
func providerLabel() string {
	if explicit := strings.ToLower(strings.TrimSpace(os.Getenv("LLM_PROVIDER"))); explicit != "" {
		return explicit
	}
	for _, candidate := range []struct {
		env  string
		name string
	}{
		{"OPENAI_API_KEY", "openai"},
		{"ORCAROUTER_API_KEY", "orcarouter"},
		{"NODECODE_API_KEY", "nodecode"},
		{"ATLARA_API_KEY", "atlara"},
		{"KUNAVO_API_KEY", "kunavo"},
		{"TRUSTEDROUTER_API_KEY", "trustedrouter"},
		{"MARTLLM_API_KEY", "martllm"},
		{"ATLASCLOUD_API_KEY", "atlascloud"},
		{"GEMINI_API_KEY", "gemini"},
	} {
		if os.Getenv(candidate.env) != "" {
			return candidate.name
		}
	}
	return "unknown"
}

func envOr(key, fallback string) string {
	if value := strings.TrimSpace(os.Getenv(key)); value != "" {
		return value
	}
	return fallback
}

// resolveListenAddr 解析监听地址：显式 --addr > HARNESS9_ADDR > 默认 loopback。
func resolveListenAddr(explicit string) string {
	if value := strings.TrimSpace(explicit); value != "" {
		return value
	}
	return envOr("HARNESS9_ADDR", "127.0.0.1:8787")
}

func displayOrDash(value string) string {
	if value == "" {
		return "-"
	}
	return value
}

// warnNonLoopbackAddr 对非 loopback 监听地址发出显式告警。
// 即便启用了 token，本服务仍可执行工具，绑定到公网/局域网地址属于高风险配置。
func warnNonLoopbackAddr(addr string) {
	host, _, err := net.SplitHostPort(addr)
	if err != nil {
		log.Print(logfmt.FormatMsg("server", fmt.Sprintf("警告：无法解析监听地址 %q：%v", addr, err)))
		return
	}
	if host == "" {
		log.Print(logfmt.FormatMsg("server", "警告：监听地址未指定主机，将绑定所有网卡；该服务可执行工具，请勿暴露到不可信网络"))
		return
	}
	if host == "localhost" {
		return
	}
	if ip := net.ParseIP(host); ip != nil && ip.IsLoopback() {
		return
	}
	log.Print(logfmt.FormatMsg("server", fmt.Sprintf("警告：监听地址 %q 不是 loopback；该服务可执行工具，请勿暴露到不可信网络", addr)))
}
