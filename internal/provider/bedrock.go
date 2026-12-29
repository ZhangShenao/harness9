// Package provider - adapter for the AWS Bedrock Converse API.
//
// Bedrock (https://aws.amazon.com/bedrock/) exposes the vendor-neutral Converse / ConverseStream interface through
// bedrock-runtime, serving Claude, Nova, Llama and other models. Enterprise Go teams often use it
// to keep LLM traffic inside AWS (IAM authentication, VPC endpoints) instead of calling an external SaaS API.
//
// This adapter implements LLMProvider directly, sending HTTP requests with the standard library and signing them with SigV4 itself:
// go.mod has no AWS SDK, and adding aws-sdk-go-v2 would pull in its whole dependency tree for one protocol
// (the service, config, credentials, signer and other modules), while Converse requests and responses are
// plain JSON and SigV4 needs only crypto/hmac + crypto/sha256. Adding no dependency also follows the repository's
// "direct dependencies minimal" convention (see CONTRIBUTING.md).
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

// DefaultBedrockMaxTokens is the maximum number of output tokens per response when none is configured.
const DefaultBedrockMaxTokens = 4096

// DefaultBedrockModel is the Bedrock model ID used when no model is given.
// It uses the cross-region inference profile prefix us., so requests do not fail when one pinned region is unavailable.
const DefaultBedrockModel = "us.anthropic.claude-sonnet-4-6-v1:0"

// bedrockService is the service name used for SigV4 signing.
const bedrockService = "bedrock"

// BedrockProvider is the LLMProvider implementation on the AWS Bedrock Converse API.
//
// Authentication uses a subset of the standard AWS credential chain: environment variables (AWS_ACCESS_KEY_ID /
// AWS_SECRET_ACCESS_KEY / AWS_SESSION_TOKEN) come first, then the shared credentials file for AWS_PROFILE
// (or the default profile). The region comes from AWS_REGION / AWS_DEFAULT_REGION, falling back to the profile configuration.
//
// Generate calls /converse; GenerateStream calls /converse-stream and decodes AWS Event Stream
// frames (not SSE). Both share the convertMessages / convertTools conversion logic.
type BedrockProvider struct {
	// client handles HTTP transport, timeouts and connection reuse.
	client *http.Client
	// baseURL is the root address of the bedrock-runtime endpoint; BEDROCK_BASE_URL overrides it for tests or VPC endpoints.
	baseURL string
	// region is the AWS region used for SigV4 signing (e.g. us-east-1).
	region string
	// model is a Bedrock model ID or inference profile ID (e.g. anthropic.claude-sonnet-4-6-v1:0).
	model string
	// creds are the temporary or long-term AWS credentials used for signing.
	creds awsCredentials
	// maxTokens is the maximum number of output tokens per response.
	maxTokens int
	// thinkingBudget is the reasoning budget when Claude extended thinking is on; 0 turns it off.
	thinkingBudget int64
	// now returns the signing time; tests fix it so that signatures are reproducible.
	now func() time.Time
}

// awsCredentials is one set of AWS credentials usable for SigV4 signing.
type awsCredentials struct {
	AccessKeyID     string
	SecretAccessKey string
	SessionToken    string
}

// BedrockOption is the functional option type of BedrockProvider.
type BedrockOption func(*BedrockProvider)

// WithBedrockMaxTokens sets the maximum number of output tokens per response (<=0 keeps the default).
func WithBedrockMaxTokens(maxTokens int) BedrockOption {
	return func(p *BedrockProvider) {
		if maxTokens > 0 {
			p.maxTokens = maxTokens
		}
	}
}

// WithBedrockThinking turns on Claude extended thinking and sets the reasoning budget.
// It is sent through additionalModelRequestFields; 0 turns it off.
func WithBedrockThinking(budget int64) BedrockOption {
	return func(p *BedrockProvider) {
		if budget > 0 && budget < 1024 {
			budget = 1024
		}
		p.thinkingBudget = budget
	}
}

// NewBedrockProvider reads the AWS configuration from the environment and creates a BedrockProvider.
//
// Environment variables:
//   - AWS_REGION / AWS_DEFAULT_REGION  required (can also come from the profile configuration)
//   - AWS_ACCESS_KEY_ID / AWS_SECRET_ACCESS_KEY  optional; without them the AWS_PROFILE credentials file is used
//   - AWS_SESSION_TOKEN               optional, needed for temporary credentials
//   - AWS_PROFILE                     optional, defaults to default
//   - BEDROCK_BASE_URL                optional, overrides the default https://bedrock-runtime.<region>.amazonaws.com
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

// resolveAWSConfig resolves region and credentials: environment variables first, then the AWS_PROFILE shared configuration files.
// The order matches the official AWS tools: AWS_SHARED_CREDENTIALS_FILE / AWS_CONFIG_FILE
// can override the default paths ~/.aws/credentials and ~/.aws/config.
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

// loadAWSProfile reads the credentials and region of a profile from the AWS shared config and credentials files.
// In the credentials file the section is named after the profile; in the config file it is "profile <name>" (except default).
// A missing file or section yields zero values, and the caller decides whether that is an error.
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

// parseINISection reads the key-value pairs of one section of an INI file (only the simple syntax of AWS config files).
// A missing file or section yields an empty map.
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

// firstNonEmpty returns the first value that is not empty after trimming spaces.
func firstNonEmpty(values ...string) string {
	for _, v := range values {
		if strings.TrimSpace(v) != "" {
			return strings.TrimSpace(v)
		}
	}
	return ""
}

// Generate implements the blocking call of the LLMProvider interface: POST /model/<id>/converse.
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

// GenerateStream implements the streaming call of the LLMProvider interface: POST /model/<id>/converse-stream.
// The response is a binary AWS Event Stream; each frame is decoded and text, reasoning and tool argument deltas go to the channel.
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

// do builds and signs the request and returns a successful (2xx) response; otherwise it reads the error body and returns an error.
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

// buildRequest turns internal messages and tool definitions into a Converse request body.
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

// convertBedrockSystem merges system messages into the top-level system array of Converse.
// Converse keeps system apart from messages; several system messages are joined in order of appearance.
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

// convertBedrockMessages converts internal messages into Converse messages.
//
// Unlike OpenAI, Converse has only the user and assistant roles and requires them to alternate strictly:
//   - A tool result (non-empty ToolCallID) is a toolResult content block in a user message, not a role of its own;
//   - Consecutive messages of one role (such as several parallel tool results) must be merged into one content array.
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

// convertBedrockTools converts internal tool definitions into Converse toolConfig.tools.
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

// ---- Converse request body ----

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

// ---- Converse response body ----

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

// message converts a Converse response into an internal schema.Message.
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

// usage converts the token counts of a Converse response into the internal Usage.
func (r converseResponse) usage() *schema.Usage {
	return &schema.Usage{
		InputTokens:  r.Usage.InputTokens,
		OutputTokens: r.Usage.OutputTokens,
	}
}

// ---- ConverseStream event payloads ----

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

// signAWSRequest signs the request according to AWS Signature Version 4.
// The signature covers host, x-amz-content-sha256, x-amz-date and (for temporary credentials) x-amz-security-token.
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

// canonicalURI returns the SigV4 canonical URI: except for S3, every segment of the already escaped path
// is escaped once more and the "/" separators are kept. It re-encodes the characters actually on the wire:
// a literal ":" becomes "%3A", and an existing "%3A" becomes "%253A".
// Model IDs usually end in ":0", so without this step the signature does not match.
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

// awsURIEncode encodes per RFC 3986 (AWS variant), keeping only the unreserved characters A-Z a-z 0-9 - _ . ~.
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

// canonicalQueryString sorts the query parameters and encodes them per RFC 3986, as SigV4 requires.
func canonicalQueryString(u *url.URL) string {
	if u.RawQuery == "" {
		return ""
	}
	values := u.Query()
	return values.Encode()
}
