# harness9 Web (SSE Console)

On macOS, use the [desktop console](../docs/core-features-en/desktop-app.md) and select the no-key demo on the welcome screen. Suggestions fill the composer for review. With a real provider, Bash runs on the host.

English | [简体中文](README.zh-CN.md)

A standard frontend/backend Agent client: React 18 + TypeScript + Vite.

`harness9-server` shares `internal/agentengine` with the public Go SDK. Built-in tools, including bash, run in the local process. The server has no Docker / Seatbelt sandbox option.

Run each block from the repository root with Node.js 22. Omit `--mock` only after [configuring a provider](../docs/core-features-en/quick_start.md).

## Development

```bash
# 1. Start the backend (another terminal)
go run ./cmd/harness9-server --mock --addr 127.0.0.1:8787

# 2. Start the frontend
cd web
npm ci
npm run dev
```

Open the Vite URL printed by the server (`http://localhost:5173/?token=...`). Vite proxies `/runs`, `/api`, and `/healthz` to `127.0.0.1:8787`. The UI stores the token and sends it on API requests.

## Production build

```bash
cd web
npm ci
npm run build
cd ..
go run ./cmd/harness9-server --mock --static web/dist
```

Then visit the console URL printed at startup (`http://127.0.0.1:8787/?token=...`).

## Embed in the macOS client

The `desktop/` Wails app already includes an entry (sidebar“⚡ SSE 控制台” / `SSE` menu). After building:

```bash
./scripts/package-sse-console.sh
```

The script packs `harness9-server` and `web/dist` into `Contents/Resources`, then re-applies the ad-hoc signature.

## Client notes

| File | Role |
|------|------|
| `src/lib/sse.ts` | EventSource subscription, terminal close, exponential backoff reconnect, Last-Event-ID resume |
| `src/lib/dedup.ts` | Deduplicate by `seq_id` |
| `src/lib/rafBuffer.ts` | Batch `text.delta` with requestAnimationFrame |
| `src/hooks/useAgentRun.ts` | AgentEvent → message / tool card / timeline state machine |
| `src/components/ProcessPanel.tsx` | Live execution trace and token usage |

## Tests

```bash
cd web
npm ci
npm test
npm run build
```

## Environment variables

- `VITE_API_BASE`: backend URL (empty by default; same origin / Vite proxy)
- `VITE_BACKEND`: Vite proxy target (default `http://127.0.0.1:8787`)
- `VITE_API_TOKEN`: optional API token when the page URL does not include `?token=`
