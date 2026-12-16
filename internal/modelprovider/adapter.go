package modelprovider

import (
	"context"
	"errors"
	"fmt"

	"github.com/ZhangShenao/harness9/v2/internal/provider"
	"github.com/ZhangShenao/harness9/v2/internal/schema"
)

// Adapter 把 harness9 现有的 provider.LLMProvider 适配为标准化 ModelProvider。
//
// 现有 Provider 的流式契约（schema.StreamChunk）已经包含 text/thinking/done/error
// 四类增量；Adapter 只做类型映射与生命周期兜底，不重复解析厂商协议。
type Adapter struct {
	inner provider.LLMProvider
}

// NewAdapter 创建标准化适配器。inner 为 nil 时返回的适配器在 Stream 时返回错误。
func NewAdapter(inner provider.LLMProvider) *Adapter {
	return &Adapter{inner: inner}
}

// New 是 NewAdapter 的简写，便于在装配代码中表达“构造一个 ModelProvider”。
func New(inner provider.LLMProvider) *Adapter {
	return NewAdapter(inner)
}

// Inner 返回底层 Provider，供测试或可观测包装器使用。
func (a *Adapter) Inner() provider.LLMProvider {
	if a == nil {
		return nil
	}
	return a.inner
}

// Stream 实现 Provider 接口。
func (a *Adapter) Stream(ctx context.Context, messages []schema.Message, availableTools []schema.ToolDefinition) (<-chan Event, error) {
	if a == nil || a.inner == nil {
		return nil, ErrNilProvider
	}
	chunks, err := a.inner.GenerateStream(ctx, messages, availableTools)
	if err != nil {
		return nil, fmt.Errorf("modelprovider: 启动流式调用失败：%w", err)
	}
	if chunks == nil {
		return nil, fmt.Errorf("modelprovider: Provider 返回了 nil 事件流")
	}

	out := make(chan Event)
	go func() {
		defer close(out)

		finished := false
		for chunk := range chunks {
			// Done 之后仍继续排空底层 channel，确保 Provider 的发送 goroutine
			// 能正常退出；重复的 Done 事件会被忽略。
			if finished {
				continue
			}
			switch chunk.Type {
			case schema.StreamChunkTextDelta:
				if !sendEvent(ctx, out, Event{Type: EventTextDelta, Text: chunk.Delta}) {
					return
				}
			case schema.StreamChunkThinkingDelta:
				if !sendEvent(ctx, out, Event{Type: EventThinkingDelta, Text: chunk.Delta}) {
					return
				}
			case schema.StreamChunkDone:
				finished = true
				if !sendEvent(ctx, out, Event{
					Type:    EventFinished,
					Message: chunk.Message,
					Usage:   chunk.Usage,
				}) {
					return
				}
			case schema.StreamChunkError:
				finished = true
				msg := chunk.Error
				if msg == "" {
					msg = "模型流返回了未知错误"
				}
				sendEvent(ctx, out, Event{Type: EventError, Err: errors.New(msg)})
				return
			}
		}

		// 底层 channel 关闭但从未发送 Done/Error：协议异常。
		// ctx 取消属于正常终止路径，不额外制造错误事件。
		if !finished && ctx.Err() == nil {
			sendEvent(ctx, out, Event{
				Type: EventError,
				Err:  errors.New("模型流在完成事件之前关闭"),
			})
		}
	}()
	return out, nil
}

// sendEvent 向输出 channel 发送事件，同时感知 ctx 取消，避免 goroutine 泄漏。
func sendEvent(ctx context.Context, ch chan<- Event, ev Event) bool {
	select {
	case <-ctx.Done():
		return false
	case ch <- ev:
		return true
	}
}
