// Package provider - AWS Bedrock Converse API 适配器。
//
// Bedrock（https://aws.amazon.com/bedrock/）通过 bedrock-runtime 暴露与厂商无关的
// Converse / ConverseStream 接口，统一承载 Claude、Nova、Llama 等模型。企业 Go 团队常用它
// 把 LLM 流量留在 AWS 内（IAM 认证、VPC 端点），而不是直连外部 SaaS API。
//
// 本适配器直接实现 LLMProvider，用标准库发 HTTP 请求并自行完成 SigV4 签名：
// go.mod 目前没有任何 AWS SDK，引入 aws-sdk-go-v2 会为一条协议拉入整个 SDK 依赖树
// （service、config、credentials、signer 等多个模块），而 Converse 的请求/响应都是
// 普通 JSON，SigV4 也只需 crypto/hmac + crypto/sha256。保持零新增依赖更符合仓库
// "direct dependencies minimal" 的约定（见 CONTRIBUTING.md）。
package provider

import (
	"bytes"
	"context"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/ZhangShenao/harness9/v2/internal/schema"
)

// DefaultBedrockMaxTokens 是未显式配置时的单次响应最大输出 Token 数。
const DefaultBedrockMaxTokens = 4096

// DefaultBedrockModel 是未指定模型时的默认 Bedrock 模型 ID。
// 使用跨区域 inference profile 前缀 us.，避免固定单一区域不可用时请求失败。
const DefaultBedrockModel = "us.anthropic.claude-sonnet-4-6-v1:0"

// bedrockService 是 SigV4 签名使用的服务名。
const bedrockService = "bedrock"

// BedrockProvider 是基于 AWS Bedrock Converse API 的 LLMProvider 实现。
//
// 认证走标准 AWS 凭证链的一个子集：环境变量（AWS_ACCESS_KEY_ID /
// AWS_SECRET_ACCESS_KEY / AWS_SESSION_TOKEN）优先，其次 AWS_PROFILE 指向的共享凭证文件
// （或默认 profile）。区域来自 AWS_REGION / AWS_DEFAULT_REGION，缺失时回退 profile 配置。
//
// Generate 调用 /converse，GenerateStream 调用 /converse-stream 并解码 AWS Event Stream
// 帧（非 SSE）。两者共享 convertMessages / convertTools 转换逻辑。
type BedrockProvider struct {
	// client 负责 HTTP 传输、超时与连接复用。
	client *http.Client
	// baseURL 是 bedrock-runtime 端点根地址，测试或 VPC 端点场景可用 BEDROCK_BASE_URL 覆盖。
	baseURL string
	// region 是 SigV4 签名使用的 AWS 区域（如 us-east-1）。
	region string
	// model 是 Bedrock 模型 ID 或 inference profile ID（如 anthropic.claude-sonnet-4-6-v1:0）。
	model string
	// creds 是签名使用的临时或长期 AWS 凭证。
	creds awsCredentials
	// maxTokens 单次响应的最大输出 Token 数。
	maxTokens int
	// thinkingBudget 启用 Claude extended thinking 时的推理预算，0 表示禁用。
	thinkingBudget int64
	// now 返回签名时间，测试中固定以保证签名可复现。
	now func() time.Time
}

// awsCredentials 是一条可用于 SigV4 签名的 AWS 凭证。
type awsCredentials struct {
	AccessKeyID     string
	SecretAccessKey string
	SessionToken    string
}

// BedrockOption 是 BedrockProvider 的功能选项类型。
type BedrockOption func(*BedrockProvider)

// WithBedrockMaxTokens 设置单次响应的最大输出 Token 数（<=0 时保持默认值）。
func WithBedrockMaxTokens(maxTokens int) BedrockOption {
	return func(p *BedrockProvider) {
		if maxTokens > 0 {
			p.maxTokens = maxTokens
		}
	}
}

// WithBedrockThinking 启用 Claude 的 extended thinking 并设置推理预算。
// 通过 additionalModelRequestFields 下发，0 表示禁用。
func WithBedrockThinking(budget int64) BedrockOption {
	return func(p *BedrockProvider) {
		if budget > 0 && budget < 1024 {
			budget = 1024
		}
		p.thinkingBudget = budget
	}
}

// NewBedrockProvider 从环境变量读取 AWS 配置并创建 BedrockProvider。
//
// 环境变量：
//   - AWS_REGION / AWS_DEFAULT_REGION  必填（profile 配置中也可提供）
//   - AWS_ACCESS_KEY_ID / AWS_SECRET_ACCESS_KEY  可选，未设置时走 AWS_PROFILE 凭证文件
//   - AWS_SESSION_TOKEN               可选，临时凭证需要
//   - AWS_PROFILE                     可选，默认 default
//   - BEDROCK_BASE_URL                可选，覆盖默认 https://bedrock-runtime.<region>.amazonaws.com
func NewBedrockProvider(model string, opts ...BedrockOption) (*BedrockProvider, error) {
	model = strings.TrimSpace(model)
	if model == "" {
		model = DefaultBedrockModel
	}
	region, creds, err := resolveAWSConfig()
	if err != nil {
		return nil, err
	}
	p := &BedrockProvider{
		client:    &http.Client{Timeout: providerRequestTimeout()},
		region:    region,
		model:     model,
		creds:     creds,
		maxTokens: DefaultBedrockMaxTokens,
		now:       time.Now,
	}
	if baseURL := strings.TrimSpace(os.Getenv("BEDROCK_BASE_URL")); baseURL != "" {
		p.baseURL = strings.TrimSuffix(baseURL, "/")
	} else {
		p.baseURL = fmt.Sprintf("https://bedrock-runtime.%s.amazonaws.com", region)
	}
	for _, opt := range opts {
		opt(p)
	}
	return p, nil
}

// resolveAWSConfig 解析区域与凭证：环境变量优先，其次 AWS_PROFILE 共享配置文件。
// 读取顺序与 AWS 官方工具链保持一致：AWS_SHARED_CREDENTIALS_FILE / AWS_CONFIG_FILE
// 可覆盖默认路径 ~/.aws/credentials 与 ~/.aws/config。
func resolveAWSConfig() (string, awsCredentials, error) {
	region := firstNonEmpty(os.Getenv("AWS_REGION"), os.Getenv("AWS_DEFAULT_REGION"))
	creds := awsCredentials{
		AccessKeyID:     strings.TrimSpace(os.Getenv("AWS_ACCESS_KEY_ID")),
		SecretAccessKey: strings.TrimSpace(os.Getenv("AWS_SECRET_ACCESS_KEY")),
		SessionToken:    strings.TrimSpace(os.Getenv("AWS_SESSION_TOKEN")),
	}

	profile := firstNonEmpty(os.Getenv("AWS_PROFILE"), "default")
	if creds.AccessKeyID == "" || creds.SecretAccessKey == "" || region == "" {
		shared, regionFromConfig := loadAWSProfile(profile)
		if creds.AccessKeyID == "" || creds.SecretAccessKey == "" {
			creds = shared
		}
		if region == "" {
			region = regionFromConfig
		}
	}

	if creds.AccessKeyID == "" || creds.SecretAccessKey == "" {
		return "", awsCredentials{}, fmt.Errorf("请设置 AWS_ACCESS_KEY_ID 与 AWS_SECRET_ACCESS_KEY 环境变量，或配置 AWS_PROFILE=%s 的共享凭证文件", profile)
	}
	if region == "" {
		return "", awsCredentials{}, fmt.Errorf("请设置 AWS_REGION 环境变量（或 profile %s 中的 region）", profile)
	}
	return region, creds, nil
}

// loadAWSProfile 从 AWS 共享配置/凭证文件读取指定 profile 的凭证与区域。
// 凭证文件中的段落名为 profile 本身，配置文件中的段落名为 "profile <name>"（default 除外）。
// 文件不存在或段落缺失时返回零值，由调用方决定是否报错。
func loadAWSProfile(profile string) (awsCredentials, string) {
	home, err := os.UserHomeDir()
	if err != nil {
		return awsCredentials{}, ""
	}
	credentialsPath := firstNonEmpty(os.Getenv("AWS_SHARED_CREDENTIALS_FILE"), filepath.Join(home, ".aws", "credentials"))
	configPath := firstNonEmpty(os.Getenv("AWS_CONFIG_FILE"), filepath.Join(home, ".aws", "config"))

	credsSection := parseINISection(credentialsPath, profile)
	var region string
	if profile == "default" {
		region = parseINISection(configPath, "default")["region"]
	} else {
		region = parseINISection(configPath, "profile "+profile)["region"]
	}
	return awsCredentials{
		AccessKeyID:     credsSection["aws_access_key_id"],
		SecretAccessKey: credsSection["aws_secret_access_key"],
		SessionToken:    credsSection["aws_session_token"],
	}, region
}

// parseINISection 读取 INI 文件中指定段落的键值对（仅支持 AWS 配置文件用到的简单语法）。
// 文件或段落不存在时返回空 map。
func parseINISection(path, section string) map[string]string {
	values := make(map[string]string)
	data, err := os.ReadFile(path)
	if err != nil {
		return values
	}
	inSection := false
	for _, line := range strings.Split(string(data), "\n") {
		line = strings.TrimSpace(line)
		if line == "" || strings.HasPrefix(line, "#") || strings.HasPrefix(line, ";") {
			continue
		}
		if strings.HasPrefix(line, "[") && strings.HasSuffix(line, "]") {
			inSection = strings.TrimSpace(line[1:len(line)-1]) == section
			continue
		}
		if !inSection {
			continue
		}
		if key, value, ok := strings.Cut(line, "="); ok {
			values[strings.TrimSpace(key)] = strings.TrimSpace(value)
		}
	}
	return values
}

// firstNonEmpty 返回第一个非空（去空白后）值。
func firstNonEmpty(values ...string) string {
	for _, v := range values {
		if strings.TrimSpace(v) != "" {
			return strings.TrimSpace(v)
		}
	}
	return ""
}

// Generate 实现 LLMProvider 接口的阻塞式调用：POST /model/<id>/converse。
func (p *BedrockProvider) Generate(ctx context.Context, msgs []schema.Message, availableTools []schema.ToolDefinition) (*schema.Message, *schema.Usage, error) {
	body, err := p.buildRequest(msgs, availableTools)
	if err != nil {
		return nil, nil, err
	}
	resp, err := p.do(ctx, "converse", body)
	if err != nil {
		return nil, nil, err
	}
	defer resp.Body.Close()

	var out converseResponse
	if err := json.NewDecoder(resp.Body).Decode(&out); err != nil {
		return nil, nil, fmt.Errorf("解析 Bedrock Converse 响应失败：%w", err)
	}
	return out.message(), out.usage(), nil
}

// GenerateStream 实现 LLMProvider 接口的流式调用：POST /model/<id>/converse-stream。
// 响应是 AWS Event Stream 二进制帧，逐帧解码后把文本、推理和工具参数增量转发到 channel。
func (p *BedrockProvider) GenerateStream(ctx context.Context, msgs []schema.Message, availableTools []schema.ToolDefinition) (<-chan schema.StreamChunk, error) {
	body, err := p.buildRequest(msgs, availableTools)
	if err != nil {
		return nil, err
	}
	resp, err := p.do(ctx, "converse-stream", body)
	if err != nil {
		return nil, err
	}

	ch := make(chan schema.StreamChunk)
	go func() {
		defer close(ch)
		defer resp.Body.Close()

		var contentBuf strings.Builder
		toolAccs := newToolCallAccumulators()
		var actualUsage *schema.Usage

		err := readEventStream(resp.Body, func(eventType string, payload []byte) error {
			switch eventType {
			case "contentBlockStart":
				var ev converseStreamStart
				if err := json.Unmarshal(payload, &ev); err != nil {
					return fmt.Errorf("解析 contentBlockStart 失败：%w", err)
				}
				if ev.Start.ToolUse != nil {
					toolAccs.start(ev.ContentBlockIndex, ev.Start.ToolUse.ToolUseID, ev.Start.ToolUse.Name)
				}
			case "contentBlockDelta":
				var ev converseStreamDelta
				if err := json.Unmarshal(payload, &ev); err != nil {
					return fmt.Errorf("解析 contentBlockDelta 失败：%w", err)
				}
				if ev.Delta.Text != "" {
					contentBuf.WriteString(ev.Delta.Text)
					if !sendStreamChunk(ctx, ch, schema.StreamChunk{
						Type:  schema.StreamChunkTextDelta,
						Delta: ev.Delta.Text,
					}) {
						return context.Canceled
					}
				}
				if ev.Delta.ReasoningContent != nil && ev.Delta.ReasoningContent.Text != "" {
					if !sendStreamChunk(ctx, ch, schema.StreamChunk{
						Type:  schema.StreamChunkThinkingDelta,
						Delta: ev.Delta.ReasoningContent.Text,
					}) {
						return context.Canceled
					}
				}
				if ev.Delta.ToolUse != nil && ev.Delta.ToolUse.Input != "" {
					toolAccs.appendArgs(ev.ContentBlockIndex, ev.Delta.ToolUse.Input)
				}
			case "metadata":
				var ev converseStreamMetadata
				if err := json.Unmarshal(payload, &ev); err != nil {
					return fmt.Errorf("解析 metadata 失败：%w", err)
				}
				actualUsage = &schema.Usage{
					InputTokens:  ev.Usage.InputTokens,
					OutputTokens: ev.Usage.OutputTokens,
				}
			}
			return nil
		})

		if err != nil {
			select {
			case <-ctx.Done():
			case ch <- schema.StreamChunk{
				Type:  schema.StreamChunkError,
				Error: fmt.Sprintf("Bedrock 流式错误: %v", err),
			}:
			}
			return
		}

		select {
		case <-ctx.Done():
		case ch <- schema.StreamChunk{
			Type: schema.StreamChunkDone,
			Message: &schema.Message{
				Role:      schema.RoleAssistant,
				Content:   contentBuf.String(),
				ToolCalls: toolAccs.finalize(),
			},
			Usage: actualUsage,
		}:
		}
	}()

	return ch, nil
}

// do 构造并签名请求，返回成功（2xx）响应；非 2xx 时读取错误体并返回错误。
func (p *BedrockProvider) do(ctx context.Context, operation string, body []byte) (*http.Response, error) {
	endpoint := fmt.Sprintf("%s/model/%s/%s", p.baseURL, url.PathEscape(p.model), operation)
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, endpoint, bytes.NewReader(body))
	if err != nil {
		return nil, fmt.Errorf("构造 Bedrock 请求失败：%w", err)
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Accept", "application/json")
	signAWSRequest(req, body, p.creds, p.region, bedrockService, p.now())

	resp, err := p.client.Do(req)
	if err != nil {
		return nil, fmt.Errorf("Bedrock 请求失败：%w", err)
	}
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		defer resp.Body.Close()
		detail, _ := io.ReadAll(io.LimitReader(resp.Body, 2048))
		return nil, fmt.Errorf("Bedrock API 返回 %d：%s", resp.StatusCode, strings.TrimSpace(string(detail)))
	}
	return resp, nil
}

// buildRequest 将内部消息与工具定义转换为 Converse 请求体。
func (p *BedrockProvider) buildRequest(msgs []schema.Message, availableTools []schema.ToolDefinition) ([]byte, error) {
	req := converseRequest{
		Messages: convertBedrockMessages(msgs),
		System:   convertBedrockSystem(msgs),
		InferenceConfig: &converseInferenceConfig{
			MaxTokens: p.maxTokens,
		},
	}
	tools := convertBedrockTools(availableTools)
	if len(tools) > 0 {
		req.ToolConfig = &converseToolConfig{Tools: tools}
	}
	if p.thinkingBudget > 0 {
		req.AdditionalModelRequestFields = map[string]any{
			"thinking": map[string]any{"type": "enabled", "budget_tokens": p.thinkingBudget},
		}
	}
	body, err := json.Marshal(req)
	if err != nil {
		return nil, fmt.Errorf("序列化 Bedrock 请求失败：%w", err)
	}
	return body, nil
}

// convertBedrockSystem 把 system 消息合并为 Converse 顶层 system 数组。
// Converse 要求 system 与 messages 分离，多条 system 消息按出现顺序拼接。
func convertBedrockSystem(msgs []schema.Message) []converseSystemBlock {
	var texts []string
	for _, msg := range msgs {
		if msg.Role == schema.RoleSystem && msg.Content != "" {
			texts = append(texts, msg.Content)
		}
	}
	if len(texts) == 0 {
		return nil
	}
	return []converseSystemBlock{{Text: strings.Join(texts, "\n\n")}}
}

// convertBedrockMessages 将内部消息转换为 Converse messages。
//
// 与 OpenAI 不同，Converse 只有 user / assistant 两种角色，且要求严格交替：
//   - 工具结果（ToolCallID 非空）是 user 消息中的 toolResult 内容块，而不是独立角色；
//   - 连续同角色消息（如多个并行工具结果）必须合并到同一条消息的 content 数组。
func convertBedrockMessages(msgs []schema.Message) []converseMessage {
	var result []converseMessage
	appendBlocks := func(role string, blocks ...converseContentBlock) {
		if len(blocks) == 0 {
			return
		}
		if n := len(result); n > 0 && result[n-1].Role == role {
			result[n-1].Content = append(result[n-1].Content, blocks...)
			return
		}
		result = append(result, converseMessage{Role: role, Content: blocks})
	}

	for _, msg := range msgs {
		switch msg.Role {
		case schema.RoleUser:
			if msg.ToolCallID != "" {
				status := "success"
				if msg.IsError {
					status = "error"
				}
				appendBlocks("user", converseContentBlock{ToolResult: &converseToolResult{
					ToolUseID: msg.ToolCallID,
					Content:   []converseToolResultContent{{Text: msg.Content}},
					Status:    status,
				}})
			} else if msg.Content != "" {
				content := msg.Content
				appendBlocks("user", converseContentBlock{Text: &content})
			}
		case schema.RoleAssistant:
			var blocks []converseContentBlock
			if msg.Content != "" {
				content := msg.Content
				blocks = append(blocks, converseContentBlock{Text: &content})
			}
			for _, tc := range msg.ToolCalls {
				input := tc.Arguments
				if len(input) == 0 || !json.Valid(input) {
					input = json.RawMessage("{}")
				}
				blocks = append(blocks, converseContentBlock{ToolUse: &converseToolUse{
					ToolUseID: tc.ID,
					Name:      tc.Name,
					Input:     input,
				}})
			}
			appendBlocks("assistant", blocks...)
		}
	}
	return result
}

// convertBedrockTools 将内部工具定义转换为 Converse toolConfig.tools。
func convertBedrockTools(availableTools []schema.ToolDefinition) []converseTool {
	var tools []converseTool
	for _, def := range availableTools {
		spec := converseToolSpec{
			Name:        def.Name,
			Description: def.Description,
		}
		if def.InputSchema != nil {
			spec.InputSchema = &converseToolInputSchema{JSON: def.InputSchema}
		} else {
			spec.InputSchema = &converseToolInputSchema{JSON: map[string]any{"type": "object", "properties": map[string]any{}}}
		}
		tools = append(tools, converseTool{ToolSpec: spec})
	}
	return tools
}

// ---- Converse 请求体 ----

type converseRequest struct {
	Messages                     []converseMessage        `json:"messages"`
	System                       []converseSystemBlock    `json:"system,omitempty"`
	InferenceConfig              *converseInferenceConfig `json:"inferenceConfig,omitempty"`
	ToolConfig                   *converseToolConfig      `json:"toolConfig,omitempty"`
	AdditionalModelRequestFields map[string]any           `json:"additionalModelRequestFields,omitempty"`
}

type converseSystemBlock struct {
	Text string `json:"text"`
}

type converseMessage struct {
	Role    string                 `json:"role"`
	Content []converseContentBlock `json:"content"`
}

type converseContentBlock struct {
	Text       *string             `json:"text,omitempty"`
	ToolUse    *converseToolUse    `json:"toolUse,omitempty"`
	ToolResult *converseToolResult `json:"toolResult,omitempty"`
}

type converseToolUse struct {
	ToolUseID string          `json:"toolUseId"`
	Name      string          `json:"name"`
	Input     json.RawMessage `json:"input"`
}

type converseToolResult struct {
	ToolUseID string                      `json:"toolUseId"`
	Content   []converseToolResultContent `json:"content"`
	Status    string                      `json:"status,omitempty"`
}

type converseToolResultContent struct {
	Text string `json:"text"`
}

type converseInferenceConfig struct {
	MaxTokens int `json:"maxTokens,omitempty"`
}

type converseToolConfig struct {
	Tools []converseTool `json:"tools"`
}

type converseTool struct {
	ToolSpec converseToolSpec `json:"toolSpec"`
}

type converseToolSpec struct {
	Name        string                   `json:"name"`
	Description string                   `json:"description,omitempty"`
	InputSchema *converseToolInputSchema `json:"inputSchema,omitempty"`
}

type converseToolInputSchema struct {
	JSON any `json:"json"`
}

// ---- Converse 响应体 ----

type converseResponse struct {
	Output struct {
		Message converseResponseMessage `json:"message"`
	} `json:"output"`
	StopReason string `json:"stopReason"`
	Usage      struct {
		InputTokens  int `json:"inputTokens"`
		OutputTokens int `json:"outputTokens"`
		TotalTokens  int `json:"totalTokens"`
	} `json:"usage"`
}

type converseResponseMessage struct {
	Role    string                  `json:"role"`
	Content []converseResponseBlock `json:"content"`
}

type converseResponseBlock struct {
	Text             *string                   `json:"text,omitempty"`
	ToolUse          *converseResponseToolUse  `json:"toolUse,omitempty"`
	ReasoningContent *converseReasoningContent `json:"reasoningContent,omitempty"`
}

type converseResponseToolUse struct {
	ToolUseID string          `json:"toolUseId"`
	Name      string          `json:"name"`
	Input     json.RawMessage `json:"input"`
}

type converseReasoningContent struct {
	ReasoningText *struct {
		Text string `json:"text"`
	} `json:"reasoningText"`
}

// message 把 Converse 响应转换为内部 schema.Message。
func (r converseResponse) message() *schema.Message {
	msg := &schema.Message{Role: schema.RoleAssistant}
	for _, block := range r.Output.Message.Content {
		switch {
		case block.Text != nil:
			msg.Content += *block.Text
		case block.ToolUse != nil:
			input := block.ToolUse.Input
			if len(input) == 0 || !json.Valid(input) {
				input = json.RawMessage("{}")
			}
			msg.ToolCalls = append(msg.ToolCalls, schema.ToolCall{
				ID:        block.ToolUse.ToolUseID,
				Name:      block.ToolUse.Name,
				Arguments: input,
			})
		}
	}
	return msg
}

// usage 把 Converse 响应中的 token 统计转换为内部 Usage。
func (r converseResponse) usage() *schema.Usage {
	return &schema.Usage{
		InputTokens:  r.Usage.InputTokens,
		OutputTokens: r.Usage.OutputTokens,
	}
}

// ---- ConverseStream 事件负载 ----

type converseStreamStart struct {
	ContentBlockIndex int `json:"contentBlockIndex"`
	Start             struct {
		ToolUse *struct {
			ToolUseID string `json:"toolUseId"`
			Name      string `json:"name"`
		} `json:"toolUse"`
	} `json:"start"`
}

type converseStreamDelta struct {
	ContentBlockIndex int `json:"contentBlockIndex"`
	Delta             struct {
		Text    string `json:"text"`
		ToolUse *struct {
			Input string `json:"input"`
		} `json:"toolUse"`
		ReasoningContent *struct {
			Text string `json:"text"`
		} `json:"reasoningContent"`
	} `json:"delta"`
}

type converseStreamMetadata struct {
	Usage struct {
		InputTokens  int `json:"inputTokens"`
		OutputTokens int `json:"outputTokens"`
	} `json:"usage"`
}

// signAWSRequest 按 AWS Signature Version 4 规范为请求签名。
// 签名覆盖 host、x-amz-content-sha256、x-amz-date 以及（临时凭证时的）x-amz-security-token。
func signAWSRequest(req *http.Request, body []byte, creds awsCredentials, region, service string, now time.Time) {
	now = now.UTC()
	amzDate := now.Format("20060102T150405Z")
	dateStamp := now.Format("20060102")
	payloadHash := sha256Hex(body)

	req.Header.Set("X-Amz-Date", amzDate)
	req.Header.Set("X-Amz-Content-Sha256", payloadHash)
	if creds.SessionToken != "" {
		req.Header.Set("X-Amz-Security-Token", creds.SessionToken)
	}

	signedHeaders := []string{"host", "x-amz-content-sha256", "x-amz-date"}
	canonicalHeaders := fmt.Sprintf("host:%s\nx-amz-content-sha256:%s\nx-amz-date:%s\n",
		req.Host, payloadHash, amzDate)
	if creds.SessionToken != "" {
		signedHeaders = append(signedHeaders, "x-amz-security-token")
		canonicalHeaders += fmt.Sprintf("x-amz-security-token:%s\n", creds.SessionToken)
	}

	canonicalRequest := strings.Join([]string{
		req.Method,
		canonicalURI(req.URL),
		canonicalQueryString(req.URL),
		canonicalHeaders,
		strings.Join(signedHeaders, ";"),
		payloadHash,
	}, "\n")

	scope := fmt.Sprintf("%s/%s/%s/aws4_request", dateStamp, region, service)
	stringToSign := strings.Join([]string{
		"AWS4-HMAC-SHA256",
		amzDate,
		scope,
		sha256Hex([]byte(canonicalRequest)),
	}, "\n")

	signingKey := hmacSHA256([]byte("AWS4"+creds.SecretAccessKey), dateStamp)
	signingKey = hmacSHA256(signingKey, region)
	signingKey = hmacSHA256(signingKey, service)
	signingKey = hmacSHA256(signingKey, "aws4_request")
	signature := hex.EncodeToString(hmacSHA256(signingKey, stringToSign))

	req.Header.Set("Authorization", fmt.Sprintf(
		"AWS4-HMAC-SHA256 Credential=%s/%s, SignedHeaders=%s, Signature=%s",
		creds.AccessKeyID, scope, strings.Join(signedHeaders, ";"), signature))
}

// canonicalURI 返回 SigV4 规范化 URI：除 S3 外，每个路径段在已转义的路径上
// 再转义一次，"/" 分隔符保留。它重新编码线路上实际出现的字符：字面的
// "：" 变成 "%3A"，已经是 "%3A" 的则变成 "%253A"。
// 模型 ID 通常以 ":0" 结尾，缺少这步会导致签名不匹配。
func canonicalURI(u *url.URL) string {
	escaped := u.EscapedPath()
	if escaped == "" {
		return "/"
	}
	segments := strings.Split(escaped, "/")
	for i, segment := range segments {
		segments[i] = awsURIEncode(segment)
	}
	return strings.Join(segments, "/")
}

// awsURIEncode 按 RFC 3986（AWS 变体）编码：只保留非保留字符 A-Z a-z 0-9 - _ . ~。
func awsURIEncode(s string) string {
	var b strings.Builder
	for i := 0; i < len(s); i++ {
		c := s[i]
		if c >= 'A' && c <= 'Z' || c >= 'a' && c <= 'z' || c >= '0' && c <= '9' ||
			c == '-' || c == '_' || c == '.' || c == '~' {
			b.WriteByte(c)
			continue
		}
		fmt.Fprintf(&b, "%%%02X", c)
	}
	return b.String()
}

// canonicalQueryString 按 SigV4 要求对查询参数排序并做 RFC 3986 编码。
func canonicalQueryString(u *url.URL) string {
	if u.RawQuery == "" {
		return ""
	}
	values := u.Query()
	return values.Encode()
}
