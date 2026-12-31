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

func TestAIAPINetworkProviderSelection(t *testing.T) {
	const fallback = "openai/gpt-4o-mini"
	for _, tc := range []struct {
		name, provider, otherKey, wantDefault, wantError string
	}{
		{"explicit", " AIAPI-Network ", "", DefaultAIAPINetworkModel, ""},
		{"explicit over OpenAI", "aiapi-network", "OPENAI_API_KEY", DefaultAIAPINetworkModel, ""},
		{"key alone is not detected", "", "", fallback, "OPENAI_API_KEY"},
		{"another gateway key is not a conflict", "", "KUNAVO_API_KEY", DefaultKunavoModel, ""},
	} {
		t.Run(tc.name, func(t *testing.T) {
			clearProviderEnv(t)
			t.Setenv("LLM_PROVIDER", tc.provider)
			t.Setenv("AI_API_KEY", "fixture-only")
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
			if !ok || p.model != tc.wantDefault || p.includeReasoning {
				t.Fatalf("expected %s without include_reasoning", tc.wantDefault)
			}
		})
	}
	if GetModelLimits(DefaultAIAPINetworkModel).ContextTokens != 1_048_576 {
		t.Fatal("the default model should use its registered context window")
	}
}

func TestNewAIAPINetworkProviderRequiresKey(t *testing.T) {
	clearProviderEnv(t)
	t.Setenv("LLM_PROVIDER", "aiapi-network")
	t.Setenv("OPENAI_API_KEY", "other-fixture")
	if _, err := NewFromEnv(""); err == nil || !strings.Contains(err.Error(), "AI_API_KEY 环境变量") || strings.Contains(err.Error(), "OPENAI") {
		t.Fatal("explicit AI API selection must require its own key")
	}
}

// 请求只携带自己的 Key，不携带 OPENAI_* 的组织或项目标识。
func TestAIAPINetworkRequestHeaders(t *testing.T) {
	clearProviderEnv(t)
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost || r.URL.Path != "/v1/chat/completions" {
			t.Errorf("unexpected route %s %s", r.Method, r.URL.Path)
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
		if got := gjson.GetBytes(body, "model").String(); got != "glm-5.3-flash" {
			t.Errorf("model = %q", got)
		}
		w.Header().Set("Content-Type", "application/json")
		if _, err := io.WriteString(w, `{"choices":[{"message":{"role":"assistant","content":"OK"}}],"usage":{"prompt_tokens":3,"completion_tokens":1}}`); err != nil {
			t.Error(err)
		}
	}))
	defer server.Close()
	t.Setenv("LLM_PROVIDER", "aiapi-network")
	t.Setenv("AI_API_KEY", "fixture-only")
	t.Setenv("AI_API_BASE_URL", server.URL+"/v1")
	t.Setenv("OPENAI_ORG_ID", "other-org")
	t.Setenv("OPENAI_PROJECT_ID", "other-project")
	t.Setenv("LLM_MAX_RETRIES", "0")
	p, err := NewFromEnv("glm-5.3-flash")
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
}
