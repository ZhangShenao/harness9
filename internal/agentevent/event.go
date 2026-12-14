// Package agentevent 定义前端与后端共享的标准 AgentEvent 协议。
//
// 该协议是前后端解耦的契约层：AgentEngine 只产生这些语义事件，
// HTTP/SSE 传输层负责为事件编号（seq_id）并编码为 SSE 帧，前端按事件
// 类型增量渲染。任何新增事件都必须先在此包中定义，避免传输层与 UI
// 各自发明事件名。
package agentevent

import (
	"encoding/json"
	"fmt"
	"time"
)

// Type 是标准 AgentEvent 的事件类型。
type Type string

const (
	// TaskStarted 表示一次任务（run）开始执行。
	TaskStarted Type = "task.started"
	// TextDelta 表示模型输出的文本增量（正文或推理内容）。
	TextDelta Type = "text.delta"
	// ToolStarted 表示开始执行一次工具调用。
	ToolStarted Type = "tool.started"
	// ToolCompleted 表示一次工具调用完成（成功或失败）。
	ToolCompleted Type = "tool.completed"
	// ModelFinished 表示一次 LLM 调用完成。
	ModelFinished Type = "model.finished"
	// ModelUsage 表示一次 LLM 调用的 token 用量。
	ModelUsage Type = "model.usage"
	// RunCompleted 表示任务正常执行完成。
	RunCompleted Type = "run.completed"
	// RunFailed 表示任务执行失败。
	RunFailed Type = "run.failed"
	// RunCancelled 表示任务被用户取消。
	RunCancelled Type = "run.cancelled"
)

// allTypes 是合法事件类型的白名单。前端与后端测试均以此为唯一事实源。
var allTypes = []Type{
	TaskStarted,
	TextDelta,
	ToolStarted,
	ToolCompleted,
	ModelFinished,
	ModelUsage,
	RunCompleted,
	RunFailed,
	RunCancelled,
}

// AllTypes 返回标准事件类型的副本，调用方可安全修改返回值。
func AllTypes() []Type {
	out := make([]Type, len(allTypes))
	copy(out, allTypes)
	return out
}

// Valid 判断事件类型是否属于标准协议。
func (t Type) Valid() bool {
	for _, candidate := range allTypes {
		if t == candidate {
			return true
		}
	}
	return false
}

// Terminal 判断事件是否为一次 run 的终止事件。
// 终止事件之后不再允许追加任何事件，SSE 连接也会在发送后关闭。
func (t Type) Terminal() bool {
	switch t {
	case RunCompleted, RunFailed, RunCancelled:
		return true
	default:
		return false
	}
}

// String 实现 fmt.Stringer，便于日志与测试断言。
func (t Type) String() string { return string(t) }

// Event 是前后端传输的完整事件信封。
//
// SeqID 由 runs.Manager 在事件入库时分配（从 1 开始单调递增），
// SSE 的 id 字段与之一一对应；前端以此做去重和断点续传。
type Event struct {
	SeqID     uint64    `json:"seq_id"`
	RunID     string    `json:"run_id"`
	Type      Type      `json:"type"`
	Turn      int       `json:"turn,omitempty"`
	Timestamp time.Time `json:"timestamp"`
	Data      any       `json:"data,omitempty"`
}

// Validate 校验事件信封的必填字段。SeqID 允许为 0（事件入库前由
// runs.Manager 分配），但 RunID 必须存在：引擎/管理器在产生事件时即补齐，
// 避免匿名事件进入日志后无法关联到 run。
func (e Event) Validate() error {
	if !e.Type.Valid() {
		return fmt.Errorf("未知 AgentEvent 类型 %q", e.Type)
	}
	if e.RunID == "" {
		return fmt.Errorf("事件 %s 缺少 run_id", e.Type)
	}
	return nil
}

// TextKind 区分正文增量与推理内容增量。
// 标准事件集中没有单独的 thinking 事件，推理内容复用 text.delta，
// 通过 kind 字段区分，避免扩展事件集导致客户端遗漏渲染。
type TextKind string

const (
	// TextKindContent 是正文增量。
	TextKindContent TextKind = "content"
	// TextKindThinking 是推理内容增量。
	TextKindThinking TextKind = "thinking"
)

// TaskStartedData 是 task.started 的载荷。
type TaskStartedData struct {
	Prompt    string `json:"prompt"`
	Model     string `json:"model,omitempty"`
	WorkDir   string `json:"work_dir,omitempty"`
	ToolCount int    `json:"tool_count"`
}

// TextDeltaData 是 text.delta 的载荷。
type TextDeltaData struct {
	Text string   `json:"text"`
	Kind TextKind `json:"kind"`
}

// ToolStartedData 是 tool.started 的载荷。
type ToolStartedData struct {
	ToolCallID string          `json:"tool_call_id"`
	Name       string          `json:"name"`
	Arguments  json.RawMessage `json:"arguments,omitempty"`
}

// ToolCompletedData 是 tool.completed 的载荷。
type ToolCompletedData struct {
	ToolCallID string `json:"tool_call_id"`
	Name       string `json:"name"`
	Output     string `json:"output"`
	IsError    bool   `json:"is_error"`
	DurationMs int64  `json:"duration_ms"`
}

// ModelFinishedData 是 model.finished 的载荷。
type ModelFinishedData struct {
	Turn          int  `json:"turn"`
	HasToolCalls  bool `json:"has_tool_calls"`
	ToolCallCount int  `json:"tool_call_count"`
	ContentChars  int  `json:"content_chars"`
}

// ModelUsageData 是 model.usage 的载荷。
type ModelUsageData struct {
	Turn          int `json:"turn"`
	InputTokens   int `json:"input_tokens"`
	OutputTokens  int `json:"output_tokens"`
	TotalTokens   int `json:"total_tokens"`
	ContextWindow int `json:"context_window,omitempty"`
}

// RunCompletedData 是 run.completed 的载荷。
type RunCompletedData struct {
	Turns      int    `json:"turns"`
	DurationMs int64  `json:"duration_ms"`
	Output     string `json:"output,omitempty"`
}

// RunFailedData 是 run.failed 的载荷。
type RunFailedData struct {
	Code       string `json:"code"`
	Message    string `json:"message"`
	Turns      int    `json:"turns"`
	DurationMs int64  `json:"duration_ms,omitempty"`
}

// RunCancelledData 是 run.cancelled 的载荷。
type RunCancelledData struct {
	Reason     string `json:"reason"`
	Turns      int    `json:"turns"`
	DurationMs int64  `json:"duration_ms,omitempty"`
}
