package main

import (
	"context"
	"encoding/json"
	"fmt"
	"time"

	"github.com/ZhangShenao/harness9/v2/internal/provider"
	"github.com/ZhangShenao/harness9/v2/internal/schema"
)

// mockProvider 是 --mock 模式使用的确定性 Provider。
//
// 它不访问网络，按“文本 → 工具调用 → 最终回答”的固定剧本流式输出，
// 让前端可以在没有 API Key 的情况下完整联调 SSE 事件、工具卡片、
// seq 去重与断线重连。每个 Run 的第二次调用（messages 末尾是工具结果）
// 返回最终文本，因此不会无限循环调用工具。
type mockProvider struct{}

func newMockProvider() provider.LLMProvider { return &mockProvider{} }

func (m *mockProvider) Generate(_ context.Context, messages []schema.Message, tools []schema.ToolDefinition) (*schema.Message, *schema.Usage, error) {
	message := m.response(messages, tools)
	return message, &schema.Usage{InputTokens: 128, OutputTokens: 64}, nil
}

func (m *mockProvider) GenerateStream(ctx context.Context, messages []schema.Message, tools []schema.ToolDefinition) (<-chan schema.StreamChunk, error) {
	message := m.response(messages, tools)
	ch := make(chan schema.StreamChunk)
	go func() {
		defer close(ch)
		send := func(chunk schema.StreamChunk) bool {
			select {
			case <-ctx.Done():
				return false
			case ch <- chunk:
				return true
			}
		}

		// 逐 rune 输出，并在每个 token 之间留出可感知的间隔，
		// 方便观察前端 rAF 合批效果。ctx 取消时立即停止。
		for _, r := range []rune(message.Content) {
			if !send(schema.StreamChunk{Type: schema.StreamChunkTextDelta, Delta: string(r)}) {
				return
			}
			select {
			case <-ctx.Done():
				return
			case <-time.After(8 * time.Millisecond):
			}
		}
		send(schema.StreamChunk{
			Type:    schema.StreamChunkDone,
			Message: message,
			Usage:   &schema.Usage{InputTokens: 128, OutputTokens: 64},
		})
	}()
	return ch, nil
}

func (m *mockProvider) response(messages []schema.Message, tools []schema.ToolDefinition) *schema.Message {
	if len(messages) > 0 {
		last := messages[len(messages)-1]
		if last.Role == schema.RoleUser && last.ToolCallID != "" {
			return &schema.Message{
				Role: schema.RoleAssistant,
				Content: fmt.Sprintf(
					"工具执行完成，我拿到了工作目录的输出（%d 字符）。\n\n这是一个 **Mock Provider** 演示回复：真实运行时这里会是模型的最终答案。SSE 事件序列已经完整走通：text.delta → tool.started → tool.completed → model.finished → run.completed。",
					len(last.Content),
				),
			}
		}
	}

	if len(tools) == 0 {
		return &schema.Message{Role: schema.RoleAssistant, Content: "当前没有可用工具。"}
	}

	args, _ := json.Marshal(map[string]string{"command": "pwd && ls -la"})
	return &schema.Message{
		Role:    schema.RoleAssistant,
		Content: "我先查看当前工作目录，确认运行环境，然后给出结论。",
		ToolCalls: []schema.ToolCall{{
			ID:        "call_mock_1",
			Name:      "bash",
			Arguments: args,
		}},
	}
}
