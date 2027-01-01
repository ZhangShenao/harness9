// Package provider - Atlas Cloud gateway adapter.
//
// Atlas Cloud (https://www.atlascloud.ai/docs?utm_source=github&utm_medium=link&utm_campaign=harness9) is an
// OpenAI-compatible model gateway: one API key reaches chat models from several vendors. Model names keep the
// vendor prefix convention (such as "deepseek-ai/deepseek-v4.1-flash"), which works with the prefix stripping
// in GetModelLimits.
package provider

import (
	"fmt"
	"os"
	"strings"
)

// DefaultAtlasCloudBaseURL is the Atlas Cloud API root; the SDK appends /chat/completions.
const DefaultAtlasCloudBaseURL = "https://api.atlascloud.ai/v1"

// DefaultAtlasCloudModel is the default model ID, which supports tool calling and streaming.
const DefaultAtlasCloudModel = "deepseek-ai/deepseek-v4.1-flash"

// NewAtlasCloudProvider creates a provider from ATLASCLOUD_API_KEY and the optional ATLASCLOUD_BASE_URL.
func NewAtlasCloudProvider(model string, opts ...OpenAIOption) (*OpenAIProvider, error) {
	key := strings.TrimSpace(os.Getenv("ATLASCLOUD_API_KEY"))
	if key == "" {
		return nil, fmt.Errorf("请设置 ATLASCLOUD_API_KEY 环境变量")
	}
	baseURL := strings.TrimSpace(os.Getenv("ATLASCLOUD_BASE_URL"))
	if baseURL == "" {
		baseURL = DefaultAtlasCloudBaseURL
	}
	if model = strings.TrimSpace(model); model == "" {
		model = DefaultAtlasCloudModel
	}
	// Do not inherit the SDK's OPENAI_* defaults, so organization and project IDs are not sent to another service.
	return newChatProvider(key, baseURL, model, nil, opts...)
}
