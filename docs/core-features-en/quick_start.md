# Quick start

Run a local example without credentials, then choose the SDK, HTTP server or desktop app.

On a Mac, start with the [desktop workspace](desktop-app.md) and try the no-key SSE demo before choosing a project.

## 1. Run without an API key

Use Go 1.25.3 or later. The first build downloads Go modules. The example itself uses an in-process provider.

```bash
git clone https://github.com/ZhangShenao/harness9.git
cd harness9
go run ./examples/tool-failure
```

A tool reports division by zero. The model receives the error, retries with a valid divisor and finishes with `run.completed turns=3 output="10 / 2 = 5"`.

![Tool failure, corrected arguments and final answer](../assets/tool-recovery.svg)

### Try the browser console

Run these commands from the repository root. Node.js 22 builds the client. Open the console URL printed at startup (it includes `?token=`) and send a prompt.

```bash
(cd web && npm ci && npm run build)
go run ./cmd/harness9-server --mock --addr 127.0.0.1:8787 --static web/dist
```

The mock uses a real local shell to run `pwd && ls -la`. Stop the server with Ctrl+C. To use a real provider, configure it below and omit `--mock`. The server runs shell commands locally without a desktop approval panel. Use a trusted workspace and keep the listener on loopback. `/runs` and `/api` require the API token printed at startup; CLI callers should send `Authorization: Bearer <token>`.

### Embed in a Go application

In a separate directory, create a Go module and save the following program as `main.go`. Configure OpenAI in step 2 before running `go run .`.

```bash
mkdir hello-harness9 && cd hello-harness9
go mod init example.com/hello-harness9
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
	p, err := harness9.NewOpenAIProvider("gpt-4o-mini")
	if err != nil {
		log.Fatal(err)
	}
	agent, err := harness9.New(p, harness9.WithMaxTurns(3))
	if err != nil {
		log.Fatal(err)
	}
	res, err := agent.Run(context.Background(), "What does context cancellation do in Go?")
	if err != nil {
		log.Fatal(err)
	}
	fmt.Println(res.Output)
}
```

The SDK starts with no tools. Use `WithTools` for selected functions. `WithDefaultTools(".")` enables local file, shell and web tools. Pass prior user and assistant messages as `history` to continue a chat. See [runnable examples](https://github.com/ZhangShenao/harness9/blob/master/examples/README.md).

### Intercept tool calls with hooks

Implement `harness9.Hook` to add middleware around tool execution, then register it with `WithHooks`. `BeforeTool` can allow, deny or rewrite a call's arguments; `AfterTool` can inspect or rewrite the result. Hooks run in registration order before the tool and in reverse order after it.

```go
type auditHook struct{}

func (auditHook) BeforeTool(ctx context.Context, call harness9.ToolCall) (harness9.ToolDecision, error) {
	if call.Name == "bash" {
		return harness9.DenyTool("bash is disabled in this deployment"), nil
	}
	return harness9.AllowTool(), nil
}

func (auditHook) AfterTool(ctx context.Context, call harness9.ToolCall, result harness9.ToolResult) harness9.ToolResult {
	result.Output = strings.TrimSpace(result.Output)
	return result
}

agent, err := harness9.New(p, harness9.WithDefaultTools("."), harness9.WithHooks(auditHook{}))
```

A denied call never reaches the tool. The model receives the reason as an error observation, so the ReAct loop continues and the model can adapt. Hooks may run concurrently when the model requests several tools in one turn, so implementations must be safe for concurrent use.

### Build the macOS app

From the repository root with Xcode command line tools and Node.js 22 installed, use the Wails version pinned in `desktop/go.mod`.

```bash
cd desktop
version="$(go list -m -f '{{.Version}}' github.com/wailsapp/wails/v2)"
go install "github.com/wailsapp/wails/v2/cmd/wails@${version}"
wails build
cd ..
(cd web && npm ci)
./scripts/package-sse-console.sh
open desktop/build/bin/harness9.app
```

## 2. Connect a model

Set the variables in the shell that launches the program. Use a model ID accepted by your endpoint. The OpenAI adapter requires both a key and a base URL.

```bash
export OPENAI_API_KEY="<your-key>"
export OPENAI_BASE_URL="https://api.openai.com/v1"
export LLM_MODEL="gpt-4o-mini"
```

The example above passes a model ID directly. For gateway selection in Go, import `os` and use `harness9.NewProviderFromEnv(os.Getenv("LLM_MODEL"))`. An empty argument selects the provider default. When switching providers, clear unused keys or set `LLM_PROVIDER` explicitly.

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

### Using TrustedRouter

[TrustedRouter](https://trustedrouter.com/docs?utm_source=harness9) is an OpenAI-compatible model router whose gateways run in attested confidential-computing environments. Create a key in the [console](https://trustedrouter.com/console/api-keys?utm_source=harness9):

```bash
export TRUSTEDROUTER_API_KEY="your-trustedrouter-key"
export LLM_MODEL="deepseek/deepseek-v4-flash"
```

`LLM_MODEL` accepts any chat model ID from the [public model list](https://api.trustedrouter.com/v1/models) (no key needed), for example `anthropic/claude-sonnet-5.5`, `openai/gpt-5.4-mini`, `google/gemini-3.5-flash` or `z-ai/glm-5.3`. The model defaults to `deepseek/deepseek-v4-flash` when TrustedRouter is active, and the endpoint to `https://api.trustedrouter.com/v1`; override the endpoint with `TRUSTEDROUTER_BASE_URL` if routing through a proxy.

With only `TRUSTEDROUTER_API_KEY` set, TrustedRouter is selected automatically; set `LLM_PROVIDER=trustedrouter` explicitly if you also have other keys. Requests carry an `X-Title: harness9` header that names the app.

### Using MartLLM

[MartLLM](https://martllm.com/docs?ref=agent:harness9) is an OpenAI-compatible model gateway: one key reaches chat models from many vendors (the same key also covers image, video, music and speech models). Create a key in the [dashboard](https://martllm.com/signup?ref=agent:harness9&next=/dashboard/keys):

```bash
export MARTLLM_API_KEY="your-martllm-key"
export LLM_MODEL="deepseek/deepseek-v4-flash"
```

`LLM_MODEL` accepts any chat model ID from the [public model list](https://api.martllm.com/v1/models) (no key needed; rows with `supports_tools: true` take tool calls), for example `z-ai/glm-5.3`, `moonshotai/kimi-k3`, `qwen/qwen3.6-plus` or `google/gemini-3.5-flash`. The model defaults to `deepseek/deepseek-v4-flash` when MartLLM is active, and the endpoint to `https://api.martllm.com/v1`; override the endpoint with `MARTLLM_BASE_URL` if routing through a proxy.

With only `MARTLLM_API_KEY` set, MartLLM is selected automatically; set `LLM_PROVIDER=martllm` explicitly if you also have other keys. Requests carry an `X-Title: harness9` header that names the app.

### Using Atlas Cloud

[Atlas Cloud](https://www.atlascloud.ai/docs?utm_source=github&utm_medium=link&utm_campaign=harness9) is an OpenAI-compatible model gateway: one key reaches chat models from many vendors. Create a key in the [console](https://console.atlascloud.ai/api-keys?utm_source=github&utm_medium=link&utm_campaign=harness9):

```bash
export ATLASCLOUD_API_KEY="your-atlascloud-key"
export LLM_MODEL="deepseek-ai/deepseek-v4.1-flash"
```

`LLM_MODEL` accepts any chat model ID from the [model list](https://api.atlascloud.ai/v1/models) (a key is required; entries whose `tools` parameter is `true` take tool calls), for example `zai-org/glm-5.3`, `deepseek-ai/deepseek-v4-pro` or `moonshotai/kimi-k2.5`. The model defaults to `deepseek-ai/deepseek-v4.1-flash` when Atlas Cloud is active, and the endpoint to `https://api.atlascloud.ai/v1`; override the endpoint with `ATLASCLOUD_BASE_URL` if routing through a proxy.

With only `ATLASCLOUD_API_KEY` set, Atlas Cloud is selected automatically; set `LLM_PROVIDER=atlascloud` explicitly if you also have other keys.

### Using AI API (aiapi.network)

[AI API (aiapi.network)](https://docs.aiapi.network) is a hosted OpenAI-compatible API that serves models from several labs. Create a key on the [keys page](https://aiapi.network/keys):

```bash
export LLM_PROVIDER=aiapi-network
export AI_API_KEY="your-ai-api-key"
export LLM_MODEL=deepseek-v4.1-flash
```

`LLM_MODEL` accepts any text model ID from the [model list](https://aiapi.network/models), without a vendor prefix, for example `glm-5.3-flash` or `gpt-6.1-terra`. The model defaults to `deepseek-v4.1-flash` when AI API is active, and the endpoint to `https://api.aiapi.network/v1`; override the endpoint with `AI_API_BASE_URL` if routing through a proxy.

`AI_API_KEY` is a generic name that another tool may already use, so AI API is never selected automatically: set `LLM_PROVIDER=aiapi-network` explicitly.

### Using Ollama

[Ollama](https://ollama.com) runs open models locally and exposes an OpenAI-compatible endpoint under `/v1`, so no API key is needed:

```bash
export LLM_PROVIDER=ollama
export LLM_MODEL=qwen2.5-coder:7b
```

The endpoint defaults to `http://localhost:11434/v1`; override it with `OLLAMA_BASE_URL` when Ollama runs remotely or inside a container. Because there is no key to detect, Ollama is never selected automatically: set `LLM_PROVIDER=ollama` explicitly. Pull the model first with `ollama pull qwen2.5-coder:7b`.

Ollama sizes a model's context from the available VRAM, and can allocate as little as 4K, while harness9 plans from the model limits it knows (for example 32K for `qwen2.5-coder:7b`). Compaction can therefore start later than the context Ollama actually allocated. Raise it on the Ollama side with `OLLAMA_CONTEXT_LENGTH` (for example `export OLLAMA_CONTEXT_LENGTH=32768`) if you see truncated prompts. See https://docs.ollama.com/context-length.

### Using AWS Bedrock

[Amazon Bedrock](https://aws.amazon.com/bedrock/) serves Claude, Nova, Llama and other models behind the vendor-neutral [Converse API](https://docs.aws.amazon.com/bedrock/latest/userguide/conversation-inference.html). It authenticates with AWS credentials (IAM roles, SigV4) instead of an API key, which keeps LLM traffic inside your AWS account and works with VPC endpoints:

```bash
export LLM_PROVIDER=bedrock
export AWS_REGION=us-east-1
export AWS_ACCESS_KEY_ID="<your-access-key-id>"
export AWS_SECRET_ACCESS_KEY="<your-secret-access-key>"
export LLM_MODEL=us.anthropic.claude-sonnet-4-6-v1:0
```

Credentials come from the environment variables above or from the shared credentials file selected by `AWS_PROFILE` (default `default`); temporary STS credentials also need `AWS_SESSION_TOKEN`. The adapter does not read IMDS / ECS / EKS role credentials, `credential_process` or SSO profiles: export static credentials when you rely on those. The region is read from `AWS_REGION`, then `AWS_DEFAULT_REGION`, then the profile's `region`. Because there is no API key to detect, Bedrock is never selected automatically: set `LLM_PROVIDER=bedrock` explicitly.

The endpoint defaults to `https://bedrock-runtime.<region>.amazonaws.com`; override it with `BEDROCK_BASE_URL`. The adapter talks to Converse (`/converse`) and ConverseStream (`/converse-stream`) directly over HTTP with SigV4 signing, so no AWS SDK dependency is added. Model IDs are region- and account-specific: list them with `aws bedrock list-foundation-models` or use the inference profile IDs shown in the Bedrock console.

### Using Google Gemini

The Gemini adapter speaks Google's native `generateContent` REST protocol rather than an OpenAI-compatible shim, so it maps tool results to `functionResponse` parts and turns `thought` parts into thinking deltas. Get a key at [Google AI Studio](https://aistudio.google.com/apikey):

```bash
export LLM_PROVIDER=gemini
export GEMINI_API_KEY="<your-gemini-key>"
export LLM_MODEL=gemini-2.5-flash
```

With only `GEMINI_API_KEY` configured, harness9 selects Gemini and defaults to `gemini-2.5-flash`. Set `LLM_PROVIDER=gemini` explicitly if you also have other keys. The endpoint defaults to `https://generativelanguage.googleapis.com/v1beta`; override `GEMINI_BASE_URL` only for a trusted proxy.

### Anthropic Messages API

In Go, replace the provider constructor with `p, err := harness9.NewAnthropicProvider("claude-sonnet-4-6", 4096)`. This adapter requires both variables below. The SDK’s `NewProviderFromEnv` and the standalone server select OpenAI-compatible endpoints only.

```bash
export ANTHROPIC_API_KEY="<your-key>"
export ANTHROPIC_BASE_URL="https://api.anthropic.com"
```

### Workspace configuration

The server reads `.env` from `--workdir`. Exported variables take precedence. SDK constructors read the process environment, so load any files in your application first. Keep credentials out of version control.

## 3. Work in the desktop app

Select a project, send a task and review approval prompts and file changes. See [desktop sessions](desktop-app.md) and [shell isolation](sandbox.md).

## 4. Basic Operations

| Operation | Description |
|------|------|
| New conversation | Clear the current session and subscription, then start a new task |
| Send / stop | Stop a running task; the terminal event is `run.cancelled` |
| Approval | High-risk tool calls pause in the desktop workspace only |
| Execution trace | The right-hand panel shows tool calls, timing, and token usage |
| Session restore | Pick a historical session from the desktop sidebar; in the web console, start a new run |

---

## 5. Configure Project Conventions (optional)

In the desktop workspace, place an `AGENTS.md` file in the project root. It is automatically injected into the System Prompt at startup:

```markdown
# My Project Conventions

## Tech Stack
- Go 1.25, PostgreSQL 16

## Coding Conventions
- Every function must have a comment
- Never access the database directly — always go through the Repository layer
```

---

## 6. Add desktop skills (optional)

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

The desktop runtime can [compact long conversations](progressive-compactor.md) as they approach the context limit. Look for compaction events in the execution trace.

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
Check the key and base URL in the process environment. For a server, check `GET /api/info` for the active provider and model.

**Q: Where is session data stored?**
The desktop runtime stores sessions in `~/.harness9/sessions.db` (SQLite); deleting this file clears those historical sessions. The public SDK does not write that database.

**Q: How do I fully clear the current session?**
Click "New Conversation" in the desktop app; the old session data is still retained and can be restored from the sidebar.

**Q: Does the public SDK or `harness9-server` sandbox bash?**
No. Both share `internal/agentengine` and run built-in tools, including bash, locally. Only the macOS desktop app routes bash through Docker when the sandbox setting is unset, runs locally when `SANDBOX_ENABLED=false`, or uses Seatbelt (`sandbox-exec`) when that backend is selected.

**Q: Where are provider integrations and packaging documented?**
See [ECOSYSTEM.md](https://github.com/ZhangShenao/harness9/blob/master/ECOSYSTEM.md). Provider adapters are integrations of those model APIs into harness9, not production adoption.
