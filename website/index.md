---
layout: home

hero:
  name: "harness9"
  text: "Embed a local-first Agent runtime in Go"
  tagline: Start with the public SDK — go get github.com/ZhangShenao/harness9/v2. Desktop and HTTP/SSE are the other two entry points.
  image:
    src: /assets/harness9-banner-dark.png
    alt: harness9
  actions:
    - theme: brand
      text: Quick Start →
      link: /docs/quick-start
    - theme: alt
      text: Read the Docs
      link: /docs/quick-start

features:
  - icon: 📦
    title: Public Go SDK
    details: Import github.com/ZhangShenao/harness9/v2. Built-in tools, including bash, run locally. The v2.1.4 SDK has no session-persistence option and no tool-authorization option; pass earlier messages via history.
  - icon: 🎯
    title: Simple
    details: Minimal abstraction layers, straightforward and readable code, and very few direct dependencies. Adopting harness9 doesn't mean buying into a complex conceptual system.
  - icon: ✅
    title: Complete
    details: Covers every core module an Agent needs to run — Engine, Provider, Schema, Tools, Env — ready to use out of the box.
  - icon: 🚀
    title: Production-Ready
    details: Error recovery, context management, timeout control, concurrent tool execution, and Path Traversal protection — not just a demo.
  - icon: 💻
    title: macOS Desktop App
    details: Wails + React workspace with sessions, streaming chat, approval dialogs, Plan/Diff review, and Seatbelt when that backend is selected. An unset sandbox setting routes bash through Docker.
  - icon: 🌐
    title: Web / SSE Console
    details: A standard HTTP/SSE web client with sequence dedup, rAF batching, reconnect, and a live execution timeline. harness9-server runs built-in tools locally.
  - icon: 🧠
    title: Context Engineering
    details: LLM-based summarization compaction, SQLite session persistence on the desktop runtime, and automatic triggering at an 80% threshold.
  - icon: 🗃️
    title: Long-Term Memory
    details: Cross-session Long-Term Memory backed by SQLite + FTS5, with a MEMORY.md materialized view injected in real time. Triggered three ways — explicit tools, pre-compaction extraction, and nudges — with zero new dependencies.
  - icon: 📋
    title: Planning Module
    details: Plan Mode for plan-then-execute workflows, TodoStore state-machine validation, tool-layer permission filtering, automatic continuation, and stagnation detection.
  - icon: 🔀
    title: Concurrent Tool Execution
    details: Multiple tools run concurrently within a single turn, each with independent timeout control. On failure, the error is passed straight back to the LLM to trigger automatic retries.
  - icon: 🤖
    title: Sub-Agent Delegation
    details: Delegate well-scoped subtasks to isolated sub-agents with their own context and restricted tool sets, in foreground or background.
---

## Architecture Overview

![harness9 architecture](/assets/harness9-architecture-dark.png)

The public SDK and `harness9-server` share `internal/agentengine` and run built-in tools locally. The macOS desktop app uses `internal/appservice` and `internal/engine`.

---

## Developer Flow

![harness9 developer flow](/assets/harness9-developer-flow-dark.png)

Install the public SDK, configure a provider key, run `agent.Run` or `RunStream`, then extend with custom tools and the example programs. The v2.1.4 SDK has no session-persistence option and no tool-authorization option.

## Ecosystem

![harness9 ecosystem](/assets/harness9-ecosystem-dark.png)

Provider adapters in this repository include OpenAI, Anthropic, OpenRouter, OrcaRouter, Nodecode, Atlara, and Kunavo. Those are integrations of model APIs into harness9. Nodecode, Atlara, and Kunavo contributions disclosed an affiliation with those providers. OrcaRouter support was added by the maintainer; no separate public partnership evidence was found.

The AUR package [harness9-bin](https://aur.archlinux.org/packages/harness9-bin) currently packages the v2.0.0 Linux CLI binaries. Packaging is not SDK embedding. GitHub code search and pkg.go.dev did not show an external project importing the public Go module. Awesome-list mentions are listings, not adopters.

See [ECOSYSTEM.md](https://github.com/ZhangShenao/harness9/blob/master/ECOSYSTEM.md) and [ADOPTERS.md](https://github.com/ZhangShenao/harness9/blob/master/ADOPTERS.md).

## Quick Start

### Embed the Go SDK

```bash
go get github.com/ZhangShenao/harness9/v2
```

### Build the desktop app

```bash
git clone https://github.com/ZhangShenao/harness9
cd harness9
go install github.com/wailsapp/wails/v2/cmd/wails@latest
cd desktop && wails build
open build/bin/harness9.app
```

### Configure API Keys

```bash
# OpenAI / OpenRouter
export OPENAI_API_KEY="sk-..."

# or Anthropic
export ANTHROPIC_API_KEY="sk-ant-..."
```

### Launch the web console

```bash
go run ./cmd/harness9-server --workdir /your/project
# in another terminal
cd web && npm install && npm run dev
```

> For more configuration options, see the [Quick Start Guide](/docs/quick-start).

Self-evaluated 88.7% (266/300, kimi-k3, strict pass@1; artifacts public in [ZhangShenao/swebench-lite-20260913](https://github.com/ZhangShenao/swebench-lite-20260913); official submission [SWE-bench/experiments#483](https://github.com/SWE-bench/experiments/pull/483) under review).
