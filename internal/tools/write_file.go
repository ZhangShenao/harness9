package tools

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"

	"github.com/ZhangShenao/harness9/v2/internal/sandbox"
	"github.com/ZhangShenao/harness9/v2/internal/schema"
)

// WriteFileTool implements BaseTool for creating or overwriting files within a
// sandboxed workspace directory.
type WriteFileTool struct {
	// workDir is the sandbox root directory that all writes are constrained to.
	workDir string
	// Reserved for routing file I/O through sandbox.Environment when not using
	// a host bind mount.
	env sandbox.Environment
}

// WriteFileOption configures a WriteFileTool.
type WriteFileOption func(*WriteFileTool)

// WriteFileWithEnvironment attaches a sandbox.Environment to WriteFileTool
// (reserved for non-bind-mounted environments).
func WriteFileWithEnvironment(env sandbox.Environment) WriteFileOption {
	return func(t *WriteFileTool) { t.env = env }
}

// NewWriteFileTool creates a WriteFileTool restricted to the cleaned workDir.
func NewWriteFileTool(workDir string, opts ...WriteFileOption) *WriteFileTool {
	t := &WriteFileTool{workDir: filepath.Clean(workDir)}
	for _, opt := range opts {
		opt(t)
	}
	return t
}

// Name returns the tool identifier "write_file".
func (t *WriteFileTool) Name() string {
	return "write_file"
}

// Definition returns the tool metadata and JSON Schema parameters for write_file.
func (t *WriteFileTool) Definition() schema.ToolDefinition {
	return schema.ToolDefinition{
		Name:        t.Name(),
		Description: "创建或覆盖写入一个文件，如果父级目录不存在会自动创建。请提供相对于工作区的相对路径。",
		InputSchema: map[string]interface{}{
			"type": "object",
			"properties": map[string]interface{}{
				"path": map[string]interface{}{
					"type":        "string",
					"description": "要写入的文件路径，如 src/main.go",
				},
				"content": map[string]interface{}{
					"type":        "string",
					"description": "要写入的完整文件内容",
				},
			},
			"required": []string{"path", "content"},
		},
	}
}

// writeFileArgs defines the JSON input payload for write_file.
type writeFileArgs struct {
	Path    string `json:"path"`
	Content string `json:"content"`
}

// Execute validates the target path within workDir, creates missing parent
// directories, and writes the file contents with mode 0644.
func (t *WriteFileTool) Execute(ctx context.Context, args json.RawMessage) (string, error) {
	var input writeFileArgs
	if err := json.Unmarshal(args, &input); err != nil {
		return "", fmt.Errorf("参数解析失败：%w", err)
	}

	// Enforce the workspace boundary to prevent path traversal.
	fullPath, err := safePath(t.workDir, input.Path)
	if err != nil {
		return "", err
	}

	unlock := LockPath(fullPath)
	defer unlock()

	// Automatically create missing parent directories.
	if err := os.MkdirAll(filepath.Dir(fullPath), 0755); err != nil {
		return "", fmt.Errorf("创建父目录失败：%w", err)
	}

	// Overwrite existing files, matching os.WriteFile semantics.
	if err := os.WriteFile(fullPath, []byte(input.Content), 0644); err != nil {
		return "", fmt.Errorf("写入文件失败：%w", err)
	}

	return fmt.Sprintf("成功将 %d 字节写入到文件: %s", len(input.Content), input.Path), nil
}
