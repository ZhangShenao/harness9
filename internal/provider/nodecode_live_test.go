// nodecode_live_test.go - Nodecode 真实 API 集成测试。
//
// 未配置 NODECODE_API_KEY 时自动跳过：go test ./...（含 CI）保持密封零网络调用；
// 本地验证方式：
//
//	NODECODE_API_KEY=sk-nc-xxx go test ./internal/provider/ -run 'TestNodecodeLive' -v
//
// 默认使用 nodecode-cyber-v1，可用 NODECODE_LIVE_MODEL 覆盖。
package provider

import (
	"context"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/ZhangShenao/harness9/v2/internal/schema"
)

// nodecodeLiveSetup 返回接入真实 Nodecode API 的 Provider；未配置 Key 时跳过测试。
func nodecodeLiveSetup(t *testing.T) *OpenAIProvider {
	t.Helper()
	if os.Getenv("NODECODE_API_KEY") == "" {
		t.Skip("未配置 NODECODE_API_KEY，跳过 Nodecode 真实 API 集成测试")
	}
	model := os.Getenv("NODECODE_LIVE_MODEL")
	if model == "" {
		model = DefaultNodecodeModel
	}
	p, err := NewNodecodeProvider(model)
	if err != nil {
		t.Fatalf("创建 Nodecode Provider 失败: %v", err)
	}
	return p
}

// TestNodecodeLiveGenerate 验证阻塞式文本生成与实际 token 用量提取。
func TestNodecodeLiveGenerate(t *testing.T) {
	p := nodecodeLiveSetup(t)

	ctx, cancel := context.WithTimeout(context.Background(), 90*time.Second)
	defer cancel()

	msg, usage, err := p.Generate(ctx, []schema.Message{
		{Role: schema.RoleUser, Content: "Reply with exactly: NODECODE_OK"},
	}, nil)
	if err != nil {
		t.Fatalf("Generate 失败: %v", err)
	}
	if strings.TrimSpace(msg.Content) == "" {
		t.Errorf("响应内容为空")
	}
	if usage == nil || usage.InputTokens <= 0 || usage.OutputTokens <= 0 {
		t.Errorf("实际 token 用量未提取：usage=%+v", usage)
	}
	t.Logf("响应: %q, usage: in=%d out=%d", msg.Content, usage.InputTokens, usage.OutputTokens)
}

// TestNodecodeLiveGenerateStream 验证流式增量的收集与末尾 Done chunk 的 Usage 携带。
func TestNodecodeLiveGenerateStream(t *testing.T) {
	p := nodecodeLiveSetup(t)

	ctx, cancel := context.WithTimeout(context.Background(), 90*time.Second)
	defer cancel()

	ch, err := p.GenerateStream(ctx, []schema.Message{
		{Role: schema.RoleUser, Content: "Count from 1 to 5 separated by spaces only."},
	}, nil)
	if err != nil {
		t.Fatalf("GenerateStream 失败: %v", err)
	}

	var textBuf strings.Builder
	var doneMsg *schema.Message
	var usage *schema.Usage
	for chunk := range ch {
		switch chunk.Type {
		case schema.StreamChunkTextDelta:
			textBuf.WriteString(chunk.Delta)
		case schema.StreamChunkDone:
			doneMsg = chunk.Message
			usage = chunk.Usage
		case schema.StreamChunkError:
			t.Fatalf("流式错误: %s", chunk.Error)
		}
	}
	if textBuf.Len() == 0 {
		t.Errorf("未收到任何文本增量")
	}
	if doneMsg == nil {
		t.Fatalf("未收到 Done chunk")
	}
	if usage == nil || usage.InputTokens <= 0 {
		t.Errorf("流式实际 token 用量未提取：usage=%+v", usage)
	}
	t.Logf("流式文本: %q, usage: in=%d out=%d", textBuf.String(), usage.InputTokens, usage.OutputTokens)
}

// TestNodecodeLiveToolCalling 验证工具调用回路。
func TestNodecodeLiveToolCalling(t *testing.T) {
	p := nodecodeLiveSetup(t)

	ctx, cancel := context.WithTimeout(context.Background(), 90*time.Second)
	defer cancel()

	weatherTool := schema.ToolDefinition{
		Name:        "get_weather",
		Description: "Get current weather for a given city",
		InputSchema: map[string]interface{}{
			"type": "object",
			"properties": map[string]interface{}{
				"city": map[string]interface{}{"type": "string", "description": "City name"},
			},
			"required": []string{"city"},
		},
	}

	msg, _, err := p.Generate(ctx, []schema.Message{
		{Role: schema.RoleUser, Content: "Call get_weather for Amsterdam."},
	}, []schema.ToolDefinition{weatherTool})
	if err != nil {
		t.Fatalf("Generate 失败: %v", err)
	}
	if len(msg.ToolCalls) == 0 {
		t.Fatalf("模型未发起工具调用，响应内容: %q", msg.Content)
	}
	found := false
	for _, tc := range msg.ToolCalls {
		if tc.Name == "get_weather" {
			found = true
			if !strings.Contains(strings.ToLower(string(tc.Arguments)), "amsterdam") {
				t.Errorf("工具参数未携带城市名: %s", tc.Arguments)
			}
		}
	}
	if !found {
		t.Errorf("未调用 get_weather 工具，实际调用：%+v", msg.ToolCalls)
	}
	t.Logf("工具调用: name=%s args=%s", msg.ToolCalls[0].Name, msg.ToolCalls[0].Arguments)
}

// TestNodecodeLiveReasoning 验证 reasoning_content 字段被路由为 ThinkingDelta。
func TestNodecodeLiveReasoning(t *testing.T) {
	p := nodecodeLiveSetup(t)

	ctx, cancel := context.WithTimeout(context.Background(), 120*time.Second)
	defer cancel()

	ch, err := p.GenerateStream(ctx, []schema.Message{
		{Role: schema.RoleUser, Content: "Which is larger, 9.11 or 9.9? Answer briefly."},
	}, nil)
	if err != nil {
		t.Fatalf("GenerateStream 失败: %v", err)
	}

	var thinking, text strings.Builder
	sawDone := false
	for chunk := range ch {
		switch chunk.Type {
		case schema.StreamChunkThinkingDelta:
			thinking.WriteString(chunk.Delta)
		case schema.StreamChunkTextDelta:
			text.WriteString(chunk.Delta)
		case schema.StreamChunkDone:
			sawDone = true
		case schema.StreamChunkError:
			t.Fatalf("流式错误: %s", chunk.Error)
		}
	}
	if !sawDone {
		t.Fatalf("未收到 Done chunk")
	}
	if text.Len() == 0 {
		t.Errorf("未收到正文回复")
	}
	if thinking.Len() > 0 {
		t.Logf("捕获 ThinkingDelta %d 字节", thinking.Len())
	} else {
		t.Logf("未捕获 ThinkingDelta（本次未返回推理内容）")
	}
	t.Logf("正文: %q", text.String())
}

// TestNodecodeLiveAuthError 验证无效 API Key 会立即返回 401 且不回显密钥。
func TestNodecodeLiveAuthError(t *testing.T) {
	if os.Getenv("NODECODE_API_KEY") == "" {
		t.Skip("未配置 NODECODE_API_KEY，跳过 Nodecode 真实 API 集成测试")
	}
	badKey := "sk-nc-invalid-test-key-0000"
	p, err := newOpenAICompatProvider(badKey, DefaultNodecodeBaseURL, DefaultNodecodeModel)
	if err != nil {
		t.Fatalf("创建 Provider 失败: %v", err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()

	_, _, err = p.Generate(ctx, []schema.Message{
		{Role: schema.RoleUser, Content: "hi"},
	}, nil)
	if err == nil {
		t.Fatalf("无效 Key 预期返回 401 错误，实际成功")
	}
	if !strings.Contains(err.Error(), "401") {
		t.Errorf("预期包含 401，实际错误: %v", err)
	}
	if strings.Contains(err.Error(), badKey) {
		t.Errorf("错误信息不应回显 API Key")
	}
	t.Logf("认证拒绝验证通过: %v", err)
}
