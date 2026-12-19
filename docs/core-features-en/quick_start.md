# harness9 Quick Start Guide

This guide walks you through installation, configuration, and running your first harness9 Agent session in 5 minutes.

Start with the public Go SDK:

```bash
go get github.com/ZhangShenao/harness9/v2
```

The v2.1.4 SDK has no session-persistence option and no tool-authorization option. Pass earlier messages through `history`. Built-in tools, including bash, run locally. See the [examples guide](https://github.com/ZhangShenao/harness9/blob/master/examples/README.md).

<p align="center">
  <picture>
    <source media="(prefers-color-scheme: dark)" srcset="../assets/harness9-developer-flow-dark.png">
    <img alt="harness9 developer flow" src="../assets/harness9-developer-flow.png" width="100%">
  </picture>
</p>

<p align="center">
  <picture>
    <source media="(prefers-color-scheme: dark)" srcset="../assets/harness9-architecture-dark.png">
    <img alt="harness9 architecture" src="../assets/harness9-architecture.png" width="100%">
  </picture>
</p>

---

## 1. Installation

### Option 1: public Go SDK (recommended)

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

### Option 2: macOS desktop app

```bash
git clone https://github.com/ZhangShenao/harness9
cd harness9

# Prerequisites: Go 1.25+, Node 18+, Xcode CLT, wails CLI
go install github.com/wailsapp/wails/v2/cmd/wails@latest
cd desktop && wails build
open build/bin/harness9.app
```

### Option 3: Web / SSE console

```bash
git clone https://github.com/ZhangShenao/harness9
cd harness9

# Terminal 1: backend
go run ./cmd/harness9-server

# Terminal 2: web client
cd web && npm install && npm run dev
```

---

## 2. Configure the API Key

harness9 uses an OpenAI-compatible interface (Anthropic, OpenRouter, and others are also supported).

```bash
export OPENAI_API_KEY="sk-..."
```

It's recommended to add the command above to `~/.zshrc` or `~/.bashrc` so you don't need to set it every time.

### Optional: switch models

```bash
export LLM_MODEL="openai/gpt-4o"          # Default: openai/gpt-4o-mini
```

### Optional: use OpenRouter or another compatible API

```bash
export OPENAI_BASE_URL="https://openrouter.ai/api/v1"
export OPENAI_API_KEY="<your-openrouter-key>"
export LLM_MODEL="openai/gpt-4o"
```

### Using OrcaRouter

[OrcaRouter](https://orcarouter.ai) is an OpenAI-compatible model-routing gateway: a single API key grants access to models from many upstream providers (model names keep the provider prefix, e.g. `openai/gpt-4o-mini`, `deepseek/deepseek-chat`). Support was added by the harness9 maintainer in [PR #115](https://github.com/ZhangShenao/harness9/pull/115). That is a provider integration, not a documented partnership:

```bash
export ORCAROUTER_API_KEY="sk-orca-..."
export LLM_MODEL="openai/gpt-4o-mini"
```

The gateway URL defaults to `https://api.orcarouter.ai/v1`; override it with `ORCAROUTER_BASE_URL` for self-hosted or proxied gateways.

When both `OPENAI_API_KEY` and `ORCAROUTER_API_KEY` are present, choose explicitly with `LLM_PROVIDER` (`orcarouter` or `openai`); with only an OrcaRouter key configured, OrcaRouter is selected automatically — no extra setup needed.

### Using Nodecode

[Nodecode](https://nodecode.ai/zero-data-retention) is an EU-based, memory-only zero-data-retention OpenAI-compatible inference API by Foresight Labs (see the [Cyber v1 docs](https://nodecode.ai/docs/cyber)). The adapter was contributed in [PR #127](https://github.com/ZhangShenao/harness9/pull/127); the contributor disclosed an affiliation with Foresight Labs:

```bash
export NODECODE_API_KEY="sk-nc-..."
export LLM_MODEL="nodecode-cyber-v1"
```

The endpoint defaults to `https://api.nodecode.ai/v1` and the model defaults to `nodecode-cyber-v1` when Nodecode is active; override the endpoint with `NODECODE_BASE_URL` if routing through a proxy.

When multiple provider keys are configured, set `LLM_PROVIDER` explicitly (`nodecode`, `orcarouter`, or `openai`); with only `NODECODE_API_KEY` set, Nodecode is selected automatically.

### Using Atlara

[Atlara](https://atlara.ai) is a local-first, OpenAI-compatible AI API: one key covers open models (DeepSeek, GLM, Qwen) as well as Claude, GPT and Gemini (see the [API docs](https://cloud.atlara.ai/docs); create a key at [cloud.atlara.ai](https://cloud.atlara.ai)). The adapter was contributed in [PR #128](https://github.com/ZhangShenao/harness9/pull/128); the contributor disclosed that they work on Atlara:

```bash
export ATLARA_API_KEY="your-atlara-key"
export LLM_MODEL="DeepSeek-V4.1-Flash"
```

The endpoint defaults to `https://api.atlara.ai/v1` and the model defaults to `DeepSeek-V4.1-Flash` when Atlara is active; model ids are case-sensitive (browse them at [atlara.ai/models](https://atlara.ai/models)). Override the endpoint with `ATLARA_BASE_URL` if routing through a proxy.

When multiple provider keys are configured, set `LLM_PROVIDER` explicitly (`atlara`, `nodecode`, `orcarouter`, or `openai`); with only `ATLARA_API_KEY` set, Atlara is selected automatically.

### Using Kunavo

Use the full model ID from the [Kunavo Chat Completions guide](https://kunavo.com/docs/chat) without a provider prefix. If you copied `.env.example`, replace its sample `LLM_MODEL` value. The adapter was contributed in [PR #130](https://github.com/ZhangShenao/harness9/pull/130); the contributor disclosed that they operate Kunavo.

```bash
export LLM_PROVIDER=kunavo
export KUNAVO_API_KEY="<your-kunavo-key>"
export LLM_MODEL=claude-haiku-4-5
```

With only `KUNAVO_API_KEY` configured, harness9 selects Kunavo and defaults to `claude-haiku-4-5`. Set `LLM_PROVIDER=kunavo` explicitly if you also have other keys. Otherwise, OpenAI takes priority and multiple gateway keys without an OpenAI key require a choice.

The default base URL is `https://api.kunavo.com/v1`. Only override `KUNAVO_BASE_URL` for a trusted proxy. After starting the server, check `provider` and `model` at `GET /api/info` before your first request.

### Using Anthropic

```bash
export ANTHROPIC_API_KEY="sk-ant-..."
export LLM_MODEL="claude-sonnet-4-6"
```

### Using a project-level `.env` file

Place a `.env` file in the project directory (**do not commit it to Git**):

```env
OPENAI_API_KEY=sk-...
LLM_MODEL=openai/gpt-4o-mini
```

> Priority: `export`-ed environment variables > `.env` file

---

## 3. First Run

### Go SDK

Run the snippet in Option 1. The built-in tools execute locally. To continue a conversation, pass earlier messages as `history` on the next `Run` call.

### Desktop app

1. Open `harness9.app` and choose your project directory as the workspace.
2. Describe a task in the composer; the agent plans, calls tools, and renders progress in the conversation.
3. The approval panel pauses before high-risk operations that need human confirmation.

### Web console

1. The backend listens on `127.0.0.1:8787` by default; pass a workspace explicitly if needed:

```bash
go run ./cmd/harness9-server --workdir /your/project
```

2. Open the Vite URL (default `http://localhost:5173`) and send a task. Add `--mock` to exercise the full event stream without an API key.

---

## 4. Basic Operations

| Operation | Description |
|------|------|
| New conversation | Clear the current session and subscription, then start a new task |
| Send / stop | Stop a running task; the terminal event is `run.cancelled` |
| Approval | High-risk tool calls pause in the desktop/console approval panel |
| Execution trace | The right-hand panel shows tool calls, timing, and token usage |
| Session restore | Pick a historical session from the desktop sidebar; in the web console, start a new run |

---

## 5. Configure Project Conventions (optional)

Place an `AGENTS.md` file in the project root; it is automatically injected into the System Prompt at startup:

```markdown
# My Project Conventions

## Tech Stack
- Go 1.25, PostgreSQL 16

## Coding Conventions
- Every function must have a comment
- Never access the database directly — always go through the Repository layer
```

---

## 6. Add Skills (optional)

Place domain knowledge that the Agent can load on demand under `skills/<name>/SKILL.md`:

```bash
mkdir -p skills/refactor-guide
```

```markdown
---
name: refactor-guide
description: Use when refactoring Go code — explains team conventions
---

# Refactoring Conventions
1. Run go vet first and fix all warnings
2. Keep functions under 50 lines
```

---

## 7. Context Management

On the desktop app and related runtime paths, conversation history is persisted to `~/.harness9/sessions.db`; the desktop app restores it from the sidebar. The public SDK does not persist sessions: the caller passes earlier messages via `history`. The execution panel shows live token usage.

When the context approaches the model limit, harness9 automatically calls the LLM to generate a conversation summary (SummarizationCompactor), retaining key information while continuing the session:

Compaction records are surfaced through the execution events.

---

## 8. Headless / CI Mode

Without a GUI, start the HTTP/SSE server and let scripts or CI create runs and subscribe to events:

```bash
go run ./cmd/harness9-server --workdir /your/project
```

See the [SSE Protocol Design](sse-protocol.md) for the protocol and examples.

---

## FAQ

**Q: The API Key isn't working?**
Confirm that `export` was run in the current shell, or check whether the `.env` file is in the correct directory.

**Q: How do I use an Anthropic Claude model?**
Set `ANTHROPIC_API_KEY` and set `LLM_MODEL` to a Claude model name such as `claude-sonnet-4-6`.

**Q: Where is session data stored?**
The desktop runtime stores sessions in `~/.harness9/sessions.db` (SQLite); deleting this file clears those historical sessions. The public SDK does not write that database.

**Q: How do I fully clear the current session?**
Click "New Conversation" in the desktop app; the old session data is still retained and can be restored from the sidebar.

**Q: Does the public SDK or `harness9-server` sandbox bash?**
No. Both share `internal/agentengine` and run built-in tools, including bash, locally. Only the macOS desktop app routes bash through Docker when the sandbox setting is unset, runs locally when `SANDBOX_ENABLED=false`, or uses Seatbelt (`sandbox-exec`) when that backend is selected.

**Q: Where are provider integrations and packaging documented?**
See [ECOSYSTEM.md](https://github.com/ZhangShenao/harness9/blob/master/ECOSYSTEM.md). Provider adapters are integrations of those model APIs into harness9, not production adoption.
