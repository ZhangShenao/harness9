// Package runs 管理一次 Agent 任务（run）的生命周期与 SSE 事件日志。
//
// 设计要点：
//   - 创建、订阅、取消三个动作彼此独立：Create 立即返回 run_id，
//     Stream 可以从任意 seq_id 回放，Cancel 只负责触发 context 取消；
//   - 每个事件在入库时分配单调递增的 seq_id，作为 SSE id 与前端去重键；
//   - 事件日志对订阅者只读，订阅者可以晚于任务启动接入而不丢事件；
//   - 终止事件（run.completed / run.failed / run.cancelled）之后拒绝追加事件，
//     订阅流在发送终止事件后关闭。
package runs

import (
	"context"
	"fmt"
	"sort"
	"sync"
	"time"

	"github.com/ZhangShenao/harness9/v2/internal/agentevent"
)

// Status 是 run 的生命周期状态。
type Status string

const (
	// StatusRunning 表示任务正在执行。
	StatusRunning Status = "running"
	// StatusCompleted 表示任务正常完成。
	StatusCompleted Status = "completed"
	// StatusFailed 表示任务失败。
	StatusFailed Status = "failed"
	// StatusCancelled 表示任务被取消。
	StatusCancelled Status = "cancelled"
)

// Terminal 判断状态是否为终态。
func (s Status) Terminal() bool {
	switch s {
	case StatusCompleted, StatusFailed, StatusCancelled:
		return true
	default:
		return false
	}
}

// Snapshot 是 run 的可序列化状态视图。
type Snapshot struct {
	RunID           string     `json:"run_id"`
	Status          Status     `json:"status"`
	Model           string     `json:"model,omitempty"`
	CreatedAt       time.Time  `json:"created_at"`
	FinishedAt      *time.Time `json:"finished_at,omitempty"`
	LastSeqID       uint64     `json:"last_seq_id"`
	EventCount      int        `json:"event_count"`
	CancelRequested bool       `json:"cancel_requested"`
}

// Run 是一次任务的内存事件日志与取消句柄。
type Run struct {
	id        string
	prompt    string
	model     string
	createdAt time.Time
	maxEvents int
	cancel    context.CancelFunc

	mu              sync.Mutex
	events          []agentevent.Event
	seq             uint64
	status          Status
	finishedAt      time.Time
	cancelRequested bool
	closed          bool
	notify          chan struct{}
}

// newRun 创建运行中的 Run。cancel 可以为 nil（测试场景）。
func newRun(id, prompt, model string, cancel context.CancelFunc, maxEvents int) *Run {
	return &Run{
		id:        id,
		prompt:    prompt,
		model:     model,
		createdAt: time.Now().UTC(),
		maxEvents: maxEvents,
		cancel:    cancel,
		status:    StatusRunning,
	}
}

// ID 返回 run_id。
func (r *Run) ID() string { return r.id }

// Prompt 返回创建任务时的原始 prompt。
func (r *Run) Prompt() string { return r.prompt }

// Emit 把引擎事件写入日志并分配 seq_id。
//
// 该方法并发安全：AgentEngine 的并发工具 goroutine 会同时上报
// tool.completed。终态之后的事件一律丢弃，保证 seq 连续且终止事件唯一。
func (r *Run) Emit(ev agentevent.Event) {
	r.mu.Lock()
	// 溢出收尾需要在释放锁之后取消底层执行：cancel 会让引擎 goroutine
	// 停止调用并尝试 Emit，此时不能再持有 r.mu。
	var cancelAfterUnlock context.CancelFunc
	defer func() {
		r.mu.Unlock()
		if cancelAfterUnlock != nil {
			cancelAfterUnlock()
		}
	}()
	if r.closed || r.status.Terminal() {
		return
	}
	if !ev.Type.Valid() {
		// 非标准事件不允许进入日志：它会污染 seq 空间并让前端无法路由。
		return
	}
	// 事件缓冲区有界，防止异常长任务无限占用内存。
	// 溢出时用一个终止事件收尾，让订阅者得到明确结果。
	if r.maxEvents > 0 && len(r.events) >= r.maxEvents && !ev.Type.Terminal() {
		cancelAfterUnlock = r.cancel
		ev = agentevent.Event{
			Type: agentevent.RunFailed,
			Turn: ev.Turn,
			Data: agentevent.RunFailedData{
				Code:    "event_buffer_overflow",
				Message: fmt.Sprintf("事件日志超过上限（%d 条）", r.maxEvents),
				Turns:   ev.Turn,
			},
		}
	}

	ev.RunID = r.id
	if err := ev.Validate(); err != nil {
		return
	}
	r.seq++
	ev.SeqID = r.seq
	if ev.Timestamp.IsZero() {
		ev.Timestamp = time.Now().UTC()
	}
	r.events = append(r.events, ev)

	switch ev.Type {
	case agentevent.RunCompleted:
		r.status = StatusCompleted
	case agentevent.RunFailed:
		r.status = StatusFailed
	case agentevent.RunCancelled:
		r.status = StatusCancelled
	}
	if ev.Type.Terminal() {
		r.finishedAt = time.Now().UTC()
		r.closed = true
	}

	r.wakeSubscribersLocked()
}

// wakeSubscribersLocked 只唤醒已订阅的读者。下一批读者按需共用新的通知通道。
func (r *Run) wakeSubscribersLocked() {
	if r.notify != nil {
		close(r.notify)
		r.notify = nil
	}
}

// Stream 从 fromSeq（不含）开始回放事件，并在终止事件后关闭 channel。
//
// 订阅者可以随时接入：先回放已产生的事件，再等待新事件。
// ctx 取消只影响当前订阅，不影响 run 本身。
func (r *Run) Stream(ctx context.Context, fromSeq uint64) <-chan agentevent.Event {
	out := make(chan agentevent.Event, 64)
	go func() {
		defer close(out)

		r.mu.Lock()
		index := sort.Search(len(r.events), func(i int) bool {
			return r.events[i].SeqID > fromSeq
		})
		r.mu.Unlock()

		for {
			r.mu.Lock()
			// 日志只追加，已发布的元素不可修改。固定本批次的边界后即可解锁发送。
			batch := r.events[index:len(r.events):len(r.events)]
			index = len(r.events)
			done := r.closed
			if !done && r.notify == nil {
				r.notify = make(chan struct{})
			}
			notify := r.notify
			r.mu.Unlock()

			for _, ev := range batch {
				select {
				case <-ctx.Done():
					return
				case out <- ev:
				}
			}
			if done {
				return
			}
			select {
			case <-ctx.Done():
				return
			case <-notify:
			}
		}
	}()
	return out
}

// Snapshot 返回当前状态快照。
func (r *Run) Snapshot() Snapshot {
	r.mu.Lock()
	defer r.mu.Unlock()
	snap := Snapshot{
		RunID:           r.id,
		Status:          r.status,
		Model:           r.model,
		CreatedAt:       r.createdAt,
		LastSeqID:       r.seq,
		EventCount:      len(r.events),
		CancelRequested: r.cancelRequested,
	}
	if !r.finishedAt.IsZero() {
		finished := r.finishedAt
		snap.FinishedAt = &finished
	}
	return snap
}

// Terminal 判断 run 是否已经结束。
func (r *Run) Terminal() bool {
	r.mu.Lock()
	defer r.mu.Unlock()
	return r.status.Terminal()
}

// Cancel 请求取消 run。返回 true 表示本次调用真正触发了取消；
// 已经结束的 run 返回 false（幂等）。
func (r *Run) Cancel() bool {
	r.mu.Lock()
	if r.closed || r.status.Terminal() {
		r.mu.Unlock()
		return false
	}
	r.cancelRequested = true
	cancel := r.cancel
	r.mu.Unlock()
	if cancel != nil {
		cancel()
	}
	return true
}

// Close 强制关闭 run（用于服务退出或日志淘汰），不产生终止事件。
func (r *Run) Close() {
	r.mu.Lock()
	if r.closed {
		r.mu.Unlock()
		return
	}
	r.closed = true
	cancel := r.cancel
	r.wakeSubscribersLocked()
	r.mu.Unlock()
	if cancel != nil {
		cancel()
	}
}

// release 释放取消函数（任务已经自然结束，不需要再广播事件）。
func (r *Run) release() {
	r.mu.Lock()
	cancel := r.cancel
	r.mu.Unlock()
	if cancel != nil {
		cancel()
	}
}
