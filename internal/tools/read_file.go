package tools

import (
	"bufio"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"

	"github.com/ZhangShenao/harness9/v2/internal/sandbox"
	"github.com/ZhangShenao/harness9/v2/internal/schema"
)

// maxReadLen is the default maximum number of bytes returned per byte-mode
// read when limit is not specified.
const maxReadLen = 8192

// ReadFileTool implements BaseTool for reading files within a sandboxed
// workspace directory, supporting both line-range and byte-offset pagination.
type ReadFileTool struct {
	workDir string
	// Reserved for routing file I/O through sandbox.Environment when not using
	// a host bind mount.
	env sandbox.Environment
}

// ReadFileOption configures a ReadFileTool.
type ReadFileOption func(*ReadFileTool)

// ReadFileWithEnvironment attaches a sandbox.Environment to ReadFileTool
// (reserved for non-bind-mounted environments).
func ReadFileWithEnvironment(env sandbox.Environment) ReadFileOption {
	return func(t *ReadFileTool) { t.env = env }
}

// NewReadFileTool creates a ReadFileTool restricted to workDir.
func NewReadFileTool(workDir string, opts ...ReadFileOption) *ReadFileTool {
	t := &ReadFileTool{workDir: filepath.Clean(workDir)}
	for _, opt := range opts {
		opt(t)
	}
	return t
}

// Name returns the tool identifier "read_file".
func (t *ReadFileTool) Name() string { return "read_file" }

// Definition returns the tool metadata and JSON Schema parameters for read_file.
func (t *ReadFileTool) Definition() schema.ToolDefinition {
	return schema.ToolDefinition{
		Name: t.Name(),
		Description: "读取指定路径的文件内容。" +
			"推荐使用 start_line/end_line 按行号读取片段（最直观）：返回的每行带 `行号→Tab→内容` 前缀，便于定位。" +
			"⚠️ 行号前缀仅供显示，调用 edit_file 时 source_text 必须是不含行号前缀的原始代码。" +
			"也支持 offset/limit 字节偏移分页（单位为字节，不是行号）。",
		InputSchema: map[string]interface{}{
			"type": "object",
			"properties": map[string]interface{}{
				"path": map[string]interface{}{
					"type":        "string",
					"description": "要读取的文件路径，如 src/main.py",
				},
				"start_line": map[string]interface{}{
					"type":        "integer",
					"description": "从第 N 行开始读（1-based，含）。与 end_line 配合使用。设置后 offset 参数无效。",
				},
				"end_line": map[string]interface{}{
					"type":        "integer",
					"description": "读到第 N 行结束（1-based，含）。需配合 start_line 使用；不设则读到文件末尾（上限 200 行）。",
				},
				"offset": map[string]interface{}{
					"type":        "integer",
					"description": "起始字节偏移，单位为字节（不是行号）。默认 0。与 start_line 互斥，优先使用 start_line。",
				},
				"limit": map[string]interface{}{
					"type":        "integer",
					"description": fmt.Sprintf("最多读取的字节数（默认 %d）。与 offset 配合使用；使用 start_line/end_line 时此参数无效。", maxReadLen),
				},
			},
			"required": []string{"path"},
		},
	}
}

// readFileArgs defines the JSON input payload for read_file.
// StartLine/EndLine take precedence over Offset/Limit when StartLine > 0.
type readFileArgs struct {
	Path      string `json:"path"`
	StartLine int    `json:"start_line,omitempty"` // 1-based inclusive; enables line mode
	EndLine   int    `json:"end_line,omitempty"`   // 1-based inclusive; 0 reads up to maxLineRead lines
	Offset    int64  `json:"offset,omitempty"`
	Limit     int    `json:"limit,omitempty"`
}

// maxLineRead is the maximum number of lines returned per line-mode call.
const maxLineRead = 500

// Execute reads a file within workDir using either line-range mode
// (start_line/end_line) or byte-offset mode (offset/limit).
func (t *ReadFileTool) Execute(ctx context.Context, args json.RawMessage) (string, error) {
	var input readFileArgs
	if err := json.Unmarshal(args, &input); err != nil {
		return "", fmt.Errorf("参数解析失败：%w", err)
	}

	fullPath, err := safePath(t.workDir, input.Path)
	if err != nil {
		return "", err
	}

	unlock := RLockPath(fullPath)
	defer unlock()

	// Line mode: when start_line > 0, read by line range and ignore offset/limit.
	if input.StartLine > 0 {
		return readFileByLines(fullPath, input.StartLine, input.EndLine)
	}

	// Byte-offset mode.
	file, err := os.Open(fullPath)
	if err != nil {
		return "", fmt.Errorf("打开文件失败：%w", err)
	}
	defer file.Close()

	info, err := file.Stat()
	if err != nil {
		return "", fmt.Errorf("获取文件信息失败：%w", err)
	}
	totalSize := info.Size()

	offset := input.Offset
	if offset > 0 {
		if offset >= totalSize {
			return fmt.Sprintf("[offset=%d 超出文件大小（%d 字节），无内容可读。]", offset, totalSize), nil
		}
		if _, err := file.Seek(offset, io.SeekStart); err != nil {
			return "", fmt.Errorf("定位文件偏移失败：%w", err)
		}
	}

	limit := input.Limit
	if limit <= 0 {
		limit = maxReadLen
	}

	// Read one extra byte to detect whether content exceeds limit.
	content, err := io.ReadAll(io.LimitReader(file, int64(limit)+1))
	if err != nil {
		return "", fmt.Errorf("读取文件内容失败：%w", err)
	}

	if len(content) > limit {
		nextOffset := offset + int64(limit)
		return string(content[:limit]) + fmt.Sprintf(
			"\n\n...[内容已截断。offset 和 limit 单位均为字节（非行号）。"+
				"已读取 offset=%d 起的 %d 字节，文件总大小 %d 字节。"+
				"如需继续读取，请使用 offset=%d（不要把行号当作 offset）。"+
				"提示：按行读取更直观，可改用 start_line/end_line 参数。]...",
			offset, limit, totalSize, nextOffset,
		), nil
	}

	return string(content), nil
}

// readFileByLines reads 1-based inclusive line numbers from fullPath.
// When endLine <= 0, it reads up to maxLineRead lines from startLine.
func readFileByLines(fullPath string, startLine, endLine int) (string, error) {
	if startLine < 1 {
		startLine = 1
	}
	// Cap the range to maxLineRead lines.
	if endLine <= 0 || endLine-startLine+1 > maxLineRead {
		endLine = startLine + maxLineRead - 1
	}

	f, err := os.Open(fullPath)
	if err != nil {
		return "", fmt.Errorf("打开文件失败：%w", err)
	}
	defer f.Close()

	var sb strings.Builder
	scanner := bufio.NewScanner(f)
	// Use a larger scanner buffer to accommodate long lines.
	scanner.Buffer(make([]byte, 512*1024), 512*1024)

	lineNum := 0
	// truncated records whether scanning stopped due to endLine rather than EOF.
	truncated := false
	for scanner.Scan() {
		lineNum++
		if lineNum < startLine {
			continue
		}
		if lineNum > endLine {
			truncated = true
			break
		}
		// Prefix each line with its 1-based line number and a tab for display.
		fmt.Fprintf(&sb, "%6d\t%s\n", lineNum, scanner.Text())
	}
	if err := scanner.Err(); err != nil {
		// Gracefully guide callers to byte mode if a single line exceeds 512KB.
		if errors.Is(err, bufio.ErrTooLong) {
			return "", fmt.Errorf("文件含超长行（>512KB），行号模式不支持；请改用 offset/limit 字节模式读取该文件")
		}
		return "", fmt.Errorf("读取文件失败：%w", err)
	}

	// sb.Len() == 0 implies startLine is past the end of the file.
	if sb.Len() == 0 {
		return fmt.Sprintf("[start_line=%d 超出文件总行数（%d 行）]", startLine, lineNum), nil
	}

	suffix := ""
	if truncated {
		suffix = fmt.Sprintf("\n...[已读取第 %d-%d 行，如需继续请使用 start_line=%d]...", startLine, endLine, endLine+1)
	}
	return sb.String() + suffix, nil
}
