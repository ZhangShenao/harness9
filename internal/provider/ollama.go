// Package provider adapts local Ollama servers (https://ollama.com), which expose
// an OpenAI-compatible Chat Completions endpoint under /v1 without an API key.
// It reuses OpenAIProvider with a placeholder key and OLLAMA_BASE_URL override.
package provider

import (
	"os"
	"strings"
)

// DefaultOllamaBaseURL is the local Ollama OpenAI-compatible endpoint (with /v1; SDK appends /chat/completions).
const DefaultOllamaBaseURL = "http://localhost:11434/v1"

// DefaultOllamaModel is the default local chat model ID (Ollama names use a :tag suffix).
const DefaultOllamaModel = "qwen2.5-coder:7b"

// ollamaPlaceholderAPIKey satisfies the OpenAI SDK's non-empty key check; Ollama ignores auth.
const ollamaPlaceholderAPIKey = "ollama"

// NewOllamaProvider creates an OpenAI-compatible Provider for a local Ollama server.
// Reads optional OLLAMA_BASE_URL (defaults to DefaultOllamaBaseURL); no API key is required.
// Omitted from baseURLEnablesReasoning to keep requests minimal; reasoning fields
// are parsed by extractReasoningContent as ThinkingDelta.
func NewOllamaProvider(model string, opts ...OpenAIOption) (*OpenAIProvider, error) {
	baseURL := strings.TrimSpace(os.Getenv("OLLAMA_BASE_URL"))
	if baseURL == "" {
		baseURL = DefaultOllamaBaseURL
	}
	if model = strings.TrimSpace(model); model == "" {
		model = DefaultOllamaModel
	}
	// Do not inherit SDK OPENAI_* defaults so cloud org/project IDs are not sent locally.
	return newChatProvider(ollamaPlaceholderAPIKey, baseURL, model, nil, opts...)
}
