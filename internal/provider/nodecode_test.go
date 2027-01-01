// nodecode_test.go - Nodecode Provider 单元测试与本地 HTTP 线协议测试。
// 覆盖环境变量解析、默认 Base URL / 模型、选项透传、NewFromEnv 选择规则与流式解析。
package provider

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/ZhangShenao/harness9/v2/internal/schema"
)

func clearProviderEnv(t *testing.T) {
	t.Helper()
	for _, k := range []string{
		"LLM_PROVIDER",
		"OPENAI_API_KEY",
		"OPENAI_BASE_URL",
		"ORCAROUTER_API_KEY",
		"ORCAROUTER_BASE_URL",
		"NODECODE_API_KEY",
		"NODECODE_BASE_URL",
		"ATLARA_API_KEY",
		"ATLARA_BASE_URL",
		"KUNAVO_API_KEY",
		"KUNAVO_BASE_URL",
		"TRUSTEDROUTER_API_KEY",
		"TRUSTEDROUTER_BASE_URL",
		"MARTLLM_API_KEY",
		"MARTLLM_BASE_URL",
		"ATLASCLOUD_API_KEY",
		"ATLASCLOUD_BASE_URL",
		"AI_API_KEY",
		"AI_API_BASE_URL",
		"OLLAMA_BASE_URL",
		"GEMINI_API_KEY",
		"GEMINI_BASE_URL",
	} {
		t.Setenv(k, "")
	}
}

func TestNewNodecodeProvider(t *testing.T) {
	tests := []struct {
		name               string
		env                map[string]string
		model              string
		opts               []OpenAIOption
		wantErrContains    string
		wantModel          string
		wantIncludeReas    bool
		wantIncludeReasSet bool
	}{
		{
			name:            "缺少 NODECODE_API_KEY 报错",
			env:             map[string]string{},
			model:           DefaultNodecodeModel,
			wantErrContains: "NODECODE_API_KEY",
		},
		{
			name:               "仅配置 Key 时使用默认端点与显式模型",
			env:                map[string]string{"NODECODE_API_KEY": "sk-nc-test"},
			model:              "nodecode-cyber-v1",
			wantModel:          "nodecode-cyber-v1",
			wantIncludeReas:    false,
			wantIncludeReasSet: true,
		},
		{
			name:               "空模型名自动回退到 DefaultNodecodeModel",
			env:                map[string]string{"NODECODE_API_KEY": "sk-nc-test"},
			model:              "",
			wantModel:          DefaultNodecodeModel,
			wantIncludeReas:    false,
			wantIncludeReasSet: true,
		},
		{
			name: "自定义 NODECODE_BASE_URL 覆盖默认值",
			env: map[string]string{
				"NODECODE_API_KEY":  "sk-nc-test",
				"NODECODE_BASE_URL": "https://proxy.example.com/v1",
			},
			model:              "nodecode-cyber-v1",
			wantModel:          "nodecode-cyber-v1",
			wantIncludeReas:    false,
			wantIncludeReasSet: true,
		},
		{
			name:               "WithIncludeReasoning 选项透传生效",
			env:                map[string]string{"NODECODE_API_KEY": "sk-nc-test"},
			model:              "nodecode-cyber-v1",
			opts:               []OpenAIOption{WithIncludeReasoning()},
			wantModel:          "nodecode-cyber-v1",
			wantIncludeReas:    true,
			wantIncludeReasSet: true,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			clearProviderEnv(t)
			for k, v := range tt.env {
				t.Setenv(k, v)
			}

			p, err := NewNodecodeProvider(tt.model, tt.opts...)
			if tt.wantErrContains != "" {
				if err == nil {
					t.Fatalf("期望报错包含 %q，实际成功", tt.wantErrContains)
				}
				if !strings.Contains(err.Error(), tt.wantErrContains) {
					t.Fatalf("错误信息 %q 不包含 %q", err.Error(), tt.wantErrContains)
				}
				return
			}
			if err != nil {
				t.Fatalf("NewNodecodeProvider 意外报错: %v", err)
			}
			if p.model != tt.wantModel {
				t.Errorf("model = %q, 期望 %q", p.model, tt.wantModel)
			}
			if tt.wantIncludeReasSet && p.includeReasoning != tt.wantIncludeReas {
				t.Errorf("includeReasoning = %v, 期望 %v", p.includeReasoning, tt.wantIncludeReas)
			}
		})
	}
}

func TestBaseURLEnablesReasoningNodecode(t *testing.T) {
	if baseURLEnablesReasoning(DefaultNodecodeBaseURL) {
		t.Errorf("Nodecode 默认地址不应启用 include_reasoning（端点原生返回 reasoning_content 字段）")
	}
}

func TestNewFromEnvNodecode(t *testing.T) {
	tests := []struct {
		name            string
		env             map[string]string
		model           string
		wantErrContains string
		wantModel       string
	}{
		{
			name: "显式 LLM_PROVIDER=nodecode 且 Key 就绪",
			env: map[string]string{
				"LLM_PROVIDER":     "nodecode",
				"NODECODE_API_KEY": "sk-nc-test",
			},
			model:     DefaultNodecodeModel,
			wantModel: DefaultNodecodeModel,
		},
		{
			name: "LLM_PROVIDER 大小写不敏感",
			env: map[string]string{
				"LLM_PROVIDER":     "NodeCode",
				"NODECODE_API_KEY": "sk-nc-test",
			},
			model:     DefaultNodecodeModel,
			wantModel: DefaultNodecodeModel,
		},
		{
			name:            "显式 LLM_PROVIDER=nodecode 但缺少 Key",
			env:             map[string]string{"LLM_PROVIDER": "nodecode"},
			model:           DefaultNodecodeModel,
			wantErrContains: "NODECODE_API_KEY",
		},
		{
			name: "显式 LLM_PROVIDER=openai 时忽略 Nodecode Key",
			env: map[string]string{
				"LLM_PROVIDER":     "openai",
				"NODECODE_API_KEY": "sk-nc-test",
				"OPENAI_API_KEY":   "sk-openai-test",
			},
			model:           "openai/gpt-4o-mini",
			wantErrContains: "OPENAI_BASE_URL",
		},
		{
			name: "自动探测：仅有 NODECODE_API_KEY 时走 Nodecode",
			env: map[string]string{
				"NODECODE_API_KEY": "sk-nc-test",
			},
			model:     DefaultNodecodeModel,
			wantModel: DefaultNodecodeModel,
		},
		{
			name: "自动探测：OPENAI 与 Nodecode Key 并存时保持 OPENAI_* 优先",
			env: map[string]string{
				"NODECODE_API_KEY": "sk-nc-test",
				"OPENAI_API_KEY":   "sk-openai-test",
			},
			model:           "openai/gpt-4o-mini",
			wantErrContains: "OPENAI_BASE_URL",
		},
		{
			name: "自动探测：OrcaRouter 与 Nodecode Key 并存时要求显式 LLM_PROVIDER",
			env: map[string]string{
				"ORCAROUTER_API_KEY": "sk-orca-test",
				"NODECODE_API_KEY":   "sk-nc-test",
			},
			model:           DefaultNodecodeModel,
			wantErrContains: "LLM_PROVIDER",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			clearProviderEnv(t)
			for k, v := range tt.env {
				t.Setenv(k, v)
			}

			p, err := NewFromEnv(tt.model)
			if tt.wantErrContains != "" {
				if err == nil {
					t.Fatalf("期望报错包含 %q，实际成功", tt.wantErrContains)
				}
				if !strings.Contains(err.Error(), tt.wantErrContains) {
					t.Fatalf("错误信息 %q 不包含 %q", err.Error(), tt.wantErrContains)
				}
				return
			}
			if err != nil {
				t.Fatalf("NewFromEnv 意外报错: %v", err)
			}
			op, ok := p.(*OpenAIProvider)
			if !ok {
				t.Fatalf("返回类型 %T 不是 *OpenAIProvider", p)
			}
			if op.model != tt.wantModel {
				t.Errorf("model = %q, 期望 %q", op.model, tt.wantModel)
			}
		})
	}
}

func TestDefaultModelFromEnv(t *testing.T) {
	tests := []struct {
		name string
		env  map[string]string
		want string
	}{
		{
			name: "无环境变量时保持 openai/gpt-4o-mini",
			env:  map[string]string{},
			want: "openai/gpt-4o-mini",
		},
		{
			name: "显式 LLM_PROVIDER=nodecode 返回 nodecode-cyber-v1",
			env:  map[string]string{"LLM_PROVIDER": "nodecode"},
			want: DefaultNodecodeModel,
		},
		{
			name: "仅配置 NODECODE_API_KEY 返回 nodecode-cyber-v1",
			env:  map[string]string{"NODECODE_API_KEY": "sk-nc-test"},
			want: DefaultNodecodeModel,
		},
		{
			name: "同时配置 OPENAI_API_KEY 与 NODECODE_API_KEY 保持默认 openai/gpt-4o-mini",
			env: map[string]string{
				"OPENAI_API_KEY":   "sk-openai-test",
				"NODECODE_API_KEY": "sk-nc-test",
			},
			want: "openai/gpt-4o-mini",
		},
		{
			name: "显式 LLM_PROVIDER=orcarouter 保持 openai/gpt-4o-mini",
			env: map[string]string{
				"LLM_PROVIDER":       "orcarouter",
				"ORCAROUTER_API_KEY": "sk-orca-test",
			},
			want: "openai/gpt-4o-mini",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			clearProviderEnv(t)
			for k, v := range tt.env {
				t.Setenv(k, v)
			}
			if got := DefaultModelFromEnv(); got != tt.want {
				t.Errorf("DefaultModelFromEnv() = %q, 期望 %q", got, tt.want)
			}
		})
	}
}

func TestNodecodeStreamWireProtocol(t *testing.T) {
	clearProviderEnv(t)

	var gotAuth string
	var gotPath string
	var gotBody map[string]any

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotAuth = r.Header.Get("Authorization")
		gotPath = r.URL.Path
		raw, _ := io.ReadAll(r.Body)
		_ = json.Unmarshal(raw, &gotBody)

		w.Header().Set("Content-Type", "text/event-stream")
		flusher, _ := w.(http.Flusher)
		chunks := []string{
			`{"id":"cmpl-1","object":"chat.completion.chunk","created":1,"model":"nodecode-cyber-v1","choices":[{"index":0,"delta":{"role":"assistant","reasoning_content":"step 1"},"finish_reason":null}]}`,
			`{"id":"cmpl-1","object":"chat.completion.chunk","created":1,"model":"nodecode-cyber-v1","choices":[{"index":0,"delta":{"content":"hello "},"finish_reason":null}]}`,
			`{"id":"cmpl-1","object":"chat.completion.chunk","created":1,"model":"nodecode-cyber-v1","choices":[{"index":0,"delta":{"content":"world"},"finish_reason":"stop"}]}`,
			`{"id":"cmpl-1","object":"chat.completion.chunk","created":1,"model":"nodecode-cyber-v1","choices":[],"usage":{"prompt_tokens":12,"completion_tokens":5,"total_tokens":17}}`,
		}
		for _, c := range chunks {
			fmt.Fprintf(w, "data: %s\n\n", c)
			if flusher != nil {
				flusher.Flush()
			}
		}
		fmt.Fprint(w, "data: [DONE]\n\n")
	}))
	defer srv.Close()

	t.Setenv("NODECODE_API_KEY", "sk-nc-wire-test")
	t.Setenv("NODECODE_BASE_URL", srv.URL+"/v1")

	p, err := NewFromEnv(DefaultModelFromEnv())
	if err != nil {
		t.Fatalf("NewFromEnv 失败: %v", err)
	}

	ch, err := p.GenerateStream(context.Background(), []schema.Message{
		{Role: schema.RoleUser, Content: "hi"},
	}, nil)
	if err != nil {
		t.Fatalf("GenerateStream 失败: %v", err)
	}

	var thinking, text strings.Builder
	var doneMsg *schema.Message
	var usage *schema.Usage
	for chunk := range ch {
		switch chunk.Type {
		case schema.StreamChunkThinkingDelta:
			thinking.WriteString(chunk.Delta)
		case schema.StreamChunkTextDelta:
			text.WriteString(chunk.Delta)
		case schema.StreamChunkDone:
			doneMsg = chunk.Message
			usage = chunk.Usage
		case schema.StreamChunkError:
			t.Fatalf("流式错误: %s", chunk.Error)
		}
	}

	if gotAuth != "Bearer sk-nc-wire-test" {
		t.Errorf("Authorization = %q, 期望 %q", gotAuth, "Bearer sk-nc-wire-test")
	}
	if gotPath != "/v1/chat/completions" {
		t.Errorf("Path = %q, 期望 /v1/chat/completions", gotPath)
	}
	if gotBody["model"] != DefaultNodecodeModel {
		t.Errorf("request model = %v, 期望 %q", gotBody["model"], DefaultNodecodeModel)
	}
	if _, hasInc := gotBody["include_reasoning"]; hasInc {
		t.Errorf("默认请求不应包含 include_reasoning 字段")
	}
	if thinking.String() != "step 1" {
		t.Errorf("thinking = %q, 期望 %q", thinking.String(), "step 1")
	}
	if text.String() != "hello world" {
		t.Errorf("text = %q, 期望 %q", text.String(), "hello world")
	}
	if doneMsg == nil || doneMsg.Content != "hello world" {
		t.Errorf("doneMsg = %+v, 期望内容 hello world", doneMsg)
	}
	if usage == nil || usage.InputTokens != 12 || usage.OutputTokens != 5 {
		t.Errorf("usage = %+v, 期望 {12 5}", usage)
	}
}
