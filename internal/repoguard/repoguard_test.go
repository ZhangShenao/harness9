// Package repoguard 提供基于 Go AST 与仓库契约的机器可执行守护测试，
// 将原本散落在 AGENTS.md 与技能文档中的编码、测试、安全及双语文档规则固化为自动化检查。
package repoguard

import (
	"bytes"
	"go/ast"
	"go/parser"
	"go/token"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"runtime"
	"strconv"
	"strings"
	"testing"
	"unicode"

	"github.com/ZhangShenao/harness9/v2/internal/skills"
)

func repoRoot(t *testing.T) string {
	t.Helper()
	_, file, _, ok := runtime.Caller(0)
	if !ok {
		t.Fatal("failed to locate current test file")
	}
	// internal/repoguard/repoguard_test.go -> repo root
	return filepath.Clean(filepath.Join(filepath.Dir(file), "..", ".."))
}

func walkGoFiles(t *testing.T, root string, dirs []string, includeTests bool) []string {
	t.Helper()
	var files []string
	for _, d := range dirs {
		base := filepath.Join(root, d)
		err := filepath.WalkDir(base, func(path string, entry os.DirEntry, err error) error {
			if err != nil {
				return err
			}
			if entry.IsDir() {
				return nil
			}
			if !strings.HasSuffix(entry.Name(), ".go") {
				return nil
			}
			if !includeTests && strings.HasSuffix(entry.Name(), "_test.go") {
				return nil
			}
			files = append(files, path)
			return nil
		})
		if err != nil {
			t.Fatalf("walk %s: %v", base, err)
		}
	}
	return files
}

// TestLogFormatCompliance 强制所有生产代码中的 log.Print* 调用必须经由 internal/logfmt 格式化，
// 替代 AGENTS.md §3.8 的文字约定。
func TestLogFormatCompliance(t *testing.T) {
	root := repoRoot(t)
	files := walkGoFiles(t, root, []string{"internal", "cmd"}, false)
	fset := token.NewFileSet()

	for _, path := range files {
		rel, _ := filepath.Rel(root, path)
		f, err := parser.ParseFile(fset, path, nil, 0)
		if err != nil {
			t.Fatalf("parse %s: %v", rel, err)
		}

		// 检查是否导入标准库 log
		logAlias := ""
		for _, imp := range f.Imports {
			v, err := strconv.Unquote(imp.Path.Value)
			if err != nil {
				continue
			}
			if v == "log" {
				if imp.Name != nil {
					logAlias = imp.Name.Name
				} else {
					logAlias = "log"
				}
				break
			}
		}
		if logAlias == "" {
			continue
		}

		ast.Inspect(f, func(n ast.Node) bool {
			call, ok := n.(*ast.CallExpr)
			if !ok {
				return true
			}
			sel, ok := call.Fun.(*ast.SelectorExpr)
			if !ok {
				return true
			}
			ident, ok := sel.X.(*ast.Ident)
			if !ok || ident.Name != logAlias {
				return true
			}
			switch sel.Sel.Name {
			case "Print", "Printf", "Println":
				if !usesLogfmt(call.Args) {
					pos := fset.Position(call.Pos())
					t.Errorf("%s:%d: bare %s.%s call must use internal/logfmt formatting", rel, pos.Line, logAlias, sel.Sel.Name)
				}
			}
			return true
		})
	}
}

func usesLogfmt(args []ast.Expr) bool {
	if len(args) != 1 {
		return false
	}
	call, ok := args[0].(*ast.CallExpr)
	if !ok {
		return false
	}
	sel, ok := call.Fun.(*ast.SelectorExpr)
	if !ok {
		return false
	}
	ident, ok := sel.X.(*ast.Ident)
	return ok && ident.Name == "logfmt"
}

// TestPackageNaming 强制包名为小写单单词、不含下划线（_test 后缀除外），
// 替代 AGENTS.md §3.2 命名规范中的包名文字约束。
func TestPackageNaming(t *testing.T) {
	root := repoRoot(t)
	files := walkGoFiles(t, root, []string{"internal", "cmd"}, true)
	fset := token.NewFileSet()

	for _, path := range files {
		rel, _ := filepath.Rel(root, path)
		f, err := parser.ParseFile(fset, path, nil, parser.PackageClauseOnly)
		if err != nil {
			t.Fatalf("parse %s: %v", rel, err)
		}
		name := strings.TrimSuffix(f.Name.Name, "_test")
		if strings.Contains(name, "_") {
			t.Errorf("%s: package name %q must not contain underscores", rel, f.Name.Name)
		}
		for _, r := range name {
			if unicode.IsUpper(r) {
				t.Errorf("%s: package name %q must be lowercase", rel, f.Name.Name)
				break
			}
		}
	}
}

// TestNoScreamingSnakeConstants 强制常量不使用全大写下划线风格，
// 替代 AGENTS.md §3.2 命名规范中的常量文字约束。
func TestNoScreamingSnakeConstants(t *testing.T) {
	root := repoRoot(t)
	files := walkGoFiles(t, root, []string{"internal", "cmd"}, false)
	fset := token.NewFileSet()

	for _, path := range files {
		rel, _ := filepath.Rel(root, path)
		f, err := parser.ParseFile(fset, path, nil, 0)
		if err != nil {
			t.Fatalf("parse %s: %v", rel, err)
		}
		for _, decl := range f.Decls {
			gen, ok := decl.(*ast.GenDecl)
			if !ok || gen.Tok != token.CONST {
				continue
			}
			for _, spec := range gen.Specs {
				vs, ok := spec.(*ast.ValueSpec)
				if !ok {
					continue
				}
				for _, ident := range vs.Names {
					if isScreamingSnake(ident.Name) {
						pos := fset.Position(ident.Pos())
						t.Errorf("%s:%d: constant %q must use PascalCase or camelCase, not SCREAMING_SNAKE_CASE", rel, pos.Line, ident.Name)
					}
				}
			}
		}
	}
}

func isScreamingSnake(name string) bool {
	if !strings.Contains(name, "_") || len(name) < 3 {
		return false
	}
	hasUpper := false
	for _, r := range name {
		if unicode.IsLower(r) {
			return false
		}
		if unicode.IsUpper(r) {
			hasUpper = true
		}
	}
	return hasUpper
}

// TestErrorMessageStyle 强制 errors.New / fmt.Errorf 字面量不以英文句号结尾，
// 替代 AGENTS.md §3.3 的错误消息格式说明。
func TestErrorMessageStyle(t *testing.T) {
	root := repoRoot(t)
	files := walkGoFiles(t, root, []string{"internal", "cmd"}, false)
	fset := token.NewFileSet()

	for _, path := range files {
		rel, _ := filepath.Rel(root, path)
		f, err := parser.ParseFile(fset, path, nil, 0)
		if err != nil {
			t.Fatalf("parse %s: %v", rel, err)
		}
		ast.Inspect(f, func(n ast.Node) bool {
			call, ok := n.(*ast.CallExpr)
			if !ok || len(call.Args) == 0 {
				return true
			}
			sel, ok := call.Fun.(*ast.SelectorExpr)
			if !ok {
				return true
			}
			pkg, ok := sel.X.(*ast.Ident)
			if !ok {
				return true
			}
			if !((pkg.Name == "errors" && sel.Sel.Name == "New") || (pkg.Name == "fmt" && sel.Sel.Name == "Errorf")) {
				return true
			}
			lit, ok := call.Args[0].(*ast.BasicLit)
			if !ok || lit.Kind != token.STRING {
				return true
			}
			msg, err := strconv.Unquote(lit.Value)
			if err != nil {
				return true
			}
			if strings.HasSuffix(msg, ".") {
				pos := fset.Position(lit.Pos())
				t.Errorf("%s:%d: error string %q must not end with a period", rel, pos.Line, msg)
			}
			return true
		})
	}
}

// TestNoThirdPartyTestAssertions 强制测试只使用标准库 testing，不引入第三方断言库，
// 替代 AGENTS.md §3.5 与 skills/go-coding-standards 的文字说明。
func TestNoThirdPartyTestAssertions(t *testing.T) {
	banned := []string{
		"github.com/stretchr/testify",
		"github.com/onsi/ginkgo",
		"github.com/onsi/gomega",
		"gotest.tools",
		"github.com/matryer/is",
		"github.com/frankban/quicktest",
	}

	root := repoRoot(t)
	files := walkGoFiles(t, root, []string{"internal", "cmd"}, true)
	fset := token.NewFileSet()

	for _, path := range files {
		rel, _ := filepath.Rel(root, path)
		f, err := parser.ParseFile(fset, path, nil, parser.ImportsOnly)
		if err != nil {
			t.Fatalf("parse %s: %v", rel, err)
		}
		for _, imp := range f.Imports {
			v, err := strconv.Unquote(imp.Path.Value)
			if err != nil {
				continue
			}
			for _, b := range banned {
				if v == b || strings.HasPrefix(v, b+"/") {
					t.Errorf("%s: banned third-party assertion library %q; use stdlib testing", rel, v)
				}
			}
		}
	}
}

// TestEvalDatasetHermeticAndNonRegression 强制 internal/evals/dataset/ 下每个 Test* 函数
// 首行调用 evals.SetupHermeticEnv(t)，且测试函数总数不低于基线 20 个，
// 替代 AGENTS.md §5.8 的文字约定。
func TestEvalDatasetHermeticAndNonRegression(t *testing.T) {
	root := repoRoot(t)
	dsDir := filepath.Join(root, "internal", "evals", "dataset")
	entries, err := os.ReadDir(dsDir)
	if err != nil {
		t.Fatalf("read dataset dir: %v", err)
	}

	fset := token.NewFileSet()
	testCount := 0
	for _, entry := range entries {
		if entry.IsDir() || !strings.HasSuffix(entry.Name(), "_test.go") {
			continue
		}
		path := filepath.Join(dsDir, entry.Name())
		f, err := parser.ParseFile(fset, path, nil, 0)
		if err != nil {
			t.Fatalf("parse %s: %v", entry.Name(), err)
		}
		for _, decl := range f.Decls {
			fn, ok := decl.(*ast.FuncDecl)
			if !ok || fn.Recv != nil || !strings.HasPrefix(fn.Name.Name, "Test") {
				continue
			}
			testCount++
			if fn.Body == nil || len(fn.Body.List) == 0 || !isSetupHermeticCall(fn.Body.List[0]) {
				pos := fset.Position(fn.Pos())
				t.Errorf("internal/evals/dataset/%s:%d: %s must call evals.SetupHermeticEnv(t) as its first statement", entry.Name(), pos.Line, fn.Name.Name)
			}
		}
	}

	const minDatasetTests = 20
	if testCount < minDatasetTests {
		t.Errorf("eval dataset test count regressed: got %d, want >= %d", testCount, minDatasetTests)
	}
}

func isSetupHermeticCall(stmt ast.Stmt) bool {
	exprStmt, ok := stmt.(*ast.ExprStmt)
	if !ok {
		return false
	}
	call, ok := exprStmt.X.(*ast.CallExpr)
	if !ok {
		return false
	}
	sel, ok := call.Fun.(*ast.SelectorExpr)
	if !ok {
		return false
	}
	pkg, ok := sel.X.(*ast.Ident)
	return ok && pkg.Name == "evals" && sel.Sel.Name == "SetupHermeticEnv"
}

// TestBilingualDocParity 强制 docs/核心功能/ 与 docs/core-features-en/ 文件名一一对应，
// 替代 AGENTS.md §5.9 的文字说明。
func TestBilingualDocParity(t *testing.T) {
	root := repoRoot(t)
	zhDir := filepath.Join(root, "docs", "核心功能")
	enDir := filepath.Join(root, "docs", "core-features-en")

	zhFiles := listMarkdownFiles(t, zhDir)
	enFiles := listMarkdownFiles(t, enDir)

	for name := range zhFiles {
		if !enFiles[name] {
			t.Errorf("missing English counterpart: docs/core-features-en/%s", name)
		}
	}
	for name := range enFiles {
		if !zhFiles[name] {
			t.Errorf("missing Chinese counterpart: docs/核心功能/%s", name)
		}
	}
}

// TestGuideIndexes keeps GitHub navigation in sync with both sets of source pages.
func TestGuideIndexes(t *testing.T) {
	root := filepath.Join(repoRoot(t), "docs")
	for dir, index := range map[string]string{
		"core-features-en": "README.md",
		"核心功能":             "README.zh-CN.md",
	} {
		data, err := os.ReadFile(filepath.Join(root, index))
		if err != nil {
			t.Fatal(err)
		}
		for page := range listMarkdownFiles(t, filepath.Join(root, dir)) {
			target := "](" + dir + "/" + page + ")"
			if !bytes.Contains(data, []byte(target)) {
				t.Errorf("docs/%s is missing a link to %s/%s", index, dir, page)
			}
		}
	}
}

func listMarkdownFiles(t *testing.T, dir string) map[string]bool {
	t.Helper()
	entries, err := os.ReadDir(dir)
	if err != nil {
		t.Fatalf("read dir %s: %v", dir, err)
	}
	out := make(map[string]bool, len(entries))
	for _, e := range entries {
		if !e.IsDir() && strings.HasSuffix(e.Name(), ".md") {
			out[e.Name()] = true
		}
	}
	return out
}

// TestFileToolsUseSafePath 强制内置文件工具调用 safePath 进行路径沙箱校验，
// 替代 AGENTS.md §6.2 的文字说明。
func TestFileToolsUseSafePath(t *testing.T) {
	root := repoRoot(t)
	fileTools := []string{
		"internal/tools/read_file.go",
		"internal/tools/write_file.go",
		"internal/tools/edit_file.go",
		"internal/tools/git_diff.go",
		"internal/tools/list_tree.go",
	}
	fset := token.NewFileSet()

	for _, rel := range fileTools {
		path := filepath.Join(root, rel)
		f, err := parser.ParseFile(fset, path, nil, 0)
		if err != nil {
			t.Fatalf("parse %s: %v", rel, err)
		}
		found := false
		ast.Inspect(f, func(n ast.Node) bool {
			call, ok := n.(*ast.CallExpr)
			if !ok {
				return true
			}
			if ident, ok := call.Fun.(*ast.Ident); ok && ident.Name == "safePath" {
				found = true
				return false
			}
			return true
		})
		if !found {
			t.Errorf("%s must call safePath() to enforce workDir sandbox boundary", rel)
		}
	}
}

// TestEnvIgnoredByGit 强制 .gitignore 包含 .env，替代 AGENTS.md §6.6 安全约束。
func TestEnvIgnoredByGit(t *testing.T) {
	root := repoRoot(t)
	data, err := os.ReadFile(filepath.Join(root, ".gitignore"))
	if err != nil {
		t.Fatalf("read .gitignore: %v", err)
	}
	for _, line := range strings.Split(string(data), "\n") {
		if strings.TrimSpace(line) == ".env" {
			return
		}
	}
	t.Error(".gitignore must contain .env to prevent committing secrets")
}

// TestSkillsFrontmatterValid 校验 skills/ 下每个技能目录都具备合法 SKILL.md frontmatter。
func TestSkillsFrontmatterValid(t *testing.T) {
	root := repoRoot(t)
	skillsDir := filepath.Join(root, "skills")
	entries, err := os.ReadDir(skillsDir)
	if os.IsNotExist(err) {
		return
	}
	if err != nil {
		t.Fatalf("read skills dir: %v", err)
	}

	idx, err := skills.LoadSkills(skillsDir)
	if err != nil {
		t.Fatalf("LoadSkills(%s): %v", skillsDir, err)
	}

	expectedDirs := 0
	for _, e := range entries {
		if !e.IsDir() || strings.HasPrefix(e.Name(), ".") {
			continue
		}
		expectedDirs++
		if _, err := idx.GetFullContent(e.Name()); err != nil {
			t.Errorf("skills/%s/SKILL.md failed to load or name does not match directory %q: %v", e.Name(), e.Name(), err)
		}
	}
	if len(idx.Names()) != expectedDirs {
		t.Errorf("loaded %d skills, want %d", len(idx.Names()), expectedDirs)
	}
}

// TestAgentsMdBudget 强制根目录 AGENTS.md 体积不超过 4096 字节，
// 防止指令文档再次膨胀导致上下文截断（32KB 上限）与 token 浪费。
func TestAgentsMdBudget(t *testing.T) {
	const maxAgentsMdBytes = 4096
	root := repoRoot(t)
	info, err := os.Stat(filepath.Join(root, "AGENTS.md"))
	if err != nil {
		t.Fatalf("stat AGENTS.md: %v", err)
	}
	if info.Size() > maxAgentsMdBytes {
		t.Errorf("AGENTS.md size is %d bytes, exceeds %d-byte budget; move enforceable rules to internal/repoguard/", info.Size(), maxAgentsMdBytes)
	}
}

// TestNoHardcodedSecrets 扫描 Git 已跟踪的文本文件，防止真实密钥（飞书 App Secret、
// Anthropic/GitHub/AWS 凭据等）误提交到代码或文档中。
// 仅扫描已跟踪文件（通过 git ls-files），避免误报被 .gitignore 排除的本地 .env 配置。
func TestNoHardcodedSecrets(t *testing.T) {
	patterns := []struct {
		name string
		re   *regexp.Regexp
	}{
		{"feishu_app_secret", regexp.MustCompile(`FEISHU_APP_SECRET\s*=\s*[A-Za-z0-9]{24,}`)},
		{"anthropic_key", regexp.MustCompile(`sk-ant-api03-[A-Za-z0-9_-]{20,}`)},
		{"github_pat", regexp.MustCompile(`gh[pousr]_[A-Za-z0-9]{36,}`)},
		{"aws_access_key", regexp.MustCompile(`AKIA[0-9A-Z]{16}`)},
	}

	textExts := map[string]bool{
		".go": true, ".md": true, ".yml": true, ".yaml": true, ".json": true,
		".toml": true, ".sh": true, ".py": true, ".ts": true, ".tsx": true,
		".js": true, ".mjs": true, ".env": true, ".example": true, ".txt": true,
	}

	root := repoRoot(t)
	files := listTrackedFiles(t, root)
	selfRel := filepath.Join("internal", "repoguard", "repoguard_test.go")

	for _, rel := range files {
		if rel == selfRel {
			continue
		}
		if !textExts[strings.ToLower(filepath.Ext(rel))] {
			continue
		}
		data, err := os.ReadFile(filepath.Join(root, rel))
		if err != nil {
			if os.IsNotExist(err) {
				continue
			}
			t.Fatalf("read %s: %v", rel, err)
		}
		for _, p := range patterns {
			if p.re.Match(data) {
				t.Errorf("%s: potential hardcoded secret matched pattern %q", rel, p.name)
			}
		}
	}
}

func listTrackedFiles(t *testing.T, root string) []string {
	t.Helper()
	cmd := exec.Command("git", "ls-files", "-z")
	cmd.Dir = root
	out, err := cmd.Output()
	if err == nil {
		raw := bytes.Split(out, []byte{0})
		files := make([]string, 0, len(raw))
		for _, item := range raw {
			if len(item) > 0 {
				files = append(files, filepath.FromSlash(string(item)))
			}
		}
		return files
	}

	// 非 git 工作区回退：遍历文件系统但显式排除 .env 本地凭据文件（保留 .env.example）。
	skipDirs := map[string]bool{
		".git": true, "node_modules": true, "vendor": true, "dist": true, "build": true,
	}
	var files []string
	walkErr := filepath.WalkDir(root, func(path string, entry os.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if entry.IsDir() {
			if skipDirs[entry.Name()] {
				return filepath.SkipDir
			}
			return nil
		}
		name := entry.Name()
		if name == ".env" || (strings.HasPrefix(name, ".env.") && name != ".env.example") {
			return nil
		}
		rel, _ := filepath.Rel(root, path)
		files = append(files, rel)
		return nil
	})
	if walkErr != nil {
		t.Fatalf("walk repo for secrets: %v", walkErr)
	}
	return files
}
