// Package provider adapts the Atlara AI API (https://atlara.ai), a local-first
// OpenAI-compatible API served locally and at https://api.atlara.ai/v1
// (docs: https://cloud.atlara.ai/docs). It reuses OpenAIProvider and reads
// ATLARA_* environment variables for auth and endpoint configuration.
package provider

import (
	"fmt"
	"os"
	"strings"
)

// DefaultAtlaraBaseURL is the Atlara OpenAI-compatible endpoint (with /v1; SDK appends /chat/completions).
const DefaultAtlaraBaseURL = "https://api.atlara.ai/v1"

// DefaultAtlaraModel is the default case-sensitive Atlara chat model ID (supports tool calls).
const DefaultAtlaraModel = "DeepSeek-V4.1-Flash"

// NewAtlaraProvider creates an OpenAI-compatible Provider for the Atlara API.
// Uses required ATLARA_API_KEY and optional ATLARA_BASE_URL (defaults to DefaultAtlaraBaseURL).
// Omitted from baseURLEnablesReasoning to keep requests minimal; reasoning_content
// deltas are still parsed by extractReasoningContent.
func NewAtlaraProvider(model string, opts ...OpenAIOption) (*OpenAIProvider, error) {
	apiKey := os.Getenv("ATLARA_API_KEY")
	if apiKey == "" {
		return nil, fmt.Errorf("请设置 ATLARA_API_KEY 环境变量")
	}
	baseURL := os.Getenv("ATLARA_BASE_URL")
	if baseURL == "" {
		baseURL = DefaultAtlaraBaseURL
	}
	if strings.TrimSpace(model) == "" {
		model = DefaultAtlaraModel
	}
	return newOpenAICompatProvider(apiKey, baseURL, model, opts...)
}
