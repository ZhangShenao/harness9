# harness9

[![License: MIT](https://img.shields.io/badge/License-MIT-yellow.svg)](LICENSE)
[![Go Version](https://img.shields.io/badge/Go-1.25.3-00ADD8?logo=go)](go.mod)
[![Go Reference](https://pkg.go.dev/badge/github.com/ZhangShenao/harness9/v2.svg)](https://pkg.go.dev/github.com/ZhangShenao/harness9/v2)
[![Docs](https://img.shields.io/badge/docs-website-blue)](https://zhangshenao.github.io/harness9/)

**Local-First · Lightweight · Complete · Production-Ready general-purpose Agent framework, written in Go.**

English | [简体中文](README.zh-CN.md)

---

## Why harness9?

Most Agent frameworks are either bloated (screens of abstraction, hundreds of dependencies) or too thin (barely runs a demo). harness9 takes the middle path:

| Principle | Description |
|---|---|
| **Local-First** | All data lives on your machine (SQLite, tool_results, plans); tools run in a local Docker container. No cloud dependency, code never leaves your machine. |
| **Lightweight** | Minimal abstraction layers, straightforward code, very few direct dependencies. |
| **Complete** | Covers every core module an Agent needs to run. |
| **Production-Ready** | Error recovery, context management, timeout control, concurrent tool execution — production-grade, not a demo. |

---

## Quick Start

### Go SDK (Embed in Your Go Service)

```bash
go get github.com/ZhangShenao/harness9/v2
```

```go
package main

import (
	"context"
	"fmt"
	"log"

	"github.com/ZhangShenao/harness9/v2"
)

func main() {
	p, err := harness9.NewProviderFromEnv("gpt-4o")
	if err != nil {
		log.Fatal(err)
	}
	agent, err := harness9.New(p, harness9.WithWorkDir("."), harness9.WithDefaultTools("."))
	if err != nil {
		log.Fatal(err)
	}
	res, err := agent.Run(context.Background(), "Summarize go.mod in this repository.")
	if err != nil {
		log.Fatal(err)
	}
	fmt.Println(res.Output)
}
```

See [examples/quickstart/main.go](examples/quickstart/main.go) for custom tools and real-time event streaming (`RunStream`).

Three more programs show how a run behaves past that basic call. Each one uses a deterministic in-process provider, so it runs with no API key:

```bash
go run ./examples/cancellation
go run ./examples/concurrent-sessions
go run ./examples/tool-failure
```

| Program | Behavior |
|---|---|
| [cancellation](examples/cancellation/main.go) | Cancelling the `Run` context ends the run with `context.Canceled` and one `run.cancelled` event. An already-cancelled context returns before the model is called. Cancelling while a tool is executing is forwarded to that tool. |
| [concurrent-sessions](examples/concurrent-sessions/main.go) | One `Agent` serves overlapping sessions. Each `Run` keeps its own history, run id, and context. |
| [tool-failure](examples/tool-failure/main.go) | An error returned by a custom tool becomes a `tool.completed` observation with `is_error` set. The run stays open, so the model can correct the call and finish. |

### Desktop App (macOS)

harness9 ships a native macOS desktop client (Codex-style workspace: sessions, streaming chat, approvals, Plan/Diff review, native Seatbelt sandbox):

```bash
# Configure the API key (or put it in the project's .env)
export OPENAI_API_KEY="sk-..."

# Prerequisites: Go 1.25+, Node 18+, Xcode CLT, wails CLI
go install github.com/wailsapp/wails/v2/cmd/wails@latest

cd desktop && wails build
open build/bin/harness9.app
```

See the [Desktop App writeup](https://zhangshenao.github.io/harness9/docs/desktop-app) for the architecture.

### Web / SSE Console (frontend-backend separation)

The runtime is also available as a standard HTTP/SSE service, so any web client can create, subscribe to, and cancel agent runs without Wails bindings:

```bash
# Backend (127.0.0.1:8787)
go run ./cmd/harness9-server

# Web client (Vite dev server proxies /runs and /api)
cd web && npm install && npm run dev

# No API key? Exercise the full event stream with the deterministic mock provider
go run ./cmd/harness9-server --mock
```

Core protocol: `POST /runs` → `GET /runs/{run_id}/events` (SSE) → `POST /runs/{run_id}/cancel`. Events carry a monotonic `seq_id`; the client deduplicates by it, batches token deltas with `requestAnimationFrame`, and reconnects with `last_event_id` after a dropped connection.

The macOS desktop client also bundles this console: use the sidebar“⚡ SSE 控制台”button or the `SSE` menu.

See the [SSE Protocol design](https://zhangshenao.github.io/harness9/docs/sse-protocol) for the full protocol, event table, and layering.

> For full install options, Anthropic/OpenRouter/OrcaRouter/Nodecode/Atlara/Kunavo configuration, AGENTS.md setup, and FAQ, see the [Quick Start Guide](https://zhangshenao.github.io/harness9/docs/quick-start).

---

## Core Features

Each feature below links to its full technical writeup on the [documentation site](https://zhangshenao.github.io/harness9/).

- **[macOS desktop app](https://zhangshenao.github.io/harness9/docs/desktop-app)** — Wails + React workspace: sessions, streaming chat, approvals, Plan/Diff review, and a native Seatbelt sandbox.
- **[Web / SSE console](https://zhangshenao.github.io/harness9/docs/sse-protocol)** — standard HTTP/SSE console with reconnect, sequence dedup, and a live execution timeline.
- **[Context Engineering](https://zhangshenao.github.io/harness9/docs/context-engineering)** — SQLite-backed session persistence, LLM-summarization compaction at an 80% threshold.
- **[Long-Term Memory](https://zhangshenao.github.io/harness9/docs/long-term-memory)** — cross-session memory persisted to SQLite + FTS5, MEMORY.md materialized view injected into every prompt.
- **[Agent Skills](https://zhangshenao.github.io/harness9/docs/agent-skills)** — Progressive Disclosure: domain knowledge loaded on demand, keeping the system prompt lean.
- **[Human-in-the-Loop permissions](https://zhangshenao.github.io/harness9/docs/human-in-the-loop)** — a rule engine auto-classifies risk; only genuinely risky actions pause for approval.
- **[Planning module](https://zhangshenao.github.io/harness9/docs/planning)** — planning is a native capability: the LLM plans complex tasks via `plan_write` on its own, with checkpoint persistence, compaction immunity, and a stagnation detector.
- **[File system capabilities](https://zhangshenao.github.io/harness9/docs/file-system)** — OffloadHook moves oversized tool output to disk; FilePlanWriter persists plans as markdown.
- **[Sub-Agent delegation](https://zhangshenao.github.io/harness9/docs/sub-agent)** — delegate well-scoped subtasks to isolated sub-agents with restricted tool sets.
- **[Observability](https://zhangshenao.github.io/harness9/docs/eval)** — OpenTelemetry spans + metrics across the engine, LLM calls, and tool execution; ships with a Langfuse/Grafana/Jaeger-ready exporter.
- **[Test & Eval](https://zhangshenao.github.io/harness9/docs/eval)** — deterministic `ScriptedProvider` + assertion framework + a 24-case golden dataset gating CI.
- **[Sandbox](https://zhangshenao.github.io/harness9/docs/sandbox)** — every tool call runs inside a locked-down Docker container by default, with automatic fallback to local execution.
- **[AutoDev (`/autodev`)](https://zhangshenao.github.io/harness9/docs/autodev)** — a self-hosted development loop: clarify requirements → confirm a spec → delegate to a dev sub-agent that codes, tests, and opens the PR.
- **[MCP integration](https://zhangshenao.github.io/harness9/docs/mcp)** — connect any Model Context Protocol server via `.mcp.json`; tools appear transparently in the registry.
- **[Web search & fetch](https://zhangshenao.github.io/harness9/docs/web-search)** — `web_search`/`web_fetch` tools with SSRF hardening, no API key required.
- **[Decoupled SSE protocol](https://zhangshenao.github.io/harness9/docs/sse-protocol)** — standard `POST /runs` + `GET /runs/{id}/events` + `POST /runs/{id}/cancel`, normalized `ModelProvider`, event-driven `AgentEngine`, sequence-based dedup and reconnect.
- **Standard ReAct loop** — one LLM call per turn with the full tool list; concurrent tool execution and self-healing (tool errors round-trip back to the LLM as observations, triggering automatic retries).
- **Dual run modes** — blocking `Run` and streaming `RunStream`, sharing the same engine instance for the desktop app and evaluation harnesses.

---

## Architecture Overview

```mermaid
flowchart LR
  Client[Desktop App / Web Console] --> Runtime[harness9-server / appservice]
  Runtime --> Engine[engine / agentengine]
  Engine --> Provider[Provider]
  Engine --> Tools[Tools / Sandbox / MCP]
  Engine --> Memory[Memory / LTM / Planning]
```

---

## Core Modules

| Module | Description |
|---|---|
| **Desktop** | Native macOS workspace: sessions, streaming chat, approvals, Plan/Diff review, Seatbelt sandbox, and the bundled SSE console. |
| **Web / SSE** | React + TypeScript console: EventSource subscription, sequence dedup, rAF batching, reconnect, and execution timeline. |
| **Engine** | Standard ReAct main loop, blocking + streaming, event stream (token updates, compaction, tool results, thinking deltas). |
| **Hooks** | Tool interceptors: HookRegistry (onion model) + OffloadHook + FilePlanWriter + DangerHook. |
| **Permission** | Human-in-the-loop: PermissionHook (JSON rules) + 5-option approval dialog + dynamic allowlist + hard-protected sensitive paths. |
| **Sub-Agent** | Task delegation: built-in general-purpose sub-agent, file-defined agents (`.harness9/agents/*.md`), foreground/background `task` tool. |
| **Planning** | Native planning capability: PlanStore (session-level state machine), `plan_write` tool with anti-cheat validation, write-time checkpointing, compaction immunity, sub-agent isolation. |
| **Memory** | Session persistence (SQLite WAL), SummarizationCompactor (default) + TokenBudgetCompactor (fallback). |
| **LTM** | Long-term memory store (SQLite + FTS5), MEMORY.md materialized view, extractor, Phase 3 seams (Provider/Embedder/Consolidator). |
| **Context** | System prompt assembly: base + AGENTS.md + skills index + planning/offload/sandbox/LTM sections. |
| **Skills** | Skill parsing, indexing, on-demand loading (`use_skill` tool). |
| **Provider** | Unified LLM interface, OpenAI/Anthropic adapters, real token usage extraction. |
| **Schema** | Shared core data types (Message, ToolCall, Usage, etc.). |
| **Tools** | Tool registry + built-ins (bash, read_file, write_file, edit_file, plan_write, memory_write/search, web_search/web_fetch). |
| **Sandbox** | Docker-level isolation: process sandboxing, per-agent containers, orphan reaping; on by default. |
| **Observability** | OpenTelemetry tracing/metrics across engine, LLM calls, and tools; noop by default. |
| **Evals** | Automated evaluation framework, golden dataset, CI quality gate. |
| **MCP** | Model Context Protocol client integration, transparent tool injection. |
| **AutoDev** | Self-hosted development loop (`/autodev` skill + dev sub-agent). |
| **Env** | Zero-dependency `.env` loader. |

---

## Comparison to Other Frameworks

| Framework | Origin | Difference from harness9 |
|---|---|---|
| DeepAgents | LangChain | Python, graph orchestration (LangGraph StateGraph); harness9 is an explicit Go ReAct loop with no graph engine dependency. |
| OpenHarness | HKUDS | Python, asyncio concurrency; harness9 uses goroutines natively. |
| OpenCode | Anomaly | TypeScript, delegates loop control to the Vercel AI SDK; harness9 owns its loop end to end. |
| OpenClaw | OpenClaw | TypeScript, multi-agent routing via the AI SDK; harness9 is a native Go single-agent ReAct loop. |
| HermesAgent | NousResearch | Python, ThreadPool concurrency, 3-tier context compaction; harness9 is lighter with goroutine concurrency. |
| Claude Agent SDK | Anthropic | Official SDK, Anthropic-only, black-box loop; harness9 supports multiple providers with a transparent, controllable loop. |
| OpenAI Agent SDK | OpenAI | Python, Handoffs multi-agent, depends on the OpenAI Compaction API; harness9 is native Go with its own compaction, no cloud API dependency. |

---

## Star History

[![Star History Chart](star-history.svg)](https://github.com/ZhangShenao/harness9/stargazers)

> Since 2026-06-30 GitHub restricts stargazers API access to owners/collaborators, so third-party badges like star-history.com are broadly broken. The chart above is generated and committed daily as a static file by [`.github/workflows/star-history.yml`](.github/workflows/star-history.yml) using the repo's own `GITHUB_TOKEN`, so it doesn't depend on any third-party service's uptime.

---

## SWE-bench Benchmark

harness9's Agent capability is evaluated on [SWE-bench Lite](https://github.com/princeton-nlp/SWE-bench). See the [full benchmark methodology and run instructions](https://zhangshenao.github.io/harness9/docs/benchmark) for dataset setup, running `cmd/swebench`, and scoring results.

---

## Documentation

Full documentation, architecture write-ups, and technical blog posts live on the [documentation site](https://zhangshenao.github.io/harness9/), including the [AGENTS.md](AGENTS.md) project conventions used to drive this repo's own Agent.

---

## License

[MIT](LICENSE)
