package tools

import (
	"context"
	"encoding/json"
	"fmt"

	"github.com/ZhangShenao/harness9/v2/internal/ltm"
	"github.com/ZhangShenao/harness9/v2/internal/schema"
)

// MemorySearchTool implements BaseTool to perform FTS5 full-text search over
// long-term memory entries.
type MemorySearchTool struct {
	store *ltm.Store
}

// NewMemorySearchTool creates a MemorySearchTool backed by store.
func NewMemorySearchTool(store *ltm.Store) *MemorySearchTool {
	return &MemorySearchTool{store: store}
}

// Name returns the tool identifier "memory_search".
func (t *MemorySearchTool) Name() string { return "memory_search" }

// Definition returns the tool metadata and JSON Schema parameters for memory_search.
func (t *MemorySearchTool) Definition() schema.ToolDefinition {
	return schema.ToolDefinition{
		Name: "memory_search",
		Description: "在跨会话长期记忆中按关键词全文检索。" +
			"当前任务可能涉及用户既有偏好、过去的决策或项目背景时调用，召回相关记忆。",
		InputSchema: map[string]interface{}{
			"type": "object",
			"properties": map[string]interface{}{
				"query": map[string]interface{}{"type": "string", "description": "检索关键词"},
				"limit": map[string]interface{}{"type": "integer", "description": "返回上限，默认 5"},
			},
			"required": []string{"query"},
		},
	}
}

type memorySearchArgs struct {
	Query string `json:"query"`
	Limit int    `json:"limit"`
}

// Execute searches long-term memory and returns matching entries as a JSON
// array (or "[]" when no entries match).
func (t *MemorySearchTool) Execute(ctx context.Context, args json.RawMessage) (string, error) {
	var in memorySearchArgs
	if err := json.Unmarshal(args, &in); err != nil {
		return "", fmt.Errorf("参数解析失败：%w", err)
	}
	entries, err := t.store.Search(ctx, in.Query, in.Limit)
	if err != nil {
		return "", fmt.Errorf("检索记忆失败：%w", err)
	}
	if entries == nil {
		entries = []*ltm.Entry{}
	}
	b, err := json.Marshal(entries)
	if err != nil {
		return "", fmt.Errorf("序列化结果失败：%w", err)
	}
	return string(b), nil
}
