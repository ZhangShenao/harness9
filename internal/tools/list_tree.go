package tools

import (
	"context"
	"encoding/json"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/ZhangShenao/harness9/v2/internal/sandbox"
	"github.com/ZhangShenao/harness9/v2/internal/schema"
)

const (
	defaultTreeDepth   = 3
	maxTreeDepth       = 20
	defaultTreeEntries = 200
	maxTreeEntries     = 500
)

// gitIgnoredTimeout and gitIgnoredMaxOutput cap the duration and output size
// of the .gitignore lookup; tests may lower gitIgnoredTimeout.
var gitIgnoredTimeout = 10 * time.Second

const gitIgnoredMaxOutput = 4 << 20

// skippedTreeDirs lists common build and dependency directories omitted by list_tree.
var skippedTreeDirs = map[string]bool{
	"node_modules": true, "vendor": true, "dist": true, "build": true, "target": true, "__pycache__": true, ".venv": true,
}

// listTreeNoGitNote is appended when .gitignore filtering could not be applied.
const listTreeNoGitNote = "[未按 .gitignore 过滤：git 查询失败、超时或输出过大（如不是 git 仓库或 git 不可用），仅跳过 .git 与常见构建/依赖目录]"

// ListTreeTool implements BaseTool to render a read-only directory tree within
// workDir while respecting .gitignore and skipping common build directories.
type ListTreeTool struct {
	workDir string
	env     sandbox.Environment // nil = run git on host; non-nil = run git in sandbox
}

// ListTreeOption configures a ListTreeTool.
type ListTreeOption func(*ListTreeTool)

// ListTreeWithEnvironment sets the sandbox.Environment used when running git
// to resolve .gitignore exclusions.
func ListTreeWithEnvironment(env sandbox.Environment) ListTreeOption {
	return func(t *ListTreeTool) { t.env = env }
}

// NewListTreeTool creates a ListTreeTool restricted to the cleaned workDir.
func NewListTreeTool(workDir string, opts ...ListTreeOption) *ListTreeTool {
	t := &ListTreeTool{workDir: filepath.Clean(workDir)}
	for _, opt := range opts {
		opt(t)
	}
	return t
}

// Name returns the tool identifier "list_tree".
func (t *ListTreeTool) Name() string { return "list_tree" }

// Definition returns the tool metadata and JSON Schema parameters for list_tree.
func (t *ListTreeTool) Definition() schema.ToolDefinition {
	return schema.ToolDefinition{
		Name: t.Name(),
		Description: "只读列出工作区内某个目录的树形结构，用一次调用了解仓库布局，代替反复执行 ls/find。" +
			"条目按名称排序，目录以 `/` 结尾，符号链接以 `@` 结尾且不展开。" +
			"始终跳过 .git 以及 node_modules、vendor、dist、build、target、__pycache__、.venv 目录；" +
			"在 git 仓库内还会隐藏被 .gitignore 忽略的文件与目录。需要查看被跳过的目录时，用 path 直接指定它。",
		InputSchema: map[string]interface{}{
			"type": "object",
			"properties": map[string]interface{}{
				"path": map[string]interface{}{
					"type":        "string",
					"description": "可选：要列出的目录，如 internal/tools；默认是工作区根目录，必须位于工作区内",
				},
				"max_depth": map[string]interface{}{
					"type":        "integer",
					"description": fmt.Sprintf("可选：最多展开的层数（默认 %d，最大 %d），1 表示只列出该目录的直接子项", defaultTreeDepth, maxTreeDepth),
				},
				"max_entries": map[string]interface{}{
					"type":        "integer",
					"description": fmt.Sprintf("可选：最多列出的条目数（默认 %d，最大 %d）", defaultTreeEntries, maxTreeEntries),
				},
			},
		},
	}
}

type listTreeArgs struct {
	Path       string `json:"path,omitempty"`
	MaxDepth   int    `json:"max_depth,omitempty"`
	MaxEntries int    `json:"max_entries,omitempty"`
}

// treeLimit returns def when v <= 0 and clamps positive values to limit.
func treeLimit(v, def, limit int) int {
	if v <= 0 {
		return def
	}
	return min(v, limit)
}

// Execute renders the directory tree up to max_depth and max_entries,
// excluding skipped and gitignored entries from the entry count.
func (t *ListTreeTool) Execute(ctx context.Context, args json.RawMessage) (string, error) {
	var input listTreeArgs
	if err := json.Unmarshal(args, &input); err != nil {
		return "", fmt.Errorf("参数解析失败：%w", err)
	}
	maxDepth := treeLimit(input.MaxDepth, defaultTreeDepth, maxTreeDepth)
	maxEntries := treeLimit(input.MaxEntries, defaultTreeEntries, maxTreeEntries)

	fullPath, err := safePath(t.workDir, input.Path)
	if err != nil {
		return "", err
	}
	realWorkDir, err := filepath.EvalSymlinks(t.workDir)
	if err != nil {
		return "", fmt.Errorf("解析工作区路径失败：%w", err)
	}
	root, err := filepath.EvalSymlinks(fullPath)
	if err != nil {
		return "", fmt.Errorf("解析路径失败：%w", err)
	}
	if !pathWithin(realWorkDir, root) {
		return "", fmt.Errorf("路径 '%s' 经符号链接指向工作区之外，拒绝访问", input.Path)
	}
	info, err := os.Stat(root)
	if err != nil {
		return "", fmt.Errorf("获取路径信息失败：%w", err)
	}
	if !info.IsDir() {
		return "", fmt.Errorf("路径 '%s' 不是目录", input.Path)
	}
	rel, err := filepath.Rel(realWorkDir, root)
	if err != nil {
		return "", fmt.Errorf("解析路径失败：%w", err)
	}

	ignored, gitErr := t.gitIgnored(ctx, rel)
	var sb strings.Builder
	sb.WriteString(filepath.ToSlash(rel) + "/\n")
	count, truncated := 0, false
	var walk func(dir, dirRel string, depth int) error
	walk = func(dir, dirRel string, depth int) error {
		if err := ctx.Err(); err != nil {
			return err
		}
		indent := strings.Repeat("  ", depth+1)
		entries, err := os.ReadDir(dir)
		if err != nil {
			if depth == 0 {
				return fmt.Errorf("读取目录失败：%w", err)
			}
			fmt.Fprintf(&sb, "%s[读取目录失败：%v]\n", indent, err)
			return nil
		}
		for _, e := range entries {
			name := e.Name()
			entryRel := filepath.Join(dirRel, name)
			entryPath := filepath.Join(dir, name)
			if name == ".git" || (e.IsDir() && skippedTreeDirs[name]) || ignored[filepath.ToSlash(entryRel)] ||
				isSensitivePath(entryPath) || isSensitivePath(filepath.Join(t.workDir, entryRel)) {
				continue
			}
			if count == maxEntries {
				truncated = true
				return nil
			}
			count++
			switch {
			case e.Type()&fs.ModeSymlink != 0:
				fmt.Fprintf(&sb, "%s%s@\n", indent, name)
			case e.IsDir():
				fmt.Fprintf(&sb, "%s%s/\n", indent, name)
				if depth+1 < maxDepth {
					if err := walk(entryPath, entryRel, depth+1); err != nil || truncated {
						return err
					}
				}
			default:
				fmt.Fprintf(&sb, "%s%s\n", indent, name)
			}
		}
		return nil
	}
	if err := walk(root, rel, 0); err != nil {
		return "", err
	}
	if truncated {
		fmt.Fprintf(&sb, "...[已列出 %d 个条目，达到 max_entries 上限，其余条目未列出；可用 path 指定子目录或减小 max_depth]\n", count)
	}
	if gitErr != nil {
		sb.WriteString(listTreeNoGitNote + "\n")
	}
	return truncateOutput(sb.String()), nil
}

// gitIgnored queries untracked, gitignored paths under rel (relative to
// workDir), returning a set of paths with ignored directories collapsed to the
// directory itself.
func (t *ListTreeTool) gitIgnored(ctx context.Context, rel string) (map[string]bool, error) {
	ctx, cancel := context.WithTimeout(ctx, gitIgnoredTimeout)
	defer cancel()
	out, err := runGitOutput(ctx, newGitRunner(t.env, t.workDir), t.workDir,
		"ls-files", "-z", "--others", "--ignored", "--exclude-standard", "--directory", "--", rel)
	if err != nil {
		return nil, err
	}
	if len(out) > gitIgnoredMaxOutput {
		return nil, fmt.Errorf("git ls-files 输出超过 %d 字节", gitIgnoredMaxOutput)
	}
	ignored := map[string]bool{}
	for _, p := range strings.Split(out, "\x00") {
		if p != "" {
			ignored[strings.TrimSuffix(p, "/")] = true
		}
	}
	return ignored, nil
}
