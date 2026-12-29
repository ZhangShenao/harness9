// Package provider - MartLLM gateway adapter.
//
// MartLLM (https://martllm.com/docs?ref=agent:harness9) is an OpenAI-compatible model gateway: one API key reaches
// chat models from several vendors (the same key also reaches image, video, music and speech models). Model names
// keep the vendor prefix convention (such as "deepseek/deepseek-v4-flash"), which works with the prefix stripping
// in GetModelLimits.
package provider

import (
	"fmt"
	"os"
	"strings"

	"github.com/openai/openai-go/v3/option"
)

// DefaultMartLLMBaseURL is the MartLLM API root; the SDK appends /chat/completions.
const DefaultMartLLMBaseURL = "https://api.martllm.com/v1"

// DefaultMartLLMModel is the default model ID, which supports tool calling and streaming.
const DefaultMartLLMModel = "deepseek/deepseek-v4-flash"

// NewMartLLMProvider creates a provider from MARTLLM_API_KEY and the optional MARTLLM_BASE_URL.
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
	// Do not inherit the SDK's OPENAI_* defaults, so organization and project IDs are not sent to another service.
	// X-Title only names the application.
	defaults := []option.RequestOption{option.WithHeader("X-Title", "harness9")}
	return newChatProvider(key, baseURL, model, defaults, opts...)
}
