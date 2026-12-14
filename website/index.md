---
layout: home

hero:
  name: "harness9"
  text: "A lightweight Go Agent Harness framework"
  tagline: Feature-complete and production-ready, with minimal abstractions and code that stays out of your way.
  image:
    src: ''
    alt: 'harness9 desktop workspace'
  actions:
    - theme: brand
      text: Quick Start →
      link: /docs/quick-start
    - theme: alt
      text: Read the Docs
      link: /docs/desktop-app

features:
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
    details: Wails + React workspace with sessions, streaming chat, approval dialogs, Plan/Diff review, and a native Seatbelt sandbox.
  - icon: 🌐
    title: Web / SSE Console
    details: A standard HTTP/SSE web client with sequence dedup, rAF batching, reconnect, and a live execution timeline.
  - icon: 🧠
    title: Context Engineering
    details: LLM-based summarization compaction, SQLite session persistence, and automatic triggering at an 80% threshold — long conversations never lose their semantics.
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

```mermaid
flowchart LR
  Client[Desktop App / Web Console] --> Runtime[harness9-server / appservice]
  Runtime --> Engine[engine / agentengine]
  Engine --> Provider[Provider]
  Engine --> Tools[Tools / Sandbox / MCP]
  Engine --> Memory[Memory / LTM / Planning]
```

---

## Quick Start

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
