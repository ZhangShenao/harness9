// Package provider — OrcaRouter 网关适配器。
//
// OrcaRouter（https://orcarouter.ai）是类似 OpenRouter 的 OpenAI 兼容模型路由网关：
// 一个 API Key 即可访问多家上游模型（OpenAI / Anthropic / Google / DeepSeek / Qwen 等），
// 模型名沿用 provider 前缀约定（如 "openai/gpt-4o-mini"），与 GetModelLimits 的
// 前缀剥离逻辑天然兼容。因此本适配器直接复用 OpenAIProvider（消息转换、流式、
// 工具调用与重试逻辑完全共享），仅在认证与端点配置上读取 ORCAROUTER_* 专属环境变量。
package provider

import (
	"fmt"
	"os"
	"strings"
)

// DefaultOrcaRouterBaseURL 是 OrcaRouter 官方网关的 OpenAI 兼容端点地址。
// 与 OpenAI 官方约定一致，Base URL 需带 /v1 后缀（SDK 在其后拼接 /chat/completions）。
const DefaultOrcaRouterBaseURL = "https://api.orcarouter.ai/v1"

// NewOrcaRouterProvider 创建指向 OrcaRouter 网关的 OpenAI 兼容 Provider。
//
// 环境变量：
//   - ORCAROUTER_API_KEY   必填，网关 API Key（sk-orca- 前缀）
//   - ORCAROUTER_BASE_URL  可选，默认 DefaultOrcaRouterBaseURL（自建/代理网关时覆盖）
//
// 推理内容说明：OrcaRouter 无需 include_reasoning 标志，即会把上游推理内容放进标准的
// reasoning / reasoning_content delta 字段（由 extractReasoningContent 统一提取并路由为
// ThinkingDelta），因此不加入 baseURLEnablesReasoning 白名单，保持请求体最小化，
// 避免严格校验未知参数的上游因多余字段拒绝请求。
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

// providerFromEnv 让模型默认值与实际端点共享同一套优先级。
// 显式选择优先，其次保留已有的 OpenAI 配置，最后仅在网关 Key 唯一时自动选择。
func providerFromEnv() (string, error) {
	if explicit := strings.ToLower(strings.TrimSpace(os.Getenv("LLM_PROVIDER"))); explicit != "" {
		return explicit, nil
	}
	if os.Getenv("OPENAI_API_KEY") != "" {
		return "openai", nil
	}
	var keys []string
	for _, key := range []string{"ORCAROUTER_API_KEY", "NODECODE_API_KEY", "ATLARA_API_KEY", "KUNAVO_API_KEY", "TRUSTEDROUTER_API_KEY", "GEMINI_API_KEY"} {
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

// NewFromEnv 依据环境变量选择并构建 OpenAI 兼容 Provider。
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
	case "ollama":
		return NewOllamaProvider(model, opts...)
	case "bedrock":
		return NewBedrockProvider(model)
	case "gemini":
		// Gemini 使用原生 REST 协议，不是 OpenAI 兼容端点，因此不接收 OpenAIOption。
		return NewGeminiProvider(model)
	case "openai":
		return NewOpenAIProvider(model, opts...)
	default:
		return nil, fmt.Errorf("未知 LLM_PROVIDER %q：仅支持 openai、orcarouter、nodecode、atlara、kunavo、trustedrouter、ollama、bedrock 或 gemini", name)
	}
}
