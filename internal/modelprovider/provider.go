// Package modelprovider 定义 AgentEngine 与底层 LLM Provider 之间的标准化层。
//
// 底层 Provider（OpenAI / Anthropic / OrcaRouter / Nodecode / Atlara …）的
// 流式协议、错误结构与增量语义各不相同。ModelProvider 把它们统一为
// 少量稳定的 ModelEvent，使 AgentEngine 只依赖标准事件，不感知厂商差异：
//
//	text_delta      → 正文增量
//	thinking_delta  → 推理增量
//	finished        → 本次调用完成（携带完整 Message 与 Usage）
//	error           → 本次调用失败
//
// 该层也是未来接入独立模型网关（HTTP/SSE）的接缝：只要实现 Provider
// 接口，AgentEngine 无需任何修改。
package modelprovider

import (
	"context"
	"fmt"

	"github.com/ZhangShenao/harness9/v2/internal/schema"
)

// EventType 是标准化后的模型事件类型。
type EventType string

const (
	// EventTextDelta 表示正文文本增量。
	EventTextDelta EventType = "text_delta"
	// EventThinkingDelta 表示推理内容增量。
	EventThinkingDelta EventType = "thinking_delta"
	// EventFinished 表示一次模型调用完成。
	EventFinished EventType = "finished"
	// EventError 表示一次模型调用失败。
	EventError EventType = "error"
)

// Event 是 ModelProvider 输出的单个标准事件。
//
//	Type == text_delta     → Text 有效
//	Type == thinking_delta → Text 有效
//	Type == finished       → Message、Usage 有效（Usage 可能为 nil）
//	Type == error          → Err 有效
type Event struct {
	Type    EventType
	Text    string
	Message *schema.Message
	Usage   *schema.Usage
	Err     error
}

// Error 返回事件错误的可读文本（无错误时返回空串）。
func (e Event) Error() string {
	if e.Err == nil {
		return ""
	}
	return e.Err.Error()
}

// Provider 是标准化模型层契约。实现方负责把厂商流式协议转换为 ModelEvent。
//
// 返回的 channel 必须在事件发送完毕后关闭；调用方应持续读取直到关闭，
// 以释放底层 HTTP 连接。ctx 取消时实现方应尽快停止并关闭 channel。
type Provider interface {
	Stream(ctx context.Context, messages []schema.Message, availableTools []schema.ToolDefinition) (<-chan Event, error)
}

// ErrNilProvider 表示适配器没有绑定底层 Provider。
var ErrNilProvider = fmt.Errorf("modelprovider: 底层 Provider 不能为空")
