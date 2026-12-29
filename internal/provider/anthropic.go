// Package provider — adapter for the Anthropic Messages API.
// This file implements LLMProvider on the Anthropic Messages API, with extended thinking (WithThinkingBudget).
package provider

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"strings"

	"github.com/ZhangShenao/harness9/v2/internal/schema"
	"github.com/anthropics/anthropic-sdk-go"
	"github.com/anthropics/anthropic-sdk-go/option"
)

// AnthropicProvider is the Anthropic Claude implementation of LLMProvider. It works with any backend that follows the
// Anthropic Messages API (Anthropic itself, OpenRouter and other Anthropic-compatible endpoints).
//
// Authentication and endpoint come from the ANTHROPIC_API_KEY and ANTHROPIC_BASE_URL environment variables,
// so one implementation can be pointed at different Anthropic-compatible services.
//
// Note the key differences between the Anthropic Messages API and the OpenAI Chat Completion API:
//   - The system prompt is not part of the messages array; it is passed as a separate system parameter
//   - Responses use content blocks (text / tool_use) instead of one content + tool_calls structure
//   - maxTokens is required (OpenAI lets you omit it)
//
// Both methods share one message conversion layer: Generate and GenerateStream use the same convertMessages /
// convertTools logic and differ only in how they call the underlying SDK:
//   - Generate uses client.Messages.New() (blocking)
//   - GenerateStream uses client.Messages.NewStreaming() (streaming)
type AnthropicProvider struct {
	// client is the Anthropic SDK client, which handles HTTP, authentication and retries.
	client anthropic.Client
	// model is the model identifier, e.g. "claude-sonnet-4-20250514".
	model string
	// maxTokens is the maximum number of output tokens per response. The Anthropic API requires it.
	maxTokens int64
	// thinkingBudget is the maximum reasoning token budget when extended thinking is on. 0 turns it off.
	thinkingBudget int64
}

// AnthropicOption is the functional option type of AnthropicProvider.
type AnthropicOption func(*AnthropicProvider)

// WithThinkingBudget turns on Anthropic extended thinking and sets the reasoning token budget.
// A budget of 0 turns extended thinking off.
// The Anthropic API requires budget_tokens ≥ 1024, so smaller values are raised to 1024.
func WithThinkingBudget(budget int64) AnthropicOption {
	return func(p *AnthropicProvider) {
		if budget > 0 && budget < 1024 {
			budget = 1024
		}
		p.thinkingBudget = budget
	}
}

// NewAnthropicProvider creates and returns an AnthropicProvider.
// It reads ANTHROPIC_API_KEY and ANTHROPIC_BASE_URL from the environment for authentication;
// maxTokens <= 0 is replaced with 4096 (the Anthropic API requires the parameter).
func NewAnthropicProvider(model string, maxTokens int64, opts ...AnthropicOption) (*AnthropicProvider, error) {
	apiKey := os.Getenv("ANTHROPIC_API_KEY")
	if apiKey == "" {
		return nil, fmt.Errorf("请设置 ANTHROPIC_API_KEY 环境变量")
	}
	baseURL := os.Getenv("ANTHROPIC_BASE_URL")
	if baseURL == "" {
		return nil, fmt.Errorf("请设置 ANTHROPIC_BASE_URL 环境变量")
	}
	if maxTokens <= 0 {
		maxTokens = 4096
	}
	p := &AnthropicProvider{
		client: anthropic.NewClient(
			option.WithAPIKey(apiKey),
			option.WithBaseURL(baseURL),
			option.WithMaxRetries(providerMaxRetries()),
			option.WithRequestTimeout(providerRequestTimeout()),
		),
		model:     model,
		maxTokens: maxTokens,
	}
	for _, opt := range opts {
		opt(p)
	}
	return p, nil
}

// Generate implements the blocking call of the LLMProvider interface.
// It converts types with the shared convertMessages / convertTools,
// calls the Messages API of the Anthropic SDK for the full response and extracts the actual token usage.
func (p *AnthropicProvider) Generate(ctx context.Context, msgs []schema.Message, availableTools []schema.ToolDefinition) (*schema.Message, *schema.Usage, error) {
	anthropicMsgs, systemPrompt, err := p.convertMessages(msgs)
	if err != nil {
		return nil, nil, err
	}
	anthropicTools, err := p.convertTools(availableTools)
	if err != nil {
		return nil, nil, err
	}

	params := anthropic.MessageNewParams{
		Model:     anthropic.Model(p.model),
		MaxTokens: p.maxTokens,
		Messages:  anthropicMsgs,
	}

	if systemPrompt != "" {
		params.System = []anthropic.TextBlockParam{
			{Text: systemPrompt},
		}
	}

	if len(anthropicTools) > 0 {
		params.Tools = anthropicTools
	}

	if p.thinkingBudget > 0 {
		params.Thinking = anthropic.ThinkingConfigParamOfEnabled(p.thinkingBudget)
	}

	resp, err := p.client.Messages.New(ctx, params)
	if err != nil {
		return nil, nil, fmt.Errorf("Anthropic 兼容 API 请求失败：%w", err)
	}

	usage := &schema.Usage{
		InputTokens:  int(resp.Usage.InputTokens),
		OutputTokens: int(resp.Usage.OutputTokens),
	}
	return p.extractMessage(resp.Content), usage, nil
}

// GenerateStream implements the streaming call of the LLMProvider interface.
// It iterates over the SDK stream in its own goroutine and sends text deltas as StreamChunkTextDelta;
// tool calls are collected by the accumulator and delivered with StreamChunkDone.
// The actual InputTokens are taken from the message_start event and sent with StreamChunkDone.
func (p *AnthropicProvider) GenerateStream(ctx context.Context, msgs []schema.Message, availableTools []schema.ToolDefinition) (<-chan schema.StreamChunk, error) {
	anthropicMsgs, systemPrompt, err := p.convertMessages(msgs)
	if err != nil {
		return nil, err
	}
	anthropicTools, err := p.convertTools(availableTools)
	if err != nil {
		return nil, err
	}

	params := anthropic.MessageNewParams{
		Model:     anthropic.Model(p.model),
		MaxTokens: p.maxTokens,
		Messages:  anthropicMsgs,
	}

	if systemPrompt != "" {
		params.System = []anthropic.TextBlockParam{
			{Text: systemPrompt},
		}
	}

	if len(anthropicTools) > 0 {
		params.Tools = anthropicTools
	}

	if p.thinkingBudget > 0 {
		params.Thinking = anthropic.ThinkingConfigParamOfEnabled(p.thinkingBudget)
	}

	stream := p.client.Messages.NewStreaming(ctx, params)

	ch := make(chan schema.StreamChunk)
	go func() {
		defer close(ch)

		var contentBuf strings.Builder
		toolAccs := newToolCallAccumulators()
		var actualUsage *schema.Usage

		for stream.Next() {
			event := stream.Current()

			switch event.Type {
			case "message_start":
				// message_start carries the actual InputTokens of this request (available as soon as the response starts).
				// OutputTokens is still 0 here: output tokens are only filled in by the message_delta event at the end of the stream.
				ms := event.AsMessageStart()
				actualUsage = applyStreamUsage(actualUsage, ms.Message.Usage.InputTokens, ms.Message.Usage.OutputTokens)

			case "message_delta":
				// message_delta reports the cumulative OutputTokens at the end of the stream (after all content deltas).
				// Without handling it, actualUsage.OutputTokens would always be 0 when streaming,
				// and the token usage shown in the desktop app would be wrong.
				md := event.AsMessageDelta()
				actualUsage = applyStreamUsage(actualUsage, md.Usage.InputTokens, md.Usage.OutputTokens)

			case "content_block_start":
				cb := event.AsContentBlockStart()
				switch cb.ContentBlock.Type {
				case "tool_use":
					toolAccs.start(int(cb.Index), cb.ContentBlock.ID, cb.ContentBlock.Name)
				case "thinking", "redacted_thinking":
					// Thinking content arrives in later thinking_delta events, so nothing needs initializing here.
				}

			case "content_block_delta":
				delta := event.AsContentBlockDelta()
				switch delta.Delta.Type {
				case "text_delta":
					td := delta.Delta.AsTextDelta()
					contentBuf.WriteString(td.Text)
					if !sendStreamChunk(ctx, ch, schema.StreamChunk{
						Type:  schema.StreamChunkTextDelta,
						Delta: td.Text,
					}) {
						return
					}
				case "thinking_delta":
					td := delta.Delta.AsThinkingDelta()
					if !sendStreamChunk(ctx, ch, schema.StreamChunk{
						Type:  schema.StreamChunkThinkingDelta,
						Delta: td.Thinking,
					}) {
						return
					}
				case "input_json_delta":
					ijd := delta.Delta.AsInputJSONDelta()
					toolAccs.appendArgs(int(delta.Index), ijd.PartialJSON)
				}
			}
		}

		if err := stream.Err(); err != nil {
			// Stream error: send directly on the channel instead of using sendStreamChunk, so the consumer is sure to get it.
			// The goroutine is at the end of the stream; if the context is canceled, the consumer has stopped reading and sending is pointless.
			// The select keeps the goroutine from blocking forever on the channel send under a canceled context.
			select {
			case <-ctx.Done():
			case ch <- schema.StreamChunk{
				Type:  schema.StreamChunkError,
				Error: fmt.Sprintf("Anthropic 流式错误: %v", err),
			}:
			}
			return
		}

		msg := &schema.Message{
			Role:      schema.RoleAssistant,
			Content:   contentBuf.String(),
			ToolCalls: toolAccs.finalize(),
		}

		// Done chunk: also uses select so that it does not block when the context is canceled.
		select {
		case <-ctx.Done():
		case ch <- schema.StreamChunk{
			Type:    schema.StreamChunkDone,
			Message: msg,
			Usage:   actualUsage,
		}:
		}
	}()

	return ch, nil
}

// convertMessages converts internal schema.Message values into Anthropic SDK message parameters.
// Generate and GenerateStream share this method.
//
// Conversion rules:
//   - schema.RoleSystem   → extracted into the separate systemPrompt return value (required by the Anthropic API)
//   - schema.RoleUser     → anthropic.NewUserMessage (with a ToolResultBlock or TextBlock)
//   - schema.RoleAssistant → anthropic.NewAssistantMessage (with TextBlock and ToolUseBlock)
//
// It returns (anthropicMsgs, systemPrompt, error); an empty systemPrompt means there is none.
func (p *AnthropicProvider) convertMessages(msgs []schema.Message) ([]anthropic.MessageParam, string, error) {
	var anthropicMsgs []anthropic.MessageParam
	var systemPrompt string

	for _, msg := range msgs {
		switch msg.Role {
		case schema.RoleSystem:
			systemPrompt = msg.Content
		case schema.RoleUser:
			if msg.ToolCallID != "" {
				// Pass the structured error flag through: is_error=true on a failed tool helps the model recover,
				// instead of hardcoding false and leaving it to guess from a text prefix.
				anthropicMsgs = append(anthropicMsgs, anthropic.NewUserMessage(
					anthropic.NewToolResultBlock(msg.ToolCallID, msg.Content, msg.IsError),
				))
			} else {
				anthropicMsgs = append(anthropicMsgs, anthropic.NewUserMessage(
					anthropic.NewTextBlock(msg.Content),
				))
			}
		case schema.RoleAssistant:
			var blocks []anthropic.ContentBlockParamUnion
			if msg.Content != "" {
				blocks = append(blocks, anthropic.NewTextBlock(msg.Content))
			}
			for _, tc := range msg.ToolCalls {
				var inputMap map[string]interface{}
				if err := json.Unmarshal(tc.Arguments, &inputMap); err != nil {
					return nil, "", fmt.Errorf("unmarshal tool call %q arguments: %w", tc.Name, err)
				}
				blocks = append(blocks, anthropic.ContentBlockParamUnion{
					OfToolUse: &anthropic.ToolUseBlockParam{
						ID:    tc.ID,
						Name:  tc.Name,
						Input: inputMap,
					},
				})
			}
			if len(blocks) > 0 {
				anthropicMsgs = append(anthropicMsgs, anthropic.NewAssistantMessage(blocks...))
			}
		}
	}

	return anthropicMsgs, systemPrompt, nil
}

// convertTools converts internal schema.ToolDefinition values into Anthropic SDK tool parameters.
// properties and required are extracted with extractSchemaFields.
// A nil result means no tools are available (used for the nil-tools case of Phase 1 Thinking).
func (p *AnthropicProvider) convertTools(availableTools []schema.ToolDefinition) ([]anthropic.ToolUnionParam, error) {
	if len(availableTools) == 0 {
		return nil, nil
	}

	var anthropicTools []anthropic.ToolUnionParam
	for _, toolDef := range availableTools {
		properties, required, err := extractSchemaFields(toolDef.InputSchema)
		if err != nil {
			return nil, fmt.Errorf("convert tool %q input schema: %w", toolDef.Name, err)
		}

		tp := anthropic.ToolParam{
			Name:        toolDef.Name,
			Description: anthropic.String(toolDef.Description),
			InputSchema: anthropic.ToolInputSchemaParam{
				Properties: properties,
				Required:   required,
			},
		}
		anthropicTools = append(anthropicTools, anthropic.ToolUnionParam{OfTool: &tp})
	}
	return anthropicTools, nil
}

// applyStreamUsage merges the token usage carried by one stream event into actualUsage and returns the result.
//
// It covers the two sources of usage in an Anthropic stream:
//   - message_start: carries InputTokens (OutputTokens is always 0 at this point)
//   - message_delta: reports cumulative OutputTokens at the end of the stream (InputTokens is 0)
//
// Merge rule: a field overwrites only when it is > 0 (so message_delta keeps the InputTokens
// recorded by message_start). A nil actualUsage is created, to be carried by StreamChunkDone.
// It is a separate pure function so that it can be unit tested without building SDK stream events.
func applyStreamUsage(actualUsage *schema.Usage, inputTokens, outputTokens int64) *schema.Usage {
	if actualUsage == nil {
		actualUsage = &schema.Usage{}
	}
	if inputTokens > 0 {
		actualUsage.InputTokens = int(inputTokens)
	}
	if outputTokens > 0 {
		actualUsage.OutputTokens = int(outputTokens)
	}
	return actualUsage
}

// extractMessage builds a schema.Message from the ContentBlockUnion slice of the Anthropic SDK.
// It walks all content blocks and merges the text of text blocks and the tool calls of tool_use blocks.
func (p *AnthropicProvider) extractMessage(content []anthropic.ContentBlockUnion) *schema.Message {
	resultMsg := &schema.Message{
		Role: schema.RoleAssistant,
	}

	for _, block := range content {
		switch block.Type {
		case "text":
			resultMsg.Content += block.Text
		case "tool_use":
			argsBytes, err := json.Marshal(block.Input)
			if err != nil {
				continue
			}
			resultMsg.ToolCalls = append(resultMsg.ToolCalls, schema.ToolCall{
				ID:        block.ID,
				Name:      block.Name,
				Arguments: argsBytes,
			})
		}
	}

	return resultMsg
}

// extractSchemaFields extracts properties and required from a JSON Schema map.
// It accepts required as either []string or []interface{};
// the latter is common when JSON is unmarshaled into interface{}.
func extractSchemaFields(input interface{}) (map[string]any, []string, error) {
	m, ok := input.(map[string]interface{})
	if !ok {
		return nil, nil, fmt.Errorf("input schema 期望 map[string]interface{}，实际类型 %T", input)
	}

	var properties map[string]any
	if p, ok := m["properties"].(map[string]interface{}); ok {
		properties = p
	}

	var required []string
	if r, ok := m["required"]; ok {
		switch v := r.(type) {
		case []string:
			required = v
		case []interface{}:
			for _, item := range v {
				s, ok := item.(string)
				if !ok {
					return nil, nil, fmt.Errorf("required 数组中包含非字符串元素：%T", item)
				}
				required = append(required, s)
			}
		}
	}

	return properties, required, nil
}
