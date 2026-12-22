// ollama_test.go - Ollama Provider 单元测试与本地 HTTP 线协议测试。
// 覆盖环境变量解析、默认 Base URL / 模型、NewFromEnv 选择规则、流式文本 / 工具调用解析与错误处理。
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

func TestNewOllamaProvider(t *testing.T) {
	tests := []struct {
		name               string
		env                map[string]string
		model              string
		opts               []OpenAIOption
		wantModel          string
		wantIncludeReas    bool
		wantIncludeReasSet bool
	}{
		{
			name:               "无环境变量时使用默认端点与显式模型",
			env:                map[string]string{},
			model:              "llama3.3",
			wantModel:          "llama3.3",
			wantIncludeReas:    false,
			wantIncludeReasSet: true,
		},
		{
			name:               "空模型名自动回退到 DefaultOllamaModel",
			env:                map[string]string{},
			model:              "",
			wantModel:          DefaultOllamaModel,
			wantIncludeReas:    false,
			wantIncludeReasSet: true,
		},
		{
			name:               "自定义 OLLAMA_BASE_URL 覆盖默认值",
			env:                map[string]string{"OLLAMA_BASE_URL": "http://gpu-box:11434/v1"},
			model:              "deepseek-r1:8b",
			wantModel:          "deepseek-r1:8b",
			wantIncludeReas:    false,
			wantIncludeReasSet: true,
		},
		{
			name:               "WithIncludeReasoning 选项透传生效",
			env:                map[string]string{},
			model:              "llama3.3",
			opts:               []OpenAIOption{WithIncludeReasoning()},
			wantModel:          "llama3.3",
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

			p, err := NewOllamaProvider(tt.model, tt.opts...)
			if err != nil {
				t.Fatalf("NewOllamaProvider 意外报错: %v", err)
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

func TestOllamaDefaultModelAndSelection(t *testing.T) {
	clearProviderEnv(t)
	if got := DefaultModelFromEnv(); got != "openai/gpt-4o-mini" {
		t.Fatalf("无配置时默认模型 = %q, 期望 openai/gpt-4o-mini", got)
	}

	t.Setenv("LLM_PROVIDER", "Ollama")
	if got := DefaultModelFromEnv(); got != DefaultOllamaModel {
		t.Fatalf("LLM_PROVIDER=ollama 时默认模型 = %q, 期望 %q", got, DefaultOllamaModel)
	}
	p, err := NewFromEnv("")
	if err != nil {
		t.Fatalf("NewFromEnv 意外报错: %v", err)
	}
	op, ok := p.(*OpenAIProvider)
	if !ok || op.model != DefaultOllamaModel {
		t.Fatalf("返回 %T model=%q，期望 *OpenAIProvider 且 model=%q", p, op.model, DefaultOllamaModel)
	}

	// Ollama 无 API Key，不参与自动探测：其他 Provider Key 存在时仍不会被自动选中。
	clearProviderEnv(t)
	t.Setenv("ORCAROUTER_API_KEY", "sk-orca-test")
	if got := DefaultModelFromEnv(); got == DefaultOllamaModel {
		t.Fatalf("Ollama 不应被自动探测选中，实际默认模型 = %q", got)
	}
}

func TestOllamaStreamWireProtocol(t *testing.T) {
	clearProviderEnv(t)

	var gotPath string
	var gotAuth string
	var gotBody map[string]any

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotPath = r.URL.Path
		gotAuth = r.Header.Get("Authorization")
		raw, _ := io.ReadAll(r.Body)
		_ = json.Unmarshal(raw, &gotBody)

		w.Header().Set("Content-Type", "text/event-stream")
		flusher, _ := w.(http.Flusher)
		chunks := []string{
			`{"id":"chatcmpl-1","object":"chat.completion.chunk","created":1,"model":"qwen2.5-coder:7b","choices":[{"index":0,"delta":{"role":"assistant","content":"patching "},"finish_reason":null}]}`,
			`{"id":"chatcmpl-1","object":"chat.completion.chunk","created":1,"model":"qwen2.5-coder:7b","choices":[{"index":0,"delta":{"tool_calls":[{"index":0,"id":"call_1","type":"function","function":{"name":"read_file","arguments":"{\"path\":"}}]}}]}`,
			`{"id":"chatcmpl-1","object":"chat.completion.chunk","created":1,"model":"qwen2.5-coder:7b","choices":[{"index":0,"delta":{"tool_calls":[{"index":0,"function":{"arguments":"\"main.go\"}"}}]},"finish_reason":"tool_calls"}]}`,
			`{"id":"chatcmpl-1","object":"chat.completion.chunk","created":1,"model":"qwen2.5-coder:7b","choices":[],"usage":{"prompt_tokens":21,"completion_tokens":9,"total_tokens":30}}`,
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

	t.Setenv("LLM_PROVIDER", "ollama")
	t.Setenv("OLLAMA_BASE_URL", srv.URL+"/v1")

	p, err := NewFromEnv("")
	if err != nil {
		t.Fatalf("NewFromEnv 失败: %v", err)
	}

	tools := []schema.ToolDefinition{{
		Name:        "read_file",
		Description: "read a file",
		InputSchema: map[string]any{"type": "object"},
	}}
	ch, err := p.GenerateStream(context.Background(), []schema.Message{
		{Role: schema.RoleUser, Content: "read main.go"},
	}, tools)
	if err != nil {
		t.Fatalf("GenerateStream 失败: %v", err)
	}

	var text strings.Builder
	var doneMsg *schema.Message
	var usage *schema.Usage
	for chunk := range ch {
		switch chunk.Type {
		case schema.StreamChunkTextDelta:
			text.WriteString(chunk.Delta)
		case schema.StreamChunkDone:
			doneMsg = chunk.Message
			usage = chunk.Usage
		case schema.StreamChunkError:
			t.Fatalf("流式错误: %s", chunk.Error)
		}
	}

	if gotPath != "/v1/chat/completions" {
		t.Errorf("Path = %q, 期望 /v1/chat/completions", gotPath)
	}
	if gotAuth != "Bearer "+ollamaPlaceholderAPIKey {
		t.Errorf("Authorization = %q, 期望本地占位认证", gotAuth)
	}
	if gotBody["model"] != DefaultOllamaModel {
		t.Errorf("request model = %v, 期望 %q", gotBody["model"], DefaultOllamaModel)
	}
	if _, hasInc := gotBody["include_reasoning"]; hasInc {
		t.Errorf("默认请求不应包含 include_reasoning 字段")
	}
	if tools, ok := gotBody["tools"].([]any); !ok || len(tools) != 1 {
		t.Errorf("请求未携带工具定义: %v", gotBody["tools"])
	} else if fn, ok := tools[0].(map[string]any)["function"].(map[string]any); !ok || fn["name"] != "read_file" {
		t.Errorf("工具定义错误: %v", tools[0])
	}
	if text.String() != "patching " {
		t.Errorf("text = %q, 期望 %q", text.String(), "patching ")
	}
	if doneMsg == nil || len(doneMsg.ToolCalls) != 1 {
		t.Fatalf("doneMsg = %+v, 期望包含 1 个工具调用", doneMsg)
	}
	if call := doneMsg.ToolCalls[0]; call.ID != "call_1" || call.Name != "read_file" || string(call.Arguments) != `{"path":"main.go"}` {
		t.Errorf("工具调用拼装错误: %+v", call)
	}
	if usage == nil || usage.InputTokens != 21 || usage.OutputTokens != 9 {
		t.Errorf("usage = %+v, 期望 {21 9}", usage)
	}
}

func TestOllamaGenerateErrorHandling(t *testing.T) {
	clearProviderEnv(t)

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusInternalServerError)
		fmt.Fprint(w, `{"error":{"message":"model not found"}}`)
	}))
	defer srv.Close()

	t.Setenv("LLM_PROVIDER", "ollama")
	t.Setenv("OLLAMA_BASE_URL", srv.URL+"/v1")
	t.Setenv("LLM_MAX_RETRIES", "0")

	p, err := NewFromEnv("missing-model")
	if err != nil {
		t.Fatalf("NewFromEnv 失败: %v", err)
	}
	if _, _, err := p.Generate(context.Background(), []schema.Message{
		{Role: schema.RoleUser, Content: "hi"},
	}, nil); err == nil || !strings.Contains(err.Error(), "OpenAI 兼容 API 请求失败") {
		t.Fatalf("期望包装后的请求错误，实际: %v", err)
	}
}

func TestGetModelLimitsOllama(t *testing.T) {
	for _, name := range []string{"qwen2.5-coder", "qwen2.5-coder:7b", "ollama/qwen2.5-coder:14b"} {
		limits := GetModelLimits(name)
		if limits.ContextTokens != 32_768 {
			t.Fatalf("GetModelLimits(%q).ContextTokens = %d, 期望 32768", name, limits.ContextTokens)
		}
	}
	if limits := GetModelLimits("llama3.3:70b"); limits.ContextTokens != 131_072 {
		t.Fatalf("GetModelLimits(llama3.3:70b).ContextTokens = %d, 期望 131072", limits.ContextTokens)
	}
	// 未知 tag 仍回退默认值。
	if limits := GetModelLimits("unknown-model:latest"); limits.ContextTokens != 256_000 {
		t.Fatalf("未知模型应回退 256000，实际 %d", limits.ContextTokens)
	}
}
