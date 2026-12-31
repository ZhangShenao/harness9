// Package provider - AI API (aiapi.network) adapter.
//
// AI API (https://docs.aiapi.network) is a hosted OpenAI-compatible API that serves models from several labs.
// Model names have no vendor prefix (such as "deepseek-v4.1-flash").
package provider

import (
	"fmt"
	"os"
	"strings"
)

// DefaultAIAPINetworkBaseURL is the AI API root; the SDK appends /chat/completions.
const DefaultAIAPINetworkBaseURL = "https://api.aiapi.network/v1"

// DefaultAIAPINetworkModel is the default model ID, which supports tool calling and streaming.
const DefaultAIAPINetworkModel = "deepseek-v4.1-flash"

// NewAIAPINetworkProvider creates a provider from AI_API_KEY and the optional AI_API_BASE_URL.
// AI_API_KEY is a generic name that may hold a key for another service, so providerFromEnv never detects it:
// this provider is used only with LLM_PROVIDER=aiapi-network.
func NewAIAPINetworkProvider(model string, opts ...OpenAIOption) (*OpenAIProvider, error) {
	key := strings.TrimSpace(os.Getenv("AI_API_KEY"))
	if key == "" {
		return nil, fmt.Errorf("请设置 AI_API_KEY 环境变量")
	}
	baseURL := strings.TrimSpace(os.Getenv("AI_API_BASE_URL"))
	if baseURL == "" {
		baseURL = DefaultAIAPINetworkBaseURL
	}
	if model = strings.TrimSpace(model); model == "" {
		model = DefaultAIAPINetworkModel
	}
	// Do not inherit the SDK's OPENAI_* defaults, so organization and project IDs are not sent to another service.
	return newChatProvider(key, baseURL, model, nil, opts...)
}
