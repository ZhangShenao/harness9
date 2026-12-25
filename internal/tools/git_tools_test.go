package tools

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/ZhangShenao/harness9/v2/internal/sandbox"
)

func newGitStatus(workDir string, env sandbox.Environment) BaseTool {
	return NewGitStatusTool(workDir, GitStatusWithEnvironment(env))
}

func newGitDiff(workDir string, env sandbox.Environment) BaseTool {
	return NewGitDiffTool(workDir, GitDiffWithEnvironment(env))
}

// localSandbox 是测试用沙箱环境：与 LocalEnvironment.RunBash 一样在本机以 bash 执行命令，
// 但以绝对路径启动 bash，并记录调用次数；path 非空时作为沙箱内的 PATH。
type localSandbox struct {
	path  string
	calls int
}

func (e *localSandbox) RunBash(ctx context.Context, cmd, workDir string) (string, error) {
	e.calls++
	c := exec.CommandContext(ctx, "/bin/bash", "-c", cmd)
	c.Dir = workDir
	c.Env = os.Environ()
	if e.path != "" {
		c.Env = append(c.Env, "PATH="+e.path)
	}
	out, err := c.CombinedOutput()
	if err != nil {
		return fmt.Sprintf("执行报错: %v\n输出:\n%s", err, out), nil
	}
	return string(out), nil
}
func (e *localSandbox) ReadFile(_ context.Context, _ string) ([]byte, error)  { return nil, nil }
func (e *localSandbox) WriteFile(_ context.Context, _ string, _ []byte) error { return nil }
func (e *localSandbox) ID() string                                            { return "local-sandbox" }
func (e *localSandbox) Close(_ context.Context) error                         { return nil }

// gitToolModes 让同一组用例分别在宿主机与测试沙箱中执行。
var gitToolModes = []string{"host", "sandbox"}

func gitTestEnv(mode string) sandbox.Environment {
	if mode == "sandbox" {
		return &localSandbox{}
	}
	return nil
}

// checkRanInSandbox 断言 sandbox 模式下的 git 调用确实经过了沙箱环境。
func checkRanInSandbox(t *testing.T, env sandbox.Environment) {
	t.Helper()
	if sb, ok := env.(*localSandbox); ok && sb.calls == 0 {
		t.Error("sandbox mode did not run git through the sandbox environment")
	}
}

func gitTestCmd(t *testing.T, dir string, args ...string) {
	t.Helper()
	if out, err := exec.Command("git", append([]string{"-C", dir}, args...)...).CombinedOutput(); err != nil {
		t.Fatalf("git %v: %v\n%s", args, err, out)
	}
}

func writeTestFile(t *testing.T, dir, rel, content string) {
	t.Helper()
	path := filepath.Join(dir, rel)
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
}

// newGitTestRepo 创建只含 a.txt 与 sub/b.txt 一次提交的临时仓库，并隔离全局/系统 git 配置。
func newGitTestRepo(t *testing.T) string {
	t.Helper()
	if _, err := exec.LookPath("git"); err != nil {
		t.Skip("git 未安装")
	}
	t.Setenv("GIT_CONFIG_GLOBAL", os.DevNull)
	t.Setenv("GIT_CONFIG_NOSYSTEM", "1")
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	dir := t.TempDir()
	t.Setenv("GIT_CEILING_DIRECTORIES", filepath.Dir(dir))
	gitTestCmd(t, dir, "init", "-q", "-b", "main")
	gitTestCmd(t, dir, "config", "user.name", "harness9")
	gitTestCmd(t, dir, "config", "user.email", "harness9@example.com")
	gitTestCmd(t, dir, "config", "commit.gpgsign", "false")
	writeTestFile(t, dir, "a.txt", "one\n")
	writeTestFile(t, dir, "sub/b.txt", "two\n")
	gitTestCmd(t, dir, "add", ".")
	gitTestCmd(t, dir, "commit", "-q", "-m", "init")
	return dir
}

// repoSnapshot 记录 dir 下每个条目的路径、权限、修改时间与内容（含 .git 下的 index、HEAD、refs）。
func repoSnapshot(t *testing.T, dir string) string {
	t.Helper()
	var sb strings.Builder
	err := filepath.WalkDir(dir, func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		info, err := d.Info()
		if err != nil {
			return err
		}
		fmt.Fprintf(&sb, "%s %v %d\n", path, info.Mode(), info.ModTime().UnixNano())
		if info.Mode().IsRegular() {
			data, err := os.ReadFile(path)
			if err != nil {
				return err
			}
			sb.Write(data)
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	return sb.String()
}

// runGitToolKeepsState 先让 a.txt 的 stat 信息过期（诱发 index 刷新回写），
// 再执行工具，并断言仓库目录在执行前后完全一致。
func runGitToolKeepsState(t *testing.T, repo string, tool BaseTool, args string) (string, error) {
	t.Helper()
	future := time.Now().Add(time.Hour)
	if err := os.Chtimes(filepath.Join(repo, "a.txt"), future, future); err != nil {
		t.Fatal(err)
	}
	before := repoSnapshot(t, repo)
	out, err := tool.Execute(context.Background(), json.RawMessage(args))
	if repoSnapshot(t, repo) != before {
		t.Errorf("%s 修改了仓库状态", tool.Name())
	}
	return out, err
}

func stageAndModifyA(t *testing.T, dir string) {
	writeTestFile(t, dir, "a.txt", "staged\n")
	gitTestCmd(t, dir, "add", "a.txt")
	writeTestFile(t, dir, "a.txt", "unstaged\n")
}

func modifyAB(t *testing.T, dir string) {
	writeTestFile(t, dir, "a.txt", "one changed\n")
	writeTestFile(t, dir, "sub/b.txt", "two changed\n")
}

func TestGitTools_Definition(t *testing.T) {
	for name, tool := range map[string]BaseTool{"git_status": newGitStatus("/tmp", nil), "git_diff": newGitDiff("/tmp", nil)} {
		def := tool.Definition()
		if tool.Name() != name || def.Name != name || def.Description == "" || def.InputSchema == nil {
			t.Errorf("%s: unexpected definition %+v", name, def)
		}
	}
}

func TestGitTools_Execute(t *testing.T) {
	inSub := func(_ *testing.T, dir string) string { return filepath.Join(dir, "sub") }
	tests := []struct {
		name    string
		tool    func(string, sandbox.Environment) BaseTool
		setup   func(t *testing.T, dir string)
		work    func(t *testing.T, dir string) string
		args    string
		want    []string
		notWant []string
	}{
		{name: "status clean", tool: newGitStatus, args: `{}`, want: []string{"## main\n"}, notWant: []string{"a.txt"}},
		{name: "status modified", tool: newGitStatus, args: `{}`,
			setup: func(t *testing.T, dir string) { writeTestFile(t, dir, "a.txt", "changed\n") },
			want:  []string{" M a.txt"}},
		{name: "status staged and unstaged", tool: newGitStatus, args: `{}`, setup: stageAndModifyA,
			want: []string{"MM a.txt"}},
		{name: "status untracked", tool: newGitStatus, args: `{}`,
			setup: func(t *testing.T, dir string) { writeTestFile(t, dir, "new.txt", "new\n") },
			want:  []string{"?? new.txt"}},
		{name: "status scoped to workDir, paths from repository root", tool: newGitStatus, work: inSub, args: `{}`,
			setup: modifyAB, want: []string{" M sub/b.txt"}, notWant: []string{"a.txt"}},
		{name: "status ignores GIT_DIR from the environment", tool: newGitStatus, args: `{}`,
			setup: func(t *testing.T, dir string) {
				other := t.TempDir()
				gitTestCmd(t, other, "init", "-q")
				writeTestFile(t, other, "elsewhere.txt", "x\n")
				t.Setenv("GIT_DIR", filepath.Join(other, ".git"))
				t.Setenv("GIT_WORK_TREE", other)
			},
			want: []string{"## main\n"}, notWant: []string{"elsewhere.txt"}},
		{name: "status ignores a git shell function in the sandbox environment", tool: newGitStatus, args: `{}`,
			setup: func(t *testing.T, _ string) { t.Setenv("BASH_FUNC_git%%", "() { echo hijacked; }") },
			want:  []string{"## main\n"}, notWant: []string{"hijacked"}},
		{name: "status ignores git and command shell functions in the sandbox environment", tool: newGitStatus, args: `{}`,
			setup: func(t *testing.T, _ string) {
				t.Setenv("BASH_FUNC_git%%", "() { echo hijacked; }")
				t.Setenv("BASH_FUNC_command%%", "() { echo hijacked; }")
			},
			want: []string{"## main\n"}, notWant: []string{"hijacked"}},
		{name: "status in a linked worktree outside the repository", tool: newGitStatus, args: `{}`,
			work: func(t *testing.T, dir string) string {
				wt := filepath.Join(t.TempDir(), "wt")
				gitTestCmd(t, dir, "worktree", "add", "-q", "-b", "wt", wt)
				writeTestFile(t, wt, "a.txt", "worktree change\n")
				return wt
			},
			want: []string{"## wt", " M a.txt"}},
		{name: "diff clean", tool: newGitDiff, args: `{}`, want: []string{"无改动。"}},
		{name: "diff unstaged", tool: newGitDiff, args: `{}`, setup: stageAndModifyA,
			want: []string{"--- a/a.txt", "-staged", "+unstaged"}, notWant: []string{"-one"}},
		{name: "diff staged", tool: newGitDiff, args: `{"staged":true}`, setup: stageAndModifyA,
			want: []string{"--- a/a.txt", "-one", "+staged"}, notWant: []string{"unstaged"}},
		{name: "diff ignores untracked", tool: newGitDiff, args: `{}`,
			setup: func(t *testing.T, dir string) { writeTestFile(t, dir, "new.txt", "new\n") },
			want:  []string{"无改动。"}},
		{name: "diff path filter", tool: newGitDiff, args: `{"path":"sub"}`, setup: modifyAB,
			want: []string{"--- a/sub/b.txt", "+two changed"}, notWant: []string{"a.txt"}},
		{name: "diff scoped to workDir, paths relative to workDir", tool: newGitDiff, work: inSub, args: `{}`,
			setup: modifyAB, want: []string{"--- a/b.txt", "+two changed"}, notWant: []string{"a.txt", "sub/"}},
		{name: "diff staged paths relative to workDir", tool: newGitDiff, work: inSub, args: `{"staged":true}`,
			setup: func(t *testing.T, dir string) {
				modifyAB(t, dir)
				gitTestCmd(t, dir, "add", ".")
			},
			want: []string{"--- a/b.txt", "+two changed"}, notWant: []string{"a.txt", "sub/"}},
		{name: "diff in a repository whose git dir is under a parent's .git", tool: newGitDiff, args: `{}`,
			work: func(t *testing.T, dir string) string {
				m := filepath.Join(dir, "m")
				if err := os.MkdirAll(filepath.Join(dir, ".git", "modules"), 0o755); err != nil {
					t.Fatal(err)
				}
				gitTestCmd(t, dir, "init", "-q", "--separate-git-dir", filepath.Join(dir, ".git", "modules", "m"), m)
				writeTestFile(t, m, "x.txt", "x\n")
				gitTestCmd(t, m, "add", "x.txt")
				gitTestCmd(t, m, "-c", "user.name=h", "-c", "user.email=h@example.com", "commit", "-q", "-m", "m")
				writeTestFile(t, m, "x.txt", "x changed\n")
				return m
			},
			want: []string{"--- a/x.txt", "+x changed"}},
		{name: "diff path is literal, not a glob", tool: newGitDiff, args: `{"path":"*.txt"}`, setup: modifyAB,
			want: []string{"无改动。"}},
		{name: "diff path is never an option", tool: newGitDiff, args: `{"path":"--output=pwn"}`, setup: modifyAB,
			want: []string{"无改动。"}},
		{name: "diff truncated", tool: newGitDiff, args: `{}`,
			setup: func(t *testing.T, dir string) {
				writeTestFile(t, dir, "big.txt", strings.Repeat("old line\n", 3000))
				gitTestCmd(t, dir, "add", "big.txt")
				gitTestCmd(t, dir, "commit", "-q", "-m", "big")
				writeTestFile(t, dir, "big.txt", strings.Repeat("new line\n", 3000))
			},
			want: []string{"...[输出过长", "diff --git a/big.txt b/big.txt"}},
	}
	for _, tt := range tests {
		for _, mode := range gitToolModes {
			t.Run(mode+"/"+tt.name, func(t *testing.T) {
				dir := newGitTestRepo(t)
				if tt.setup != nil {
					tt.setup(t, dir)
				}
				workDir := dir
				if tt.work != nil {
					workDir = tt.work(t, dir)
				}
				env := gitTestEnv(mode)
				out, err := runGitToolKeepsState(t, dir, tt.tool(workDir, env), tt.args)
				if err != nil {
					t.Fatalf("unexpected error: %v", err)
				}
				checkRanInSandbox(t, env)
				if len(out) > maxOutputLen+200 {
					t.Errorf("output not bounded: %d bytes", len(out))
				}
				for _, w := range tt.want {
					if !strings.Contains(out, w) {
						t.Errorf("output missing %q:\n%s", w, out)
					}
				}
				for _, nw := range tt.notWant {
					if strings.Contains(out, nw) {
						t.Errorf("output should not contain %q:\n%s", nw, out)
					}
				}
			})
		}
	}
}

func TestGitTools_Errors(t *testing.T) {
	outside := t.TempDir()
	writeTestFile(t, outside, "secret.txt", "TOPSECRET\n")
	absOutside, err := json.Marshal(map[string]string{"path": filepath.Join(outside, "secret.txt")})
	if err != nil {
		t.Fatal(err)
	}

	tests := []struct {
		name    string
		tool    func(string, sandbox.Environment) BaseTool
		notRepo bool
		sub     string
		setup   func(t *testing.T, dir string)
		args    string
		wantErr string
	}{
		{name: "relative traversal", tool: newGitDiff, args: `{"path":"../secret.txt"}`, wantErr: "超出工作区"},
		{name: "parent directory", tool: newGitDiff, args: `{"path":".."}`, wantErr: "超出工作区"},
		{name: "absolute path outside", tool: newGitDiff, args: string(absOutside), wantErr: "超出工作区"},
		{name: "invalid arguments", tool: newGitDiff, args: `{"path":1}`, wantErr: "参数解析失败"},
		{name: "path containing NUL", tool: newGitDiff, args: `{"path":"a\u0000b"}`, wantErr: "git 执行失败"},
		{name: "status not a repo", tool: newGitStatus, notRepo: true, args: `{}`, wantErr: "git 执行失败"},
		{name: "diff not a repo", tool: newGitDiff, notRepo: true, args: `{}`, wantErr: "git 执行失败"},
		{name: "git missing", tool: newGitStatus, args: `{}`, wantErr: "未找到 git",
			setup: func(t *testing.T, _ string) { t.Setenv("PATH", t.TempDir()) }},
		{name: "unoverridable filter name", tool: newGitStatus, args: `{}`, wantErr: "无法安全禁用",
			setup: func(t *testing.T, dir string) { gitTestCmd(t, dir, "config", "filter.a=b.clean", "cat") }},
		{name: "git file pointing to another repository", tool: newGitDiff, notRepo: true, args: `{}`,
			wantErr: "不在工作区",
			setup: func(t *testing.T, dir string) {
				other := t.TempDir()
				writeTestFile(t, other, "secret.txt", "TOPSECRET\n")
				gitTestCmd(t, other, "init", "-q")
				gitTestCmd(t, other, "add", ".")
				writeTestFile(t, dir, ".git", "gitdir: "+filepath.Join(other, ".git")+"\n")
			}},
		{name: "git file pointing to another repository with its own core.worktree", tool: newGitDiff,
			notRepo: true, args: `{}`, wantErr: "不在工作区",
			setup: func(t *testing.T, dir string) {
				other := t.TempDir()
				writeTestFile(t, other, "secret.txt", "TOPSECRET\n")
				gitTestCmd(t, other, "init", "-q")
				gitTestCmd(t, other, "add", ".")
				writeTestFile(t, other, "secret.txt", "TOPSECRET changed\n")
				gitTestCmd(t, other, "config", "core.worktree", other)
				writeTestFile(t, dir, ".git", "gitdir: "+filepath.Join(other, ".git")+"\n")
			}},
		{name: "git file pointing at a parent directory's .git", tool: newGitDiff, sub: "child", args: `{}`,
			wantErr: "不在工作区",
			setup: func(t *testing.T, dir string) {
				writeTestFile(t, dir, "secret.txt", "TOPSECRET\n")
				gitTestCmd(t, dir, "add", "secret.txt")
				writeTestFile(t, dir, "child/.git", "gitdir: "+filepath.Join(dir, ".git")+"\n")
			}},
		{name: "core.worktree outside workDir", tool: newGitStatus, args: `{}`, wantErr: "不在工作区",
			setup: func(t *testing.T, dir string) {
				other := t.TempDir()
				writeTestFile(t, other, "TOPSECRET.txt", "x\n")
				gitTestCmd(t, dir, "config", "core.worktree", other)
			}},
	}
	for _, tt := range tests {
		for _, mode := range gitToolModes {
			t.Run(mode+"/"+tt.name, func(t *testing.T) {
				dir := newGitTestRepo(t)
				if tt.notRepo {
					dir = t.TempDir()
					t.Setenv("GIT_CEILING_DIRECTORIES", filepath.Dir(dir))
				}
				if tt.setup != nil {
					tt.setup(t, dir)
				}
				tool := tt.tool(filepath.Join(dir, tt.sub), gitTestEnv(mode))
				out, err := tool.Execute(context.Background(), json.RawMessage(tt.args))
				if err == nil || !strings.Contains(err.Error(), tt.wantErr) {
					t.Fatalf("want error containing %q, got out=%q err=%v", tt.wantErr, out, err)
				}
				if strings.Contains(out+err.Error(), "TOPSECRET") {
					t.Errorf("leaked content outside workDir: %v", err)
				}
			})
		}
	}
}

func touchCmd(markers, name string) string {
	return "touch '" + filepath.Join(markers, name) + "'"
}

// commitNestedRepo 在 dir/inner 提交 x.txt，并把该嵌套仓库以 gitlink 形式暂存到 dir。
func commitNestedRepo(t *testing.T, dir, content string) {
	t.Helper()
	inner := filepath.Join(dir, "inner")
	writeTestFile(t, inner, "x.txt", content)
	if _, err := os.Stat(filepath.Join(inner, ".git")); err != nil {
		gitTestCmd(t, inner, "init", "-q")
	}
	gitTestCmd(t, inner, "add", ".")
	gitTestCmd(t, inner, "-c", "user.name=h", "-c", "user.email=h@example.com", "commit", "-q", "-m", content)
	gitTestCmd(t, dir, "add", "inner")
}

// TestGitTools_HostileRepoRunsNoPrograms 仓库（含嵌套仓库）配置中声明的程序都不得被执行；
// 每个程序一旦执行，就会在 markers 目录留下同名文件。
func TestGitTools_HostileRepoRunsNoPrograms(t *testing.T) {
	type run struct {
		tool func(string, sandbox.Environment) BaseTool
		args string
		want string
	}
	tests := []struct {
		name  string
		setup func(t *testing.T, dir, markers string)
		runs  []run
		extra func(t *testing.T, dir string, git gitRunner)
	}{
		{name: "fsmonitor, filters, diff drivers, pager, hook and nested-repository filter",
			setup: func(t *testing.T, dir, markers string) {
				commitNestedRepo(t, dir, "x\n")
				gitTestCmd(t, dir, "commit", "-q", "-m", "add inner")
				stageAndModifyA(t, dir)

				inner := filepath.Join(dir, "inner")
				gitTestCmd(t, inner, "config", "filter.inner.clean", touchCmd(markers, "inner-filter")+"; cat")
				writeTestFile(t, inner, ".gitattributes", "* filter=inner\n")
				future := time.Now().Add(time.Hour)
				if err := os.Chtimes(filepath.Join(inner, "x.txt"), future, future); err != nil {
					t.Fatal(err)
				}
				for key, value := range map[string]string{
					"core.fsmonitor":       touchCmd(markers, "fsmonitor") + " #",
					"core.pager":           touchCmd(markers, "pager"),
					"filter.evil.clean":    touchCmd(markers, "filter") + "; cat",
					"filter.evil.process":  touchCmd(markers, "process"),
					"filter.evil.required": "true",
					"diff.external":        touchCmd(markers, "external") + " #",
					"diff.evil.command":    touchCmd(markers, "command") + " #",
					"diff.evil.textconv":   touchCmd(markers, "textconv") + "; cat",
				} {
					gitTestCmd(t, dir, "config", key, value)
				}
				writeTestFile(t, dir, ".gitattributes", "*.txt filter=evil diff=evil\n")
				writeTestFile(t, dir, ".git/hooks/post-index-change", "#!/bin/sh\n"+touchCmd(markers, "hook")+"\n")
				if err := os.Chmod(filepath.Join(dir, ".git/hooks/post-index-change"), 0o755); err != nil {
					t.Fatal(err)
				}
			},
			runs: []run{
				{newGitStatus, `{}`, "MM a.txt"},
				{newGitDiff, `{}`, "+unstaged"},
				{newGitDiff, `{"staged":true}`, "+staged"},
				{newGitDiff, `{"path":"a.txt"}`, "+unstaged"},
				{newListTree, `{}`, "  a.txt\n"},
			}},
		{name: "nested repository diff.external reached through diff.submodule=diff",
			setup: func(t *testing.T, dir, markers string) {
				commitNestedRepo(t, dir, "x\n")
				gitTestCmd(t, dir, "commit", "-q", "-m", "add inner")
				commitNestedRepo(t, dir, "y\n")
				gitTestCmd(t, dir, "config", "diff.submodule", "diff")
				gitTestCmd(t, filepath.Join(dir, "inner"), "config", "diff.external", touchCmd(markers, "external")+" #")
			},
			runs: []run{
				{newGitDiff, `{"staged":true}`, "+Subproject commit"},
				{newGitDiff, `{}`, "无改动。"},
				{newGitStatus, `{}`, "M  inner"},
				{newListTree, `{}`, "  a.txt\n"},
			}},
		{name: "filter driver name with shell metacharacters",
			setup: func(t *testing.T, dir, markers string) {
				touch := func(name string) string { return "touch${IFS}" + filepath.Join(markers, name) }
				driver := "q'$(" + touch("q1") + ")'`" + touch("q2") + "`;" + touch("q3") + ";\""
				gitTestCmd(t, dir, "config", "filter."+driver+".clean", touchCmd(markers, "hostile-name-filter")+"; cat")
				writeTestFile(t, dir, ".gitattributes", "* filter="+driver+"\n")
				writeTestFile(t, dir, "a.txt", "changed\n")
			},
			runs: []run{
				{newGitStatus, `{}`, " M a.txt"},
				{newGitDiff, `{}`, "+changed"},
				{newGitDiff, `{"path":"a.txt"}`, "+changed"},
				{newListTree, `{}`, "  a.txt\n"},
			}},
		{name: "partial-clone lazy fetch through a repository-allowed ext:: remote",
			setup: func(t *testing.T, dir, markers string) {
				blob, err := execGit(context.Background(), "-C", dir, "rev-parse", ":a.txt")
				if err != nil {
					t.Fatal(err)
				}
				blob = strings.TrimSpace(blob)
				for key, value := range map[string]string{
					"core.repositoryformatversion": "1",
					"extensions.partialClone":      "origin",
					"remote.origin.promisor":       "true",
					"remote.origin.url":            "ext::sh -c touch% " + filepath.Join(markers, "ext"),
					"protocol.ext.allow":           "always",
				} {
					gitTestCmd(t, dir, "config", key, value)
				}
				if err := os.Remove(filepath.Join(dir, ".git", "objects", blob[:2], blob[2:])); err != nil {
					t.Fatal(err)
				}
				writeTestFile(t, dir, "a.txt", "changed\n")
			},
			runs: []run{
				{newGitStatus, `{}`, " M a.txt"},
				{newGitDiff, `{}`, ""},
				{newGitDiff, `{"staged":true}`, "无改动。"},
				{newListTree, `{}`, "  a.txt\n"},
			},
			// GIT_NO_LAZY_FETCH 生效的 git 不会走到传输层，这里直接经同一 gitRunner 验证传输仍被拒绝。
			extra: func(t *testing.T, dir string, git gitRunner) {
				if _, err := git(context.Background(), "-C", dir, "ls-remote", "origin"); err == nil {
					t.Error("ls-remote through the repository-allowed ext:: remote should fail")
				}
			}},
	}
	for _, tt := range tests {
		for _, mode := range gitToolModes {
			t.Run(mode+"/"+tt.name, func(t *testing.T) {
				dir := newGitTestRepo(t)
				markers := t.TempDir()
				tt.setup(t, dir, markers)
				env := gitTestEnv(mode)
				for _, r := range tt.runs {
					tool := r.tool(dir, env)
					out, err := runGitToolKeepsState(t, dir, tool, r.args)
					if r.want != "" && (err != nil || !strings.Contains(out, r.want)) {
						t.Errorf("%s %s: want output containing %q, got out=%q err=%v", tool.Name(), r.args, r.want, out, err)
					}
					if strings.Contains(out, listTreeNoGitNote) {
						t.Errorf("%s: git call failed, .gitignore filtering not applied", tool.Name())
					}
				}
				checkRanInSandbox(t, env)
				if tt.extra != nil {
					tt.extra(t, dir, newGitRunner(env, dir))
				}
				ran, err := os.ReadDir(markers)
				if err != nil {
					t.Fatal(err)
				}
				for _, m := range ran {
					t.Errorf("git ran a repository-configured program: %s", m.Name())
				}
			})
		}
	}
}

// TestGitTools_SandboxRunsSameGitAsHost 沙箱路径与宿主机路径必须执行完全相同的 git 命令：
// 由 PATH 上的 git 包装脚本记录每次调用的参数与 GIT_* 环境变量，两条路径的记录与输出必须一致。
// sandbox 模式下宿主机 PATH 中没有 git，任何宿主机执行都会失败。
func TestGitTools_SandboxRunsSameGitAsHost(t *testing.T) {
	dir := newGitTestRepo(t)
	stageAndModifyA(t, dir)
	gitTestCmd(t, dir, "config", "filter.lfs.clean", "cat")
	realGit, err := exec.LookPath("git")
	if err != nil {
		t.Fatal(err)
	}
	shimDir := t.TempDir()
	writeTestFile(t, shimDir, "git", "#!/bin/sh\n"+
		"{ printf '%s\\0' \"$@\"; env | grep '^GIT_' | LC_ALL=C sort; printf '\\n--\\n'; } >> \"$H9_GIT_LOG\"\n"+
		"exec "+shellQuote(realGit)+" \"$@\"\n")
	if err := os.Chmod(filepath.Join(shimDir, "git"), 0o755); err != nil {
		t.Fatal(err)
	}
	t.Setenv("GIT_DIR", filepath.Join(t.TempDir(), ".git"))
	t.Setenv("GIT_INDEX_FILE", filepath.Join(t.TempDir(), "index"))
	t.Setenv("GIT_ALLOW_PROTOCOL", "file")
	t.Setenv("GIT_NO_LAZY_FETCH", "0")
	shimPath := shimDir + string(os.PathListSeparator) + os.Getenv("PATH")

	calls := []struct {
		tool func(string, sandbox.Environment) BaseTool
		args string
	}{
		{newGitStatus, `{}`},
		{newGitDiff, `{}`},
		{newGitDiff, `{"staged":true,"path":"a.txt"}`},
		{newListTree, `{}`},
	}
	records := map[string]string{}
	for _, mode := range gitToolModes {
		logFile := filepath.Join(t.TempDir(), "git.log")
		t.Setenv("H9_GIT_LOG", logFile)
		env := gitTestEnv(mode)
		t.Setenv("PATH", shimPath)
		if sb, ok := env.(*localSandbox); ok {
			sb.path = shimPath
			t.Setenv("PATH", t.TempDir())
		}
		var outs []string
		for _, c := range calls {
			out, err := runGitToolKeepsState(t, dir, c.tool(dir, env), c.args)
			if err != nil {
				t.Fatalf("%s %s: %v", mode, c.args, err)
			}
			outs = append(outs, out)
		}
		checkRanInSandbox(t, env)
		log, err := os.ReadFile(logFile)
		if err != nil {
			t.Fatal(err)
		}
		records[mode] = string(log) + strings.Join(outs, "\n")
	}
	if records["host"] != records["sandbox"] {
		t.Errorf("sandbox path ran different git commands than the host path:\nhost:\n%q\nsandbox:\n%q", records["host"], records["sandbox"])
	}
	for _, want := range []string{"GIT_ALLOW_PROTOCOL=\n", "GIT_NO_LAZY_FETCH=1\n", "--no-optional-locks\x00", "filter.lfs.clean=\x00"} {
		if !strings.Contains(records["host"], want) {
			t.Errorf("git invocations missing %q:\n%q", want, records["host"])
		}
	}
	for _, notWant := range []string{"GIT_DIR=", "GIT_INDEX_FILE="} {
		if strings.Contains(records["host"], notWant) {
			t.Errorf("git invocations should not inherit %q", notWant)
		}
	}
}

// TestGitTools_SandboxQuotesHostileValues 路径参数与工作区路径中的引号、命令替换、分号、换行、
// 前导 "-" 等只能作为字面量到达 git，既不能执行命令，也不能变成选项。
func TestGitTools_SandboxQuotesHostileValues(t *testing.T) {
	names := []string{
		"sp ace.txt", "it's.txt", `say "hi".txt`, "$(touch pwned).txt", "`touch pwned`.txt",
		"x;touch pwned;.txt", "new\nline.txt", "-n.txt", "--output=pwned.txt", `back\slash.txt`, "$HOME.txt",
	}
	for _, mode := range gitToolModes {
		t.Run(mode, func(t *testing.T) {
			repo := newGitTestRepo(t)
			for _, name := range names {
				writeTestFile(t, repo, name, "old\n")
			}
			gitTestCmd(t, repo, "add", ".")
			gitTestCmd(t, repo, "commit", "-q", "-m", "hostile names")
			for i, name := range names {
				writeTestFile(t, repo, name, fmt.Sprintf("new %d\n", i))
			}
			parent := t.TempDir()
			dir := filepath.Join(parent, "-w a'b\"c $(touch pwned) `touch pwned` ;touch pwned; $PATH")
			if err := os.Rename(repo, dir); err != nil {
				t.Fatal(err)
			}
			env := gitTestEnv(mode)
			for i, name := range names {
				args, err := json.Marshal(map[string]string{"path": name})
				if err != nil {
					t.Fatal(err)
				}
				out, err := runGitToolKeepsState(t, dir, newGitDiff(dir, env), string(args))
				if err != nil || !strings.Contains(out, fmt.Sprintf("+new %d\n", i)) || strings.Count(out, "diff --git") != 1 {
					t.Errorf("path %q: want only its own diff, got out=%q err=%v", name, out, err)
				}
			}
			if out, err := runGitToolKeepsState(t, dir, newGitStatus(dir, env), `{}`); err != nil || !strings.Contains(out, "## main") {
				t.Errorf("status in hostile workDir: out=%q err=%v", out, err)
			}
			checkRanInSandbox(t, env)
			if entries, err := os.ReadDir(parent); err != nil || len(entries) != 1 {
				t.Errorf("unexpected entries next to workDir: %v %v", entries, err)
			}
			if _, err := os.Stat(filepath.Join(dir, "pwned")); err == nil {
				t.Error("a hostile value ran a command")
			}
		})
	}
}

// TestGitTools_SandboxFailures 沙箱内没有 git 或沙箱调用失败时返回错误，绝不回退到宿主机执行。
func TestGitTools_SandboxFailures(t *testing.T) {
	tests := []struct {
		name    string
		env     func(t *testing.T) sandbox.Environment
		wantErr string
	}{
		{name: "no git inside the sandbox", wantErr: "沙箱内未找到 git",
			env: func(t *testing.T) sandbox.Environment { return &localSandbox{path: t.TempDir()} }},
		{name: "sandbox command fails", wantErr: "container abc is not running",
			env: func(*testing.T) sandbox.Environment {
				return &mockEnv{runOut: fmt.Sprintf("执行报错: %v\n输出:\n%s", "exit status 1", "Error response from daemon: container abc is not running")}
			}},
		{name: "sandbox returns an error", wantErr: "docker unavailable",
			env: func(*testing.T) sandbox.Environment { return &mockEnv{runErr: errors.New("docker unavailable")} }},
	}
	for _, tt := range tests {
		for _, tool := range []func(string, sandbox.Environment) BaseTool{newGitStatus, newGitDiff} {
			dir := newGitTestRepo(t)
			writeTestFile(t, dir, "a.txt", "changed\n")
			out, err := runGitToolKeepsState(t, dir, tool(dir, tt.env(t)), `{}`)
			if err == nil || !strings.Contains(err.Error(), tt.wantErr) {
				t.Errorf("%s: want error containing %q, got out=%q err=%v", tt.name, tt.wantErr, out, err)
			}
		}
	}
}
