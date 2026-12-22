// Package tools defines the BaseTool contract every harness9 built-in and
// user-defined tool implements, together with the tool registry abstraction.
package tools

import (
	"context"
	"encoding/json"

	"github.com/ZhangShenao/harness9/v2/internal/schema"
)

// BaseTool is the core interface every tool must implement.
// A tool supplies a unique name, a JSON Schema parameter definition, and the
// synchronous execution logic. The framework dispatches through this interface
// polymorphically, so the engine never needs to know a tool's concrete type.
type BaseTool interface {
	// Name returns the unique tool identifier the LLM references in a ToolCall,
	// such as "bash", "read_file" or "edit".
	Name() string

	// Definition returns the tool metadata (ToolDefinition): name, description
	// and parameter JSON Schema. It is forwarded to the LLM Provider so the
	// model knows what the tool does and how to format its arguments.
	Definition() schema.ToolDefinition

	// Execute runs the tool. args holds the raw JSON arguments from the LLM;
	// each implementation owns their decoding and validation.
	// It returns the textual output of the execution, or an error message on
	// failure.
	Execute(ctx context.Context, args json.RawMessage) (string, error)
}
