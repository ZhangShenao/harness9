package tools

import (
	"context"
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/ZhangShenao/harness9/v2/internal/sandbox"
)

func newListTree(workDir string, env sandbox.Environment) BaseTool {
	return NewListTreeTool(workDir, ListTreeWithEnvironment(env))
}

func treeLines(lines ...string) string { return strings.Join(lines, "\n") + "\n" }

// newListTreeDir 返回含 a.txt 的工作区：git 为 true 时是 newGitTestRepo 的仓库，否则是隔离了上级仓库的普通目录。
func newListTreeDir(t *testing.T, git bool) string {
	t.Helper()
	if git {
		return newGitTestRepo(t)
	}
	t.Setenv("GIT_CONFIG_GLOBAL", os.DevNull)
	t.Setenv("GIT_CONFIG_NOSYSTEM", "1")
	dir := t.TempDir()
	t.Setenv("GIT_CEILING_DIRECTORIES", filepath.Dir(dir))
	writeTestFile(t, dir, "a.txt", "one\n")
	return dir
}

func writeTestFiles(t *testing.T, dir string, rels ...string) {
	t.Helper()
	for _, rel := range rels {
		writeTestFile(t, dir, rel, "x\n")
	}
}

func symlinkTest(t *testing.T, target, link string) {
	t.Helper()
	if err := os.Symlink(target, link); err != nil {
		t.Skipf("symlink not supported: %v", err)
	}
}

func TestListTree_Definition(t *testing.T) {
	tool := newListTree("/tmp", nil)
	def := tool.Definition()
	if tool.Name() != "list_tree" || def.Name != "list_tree" || def.Description == "" || def.InputSchema == nil {
		t.Errorf("unexpected definition %+v", def)
	}
}

func TestListTree_Execute(t *testing.T) {
	deep := func(t *testing.T, dir string) { writeTestFiles(t, dir, "b/c/d/e.txt", "b/f.txt") }
	escape := func(t *testing.T, dir string) {
		outside := t.TempDir()
		writeTestFiles(t, outside, "secret.txt", "sub/secret.txt")
		symlinkTest(t, outside, filepath.Join(dir, "out"))
	}
	noGit := listTreeNoGitNote + "\n"
	defaultTree := treeLines("./", "  a.txt", "  b/", "    c/", "      d/", "    f.txt") + noGit
	tests := []struct {
		name    string
		git     bool
		setup   func(t *testing.T, dir string)
		work    func(t *testing.T, dir string) string
		args    string
		want    string
		wantErr string
	}{
		{name: "default depth is 3", setup: deep, args: `{}`, want: defaultTree},
		{name: "non-positive limits use the defaults", setup: deep, args: `{"max_depth":-1,"max_entries":0}`, want: defaultTree},
		{name: "max_depth 1 lists direct children only", setup: deep, args: `{"max_depth":1}`,
			want: treeLines("./", "  a.txt", "  b/") + noGit},
		{name: "large max_depth lists the whole tree", setup: deep, args: `{"max_depth":1000}`,
			want: treeLines("./", "  a.txt", "  b/", "    c/", "      d/", "        e.txt", "    f.txt") + noGit},
		{name: "max_entries truncates with a notice", setup: deep, args: `{"max_entries":2}`,
			want: treeLines("./", "  a.txt", "  b/",
				"...[已列出 2 个条目，达到 max_entries 上限，其余条目未列出；可用 path 指定子目录或减小 max_depth]") + noGit},
		{name: "entries are sorted by name", args: `{}`,
			setup: func(t *testing.T, dir string) { writeTestFiles(t, dir, "b.txt", "_x", "A.txt") },
			want:  treeLines("./", "  A.txt", "  _x", "  a.txt", "  b.txt") + noGit},
		{name: "path lists a subdirectory", setup: deep, args: `{"path":"b"}`,
			want: treeLines("b/", "  c/", "    d/", "      e.txt", "  f.txt") + noGit},
		{name: "empty directory", args: `{"path":"empty"}`,
			setup: func(t *testing.T, dir string) {
				if err := os.Mkdir(filepath.Join(dir, "empty"), 0o755); err != nil {
					t.Fatal(err)
				}
			},
			want: treeLines("empty/") + noGit},
		{name: "path with ../ is refused", args: `{"path":"../"}`, wantErr: "超出工作区范围"},
		{name: "absolute path outside workDir is refused", args: `{"path":"/"}`, wantErr: "超出工作区范围"},
		{name: "symlink escaping workDir is refused as path", setup: escape, args: `{"path":"out"}`, wantErr: "指向工作区之外"},
		{name: "path through a symlink escaping workDir is refused", setup: escape, args: `{"path":"out/sub"}`, wantErr: "指向工作区之外"},
		{name: "symlinked directories are listed, not descended", args: `{}`,
			setup: func(t *testing.T, dir string) {
				deep(t, dir)
				escape(t, dir)
				symlinkTest(t, "b", filepath.Join(dir, "in"))
			},
			want: treeLines("./", "  a.txt", "  b/", "    c/", "      d/", "    f.txt", "  in@", "  out@") + noGit},
		{name: "symlink inside workDir is resolved as path", args: `{"path":"in","max_depth":1}`,
			setup: func(t *testing.T, dir string) {
				deep(t, dir)
				symlinkTest(t, "b", filepath.Join(dir, "in"))
			},
			want: treeLines("b/", "  c/", "  f.txt") + noGit},
		{name: "skip-list directories are hidden, files with those names are not", args: `{}`,
			setup: func(t *testing.T, dir string) {
				writeTestFiles(t, dir, "node_modules/x.js", "vendor/v.go", "dist/d.js", "target/t.o",
					"__pycache__/p.pyc", ".venv/bin/python", "build")
			},
			want: treeLines("./", "  a.txt", "  build") + noGit},
		{name: ".git is hidden when it is a file", args: `{}`,
			setup: func(t *testing.T, dir string) { writeTestFile(t, dir, ".git", "gitdir: nowhere\n") },
			want:  treeLines("./", "  a.txt") + noGit},
		{name: "outside a git repository .gitignore is not applied and the output says so", args: `{}`,
			setup: func(t *testing.T, dir string) { writeTestFile(t, dir, ".gitignore", "a.txt\n") },
			want:  treeLines("./", "  .gitignore", "  a.txt") + noGit},
		{name: "missing path", args: `{"path":"nope"}`, wantErr: "no such file or directory"},
		{name: "path to a file is refused", args: `{"path":"a.txt"}`, wantErr: "不是目录"},
		{name: "git: .git, ignored file and ignored directory are hidden", git: true, args: `{}`,
			setup: func(t *testing.T, dir string) {
				writeTestFile(t, dir, ".gitignore", "*.log\nout/\n")
				writeTestFiles(t, dir, "x.log", "out/o.txt", "keep.txt")
			},
			want: treeLines("./", "  .gitignore", "  a.txt", "  keep.txt", "  sub/", "    b.txt")},
		{name: "git: nested .gitignore applies to its own directory", git: true, args: `{}`,
			setup: func(t *testing.T, dir string) {
				writeTestFile(t, dir, "sub/.gitignore", "secret.txt\n")
				writeTestFiles(t, dir, "sub/secret.txt", "secret.txt")
			},
			want: treeLines("./", "  a.txt", "  secret.txt", "  sub/", "    .gitignore", "    b.txt")},
		{name: "git: tracked files stay listed when a pattern matches them", git: true, args: `{}`,
			setup: func(t *testing.T, dir string) { writeTestFile(t, dir, ".gitignore", "a.txt\n") },
			want:  treeLines("./", "  .gitignore", "  a.txt", "  sub/", "    b.txt")},
		{name: "git: path subdirectory honors the root .gitignore", git: true, args: `{"path":"sub"}`,
			setup: func(t *testing.T, dir string) {
				writeTestFile(t, dir, ".gitignore", "*.log\n")
				writeTestFiles(t, dir, "sub/x.log")
			},
			want: treeLines("sub/", "  b.txt")},
		{name: "git: path inside an ignored directory lists its contents", git: true, args: `{"path":"out"}`,
			setup: func(t *testing.T, dir string) {
				writeTestFile(t, dir, ".gitignore", "out/\n")
				writeTestFiles(t, dir, "out/o.txt")
			},
			want: treeLines("out/", "  o.txt")},
		{name: "git: workDir below the repository root", git: true, args: `{}`,
			work: func(_ *testing.T, dir string) string { return filepath.Join(dir, "sub") },
			setup: func(t *testing.T, dir string) {
				writeTestFile(t, dir, ".gitignore", "*.log\n")
				writeTestFiles(t, dir, "sub/x.log", "sub/inner/y.log", "sub/inner/z.txt")
			},
			want: treeLines("./", "  b.txt", "  inner/", "    z.txt")},
	}
	for _, tt := range tests {
		for _, mode := range gitToolModes {
			t.Run(mode+"/"+tt.name, func(t *testing.T) {
				dir := newListTreeDir(t, tt.git)
				if tt.setup != nil {
					tt.setup(t, dir)
				}
				workDir := dir
				if tt.work != nil {
					workDir = tt.work(t, dir)
				}
				env := gitTestEnv(mode)
				out, err := runGitToolKeepsState(t, dir, newListTree(workDir, env), tt.args)
				if tt.wantErr != "" {
					if err == nil || !strings.Contains(err.Error(), tt.wantErr) {
						t.Fatalf("want error containing %q, got out=%q err=%v", tt.wantErr, out, err)
					}
					return
				}
				if err != nil {
					t.Fatalf("unexpected error: %v", err)
				}
				checkRanInSandbox(t, env)
				if out != tt.want {
					t.Errorf("output mismatch:\ngot:\n%s\nwant:\n%s", out, tt.want)
				}
			})
		}
	}
}

// TestListTree_SandboxWithoutGit 沙箱内没有 git 时不按 .gitignore 过滤并注明，绝不回退到宿主机执行 git。
func TestListTree_SandboxWithoutGit(t *testing.T) {
	dir := newGitTestRepo(t)
	writeTestFile(t, dir, ".gitignore", "*.log\n")
	writeTestFiles(t, dir, "x.log")
	env := &localSandbox{path: t.TempDir()}
	out, err := runGitToolKeepsState(t, dir, newListTree(dir, env), `{"max_depth":1}`)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	checkRanInSandbox(t, env)
	want := treeLines("./", "  .gitignore", "  a.txt", "  sub/", "  x.log", listTreeNoGitNote)
	if out != want {
		t.Errorf("output mismatch:\ngot:\n%s\nwant:\n%s", out, want)
	}
}

// blockingEnv 的 RunBash 一直阻塞到 ctx 结束。
type blockingEnv struct{ localSandbox }

func (e *blockingEnv) RunBash(ctx context.Context, _, _ string) (string, error) {
	<-ctx.Done()
	return "", ctx.Err()
}

// TestListTree_GitQueryLimits .gitignore 查询超时或输出过大时按查询失败处理：不过滤并注明，工具本身不报错。
func TestListTree_GitQueryLimits(t *testing.T) {
	t.Run("timeout", func(t *testing.T) {
		old := gitIgnoredTimeout
		gitIgnoredTimeout = 50 * time.Millisecond
		t.Cleanup(func() { gitIgnoredTimeout = old })
		dir := newListTreeDir(t, false)
		ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		out, err := newListTree(dir, &blockingEnv{}).Execute(ctx, json.RawMessage(`{}`))
		if want := treeLines("./", "  a.txt", listTreeNoGitNote); err != nil || out != want {
			t.Errorf("got out=%q err=%v, want %q", out, err, want)
		}
	})
	t.Run("output over the limit", func(t *testing.T) {
		dir := newGitTestRepo(t)
		writeTestFile(t, dir, ".gitignore", "*.log\n")
		writeTestFiles(t, dir, "x.log")
		realGit, err := exec.LookPath("git")
		if err != nil {
			t.Fatal(err)
		}
		shimDir := t.TempDir()
		writeTestFile(t, shimDir, "git", "#!/bin/sh\n"+
			"for a; do [ \"$a\" = ls-files ] && exec head -c "+strconv.Itoa(gitIgnoredMaxOutput+1)+" /dev/zero; done\n"+
			"exec "+shellQuote(realGit)+" \"$@\"\n")
		if err := os.Chmod(filepath.Join(shimDir, "git"), 0o755); err != nil {
			t.Fatal(err)
		}
		t.Setenv("PATH", shimDir+string(os.PathListSeparator)+os.Getenv("PATH"))
		out, err := runGitToolKeepsState(t, dir, newListTree(dir, nil), `{"max_depth":1}`)
		if want := treeLines("./", "  .gitignore", "  a.txt", "  sub/", "  x.log", listTreeNoGitNote); err != nil || out != want {
			t.Errorf("got out=%q err=%v, want %q", out, err, want)
		}
	})
}

// TestListTree_HidesSensitivePaths 受保护的敏感路径不列出，按经符号链接的工作区路径与解析后的真实路径都要匹配。
func TestListTree_HidesSensitivePaths(t *testing.T) {
	dir := newListTreeDir(t, false)
	writeTestFiles(t, dir, "keys/id", "real/id")
	realDir, err := filepath.EvalSymlinks(dir)
	if err != nil {
		t.Fatal(err)
	}
	link := filepath.Join(t.TempDir(), "ws")
	symlinkTest(t, dir, link)
	old := hardSensitivePaths
	hardSensitivePaths = []string{filepath.Join(link, "keys"), filepath.Join(realDir, "real")}
	t.Cleanup(func() { hardSensitivePaths = old })
	out, err := newListTree(link, nil).Execute(context.Background(), json.RawMessage(`{}`))
	if want := treeLines("./", "  a.txt", listTreeNoGitNote); err != nil || out != want {
		t.Errorf("got out=%q err=%v, want %q", out, err, want)
	}
}
