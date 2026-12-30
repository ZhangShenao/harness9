package tools

import (
	"context"
	"encoding/json"
	"fmt"
	"log"

	"github.com/ZhangShenao/harness9/v2/internal/logfmt"
	"github.com/ZhangShenao/harness9/v2/internal/planning"
	"github.com/ZhangShenao/harness9/v2/internal/schema"
)

// PlanWriteOption configures optional behavior of a PlanWriteTool.
type PlanWriteOption func(*PlanWriteTool)

// WithPlanWriter registers a PlanWriter invoked after each successful write to
// PlanStore. Passing nil is a no-op.
func WithPlanWriter(pw planning.PlanWriter) PlanWriteOption {
	return func(t *PlanWriteTool) { t.planWriter = pw }
}

// PlanWriteTool implements BaseTool to read or update the session's execution
// plan stored in a thread-safe planning.PlanStore. Supplying steps writes the
// plan after anti-cheat validation and started-item merging; omitting steps
// returns the current plan without modification.
type PlanWriteTool struct {
	// store is the session-shared PlanStore injected into the engine and tool.
	store      *planning.PlanStore
	planWriter planning.PlanWriter // optional; nil skips external plan file writes
}

// NewPlanWriteTool creates a PlanWriteTool bound to store. store must not be nil.
func NewPlanWriteTool(store *planning.PlanStore, opts ...PlanWriteOption) *PlanWriteTool {
	t := &PlanWriteTool{store: store}
	for _, opt := range opts {
		opt(t)
	}
	return t
}

// Name returns the tool identifier "plan_write".
func (t *PlanWriteTool) Name() string { return "plan_write" }

// Definition returns the tool metadata and JSON Schema parameters for plan_write.
func (t *PlanWriteTool) Definition() schema.ToolDefinition {
	return schema.ToolDefinition{
		Name: "plan_write",
		Description: "创建或更新当前任务的执行计划（权威状态）。" +
			"提供 steps 数组时更新计划；省略 steps 时读取当前计划。\n" +
			"面对复杂多步任务时，先制定计划再逐步执行：开始某条目前将其标记为 in_progress，" +
			"完成后立即标记为 completed。计划在上下文压缩后依然可见，以计划为准继续执行。\n" +
			"更新时可只提交仍在执行或新增的条目：已开始（in_progress/completed）的条目会自动保留（含原有顺序），无需重复发送；" +
			"若要放弃某个条目，请将其显式标记为 cancelled——省略仅表示裁剪尚未开始的条目。",
		InputSchema: map[string]interface{}{
			"type": "object",
			"properties": map[string]interface{}{
				"steps": map[string]interface{}{
					"type":        "array",
					"description": "计划条目列表（支持部分更新，已完成的条目自动保留）。省略此字段则仅读取当前计划。",
					"items": map[string]interface{}{
						"type": "object",
						"properties": map[string]interface{}{
							"id":      map[string]interface{}{"type": "string"},
							"content": map[string]interface{}{"type": "string"},
							"status": map[string]interface{}{
								"type": "string",
								"enum": []string{"pending", "in_progress", "completed", "cancelled"},
							},
						},
						"required": []string{"id", "content", "status"},
					},
				},
			},
		},
	}
}

// planWriteArgs defines the JSON input payload for plan_write.
// Empty or omitted Steps triggers read mode; non-empty Steps triggers write mode.
type planWriteArgs struct {
	Steps []planning.PlanItem `json:"steps"`
}

// Execute reads or updates the execution plan and returns it as a JSON array
// (always "[]" when empty, never "null").
//
// In write mode, anti-cheat validation rejects cancelled -> completed
// transitions and rejects batches that jump more than one pending or new item
// directly to completed without passing through in_progress. Existing
// in_progress and completed items omitted from incremental updates are
// preserved via mergeWithPreservedCompleted.
func (t *PlanWriteTool) Execute(_ context.Context, args json.RawMessage) (string, error) {
	var input planWriteArgs
	if err := json.Unmarshal(args, &input); err != nil {
		return "", fmt.Errorf("参数解析失败：%w", err)
	}

	var current []planning.PlanItem
	if len(input.Steps) > 0 {
		// Anti-cheat validation against a snapshot of the current plan.
		prev := t.store.Read()
		prevStatus := make(map[string]planning.PlanStatus, len(prev))
		for _, item := range prev {
			prevStatus[item.ID] = item.Status
		}

		var directCompletions int
		for _, item := range input.Steps {
			if item.Status != planning.PlanCompleted {
				// Non-completed transitions do not require validation.
				continue
			}
			prior, exists := prevStatus[item.ID]
			if !exists || prior == planning.PlanPending {
				// Allow at most one direct pending/new -> completed transition per call.
				directCompletions++
				continue
			}
			if prior == planning.PlanCancelled {
				// Cancelled items must be restored to pending or in_progress first.
				return "", fmt.Errorf(
					"计划条目 %q 已取消，不能直接标记为 completed；如需重新执行，请先将其恢复为 pending 或 in_progress。",
					item.ID)
			}
			// in_progress -> completed and completed -> completed are always valid.
		}
		if directCompletions > 1 {
			// Reject bulk direct completions and report the error back to the model.
			return "", fmt.Errorf(
				"不允许在一次调用中将 %d 个计划条目直接标记为 completed（未经 in_progress）。"+
					"请逐一处理：每次仅完成一项实际工作后更新该条目状态。",
				directCompletions)
		}
		current = t.store.Write(mergeWithPreservedCompleted(prev, input.Steps))
		if t.planWriter != nil {
			if err := t.planWriter.Write(current); err != nil {
				log.Print(logfmt.FormatMsg("plan_write", fmt.Sprintf("写入计划文件失败: %v", err)))
			}
		}
	} else {
		// Read mode: return the current snapshot without modifying PlanStore.
		current = t.store.Read()
	}

	// Normalize nil to an empty slice so JSON output is "[]" rather than "null".
	if current == nil {
		current = []planning.PlanItem{}
	}

	b, err := json.Marshal(current)
	if err != nil {
		return "", fmt.Errorf("序列化计划列表失败：%w", err)
	}
	return string(b), nil
}

// mergeWithPreservedCompleted merges newly submitted plan items with the prior
// snapshot, preserving original item order, retaining omitted in_progress and
// completed items, dropping omitted pending and cancelled items, and appending
// brand-new items at the end.
func mergeWithPreservedCompleted(prev, next []planning.PlanItem) []planning.PlanItem {
	nextByID := make(map[string]planning.PlanItem, len(next))
	for _, item := range next {
		if _, exists := nextByID[item.ID]; !exists {
			nextByID[item.ID] = item
		}
	}

	merged := make([]planning.PlanItem, 0, len(prev)+len(next))
	seen := make(map[string]bool, len(prev)+len(next))
	for _, item := range prev {
		if updated, exists := nextByID[item.ID]; exists {
			merged = append(merged, updated)
			seen[item.ID] = true
			continue
		}
		if item.Status == planning.PlanCompleted || item.Status == planning.PlanInProgress {
			merged = append(merged, item)
		}
	}
	for _, item := range next {
		if !seen[item.ID] {
			merged = append(merged, item)
			seen[item.ID] = true
		}
	}
	return merged
}
