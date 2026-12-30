package tools

import (
	"context"
	"encoding/json"
	"fmt"
	"log"

	"github.com/ZhangShenao/harness9/v2/internal/logfmt"
	"github.com/ZhangShenao/harness9/v2/internal/ltm"
	"github.com/ZhangShenao/harness9/v2/internal/schema"
)

// MemoryWriteTool implements BaseTool to add, partially update, or soft-delete
// entries in the long-term memory store and optionally regenerate the MEMORY.md
// precis view.
type MemoryWriteTool struct {
	store  *ltm.Store
	precis *ltm.Precis // optional; nil skips precis regeneration
}

// NewMemoryWriteTool creates a MemoryWriteTool backed by store. precis may be nil.
func NewMemoryWriteTool(store *ltm.Store, precis *ltm.Precis) *MemoryWriteTool {
	return &MemoryWriteTool{store: store, precis: precis}
}

// Name returns the tool identifier "memory_write".
func (t *MemoryWriteTool) Name() string { return "memory_write" }

// Definition returns the tool metadata and JSON Schema parameters for memory_write.
func (t *MemoryWriteTool) Definition() schema.ToolDefinition {
	return schema.ToolDefinition{
		Name: "memory_write",
		Description: "写入跨会话长期记忆。action=add 新增（相同内容自动去重）；" +
			"action=update 按 id 部分更新（仅覆盖提供的字段）；action=remove 按 id 删除。" +
			"用于记住用户偏好、稳定的项目知识、关键决策或可复用技能。",
		InputSchema: map[string]interface{}{
			"type": "object",
			"properties": map[string]interface{}{
				"action":  map[string]interface{}{"type": "string", "enum": []string{"add", "update", "remove"}},
				"id":      map[string]interface{}{"type": "string", "description": "update/remove 时必填"},
				"title":   map[string]interface{}{"type": "string"},
				"content": map[string]interface{}{"type": "string"},
				"category": map[string]interface{}{
					"type": "string",
					"enum": []string{"knowledge", "preference", "task", "skill"},
				},
				"importance": map[string]interface{}{"type": "integer", "description": "0-10"},
				"ttl_days":   map[string]interface{}{"type": "integer", "description": "可选，过期天数；省略=永不过期"},
				"tags":       map[string]interface{}{"type": "array", "items": map[string]interface{}{"type": "string"}},
			},
			"required": []string{"action"},
		},
	}
}

// memoryWriteArgs defines the JSON input payload for memory_write.
type memoryWriteArgs struct {
	Action     string   `json:"action"`
	ID         string   `json:"id"`
	Title      string   `json:"title"`
	Content    string   `json:"content"`
	Category   string   `json:"category"`
	Importance int      `json:"importance"`
	TTLDays    int      `json:"ttl_days"`
	Tags       []string `json:"tags"`
}

// Execute handles add, update, and remove operations on long-term memory and
// returns the resulting entry JSON (or removal status JSON).
func (t *MemoryWriteTool) Execute(ctx context.Context, args json.RawMessage) (string, error) {
	var in memoryWriteArgs
	if err := json.Unmarshal(args, &in); err != nil {
		return "", fmt.Errorf("参数解析失败：%w", err)
	}

	var result string
	switch in.Action {
	case "add":
		if in.Content == "" {
			return "", fmt.Errorf("add 需要非空 content")
		}
		e, err := t.store.Add(ctx, &ltm.Entry{
			Title: in.Title, Content: in.Content, Category: ltm.Category(in.Category),
			Importance: in.Importance, TTLDays: in.TTLDays, Tags: in.Tags,
		})
		if err != nil {
			return "", fmt.Errorf("写入记忆失败：%w", err)
		}
		result = mustJSON(e)
	case "update":
		if in.ID == "" {
			return "", fmt.Errorf("update 需要 id")
		}
		// Partial update: merge only non-zero fields provided by the caller so
		// omitted fields keep their existing values.
		existing, err := t.store.Get(ctx, in.ID)
		if err != nil {
			return "", fmt.Errorf("查询待更新记忆失败：%w", err)
		}
		if in.Title != "" {
			existing.Title = in.Title
		}
		if in.Content != "" {
			existing.Content = in.Content
		}
		if in.Category != "" {
			existing.Category = ltm.Category(in.Category)
		}
		if in.Importance != 0 {
			existing.Importance = in.Importance
		}
		if in.TTLDays != 0 {
			existing.TTLDays = in.TTLDays
		}
		if in.Tags != nil {
			existing.Tags = in.Tags
		}
		if err := t.store.Update(ctx, existing); err != nil {
			return "", fmt.Errorf("更新记忆失败：%w", err)
		}
		result = mustJSON(existing)
	case "remove":
		if in.ID == "" {
			return "", fmt.Errorf("remove 需要 id")
		}
		if err := t.store.SoftDelete(ctx, in.ID); err != nil {
			return "", fmt.Errorf("删除记忆失败：%w", err)
		}
		result = mustJSON(map[string]string{"status": "removed", "id": in.ID})
	default:
		return "", fmt.Errorf("未知 action: %q（应为 add/update/remove）", in.Action)
	}

	// Regenerate the materialized MEMORY.md precis (fail-soft: log errors only).
	if t.precis != nil {
		if err := t.precis.Regenerate(ctx); err != nil {
			log.Print(logfmt.FormatMsg("memory_write", fmt.Sprintf("重建精华失败: %v", err)))
		}
	}
	return result, nil
}

// mustJSON marshals v to JSON, returning "{}" on error.
func mustJSON(v interface{}) string {
	b, err := json.Marshal(v)
	if err != nil {
		return "{}"
	}
	return string(b)
}
