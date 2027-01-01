// Package provider adapts the Nodecode API (https://nodecode.ai/zero-data-retention),
// a zero-data-retention OpenAI-compatible inference API from Foresight Labs
// (docs: https://nodecode.ai/docs/cyber). It reuses OpenAIProvider and reads
// NODECODE_* environment variables for auth and endpoint configuration.
package provider

import (
	"fmt"
	"os"
	"strings"
)

// DefaultNodecodeBaseURL is the Nodecode OpenAI-compatible endpoint (with /v1; SDK appends /chat/completions).
const DefaultNodecodeBaseURL = "https://api.nodecode.ai/v1"

// DefaultNodecodeModel is the default chat model ID for Nodecode Cyber v1.
const DefaultNodecodeModel = "nodecode-cyber-v1"

// NewNodecodeProvider creates an OpenAI-compatible Provider for the Nodecode API.
// Uses required NODECODE_API_KEY (sk-nc- prefix) and optional NODECODE_BASE_URL
// (defaults to DefaultNodecodeBaseURL). Omitted from baseURLEnablesReasoning because
// reasoning_content deltas are returned natively and parsed by extractReasoningContent.
func NewNodecodeProvider(model string, opts ...OpenAIOption) (*OpenAIProvider, error) {
	apiKey := os.Getenv("NODECODE_API_KEY")
	if apiKey == "" {
		return nil, fmt.Errorf("请设置 NODECODE_API_KEY 环境变量")
	}
	baseURL := os.Getenv("NODECODE_BASE_URL")
	if baseURL == "" {
		baseURL = DefaultNodecodeBaseURL
	}
	if strings.TrimSpace(model) == "" {
		model = DefaultNodecodeModel
	}
	return newOpenAICompatProvider(apiKey, baseURL, model, opts...)
}

// DefaultModelFromEnv returns the default model name when LLM_MODEL is unset.
// On configuration conflicts it keeps the fallback so NewFromEnv reports the error.
func DefaultModelFromEnv() string {
	if name, err := providerFromEnv(); err == nil {
		switch name {
		case "nodecode":
			return DefaultNodecodeModel
		case "atlara":
			return DefaultAtlaraModel
		case "kunavo":
			return DefaultKunavoModel
		case "trustedrouter":
			return DefaultTrustedRouterModel
		case "martllm":
			return DefaultMartLLMModel
		case "atlascloud":
			return DefaultAtlasCloudModel
		case "aiapi-network":
			return DefaultAIAPINetworkModel
		case "ollama":
			return DefaultOllamaModel
		case "bedrock":
			return DefaultBedrockModel
		case "gemini":
			return DefaultGeminiModel
		}
	}
	return "openai/gpt-4o-mini"
}
