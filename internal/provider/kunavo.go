// Package provider calls models via Kunavo's Chat Completions endpoint.
package provider

import (
	"fmt"
	"os"
	"strings"
)

// DefaultKunavoBaseURL is the Kunavo API root URL; the SDK appends /chat/completions.
const DefaultKunavoBaseURL = "https://api.kunavo.com/v1"

// DefaultKunavoModel is a bare model ID supporting tool calls and streaming.
const DefaultKunavoModel = "claude-haiku-4-5"

// NewKunavoProvider creates a Provider using KUNAVO_API_KEY and optional KUNAVO_BASE_URL.
func NewKunavoProvider(model string, opts ...OpenAIOption) (*OpenAIProvider, error) {
	key := strings.TrimSpace(os.Getenv("KUNAVO_API_KEY"))
	if key == "" {
		return nil, fmt.Errorf("请设置 KUNAVO_API_KEY 环境变量")
	}
	baseURL := strings.TrimSpace(os.Getenv("KUNAVO_BASE_URL"))
	if baseURL == "" {
		baseURL = DefaultKunavoBaseURL
	}
	if model = strings.TrimSpace(model); model == "" {
		model = DefaultKunavoModel
	}
	// Do not inherit SDK OPENAI_* defaults so org/project IDs are not sent to other services.
	return newChatProvider(key, baseURL, model, nil, opts...)
}
