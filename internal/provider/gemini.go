// Package provider — adapter for the native Google Gemini API.
// This file implements LLMProvider on the Gemini generateContent / streamGenerateContent REST API,
// including parallel function calls, thinking deltas and token usage.
package provider

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"os"
	"strings"
	"sync/atomic"

	"github.com/ZhangShenao/harness9/v2/internal/schema"
)

// DefaultGeminiBaseURL is the default root address of the Gemini API; SDK-style paths are appended to it
// /models/{model}:generateContent.
const DefaultGeminiBaseURL = "https://generativelanguage.googleapis.com/v1beta"

// DefaultGeminiModel is the default model ID, which supports tool calling, streaming and thinking.
const DefaultGeminiModel = "gemini-2.5-flash"

// geminiMaxPerPartToolCalls caps the parse loop for one part, so a malformed response cannot be parsed forever.
// Gemini gives every functionCall its own part, so this is only a defensive upper bound.
const geminiMaxPerPartToolCalls = 64

// GeminiProvider is the native Google Gemini implementation of LLMProvider.
//
// Differences from the OpenAI-compatible layer:
//   - Authentication uses the x-goog-api-key request header, not Authorization: Bearer;
//   - Messages are contents[], each content with a role (user / model) and parts[];
//   - The system prompt goes into a separate systemInstruction field;
//   - Tool results are sent back as functionResponse parts that must carry the function name (Gemini has no tool_call_id);
//   - Reasoning content is returned as parts with thought:true.
//
// It is configured with GEMINI_API_KEY and the optional GEMINI_BASE_URL, so one implementation serves the official endpoint or a proxy.
type GeminiProvider struct {
	// apiKey is the Gemini API key.
	apiKey string
	// baseURL is the API root address (without /models/...).
	baseURL string
	// model is the model identifier, e.g. "gemini-2.5-flash".
	model string
	// thinkingBudget is the token budget when thinking is on; 0 means that no thinkingConfig is sent.
	thinkingBudget int
	// includeThoughts, when true, asks Gemini to return thought parts in the response.
	includeThoughts bool
	// client is the connection-reusing HTTP client; its timeout is set by providerRequestTimeout.
	client *http.Client
	// callSeq gives synthesized tool call IDs a suffix that is unique within the process (Gemini returns no call IDs).
	callSeq atomic.Uint64
}

// GeminiOption is the functional option type of GeminiProvider.
type GeminiOption func(*GeminiProvider)

// WithGeminiThinking turns on thinking and sets the reasoning token budget (budget 0 uses the model's default).
// It also turns on includeThoughts, so that streamed responses deliver StreamChunkThinkingDelta.
func WithGeminiThinking(budget int) GeminiOption {
	return func(p *GeminiProvider) {
		if budget < 0 {
			budget = 0
		}
		p.thinkingBudget = budget
		p.includeThoughts = true
	}
}

// NewGeminiProvider creates a GeminiProvider.
// It reads the key from GEMINI_API_KEY (required) and uses DefaultGeminiBaseURL when GEMINI_BASE_URL is not set.
// An empty model name falls back to DefaultGeminiModel.
func NewGeminiProvider(model string, opts ...GeminiOption) (*GeminiProvider, error) {
	apiKey := strings.TrimSpace(os.Getenv("GEMINI_API_KEY"))
	if apiKey == "" {
		return nil, fmt.Errorf("请设置 GEMINI_API_KEY 环境变量")
	}
	baseURL := strings.TrimSpace(os.Getenv("GEMINI_BASE_URL"))
	if baseURL == "" {
		baseURL = DefaultGeminiBaseURL
	}
	if strings.TrimSpace(model) == "" {
		model = DefaultGeminiModel
	}
	p := &GeminiProvider{
		apiKey:  apiKey,
		baseURL: strings.TrimRight(baseURL, "/"),
		model:   model,
		client:  &http.Client{Timeout: providerRequestTimeout()},
	}
	for _, opt := range opts {
		opt(p)
	}
	return p, nil
}

// geminiPart is one piece of a content: text, reasoning text, a function call or a function result.
type geminiPart struct {
	Text             string                  `json:"text,omitempty"`
	Thought          bool                    `json:"thought,omitempty"`
	FunctionCall     *geminiFunctionCall     `json:"functionCall,omitempty"`
	FunctionResponse *geminiFunctionResponse `json:"functionResponse,omitempty"`
}

// geminiFunctionCall is a tool call made by the model; Gemini gives no call ID, so the adapter synthesizes one.
type geminiFunctionCall struct {
	Name string         `json:"name"`
	Args map[string]any `json:"args,omitempty"`
}

// geminiFunctionResponse is the result of running a tool; Name must match the name in the original functionCall.
type geminiFunctionResponse struct {
	Name     string         `json:"name"`
	Response map[string]any `json:"response"`
}

// geminiContent is one conversation message: role is user or model.
type geminiContent struct {
	Role  string       `json:"role,omitempty"`
	Parts []geminiPart `json:"parts"`
}

// geminiFunctionDeclaration describes one available tool.
type geminiFunctionDeclaration struct {
	Name        string `json:"name"`
	Description string `json:"description,omitempty"`
	Parameters  any    `json:"parameters,omitempty"`
}

// geminiTool is the container of tool declarations (Gemini accepts several groups at once).
type geminiTool struct {
	FunctionDeclarations []geminiFunctionDeclaration `json:"functionDeclarations"`
}

// geminiThinkingConfig controls thinking.
type geminiThinkingConfig struct {
	IncludeThoughts bool `json:"includeThoughts,omitempty"`
	ThinkingBudget  int  `json:"thinkingBudget,omitempty"`
}

// geminiGenerationConfig holds the generation parameters.
type geminiGenerationConfig struct {
	ThinkingConfig *geminiThinkingConfig `json:"thinkingConfig,omitempty"`
}

// geminiRequest is the request body of generateContent / streamGenerateContent.
type geminiRequest struct {
	Contents          []geminiContent         `json:"contents"`
	SystemInstruction *geminiContent          `json:"systemInstruction,omitempty"`
	Tools             []geminiTool            `json:"tools,omitempty"`
	GenerationConfig  *geminiGenerationConfig `json:"generationConfig,omitempty"`
}

// geminiUsageMetadata is the token usage; thoughts are counted separately but are part of the output.
type geminiUsageMetadata struct {
	PromptTokenCount     int `json:"promptTokenCount"`
	CandidatesTokenCount int `json:"candidatesTokenCount"`
	ThoughtsTokenCount   int `json:"thoughtsTokenCount"`
	TotalTokenCount      int `json:"totalTokenCount"`
}

// schemaUsage converts Gemini usage into the internal structure: reasoning tokens count as output.
func (u *geminiUsageMetadata) schemaUsage() *schema.Usage {
	if u == nil {
		return nil
	}
	return &schema.Usage{
		InputTokens:  u.PromptTokenCount,
		OutputTokens: u.CandidatesTokenCount + u.ThoughtsTokenCount,
	}
}

// geminiResponse is the parsed form of one response (blocking, or one stream chunk).
type geminiResponse struct {
	Candidates []struct {
		Content      geminiContent `json:"content"`
		FinishReason string        `json:"finishReason"`
	} `json:"candidates"`
	UsageMetadata *geminiUsageMetadata `json:"usageMetadata"`
	Error         *struct {
		Code    int    `json:"code"`
		Message string `json:"message"`
		Status  string `json:"status"`
	} `json:"error"`
}

// Generate implements the blocking call of LLMProvider.
func (p *GeminiProvider) Generate(ctx context.Context, msgs []schema.Message, availableTools []schema.ToolDefinition) (*schema.Message, *schema.Usage, error) {
	reqBody, err := p.buildRequest(msgs, availableTools)
	if err != nil {
		return nil, nil, err
	}

	resp, err := p.doRequest(ctx, "generateContent", reqBody)
	if err != nil {
		return nil, nil, err
	}
	defer resp.Body.Close()

	var parsed geminiResponse
	if err := json.NewDecoder(resp.Body).Decode(&parsed); err != nil {
		return nil, nil, fmt.Errorf("解析 Gemini 响应失败：%w", err)
	}
	if parsed.Error != nil {
		return nil, nil, fmt.Errorf("Gemini API 错误 %d %s：%s", parsed.Error.Code, parsed.Error.Status, parsed.Error.Message)
	}
	if len(parsed.Candidates) == 0 {
		return nil, nil, fmt.Errorf("Gemini API 返回了空的 candidates")
	}

	return p.extractMessage(parsed.Candidates[0].Content.Parts), parsed.UsageMetadata.schemaUsage(), nil
}

// GenerateStream implements the streaming call of LLMProvider (SSE, alt=sse).
// Text and reasoning deltas are sent immediately; tool calls are delivered with StreamChunkDone after the stream ends.
func (p *GeminiProvider) GenerateStream(ctx context.Context, msgs []schema.Message, availableTools []schema.ToolDefinition) (<-chan schema.StreamChunk, error) {
	reqBody, err := p.buildRequest(msgs, availableTools)
	if err != nil {
		return nil, err
	}

	resp, err := p.doRequest(ctx, "streamGenerateContent?alt=sse", reqBody)
	if err != nil {
		return nil, err
	}

	ch := make(chan schema.StreamChunk)
	go func() {
		defer close(ch)
		defer resp.Body.Close()

		var contentBuf strings.Builder
		var toolCalls []schema.ToolCall
		var usage *schema.Usage

		scanner := bufio.NewScanner(resp.Body)
		// One SSE line can carry long JSON (with complete function arguments), so the buffer limit is raised.
		scanner.Buffer(make([]byte, 0, 64*1024), 4*1024*1024)

		for scanner.Scan() {
			line := strings.TrimSpace(scanner.Text())
			if !strings.HasPrefix(line, "data:") {
				continue
			}
			payload := strings.TrimSpace(strings.TrimPrefix(line, "data:"))
			if payload == "" || payload == "[DONE]" {
				continue
			}

			var event geminiResponse
			if err := json.Unmarshal([]byte(payload), &event); err != nil {
				select {
				case <-ctx.Done():
				case ch <- schema.StreamChunk{Type: schema.StreamChunkError, Error: fmt.Sprintf("解析 Gemini 流式事件失败：%v", err)}:
				}
				return
			}
			if event.UsageMetadata != nil {
				usage = event.UsageMetadata.schemaUsage()
			}
			if len(event.Candidates) == 0 {
				continue
			}

			for _, part := range event.Candidates[0].Content.Parts {
				switch {
				case part.FunctionCall != nil:
					toolCalls = append(toolCalls, p.newToolCall(part.FunctionCall))
				case part.Text == "":
					// An empty part has nothing to send.
				case part.Thought:
					if !sendStreamChunk(ctx, ch, schema.StreamChunk{Type: schema.StreamChunkThinkingDelta, Delta: part.Text}) {
						return
					}
				default:
					contentBuf.WriteString(part.Text)
					if !sendStreamChunk(ctx, ch, schema.StreamChunk{Type: schema.StreamChunkTextDelta, Delta: part.Text}) {
						return
					}
				}
			}
		}

		if err := scanner.Err(); err != nil {
			select {
			case <-ctx.Done():
			case ch <- schema.StreamChunk{Type: schema.StreamChunkError, Error: fmt.Sprintf("Gemini 流式错误: %v", err)}:
			}
			return
		}

		msg := &schema.Message{
			Role:      schema.RoleAssistant,
			Content:   contentBuf.String(),
			ToolCalls: toolCalls,
		}
		select {
		case <-ctx.Done():
		case ch <- schema.StreamChunk{Type: schema.StreamChunkDone, Message: msg, Usage: usage}:
		}
	}()

	return ch, nil
}

// buildRequest turns internal messages and tool definitions into a Gemini request body.
func (p *GeminiProvider) buildRequest(msgs []schema.Message, availableTools []schema.ToolDefinition) (*geminiRequest, error) {
	contents, systemPrompt, err := p.convertMessages(msgs)
	if err != nil {
		return nil, err
	}
	reqBody := &geminiRequest{Contents: contents}
	if systemPrompt != "" {
		reqBody.SystemInstruction = &geminiContent{Parts: []geminiPart{{Text: systemPrompt}}}
	}
	if tools := p.convertTools(availableTools); len(tools) > 0 {
		reqBody.Tools = tools
	}
	if p.includeThoughts {
		reqBody.GenerationConfig = &geminiGenerationConfig{
			ThinkingConfig: &geminiThinkingConfig{
				IncludeThoughts: true,
				ThinkingBudget:  p.thinkingBudget,
			},
		}
	}
	return reqBody, nil
}

// doRequest sends the POST request, checks the status code and returns the raw response for the caller to parse.
func (p *GeminiProvider) doRequest(ctx context.Context, action string, reqBody *geminiRequest) (*http.Response, error) {
	raw, err := json.Marshal(reqBody)
	if err != nil {
		return nil, fmt.Errorf("序列化 Gemini 请求失败：%w", err)
	}

	url := fmt.Sprintf("%s/models/%s:%s", p.baseURL, p.model, action)
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, url, bytes.NewReader(raw))
	if err != nil {
		return nil, fmt.Errorf("构造 Gemini 请求失败：%w", err)
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("x-goog-api-key", p.apiKey)

	resp, err := p.client.Do(req)
	if err != nil {
		return nil, fmt.Errorf("Gemini API 请求失败：%w", err)
	}
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		defer resp.Body.Close()
		body, _ := io.ReadAll(io.LimitReader(resp.Body, 8*1024))
		return nil, fmt.Errorf("Gemini API 请求失败（HTTP %d）：%s", resp.StatusCode, strings.TrimSpace(string(body)))
	}
	return resp, nil
}

// convertMessages converts internal messages into Gemini contents and extracts the system prompt.
//
// Conversion rules:
//   - RoleSystem   → systemInstruction (several system messages are joined with a blank line)
//   - RoleUser     → role=user; with a ToolCallID it becomes a functionResponse part
//   - RoleAssistant → role=model; a text part plus one functionCall part per tool call
//
// It also records the mapping from tool call ID to function name: a Gemini functionResponse knows only function names,
// while internal tool result messages carry only the ToolCallID.
func (p *GeminiProvider) convertMessages(msgs []schema.Message) ([]geminiContent, string, error) {
	var contents []geminiContent
	var systemParts []string
	toolNames := make(map[string]string)

	for _, msg := range msgs {
		switch msg.Role {
		case schema.RoleSystem:
			if strings.TrimSpace(msg.Content) != "" {
				systemParts = append(systemParts, msg.Content)
			}

		case schema.RoleUser:
			if msg.ToolCallID != "" {
				name := toolNames[msg.ToolCallID]
				if name == "" {
					// When the history has no matching assistant tool call, fall back to the ID so that the request stays valid.
					name = msg.ToolCallID
				}
				result := map[string]any{"output": msg.Content}
				if msg.IsError {
					result = map[string]any{"error": msg.Content}
				}
				part := geminiPart{
					FunctionResponse: &geminiFunctionResponse{Name: name, Response: result},
				}
				// Results of parallel tool calls must be merged into the same user turn,
				// otherwise Gemini treats them as several turns and the parallel meaning is lost.
				if n := len(contents); n > 0 && contents[n-1].Role == "user" && onlyFunctionResponses(contents[n-1].Parts) {
					contents[n-1].Parts = append(contents[n-1].Parts, part)
				} else {
					contents = append(contents, geminiContent{Role: "user", Parts: []geminiPart{part}})
				}
			} else if msg.Content != "" {
				contents = append(contents, geminiContent{
					Role:  "user",
					Parts: []geminiPart{{Text: msg.Content}},
				})
			}

		case schema.RoleAssistant:
			var parts []geminiPart
			if msg.Content != "" {
				parts = append(parts, geminiPart{Text: msg.Content})
			}
			for _, tc := range msg.ToolCalls {
				toolNames[tc.ID] = tc.Name
				args := map[string]any{}
				if len(tc.Arguments) > 0 {
					if err := json.Unmarshal(tc.Arguments, &args); err != nil {
						return nil, "", fmt.Errorf("unmarshal tool call %q arguments: %w", tc.Name, err)
					}
				}
				parts = append(parts, geminiPart{
					FunctionCall: &geminiFunctionCall{Name: tc.Name, Args: args},
				})
			}
			if len(parts) > 0 {
				contents = append(contents, geminiContent{Role: "model", Parts: parts})
			}
		}
	}

	return contents, strings.Join(systemParts, "\n\n"), nil
}

// onlyFunctionResponses reports whether all parts are function results, to decide if they can join the same user turn.
func onlyFunctionResponses(parts []geminiPart) bool {
	if len(parts) == 0 {
		return false
	}
	for _, part := range parts {
		if part.FunctionResponse == nil {
			return false
		}
	}
	return true
}

// convertTools converts internal tool definitions into Gemini functionDeclarations.
// InputSchema already has the shape of JSON Schema, so it is sent as parameters unchanged.
func (p *GeminiProvider) convertTools(availableTools []schema.ToolDefinition) []geminiTool {
	if len(availableTools) == 0 {
		return nil
	}
	decls := make([]geminiFunctionDeclaration, 0, len(availableTools))
	for _, toolDef := range availableTools {
		decls = append(decls, geminiFunctionDeclaration{
			Name:        toolDef.Name,
			Description: toolDef.Description,
			Parameters:  toolDef.InputSchema,
		})
	}
	return []geminiTool{{FunctionDeclarations: decls}}
}

// newToolCall converts a Gemini functionCall into an internal ToolCall and synthesizes a unique ID.
func (p *GeminiProvider) newToolCall(fc *geminiFunctionCall) schema.ToolCall {
	args, err := json.Marshal(fc.Args)
	if err != nil {
		args = []byte("{}")
	}
	return schema.ToolCall{
		ID:        fmt.Sprintf("gemini-call-%d", p.callSeq.Add(1)),
		Name:      fc.Name,
		Arguments: args,
	}
}

// extractMessage builds the Message of a blocking response from parts: it merges the body text and the tool calls,
// and leaves reasoning parts (thought:true) out of Content, like the non-streaming behavior of OpenAI and Anthropic.
func (p *GeminiProvider) extractMessage(parts []geminiPart) *schema.Message {
	msg := &schema.Message{Role: schema.RoleAssistant}
	for i, part := range parts {
		if i >= geminiMaxPerPartToolCalls {
			break
		}
		switch {
		case part.FunctionCall != nil:
			msg.ToolCalls = append(msg.ToolCalls, p.newToolCall(part.FunctionCall))
		case part.Thought:
			// Non-streaming mode does not expose reasoning content (Message has no thinking field).
		default:
			msg.Content += part.Text
		}
	}
	return msg
}
