package tools

import (
	"context"
	"fmt"
	"sync"

	"github.com/ZhangShenao/harness9/v2/internal/schema"
)

// Registry manages tool registration, discovery, and execution.
// The engine interacts with tools solely through this interface, separating
// loop orchestration from tool lifecycle management.
type Registry interface {
	// Register adds a BaseTool implementation to the registry.
	// If a tool with the same name is already registered, it returns an error
	// and leaves the existing tool unchanged.
	Register(tool BaseTool) error

	// GetAvailableTools returns the ToolDefinition slice for all registered
	// tools so the LLM knows which tools it may call.
	GetAvailableTools() []schema.ToolDefinition

	// Execute looks up the tool named in call, invokes it, and returns the
	// wrapped ToolResult containing output or error text.
	Execute(ctx context.Context, call schema.ToolCall) schema.ToolResult
}

// registryImpl is the default map-backed Registry implementation providing
// O(1) lookup by tool name. mu guards concurrent Register writes against
// GetAvailableTools and Execute reads (such as background MCP registration
// alongside the main engine loop).
type registryImpl struct {
	mu    sync.RWMutex
	tools map[string]BaseTool
}

// NewRegistry creates and returns an empty Registry.
func NewRegistry() Registry {
	return &registryImpl{
		tools: make(map[string]BaseTool),
	}
}

// Register adds tool to the registry, returning an error if a tool with the
// same name is already registered.
func (r *registryImpl) Register(tool BaseTool) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	name := tool.Name()
	if _, exists := r.tools[name]; exists {
		return fmt.Errorf("tool %q already registered", name)
	}
	r.tools[name] = tool
	return nil
}

// GetAvailableTools collects and returns the ToolDefinition for every
// registered tool in non-deterministic map iteration order.
func (r *registryImpl) GetAvailableTools() []schema.ToolDefinition {
	r.mu.RLock()
	defer r.mu.RUnlock()
	defs := make([]schema.ToolDefinition, 0, len(r.tools))
	for _, tool := range r.tools {
		defs = append(defs, tool.Definition())
	}
	return defs
}

// Execute finds and invokes the tool requested by call. Missing tools,
// execution errors, and recovered panics are returned as ToolResult values
// with IsError=true so the model can observe the failure and self-correct.
func (r *registryImpl) Execute(ctx context.Context, call schema.ToolCall) (result schema.ToolResult) {
	r.mu.RLock()
	tool, exists := r.tools[call.Name]
	r.mu.RUnlock()
	if !exists {
		errMsg := fmt.Sprintf("Error: 系统中不存在名为 '%s' 的工具。", call.Name)
		return schema.ToolResult{
			ToolCallID: call.ID,
			Output:     errMsg,
			IsError:    true,
		}
	}

	// Recover from panics inside tool implementations (e.g. custom tools or
	// MCP adapters) and convert them into an IsError ToolResult instead of
	// crashing the agent loop.
	defer func() {
		if rec := recover(); rec != nil {
			result = schema.ToolResult{
				ToolCallID: call.ID,
				Output:     fmt.Sprintf("Error: 工具 '%s' 执行时发生 panic: %v", call.Name, rec),
				IsError:    true,
			}
		}
	}()

	var output string
	var err error
	var failed bool
	if bash, ok := tool.(*BashTool); ok {
		output, failed, err = bash.executeWithStatus(ctx, call.Arguments)
	} else {
		output, err = tool.Execute(ctx, call.Arguments)
	}

	if err != nil {
		return schema.ToolResult{
			ToolCallID: call.ID,
			Output:     fmt.Sprintf("Error executing %s: %v", call.Name, err),
			IsError:    true,
		}
	}

	return schema.ToolResult{
		ToolCallID: call.ID,
		Output:     output,
		IsError:    failed,
	}
}
