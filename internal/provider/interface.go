// Package provider abstracts the communication layer between the harness9
// engine and LLM backends (OpenAI, Anthropic, Google, and compatible gateways).
// Code programs against the LLMProvider interface, so a concrete backend can be
// swapped without touching engine logic.
package provider

import (
	"context"

	"github.com/ZhangShenao/harness9/v2/internal/schema"
)

// LLMProvider is the unified contract for talking to a large language model.
// An implementation hides API-specific details: authentication, endpoint
// resolution, request/response mapping, streaming and retry policy.
//
// The engine calls Generate or GenerateStream on every turn of the agent loop,
// passing the full conversation context and the tools available at that moment.
// The provider returns one assistant Message, which may hold plain text
// reasoning, one or more tool call requests, or both.
//
// The interface has two modes:
//   - Generate: blocking call that returns the complete response, suitable for
//     batch work or when live output is not needed.
//   - GenerateStream: streaming call that delivers incremental chunks over a
//     channel, suitable for interactive use.
//
// Both methods share the same message and tool conversion logic; only the
// underlying SDK call differs (New vs NewStreaming).
type LLMProvider interface {
	// Generate sends the conversation history and the available tool
	// definitions to the LLM and returns the model's complete response Message
	// together with token usage.
	//
	// Parameters:
	//   - ctx: controls cancellation and timeout of the underlying HTTP call
	//   - messages: the full conversation context, including the system prompt,
	//     earlier user/assistant messages and tool observations
	//   - availableTools: tools the model may call this turn; pass nil to
	//     withhold all tools (thinking phase) and a non-empty slice to restore
	//     them (action phase)
	//
	// ToolCalls is populated when the model decides to call tools; otherwise
	// Content holds the final text answer and the agent loop terminates. Usage
	// reports the actual token consumption of the call and may be nil.
	Generate(ctx context.Context, messages []schema.Message, availableTools []schema.ToolDefinition) (*schema.Message, *schema.Usage, error)

	// GenerateStream calls the LLM in streaming mode and returns response
	// increments chunk by chunk over a channel.
	//
	// Parameters match Generate exactly. Each chunk is one increment:
	//   - StreamChunkTextDelta:     text delta (per token)
	//   - StreamChunkThinkingDelta: reasoning delta (per token, thinking models only)
	//   - StreamChunkDone:          end of stream, carrying the complete Message
	//   - StreamChunkError:         failure
	//
	// The returned channel is closed when the stream ends. Callers must read
	// until it is closed so the underlying HTTP connection is released.
	GenerateStream(ctx context.Context, messages []schema.Message, availableTools []schema.ToolDefinition) (<-chan schema.StreamChunk, error)
}

// sendStreamChunk sends a chunk on a StreamChunk channel while honoring
// context cancellation. It selects on ctx.Done() so a cancelled context (for
// example a timeout or manual interrupt) never blocks the send and leaks a
// goroutine.
//
// A false return means the context is already cancelled and the caller should
// exit its goroutine immediately.
func sendStreamChunk(ctx context.Context, ch chan<- schema.StreamChunk, chunk schema.StreamChunk) bool {
	select {
	case <-ctx.Done():
		return false
	case ch <- chunk:
		return true
	}
}
