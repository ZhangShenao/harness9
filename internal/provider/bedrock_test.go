// bedrock_test.go - AWS Bedrock Converse Provider 单元测试与本地 HTTP 线协议测试。
// 覆盖 AWS 配置解析、消息 / 工具转换、SigV4 签名向量、Converse 响应解析、
// ConverseStream 事件帧解码与错误处理。全部使用 httptest，不需要 AWS 凭证。
package provider

import (
	"bytes"
	"context"
	"encoding/binary"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/ZhangShenao/harness9/v2/internal/schema"
)

// bedrockTestEnv 清空 Provider 与 AWS 相关环境变量，保证用例相互独立。
func bedrockTestEnv(t *testing.T) {
	t.Helper()
	clearProviderEnv(t)
	for _, k := range []string{
		"AWS_REGION", "AWS_DEFAULT_REGION", "AWS_ACCESS_KEY_ID", "AWS_SECRET_ACCESS_KEY",
		"AWS_SESSION_TOKEN", "AWS_PROFILE", "AWS_SHARED_CREDENTIALS_FILE", "AWS_CONFIG_FILE",
		"BEDROCK_BASE_URL",
	} {
		t.Setenv(k, "")
	}
}

// bedrockFixtureCreds 设置固定的测试凭证与区域。
func bedrockFixtureCreds(t *testing.T) {
	t.Helper()
	t.Setenv("AWS_REGION", "us-east-1")
	t.Setenv("AWS_ACCESS_KEY_ID", "AKIDEXAMPLE")
	t.Setenv("AWS_SECRET_ACCESS_KEY", "wJalrXUtnFEMI/K7MDENG+bPxRfiCYEXAMPLEKEY")
}

func TestNewBedrockProviderEnv(t *testing.T) {
	tests := []struct {
		name            string
		env             map[string]string
		model           string
		wantErrContains string
		wantModel       string
		wantBaseURL     string
	}{
		{
			name:            "缺少 AWS 凭证报错",
			env:             map[string]string{"AWS_REGION": "us-east-1"},
			wantErrContains: "AWS_ACCESS_KEY_ID",
		},
		{
			name:            "缺少区域报错",
			env:             map[string]string{"AWS_ACCESS_KEY_ID": "ak", "AWS_SECRET_ACCESS_KEY": "sk"},
			wantErrContains: "AWS_REGION",
		},
		{
			name:        "默认端点按区域拼接",
			env:         map[string]string{"AWS_REGION": "eu-west-1", "AWS_ACCESS_KEY_ID": "ak", "AWS_SECRET_ACCESS_KEY": "sk"},
			model:       "anthropic.claude-haiku-4-5-v1:0",
			wantModel:   "anthropic.claude-haiku-4-5-v1:0",
			wantBaseURL: "https://bedrock-runtime.eu-west-1.amazonaws.com",
		},
		{
			name:        "BEDROCK_BASE_URL 覆盖端点并去掉尾部斜杠",
			env:         map[string]string{"AWS_DEFAULT_REGION": "us-east-1", "AWS_ACCESS_KEY_ID": "ak", "AWS_SECRET_ACCESS_KEY": "sk", "BEDROCK_BASE_URL": "http://localhost:9999/"},
			model:       "amazon.nova-pro-v1:0",
			wantModel:   "amazon.nova-pro-v1:0",
			wantBaseURL: "http://localhost:9999",
		},
		{
			name:        "空模型名回退 DefaultBedrockModel",
			env:         map[string]string{"AWS_REGION": "us-east-1", "AWS_ACCESS_KEY_ID": "ak", "AWS_SECRET_ACCESS_KEY": "sk"},
			wantModel:   DefaultBedrockModel,
			wantBaseURL: "https://bedrock-runtime.us-east-1.amazonaws.com",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			bedrockTestEnv(t)
			for k, v := range tt.env {
				t.Setenv(k, v)
			}
			p, err := NewBedrockProvider(tt.model)
			if tt.wantErrContains != "" {
				if err == nil || !strings.Contains(err.Error(), tt.wantErrContains) {
					t.Fatalf("期望错误包含 %q，实际 %v", tt.wantErrContains, err)
				}
				return
			}
			if err != nil {
				t.Fatalf("NewBedrockProvider 意外报错： %v", err)
			}
			if p.model != tt.wantModel {
				t.Errorf("model = %q, 期望 %q", p.model, tt.wantModel)
			}
			if p.baseURL != tt.wantBaseURL {
				t.Errorf("baseURL = %q, 期望 %q", p.baseURL, tt.wantBaseURL)
			}
			if p.maxTokens != DefaultBedrockMaxTokens {
				t.Errorf("maxTokens = %d, 期望 %d", p.maxTokens, DefaultBedrockMaxTokens)
			}
		})
	}
}

func TestNewBedrockProviderFromProfile(t *testing.T) {
	bedrockTestEnv(t)
	dir := t.TempDir()
	credentials := filepath.Join(dir, "credentials")
	config := filepath.Join(dir, "config")
	if err := os.WriteFile(credentials, []byte("[work]\naws_access_key_id = PROFILE_AK\naws_secret_access_key = PROFILE_SK\naws_session_token = PROFILE_TOKEN\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(config, []byte("[profile work]\nregion = ap-southeast-1\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	t.Setenv("AWS_PROFILE", "work")
	t.Setenv("AWS_SHARED_CREDENTIALS_FILE", credentials)
	t.Setenv("AWS_CONFIG_FILE", config)

	p, err := NewBedrockProvider("amazon.nova-lite-v1:0")
	if err != nil {
		t.Fatalf("NewBedrockProvider 意外报错： %v", err)
	}
	if p.region != "ap-southeast-1" || p.creds.AccessKeyID != "PROFILE_AK" ||
		p.creds.SecretAccessKey != "PROFILE_SK" || p.creds.SessionToken != "PROFILE_TOKEN" {
		t.Fatalf("profile 未正确解析： region=%q creds=%+v", p.region, p.creds)
	}
}

func TestNewFromEnvBedrock(t *testing.T) {
	bedrockTestEnv(t)
	t.Setenv("LLM_PROVIDER", "Bedrock")
	bedrockFixtureCreds(t)
	p, err := NewFromEnv("")
	if err != nil {
		t.Fatalf("NewFromEnv 意外报错： %v", err)
	}
	if _, ok := p.(*BedrockProvider); !ok {
		t.Fatalf("返回类型 %T 不是 *BedrockProvider", p)
	}
	if got := DefaultModelFromEnv(); got != DefaultBedrockModel {
		t.Fatalf("LLM_PROVIDER=bedrock 时默认模型 = %q, 期望 %q", got, DefaultBedrockModel)
	}
}

func TestConvertBedrockMessages(t *testing.T) {
	msgs := []schema.Message{
		{Role: schema.RoleSystem, Content: "policy"},
		{Role: schema.RoleSystem, Content: "style"},
		{Role: schema.RoleUser, Content: "hello"},
		{Role: schema.RoleAssistant, Content: "calling", ToolCalls: []schema.ToolCall{
			{ID: "t1", Name: "read_file", Arguments: json.RawMessage(`{"path":"a"}`)},
			{ID: "t2", Name: "bash", Arguments: json.RawMessage(`not-json`)},
		}},
		{Role: schema.RoleUser, ToolCallID: "t1", Content: "ok"},
		{Role: schema.RoleUser, ToolCallID: "t2", Content: "boom", IsError: true},
	}

	system := convertBedrockSystem(msgs)
	if len(system) != 1 || system[0].Text != "policy\n\nstyle" {
		t.Fatalf("system = %+v", system)
	}

	out := convertBedrockMessages(msgs)
	if len(out) != 3 {
		t.Fatalf("messages = %d, 期望 3（user / assistant / 合并后的 user）", len(out))
	}
	if out[0].Role != "user" || out[0].Content[0].Text == nil || *out[0].Content[0].Text != "hello" {
		t.Errorf("第一条消息不正确： %+v", out[0])
	}
	if out[1].Role != "assistant" || len(out[1].Content) != 3 {
		t.Fatalf("assistant 消息应包含文本 + 两个 toolUse: %+v", out[1])
	}
	if string(out[1].Content[2].ToolUse.Input) != "{}" {
		t.Errorf("非法工具参数应回退 {}，实际 %s", out[1].Content[2].ToolUse.Input)
	}
	// 两个并行工具结果必须合并进同一条 user 消息，Converse 不接受连续同角色消息。
	if out[2].Role != "user" || len(out[2].Content) != 2 {
		t.Fatalf("工具结果应合并： %+v", out[2])
	}
	if out[2].Content[0].ToolResult.Status != "success" || out[2].Content[1].ToolResult.Status != "error" {
		t.Errorf("toolResult status 不正确： %+v", out[2].Content)
	}
}

func TestConvertBedrockTools(t *testing.T) {
	tools := convertBedrockTools([]schema.ToolDefinition{
		{Name: "lookup", Description: "find", InputSchema: map[string]any{"type": "object", "properties": map[string]any{"id": map[string]any{"type": "string"}}}},
		{Name: "noargs"},
	})
	if len(tools) != 2 || tools[0].ToolSpec.Name != "lookup" || tools[0].ToolSpec.Description != "find" {
		t.Fatalf("tools = %+v", tools)
	}
	if tools[1].ToolSpec.InputSchema == nil {
		t.Fatal("无 schema 工具也应生成空 object schema")
	}
	// 显式传入 nil 工具列表时不生成 toolConfig。
	if body, err := (&BedrockProvider{maxTokens: 1}).buildRequest(nil, nil); err != nil ||
		bytes.Contains(body, []byte(`"toolConfig"`)) {
		t.Fatalf("nil 工具不应出现在请求体： %s %v", body, err)
	}
}

// TestSignAWSRequest 校验 SigV4 签名对同一输入可复现，且凭证派生（session token）
// 会改变 SignedHeaders。使用固定时间避免依赖真实时钟。
func TestSignAWSRequest(t *testing.T) {
	creds := awsCredentials{AccessKeyID: "AKIDEXAMPLE", SecretAccessKey: "SECRET"}
	body := []byte(`{"messages":[]}`)
	now := time.Date(2026, 12, 22, 8, 0, 0, 0, time.UTC)

	sign := func(c awsCredentials) *http.Request {
		req, err := http.NewRequest(http.MethodPost, "https://bedrock-runtime.us-east-1.amazonaws.com/model/m/converse", bytes.NewReader(body))
		if err != nil {
			t.Fatal(err)
		}
		signAWSRequest(req, body, c, "us-east-1", bedrockService, now)
		return req
	}

	first := sign(creds)
	second := sign(creds)
	if first.Header.Get("Authorization") != second.Header.Get("Authorization") {
		t.Fatal("相同输入应产生相同签名")
	}
	auth := first.Header.Get("Authorization")
	if !strings.HasPrefix(auth, "AWS4-HMAC-SHA256 Credential=AKIDEXAMPLE/20261222/us-east-1/bedrock/aws4_request, SignedHeaders=host;x-amz-content-sha256;x-amz-date, Signature=") {
		t.Fatalf("Authorization 格式不正确： %s", auth)
	}
	if first.Header.Get("X-Amz-Date") != "20261222T080000Z" {
		t.Errorf("X-Amz-Date = %s", first.Header.Get("X-Amz-Date"))
	}
	if first.Header.Get("X-Amz-Content-Sha256") != sha256Hex(body) {
		t.Error("payload hash 不正确")
	}

	withToken := sign(awsCredentials{AccessKeyID: "AKIDEXAMPLE", SecretAccessKey: "SECRET", SessionToken: "TOKEN"})
	if !strings.Contains(withToken.Header.Get("Authorization"), "host;x-amz-content-sha256;x-amz-date;x-amz-security-token") {
		t.Errorf("临时凭证应签名 security token: %s", withToken.Header.Get("Authorization"))
	}
	if withToken.Header.Get("X-Amz-Security-Token") != "TOKEN" {
		t.Error("缺少 X-Amz-Security-Token 头")
	}
}

// TestSignAWSRequestKnownAnswer 对照一个独立实现的 SigV4 向量（Python 按 AWS
// 文档算法单独计算），模型 ID 含 ":"：线路路径是 %3A，规范 URI 必须是 %253A。
func TestSignAWSRequestKnownAnswer(t *testing.T) {
	creds := awsCredentials{AccessKeyID: "AKIDEXAMPLE", SecretAccessKey: "wJalrXUtnFEMI/K7MDENG+bPxRfiCYEXAMPLEKEY"}
	body := []byte(`{"messages":[{"content":[{"text":"hi"}],"role":"user"}]}`)
	now := time.Date(2026, 12, 22, 9, 0, 0, 0, time.UTC)
	req, err := http.NewRequest(http.MethodPost,
		"https://bedrock-runtime.us-east-1.amazonaws.com/model/us.anthropic.claude-sonnet-4-6-v1:0/converse",
		bytes.NewReader(body))
	if err != nil {
		t.Fatal(err)
	}
	signAWSRequest(req, body, creds, "us-east-1", bedrockService, now)

	want := "AWS4-HMAC-SHA256 Credential=AKIDEXAMPLE/20261222/us-east-1/bedrock/aws4_request, " +
		"SignedHeaders=host;x-amz-content-sha256;x-amz-date, " +
		"Signature=28794422123a9eae192878c624e9d4697c2f7535ffeca50d02a5b3f8c563b954"
	if got := req.Header.Get("Authorization"); got != want {
		t.Fatalf("Authorization =\n  %s\nwant\n  %s", got, want)
	}
	// 规范 URI 重新编码线路上实际出现的字符：字面的 ":" 变成 %3A。
	canonical := &url.URL{Path: "/model/us.anthropic.claude-sonnet-4-6-v1:0/converse"}
	if got := canonicalURI(canonical); got != "/model/us.anthropic.claude-sonnet-4-6-v1%3A0/converse" {
		t.Errorf("canonicalURI = %s", got)
	}
	// Path 里是字面的 "%3A" 字符序列（"%" 本身也要编码为 %25），所以得到 %25253A。
	literalPercent := &url.URL{Path: "/model/a%3A0/converse"}
	if got := canonicalURI(literalPercent); got != "/model/a%25253A0/converse" {
		t.Errorf("canonicalURI on a path containing literal %%3A = %s", got)
	}
}

func TestBedrockGenerateWireProtocol(t *testing.T) {
	bedrockTestEnv(t)
	bedrockFixtureCreds(t)

	var gotPath, gotAuth, gotAccept string
	var gotBody map[string]any
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotPath = r.URL.Path
		gotAuth = r.Header.Get("Authorization")
		gotAccept = r.Header.Get("Accept")
		raw, _ := io.ReadAll(r.Body)
		_ = json.Unmarshal(raw, &gotBody)
		w.Header().Set("Content-Type", "application/json")
		_, _ = io.WriteString(w, `{"output":{"message":{"role":"assistant","content":[
			{"text":"Checking"},
			{"toolUse":{"toolUseId":"tu-1","name":"lookup","input":{"id":7}}}]}},
			"stopReason":"tool_use","usage":{"inputTokens":11,"outputTokens":6,"totalTokens":17}}`)
	}))
	defer srv.Close()
	t.Setenv("BEDROCK_BASE_URL", srv.URL)

	p, err := NewBedrockProvider("anthropic.claude-sonnet-4-6-v1:0", WithBedrockMaxTokens(2048), WithBedrockThinking(100))
	if err != nil {
		t.Fatal(err)
	}
	msg, usage, err := p.Generate(context.Background(), []schema.Message{
		{Role: schema.RoleSystem, Content: "sys"},
		{Role: schema.RoleUser, Content: "hi"},
	}, []schema.ToolDefinition{{Name: "lookup", InputSchema: map[string]any{"type": "object"}}})
	if err != nil {
		t.Fatalf("Generate 失败： %v", err)
	}

	if gotPath != "/model/anthropic.claude-sonnet-4-6-v1:0/converse" {
		t.Errorf("path = %q", gotPath)
	}
	if !strings.HasPrefix(gotAuth, "AWS4-HMAC-SHA256 Credential=AKIDEXAMPLE/") {
		t.Errorf("Authorization = %q", gotAuth)
	}
	if gotAccept != "application/json" {
		t.Errorf("Accept = %q", gotAccept)
	}
	if gotBody["inferenceConfig"].(map[string]any)["maxTokens"].(float64) != 2048 {
		t.Errorf("maxTokens 未透传： %v", gotBody["inferenceConfig"])
	}
	// 小于 1024 的 thinking 预算会被提升到 1024。
	if got := gotBody["additionalModelRequestFields"].(map[string]any)["thinking"].(map[string]any)["budget_tokens"].(float64); got != 1024 {
		t.Errorf("thinking budget = %v, 期望 1024", got)
	}
	if gotBody["system"].([]any)[0].(map[string]any)["text"] != "sys" {
		t.Errorf("system 转换不正确： %v", gotBody["system"])
	}
	if gotBody["toolConfig"].(map[string]any)["tools"].([]any)[0].(map[string]any)["toolSpec"].(map[string]any)["name"] != "lookup" {
		t.Errorf("toolConfig 不正确： %v", gotBody["toolConfig"])
	}

	if msg.Content != "Checking" || len(msg.ToolCalls) != 1 {
		t.Fatalf("message = %+v", msg)
	}
	if call := msg.ToolCalls[0]; call.ID != "tu-1" || call.Name != "lookup" || string(call.Arguments) != `{"id":7}` {
		t.Errorf("tool call = %+v", call)
	}
	if usage == nil || usage.InputTokens != 11 || usage.OutputTokens != 6 {
		t.Errorf("usage = %+v", usage)
	}
}

func TestBedrockGenerateErrorHandling(t *testing.T) {
	bedrockTestEnv(t)
	bedrockFixtureCreds(t)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusForbidden)
		_, _ = io.WriteString(w, `{"message":"The security token included in the request is invalid."}`)
	}))
	defer srv.Close()
	t.Setenv("BEDROCK_BASE_URL", srv.URL)

	p, err := NewBedrockProvider("amazon.nova-pro-v1:0")
	if err != nil {
		t.Fatal(err)
	}
	_, _, err = p.Generate(context.Background(), []schema.Message{{Role: schema.RoleUser, Content: "hi"}}, nil)
	if err == nil || !strings.Contains(err.Error(), "403") || !strings.Contains(err.Error(), "security token") {
		t.Fatalf("期望携带状态码与错误体的错误，实际 %v", err)
	}
}

// eventStreamFrame 按 AWS Event Stream 规范编码一个帧，供流式测试构造响应。
func eventStreamFrame(headers map[string]string, payload []byte) []byte {
	var headerBytes bytes.Buffer
	for name, value := range headers {
		headerBytes.WriteByte(byte(len(name)))
		headerBytes.WriteString(name)
		headerBytes.WriteByte(7) // 字符串类型
		_ = binary.Write(&headerBytes, binary.BigEndian, uint16(len(value)))
		headerBytes.WriteString(value)
	}
	totalLen := eventStreamPreludeLen + headerBytes.Len() + len(payload) + eventStreamCRCLen
	var buf bytes.Buffer
	_ = binary.Write(&buf, binary.BigEndian, uint32(totalLen))
	_ = binary.Write(&buf, binary.BigEndian, uint32(headerBytes.Len()))
	_ = binary.Write(&buf, binary.BigEndian, uint32(0)) // prelude CRC（解码不校验）
	buf.Write(headerBytes.Bytes())
	buf.Write(payload)
	_ = binary.Write(&buf, binary.BigEndian, uint32(0)) // message CRC（解码不校验）
	return buf.Bytes()
}

func TestBedrockStreamWireProtocol(t *testing.T) {
	bedrockTestEnv(t)
	bedrockFixtureCreds(t)

	var gotPath string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotPath = r.URL.Path
		w.Header().Set("Content-Type", "application/vnd.amazon.eventstream")
		frames := [][]byte{
			eventStreamFrame(map[string]string{":message-type": "event", ":event-type": "messageStart"}, []byte(`{"role":"assistant"}`)),
			eventStreamFrame(map[string]string{":message-type": "event", ":event-type": "contentBlockStart"}, []byte(`{"contentBlockIndex":0,"start":{"toolUse":{"toolUseId":"tu-9","name":"lookup"}}}`)),
			eventStreamFrame(map[string]string{":message-type": "event", ":event-type": "contentBlockDelta"}, []byte(`{"contentBlockIndex":0,"delta":{"toolUse":{"input":"{\"id\":"}}}`)),
			eventStreamFrame(map[string]string{":message-type": "event", ":event-type": "contentBlockDelta"}, []byte(`{"contentBlockIndex":0,"delta":{"toolUse":{"input":"7}"}}}`)),
			eventStreamFrame(map[string]string{":message-type": "event", ":event-type": "contentBlockDelta"}, []byte(`{"contentBlockIndex":1,"delta":{"text":"Thinking "}}`)),
			eventStreamFrame(map[string]string{":message-type": "event", ":event-type": "contentBlockDelta"}, []byte(`{"contentBlockIndex":1,"delta":{"reasoningContent":{"text":"step"}}}`)),
			eventStreamFrame(map[string]string{":message-type": "event", ":event-type": "contentBlockDelta"}, []byte(`{"contentBlockIndex":1,"delta":{"text":"done"}}`)),
			eventStreamFrame(map[string]string{":message-type": "event", ":event-type": "contentBlockStop"}, []byte(`{"contentBlockIndex":1}`)),
			eventStreamFrame(map[string]string{":message-type": "event", ":event-type": "messageStop"}, []byte(`{"stopReason":"tool_use"}`)),
			eventStreamFrame(map[string]string{":message-type": "event", ":event-type": "metadata"}, []byte(`{"usage":{"inputTokens":21,"outputTokens":9,"totalTokens":30}}`)),
		}
		for _, f := range frames {
			if _, err := w.Write(f); err != nil {
				return
			}
		}
	}))
	defer srv.Close()
	t.Setenv("BEDROCK_BASE_URL", srv.URL)

	p, err := NewBedrockProvider("amazon.nova-pro-v1:0")
	if err != nil {
		t.Fatal(err)
	}
	stream, err := p.GenerateStream(context.Background(), []schema.Message{{Role: schema.RoleUser, Content: "hi"}}, nil)
	if err != nil {
		t.Fatal(err)
	}

	var text, thinking strings.Builder
	var done schema.StreamChunk
	for chunk := range stream {
		switch chunk.Type {
		case schema.StreamChunkTextDelta:
			text.WriteString(chunk.Delta)
		case schema.StreamChunkThinkingDelta:
			thinking.WriteString(chunk.Delta)
		case schema.StreamChunkDone:
			done = chunk
		default:
			t.Fatalf("意外的事件 %q (%s)", chunk.Type, chunk.Error)
		}
	}

	if gotPath != "/model/amazon.nova-pro-v1:0/converse-stream" {
		t.Errorf("path = %q", gotPath)
	}
	if text.String() != "Thinking done" || thinking.String() != "step" {
		t.Errorf("text = %q thinking = %q", text.String(), thinking.String())
	}
	if done.Message == nil || done.Message.Content != "Thinking done" || len(done.Message.ToolCalls) != 1 {
		t.Fatalf("done = %+v", done.Message)
	}
	if call := done.Message.ToolCalls[0]; call.ID != "tu-9" || string(call.Arguments) != `{"id":7}` {
		t.Errorf("tool call = %+v", call)
	}
	if done.Usage == nil || done.Usage.InputTokens != 21 || done.Usage.OutputTokens != 9 {
		t.Errorf("usage = %+v", done.Usage)
	}
}

func TestBedrockStreamException(t *testing.T) {
	bedrockTestEnv(t)
	bedrockFixtureCreds(t)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/vnd.amazon.eventstream")
		_, _ = w.Write(eventStreamFrame(map[string]string{
			":message-type":   "exception",
			":exception-type": "throttlingException",
			":error-message":  "Too many requests",
		}, []byte(`{}`)))
	}))
	defer srv.Close()
	t.Setenv("BEDROCK_BASE_URL", srv.URL)

	p, err := NewBedrockProvider("amazon.nova-pro-v1:0")
	if err != nil {
		t.Fatal(err)
	}
	stream, err := p.GenerateStream(context.Background(), []schema.Message{{Role: schema.RoleUser, Content: "hi"}}, nil)
	if err != nil {
		t.Fatal(err)
	}
	var gotErr string
	for chunk := range stream {
		if chunk.Type == schema.StreamChunkError {
			gotErr = chunk.Error
		}
	}
	if !strings.Contains(gotErr, "throttlingException") || !strings.Contains(gotErr, "Too many requests") {
		t.Fatalf("期望携带异常类型与消息的错误，实际 %q", gotErr)
	}
}

func TestReadEventStreamTruncated(t *testing.T) {
	frame := eventStreamFrame(map[string]string{":message-type": "event", ":event-type": "messageStop"}, []byte(`{}`))
	err := readEventStream(bytes.NewReader(frame[:len(frame)-6]), func(string, []byte) error { return nil })
	if err == nil {
		t.Fatal("截断的事件帧应返回错误")
	}
}

func TestParseINISection(t *testing.T) {
	path := filepath.Join(t.TempDir(), "credentials")
	content := "# comment\n[default]\naws_access_key_id = DEF\n\n[dev]\naws_access_key_id=DEV\naws_secret_access_key = S3\n"
	if err := os.WriteFile(path, []byte(content), 0o600); err != nil {
		t.Fatal(err)
	}
	if got := parseINISection(path, "dev"); got["aws_access_key_id"] != "DEV" || got["aws_secret_access_key"] != "S3" {
		t.Errorf("dev = %v", got)
	}
	if got := parseINISection(path, "missing"); len(got) != 0 {
		t.Errorf("missing = %v", got)
	}
}
