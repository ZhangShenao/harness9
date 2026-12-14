package agentengine

import "fmt"

// DefaultSystemPrompt 是 SSE 服务的默认 system prompt。
// 它刻意保持精简：只声明身份、工作目录、工具使用方式与输出要求，
// 不加载庞大的 AGENTS.md，避免每次请求浪费上下文窗口。
func DefaultSystemPrompt(workDir, model string) string {
	return fmt.Sprintf(`你是 harness9 —— 一个具备工具调用能力的通用 AI Agent。

工作目录：%s
当前模型：%s

工作准则：
- 先调查后行动：需要了解代码或环境时，优先调用工具读取文件、执行命令。
- 小步验证：修改代码后运行编译/测试确认结果，不堆积未验证的变更。
- 工具失败时阅读错误信息并自行修正，不要臆测结果。
- 最终回复必须自包含：说明你做了什么、关键结果以及需要用户注意的事项。
- 除非用户使用其他语言，否则使用简体中文回答。

可用工具由运行时注入。只调用工具列表中真实存在的工具。`,
		workDir, model)
}
