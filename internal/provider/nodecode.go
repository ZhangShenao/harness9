// Package provider - Nodecode 推理 API 适配器。
//
// Nodecode（https://nodecode.ai/zero-data-retention）是 Foresight Labs（荷兰 / EU）提供的
// 内存零数据留存（ZDR）OpenAI 兼容推理 API（文档：https://nodecode.ai/docs/cyber）。
// 本适配器直接复用 OpenAIProvider 的消息转换、流式输出、工具调用与重试逻辑，
// 仅在认证、默认端点与默认模型上读取 NODECODE_* 专属环境变量。
package provider

import (
	"fmt"
	"os"
	"strings"
)

// DefaultNodecodeBaseURL 是 Nodecode 官方 OpenAI 兼容推理端点地址。
// 与 OpenAI 官方约定一致，Base URL 携带 /v1 后缀（SDK 在其后拼接 /chat/completions）。
const DefaultNodecodeBaseURL = "https://api.nodecode.ai/v1"

// DefaultNodecodeModel 是 Nodecode Cyber v1 的默认对话模型 ID。
const DefaultNodecodeModel = "nodecode-cyber-v1"

// NewNodecodeProvider 创建指向 Nodecode API 的 OpenAI 兼容 Provider。
//
// 环境变量：
//   - NODECODE_API_KEY   必填，Nodecode API Key（sk-nc- 前缀）
//   - NODECODE_BASE_URL  可选，默认 DefaultNodecodeBaseURL（代理或本地测试时覆盖）
//
// 推理内容说明：Nodecode 原生在标准 reasoning_content delta 字段返回推理内容
// （由 extractReasoningContent 统一提取并路由为 ThinkingDelta），
// 因此不加入 baseURLEnablesReasoning 白名单，保持请求体最小化。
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

// DefaultModelFromEnv 返回未设置 LLM_MODEL 时的默认模型名。
// 配置冲突时保留原有回退值，由 NewFromEnv 在构造时报告冲突。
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
