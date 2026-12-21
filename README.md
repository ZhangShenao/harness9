<p align="center">
  <picture>
    <source media="(prefers-color-scheme: dark)" srcset="docs/assets/harness9-banner-dark.png">
    <source media="(prefers-color-scheme: light)" srcset="docs/assets/harness9-banner.png">
    <img alt="harness9 — embed a local-first Agent runtime in Go" src="docs/assets/harness9-banner.png" width="100%">
  </picture>
</p>

<h1 align="center">harness9</h1>

<p align="center">
  <a href="LICENSE"><img alt="License: MIT" src="https://img.shields.io/badge/License-MIT-yellow.svg"></a>
  <a href="go.mod"><img alt="Go Version" src="https://img.shields.io/badge/Go-1.25.3-00ADD8?logo=go"></a>
  <a href="https://pkg.go.dev/github.com/ZhangShenao/harness9/v2"><img alt="Go Reference" src="https://pkg.go.dev/badge/github.com/ZhangShenao/harness9/v2.svg"></a>
  <a href="https://zhangshenao.github.io/harness9/"><img alt="Docs" src="https://img.shields.io/badge/docs-website-blue"></a>
</p>

<p align="center">
  <strong>An explicit, embeddable Agent loop for Go services.</strong><br>
  Public Go SDK: <code>go get github.com/ZhangShenao/harness9/v2</code>
</p>

<p align="center">
  English | <a href="README.zh-CN.md">简体中文</a>
</p>

<p align="center">
  <img alt="harness9 desktop demo: choose a workspace, stream tool calls, approve a command, and review Plan/Diff" src="docs/assets/harness9-demo.gif" width="100%">
</p>

harness9 embeds a tool-calling Agent loop in your own Go service, with streaming events, `context` cancellation, tool timeouts, and concurrent tool execution. Prefer a UI over an import? Use the macOS desktop app or the `harness9-server` HTTP/SSE service.

- **Try it with no API key:** `go run ./examples/tool-failure` (see [Quick Start](#quick-start)).
- **Self-evaluated 88.7%** on SWE-bench Lite (266/300, kimi-k3, strict pass@1; [details](#swe-bench-benchmark)).

| Entry point | Who it's for | Start |
|---|---|---|
| **Go SDK (`/v2`)** | Embed an Agent in a Go service | `go get github.com/ZhangShenao/harness9/v2` |
| **macOS desktop** | A local workspace: sessions, chat, approvals, Plan/Diff | [v2.2.0 Apple Silicon app](https://github.com/ZhangShenao/harness9/releases/download/v2.2.0/harness9_2.2.0_darwin_arm64.zip) |
| **`harness9-server`** | Any web client over HTTP/SSE | [v2.2.0 Linux and macOS binaries](https://github.com/ZhangShenao/harness9/releases/tag/v2.2.0) |

**Contents:** [Why harness9?](#why-harness9) · [Quick Start](#quick-start) · [Contribute](#contribute) · [Architecture](#architecture-overview) · [Core Features](#core-features) · [Ecosystem](#ecosystem) · [Execution Model & Security Boundaries](#execution-model--security-boundaries) · [SWE-bench](#swe-bench-benchmark) · [Documentation](#documentation)

---

## Why harness9?

| | |
|---|---|
| **Explicit Go loop** | The tool-calling loop is plain Go in this repository, not a graph compiled by another framework. You can read it, step through it, and extend it. |
| **Embeddable public SDK** | `github.com/ZhangShenao/harness9/v2` exposes `Agent`, `Run` / `RunStream`, custom tools via `NewFuncTool`, and a typed event stream. |
| **Controllable runs** | `context` cancellation, `WithToolTimeout`, `WithMaxTurns`, and `WithMaxConcurrentTools`. A custom tool error comes back as a `tool.completed` observation, so the model can correct the call. |
| **Three ways to run** | The Go SDK, the `harness9-server` HTTP/SSE service, and a macOS desktop app. OpenTelemetry tracing and metrics are built in, and MCP servers connect through `.mcp.json`. Self-evaluated 88.7% on SWE-bench Lite ([details](#swe-bench-benchmark)). |

Where built-in tools run, and what the public SDK does not include, is described in [Execution Model & Security Boundaries](#execution-model--security-boundaries).

---

## Quick Start

### Try it with no API key

Clone the repository, then run one of the deterministic in-process examples:

```bash
git clone https://github.com/ZhangShenao/harness9.git
cd harness9
go run ./examples/tool-failure
```

Output (recorded from v2.2.0):

```text
events: task.started model.finished model.usage tool.started tool.completed model.finished model.usage tool.started tool.completed text.delta model.finished model.usage run.completed
tool divide is_error=true output="Error executing divide: division by zero"
tool divide is_error=false output="5"
run.completed turns=3 output="10 / 2 = 5"
```

The `divide` tool fails on a zero divisor. The error is returned to the model as a `tool.completed` observation with `is_error=true`, the model retries with corrected arguments, and the run finishes.

```bash
go run ./examples/concurrent-sessions
```

```text
billing session: billing: invoice 1042
billing events: task.started text.delta model.finished model.usage run.completed
support session: support: ticket 88
support events: task.started text.delta model.finished model.usage run.completed
distinct runs: true
concurrent: overlapped
```

One `Agent` serves two overlapping sessions, and each `Run` keeps its own history and run id.

| Program | Behavior | API key |
|---|---|---|
| [tool-failure](examples/tool-failure/main.go) | A custom tool error becomes a `tool.completed` observation with `is_error` set. The run stays open, so the model can correct the call and finish. | Not required |
| [concurrent-sessions](examples/concurrent-sessions/main.go) | One `Agent` serves overlapping sessions. Each `Run` keeps its own history, run id, and context. | Not required |
| [cancellation](examples/cancellation/main.go) | Cancelling the `Run` context ends the run with `context.Canceled` and one `run.cancelled` event. An already-cancelled context returns before the model is called. Cancelling while a tool is executing is forwarded to that tool. | Not required |

<p align="center">
  <picture>
    <source media="(prefers-color-scheme: dark)" srcset="docs/assets/harness9-developer-flow-dark.png">
    <source media="(prefers-color-scheme: light)" srcset="docs/assets/harness9-developer-flow.png">
    <img alt="harness9 developer flow: install, configure, run, and extend" src="docs/assets/harness9-developer-flow.png" width="100%">
  </picture>
</p>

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

This program calls a real model and needs a provider API key. See [examples/quickstart/main.go](examples/quickstart/main.go) for custom tools and real-time event streaming (`RunStream`). The [examples guide](examples/README.md) lists every sample program.

### Prebuilt binaries

[v2.2.0](https://github.com/ZhangShenao/harness9/releases/tag/v2.2.0) publishes `harness9-server` for Linux and macOS, and the macOS desktop app. `harness9_2.2.0_SHA256SUMS` covers every file in that release. Later releases are listed on [GitHub Releases](https://github.com/ZhangShenao/harness9/releases).

| File | Contents |
|---|---|
| `harness9-server_2.2.0_linux_amd64.tar.gz` | Server, Linux x86_64. The archive contains `harness9-server` and `README.md` at the top level. |
| `harness9-server_2.2.0_linux_arm64.tar.gz` | Server, Linux arm64. Same layout. |
| `harness9-server_2.2.0_darwin_amd64.tar.gz` | Server, macOS Intel. Same layout. |
| `harness9-server_2.2.0_darwin_arm64.tar.gz` | Server, macOS Apple Silicon. Same layout. |
| `harness9_2.2.0_darwin_arm64.zip` | Desktop app, Apple Silicon only, ad hoc signature. The zip contains `harness9.app`. |

```bash
# Linux x86_64 server. Swap the archive name for your OS and CPU.
curl -fsSL -O https://github.com/ZhangShenao/harness9/releases/download/v2.2.0/harness9-server_2.2.0_linux_amd64.tar.gz
curl -fsSL -O https://github.com/ZhangShenao/harness9/releases/download/v2.2.0/harness9_2.2.0_SHA256SUMS
grep linux_amd64 harness9_2.2.0_SHA256SUMS | sha256sum -c -
tar -xzf harness9-server_2.2.0_linux_amd64.tar.gz
./harness9-server -version   # harness9-server 2.2.0
./harness9-server --mock     # http://127.0.0.1:8787, no API key
```

```bash
# macOS Apple Silicon desktop app
curl -fsSL -O https://github.com/ZhangShenao/harness9/releases/download/v2.2.0/harness9_2.2.0_darwin_arm64.zip
unzip harness9_2.2.0_darwin_arm64.zip
open harness9.app
```

v2.2.0 has no Intel Mac desktop build. Use the Intel server archive above, or build the app from source below.

### Desktop App (macOS)

The prebuilt Apple Silicon app is in the release above. To build the native client from source (sessions, streaming chat, approvals, Plan/Diff review). An unset sandbox setting routes bash through Docker; `SANDBOX_ENABLED=false` runs bash locally; Seatbelt (`sandbox-exec`) is used when that backend is selected:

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

Prebuilt `harness9-server` binaries are in the release above. From a checkout, the same HTTP/SSE service lets any web client create, subscribe to, and cancel runs without Wails bindings:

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

## Contribute

Contributions are welcome. Start with [CONTRIBUTING.md](CONTRIBUTING.md) for setup, the pull request workflow, and DCO sign-off (`git commit -s`). Please comment on an issue before you start, so work is not duplicated.

Good first issues:

| Issue | Area | What it asks for |
|---|---|---|
| [#132 Add multi-turn interactive CLI example using the public Go SDK](https://github.com/ZhangShenao/harness9/issues/132) | SDK examples | Add `examples/chat/main.go` with multi-turn `history`, `RunStream` output, and graceful cancellation. |
| [#138 Add read-only git_status and git_diff built-in tools](https://github.com/ZhangShenao/harness9/issues/138) | Tools | Two read-only git tools with workspace scoping, bounded output, and table-driven tests. |
| [#139 Add workspace directory tree tool with .gitignore awareness](https://github.com/ZhangShenao/harness9/issues/139) | Tools | A `list_tree` tool with depth and entry limits, `.gitignore` filtering, and path-traversal checks. |
| [#142 Expand hermetic golden dataset with multi-turn tool error recovery cases](https://github.com/ZhangShenao/harness9/issues/142) | Evals | 5+ deterministic eval cases for tool error recovery, no API key. |
| [#146 Add English GoDoc comments across exported public SDK and provider helpers](https://github.com/ZhangShenao/harness9/issues/146) | SDK docs | Polish GoDoc comments and runnable `Example*` tests on public APIs. |

More: [all good first issues](https://github.com/ZhangShenao/harness9/issues?q=is%3Aissue+is%3Aopen+label%3A%22good+first+issue%22) · [help wanted](https://github.com/ZhangShenao/harness9/labels/help%20wanted)

---

## Architecture Overview

<p align="center">
  <picture>
    <source media="(prefers-color-scheme: dark)" srcset="docs/assets/harness9-architecture-dark.png">
    <source media="(prefers-color-scheme: light)" srcset="docs/assets/harness9-architecture.png">
    <img alt="harness9 architecture: public Go SDK, harness9-server, and macOS desktop" src="docs/assets/harness9-architecture.png" width="100%">
  </picture>
</p>

The public SDK and `harness9-server` share `internal/agentengine` and run built-in tools locally. The macOS desktop app goes through `internal/appservice` and `internal/engine`. SVG sources live next to the PNG exports in [`docs/assets/`](docs/assets/).

```mermaid
flowchart LR
  SDK[Public Go SDK] --> AgentEngine[internal/agentengine]
  Server[harness9-server] --> AgentEngine
  Desktop[macOS desktop] --> AppService[internal/appservice]
  AppService --> Engine[internal/engine]
  AgentEngine --> LocalTools[Local built-in tools]
  Engine --> DesktopExec[Docker / local / Seatbelt]
```

---

## Core Features

Each feature below links to its full technical writeup on the [documentation site](https://zhangshenao.github.io/harness9/).

- **[macOS desktop app](https://zhangshenao.github.io/harness9/docs/desktop-app)** — Wails + React workspace: sessions, streaming chat, approvals, and Plan/Diff review. An unset sandbox setting routes bash through Docker; `SANDBOX_ENABLED=false` runs bash locally; Seatbelt (`sandbox-exec`) is used when that backend is selected.
- **[Web / SSE console](https://zhangshenao.github.io/harness9/docs/sse-protocol)** — standard HTTP/SSE console with reconnect, sequence dedup, and a live execution timeline.
- **[Context Engineering](https://zhangshenao.github.io/harness9/docs/context-engineering)** — SQLite-backed session persistence, LLM-summarization compaction at an 80% threshold.
- **[Long-Term Memory](https://zhangshenao.github.io/harness9/docs/long-term-memory)** — cross-session memory persisted to SQLite + FTS5, MEMORY.md materialized view injected into every prompt.
- **[Agent Skills](https://zhangshenao.github.io/harness9/docs/agent-skills)** — Progressive Disclosure: domain knowledge loaded on demand, keeping the system prompt lean.
- **[Human-in-the-Loop permissions](https://zhangshenao.github.io/harness9/docs/human-in-the-loop)** — a rule engine auto-classifies risk; only genuinely risky actions pause for approval.
- **[Planning module](https://zhangshenao.github.io/harness9/docs/planning)** — planning is a native capability: the LLM plans complex tasks via `plan_write` on its own, with checkpoint persistence, compaction immunity, and a stagnation detector.
- **[File system capabilities](https://zhangshenao.github.io/harness9/docs/file-system)** — OffloadHook moves oversized tool output to disk; FilePlanWriter persists plans as markdown.
- **[Sub-Agent delegation](https://zhangshenao.github.io/harness9/docs/sub-agent)** — delegate well-scoped subtasks to isolated sub-agents with restricted tool sets.
- **[Observability](https://zhangshenao.github.io/harness9/docs/eval)** — OpenTelemetry spans + metrics across the engine, LLM calls, and tool execution; ships with a Langfuse/Grafana/Jaeger-ready exporter.
- **[Test & Eval](https://zhangshenao.github.io/harness9/docs/eval)** — deterministic `ScriptedProvider`, an assertion framework, and a golden dataset that gates CI.
- **[Sandbox](https://zhangshenao.github.io/harness9/docs/sandbox)** — The public SDK has no sandbox option: `WithDefaultTools` runs bash and the file tools locally unless you supply tools that do otherwise. `harness9-server` registers those same tools with no sandbox environment. The macOS app routes bash through Docker when the sandbox setting is unset (`SANDBOX_ENABLED=false` runs bash locally) and through Seatbelt (`sandbox-exec`) when that backend is selected.
- **[AutoDev (`/autodev`)](https://zhangshenao.github.io/harness9/docs/autodev)** — a self-hosted development loop: clarify requirements → confirm a spec → delegate to a dev sub-agent that codes, tests, and opens the PR.
- **[MCP integration](https://zhangshenao.github.io/harness9/docs/mcp)** — connect any Model Context Protocol server via `.mcp.json`; tools appear transparently in the registry.
- **[Web search & fetch](https://zhangshenao.github.io/harness9/docs/web-search)** — `web_search`/`web_fetch` tools with SSRF hardening, no API key required.
- **[Decoupled SSE protocol](https://zhangshenao.github.io/harness9/docs/sse-protocol)** — standard `POST /runs` + `GET /runs/{id}/events` + `POST /runs/{id}/cancel`, normalized `ModelProvider`, event-driven `AgentEngine`, sequence-based dedup and reconnect.
- **Standard ReAct loop** — one LLM call per turn with the full tool list; concurrent tool execution and self-healing (tool errors round-trip back to the LLM as observations, triggering automatic retries).
- **Dual run modes** — blocking `Run` and streaming `RunStream`, sharing the same engine instance for the desktop app and evaluation harnesses.

---

## Core Modules

| Module | Description |
|---|---|
| **Desktop** | Native macOS workspace: sessions, streaming chat, approvals, Plan/Diff review, and the bundled SSE console. An unset sandbox setting routes bash through Docker; `SANDBOX_ENABLED=false` runs bash locally; Seatbelt is used when selected. |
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
| **Sandbox** | Public SDK and `harness9-server` run built-in tools locally. The macOS app routes bash through Docker when unset (`SANDBOX_ENABLED=false` runs bash locally) and through Seatbelt when selected. |
| **Observability** | OpenTelemetry tracing/metrics across engine, LLM calls, and tools; noop by default. |
| **Evals** | Automated evaluation framework, golden dataset, CI quality gate. |
| **MCP** | Model Context Protocol client integration, transparent tool injection. |
| **AutoDev** | Self-hosted development loop (`/autodev` skill + dev sub-agent). |
| **Env** | Zero-dependency `.env` loader. |

---

## Comparison to Other Frameworks

| Framework | Origin | Difference from harness9 |
|---|---|---|
| DeepAgents | LangChain | Python. `create_deep_agent` in `libs/deepagents/deepagents/graph.py` returns a LangGraph `CompiledStateGraph` via LangChain `create_agent`. harness9 keeps an explicit Go ReAct loop in this repository. |
| OpenHarness | HKUDS | Python (GitHub primary language). harness9 is Go and runs same-turn tool calls with goroutines. |
| OpenCode | Anomaly | Rust (GitHub primary language). A coding-agent CLI and desktop app. harness9 is an embeddable Go SDK; the ReAct loop is implemented in this repository. |
| OpenClaw | OpenClaw | TypeScript (GitHub primary language). harness9 is an embeddable Go runtime with an explicit ReAct loop and optional sub-agents. |
| HermesAgent | NousResearch | Python (GitHub primary language). harness9 is Go; same-turn tool calls run on goroutines, and context compaction is implemented in this repository. |
| Claude Agent SDK | Anthropic | Anthropic's SDK for Claude. harness9 talks to multiple providers, and the loop source is in this repository. |
| OpenAI Agent SDK | OpenAI | Python, multi-agent workflows via Handoffs. harness9 is Go and implements its own context compaction. |

---

## Star History

[![Star History Chart](star-history.svg)](https://github.com/ZhangShenao/harness9/stargazers)

> Since 2026-06-30 GitHub restricts stargazers API access to owners/collaborators, so third-party badges like star-history.com are broadly broken. The chart above is generated and committed daily as a static file by [`.github/workflows/star-history.yml`](.github/workflows/star-history.yml) using the repo's own `GITHUB_TOKEN`, so it doesn't depend on any third-party service's uptime.

---

## Ecosystem

<p align="center">
  <picture>
    <source media="(prefers-color-scheme: dark)" srcset="docs/assets/harness9-ecosystem-dark.png">
    <source media="(prefers-color-scheme: light)" srcset="docs/assets/harness9-ecosystem.png">
    <img alt="harness9 ecosystem: provider integrations, AUR packaging, self-evaluation, and listings" src="docs/assets/harness9-ecosystem.png" width="100%">
  </picture>
</p>

Documented relationships around harness9 are collected in [ECOSYSTEM.md](ECOSYSTEM.md). They are not a partner list and not production adoption.

- **Provider adapters in this repository:** OpenAI, Anthropic, OpenRouter, [OrcaRouter](https://github.com/ZhangShenao/harness9/pull/115), [Nodecode](https://github.com/ZhangShenao/harness9/pull/127), [Atlara](https://github.com/ZhangShenao/harness9/pull/128), and [Kunavo](https://github.com/ZhangShenao/harness9/pull/130). MCP servers, including the Streamable HTTP transport added in [v2.2.0](https://github.com/ZhangShenao/harness9/releases/tag/v2.2.0), connect through `.mcp.json`.
- **Packaging:** [harness9-bin](https://aur.archlinux.org/packages/harness9-bin) on the AUR packages harness9 Linux CLI binaries ([Discussion #154](https://github.com/ZhangShenao/harness9/discussions/154)).
- **Directory listings:** [Awesome Agentic Atlas](https://aaa.jeremyfhall.com/topic/harnesses-runtime-infra/target/mcp/), [promacanthus/awesome-golang-ai](https://github.com/promacanthus/awesome-golang-ai), and [crazy54/awesome-agentic-atlas](https://github.com/crazy54/awesome-agentic-atlas).
- **Public evaluation artifacts:** predictions, logs, and trajectories for the SWE-bench Lite self-evaluation are in [ZhangShenao/swebench-lite-20260913](https://github.com/ZhangShenao/swebench-lite-20260913).

Current status of external SDK embedding and adopters is tracked in [ECOSYSTEM.md](ECOSYSTEM.md) and [ADOPTERS.md](ADOPTERS.md).

---

## Execution Model & Security Boundaries

- **Public Go SDK:** The public SDK has no sandbox option. `WithDefaultTools` runs the built-in tools, including bash, in the local process unless you pass tools that do otherwise.
- **`harness9-server`:** Shares `internal/agentengine` with the public SDK and registers the same built-in tools with no sandbox environment, so they run locally.
- **macOS desktop app:** Goes through `internal/appservice` and `internal/engine`. When its sandbox setting is unset, bash runs through Docker. `SANDBOX_ENABLED=false` runs bash locally. Seatbelt (`sandbox-exec`) is used when that backend is selected.
- **Public SDK options:** The public SDK in v2.2.0 has no session-persistence option and no tool-authorization option. Earlier messages are passed by the caller via `history`.
- **Local data:** Session data stays on your machine (SQLite, tool_results, plans). Code stays on the machine unless a tool you enable sends it out.
- **Not a security boundary:** Built-in tools are not a security boundary.

See [Sandbox](https://zhangshenao.github.io/harness9/docs/sandbox) and [SECURITY.md](SECURITY.md).

---

## SWE-bench Benchmark

Self-evaluated **88.7%** (266/300, kimi-k3, strict pass@1; artifacts public in [ZhangShenao/swebench-lite-20260913](https://github.com/ZhangShenao/swebench-lite-20260913); official submission [SWE-bench/experiments#483](https://github.com/SWE-bench/experiments/pull/483) under review).

The run used the full [SWE-bench Lite](https://github.com/princeton-nlp/SWE-bench) 300, Wilson 95% CI [84.6%, 91.8%], `moonshotai/kimi-k3` via OpenRouter, the official `swebench` 4.1.0 harness, and blocked GitHub domains inside Docker so the agent could not fetch upstream answers.

The score belongs to the framework-plus-model pair (harness9 + Kimi K3). It is a self-evaluation, not an official leaderboard ranking. The submission is open and under review; it is not merged.

- Technical report: [88.7% on the Full SWE-bench Lite 300](https://zhangshenao.github.io/harness9/blog/swebench-lite-887)
- Public artifacts (predictions, logs, trajectories): [ZhangShenao/swebench-lite-20260913](https://github.com/ZhangShenao/swebench-lite-20260913)
- How to reproduce with `cmd/swebench`: [benchmark methodology](https://zhangshenao.github.io/harness9/docs/benchmark)

---

## Documentation

Full documentation, architecture write-ups, and technical blog posts live on the [documentation site](https://zhangshenao.github.io/harness9/), including the [AGENTS.md](AGENTS.md) project conventions used to drive this repo's own Agent.

| Doc | What it covers |
|---|---|
| [Quick Start](https://zhangshenao.github.io/harness9/docs/quick-start) | SDK, desktop, server, providers, FAQ |
| [Examples](examples/README.md) | Runnable SDK programs |
| [Sandbox](https://zhangshenao.github.io/harness9/docs/sandbox) | Which entry point sandboxes bash |
| [Execution Model & Security Boundaries](#execution-model--security-boundaries) | Where built-in tools run and what the public SDK does not include |
| [Contributing](CONTRIBUTING.md) | Setup, DCO, pull requests |
| [Ecosystem](ECOSYSTEM.md) | Provider integrations, packaging, listings |
| [Adopters](ADOPTERS.md) | Documented production, internal, or evaluation use |
| [Security](SECURITY.md) | Vulnerability reporting and sandbox boundaries |
| [Roadmap](ROADMAP.md) | Public milestones |

---

## License

[MIT](LICENSE)
