// Package providertest provides test doubles and stub implementations of
// provider.LLMProvider for unit and integration tests.
//
// Typical usage:
//
//	import "github.com/ZhangShenao/harness9/v2/internal/provider/providertest"
//
//	mock := providertest.NewMock()
//	eng := engine.NewAgentEngine(mock, registry, workDir)
//	err := eng.Run(ctx, "test prompt")
package providertest

import (
	"context"
	"sync/atomic"

	"github.com/ZhangShenao/harness9/v2/internal/provider"
	"github.com/ZhangShenao/harness9/v2/internal/schema"
)

// mockProvider is a deterministic LLMProvider stub simulating a two-stage
// ReAct conversation:
//
//	Thinking call (tools=nil)    -> reasoning response
//	Action call 1 (tools=[bash]) -> bash tool call
//	Action call 2 (tools=[bash]) -> final text response, terminating the loop
//
// It is safe for concurrent use via atomic.Int32. Each test should create its
// own instance with NewMock so turn counters do not leak across tests.
type mockProvider struct {
	// turn counts non-thinking calls (calls with tools=nil do not increment it).
	turn atomic.Int32
}

// Generate implements provider.LLMProvider by delegating to simulateResponse.
// Usage is always nil for this test stub.
func (m *mockProvider) Generate(_ context.Context, _ []schema.Message, tools []schema.ToolDefinition) (*schema.Message, *schema.Usage, error) {
	return m.simulateResponse(tools), nil, nil
}

// GenerateStream implements provider.LLMProvider by emitting the simulated
// text in a single StreamChunkTextDelta followed by StreamChunkDone.
func (m *mockProvider) GenerateStream(ctx context.Context, _ []schema.Message, tools []schema.ToolDefinition) (<-chan schema.StreamChunk, error) {
	msg := m.simulateResponse(tools)

	ch := make(chan schema.StreamChunk)
	go func() {
		defer close(ch)

		// Inline context-aware send to avoid depending on unexported provider helpers.
		send := func(chunk schema.StreamChunk) bool {
			select {
			case <-ctx.Done():
				return false
			case ch <- chunk:
				return true
			}
		}

		if msg.Content != "" {
			if !send(schema.StreamChunk{Type: schema.StreamChunkTextDelta, Delta: msg.Content}) {
				return
			}
		}
		send(schema.StreamChunk{Type: schema.StreamChunkDone, Message: msg})
	}()
	return ch, nil
}

// simulateResponse returns a deterministic response based on tools and turn:
//   - empty tools (thinking phase): returns reasoning text
//   - non-empty tools, turn == 1: returns a bash tool call
//   - non-empty tools, turn > 1: returns a final plain-text answer
func (m *mockProvider) simulateResponse(tools []schema.ToolDefinition) *schema.Message {
	if len(tools) == 0 {
		return &schema.Message{
			Role:    schema.RoleAssistant,
			Content: "【深度思考】目标是检查文件。我不能直接盲猜，我需要先调用 bash 工具执行 ls 命令，看看当前目录下有什么，然后再做定夺。",
		}
	}

	t := m.turn.Add(1)
	if t == 1 {
		return &schema.Message{
			Role:    schema.RoleAssistant,
			Content: "我要执行我刚才规划的步骤了。",
			ToolCalls: []schema.ToolCall{
				{ID: "call_123", Name: "bash", Arguments: []byte(`{"command": "ls -la"}`)},
			},
		}
	}

	return &schema.Message{
		Role:    schema.RoleAssistant,
		Content: "根据工具返回的结果，我看到了 main.go，任务圆满完成！",
	}
}

// NewMock constructs a new deterministic mockProvider with its turn counter
// initialized to zero. Create a fresh instance per test to avoid shared state.
func NewMock() provider.LLMProvider {
	return &mockProvider{}
}

// MockWithCallback is a configurable test provider that delegates each model
// call to a user-supplied callback function.
type MockWithCallback struct {
	fn func(msgs []schema.Message, tools []schema.ToolDefinition) schema.Message
}

// NewMockWithCallback creates a MockWithCallback that invokes fn on every
// Generate or GenerateStream call.
func NewMockWithCallback(fn func([]schema.Message, []schema.ToolDefinition) schema.Message) *MockWithCallback {
	return &MockWithCallback{fn: fn}
}

// Generate implements provider.LLMProvider by invoking the configured callback.
// Usage is always nil for this test stub.
func (m *MockWithCallback) Generate(_ context.Context, msgs []schema.Message, tools []schema.ToolDefinition) (*schema.Message, *schema.Usage, error) {
	result := m.fn(msgs, tools)
	return &result, nil, nil
}

// GenerateStream implements provider.LLMProvider by streaming the callback's
// response as a single text delta followed by StreamChunkDone.
func (m *MockWithCallback) GenerateStream(ctx context.Context, msgs []schema.Message, tools []schema.ToolDefinition) (<-chan schema.StreamChunk, error) {
	result := m.fn(msgs, tools)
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
		if result.Content != "" {
			if !send(schema.StreamChunk{Type: schema.StreamChunkTextDelta, Delta: result.Content}) {
				return
			}
		}
		send(schema.StreamChunk{Type: schema.StreamChunkDone, Message: &result})
	}()
	return ch, nil
}
