// Package provider - MartLLM 网关适配器。
//
// MartLLM（https://martllm.com/docs?ref=agent:harness9）是 OpenAI 兼容的模型网关：一个 API Key 即可调用
// 多家厂商的对话模型（同一个 Key 也可调用图片、视频、音乐与语音模型），模型名沿用 vendor 前缀约定
// （如 "deepseek/deepseek-v4-flash"），与 GetModelLimits 的前缀剥离逻辑兼容。
package provider

import (
	"fmt"
	"os"
	"strings"

	"github.com/openai/openai-go/v3/option"
)

// DefaultMartLLMBaseURL 是 MartLLM 的 API 根地址，SDK 会追加 /chat/completions。
const DefaultMartLLMBaseURL = "https://api.martllm.com/v1"

// DefaultMartLLMModel 是支持工具调用和流式输出的默认模型 ID。
const DefaultMartLLMModel = "deepseek/deepseek-v4-flash"

// NewMartLLMProvider 使用 MARTLLM_API_KEY 和可选的 MARTLLM_BASE_URL 创建 Provider。
func NewMartLLMProvider(model string, opts ...OpenAIOption) (*OpenAIProvider, error) {
	key := strings.TrimSpace(os.Getenv("MARTLLM_API_KEY"))
	if key == "" {
		return nil, fmt.Errorf("请设置 MARTLLM_API_KEY 环境变量")
	}
	baseURL := strings.TrimSpace(os.Getenv("MARTLLM_BASE_URL"))
	if baseURL == "" {
		baseURL = DefaultMartLLMBaseURL
	}
	if model = strings.TrimSpace(model); model == "" {
		model = DefaultMartLLMModel
	}
	// 不继承 SDK 的 OPENAI_* 默认选项，避免把组织或项目标识发送给其他服务；X-Title 仅标明应用名称。
	defaults := []option.RequestOption{option.WithHeader("X-Title", "harness9")}
	return newChatProvider(key, baseURL, model, defaults, opts...)
}
