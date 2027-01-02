package appservice

import (
	"fmt"
	"os/exec"
	"strings"
)

// DiffResult 是会话工作目录的 git 变更审查视图。
//
// 一期语义：整个 workDir 的未提交变更（对标 Codex 的 diff review 闭环；
// 待二期引入 worktree 任务隔离后，diff 将按任务分支精确圈定）。
type DiffResult struct {
	// IsGitRepo 表示 workDir 是否位于 git 仓库内；false 时其余字段无意义。
	IsGitRepo bool `json:"is_git_repo"`
	// Branch 是当前分支名（detached HEAD 时为空）。
	Branch string `json:"branch,omitempty"`
	// Stat 是 `git diff HEAD --stat` 的统计摘要。
	Stat string `json:"stat,omitempty"`
	// Patch 是 `git diff HEAD` 的完整补丁文本（超大截断）。
	Patch     string `json:"patch,omitempty"`
	Truncated bool   `json:"truncated,omitempty"`
	// Untracked 是未跟踪文件列表（`git status --porcelain` 中 ?? 前缀条目）。
	Untracked []string `json:"untracked,omitempty"`
	// Dirty 表示是否存在任何未提交变更（含未跟踪文件）。
	Dirty bool `json:"dirty"`
}

// diffPatchMaxBytes 限制补丁文本大小，防止超大 diff 拖垮前端渲染。
const diffPatchMaxBytes = 512 * 1024

// GetSessionDiff 采集活跃会话工作目录的 git 变更。
// 全部 git 调用 fail-soft：非 git 目录返回 IsGitRepo=false 而非错误。
func (s *Service) GetSessionDiff() (DiffResult, error) {
	workDir := s.cfg.WorkDir
	res := DiffResult{}

	inside, err := gitOutput(workDir, "rev-parse", "--is-inside-work-tree")
	if err != nil || strings.TrimSpace(inside) != "true" {
		return res, nil
	}
	res.IsGitRepo = true

	branch, _ := gitOutput(workDir, "symbolic-ref", "--quiet", "--short", "HEAD")
	res.Branch = strings.TrimSpace(branch)

	// NUL delimiters preserve Unicode, whitespace and literal newlines in paths.
	status, err := gitOutput(workDir, "status", "--porcelain", "-z", "--no-renames")
	if err != nil {
		return res, err
	}
	res.Dirty = status != ""
	tracked := false
	for _, line := range strings.Split(status, "\x00") {
		if strings.HasPrefix(line, "?? ") {
			res.Untracked = append(res.Untracked, line[3:])
		} else if line != "" {
			tracked = true
		}
	}
	if !tracked {
		return res, nil
	}

	base := "HEAD"
	if _, err := gitOutput(workDir, "rev-parse", "--verify", "HEAD"); err != nil {
		// A new repository has no HEAD. Compare the working tree to the empty tree.
		empty, err := gitOutput(workDir, "hash-object", "-t", "tree", "--stdin")
		if err != nil {
			return res, err
		}
		base = strings.TrimSpace(empty)
	}
	args := []string{"-c", "core.quotePath=false", "diff", "--no-ext-diff", "--no-color", base}
	res.Stat, err = gitOutput(workDir, append(args, "--stat", "--")...)
	if err != nil {
		return res, err
	}
	var patch patchPreview
	cmd := exec.Command("git", append([]string{"-C", workDir}, append(args, "--")...)...)
	cmd.Stdout = &patch
	if err := cmd.Run(); err != nil {
		return res, fmt.Errorf("git diff: %w", err)
	}
	res.Patch = strings.ToValidUTF8(patch.text.String(), "")
	res.Truncated = patch.truncated
	return res, nil
}

// Drain Git's output while bounding memory even for very large patches.
type patchPreview struct {
	text      strings.Builder
	truncated bool
}

func (p *patchPreview) Write(data []byte) (int, error) {
	n := min(len(data), diffPatchMaxBytes-p.text.Len())
	if n < len(data) {
		p.truncated = true
	}
	p.text.Write(data[:n])
	return len(data), nil
}

// gitOutput 在 dir 下执行 git 子命令并返回合并 stdout。
func gitOutput(dir string, args ...string) (string, error) {
	cmd := exec.Command("git", append([]string{"-C", dir}, args...)...)
	out, err := cmd.Output()
	if err != nil {
		return "", fmt.Errorf("git %s：%w", strings.Join(args, " "), err)
	}
	return string(out), nil
}
