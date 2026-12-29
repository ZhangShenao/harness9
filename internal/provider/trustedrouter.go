// Package provider - adapter for the TrustedRouter gateway.
//
// TrustedRouter (https://trustedrouter.com/docs?utm_source=harness9) is an OpenAI-compatible model routing gateway
// that runs in a remotely attestable confidential computing environment; one API key gives access to many upstreams.
// Model names follow the vendor-prefix convention (e.g. "deepseek/deepseek-v4-flash"), which works with the prefix stripping in GetModelLimits.
package provider

import (
	"fmt"
	"os"
	"strings"

	"github.com/openai/openai-go/v3/option"
)

// DefaultTrustedRouterBaseURL is the API root address of TrustedRouter; the SDK appends /chat/completions.
const DefaultTrustedRouterBaseURL = "https://api.trustedrouter.com/v1"

// DefaultTrustedRouterModel is the default model ID, which supports tool calling and streaming output.
const DefaultTrustedRouterModel = "deepseek/deepseek-v4-flash"

// NewTrustedRouterProvider creates a Provider from TRUSTEDROUTER_API_KEY and the optional TRUSTEDROUTER_BASE_URL.
func NewTrustedRouterProvider(model string, opts ...OpenAIOption) (*OpenAIProvider, error) {
	key := strings.TrimSpace(os.Getenv("TRUSTEDROUTER_API_KEY"))
	if key == "" {
		return nil, fmt.Errorf("请设置 TRUSTEDROUTER_API_KEY 环境变量")
	}
	baseURL := strings.TrimSpace(os.Getenv("TRUSTEDROUTER_BASE_URL"))
	if baseURL == "" {
		baseURL = DefaultTrustedRouterBaseURL
	}
	if model = strings.TrimSpace(model); model == "" {
		model = DefaultTrustedRouterModel
	}
	// The SDK's OPENAI_* defaults are not inherited, so organization or project IDs are not sent to another service; X-Title only names the application.
	defaults := []option.RequestOption{option.WithHeader("X-Title", "harness9")}
	return newChatProvider(key, baseURL, model, defaults, opts...)
}
