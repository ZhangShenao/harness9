// Package provider — adapter for OpenAI-compatible APIs.
// This file implements LLMProvider on the OpenAI Chat Completion API, for OpenAI, Azure, OpenRouter and other compatible endpoints.
package provider

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"strconv"
	"strings"
	"time"

	"github.com/tidwall/gjson"

	"github.com/ZhangShenao/harness9/v2/internal/schema"
	"github.com/openai/openai-go/v3"
	"github.com/openai/openai-go/v3/option"
	"github.com/openai/openai-go/v3/shared"
)

// providerEnvInt reads an integer environment variable and returns def when it is unset or invalid.
func providerEnvInt(key string, def int) int {
	if v := os.Getenv(key); v != "" {
		if n, err := strconv.Atoi(v); err == nil && n >= 0 {
			return n
		}
	}
	return def
}

// providerRequestTimeout returns the timeout of a single LLM request (600s by default).
// It stops a request where the connection is up but the server hangs and no more bytes arrive from using up the whole instance budget.
// The value should be well below the instance timeout and still long enough for one full generation. env: LLM_REQUEST_TIMEOUT_SECS.
func providerRequestTimeout() time.Duration {
	return time.Duration(providerEnvInt("LLM_REQUEST_TIMEOUT_SECS", 600)) * time.Second
}

// providerMaxRetries returns the number of retries built into the SDK (5 by default, above the SDK default of 2).
// This covers the 429 rate limits common in batch evaluation; the SDK honors Retry-After. env: LLM_MAX_RETRIES.
// Note: SDK retries only cover errors before the first byte; a stream that breaks midway is handled by WithGenerateRetry in the engine.
func providerMaxRetries() int {
	return providerEnvInt("LLM_MAX_RETRIES", 5)
}

// OpenAIProvider is the OpenAI-compatible implementation of LLMProvider. It works with any backend that follows the
// OpenAI Chat Completion API (OpenAI itself, Azure OpenAI, OpenRouter and other compatible endpoints).
//
// Authentication and endpoint come from the OPENAI_API_KEY and OPENAI_BASE_URL environment variables,
// so one implementation can be pointed at different OpenAI-compatible services.
//
// Both methods share one message conversion layer: Generate and GenerateStream use the same convertMessages /
// convertTools logic and differ only in how they call the underlying SDK:
//   - Generate uses client.New() (blocking)
//   - GenerateStream uses client.NewStreaming() (streaming)
type OpenAIProvider struct {
	// client is the OpenAI SDK client, which handles HTTP, authentication and retries.
	client openai.ChatCompletionService
	// model is the model identifier, e.g. "gpt-4o" or "openai/gpt-5.4-mini", passed to the Chat Completion API as is.
	model string
	// includeReasoning, when true, adds include_reasoning=true to the request body,
	// so that proxies such as OpenRouter expose reasoning content in the delta.reasoning field.
	includeReasoning bool
}

// OpenAIOption is the functional option type of OpenAIProvider.
type OpenAIOption func(*OpenAIProvider)

// WithIncludeReasoning adds include_reasoning=true to every request,
// so that OpenRouter returns reasoning content in the delta.reasoning field of streamed responses.
// Backends that do not support the parameter ignore it.
func WithIncludeReasoning() OpenAIOption {
	return func(p *OpenAIProvider) {
		p.includeReasoning = true
	}
}

// baseURLEnablesReasoning reports whether the base URL is an OpenAI-compatible gateway that exposes reasoning
// content only with include_reasoning=true (OpenRouter, Requesty).
func baseURLEnablesReasoning(baseURL string) bool {
	return strings.Contains(baseURL, "openrouter") || strings.Contains(baseURL, "requesty")
}

// NewOpenAIProvider creates and returns an OpenAIProvider.
// It reads OPENAI_API_KEY and OPENAI_BASE_URL from the environment for authentication.
// includeReasoning is turned on automatically when OPENAI_BASE_URL contains "openrouter",
// so that OpenRouter exposes reasoning content in streamed responses (the delta.reasoning field).
func NewOpenAIProvider(model string, opts ...OpenAIOption) (*OpenAIProvider, error) {
	apiKey := os.Getenv("OPENAI_API_KEY")
	if apiKey == "" {
		return nil, fmt.Errorf("请设置 OPENAI_API_KEY 环境变量")
	}
	baseURL := os.Getenv("OPENAI_BASE_URL")
	if baseURL == "" {
		return nil, fmt.Errorf("请设置 OPENAI_BASE_URL 环境变量")
	}
	return newOpenAICompatProvider(apiKey, baseURL, model, opts...)
}

// newOpenAICompatProvider keeps the default options that existing endpoints inherit from the OpenAI SDK.
func newOpenAICompatProvider(apiKey, baseURL, model string, opts ...OpenAIOption) (*OpenAIProvider, error) {
	return newChatProvider(apiKey, baseURL, model, openai.DefaultClientOptions(), opts...)
}

// newChatProvider shares authentication, endpoint, timeout and retry setup. Building the Chat service directly makes inheriting OPENAI_* an explicit choice.
func newChatProvider(apiKey, baseURL, model string, defaults []option.RequestOption, opts ...OpenAIOption) (*OpenAIProvider, error) {
	settings := append(defaults,
		option.WithAPIKey(apiKey),
		option.WithBaseURL(baseURL),
		option.WithMaxRetries(providerMaxRetries()),
		option.WithRequestTimeout(providerRequestTimeout()),
	)
	p := &OpenAIProvider{
		client: openai.NewChatCompletionService(settings...),
		model:  model,
		// OpenRouter and Requesty return reasoning content in delta.reasoning only with include_reasoning=true.
		// Both are OpenAI-compatible gateways using the same reasoning field; other backends ignore the parameter.
		includeReasoning: baseURLEnablesReasoning(baseURL),
	}
	for _, opt := range opts {
		opt(p)
	}
	return p, nil
}

// Generate implements the blocking call of the LLMProvider interface.
// It converts types with the shared convertMessages / convertTools,
// calls the Chat Completions API of the OpenAI SDK for the full response and extracts the actual token usage.
func (p *OpenAIProvider) Generate(ctx context.Context, msgs []schema.Message, availableTools []schema.ToolDefinition) (*schema.Message, *schema.Usage, error) {
	openaiMsgs := p.convertMessages(msgs)
	openaiTools, err := p.convertTools(availableTools)
	if err != nil {
		return nil, nil, err
	}

	reqParams := openai.ChatCompletionNewParams{
		Model:    p.model,
		Messages: openaiMsgs,
	}
	if len(openaiTools) > 0 {
		reqParams.Tools = openaiTools
	}

	var reqOpts []option.RequestOption
	if p.includeReasoning {
		reqOpts = append(reqOpts, option.WithJSONSet("include_reasoning", true))
	}

	resp, err := p.client.New(ctx, reqParams, reqOpts...)
	if err != nil {
		return nil, nil, fmt.Errorf("OpenAI 兼容 API 请求失败：%w", err)
	}
	if len(resp.Choices) == 0 {
		return nil, nil, fmt.Errorf("OpenAI 兼容 API 返回了空的 Choices")
	}

	usage := &schema.Usage{
		InputTokens:  int(resp.Usage.PromptTokens),
		OutputTokens: int(resp.Usage.CompletionTokens),
	}
	return p.extractMessage(resp.Choices[0].Message), usage, nil
}

// GenerateStream implements the streaming call of the LLMProvider interface.
// It iterates over the SDK stream in its own goroutine and sends text deltas as StreamChunkTextDelta;
// tool calls are collected by the accumulator and delivered with StreamChunkDone.
// It asks for the actual token usage with StreamOptions.IncludeUsage, reads it from the last chunk and sends it with Done.
func (p *OpenAIProvider) GenerateStream(ctx context.Context, msgs []schema.Message, availableTools []schema.ToolDefinition) (<-chan schema.StreamChunk, error) {
	openaiMsgs := p.convertMessages(msgs)
	openaiTools, err := p.convertTools(availableTools)
	if err != nil {
		return nil, err
	}

	reqParams := openai.ChatCompletionNewParams{
		Model:    p.model,
		Messages: openaiMsgs,
		// IncludeUsage makes OpenAI fill the Usage field in a final chunk with empty Choices.
		StreamOptions: openai.ChatCompletionStreamOptionsParam{
			IncludeUsage: openai.Bool(true),
		},
	}
	if len(openaiTools) > 0 {
		reqParams.Tools = openaiTools
	}

	var streamOpts []option.RequestOption
	if p.includeReasoning {
		streamOpts = append(streamOpts, option.WithJSONSet("include_reasoning", true))
	}

	stream := p.client.NewStreaming(ctx, reqParams, streamOpts...)

	ch := make(chan schema.StreamChunk)
	go func() {
		defer close(ch)

		var contentBuf strings.Builder
		toolAccs := newToolCallAccumulators()
		var actualUsage *schema.Usage

		for stream.Next() {
			chunk := stream.Current()

			// Final usage chunk: Choices is empty but Usage is filled in (when IncludeUsage=true).
			if chunk.Usage.PromptTokens > 0 {
				actualUsage = &schema.Usage{
					InputTokens:  int(chunk.Usage.PromptTokens),
					OutputTokens: int(chunk.Usage.CompletionTokens),
				}
			}

			if len(chunk.Choices) == 0 {
				continue
			}

			// Extract reasoning_content (models such as DeepSeek-R1 expose reasoning through this field).
			if rc := extractReasoningContent(chunk.RawJSON()); rc != "" {
				if !sendStreamChunk(ctx, ch, schema.StreamChunk{
					Type:  schema.StreamChunkThinkingDelta,
					Delta: rc,
				}) {
					return
				}
			}

			delta := chunk.Choices[0].Delta

			if delta.Content != "" {
				contentBuf.WriteString(delta.Content)
				if !sendStreamChunk(ctx, ch, schema.StreamChunk{
					Type:  schema.StreamChunkTextDelta,
					Delta: delta.Content,
				}) {
					return
				}
			}

			for _, tc := range delta.ToolCalls {
				idx := int(tc.Index)
				if tc.ID != "" {
					toolAccs.start(idx, tc.ID, tc.Function.Name)
				}
				if tc.Function.Arguments != "" {
					toolAccs.appendArgs(idx, tc.Function.Arguments)
				}
			}
		}

		if err := stream.Err(); err != nil {
			// Stream error: select keeps the goroutine from blocking forever on the channel send after the context is canceled.
			select {
			case <-ctx.Done():
			case ch <- schema.StreamChunk{
				Type:  schema.StreamChunkError,
				Error: fmt.Sprintf("OpenAI 流式错误: %v", err),
			}:
			}
			return
		}

		msg := &schema.Message{
			Role:      schema.RoleAssistant,
			Content:   contentBuf.String(),
			ToolCalls: toolAccs.finalize(),
		}

		// Done chunk: uses select so that it does not block when the context is canceled.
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

// convertMessages converts internal schema.Message values into OpenAI SDK message parameters.
// Generate and GenerateStream share this method, which avoids duplicating the conversion.
//
// Conversion rules:
//   - schema.RoleSystem   → openai.SystemMessage
//   - schema.RoleUser     → openai.UserMessage, or openai.ToolMessage (when it has a ToolCallID)
//   - schema.RoleAssistant → openai.ChatCompletionAssistantMessageParam (with ToolCalls)
func (p *OpenAIProvider) convertMessages(msgs []schema.Message) []openai.ChatCompletionMessageParamUnion {
	var result []openai.ChatCompletionMessageParamUnion

	for _, msg := range msgs {
		switch msg.Role {
		case schema.RoleSystem:
			result = append(result, openai.SystemMessage(msg.Content))

		case schema.RoleUser:
			if msg.ToolCallID != "" {
				result = append(result, openai.ToolMessage(msg.Content, msg.ToolCallID))
			} else {
				result = append(result, openai.UserMessage(msg.Content))
			}
		case schema.RoleAssistant:
			astParam := openai.ChatCompletionAssistantMessageParam{}

			if msg.Content != "" {
				astParam.Content = openai.ChatCompletionAssistantMessageParamContentUnion{
					OfString: openai.String(msg.Content),
				}
			}

			if len(msg.ToolCalls) > 0 {
				var toolCalls []openai.ChatCompletionMessageToolCallUnionParam
				for _, tc := range msg.ToolCalls {
					toolCalls = append(toolCalls, openai.ChatCompletionMessageToolCallUnionParam{
						OfFunction: &openai.ChatCompletionMessageFunctionToolCallParam{
							ID:   tc.ID,
							Type: "function",
							Function: openai.ChatCompletionMessageFunctionToolCallFunctionParam{
								Name:      tc.Name,
								Arguments: string(tc.Arguments),
							},
						},
					})
				}
				astParam.ToolCalls = toolCalls
			}

			result = append(result, openai.ChatCompletionMessageParamUnion{
				OfAssistant: &astParam,
			})
		}
	}

	return result
}

// convertTools converts internal schema.ToolDefinition values into OpenAI SDK tool parameters.
// A nil result means no tools are available (used for the nil-tools case of Phase 1 Thinking).
func (p *OpenAIProvider) convertTools(availableTools []schema.ToolDefinition) ([]openai.ChatCompletionToolUnionParam, error) {
	if len(availableTools) == 0 {
		return nil, nil
	}

	var openaiTools []openai.ChatCompletionToolUnionParam
	for _, toolDef := range availableTools {
		params, err := convertToFunctionParameters(toolDef.InputSchema)
		if err != nil {
			return nil, fmt.Errorf("convert tool %q input schema: %w", toolDef.Name, err)
		}

		openaiTools = append(openaiTools, openai.ChatCompletionFunctionTool(
			shared.FunctionDefinitionParam{
				Name:        toolDef.Name,
				Description: openai.String(toolDef.Description),
				Parameters:  params,
			},
		))
	}
	return openaiTools, nil
}

// extractMessage builds a schema.Message from the ChatCompletionMessage of the OpenAI SDK.
// It filters out ToolCalls that are not of type function and converts the rest to schema.ToolCall.
func (p *OpenAIProvider) extractMessage(choice openai.ChatCompletionMessage) *schema.Message {
	resultMsg := &schema.Message{
		Role:    schema.RoleAssistant,
		Content: choice.Content,
	}

	for _, tc := range choice.ToolCalls {
		if tc.Type == "function" {
			resultMsg.ToolCalls = append(resultMsg.ToolCalls, schema.ToolCall{
				ID:        tc.ID,
				Name:      tc.Function.Name,
				Arguments: []byte(tc.Function.Arguments),
			})
		}
	}

	return resultMsg
}

// convertToFunctionParameters converts a JSON Schema interface{} into the FunctionParameters type of the OpenAI SDK.
// Fast path: if input already is a map[string]interface{}, a type assertion is enough (no allocation).
// Fallback: Marshal and then Unmarshal, for other schema types that serialize to JSON.
func convertToFunctionParameters(input interface{}) (shared.FunctionParameters, error) {
	if m, ok := input.(map[string]interface{}); ok {
		return shared.FunctionParameters(m), nil
	}
	b, err := json.Marshal(input)
	if err != nil {
		return nil, fmt.Errorf("marshal input schema: %w", err)
	}
	var params shared.FunctionParameters
	if err := json.Unmarshal(b, &params); err != nil {
		return nil, fmt.Errorf("unmarshal input schema: %w", err)
	}
	return params, nil
}

// extractReasoningContent extracts reasoning content from the raw JSON of an OpenAI-compatible stream chunk.
//
// Both field formats are supported:
//   - choices.0.delta.reasoning_content — the native DeepSeek-R1 format
//   - choices.0.delta.reasoning         — the format of OpenRouter proxying models such as OpenAI gpt-5.x
//
// A standard OpenAI response (without reasoning) returns an empty string.
func extractReasoningContent(rawJSON string) string {
	if rc := gjson.Get(rawJSON, "choices.0.delta.reasoning_content").String(); rc != "" {
		return rc
	}
	return gjson.Get(rawJSON, "choices.0.delta.reasoning").String()
}
