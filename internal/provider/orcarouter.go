// Package provider adapts the OrcaRouter gateway (https://orcarouter.ai), an
// OpenAI-compatible router whose prefixed model names (e.g. "openai/gpt-4o-mini")
// match GetModelLimits. It reuses OpenAIProvider and reads ORCAROUTER_* variables
// for auth and endpoint configuration.
package provider

import (
	"fmt"
	"os"
	"strings"
)

// DefaultOrcaRouterBaseURL is the OrcaRouter OpenAI-compatible endpoint (with /v1; SDK appends /chat/completions).
const DefaultOrcaRouterBaseURL = "https://api.orcarouter.ai/v1"

// NewOrcaRouterProvider creates an OpenAI-compatible Provider for OrcaRouter.
// Uses required ORCAROUTER_API_KEY (sk-orca- prefix) and optional ORCAROUTER_BASE_URL
// (defaults to DefaultOrcaRouterBaseURL). Omitted from baseURLEnablesReasoning to keep
// requests minimal; reasoning/reasoning_content deltas are parsed by extractReasoningContent.
func NewOrcaRouterProvider(model string, opts ...OpenAIOption) (*OpenAIProvider, error) {
	apiKey := os.Getenv("ORCAROUTER_API_KEY")
	if apiKey == "" {
		return nil, fmt.Errorf("请设置 ORCAROUTER_API_KEY 环境变量")
	}
	baseURL := os.Getenv("ORCAROUTER_BASE_URL")
	if baseURL == "" {
		baseURL = DefaultOrcaRouterBaseURL
	}
	return newOpenAICompatProvider(apiKey, baseURL, model, opts...)
}

// providerFromEnv resolves the provider consistently for defaults and endpoints:
// explicit LLM_PROVIDER wins, then OPENAI_API_KEY, then a single configured gateway key.
func providerFromEnv() (string, error) {
	if explicit := strings.ToLower(strings.TrimSpace(os.Getenv("LLM_PROVIDER"))); explicit != "" {
		return explicit, nil
	}
	if os.Getenv("OPENAI_API_KEY") != "" {
		return "openai", nil
	}
	var keys []string
	for _, key := range []string{"ORCAROUTER_API_KEY", "NODECODE_API_KEY", "ATLARA_API_KEY", "KUNAVO_API_KEY", "TRUSTEDROUTER_API_KEY", "MARTLLM_API_KEY", "ATLASCLOUD_API_KEY", "GEMINI_API_KEY"} {
		if os.Getenv(key) != "" {
			keys = append(keys, key)
		}
	}
	switch len(keys) {
	case 0:
		return "openai", nil
	case 1:
		return strings.ToLower(strings.TrimSuffix(keys[0], "_API_KEY")), nil
	default:
		return "", fmt.Errorf("检测到同时配置了 %s，请通过 LLM_PROVIDER 显式指定网关", strings.Join(keys, " 与 "))
	}
}

// NewFromEnv selects and constructs a provider based on environment variables.
func NewFromEnv(model string, opts ...OpenAIOption) (LLMProvider, error) {
	name, err := providerFromEnv()
	if err != nil {
		return nil, err
	}
	switch name {
	case "orcarouter":
		return NewOrcaRouterProvider(model, opts...)
	case "nodecode":
		return NewNodecodeProvider(model, opts...)
	case "atlara":
		return NewAtlaraProvider(model, opts...)
	case "kunavo":
		return NewKunavoProvider(model, opts...)
	case "trustedrouter":
		return NewTrustedRouterProvider(model, opts...)
	case "martllm":
		return NewMartLLMProvider(model, opts...)
	case "atlascloud":
		return NewAtlasCloudProvider(model, opts...)
	case "aiapi-network":
		return NewAIAPINetworkProvider(model, opts...)
	case "ollama":
		return NewOllamaProvider(model, opts...)
	case "bedrock":
		return NewBedrockProvider(model)
	case "gemini":
		// Gemini uses a native REST API rather than OpenAI compatibility, so it ignores OpenAIOption.
		return NewGeminiProvider(model)
	case "openai":
		return NewOpenAIProvider(model, opts...)
	default:
		return nil, fmt.Errorf("未知 LLM_PROVIDER %q：仅支持 openai、orcarouter、nodecode、atlara、kunavo、trustedrouter、martllm、atlascloud、aiapi-network、ollama、bedrock 或 gemini", name)
	}
}
