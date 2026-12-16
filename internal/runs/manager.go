package runs

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"errors"
	"fmt"
	"strings"
	"sync"
	"time"

	"github.com/ZhangShenao/harness9/v2/internal/agentengine"
	"github.com/ZhangShenao/harness9/v2/internal/agentevent"
	"github.com/ZhangShenao/harness9/v2/internal/schema"
)

var (
	// ErrEmptyPrompt 表示创建任务时 prompt 为空。
	ErrEmptyPrompt = errors.New("prompt 不能为空")
	// ErrClosed 表示 Manager 已关闭，不再接受新任务。
	ErrClosed = errors.New("run manager 已关闭")
	// ErrNotFound 表示 run_id 不存在（或已被淘汰）。
	ErrNotFound = errors.New("run 不存在")
	// ErrNoRunner 表示 Manager 没有配置 Agent 执行器。
	ErrNoRunner = errors.New("run manager 没有配置 Agent 执行器")
)

// Runner 是 Manager 依赖的 Agent 执行器契约。
// 接口定义在使用者侧（runs），agentengine.Engine 隐式实现，测试可注入脚本化 Runner。
type Runner interface {
	Run(ctx context.Context, req agentengine.Request, emit agentengine.EmitFunc) error
}

// CreateRequest 是创建任务的输入。
type CreateRequest struct {
	Prompt  string           `json:"prompt"`
	History []schema.Message `json:"history,omitempty"`
	Model   string           `json:"model,omitempty"`
}

// Config 是 Manager 的配置。
type Config struct {
	// MaxRetainedRuns 是保留的 run 数量上限（含运行中）。
	// 超出后优先淘汰最老的终态 run；<=0 时默认 100。
	MaxRetainedRuns int
	// MaxEventsPerRun 是单个 run 的事件数量上限；<=0 时默认 100000。
	MaxEventsPerRun int
	// IDGenerator 覆盖 run_id 生成器（测试注入）。
	IDGenerator func() string
}

// Manager 负责创建任务、保存事件日志、提供查询与取消。
// 所有公开方法并发安全。
type Manager struct {
	runner Runner
	cfg    Config

	mu     sync.Mutex
	runs   map[string]*Run
	order  []string
	closed bool
}

// NewManager 创建 Manager。runner 负责实际执行 Agent Loop。
func NewManager(runner Runner, cfg Config) *Manager {
	if cfg.MaxRetainedRuns <= 0 {
		cfg.MaxRetainedRuns = 100
	}
	if cfg.MaxEventsPerRun <= 0 {
		cfg.MaxEventsPerRun = 100000
	}
	if cfg.IDGenerator == nil {
		cfg.IDGenerator = defaultIDGenerator
	}
	return &Manager{
		runner: runner,
		cfg:    cfg,
		runs:   make(map[string]*Run),
	}
}

// Create 创建任务并立即返回。Agent 在后台 goroutine 中异步执行。
//
// 注意：传入的 ctx 只用于携带值，不会被任务继承取消语义——
// HTTP 请求 ctx 在 handler 返回时即取消，若直接派生会误杀后台任务。
// 任务的生命周期由 Manager.Close / Run.Cancel 管理。
func (m *Manager) Create(ctx context.Context, req CreateRequest) (*Run, error) {
	prompt := strings.TrimSpace(req.Prompt)
	if prompt == "" {
		return nil, ErrEmptyPrompt
	}
	if m.runner == nil {
		return nil, ErrNoRunner
	}
	if ctx == nil {
		ctx = context.Background()
	}

	m.mu.Lock()
	if m.closed {
		m.mu.Unlock()
		return nil, ErrClosed
	}
	id := m.cfg.IDGenerator()
	// 正常情况下随机 ID 不会碰撞；对自定义生成器做有界兜底，避免配置错误导致死循环。
	for attempts := 0; m.runs[id] != nil && attempts < 16; attempts++ {
		id = m.cfg.IDGenerator()
	}
	if m.runs[id] != nil {
		id = fmt.Sprintf("run_%d", time.Now().UnixNano())
	}
	runCtx, cancel := context.WithCancel(context.WithoutCancel(ctx))
	run := newRun(id, prompt, req.Model, cancel, m.cfg.MaxEventsPerRun)
	m.runs[id] = run
	m.order = append(m.order, id)
	m.pruneLocked()
	m.mu.Unlock()

	go m.execute(runCtx, run, req)
	return run, nil
}

// execute 运行 Agent 并保证任务最终一定处于终态。
func (m *Manager) execute(ctx context.Context, run *Run, req CreateRequest) {
	defer func() {
		if rec := recover(); rec != nil {
			run.Emit(agentevent.Event{
				Type: agentevent.RunFailed,
				Data: agentevent.RunFailedData{
					Code:    "panic",
					Message: fmt.Sprintf("Agent 执行器 panic：%v", rec),
				},
			})
		}
		if !run.Terminal() {
			if ctx.Err() != nil {
				run.Emit(agentevent.Event{
					Type: agentevent.RunCancelled,
					Data: agentevent.RunCancelledData{Reason: "任务已取消"},
				})
			} else {
				run.Emit(agentevent.Event{
					Type: agentevent.RunFailed,
					Data: agentevent.RunFailedData{
						Code:    "runner_exited",
						Message: "Agent 执行器在发出终止事件前退出",
					},
				})
			}
		}
		run.release()
	}()

	err := m.runner.Run(ctx, agentengine.Request{
		RunID:   run.id,
		Prompt:  run.prompt,
		History: req.History,
		Model:   req.Model,
	}, run.Emit)
	if err != nil && !run.Terminal() {
		if ctx.Err() != nil {
			run.Emit(agentevent.Event{
				Type: agentevent.RunCancelled,
				Data: agentevent.RunCancelledData{Reason: "任务已取消"},
			})
		} else {
			run.Emit(agentevent.Event{
				Type: agentevent.RunFailed,
				Data: agentevent.RunFailedData{
					Code:    "runner_error",
					Message: err.Error(),
				},
			})
		}
	}
}

// Get 返回指定 run；不存在时 ok=false。
func (m *Manager) Get(id string) (*Run, bool) {
	m.mu.Lock()
	defer m.mu.Unlock()
	run, ok := m.runs[id]
	return run, ok
}

// Cancel 请求取消指定 run。返回值 cancelRequested 表示本次是否真正触发取消；
// 已结束的 run 返回 false（幂等）。
func (m *Manager) Cancel(id string) (Snapshot, bool, error) {
	run, ok := m.Get(id)
	if !ok {
		return Snapshot{}, false, ErrNotFound
	}
	requested := run.Cancel()
	return run.Snapshot(), requested, nil
}

// List 返回最近的 run 快照（按创建时间从新到旧）。
func (m *Manager) List(limit int) []Snapshot {
	if limit <= 0 {
		limit = 20
	}
	if limit > 100 {
		limit = 100
	}
	m.mu.Lock()
	ids := make([]string, len(m.order))
	copy(ids, m.order)
	runs := make(map[string]*Run, len(m.runs))
	for id, run := range m.runs {
		runs[id] = run
	}
	m.mu.Unlock()

	out := make([]Snapshot, 0, limit)
	for i := len(ids) - 1; i >= 0 && len(out) < limit; i-- {
		if run := runs[ids[i]]; run != nil {
			out = append(out, run.Snapshot())
		}
	}
	return out
}

// Close 取消并关闭所有 run，之后 Create 返回 ErrClosed。
func (m *Manager) Close() {
	m.mu.Lock()
	if m.closed {
		m.mu.Unlock()
		return
	}
	m.closed = true
	runs := make([]*Run, 0, len(m.runs))
	for _, run := range m.runs {
		runs = append(runs, run)
	}
	m.mu.Unlock()

	for _, run := range runs {
		run.Close()
	}
}

// pruneLocked 淘汰最老的终态 run，保证内存有界（调用方须持有 m.mu）。
func (m *Manager) pruneLocked() {
	for len(m.runs) > m.cfg.MaxRetainedRuns {
		removed := false
		for idx, id := range m.order {
			run := m.runs[id]
			if run == nil {
				m.order = append(m.order[:idx], m.order[idx+1:]...)
				removed = true
				break
			}
			if run.Terminal() {
				run.Close()
				delete(m.runs, id)
				m.order = append(m.order[:idx], m.order[idx+1:]...)
				removed = true
				break
			}
		}
		if !removed {
			return
		}
	}
}

// defaultIDGenerator 生成带随机熵的 run_id。
func defaultIDGenerator() string {
	var buf [9]byte
	if _, err := rand.Read(buf[:]); err == nil {
		return "run_" + hex.EncodeToString(buf[:])
	}
	return fmt.Sprintf("run_%d", time.Now().UnixNano())
}
