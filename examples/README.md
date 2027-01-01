# harness9 SDK examples

English | [简体中文](README.zh-CN.md)

These programs show how to embed the public Go SDK:

```bash
go get github.com/ZhangShenao/harness9/v2
```

The public SDK has no session-persistence option and no tool-authorization option. Pass earlier messages through the `history` argument on `Run` / `RunStream`. Built-in tools, including bash, run in the local process.

| Program | What it shows | API key |
|---|---|---|
| [quickstart](quickstart/main.go) | Custom tool + `RunStream` events | Required (`NewProviderFromEnv`) |
| [cancellation](cancellation/main.go) | Cancelling `Run` ends with `context.Canceled` and `run.cancelled` | Not required |
| [concurrent-sessions](concurrent-sessions/main.go) | One `Agent` serving overlapping `Run` calls | Not required |
| [tool-failure](tool-failure/main.go) | Custom tool errors become `tool.completed` observations | Not required |
| [fix-test](fix-test/main.go) | Use bash to reproduce a failing Go test, read and edit the source, then rerun the test in a temporary module | Not required |
| [telemetry](telemetry/main.go) | Capture embedded SDK spans (`harness9.interaction`, `harness9.turn`, `harness9.llm_request`, `harness9.tool`) with `WithTelemetry` and an in-memory span recorder | Not required |
| [hooks](hooks/main.go) | Deny a tool call with `BeforeTool` and rewrite a result with `AfterTool` using `WithHooks` | Not required |
| [history](history/main.go) | Multi-turn `Agent.Run` passing prior messages through `history` | Not required |
| [chat](chat/main.go) | Interactive multi-turn CLI with `history`, streamed content and thinking, tool and usage events, and Ctrl+C cancellation | Required (`NewProviderFromEnv`) |

Run these commands from the repository root. The seven local examples need no credentials.

```bash
# Needs a provider key
OPENAI_API_KEY=... OPENAI_BASE_URL=https://api.openai.com/v1 LLM_MODEL=gpt-4o-mini go run ./examples/quickstart

# Deterministic in-process provider
go run ./examples/cancellation
go run ./examples/concurrent-sessions
go run ./examples/tool-failure
go run ./examples/fix-test
go run ./examples/telemetry
go run ./examples/hooks
go run ./examples/history
```

See also the [Quick Start Guide](https://zhangshenao.github.io/harness9/docs/quick-start) and [CONTRIBUTING.md](../CONTRIBUTING.md).

![tool-failure](../docs/assets/tool-recovery.svg)
