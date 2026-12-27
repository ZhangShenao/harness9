// Package provider - TrustedRouter 网关适配器。
//
// TrustedRouter（https://trustedrouter.com/docs?utm_source=harness9）是 OpenAI 兼容的模型路由网关，
// 网关运行在可远程证明的机密计算环境中；一个 API Key 即可访问多家上游模型，
// 模型名沿用 vendor 前缀约定（如 "deepseek/deepseek-v4-flash"），与 GetModelLimits 的前缀剥离逻辑兼容。
package provider

import (
	"fmt"
	"os"
	"strings"

	"github.com/openai/openai-go/v3/option"
)

// DefaultTrustedRouterBaseURL 是 TrustedRouter 的 API 根地址，SDK 会追加 /chat/completions。
const DefaultTrustedRouterBaseURL = "https://api.trustedrouter.com/v1"

// DefaultTrustedRouterModel 是支持工具调用和流式输出的默认模型 ID。
const DefaultTrustedRouterModel = "deepseek/deepseek-v4-flash"

// NewTrustedRouterProvider 使用 TRUSTEDROUTER_API_KEY 和可选的 TRUSTEDROUTER_BASE_URL 创建 Provider。
func NewTrustedRouterProvider(model string, opts ...OpenAIOption) (*OpenAIProvider, error) {
	key := strings.TrimSpace(os.Getenv("TRUSTEDROUTER_API_KEY"))
	if key == "" {
		return nil, fmt.Errorf("请设置 TRUSTEDROUTER_API_KEY 环境变量")
	}
	baseURL := strings.TrimSpace(os.Getenv("TRUSTEDROUTER_BASE_URL"))
	if baseURL == "" {
		baseURL = DefaultTrustedRouterBaseURL
	}
	if model = strings.TrimSpace(model); model == "" {
		model = DefaultTrustedRouterModel
	}
	// 不继承 SDK 的 OPENAI_* 默认选项，避免把组织或项目标识发送给其他服务；X-Title 仅标明应用名称。
	defaults := []option.RequestOption{option.WithHeader("X-Title", "harness9")}
	return newChatProvider(key, baseURL, model, defaults, opts...)
}
