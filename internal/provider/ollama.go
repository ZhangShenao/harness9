// Package provider - Ollama 本地模型适配器。
//
// Ollama（https://ollama.com）在本机运行开源模型，并在 /v1 下暴露 OpenAI 兼容的
// Chat Completions 端点（默认 http://localhost:11434/v1），无需 API Key。
// 本适配器直接复用 OpenAIProvider 的消息转换、流式输出、工具调用与重试逻辑，
// 仅在端点、默认模型与认证占位上读取 OLLAMA_* 专属环境变量。
package provider

import (
	"os"
	"strings"
)

// DefaultOllamaBaseURL 是 Ollama 本地服务的 OpenAI 兼容端点地址。
// 与 OpenAI 官方约定一致，Base URL 携带 /v1 后缀（SDK 在其后拼接 /chat/completions）。
const DefaultOllamaBaseURL = "http://localhost:11434/v1"

// DefaultOllamaModel 是默认的本地对话模型 ID（Ollama 模型名带 :tag 后缀）。
const DefaultOllamaModel = "qwen2.5-coder:7b"

// ollamaPlaceholderAPIKey 是发给本地服务的认证占位值。
// Ollama 不校验认证，但 OpenAI SDK 要求 API Key 非空，因此使用固定占位串。
const ollamaPlaceholderAPIKey = "ollama"

// NewOllamaProvider 创建指向本地 Ollama 服务的 OpenAI 兼容 Provider。
//
// 环境变量：
//   - OLLAMA_BASE_URL  可选，默认 DefaultOllamaBaseURL（远程或容器内 Ollama 时覆盖）
//
// 无需 API Key。推理内容说明：Ollama 在 reasoning 字段返回推理内容时，
// 由 extractReasoningContent 统一提取并路由为 ThinkingDelta，因此不加入
// baseURLEnablesReasoning 白名单，保持请求体最小化。
func NewOllamaProvider(model string, opts ...OpenAIOption) (*OpenAIProvider, error) {
	baseURL := strings.TrimSpace(os.Getenv("OLLAMA_BASE_URL"))
	if baseURL == "" {
		baseURL = DefaultOllamaBaseURL
	}
	if model = strings.TrimSpace(model); model == "" {
		model = DefaultOllamaModel
	}
	// 不继承 SDK 的 OPENAI_* 默认选项，避免把云端组织或项目标识发送给本地服务。
	return newChatProvider(ollamaPlaceholderAPIKey, baseURL, model, nil, opts...)
}
