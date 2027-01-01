package main

import (
	"strings"
	"testing"

	"github.com/ZhangShenao/harness9/v2/internal/planning"
	"github.com/ZhangShenao/harness9/v2/internal/tools"
)

// TestDefaultBootstrapCmd 验证默认自举命令包含恢复 pip、editable 安装当前仓库、安装 pytest
// 三要素——这是"可配置·默认自举"路线让真实测试可运行的基础（接通 sandbox.BootstrapCmd 接缝）。
func TestDefaultBootstrapCmd(t *testing.T) {
	cmd := defaultBootstrapCmd(Instance{InstanceID: "pallets__flask-4992", Repo: "pallets/flask"})
	for _, want := range []string{"ensurepip", "pip install -e .", "pytest"} {
		if !strings.Contains(cmd, want) {
			t.Errorf("bootstrap 命令应包含 %q，got: %q", want, cmd)
		}
	}
}

// TestLooksLikeTestRun 验证测试运行识别启发式：真实测试调用判 true，只读/安装命令判 false。
func TestLooksLikeTestRun(t *testing.T) {
	cases := []struct {
		cmd  string
		want bool
	}{
		{"python -m pytest tests/test_config.py -q", true},
		{"pytest tests/test_cli.py::TestRoutes::test_host", true},
		{"py.test -k redirect", true},
		{"python -m unittest discover", true},
		{"./tests/runtests.py admin_views", true},
		{"python setup.py test", true},
		{"tox -e py311", true},
		{"nosetests xarray/tests", true},
		// 只读 / 安装 / 探索命令不应误判为测试运行
		{"grep -rn pytest tests/", false},
		{"ls -la", false},
		{"python -m pip install -e . pytest", false},
		{"cat tests/test_config.py", false},
		{"", false},
	}
	for _, c := range cases {
		if got := looksLikeTestRun(c.cmd); got != c.want {
			t.Errorf("looksLikeTestRun(%q) = %v, want %v", c.cmd, got, c.want)
		}
	}
}

// TestMergeStats 验证两次续跑统计的合并语义：ranTest 取或、planWrites 求和、maxTurn 取大。
// 验证关卡续跑复用同一引擎/会话，合并口径必须覆盖"续跑后才出现测试运行"等场景。
func TestMergeStats(t *testing.T) {
	cases := []struct {
		name string
		a, b streamStats
		want streamStats
	}{
		{
			name: "续跑后出现测试运行",
			a:    streamStats{ranTest: false, planWrites: 1, maxTurn: 12},
			b:    streamStats{ranTest: true, planWrites: 0, maxTurn: 5},
			want: streamStats{ranTest: true, planWrites: 1, maxTurn: 12},
		},
		{
			name: "两次均无测试运行",
			a:    streamStats{ranTest: false, planWrites: 2, maxTurn: 3},
			b:    streamStats{ranTest: false, planWrites: 1, maxTurn: 9},
			want: streamStats{ranTest: false, planWrites: 3, maxTurn: 9},
		},
		{
			name: "零值合并",
			a:    streamStats{},
			b:    streamStats{},
			want: streamStats{},
		},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			got := mergeStats(c.a, c.b)
			if got != c.want {
				t.Fatalf("mergeStats(%+v, %+v) = %+v, want %+v", c.a, c.b, got, c.want)
			}
		})
	}
}

// TestPlanWriteToolRegisteredForMetrics 锁定 PlanWrites 观测指标的生效前提：
// runInstance 已注册原生 plan_write 工具（不接 FilePlanWriter，避免计划文件污染
// git diff/model_patch），streamOnce 以工具名 "plan_write" 精确匹配计数。
// 若有人重命名工具（tools.NewPlanWriteTool 的 Name() 或 streamOnce 的匹配串），
// 指标会静默失效归零——本测试使该契约失败可见。
func TestPlanWriteToolRegisteredForMetrics(t *testing.T) {
	tool := tools.NewPlanWriteTool(planning.NewPlanStore())
	if got := tool.Name(); got != "plan_write" {
		t.Fatalf("plan_write 工具名 = %q, want %q：streamOnce 的 PlanWrites 计数依赖此精确匹配，改名会使指标静默归零", got, "plan_write")
	}
}

func TestKunavoBenchmarkSetup(t *testing.T) {
	for _, key := range []string{"LLM_PROVIDER", "LLM_MODEL", "OPENAI_API_KEY", "ORCAROUTER_API_KEY", "NODECODE_API_KEY", "ATLARA_API_KEY", "TRUSTEDROUTER_API_KEY", "MARTLLM_API_KEY", "ATLASCLOUD_API_KEY", "GEMINI_API_KEY"} {
		t.Setenv(key, "")
	}
	t.Setenv("KUNAVO_API_KEY", "fixture")
	if got := resolveModelName(""); got != "claude-haiku-4-5" {
		t.Fatalf("model = %q, want claude-haiku-4-5", got)
	}
	// 数据集留空，应在密钥检查之后、访问 Docker 之前终止。
	err := preflight(Config{Parallel: 1, SampleN: 1})
	if err == nil || !strings.Contains(err.Error(), "dataset") {
		t.Fatalf("expected dataset check, got %v", err)
	}
}

func TestAIAPINetworkBenchmarkSetup(t *testing.T) {
	for _, key := range []string{"LLM_MODEL", "OPENAI_API_KEY", "ORCAROUTER_API_KEY", "NODECODE_API_KEY", "ATLARA_API_KEY", "KUNAVO_API_KEY", "TRUSTEDROUTER_API_KEY", "MARTLLM_API_KEY", "ATLASCLOUD_API_KEY", "GEMINI_API_KEY"} {
		t.Setenv(key, "")
	}
	t.Setenv("AI_API_KEY", "fixture")
	// AI_API_KEY 只在显式选择 aiapi-network 时才通过密钥检查。
	for provider, want := range map[string]string{"": "OPENAI_API_KEY", "aiapi-network": "dataset"} {
		t.Setenv("LLM_PROVIDER", provider)
		err := preflight(Config{Parallel: 1, SampleN: 1})
		if err == nil || !strings.Contains(err.Error(), want) {
			t.Fatalf("LLM_PROVIDER=%q: expected an error mentioning %s, got %v", provider, want, err)
		}
	}
}

func TestAtlasCloudBenchmarkSetup(t *testing.T) {
	for _, key := range []string{"LLM_PROVIDER", "LLM_MODEL", "OPENAI_API_KEY", "ORCAROUTER_API_KEY", "NODECODE_API_KEY", "ATLARA_API_KEY", "KUNAVO_API_KEY", "TRUSTEDROUTER_API_KEY", "MARTLLM_API_KEY", "GEMINI_API_KEY"} {
		t.Setenv(key, "")
	}
	t.Setenv("ATLASCLOUD_API_KEY", "fixture")
	if got := resolveModelName(""); got != "deepseek-ai/deepseek-v4.1-flash" {
		t.Fatalf("model = %q, want deepseek-ai/deepseek-v4.1-flash", got)
	}
	// 数据集留空，应在密钥检查之后、访问 Docker 之前终止。
	err := preflight(Config{Parallel: 1, SampleN: 1})
	if err == nil || !strings.Contains(err.Error(), "dataset") {
		t.Fatalf("expected dataset check, got %v", err)
	}
}
