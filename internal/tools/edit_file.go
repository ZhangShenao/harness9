package tools

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/ZhangShenao/harness9/v2/internal/sandbox"
	"github.com/ZhangShenao/harness9/v2/internal/schema"
)

// EditFileTool implements BaseTool for targeted string replacement within a
// sandboxed workspace directory using multi-level fuzzy matching.
type EditFileTool struct {
	// workDir is the sandbox root directory that all edits are constrained to.
	workDir string
	// Reserved for routing file I/O through sandbox.Environment when not using
	// a host bind mount.
	env sandbox.Environment
}

// EditFileOption configures an EditFileTool.
type EditFileOption func(*EditFileTool)

// EditFileWithEnvironment attaches a sandbox.Environment to EditFileTool
// (reserved for non-bind-mounted environments).
func EditFileWithEnvironment(env sandbox.Environment) EditFileOption {
	return func(t *EditFileTool) { t.env = env }
}

// NewEditFileTool creates an EditFileTool restricted to the cleaned workDir.
func NewEditFileTool(workDir string, opts ...EditFileOption) *EditFileTool {
	t := &EditFileTool{workDir: filepath.Clean(workDir)}
	for _, opt := range opts {
		opt(t)
	}
	return t
}

// Name returns the tool identifier "edit_file".
func (t *EditFileTool) Name() string {
	return "edit_file"
}

// Definition returns the tool metadata and JSON Schema parameters for edit_file.
func (t *EditFileTool) Definition() schema.ToolDefinition {
	return schema.ToolDefinition{
		Name:        t.Name(),
		Description: "对现有文件进行局部的字符串替换。这比重写整个文件更安全、更快速。请提供足够的 source_text 上下文以确保匹配的唯一性。",
		InputSchema: map[string]interface{}{
			"type": "object",
			"properties": map[string]interface{}{
				"path": map[string]interface{}{
					"type":        "string",
					"description": "要修改的文件路径，如 src/main.go",
				},
				"source_text": map[string]interface{}{
					"type":        "string",
					"description": "文件中原有的文本。必须包含足够的上下文，以确保在文件中的唯一性。",
				},
				"target_text": map[string]interface{}{
					"type":        "string",
					"description": "要替换成的新文本",
				},
			},
			"required": []string{"path", "source_text", "target_text"},
		},
	}
}

// editFileArgs defines the JSON input payload for edit_file.
type editFileArgs struct {
	Path       string `json:"path"`        // Target file path
	SourceText string `json:"source_text"` // Existing text snippet to match
	TargetText string `json:"target_text"` // Replacement text
}

// Execute validates the target path, reads the file, performs a unique
// multi-level fuzzy replacement, writes the result back, and returns a
// diff summary.
func (t *EditFileTool) Execute(ctx context.Context, args json.RawMessage) (string, error) {
	var input editFileArgs
	if err := json.Unmarshal(args, &input); err != nil {
		return "", fmt.Errorf("参数解析失败：%w", err)
	}

	fullPath, err := safePath(t.workDir, input.Path)
	if err != nil {
		return "", err
	}

	unlock := LockPath(fullPath)
	defer unlock()

	contentBytes, err := os.ReadFile(fullPath)
	if err != nil {
		return "", fmt.Errorf("读取文件失败，请确认路径是否正确：%w", err)
	}
	originalContent := string(contentBytes)

	newContent, level, err := fuzzyReplaceWithLevel(originalContent, input.SourceText, input.TargetText)
	if err != nil {
		return "", err
	}

	if err := os.WriteFile(fullPath, []byte(newContent), 0644); err != nil {
		return "", fmt.Errorf("写回文件失败：%w", err)
	}

	// Only L1 exact matches guarantee byte-for-byte fidelity; L2-L4 matches
	// prompt the caller to review indentation and context.
	return buildEditSummary(input.Path, originalContent, newContent, level == matchExact), nil
}

// Match level constants identifying which fallback tier matched in fuzzyReplace.
const (
	matchExact      = 1 // L1: exact substring match
	matchNewline    = 2 // L2: line-ending normalized match
	matchTrimmed    = 3 // L3: surrounding-whitespace trimmed match
	matchLineByLine = 4 // L4: line-by-line indent-agnostic match
)

// editContextLines is the number of surrounding context lines shown in edit summaries.
const editContextLines = 3

// buildEditSummary formats a unified-diff-style summary around the changed
// lines so the agent can verify edits without an extra read_file call.
// Changes larger than 20 lines report line counts only.
func buildEditSummary(path, originalContent, newContent string, exactMatch bool) string {
	// Normalize line endings for cross-platform diffing.
	orig := strings.ReplaceAll(originalContent, "\r\n", "\n")
	next := strings.ReplaceAll(newContent, "\r\n", "\n")

	// Drop the single trailing empty element produced by splitting a
	// newline-terminated file without stripping meaningful blank lines.
	trimTrailingEmpty := func(lines []string) []string {
		if len(lines) > 0 && lines[len(lines)-1] == "" {
			return lines[:len(lines)-1]
		}
		return lines
	}
	origLines := trimTrailingEmpty(strings.Split(orig, "\n"))
	nextLines := trimTrailingEmpty(strings.Split(next, "\n"))

	// Locate the first differing line (common prefix).
	start := 0
	for start < len(origLines) && start < len(nextLines) && origLines[start] == nextLines[start] {
		start++
	}

	// Locate the last differing line (common suffix).
	origEnd := len(origLines) - 1
	nextEnd := len(nextLines) - 1
	for origEnd >= start && nextEnd >= start && origLines[origEnd] == nextLines[nextEnd] {
		origEnd--
		nextEnd--
	}

	// Count removed and added lines (clamped to zero for pure insert/delete).
	removed := origEnd - start + 1
	if removed < 0 {
		removed = 0
	}
	added := nextEnd - start + 1
	if added < 0 {
		added = 0
	}

	// Summarize counts only when more than 20 lines changed.
	if removed+added > 20 {
		return fmt.Sprintf("成功修改文件: %s（删除 %d 行，新增 %d 行）", path, removed, added)
	}

	ctxStart := max(0, start-editContextLines)
	ctxEnd := min(len(origLines)-1, origEnd+editContextLines)

	var sb strings.Builder
	fmt.Fprintf(&sb, "成功修改文件: %s\n\n--- 改动上下文 ---\n", path)
	// Leading context lines.
	for i := ctxStart; i < start; i++ {
		fmt.Fprintf(&sb, "  %s\n", origLines[i])
	}
	// Removed lines.
	for i := start; i <= origEnd; i++ {
		fmt.Fprintf(&sb, "- %s\n", origLines[i])
	}
	// Added lines.
	for i := start; i <= nextEnd; i++ {
		fmt.Fprintf(&sb, "+ %s\n", nextLines[i])
	}
	// Trailing context lines.
	for i := origEnd + 1; i <= ctxEnd; i++ {
		fmt.Fprintf(&sb, "  %s\n", origLines[i])
	}
	if exactMatch {
		// Confirm the bytes were written without implying runtime behavior was tested.
		fmt.Fprint(&sb, "---\n✓ 精确匹配，以上 diff 已确认字节写入，无需再 grep/read_file 确认本次改动是否落地。"+
			"但这只代表「写入成功」，不代表行为正确——请运行真实测试或复现脚本来验证修复行为。")
	} else {
		fmt.Fprint(&sb, "---\n⚠️ 本次为模糊匹配（换行/空白/缩进经过容错处理），写入字节可能与预期略有出入。"+
			"建议用 read_file 复核改动处的缩进与上下文是否正确（尤其 Python 等缩进敏感语言）。")
	}
	return sb.String()
}

// fuzzyReplace replaces sourceText with targetText in originalContent using a
// four-level fallback pipeline (exact, CRLF-normalized, trimmed, and
// line-by-line indent-agnostic). Every level requires a unique match.
func fuzzyReplace(originalContent, sourceText, targetText string) (string, error) {
	result, _, err := fuzzyReplaceWithLevel(originalContent, sourceText, targetText)
	return result, err
}

// fuzzyReplaceWithLevel behaves like fuzzyReplace and also returns the matched
// tier (matchExact through matchLineByLine).
func fuzzyReplaceWithLevel(originalContent, sourceText, targetText string) (string, int, error) {
	// Normalize targetText line endings to avoid mixing CRLF and LF.
	normalizedTarget := strings.ReplaceAll(targetText, "\r\n", "\n")

	// L1: exact match.
	count := strings.Count(originalContent, sourceText)
	if count == 1 {
		return strings.Replace(originalContent, sourceText, targetText, 1), matchExact, nil
	}
	if count > 1 {
		return "", 0, fmt.Errorf("source_text 匹配到了 %d 处，请提供更多的上下文代码以确保唯一性", count)
	}

	// Normalize content and source line endings for L2-L4.
	normalizedContent := strings.ReplaceAll(originalContent, "\r\n", "\n")
	normalizedSource := strings.ReplaceAll(sourceText, "\r\n", "\n")

	// Track whether the original file uses CRLF so we can restore it.
	hasCRLF := strings.Contains(originalContent, "\r\n")

	// L2: line-ending normalized match.
	count = strings.Count(normalizedContent, normalizedSource)
	if count == 1 {
		result := strings.Replace(normalizedContent, normalizedSource, normalizedTarget, 1)
		if hasCRLF {
			result = strings.ReplaceAll(result, "\n", "\r\n")
		}
		return result, matchNewline, nil
	}

	// L3: trimmed surrounding whitespace match.
	trimmedSource := strings.TrimSpace(normalizedSource)
	if trimmedSource != "" {
		count = strings.Count(normalizedContent, trimmedSource)
		if count == 1 {
			result := strings.Replace(normalizedContent, trimmedSource, normalizedTarget, 1)
			if hasCRLF {
				result = strings.ReplaceAll(result, "\n", "\r\n")
			}
			return result, matchTrimmed, nil
		}
	}

	// L4: line-by-line indent-agnostic match.
	result, err := lineByLineReplace(normalizedContent, normalizedSource, normalizedTarget, hasCRLF)
	if err != nil {
		return "", 0, err
	}
	return result, matchLineByLine, nil
}

// lineByLineReplace performs a sliding-window match over trimmed lines,
// re-indenting targetText to match the first line of the replaced block and
// restoring CRLF endings when hasCRLF is true.
func lineByLineReplace(content, sourceText, targetText string, hasCRLF bool) (string, error) {
	contentLines := strings.Split(content, "\n")
	sourceLines := strings.Split(strings.TrimSpace(sourceText), "\n")

	if len(sourceLines) == 0 || len(contentLines) < len(sourceLines) {
		return "", fmt.Errorf("在文件中未找到 source_text，请检查内容和缩进")
	}

	// Trim leading and trailing whitespace on each source line.
	for i := range sourceLines {
		sourceLines[i] = strings.TrimSpace(sourceLines[i])
	}

	matchCount := 0
	matchStartIndex := -1
	matchEndIndex := -1

	// Sliding-window search.
	for i := 0; i <= len(contentLines)-len(sourceLines); i++ {
		isMatch := true
		for j := 0; j < len(sourceLines); j++ {
			if strings.TrimSpace(contentLines[i+j]) != sourceLines[j] {
				isMatch = false
				break
			}
		}

		if isMatch {
			matchCount++
			matchStartIndex = i
			matchEndIndex = i + len(sourceLines)
		}
	}

	if matchCount == 0 {
		return "", fmt.Errorf("在文件中未找到 source_text，请检查内容和缩进")
	}
	if matchCount > 1 {
		return "", fmt.Errorf("模糊匹配到了 %d 处代码，请提供更多上下文以定位", matchCount)
	}

	// Align targetText's indentation to the matched block's first line while
	// preserving relative indentation within targetText.
	baseIndent := leadingWhitespace(contentLines[matchStartIndex])
	reindentedTarget := reindentBlock(targetText, baseIndent)

	var newContentLines []string
	newContentLines = append(newContentLines, contentLines[:matchStartIndex]...)
	newContentLines = append(newContentLines, reindentedTarget)
	newContentLines = append(newContentLines, contentLines[matchEndIndex:]...)

	result := strings.Join(newContentLines, "\n")
	if hasCRLF {
		result = strings.ReplaceAll(result, "\n", "\r\n")
	}
	return result, nil
}

// leadingWhitespace returns the leading spaces and tabs of s.
func leadingWhitespace(s string) string {
	return s[:len(s)-len(strings.TrimLeft(s, " \t"))]
}

// commonStringPrefix returns the longest common prefix of a and b.
func commonStringPrefix(a, b string) string {
	n := len(a)
	if len(b) < n {
		n = len(b)
	}
	i := 0
	for i < n && a[i] == b[i] {
		i++
	}
	return a[:i]
}

// reindentBlock shifts a multi-line block so its common leading indentation is
// replaced by baseIndent while preserving relative indentation across lines.
func reindentBlock(target, baseIndent string) string {
	lines := strings.Split(target, "\n")
	common := ""
	seeded := false
	for _, ln := range lines {
		if strings.TrimSpace(ln) == "" {
			continue
		}
		lead := leadingWhitespace(ln)
		if !seeded {
			common = lead
			seeded = true
			continue
		}
		common = commonStringPrefix(common, lead)
	}
	for i, ln := range lines {
		if strings.TrimSpace(ln) == "" {
			lines[i] = ""
			continue
		}
		lines[i] = baseIndent + strings.TrimPrefix(ln, common)
	}
	return strings.Join(lines, "\n")
}
