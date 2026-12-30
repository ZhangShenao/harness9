// Package httpapi 暴露标准的前后端分离 HTTP 接口。
//
// 核心协议（任务的创建 / 订阅 / 取消彼此独立）：
//
//	POST /runs                    创建任务，立即返回 run_id，后台异步执行
//	GET  /runs/{run_id}/events    订阅 SSE 事件（支持 Last-Event-ID 断点续传）
//	POST /runs/{run_id}/cancel    取消任务
//
// 辅助接口：GET /runs、GET /runs/{run_id}、GET /healthz、GET /api/info，
// 以及可选的 SPA 静态资源托管。所有响应均为 JSON（SSE 除外）。
package httpapi

import (
	"errors"
	"fmt"
	"log"
	"net/http"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"github.com/ZhangShenao/harness9/v2/internal/agentevent"
	"github.com/ZhangShenao/harness9/v2/internal/logfmt"
	"github.com/ZhangShenao/harness9/v2/internal/runs"
	"github.com/ZhangShenao/harness9/v2/internal/schema"
)

// Config 是 HTTP 服务的构造配置。
type Config struct {
	// Manager 是 run 生命周期与事件日志的唯一事实源。
	Manager *runs.Manager
	// Version / Model / WorkDir / Provider 仅用于 /api/info 展示。
	Version  string
	Model    string
	WorkDir  string
	Provider string
	// StaticDir 非空时托管前端构建产物（SPA fallback 到 index.html）。
	StaticDir string
	// AllowedOrigins 是 CORS 白名单；为空时仅允许 localhost / 127.0.0.1。
	AllowedOrigins []string
	// AllowedHosts 是额外允许的 Host 名（不含端口）。loopback 始终允许。
	AllowedHosts []string
	// APIToken 非空时，/runs 与 /api 需要 Authorization: Bearer 或 ?token=。
	APIToken string
	// Heartbeat 是 SSE 心跳间隔；<=0 时默认 15s。
	Heartbeat time.Duration
}

// Server 是 HTTP API 的路由与配置容器。
type Server struct {
	cfg       Config
	mux       *http.ServeMux
	origins   map[string]bool
	hosts     map[string]bool
	heartbeat time.Duration
}

// defaultOrigins 是开发模式下的默认 CORS 白名单（Vite dev / preview）。
// 不采用“任意 localhost”策略：本服务能执行任意工具，任意本地网页都不应默认可调用。
var defaultOrigins = []string{
	"http://localhost:5173",
	"http://127.0.0.1:5173",
	"http://localhost:4173",
	"http://127.0.0.1:4173",
}

// New 创建 HTTP API。Manager 为必填项。
func New(cfg Config) (*Server, error) {
	if cfg.Manager == nil {
		return nil, errors.New("httpapi: Manager 不能为空")
	}
	if cfg.Heartbeat <= 0 {
		cfg.Heartbeat = 15 * time.Second
	}
	s := &Server{
		cfg:       cfg,
		mux:       http.NewServeMux(),
		origins:   make(map[string]bool),
		hosts:     make(map[string]bool),
		heartbeat: cfg.Heartbeat,
	}
	if len(cfg.AllowedOrigins) == 0 {
		for _, origin := range defaultOrigins {
			s.origins[origin] = true
		}
	} else {
		for _, origin := range cfg.AllowedOrigins {
			origin = strings.TrimSpace(origin)
			if origin != "" {
				s.origins[origin] = true
			}
		}
	}
	for _, host := range cfg.AllowedHosts {
		host = normalizeHostName(host)
		if host != "" {
			s.hosts[host] = true
		}
	}
	s.routes()
	return s, nil
}

// Handler 返回带 CORS / 安全头的完整 handler。
func (s *Server) Handler() http.Handler {
	return s.withMiddleware(s.mux)
}

func (s *Server) routes() {
	s.mux.HandleFunc("GET /healthz", s.handleHealth)
	s.mux.HandleFunc("GET /api/info", s.handleInfo)
	s.mux.HandleFunc("POST /runs", s.handleCreateRun)
	s.mux.HandleFunc("GET /runs", s.handleListRuns)
	s.mux.HandleFunc("GET /runs/{runID}", s.handleGetRun)
	s.mux.HandleFunc("GET /runs/{runID}/events", s.handleEvents)
	s.mux.HandleFunc("POST /runs/{runID}/cancel", s.handleCancelRun)
	s.mux.HandleFunc("GET /", s.handleStatic)
}

// withMiddleware 统一处理 Host 校验、CORS、预检、鉴权与安全响应头。
func (s *Server) withMiddleware(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("X-Content-Type-Options", "nosniff")
		if !s.hostAllowed(r.Host) {
			writeError(w, http.StatusForbidden, "host_not_allowed", "Host 不在允许列表中")
			return
		}
		origin := r.Header.Get("Origin")
		allowed := s.originAllowed(origin, r.Host)
		if origin != "" && !allowed {
			writeError(w, http.StatusForbidden, "origin_not_allowed", "该 Origin 不在 CORS 白名单中")
			return
		}
		if origin != "" && allowed {
			w.Header().Set("Access-Control-Allow-Origin", origin)
			w.Header().Add("Vary", "Origin")
			w.Header().Set("Access-Control-Allow-Methods", "GET, POST, OPTIONS")
			w.Header().Set("Access-Control-Allow-Headers", "Authorization, Content-Type, Last-Event-ID")
			w.Header().Set("Access-Control-Expose-Headers", "Last-Event-ID, Retry-After")
			w.Header().Set("Access-Control-Max-Age", "600")
		}
		if r.Method == http.MethodOptions {
			w.WriteHeader(http.StatusNoContent)
			return
		}
		if !s.authorize(r) {
			w.Header().Set("WWW-Authenticate", `Bearer realm="harness9"`)
			writeError(w, http.StatusUnauthorized, "unauthorized", "缺少或无效的 API token")
			return
		}
		next.ServeHTTP(w, r)
	})
}

// createRunResponse 是 POST /runs 的响应。
type createRunResponse struct {
	RunID     string      `json:"run_id"`
	Status    runs.Status `json:"status"`
	EventsURL string      `json:"events_url"`
	CancelURL string      `json:"cancel_url"`
	CreatedAt time.Time   `json:"created_at"`
}

type createRunRequest struct {
	Prompt  string           `json:"prompt"`
	History []historyMessage `json:"history,omitempty"`
	Model   string           `json:"model,omitempty"`
}

type historyMessage struct {
	Role    string `json:"role"`
	Content string `json:"content"`
}

// maxHistoryMessages / maxMessageChars 限制请求体，避免把超大上下文直接打进内存。
const (
	maxHistoryMessages = 200
	maxMessageChars    = 200000
	maxRequestBody     = 4 << 20
)

func (s *Server) handleCreateRun(w http.ResponseWriter, r *http.Request) {
	if !requireJSON(w, r) {
		return
	}
	var req createRunRequest
	if err := decodeJSON(w, r, &req); err != nil {
		writeError(w, http.StatusBadRequest, "invalid_json", fmt.Sprintf("请求体解析失败：%v", err))
		return
	}
	if len(req.History) > maxHistoryMessages {
		writeError(w, http.StatusBadRequest, "history_too_large", fmt.Sprintf("history 最多 %d 条", maxHistoryMessages))
		return
	}
	history := make([]schema.Message, 0, len(req.History))
	for idx, item := range req.History {
		if len(item.Content) > maxMessageChars {
			writeError(w, http.StatusBadRequest, "message_too_large", fmt.Sprintf("history[%d] 超过 %d 字符", idx, maxMessageChars))
			return
		}
		switch item.Role {
		case string(schema.RoleUser):
			history = append(history, schema.Message{Role: schema.RoleUser, Content: item.Content})
		case string(schema.RoleAssistant):
			history = append(history, schema.Message{Role: schema.RoleAssistant, Content: item.Content})
		default:
			writeError(w, http.StatusBadRequest, "invalid_role", fmt.Sprintf("history[%d].role 只能是 user 或 assistant", idx))
			return
		}
	}
	if len(req.Prompt) > maxMessageChars {
		writeError(w, http.StatusBadRequest, "prompt_too_large", fmt.Sprintf("prompt 超过 %d 字符", maxMessageChars))
		return
	}
	// 模型在服务端装配时固定，请求体中的 model 只允许与之一致，
	// 避免 task.started 展示的模型名与实际调用不一致。
	if req.Model != "" && s.cfg.Model != "" && req.Model != s.cfg.Model {
		writeError(w, http.StatusBadRequest, "model_mismatch",
			fmt.Sprintf("当前服务只提供模型 %q，不支持在请求中切换", s.cfg.Model))
		return
	}

	run, err := s.cfg.Manager.Create(r.Context(), runs.CreateRequest{
		Prompt:  req.Prompt,
		History: history,
		// 请求未显式带 model 时，记录服务端实际使用的模型，
		// 保证 GET /runs/{id} 与创建响应中的模型信息一致。
		Model: firstNonEmpty(req.Model, s.cfg.Model),
	})
	if err != nil {
		switch {
		case errors.Is(err, runs.ErrEmptyPrompt):
			writeError(w, http.StatusBadRequest, "empty_prompt", "prompt 不能为空")
		case errors.Is(err, runs.ErrClosed):
			writeError(w, http.StatusServiceUnavailable, "service_closed", "服务正在关闭")
		default:
			writeError(w, http.StatusInternalServerError, "create_failed", err.Error())
		}
		return
	}

	snap := run.Snapshot()
	log.Print(logfmt.FormatMsg("httpapi", fmt.Sprintf("创建 run %s │ prompt_chars=%d history=%d", snap.RunID, len(req.Prompt), len(history))))
	writeJSON(w, http.StatusAccepted, createRunResponse{
		RunID:     snap.RunID,
		Status:    snap.Status,
		EventsURL: "/runs/" + snap.RunID + "/events",
		CancelURL: "/runs/" + snap.RunID + "/cancel",
		CreatedAt: snap.CreatedAt,
	})
}

func (s *Server) handleGetRun(w http.ResponseWriter, r *http.Request) {
	runID := r.PathValue("runID")
	run, ok := s.cfg.Manager.Get(runID)
	if !ok {
		writeError(w, http.StatusNotFound, "run_not_found", "run 不存在或已被淘汰")
		return
	}
	writeJSON(w, http.StatusOK, run.Snapshot())
}

func (s *Server) handleListRuns(w http.ResponseWriter, r *http.Request) {
	limit := 20
	if raw := r.URL.Query().Get("limit"); raw != "" {
		parsed, err := strconv.Atoi(raw)
		if err != nil || parsed <= 0 {
			writeError(w, http.StatusBadRequest, "invalid_limit", "limit 必须是正整数")
			return
		}
		limit = parsed
	}
	writeJSON(w, http.StatusOK, map[string]any{"runs": s.cfg.Manager.List(limit)})
}

func (s *Server) handleCancelRun(w http.ResponseWriter, r *http.Request) {
	if !requireJSON(w, r) {
		return
	}
	snap, requested, err := s.cfg.Manager.Cancel(r.PathValue("runID"))
	if err != nil {
		if errors.Is(err, runs.ErrNotFound) {
			writeError(w, http.StatusNotFound, "run_not_found", "run 不存在或已被淘汰")
			return
		}
		writeError(w, http.StatusInternalServerError, "cancel_failed", err.Error())
		return
	}
	log.Print(logfmt.FormatMsg("httpapi", fmt.Sprintf("取消 run %s │ requested=%v status=%s", snap.RunID, requested, snap.Status)))
	status := http.StatusOK
	if requested {
		status = http.StatusAccepted
	}
	writeJSON(w, status, snap)
}

func (s *Server) handleHealth(w http.ResponseWriter, _ *http.Request) {
	writeJSON(w, http.StatusOK, map[string]any{
		"status":  "ok",
		"version": s.cfg.Version,
		"time":    time.Now().UTC(),
	})
}

// endpointInfo 描述一个对外协议端点，供前端/调试页展示。
type endpointInfo struct {
	Method      string `json:"method"`
	Path        string `json:"path"`
	Description string `json:"description"`
}

func (s *Server) handleInfo(w http.ResponseWriter, _ *http.Request) {
	types := agentevent.AllTypes()
	eventTypes := make([]string, len(types))
	for i, typ := range types {
		eventTypes[i] = string(typ)
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"name":        "harness9-sse",
		"version":     s.cfg.Version,
		"model":       s.cfg.Model,
		"work_dir":    s.cfg.WorkDir,
		"provider":    s.cfg.Provider,
		"event_types": eventTypes,
		"endpoints": []endpointInfo{
			{Method: "POST", Path: "/runs", Description: "创建任务并立即返回 run_id"},
			{Method: "GET", Path: "/runs/{run_id}/events", Description: "订阅 SSE 事件（Last-Event-ID 断点续传）"},
			{Method: "POST", Path: "/runs/{run_id}/cancel", Description: "取消任务"},
		},
		"heartbeat_seconds": int(s.heartbeat.Seconds()),
	})
}

// handleStatic 托管 SPA 构建产物；未知路径回退到 index.html。
func (s *Server) handleStatic(w http.ResponseWriter, r *http.Request) {
	if s.cfg.StaticDir == "" {
		writeError(w, http.StatusNotFound, "frontend_not_built", "未配置前端静态目录，请先执行 cd web && npm run build，或使用 npm run dev 访问开发服务器")
		return
	}
	clean := filepath.Clean("/" + strings.TrimPrefix(r.URL.Path, "/"))
	rel := strings.TrimPrefix(clean, "/")
	if rel == "" || rel == "." {
		rel = "index.html"
	}
	full := filepath.Join(s.cfg.StaticDir, filepath.FromSlash(rel))
	if !withinDir(s.cfg.StaticDir, full) {
		writeError(w, http.StatusNotFound, "not_found", "资源不存在")
		return
	}
	if info, err := os.Stat(full); err == nil && !info.IsDir() {
		http.ServeFile(w, r, full)
		return
	}
	index := filepath.Join(s.cfg.StaticDir, "index.html")
	if _, err := os.Stat(index); err != nil {
		writeError(w, http.StatusNotFound, "not_found", "资源不存在")
		return
	}
	http.ServeFile(w, r, index)
}

// withinDir 防止静态资源路径穿越。
func withinDir(root, target string) bool {
	absRoot, err := filepath.Abs(root)
	if err != nil {
		return false
	}
	absTarget, err := filepath.Abs(target)
	if err != nil {
		return false
	}
	rel, err := filepath.Rel(absRoot, absTarget)
	if err != nil {
		return false
	}
	return rel == "." || (!strings.HasPrefix(rel, ".."+string(filepath.Separator)) && rel != "..")
}
