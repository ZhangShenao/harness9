// Package provider - Atlara AI API 适配器。
//
// Atlara（https://atlara.ai）是 local-first 的 OpenAI 兼容 AI API：Atlara 桌面应用在本机运行开源模型，
// 同一套 API（https://api.atlara.ai/v1）也在云端提供这些模型；一个 API Key 即可访问开源模型
// （DeepSeek / GLM / Qwen）以及 Claude、GPT、Gemini（文档：https://cloud.atlara.ai/docs）。
// 本适配器直接复用 OpenAIProvider 的消息转换、流式输出、工具调用与重试逻辑，
// 仅在认证、默认端点与默认模型上读取 ATLARA_* 专属环境变量。
package provider

import (
	"fmt"
	"os"
	"strings"
)

// DefaultAtlaraBaseURL 是 Atlara 官方 OpenAI 兼容端点地址。
// 与 OpenAI 官方约定一致，Base URL 携带 /v1 后缀（SDK 在其后拼接 /chat/completions）。
const DefaultAtlaraBaseURL = "https://api.atlara.ai/v1"

// DefaultAtlaraModel 是 Atlara 上的默认对话模型 ID（支持工具调用；模型 ID 区分大小写）。
const DefaultAtlaraModel = "DeepSeek-V4.1-Flash"

// NewAtlaraProvider 创建指向 Atlara API 的 OpenAI 兼容 Provider。
//
// 环境变量：
//   - ATLARA_API_KEY   必填，Atlara API Key（在 https://cloud.atlara.ai 创建）
//   - ATLARA_BASE_URL  可选，默认 DefaultAtlaraBaseURL（代理或本地测试时覆盖）
//
// 推理内容说明：与 OrcaRouter / Nodecode 相同，不加入 baseURLEnablesReasoning 白名单，
// 保持请求体最小化；端点若返回标准 reasoning_content 字段，仍由 extractReasoningContent 统一提取。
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
