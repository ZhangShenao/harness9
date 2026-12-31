# Documentation

English · [简体中文](README.zh-CN.md) · [Project home](../README.md) · [Search the docs](https://zhangshenao.github.io/harness9/)

Start with the [SDK examples](../examples/README.md) for embedding or the [web console](../web/README.md) for a browser client. The SDK and server share `internal/agentengine`. The desktop workspace uses `internal/engine` and adds approvals, persistent sessions and MCP.

![SDK and server share the event runtime, while the desktop uses appservice](assets/harness9-architecture.svg)

## Get started

- [Quick start](core-features-en/quick_start.md) — Run a local example without credentials, then choose the SDK, HTTP server or desktop app.
- [macOS desktop](core-features-en/desktop-app.md) — Open a workspace, resume a session and review tool approvals and diffs in the Wails client.
- [HTTP and SSE](core-features-en/sse-protocol.md) — Create a run, subscribe to its events and resume after a disconnect using the last sequence ID.

## Run an agent

- [Agent loop](core-features-en/agent-loop.md) — Follow one turn through the desktop engine, from a model response to a tool observation or a final answer.
- [Tool calls](core-features-en/tool-calling.md) — Trace a tool from registration to concurrent execution and see how errors reach the model.
- [Plans and tasks](core-features-en/planning.md) — Inspect how Plan Mode restricts tools and how the task list advances after approval.
- [Sub-agents](core-features-en/sub-agent.md) — Delegate a focused task with its own context and a smaller tool set, then collect the result.

## Context and memory

- [Context management](core-features-en/context-engineering.md) — See how instructions, conversation history and tool results share a model’s context window.
- [Progressive compaction](core-features-en/progressive-compactor.md) — Compare the four compaction tiers and find where large tool results go when they leave the prompt.
- [Long-term memory](core-features-en/long-term-memory.md) — Follow a memory from SQLite storage and search to the next session’s prompt.

## Tools and permissions

- [File access](core-features-en/file-system.md) — Check how file tools resolve workspace paths, handle concurrent edits and report failures.
- [Web search and fetch](core-features-en/web_search.md) — Use `web_search` to find pages and `web_fetch` to read them. Review the URL checks before connecting a tool.
- [Tool approvals](core-features-en/human-in-the-loop.md) — Trace allow, deny and ask decisions in the desktop workspace before a tool runs.
- [Shell isolation](core-features-en/sandbox.md) — Check where bash runs for each entry point before choosing Docker, Seatbelt or local execution on macOS.
- [MCP servers](core-features-en/mcp.md) — Connect an external tool server to the desktop workspace and diagnose registration failures.
- [Agent skills](core-features-en/agent-skills.md) — Package reusable project guidance in `SKILL.md` and load the full instructions when a task needs them.

## Evaluate and contribute

- [Tests and evaluations](core-features-en/eval.md) — Choose between unit tests, hermetic scenarios and live traces when diagnosing a regression.
- [SWE-bench](core-features-en/benchmark.md) — Prepare a dataset, generate patches and score them separately with the SWE-bench harness.
- [AutoDev](core-features-en/autodev.md) — Turn a request into a reviewed spec and follow implementation in a separate Git worktree.
- [Code and docs checks](core-features-en/code-governance.md) — Run the same checks as CI and distinguish blocking failures from documentation drift warnings.

## Further reading

[Technical blog](https://zhangshenao.github.io/harness9/blog/) · [Research notes in Chinese](技术调研/) · [Design and license notes](apache-readiness/) · [Contributing](../CONTRIBUTING.md) · [Governance](../GOVERNANCE.md) · [Security](../SECURITY.md)

Research and design notes describe proposals and historical decisions. For the current public API, see [Go reference](https://pkg.go.dev/github.com/ZhangShenao/harness9/v2).
