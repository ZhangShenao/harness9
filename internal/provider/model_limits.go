// Package provider — model_limits：已知模型的上下文窗口注册表与限制查询。
// 本文件维护 knownModels 静态注册表，存储各主流模型的 ContextTokens 和 OutputTokens。
// GetModelLimits 自动剥离 provider 前缀（如 "openai/gpt-4o" → "gpt-4o"），
// 未知模型返回 256K 保守回退值（与 HermesAgent 策略一致）。
// 此注册表是静态的，新模型上线后需手动添加条目。最后更新：2026-11。
package provider

import "strings"

// ModelLimits 存储单个模型的上下文窗口和最大输出 token 数。
type ModelLimits struct {
	ContextTokens int
	OutputTokens  int
}

// knownModels 以裸模型名（不含 provider 前缀）为键，存储已知模型的上下文限制。
// 数据来源：OpenAI API 文档、Anthropic API 文档、各模型 provider 官网。
// 最后更新：2026-11。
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
	// DeepSeek（2026-11 官网核实：https://api-docs.deepseek.com/zh-cn/。
	// deepseek-flash 已升级为 DeepSeek-V4.1-Flash-1017，调用名不变；旧名
	// deepseek-v4-flash / deepseek-v4-flash-vision-exp 仍可调用，由新模型提供服务。
	// 官网标注上下文 1M、最大输出 384K）
	"deepseek-flash":               {ContextTokens: 1_048_576, OutputTokens: 393_216},
	"deepseek-v4-pro":              {ContextTokens: 1_048_576, OutputTokens: 393_216},
	"deepseek-v4-flash":            {ContextTokens: 1_048_576, OutputTokens: 393_216},
	"deepseek-v4-flash-vision-exp": {ContextTokens: 1_048_576, OutputTokens: 393_216},
	// DeepSeek 旧模型名（V3/R1 时代，部分网关仍可用）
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
	// Moonshot Kimi（OpenRouter 元数据，2026-09 实测：context 1M / max_completion 943K，
	// OutputTokens 取保守值 64K——单次响应远用不到 OpenRouter 上限）
	"kimi-k3": {ContextTokens: 1_048_576, OutputTokens: 65_536},
	// Nodecode（https://api.nodecode.ai/v1/models 元数据核实：context 1M / max_output 128K）
	"nodecode-cyber-v1": {ContextTokens: 1_048_576, OutputTokens: 131_072},
	// Atlara（https://api.atlara.ai/v1/model-catalogue 2026-12 核实：context 1,000,000；
	// 目录未给出最大输出，OutputTokens 取保守值 64K，与 kimi-k3 相同）
	"DeepSeek-V4.1-Flash": {ContextTokens: 1_000_000, OutputTokens: 65_536},
	// 本地 Ollama 常见模型（模型名带 :tag，查询时按 GetModelLimits 的标签回退匹配）。
	// qwen2.5-coder 系列官方上下文 32K；llama3.3 为 128K 上下文、8K 输出。
	"qwen2.5-coder": {ContextTokens: 32_768, OutputTokens: 8_192},
	"llama3.3":      {ContextTokens: 131_072, OutputTokens: 8_192},
}

// defaultLimits 用于 knownModels 中未找到的模型，256K 是保守回退值（与 HermesAgent 策略一致）。
var defaultLimits = ModelLimits{ContextTokens: 256_000, OutputTokens: 8_192}

// GetModelLimits 返回指定模型名称的上下文窗口限制。
// 查找前自动剥离 provider 前缀（如 "openai/gpt-4o" → "gpt-4o"），
// 未命中时再剥离 Ollama 风格的 :tag 标签（如 "qwen2.5-coder:7b" → "qwen2.5-coder"）。
// 未知模型返回 256K 保守回退值。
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
