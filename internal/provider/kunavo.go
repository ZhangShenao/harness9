// Package provider 通过 Kunavo 的 Chat Completions 端点调用模型。
package provider

import (
	"fmt"
	"os"
	"strings"
)

// DefaultKunavoBaseURL 是 Kunavo 的 API 根地址，SDK 会追加 /chat/completions。
const DefaultKunavoBaseURL = "https://api.kunavo.com/v1"

// DefaultKunavoModel 是支持工具调用和流式输出的裸模型 ID。
const DefaultKunavoModel = "claude-haiku-4-5"

// NewKunavoProvider 使用 KUNAVO_API_KEY 和可选的 KUNAVO_BASE_URL 创建 Provider。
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
	// 不继承 SDK 的 OPENAI_* 默认选项，避免把组织或项目标识发送给其他服务。
	return newChatProvider(key, baseURL, model, nil, opts...)
}
