package appservice

import (
	"sort"

	"github.com/ZhangShenao/harness9/v2/internal/mcp"
	"github.com/ZhangShenao/harness9/v2/internal/subagent"
)

// RuntimeInfo describes the active stack, independently of pending preferences.
type RuntimeInfo struct {
	Mode    string                  `json:"mode"`
	Tools   []string                `json:"tools"`
	Servers []mcp.ServerStatus      `json:"servers"`
	Tasks   []subagent.TaskSnapshot `json:"tasks"`
}

func (s *Service) RuntimeInfo() (RuntimeInfo, error) {
	s.mu.Lock()
	stack := s.stack
	s.mu.Unlock()
	if stack == nil {
		return RuntimeInfo{}, ErrNoActiveSession
	}
	info := RuntimeInfo{Mode: permissionModeToString(stack.mode), Tasks: stack.tracker.List()}
	for _, tool := range stack.registry.GetAvailableTools() {
		info.Tools = append(info.Tools, tool.Name)
	}
	sort.Strings(info.Tools)
	if s.shared.mcpMgr != nil {
		info.Servers = s.shared.mcpMgr.Statuses()
		sort.Slice(info.Servers, func(i, j int) bool { return info.Servers[i].Name < info.Servers[j].Name })
	}
	return info, nil
}

type MemoryEntry struct {
	ID       string `json:"id"`
	Title    string `json:"title"`
	Content  string `json:"content"`
	Category string `json:"category,omitempty"`
}

// Memories lists active entries without reinforcing them through Store.Search.
func (s *Service) Memories() ([]MemoryEntry, error) {
	entries, err := s.shared.ltmStore.List(s.ctx, 100)
	if err != nil {
		return nil, err
	}
	result := make([]MemoryEntry, 0, len(entries))
	for _, item := range entries {
		result = append(result, MemoryEntry{ID: item.ID, Title: item.Title, Content: item.Content, Category: string(item.Category)})
	}
	return result, nil
}
