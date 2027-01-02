package appservice

import (
	"context"

	"github.com/ZhangShenao/harness9/v2/internal/hooks"
	"github.com/ZhangShenao/harness9/v2/internal/schema"
)

// The registry filters discovery. Reject unexpected calls before the normal
// approval hooks, even if a model replays tools from an earlier session.
type readOnlyHook struct{ hooks.ToolHook }

func canRead(name string) bool {
	switch name {
	case "read_file", "git_status", "git_diff", "list_tree", "use_skill":
		return true
	}
	return false
}

func (h readOnlyHook) BeforeExecute(ctx context.Context, tc schema.ToolCall) (context.Context, hooks.HookDecision, error) {
	if !canRead(tc.Name) {
		return ctx, hooks.Deny("只读模式无法执行 " + tc.Name), nil
	}
	// A standalone Allow marks the call as pre-approved in HookRegistry.
	return h.ToolHook.BeforeExecute(ctx, tc)
}
