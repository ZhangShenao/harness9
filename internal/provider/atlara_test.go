// atlara_test.go - Atlara Provider 单元测试与本地 HTTP 线协议测试。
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

func TestNewAtlaraProvider(t *testing.T) {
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
			name:            "缺少 ATLARA_API_KEY 报错",
			env:             map[string]string{},
			model:           DefaultAtlaraModel,
			wantErrContains: "ATLARA_API_KEY",
		},
		{
			name:               "仅配置 Key 时使用默认端点与显式模型",
			env:                map[string]string{"ATLARA_API_KEY": "sk-atlara-test"},
			model:              "DeepSeek-V4.1-Flash",
			wantModel:          "DeepSeek-V4.1-Flash",
			wantIncludeReas:    false,
			wantIncludeReasSet: true,
		},
		{
			name:               "空模型名自动回退到 DefaultAtlaraModel",
			env:                map[string]string{"ATLARA_API_KEY": "sk-atlara-test"},
			model:              "",
			wantModel:          DefaultAtlaraModel,
			wantIncludeReas:    false,
			wantIncludeReasSet: true,
		},
		{
			name: "自定义 ATLARA_BASE_URL 覆盖默认值",
			env: map[string]string{
				"ATLARA_API_KEY":  "sk-atlara-test",
				"ATLARA_BASE_URL": "https://proxy.example.com/v1",
			},
			model:              "DeepSeek-V4.1-Flash",
			wantModel:          "DeepSeek-V4.1-Flash",
			wantIncludeReas:    false,
			wantIncludeReasSet: true,
		},
		{
			name:               "WithIncludeReasoning 选项透传生效",
			env:                map[string]string{"ATLARA_API_KEY": "sk-atlara-test"},
			model:              "DeepSeek-V4.1-Flash",
			opts:               []OpenAIOption{WithIncludeReasoning()},
			wantModel:          "DeepSeek-V4.1-Flash",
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

			p, err := NewAtlaraProvider(tt.model, tt.opts...)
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
				t.Fatalf("NewAtlaraProvider 意外报错: %v", err)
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

func TestBaseURLEnablesReasoningAtlara(t *testing.T) {
	if baseURLEnablesReasoning(DefaultAtlaraBaseURL) {
		t.Errorf("Atlara 默认地址不应启用 include_reasoning（保持请求体最小化）")
	}
}

func TestNewFromEnvAtlara(t *testing.T) {
	tests := []struct {
		name            string
		env             map[string]string
		model           string
		wantErrContains string
		wantModel       string
	}{
		{
			name: "显式 LLM_PROVIDER=atlara 且 Key 就绪",
			env: map[string]string{
				"LLM_PROVIDER":   "atlara",
				"ATLARA_API_KEY": "sk-atlara-test",
			},
			model:     DefaultAtlaraModel,
			wantModel: DefaultAtlaraModel,
		},
		{
			name: "LLM_PROVIDER 大小写不敏感",
			env: map[string]string{
				"LLM_PROVIDER":   "Atlara",
				"ATLARA_API_KEY": "sk-atlara-test",
			},
			model:     DefaultAtlaraModel,
			wantModel: DefaultAtlaraModel,
		},
		{
			name:            "显式 LLM_PROVIDER=atlara 但缺少 Key",
			env:             map[string]string{"LLM_PROVIDER": "atlara"},
			model:           DefaultAtlaraModel,
			wantErrContains: "ATLARA_API_KEY",
		},
		{
			name: "显式 LLM_PROVIDER=openai 时忽略 Atlara Key",
			env: map[string]string{
				"LLM_PROVIDER":   "openai",
				"ATLARA_API_KEY": "sk-atlara-test",
				"OPENAI_API_KEY": "sk-openai-test",
			},
			model:           "openai/gpt-4o-mini",
			wantErrContains: "OPENAI_BASE_URL",
		},
		{
			name: "自动探测：仅有 ATLARA_API_KEY 时走 Atlara",
			env: map[string]string{
				"ATLARA_API_KEY": "sk-atlara-test",
			},
			model:     DefaultAtlaraModel,
			wantModel: DefaultAtlaraModel,
		},
		{
			name: "自动探测：OPENAI 与 Atlara Key 并存时保持 OPENAI_* 优先",
			env: map[string]string{
				"ATLARA_API_KEY": "sk-atlara-test",
				"OPENAI_API_KEY": "sk-openai-test",
			},
			model:           "openai/gpt-4o-mini",
			wantErrContains: "OPENAI_BASE_URL",
		},
		{
			name: "自动探测：OrcaRouter 与 Atlara Key 并存时要求显式 LLM_PROVIDER",
			env: map[string]string{
				"ORCAROUTER_API_KEY": "sk-orca-test",
				"ATLARA_API_KEY":     "sk-atlara-test",
			},
			model:           DefaultAtlaraModel,
			wantErrContains: "LLM_PROVIDER",
		},
		{
			name: "自动探测：Nodecode 与 Atlara Key 并存时要求显式 LLM_PROVIDER",
			env: map[string]string{
				"NODECODE_API_KEY": "sk-nc-test",
				"ATLARA_API_KEY":   "sk-atlara-test",
			},
			model:           DefaultAtlaraModel,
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

func TestDefaultModelFromEnvAtlara(t *testing.T) {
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
			name: "显式 LLM_PROVIDER=atlara 返回 DeepSeek-V4.1-Flash",
			env:  map[string]string{"LLM_PROVIDER": "atlara"},
			want: DefaultAtlaraModel,
		},
		{
			name: "仅配置 ATLARA_API_KEY 返回 DeepSeek-V4.1-Flash",
			env:  map[string]string{"ATLARA_API_KEY": "sk-atlara-test"},
			want: DefaultAtlaraModel,
		},
		{
			name: "同时配置 OPENAI_API_KEY 与 ATLARA_API_KEY 保持默认 openai/gpt-4o-mini",
			env: map[string]string{
				"OPENAI_API_KEY": "sk-openai-test",
				"ATLARA_API_KEY": "sk-atlara-test",
			},
			want: "openai/gpt-4o-mini",
		},
		{
			name: "同时配置 NODECODE_API_KEY 与 ATLARA_API_KEY 保持默认 openai/gpt-4o-mini",
			env: map[string]string{
				"NODECODE_API_KEY": "sk-nc-test",
				"ATLARA_API_KEY":   "sk-atlara-test",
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

func TestAtlaraStreamWireProtocol(t *testing.T) {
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
			`{"id":"cmpl-1","object":"chat.completion.chunk","created":1,"model":"DeepSeek-V4.1-Flash","choices":[{"index":0,"delta":{"role":"assistant","content":"hello "},"finish_reason":null}]}`,
			`{"id":"cmpl-1","object":"chat.completion.chunk","created":1,"model":"DeepSeek-V4.1-Flash","choices":[{"index":0,"delta":{"content":"world"},"finish_reason":"stop"}]}`,
			`{"id":"cmpl-1","object":"chat.completion.chunk","created":1,"model":"DeepSeek-V4.1-Flash","choices":[],"usage":{"prompt_tokens":12,"completion_tokens":5,"total_tokens":17}}`,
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

	t.Setenv("ATLARA_API_KEY", "sk-atlara-wire-test")
	t.Setenv("ATLARA_BASE_URL", srv.URL+"/v1")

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

	if gotAuth != "Bearer sk-atlara-wire-test" {
		t.Errorf("Authorization = %q, 期望 %q", gotAuth, "Bearer sk-atlara-wire-test")
	}
	if gotPath != "/v1/chat/completions" {
		t.Errorf("Path = %q, 期望 /v1/chat/completions", gotPath)
	}
	if gotBody["model"] != DefaultAtlaraModel {
		t.Errorf("request model = %v, 期望 %q", gotBody["model"], DefaultAtlaraModel)
	}
	if _, hasInc := gotBody["include_reasoning"]; hasInc {
		t.Errorf("默认请求不应包含 include_reasoning 字段")
	}
	if thinking.String() != "" {
		t.Errorf("thinking = %q, 期望为空", thinking.String())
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
