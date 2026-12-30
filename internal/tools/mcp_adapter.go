package tools

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"
	"unicode"

	"github.com/ZhangShenao/harness9/v2/internal/schema"
)

// MCPCallerFn is the callback signature used to invoke a remote MCP tool.
type MCPCallerFn func(ctx context.Context, args json.RawMessage) (string, error)

// MCPToolAdapter adapts a remote MCP tool to the BaseTool interface under the
// namespaced identifier mcp__{serverName}__{toolName}.
type MCPToolAdapter struct {
	adapterName string
	def         schema.ToolDefinition
	caller      MCPCallerFn
}

// NewMCPToolAdapter wraps an MCP tool as a BaseTool. serverName and toolName
// are sanitized via SanitizeMCPName to build the registry name
// mcp__{serverName}__{toolName}.
func NewMCPToolAdapter(serverName, toolName, description string, inputSchema json.RawMessage, caller MCPCallerFn) *MCPToolAdapter {
	name := "mcp__" + SanitizeMCPName(serverName) + "__" + SanitizeMCPName(toolName)
	return &MCPToolAdapter{
		adapterName: name,
		def: schema.ToolDefinition{
			Name:        name,
			Description: fmt.Sprintf("[MCP:%s] %s", serverName, description),
			InputSchema: parseInputSchema(inputSchema),
		},
		caller: caller,
	}
}

// Name returns the namespaced tool identifier (mcp__{server}__{tool}).
func (a *MCPToolAdapter) Name() string { return a.adapterName }

// Definition returns the tool metadata and JSON Schema forwarded to the LLM.
func (a *MCPToolAdapter) Definition() schema.ToolDefinition { return a.def }

// Execute invokes the underlying MCP tool via the configured caller closure.
func (a *MCPToolAdapter) Execute(ctx context.Context, args json.RawMessage) (string, error) {
	return a.caller(ctx, args)
}

// SanitizeMCPName replaces non-alphanumeric characters (other than '_') in an
// MCP server or tool name with underscores so the resulting registry name is
// valid and consistent across packages.
func SanitizeMCPName(name string) string {
	var sb strings.Builder
	for _, r := range name {
		if unicode.IsLetter(r) || unicode.IsDigit(r) || r == '_' {
			sb.WriteRune(r)
		} else {
			sb.WriteRune('_')
		}
	}
	return sb.String()
}

// parseInputSchema decodes raw JSON Schema bytes into a map for the LLM
// provider, falling back to an empty object schema on empty or invalid input.
func parseInputSchema(raw json.RawMessage) any {
	if len(raw) == 0 {
		return map[string]any{"type": "object", "properties": map[string]any{}}
	}
	var s map[string]any
	if err := json.Unmarshal(raw, &s); err != nil {
		return map[string]any{"type": "object", "properties": map[string]any{}}
	}
	return s
}
