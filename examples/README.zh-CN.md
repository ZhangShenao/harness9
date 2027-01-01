# harness9 SDK 示例

[English](README.md) | 简体中文

这些程序演示如何嵌入公开 Go SDK：

```bash
go get github.com/ZhangShenao/harness9/v2
```

公开 SDK 没有会话持久化选项，也没有工具授权选项。更早的消息通过 `Run` / `RunStream` 的 `history` 参数传入。内置工具（包括 bash）在本地进程执行。

| 程序 | 展示内容 | API Key |
|---|---|---|
| [quickstart](quickstart/main.go) | 自定义工具 + `RunStream` 事件 | 需要（`NewProviderFromEnv`） |
| [cancellation](cancellation/main.go) | 取消 `Run` 后以 `context.Canceled` 和 `run.cancelled` 结束 | 不需要 |
| [concurrent-sessions](concurrent-sessions/main.go) | 同一个 `Agent` 同时服务重叠的 `Run` | 不需要 |
| [tool-failure](tool-failure/main.go) | 自定义工具错误变成 `tool.completed` 观察结果 | 不需要 |
| [fix-test](fix-test/main.go) | 在临时 Go 模块中用 bash 复现测试失败，读取并修改源码，再运行测试 | 不需要 |
| [telemetry](telemetry/main.go) | 使用 `WithTelemetry` 和内存 Span 记录器采集嵌入式 SDK Span（`harness9.interaction`、`harness9.turn`、`harness9.llm_request`、`harness9.tool`） | 不需要 |
| [hooks](hooks/main.go) | 使用 `WithHooks` 通过 `BeforeTool` 拒绝工具调用并通过 `AfterTool` 改写返回值 | 不需要 |
| [history](history/main.go) | 通过 `history` 参数在多轮 `Agent.Run` 之间传递历史消息 | 不需要 |
| [chat](chat/main.go) | 交互式多轮 CLI，包含 `history`、流式内容与思考文本、工具与用量事件，以及 Ctrl+C 取消 | 需要（`NewProviderFromEnv`） |

从仓库根目录运行下列命令。七个本地示例无需密钥。

```bash
# 需要 Provider Key
OPENAI_API_KEY=... OPENAI_BASE_URL=https://api.openai.com/v1 LLM_MODEL=gpt-4o-mini go run ./examples/quickstart

# 进程内确定性 Provider
go run ./examples/cancellation
go run ./examples/concurrent-sessions
go run ./examples/tool-failure
go run ./examples/fix-test
go run ./examples/telemetry
go run ./examples/hooks
go run ./examples/history
```

另见[快速启动指南](https://zhangshenao.github.io/harness9/zh/docs/quick-start)与[贡献指南](../CONTRIBUTING.zh-CN.md)。

![tool-failure](../docs/assets/tool-recovery.svg)
