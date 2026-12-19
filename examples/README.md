# harness9 SDK examples

English | [简体中文](README.zh-CN.md)

These programs show how to embed the public Go SDK:

```bash
go get github.com/ZhangShenao/harness9/v2
```

The v2.1.4 SDK has no session-persistence option and no tool-authorization option. Pass earlier messages through the `history` argument on `Run` / `RunStream`. Built-in tools, including bash, run in the local process.

| Program | What it shows | API key |
|---|---|---|
| [quickstart](quickstart/main.go) | Custom tool + `RunStream` events | Required (`NewProviderFromEnv`) |
| [cancellation](cancellation/main.go) | Cancelling `Run` ends with `context.Canceled` and `run.cancelled` | Not required |
| [concurrent-sessions](concurrent-sessions/main.go) | One `Agent` serving overlapping `Run` calls | Not required |
| [tool-failure](tool-failure/main.go) | Custom tool errors become `tool.completed` observations | Not required |

```bash
# Needs a provider key
OPENAI_API_KEY=... go run ./examples/quickstart

# Deterministic in-process provider
go run ./examples/cancellation
go run ./examples/concurrent-sessions
go run ./examples/tool-failure
```

See also the [Quick Start Guide](https://zhangshenao.github.io/harness9/docs/quick-start) and [CONTRIBUTING.md](../CONTRIBUTING.md).
