// 内置工具：ListTree（只读目录树工具）。
//
// 以树形列出 workDir 内的某个目录，让 Agent 一次调用就能了解仓库结构，而不必反复执行 ls/find：
//  1. path 经 safePath 校验，再解析符号链接确认仍在 workDir 内；遍历时符号链接只作为条目列出，从不进入
//  2. 条目按名称排序，展开层数受 max_depth 限制，条目数受 max_entries 限制，达到上限时输出截断提示
//  3. 始终跳过 .git 与 skippedTreeDirs 中的常见构建/依赖目录
//  4. 被 .gitignore 忽略的条目由 `git ls-files --others --ignored --exclude-standard --directory` 查出并隐藏，
//     经 runGitOutput 执行，与 git_status 相同的只读加固，注入沙箱时在沙箱内执行；
//     查询失败（如不是 git 仓库、没有 git 或仓库不在工作区内）、超过 gitIgnoredTimeout 或输出超过
//     gitIgnoredMaxOutput 时只跳过固定目录，并在输出中注明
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

// gitIgnoredTimeout 与 gitIgnoredMaxOutput 限制 .gitignore 查询的耗时与输出字节数，超出时按查询失败处理；测试可调小时限。
var gitIgnoredTimeout = 10 * time.Second

const gitIgnoredMaxOutput = 4 << 20

// skippedTreeDirs 是 list_tree 不列出的常见构建/依赖目录（.git 无论是文件还是目录都不列出）。
var skippedTreeDirs = map[string]bool{
	"node_modules": true, "vendor": true, "dist": true, "build": true, "target": true, "__pycache__": true, ".venv": true,
}

// listTreeNoGitNote 是未能按 .gitignore 过滤时附加在输出末尾的说明。
const listTreeNoGitNote = "[未按 .gitignore 过滤：git 查询失败、超时或输出过大（如不是 git 仓库或 git 不可用），仅跳过 .git 与常见构建/依赖目录]"

// ListTreeTool 实现 BaseTool 接口，只读列出 workDir 内的目录树。
type ListTreeTool struct {
	workDir string
	env     sandbox.Environment // nil = 宿主机执行 git；非 nil = 在沙箱内执行 git
}

// ListTreeOption 是 ListTreeTool 的功能选项函数。
type ListTreeOption func(*ListTreeTool)

// ListTreeWithEnvironment 注入执行环境，.gitignore 查询的 git 将在沙箱内执行；目录遍历与文件工具一样在宿主机侧进行。
func ListTreeWithEnvironment(env sandbox.Environment) ListTreeOption {
	return func(t *ListTreeTool) { t.env = env }
}

// NewListTreeTool 创建绑定到指定工作区的目录树工具。
func NewListTreeTool(workDir string, opts ...ListTreeOption) *ListTreeTool {
	t := &ListTreeTool{workDir: filepath.Clean(workDir)}
	for _, opt := range opts {
		opt(t)
	}
	return t
}

// Name 返回工具标识符 "list_tree"。
func (t *ListTreeTool) Name() string { return "list_tree" }

// Definition 返回工具元信息，包含描述和 JSON Schema 参数定义。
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

// treeLimit 与 web_search、web_fetch 处理数值参数的方式一致：未设置或非正数用默认值，超过上限按上限处理。
func treeLimit(v, def, limit int) int {
	if v <= 0 {
		return def
	}
	return min(v, limit)
}

// Execute 列出目录树，被跳过与被忽略的条目不计入 max_entries。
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

// gitIgnored 查询 rel（相对 workDir）下被 .gitignore 忽略且未被跟踪的路径，返回相对 workDir 的路径集合；
// 整个被忽略的目录只返回该目录本身。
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
