// Package provider — Google Gemini 原生 API 适配器。
// 本文件实现基于 Gemini generateContent / streamGenerateContent REST API 的 LLMProvider，
// 覆盖并行函数调用、thinking 推理增量与 token 用量提取。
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

// DefaultGeminiBaseURL 是 Gemini API 的默认根地址，SDK 风格路径在其后拼接
// /models/{model}:generateContent。
const DefaultGeminiBaseURL = "https://generativelanguage.googleapis.com/v1beta"

// DefaultGeminiModel 是支持工具调用、流式与 thinking 的默认模型 ID。
const DefaultGeminiModel = "gemini-2.5-flash"

// geminiMaxPerPartToolCalls 限制单个 part 的解析循环上限，避免畸形响应无限解析。
// Gemini 每个 functionCall 独占一个 part，这里只作为防御性上界。
const geminiMaxPerPartToolCalls = 64

// GeminiProvider 是 LLMProvider 的 Google Gemini 原生实现。
//
// 与 OpenAI 兼容层的差异：
//   - 认证使用 x-goog-api-key 请求头，而非 Authorization: Bearer；
//   - 消息统一为 contents[]，每条 content 带 role（user / model）与 parts[]；
//   - 系统提示词走独立的 systemInstruction 字段；
//   - 工具结果以 functionResponse part 回传，并要求携带函数名（Gemini 没有 tool_call_id）；
//   - 推理内容以 thought:true 的 part 返回。
//
// 通过 GEMINI_API_KEY 与可选的 GEMINI_BASE_URL 配置，因此同一实现可对接官方端点或代理。
type GeminiProvider struct {
	// apiKey Gemini API Key。
	apiKey string
	// baseURL API 根地址（不含 /models/...）。
	baseURL string
	// model 模型标识符，如 "gemini-2.5-flash"。
	model string
	// thinkingBudget 启用 thinking 时的 token 预算；0 表示不发送 thinkingConfig。
	thinkingBudget int
	// includeThoughts 为 true 时请求 Gemini 在响应中返回 thought part。
	includeThoughts bool
	// client 复用连接的 HTTP 客户端，超时由 providerRequestTimeout 控制。
	client *http.Client
	// callSeq 为合成的工具调用 ID 提供进程内唯一后缀（Gemini 不返回调用 ID）。
	callSeq atomic.Uint64
}

// GeminiOption 是 GeminiProvider 的功能选项类型。
type GeminiOption func(*GeminiProvider)

// WithGeminiThinking 启用 thinking 并设置推理 token 预算（budget 为 0 时使用模型默认预算）。
// 同时打开 includeThoughts，使流式响应能收到 StreamChunkThinkingDelta。
func WithGeminiThinking(budget int) GeminiOption {
	return func(p *GeminiProvider) {
		if budget < 0 {
			budget = 0
		}
		p.thinkingBudget = budget
		p.includeThoughts = true
	}
}

// NewGeminiProvider 创建 GeminiProvider。
// 从 GEMINI_API_KEY 读取密钥（必填），GEMINI_BASE_URL 缺省时使用 DefaultGeminiBaseURL。
// 空模型名回退到 DefaultGeminiModel。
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

// geminiPart 是 content 中的单个片段：文本、推理文本、函数调用或函数结果。
type geminiPart struct {
	Text             string                  `json:"text,omitempty"`
	Thought          bool                    `json:"thought,omitempty"`
	FunctionCall     *geminiFunctionCall     `json:"functionCall,omitempty"`
	FunctionResponse *geminiFunctionResponse `json:"functionResponse,omitempty"`
}

// geminiFunctionCall 是模型发起的工具调用；Gemini 不提供调用 ID，由适配器合成。
type geminiFunctionCall struct {
	Name string         `json:"name"`
	Args map[string]any `json:"args,omitempty"`
}

// geminiFunctionResponse 是工具执行结果，Name 必须与原始 functionCall 的名称一致。
type geminiFunctionResponse struct {
	Name     string         `json:"name"`
	Response map[string]any `json:"response"`
}

// geminiContent 是一条对话消息：role 为 user 或 model。
type geminiContent struct {
	Role  string       `json:"role,omitempty"`
	Parts []geminiPart `json:"parts"`
}

// geminiFunctionDeclaration 描述一个可用工具。
type geminiFunctionDeclaration struct {
	Name        string `json:"name"`
	Description string `json:"description,omitempty"`
	Parameters  any    `json:"parameters,omitempty"`
}

// geminiTool 是工具声明的容器（Gemini 支持一次声明多组）。
type geminiTool struct {
	FunctionDeclarations []geminiFunctionDeclaration `json:"functionDeclarations"`
}

// geminiThinkingConfig 控制 thinking 行为。
type geminiThinkingConfig struct {
	IncludeThoughts bool `json:"includeThoughts,omitempty"`
	ThinkingBudget  int  `json:"thinkingBudget,omitempty"`
}

// geminiGenerationConfig 是生成参数。
type geminiGenerationConfig struct {
	ThinkingConfig *geminiThinkingConfig `json:"thinkingConfig,omitempty"`
}

// geminiRequest 是 generateContent / streamGenerateContent 的请求体。
type geminiRequest struct {
	Contents          []geminiContent         `json:"contents"`
	SystemInstruction *geminiContent          `json:"systemInstruction,omitempty"`
	Tools             []geminiTool            `json:"tools,omitempty"`
	GenerationConfig  *geminiGenerationConfig `json:"generationConfig,omitempty"`
}

// geminiUsageMetadata 是 token 用量；thoughts 单独计数但计入输出。
type geminiUsageMetadata struct {
	PromptTokenCount     int `json:"promptTokenCount"`
	CandidatesTokenCount int `json:"candidatesTokenCount"`
	ThoughtsTokenCount   int `json:"thoughtsTokenCount"`
	TotalTokenCount      int `json:"totalTokenCount"`
}

// schemaUsage 将 Gemini 用量换算为内部结构：推理 token 属于输出。
func (u *geminiUsageMetadata) schemaUsage() *schema.Usage {
	if u == nil {
		return nil
	}
	return &schema.Usage{
		InputTokens:  u.PromptTokenCount,
		OutputTokens: u.CandidatesTokenCount + u.ThoughtsTokenCount,
	}
}

// geminiResponse 是单次响应（阻塞或流式 chunk）的解析结构。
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

// Generate 实现 LLMProvider 的阻塞式调用。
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

// GenerateStream 实现 LLMProvider 的流式调用（SSE，alt=sse）。
// 文本与推理增量即时下发；工具调用在流结束后随 StreamChunkDone 输出。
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
		// SSE 单行可能承载较长的 JSON（含完整函数参数），放宽缓冲上限。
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
					// 空 part 无内容可下发。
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

// buildRequest 将内部消息与工具定义转换为 Gemini 请求体。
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

// doRequest 发送 POST 请求并校验状态码，返回原始响应供调用方解析。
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

// convertMessages 将内部消息转换为 Gemini contents，并提取系统提示词。
//
// 转换规则：
//   - RoleSystem   → systemInstruction（多条 system 以空行拼接）
//   - RoleUser     → role=user；带 ToolCallID 时转为 functionResponse part
//   - RoleAssistant → role=model；文本 part + 每个工具调用一个 functionCall part
//
// 同时记录 toolCall ID → 函数名映射：Gemini 的 functionResponse 只认函数名，
// 而内部工具结果消息只携带 ToolCallID。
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
					// 历史中缺少对应的 assistant 工具调用时退回 ID，保证请求结构合法。
					name = msg.ToolCallID
				}
				result := map[string]any{"output": msg.Content}
				if msg.IsError {
					result = map[string]any{"error": msg.Content}
				}
				part := geminiPart{
					FunctionResponse: &geminiFunctionResponse{Name: name, Response: result},
				}
				// 并行工具调用的结果必须合并在同一个 user turn 中回传，
				// 否则 Gemini 会把它们当成多轮对话而丢失并行语义。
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

// onlyFunctionResponses 判断 parts 是否全部为函数结果，用于决定能否并入同一 user turn。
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

// convertTools 将内部工具定义转换为 Gemini functionDeclarations。
// InputSchema 已是 JSON Schema 形态，可原样作为 parameters 下发。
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

// newToolCall 把 Gemini functionCall 转换为内部 ToolCall，并合成唯一 ID。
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

// extractMessage 从 parts 中提取阻塞式响应的 Message：合并正文文本与工具调用，
// 推理 part（thought:true）不计入 Content，与 OpenAI/Anthropic 的非流式行为一致。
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
			// 非流式模式不暴露推理内容（Message 无 thinking 字段）。
		default:
			msg.Content += part.Text
		}
	}
	return msg
}
