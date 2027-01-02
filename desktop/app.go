package main

import (
	"context"
	"fmt"
	"log"
	"os"
	"path/filepath"
	"sync"

	"github.com/ZhangShenao/harness9/v2/internal/appservice"
	"github.com/ZhangShenao/harness9/v2/internal/engine"
	"github.com/ZhangShenao/harness9/v2/internal/env"
	"github.com/ZhangShenao/harness9/v2/internal/logfmt"
	"github.com/ZhangShenao/harness9/v2/internal/planning"
	"github.com/ZhangShenao/harness9/v2/internal/sandbox"
	wailsruntime "github.com/wailsapp/wails/v2/pkg/runtime"
)

// App 是暴露给前端的绑定对象（Wails Bind）。所有方法都是对 appservice.Service
// 的薄转发，不承载业务逻辑；事件经 agent:event 通道推送给前端。
type App struct {
	homeDir    string
	releaseEnv func()
	initialEnv []string
	version    string
	ctx        context.Context
	mu         sync.Mutex
	svc        *appservice.Service
	workDir    string // 当前 Service 对应的 workDir
	// quitBypass 置位后 beforeClose 直接放行（用户已在前端确认退出）。
	// 仅作为一次性旁路，ConfirmQuit 里先置位再 Quit。
	quitBypass bool
	settings   appservice.Settings
	// sse 是内置 SSE 控制台（独立 harness9-server 子进程）的运行时状态。
	sse    sseConsoleState
	checks checkRunner
}

// NewApp 构造绑定对象。
func NewApp(homeDir, version string) *App {
	return &App{initialEnv: os.Environ(), homeDir: homeDir, version: version}
}

// startup 是 Wails 生命周期回调：保存运行时 ctx，加载持久化设置。
func (a *App) startup(ctx context.Context) {
	a.ctx = ctx
	if st, err := appservice.LoadSettings(a.homeDir); err == nil {
		a.settings = st
	} else {
		log.Print(logfmt.FormatMsg("desktop", fmt.Sprintf("加载设置失败（使用默认值）: %v", err)))
	}
}

// beforeClose 实现退出确认。
//
// Wails v2 的语义（见 darwin/frontend.go 的 Frontend.Quit）与直觉相反：
// 返回 true = 阻止本次关闭；返回 false = 执行退出。
// 关窗按钮（WindowDelegate）与 ⌘Q（AppDelegate）都会走到这里。
//
// 流程：空闲直接放行；任务运行中阻止关闭并通知前端弹确认框，
// 用户确认后前端调用 ConfirmQuit（置旁路位 + Quit），再次进入即放行。
func (a *App) beforeClose(ctx context.Context) bool {
	a.mu.Lock()
	if a.quitBypass {
		a.mu.Unlock()
		return false // 用户已在前端确认退出
	}
	running := (a.svc != nil && a.svc.IsRunning()) || a.CheckStatus().Running
	a.mu.Unlock()
	a.sse.mu.Lock()
	running = running || a.sse.cmd != nil
	a.sse.mu.Unlock()
	if !running {
		return false // 空闲状态直接退出
	}
	// 任务运行中：阻止本次关闭，由前端确认后重入
	wailsruntime.EventsEmit(ctx, "app:quit-requested")
	return true
}

// ConfirmQuit 是前端确认后的退出入口：置旁路位并触发应用退出。
// 下一轮 beforeClose 直接放行，shutdown 中统一释放资源（含中断运行中的任务）。
func (a *App) ConfirmQuit() {
	log.Print(logfmt.FormatMsg("desktop", "用户确认退出"))
	a.mu.Lock()
	a.quitBypass = true
	a.mu.Unlock()
	wailsruntime.Quit(a.ctx)
}

// CancelQuit 复位旁路位（前端取消退出时调用，保证下次关窗仍走确认流程）。
func (a *App) CancelQuit() {
	a.mu.Lock()
	a.quitBypass = false
	a.mu.Unlock()
}

// shutdown 释放服务层资源。
func (a *App) shutdown(ctx context.Context) {
	a.StopCheck()
	a.checks.mu.Lock()
	done := a.checks.done
	a.checks.mu.Unlock()
	if done != nil {
		<-done
	}
	a.stopSSEConsole()
	a.mu.Lock()
	svc := a.svc
	a.mu.Unlock()
	if svc != nil {
		svc.Close()
		a.releaseEnv()
	}
}

// InitResult 是 Initialize 的返回视图：前端冷启动所需的全量状态。
type InitResult struct {
	WorkDir         string                      `json:"work_dir"`
	Version         string                      `json:"version"`
	ActiveSession   appservice.SessionInfoDTO   `json:"active_session"`
	Sessions        []appservice.SessionInfoDTO `json:"sessions"`
	Items           []appservice.HistoryItem    `json:"items"`
	Plan            []planning.PlanItem         `json:"plan"`
	ModelInfo       appservice.ModelInfoDTO     `json:"model_info"`
	SandboxLabel    string                      `json:"sandbox_label"`
	SandboxStatus   []sandbox.SandboxInfo       `json:"sandbox_status"`
	DegradedReason  string                      `json:"degraded_reason,omitempty"`
	Skills          []string                    `json:"skills"`
	Settings        appservice.Settings         `json:"settings"`
	PermissionModes []PermissionModeOption      `json:"permission_modes"`
}

// PermissionModeOption 是权限模式选择器的选项。
type PermissionModeOption struct {
	Value string `json:"value"`
	Label string `json:"label"`
	Desc  string `json:"desc"`
}

// permissionModeOptions 与 internal/engine 的 PermissionMode 枚举对齐。
func permissionModeOptions() []PermissionModeOption {
	return []PermissionModeOption{
		{Value: "default", Label: "默认", Desc: "按项目规则审批，未匹配的敏感工具需确认"},
		{Value: "auto_approve", Label: "规则审批", Desc: "按项目规则和危险操作检查审批"},
		{Value: "read_only", Label: "只读", Desc: "仅开放文件读取、目录、Git 查询和技能读取"},
		{Value: "bypass_all", Label: "跳过审批", Desc: "自动同意审批请求，保留沙箱和拒绝规则"},
	}
}

// Preferences is available before the first provider or sandbox is started.
type Preferences struct {
	Settings        appservice.Settings    `json:"settings"`
	PermissionModes []PermissionModeOption `json:"permission_modes"`
}

func (a *App) Preferences() Preferences {
	a.mu.Lock()
	defer a.mu.Unlock()
	return Preferences{Settings: a.settings, PermissionModes: permissionModeOptions()}
}

// Initialize 装载指定工作目录（切换目录时重建 Service），创建新会话并返回全量状态。
func (a *App) Initialize(workDir string) (InitResult, error) {
	a.mu.Lock()
	defer a.mu.Unlock()

	if a.CheckStatus().Running {
		return InitResult{}, appservice.ErrRunInProgress
	}
	if workDir == "" {
		return InitResult{}, fmt.Errorf("workDir 不能为空")
	}

	// workDir 变更 → 释放旧 Service 后重建
	if a.svc != nil && a.workDir != workDir {
		if a.svc.IsRunning() {
			return InitResult{}, appservice.ErrRunInProgress
		}
		a.svc.Close()
		a.releaseEnv()
		a.svc = nil
		a.workDir = ""
	}

	if a.svc == nil {
		release, err := env.LoadScoped(filepath.Join(workDir, ".env"))
		if err != nil {
			return InitResult{}, err
		}
		svc, err := appservice.NewService(context.Background(), appservice.Config{
			DisableEnvLoad: true,
			WorkDir:        workDir,
			HomeDir:        a.homeDir,
			Model:          a.settings.Model,
			PermissionMode: permissionModeFromSetting(a.settings.PermissionMode),
			SandboxBackend: backendFromSetting(a.settings.SandboxBackend),
		})
		if err != nil {
			release()
			return InitResult{}, err
		}
		a.releaseEnv = release
		a.svc = svc
		a.workDir = workDir
		// 服务事件 → Wails 事件桥
		svc.SetListener(func(evt appservice.Event) {
			wailsruntime.EventsEmit(a.ctx, "agent:event", evt)
		})
		svc.AddRecentWorkDir(workDir)
	}

	if _, err := a.svc.NewSession(); err != nil {
		return InitResult{}, err
	}
	return a.snapshotLocked()
}

// snapshotLocked 组装 InitResult（调用方须持有 a.mu）。
func (a *App) snapshotLocked() (InitResult, error) {
	svc := a.svc
	sessions, err := svc.ListSessions()
	if err != nil {
		return InitResult{}, err
	}
	active, _ := svc.ActiveSession()

	return InitResult{
		WorkDir:         a.workDir,
		Version:         a.version,
		ActiveSession:   active,
		Sessions:        sessions,
		Items:           []appservice.HistoryItem{},
		Plan:            svc.GetCurrentPlan(),
		ModelInfo:       svc.GetModelInfo(),
		SandboxLabel:    svc.SandboxBackendLabel(),
		SandboxStatus:   svc.GetSandboxStatus(),
		DegradedReason:  svc.SandboxDegradedReason(),
		Skills:          svc.SkillsNames(),
		Settings:        svc.GetSettings(),
		PermissionModes: permissionModeOptions(),
	}, nil
}

// PickWorkDir 弹出原生目录选择框。
func (a *App) PickWorkDir() (string, error) {
	return wailsruntime.OpenDirectoryDialog(a.ctx, wailsruntime.OpenDialogOptions{
		Title: "选择可信的项目目录",
	})
}

// RecentWorkDirs 返回最近打开的工作目录。
func (a *App) RecentWorkDirs() ([]string, error) {
	st, err := appservice.LoadSettings(a.homeDir)
	if err != nil {
		return nil, err
	}
	return st.RecentWorkDirs, nil
}

// ListSessions 返回全部会话。
func (a *App) ListSessions() ([]appservice.SessionInfoDTO, error) {
	svc, err := a.service()
	if err != nil {
		return nil, err
	}
	return svc.ListSessions()
}

// Wails v2 supports one result plus error. Keep each session change atomic in the UI.
type SessionView struct {
	Active   appservice.SessionInfoDTO   `json:"active"`
	Sessions []appservice.SessionInfoDTO `json:"sessions"`
	Items    []appservice.HistoryItem    `json:"items"`
	Plan     []planning.PlanItem         `json:"plan"`
}

func (a *App) NewSession() (SessionView, error) {
	return a.switchSession("")
}

func (a *App) OpenSession(id string) (SessionView, error) {
	if id == "" {
		return SessionView{}, fmt.Errorf("缺少会话 ID")
	}
	return a.switchSession(id)
}

func (a *App) switchSession(id string) (SessionView, error) {
	a.mu.Lock()
	defer a.mu.Unlock()
	if a.svc == nil {
		return SessionView{}, appservice.ErrNoActiveSession
	}
	var v SessionView
	var err error
	if id == "" {
		v.Active, err = a.svc.NewSession()
	} else {
		v.Active, v.Items, v.Plan, err = a.svc.OpenSession(id)
	}
	if err != nil {
		return SessionView{}, err
	}
	v.Sessions, err = a.svc.ListSessions()
	return v, err
}

func (a *App) RuntimeInfo() (appservice.RuntimeInfo, error) {
	svc, err := a.service()
	if err != nil {
		return appservice.RuntimeInfo{}, err
	}
	return svc.RuntimeInfo()
}

func (a *App) Memories() ([]appservice.MemoryEntry, error) {
	svc, err := a.service()
	if err != nil {
		return nil, err
	}
	return svc.Memories()
}

func (a *App) ExportTranscript(content string) (bool, error) {
	path, err := wailsruntime.SaveFileDialog(a.ctx, wailsruntime.SaveDialogOptions{Title: "导出对话", DefaultFilename: "harness9.md", CanCreateDirectories: true})
	if err != nil || path == "" {
		return false, err
	}
	if err = os.WriteFile(path, []byte(content), 0600); err != nil {
		return false, err
	}
	return true, nil
}

func (a *App) CopyTranscript(content string) error {
	return wailsruntime.ClipboardSetText(a.ctx, content)
}

// DeleteSession 删除会话并返回刷新后的列表。
func (a *App) DeleteSession(id string) ([]appservice.SessionInfoDTO, error) {
	svc, err := a.service()
	if err != nil {
		return nil, err
	}
	if err := svc.DeleteSession(id); err != nil {
		return nil, err
	}
	return svc.ListSessions()
}

// RenameSession 重命名会话。
func (a *App) RenameSession(id, title string) error {
	svc, err := a.service()
	if err != nil {
		return err
	}
	return svc.RenameSession(id, title)
}

// SendMessage 发送用户消息，启动 agent run（事件经 agent:event 推送）。
func (a *App) SendMessage(prompt string) error {
	a.mu.Lock()
	defer a.mu.Unlock()
	if a.CheckStatus().Running {
		return appservice.ErrRunInProgress
	}
	if a.svc == nil {
		return appservice.ErrNoActiveSession
	}
	return a.svc.SendMessage(prompt)
}

// Interrupt 中断当前任务。
func (a *App) Interrupt() {
	if svc, err := a.service(); err == nil {
		svc.Interrupt()
	}
}

// IsRunning 返回任务运行状态。
func (a *App) IsRunning() bool {
	svc, err := a.service()
	return err == nil && svc.IsRunning()
}

// Compact 手动强制压缩，结果通过事件推送。
func (a *App) Compact() error {
	svc, err := a.service()
	if err != nil {
		return err
	}
	_, err = svc.Compact()
	return err
}

// RespondApproval 应答审批请求。
func (a *App) RespondApproval(id string, approved bool, feedback string, remember bool) error {
	svc, err := a.service()
	if err != nil {
		return err
	}
	return svc.RespondApproval(id, approved, feedback, remember)
}

// PendingApprovals 返回待审批列表（前端重连恢复用）。
func (a *App) PendingApprovals() ([]appservice.ApprovalData, error) {
	svc, err := a.service()
	if err != nil {
		return nil, err
	}
	return svc.PendingApprovals(), nil
}

// GetCurrentPlan 返回当前计划。
func (a *App) GetCurrentPlan() ([]planning.PlanItem, error) {
	svc, err := a.service()
	if err != nil {
		return nil, err
	}
	return svc.GetCurrentPlan(), nil
}

// GetSessionDiff 返回工作目录 git 变更。
func (a *App) GetSessionDiff() (appservice.DiffResult, error) {
	svc, err := a.service()
	if err != nil {
		return appservice.DiffResult{}, err
	}
	return svc.GetSessionDiff()
}

// GetModelInfo 返回模型元信息。
func (a *App) GetModelInfo() (appservice.ModelInfoDTO, error) {
	svc, err := a.service()
	if err != nil {
		return appservice.ModelInfoDTO{}, err
	}
	return svc.GetModelInfo(), nil
}

// GetSandboxStatus 返回沙箱状态快照。
func (a *App) GetSandboxStatus() ([]sandbox.SandboxInfo, error) {
	svc, err := a.service()
	if err != nil {
		return nil, err
	}
	return svc.GetSandboxStatus(), nil
}

// GetSkills 返回技能名列表。
func (a *App) GetSkills() ([]string, error) {
	svc, err := a.service()
	if err != nil {
		return nil, err
	}
	return svc.SkillsNames(), nil
}

// GetSkillContent 返回技能全文。
func (a *App) GetSkillContent(name string) (string, error) {
	svc, err := a.service()
	if err != nil {
		return "", err
	}
	return svc.GetSkillContent(name), nil
}

// SaveSettings 持久化设置并返回重启生效提示（空串表示即时生效）。
func (a *App) SaveSettings(model, permissionMode, sandboxBackend string) (string, error) {
	a.mu.Lock()
	defer a.mu.Unlock()
	if a.svc == nil {
		// 服务未创建（欢迎页阶段）：仅落盘
		st, err := appservice.LoadSettings(a.homeDir)
		if err != nil {
			return "", err
		}
		st.Model, st.PermissionMode, st.SandboxBackend = model, permissionMode, sandboxBackend
		if err := appservice.SaveSettings(a.homeDir, st); err != nil {
			return "", err
		}
		a.settings = st
		return "已保存，打开工作区后生效", nil
	}
	st := a.svc.GetSettings()
	st.Model = model
	st.PermissionMode = permissionMode
	st.SandboxBackend = sandboxBackend
	hint, err := a.svc.SaveSettings(st)
	if err == nil {
		a.settings = st
	}
	return hint, err
}

// service 返回当前 Service；未初始化（前端未走 Initialize 流程）时返回错误。
func (a *App) service() (*appservice.Service, error) {
	a.mu.Lock()
	defer a.mu.Unlock()
	if a.svc == nil {
		return nil, fmt.Errorf("尚未初始化：请先选择工作目录")
	}
	return a.svc, nil
}

// permissionModeFromSetting / backendFromSetting 把设置字符串转为配置值
// （非法值静默回退默认，保证冷启动可用）。
func permissionModeFromSetting(s string) engine.PermissionMode {
	switch s {
	case "auto_approve":
		return engine.PermissionModeAutoApprove
	case "read_only":
		return engine.PermissionModeReadOnly
	case "bypass_all":
		return engine.PermissionModeBypassAll
	default:
		return engine.PermissionModeDefault
	}
}

func backendFromSetting(s string) string {
	switch s {
	case "seatbelt", "bwrap", "off":
		return s
	case "":
		return "" // 未设置：由 appservice 决定（SANDBOX_BACKEND=bwrap，否则 Docker）
	default:
		return "docker"
	}
}
