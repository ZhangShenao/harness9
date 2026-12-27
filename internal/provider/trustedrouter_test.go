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

func TestTrustedRouterProviderSelection(t *testing.T) {
	const fallback = "openai/gpt-4o-mini"
	for _, tc := range []struct {
		name, provider, otherKey, wantDefault, wantError string
	}{
		{"only key", "", "", DefaultTrustedRouterModel, ""},
		{"explicit", " TrustedRouter ", "OPENAI_API_KEY", DefaultTrustedRouterModel, ""},
		{"OpenAI first", "", "OPENAI_API_KEY", fallback, "OPENAI_BASE_URL"},
		{"OrcaRouter conflict", "", "ORCAROUTER_API_KEY", fallback, "LLM_PROVIDER"},
		{"Kunavo conflict", "", "KUNAVO_API_KEY", fallback, "LLM_PROVIDER"},
		{"Gemini conflict", "", "GEMINI_API_KEY", fallback, "LLM_PROVIDER"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			clearProviderEnv(t)
			t.Setenv("LLM_PROVIDER", tc.provider)
			t.Setenv("TRUSTEDROUTER_API_KEY", "fixture-only")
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
			if !ok || p.model != DefaultTrustedRouterModel || p.includeReasoning {
				t.Fatal("expected the TrustedRouter default model without include_reasoning")
			}
			if GetModelLimits(p.model).ContextTokens != 1_048_576 {
				t.Fatal("the default model should use its registered context window")
			}
		})
	}
}

func TestNewTrustedRouterProviderRequiresKey(t *testing.T) {
	clearProviderEnv(t)
	t.Setenv("LLM_PROVIDER", "trustedrouter")
	t.Setenv("OPENAI_API_KEY", "other-fixture")
	if _, err := NewFromEnv(""); err == nil || !strings.Contains(err.Error(), "TRUSTEDROUTER_API_KEY") {
		t.Fatal("explicit TrustedRouter selection must require its own key")
	}
}

// 应用名称只随 TrustedRouter 请求发送，且不携带 OPENAI_* 的组织或项目标识。
func TestTrustedRouterRequestHeaders(t *testing.T) {
	for _, tc := range []struct{ provider, envPrefix, wantTitle string }{
		{"trustedrouter", "TRUSTEDROUTER", "harness9"},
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
				if got := gjson.GetBytes(body, "model").String(); got != "anthropic/claude-haiku-5.5" {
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
			p, err := NewFromEnv("anthropic/claude-haiku-5.5")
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
