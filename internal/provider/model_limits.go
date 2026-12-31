// Package provider — model_limits: registry and lookup of context windows for known models.
// This file keeps the static knownModels registry with ContextTokens and OutputTokens of the main models.
// GetModelLimits strips the provider prefix (e.g. "openai/gpt-4o" → "gpt-4o") and
// returns a conservative 256K fallback for unknown models (the same policy as HermesAgent).
// The registry is static, so new models have to be added by hand. Last updated: 2026-11.
package provider

import "strings"

// ModelLimits holds the context window and the maximum output tokens of one model.
type ModelLimits struct {
	ContextTokens int
	OutputTokens  int
}

// knownModels holds the context limits of known models, keyed by the bare model name (no provider prefix).
// Sources: OpenAI API docs, Anthropic API docs and the websites of the model providers.
// Last updated: 2026-11.
var knownModels = map[string]ModelLimits{
	// Anthropic Claude 4.x
	"claude-opus-4-7":           {ContextTokens: 200_000, OutputTokens: 32_000},
	"claude-sonnet-4-6":         {ContextTokens: 200_000, OutputTokens: 64_000},
	"claude-haiku-4-5":          {ContextTokens: 200_000, OutputTokens: 8_192},
	"claude-haiku-4-5-20251001": {ContextTokens: 200_000, OutputTokens: 8_192},
	// Anthropic Claude 3.x
	"claude-3-5-sonnet-20241022": {ContextTokens: 200_000, OutputTokens: 8_192},
	"claude-3-5-haiku-20241022":  {ContextTokens: 200_000, OutputTokens: 8_192},
	"claude-3-opus-20240229":     {ContextTokens: 200_000, OutputTokens: 4_096},
	// OpenAI GPT-4.x
	"gpt-4o":       {ContextTokens: 128_000, OutputTokens: 16_384},
	"gpt-4o-mini":  {ContextTokens: 128_000, OutputTokens: 16_384},
	"gpt-4.1":      {ContextTokens: 1_047_576, OutputTokens: 32_768},
	"gpt-4.1-mini": {ContextTokens: 1_047_576, OutputTokens: 32_768},
	"gpt-4.1-nano": {ContextTokens: 1_047_576, OutputTokens: 32_768},
	"gpt-4-turbo":  {ContextTokens: 128_000, OutputTokens: 4_096},
	// OpenAI o-series
	"o3":      {ContextTokens: 200_000, OutputTokens: 100_000},
	"o4-mini": {ContextTokens: 200_000, OutputTokens: 100_000},
	// DeepSeek (checked on the official site in 2026-11: https://api-docs.deepseek.com/zh-cn/.
	// deepseek-flash now serves DeepSeek-V4.1-Flash-1017 under the same name; the old names
	// deepseek-v4-flash / deepseek-v4-flash-vision-exp still work and are served by the new model.
	// The site lists a 1M context and 384K maximum output.)
	"deepseek-flash":               {ContextTokens: 1_048_576, OutputTokens: 393_216},
	"deepseek-v4-pro":              {ContextTokens: 1_048_576, OutputTokens: 393_216},
	"deepseek-v4-flash":            {ContextTokens: 1_048_576, OutputTokens: 393_216},
	"deepseek-v4-flash-vision-exp": {ContextTokens: 1_048_576, OutputTokens: 393_216},
	// Old DeepSeek model names (V3/R1 era, still offered by some gateways)
	"deepseek-v3": {ContextTokens: 64_000, OutputTokens: 8_000},
	"deepseek-r1": {ContextTokens: 64_000, OutputTokens: 8_000},
	// Qwen
	"qwen2.5-72b-instruct": {ContextTokens: 131_072, OutputTokens: 8_192},
	"qwen3-235b-a22b":      {ContextTokens: 131_072, OutputTokens: 8_192},
	// Gemini
	"gemini-2.0-flash": {ContextTokens: 1_048_576, OutputTokens: 8_192},
	"gemini-2.5-pro":   {ContextTokens: 1_048_576, OutputTokens: 65_536},
	"gemini-2.5-flash": {ContextTokens: 1_048_576, OutputTokens: 65_536},
	"gemini-3-pro":     {ContextTokens: 1_048_576, OutputTokens: 65_536},
	// Moonshot Kimi (OpenRouter metadata, measured 2026-09: context 1M / max_completion 943K;
	// OutputTokens uses a conservative 64K, as a single response comes nowhere near the OpenRouter limit)
	"kimi-k3": {ContextTokens: 1_048_576, OutputTokens: 65_536},
	// Nodecode (checked against https://api.nodecode.ai/v1/models metadata: context 1M / max_output 128K)
	"nodecode-cyber-v1": {ContextTokens: 1_048_576, OutputTokens: 131_072},
	// Atlara (checked against https://api.atlara.ai/v1/model-catalogue in 2026-12: context 1,000,000;
	// the catalogue gives no maximum output, so OutputTokens uses a conservative 64K, the same as kimi-k3)
	"DeepSeek-V4.1-Flash": {ContextTokens: 1_000_000, OutputTokens: 65_536},
	// AI API (checked against https://aiapi.network/models/deepseek-v4.1-flash.md in 2026-12: context 1,048,576 / output 384,000)
	"deepseek-v4.1-flash": {ContextTokens: 1_048_576, OutputTokens: 384_000},
	// Common local Ollama models (names carry a :tag, matched by the tag fallback in GetModelLimits).
	// The qwen2.5-coder family officially has a 32K context; llama3.3 has a 128K context and 8K output.
	"qwen2.5-coder": {ContextTokens: 32_768, OutputTokens: 8_192},
	"llama3.3":      {ContextTokens: 131_072, OutputTokens: 8_192},
}

// defaultLimits is used for models missing from knownModels; 256K is a conservative fallback (as in HermesAgent).
var defaultLimits = ModelLimits{ContextTokens: 256_000, OutputTokens: 8_192}

// GetModelLimits returns the context window limits for the given model name.
// The provider prefix is stripped before the lookup (e.g. "openai/gpt-4o" → "gpt-4o"),
// and on a miss an Ollama-style :tag suffix is stripped too (e.g. "qwen2.5-coder:7b" → "qwen2.5-coder").
// Unknown models get the conservative 256K fallback.
func GetModelLimits(modelName string) ModelLimits {
	bare := modelName
	if idx := strings.LastIndex(modelName, "/"); idx >= 0 {
		bare = modelName[idx+1:]
	}
	if limits, ok := knownModels[bare]; ok {
		return limits
	}
	if idx := strings.LastIndex(bare, ":"); idx > 0 {
		if limits, ok := knownModels[bare[:idx]]; ok {
			return limits
		}
	}
	return defaultLimits
}
