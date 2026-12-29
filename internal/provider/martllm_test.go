package provider

import (
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/tidwall/gjson"

	"github.com/ZhangShenao/harness9/v2/internal/schema"
)

func TestMartLLMProviderSelection(t *testing.T) {
	const fallback = "openai/gpt-4o-mini"
	for _, tc := range []struct {
		name, provider, otherKey, wantDefault, wantError string
	}{
		{"only key", "", "", DefaultMartLLMModel, ""},
		{"explicit", " MartLLM ", "OPENAI_API_KEY", DefaultMartLLMModel, ""},
		{"OpenAI first", "", "OPENAI_API_KEY", fallback, "OPENAI_BASE_URL"},
		{"OrcaRouter conflict", "", "ORCAROUTER_API_KEY", fallback, "LLM_PROVIDER"},
		{"Nodecode conflict", "", "NODECODE_API_KEY", fallback, "LLM_PROVIDER"},
		{"Atlara conflict", "", "ATLARA_API_KEY", fallback, "LLM_PROVIDER"},
		{"Kunavo conflict", "", "KUNAVO_API_KEY", fallback, "LLM_PROVIDER"},
		{"TrustedRouter conflict", "", "TRUSTEDROUTER_API_KEY", fallback, "LLM_PROVIDER"},
		{"Gemini conflict", "", "GEMINI_API_KEY", fallback, "LLM_PROVIDER"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			clearProviderEnv(t)
			t.Setenv("LLM_PROVIDER", tc.provider)
			t.Setenv("MARTLLM_API_KEY", "fixture-only")
			if tc.otherKey != "" {
				t.Setenv(tc.otherKey, "other-fixture")
			}
			if got := DefaultModelFromEnv(); got != tc.wantDefault {
				t.Fatalf("default model = %q, want %q", got, tc.wantDefault)
			}
			llm, err := NewFromEnv("")
			if tc.wantError != "" {
				if err == nil || !strings.Contains(err.Error(), tc.wantError) || strings.Contains(err.Error(), "fixture") {
					t.Fatalf("expected a configuration error mentioning %s without key values", tc.wantError)
				}
				return
			}
			if err != nil {
				t.Fatal(err)
			}
			p, ok := llm.(*OpenAIProvider)
			if !ok || p.model != DefaultMartLLMModel || p.includeReasoning {
				t.Fatal("expected the MartLLM default model without include_reasoning")
			}
			if GetModelLimits(p.model).ContextTokens != 1_048_576 {
				t.Fatal("the default model should use its registered context window")
			}
		})
	}
}

func TestNewMartLLMProviderRequiresKey(t *testing.T) {
	clearProviderEnv(t)
	t.Setenv("LLM_PROVIDER", "martllm")
	t.Setenv("OPENAI_API_KEY", "other-fixture")
	if _, err := NewFromEnv(""); err == nil || !strings.Contains(err.Error(), "MARTLLM_API_KEY") {
		t.Fatal("explicit MartLLM selection must require its own key")
	}
}

// 应用名称只随 MartLLM 请求发送，且不携带 OPENAI_* 的组织或项目标识。
func TestMartLLMRequestHeaders(t *testing.T) {
	for _, tc := range []struct{ provider, envPrefix, wantTitle string }{
		{"martllm", "MARTLLM", "harness9"},
		{"kunavo", "KUNAVO", ""},
	} {
		t.Run(tc.provider, func(t *testing.T) {
			clearProviderEnv(t)
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				if r.Method != http.MethodPost || r.URL.Path != "/v1/chat/completions" {
					t.Errorf("unexpected route %s %s", r.Method, r.URL.Path)
				}
				if got := r.Header.Get("X-Title"); got != tc.wantTitle {
					t.Errorf("X-Title = %q, want %q", got, tc.wantTitle)
				}
				if r.Header.Get("Authorization") != "Bearer fixture-only" ||
					r.Header.Get("OpenAI-Organization") != "" || r.Header.Get("OpenAI-Project") != "" {
					t.Error("unexpected credentials or OpenAI account headers")
				}
				body, err := io.ReadAll(r.Body)
				if err != nil {
					t.Error(err)
					return
				}
				if got := gjson.GetBytes(body, "model").String(); got != "z-ai/glm-5.3" {
					t.Errorf("model = %q", got)
				}
				w.Header().Set("Content-Type", "application/json")
				if _, err := io.WriteString(w, `{"choices":[{"message":{"role":"assistant","content":"OK"}}],"usage":{"prompt_tokens":3,"completion_tokens":1}}`); err != nil {
					t.Error(err)
				}
			}))
			defer server.Close()
			t.Setenv("LLM_PROVIDER", tc.provider)
			t.Setenv(tc.envPrefix+"_API_KEY", "fixture-only")
			t.Setenv(tc.envPrefix+"_BASE_URL", server.URL+"/v1")
			t.Setenv("OPENAI_ORG_ID", "other-org")
			t.Setenv("OPENAI_PROJECT_ID", "other-project")
			t.Setenv("LLM_MAX_RETRIES", "0")
			p, err := NewFromEnv("z-ai/glm-5.3")
			if err != nil {
				t.Fatal(err)
			}
			reply, _, err := p.Generate(t.Context(), []schema.Message{{Role: schema.RoleUser, Content: "hello"}}, nil)
			if err != nil {
				t.Fatal(err)
			}
			if reply == nil || reply.Content != "OK" {
				t.Fatalf("reply = %+v", reply)
			}
		})
	}
}
