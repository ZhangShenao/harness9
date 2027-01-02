# HTTP and SSE

Create a run, subscribe to its events and resume after a disconnect using the last sequence ID.

> Status: v1 implemented  
> Transport: HTTP/1.1 + Server-Sent Events  
> Core code: `internal/agentevent`, `internal/modelprovider`, `internal/agentengine`, `internal/runs`, `internal/httpapi`, `web/`

---

## 1. Background and goals

### 1.1 Problems with the previous architecture

The desktop client used Wails bindings to call `appservice.Service` in-process, with events pushed through `EventsEmit("agent:event", evt)`. That had four structural problems:

1. **Client/runtime coupling** — non-Wails clients could not connect.
2. **No unified event contract** — the desktop app consumed `internal/engine` event types, while the web client had no stable cross-process contract.
3. **Provider differences leaked** — vendor stream shapes were still visible to the engine.
4. **No resumable stream** — a dropped channel meant restarting the whole run.

### 1.2 Goals

| Goal | Decision |
|------|----------|
| Decouple client and runtime | Standalone `cmd/harness9-server` + `web/` client |
| Separate create / subscribe / cancel | `POST /runs`, `GET /runs/{id}/events`, `POST /runs/{id}/cancel` |
| Standard event contract | Nine `AgentEvent` types in `internal/agentevent` |
| Hide provider differences | `internal/modelprovider` normalizes `text_delta` / `thinking_delta` / `finished` / `error` |
| Event-driven loop | `internal/agentengine` emits a standard event for every state change |
| Resumable stream | Per-run `seq_id`, replayable event log, `Last-Event-ID` |
| Real-time without render churn | EventSource + `requestAnimationFrame` batching |
| Exactly one terminal event | `run.completed` / `run.failed` / `run.cancelled` |

### 1.3 Non-goals

- No multi-tenant auth; the server binds to loopback and targets a local machine.
- No database persistence for run event logs; the most recent 100 runs live in memory.
- The desktop app keeps using the in-process `internal/engine`; the web console uses HTTP/SSE, so `internal/engine` and `internal/agentengine` coexist.
- No `tool.delta` extension; tool output is delivered in one `tool.completed`.

---

## 2. Layering

```text
┌─────────────────────────────────────────────────────────────┐
│ web/  React + TypeScript + Vite                             │
│ EventSource → SeqTracker → rAF Buffer → messages/tools/trace │
└─────────────────────────┬───────────────────────────────────┘
                          │ HTTP + SSE
┌─────────────────────────▼───────────────────────────────────┐
│ internal/httpapi                                            │
│ routing · SSE encoding · Last-Event-ID · CORS · static      │
└─────────────────────────┬───────────────────────────────────┘
┌─────────────────────────▼───────────────────────────────────┐
│ internal/runs                                               │
│ lifecycle · seq_id · event log · replay · cancel · eviction │
└─────────────────────────┬───────────────────────────────────┘
┌─────────────────────────▼───────────────────────────────────┐
│ internal/agentengine                                        │
│ event-driven ReAct loop · tool concurrency · terminal event │
└───────────────┬──────────────────────────────┬──────────────┘
                │                              │
┌───────────────▼──────────────┐  ┌────────────▼───────────────┐
│ internal/modelprovider       │  │ tools.Registry            │
│ normalized stream            │  │ bash / read_file / ...    │
└───────────────┬──────────────┘  └───────────────────────────┘
┌───────────────▼──────────────────────────────────────────────┐
│ internal/provider (OpenAI / Anthropic / OrcaRouter / ...)    │
└──────────────────────────────────────────────────────────────┘
```

### 2.1 Dependency rules

| Layer | Package | Input | Output | May depend on |
|-------|---------|-------|--------|---------------|
| Contract | `internal/agentevent` | — | event types + payloads | stdlib only |
| Provider normalization | `internal/modelprovider` | messages / tool defs | `ModelEvent` channel | `provider`, `schema` |
| Agent engine | `internal/agentengine` | `Request` + `Toolbox` | `AgentEvent` | `agentevent`, `modelprovider`, `schema` |
| Run store | `internal/runs` | `Runner` | event log with `seq_id` | `agentevent`, `agentengine` |
| Transport | `internal/httpapi` | `*runs.Manager` | HTTP/SSE | `runs`, `agentevent`, `schema` |

The dependency direction is strictly one-way:

```text
provider → modelprovider → agentengine → runs → httpapi
                    ↘ agentevent ↙
```

`httpapi` does not know about providers; `agentengine` does not know about SSE; `runs` does not know about HTTP.

### 2.2 Why the event contract is its own package

`AgentEvent` is consumed by the engine, the run store, the HTTP encoder, and the frontend type mirror. Keeping it in `internal/agentevent` lets the system:

- produce, sequence, validate, and encode the same event type;
- lock the JSON field contract (`seq_id`, `run_id`, `type`, …) with tests;
- prevent the transport layer and UI from inventing event names independently.

---

## 3. Run resource and lifecycle

### 3.1 The resource

```json
{
  "run_id": "run_7f3a91c2d4e6b805",
  "prompt": "Inspect the repository",
  "history": [
    {"role": "user", "content": "previous question"},
    {"role": "assistant", "content": "previous answer"}
  ],
  "model": "deepseek-flash",
  "status": "running",
  "created_at": "2026-12-14T06:35:18Z",
  "finished_at": null,
  "last_seq_id": 42,
  "event_count": 42,
  "cancel_requested": false
}
```

| Field | Meaning |
|-------|---------|
| `run_id` | random ID (`run_` + 9 random bytes) |
| `prompt` | this run's user input |
| `history` | client-supplied plain-text context; no server session |
| `model` | display model; must match the server configuration |
| `status` | `running` / `completed` / `failed` / `cancelled` |
| `last_seq_id` | largest assigned event sequence |
| `event_count` | number of log entries (equal to `last_seq_id`) |

### 3.2 State machine

```mermaid
stateDiagram-v2
    [*] --> running: POST /runs
    running --> completed: run.completed
    running --> failed: run.failed
    running --> cancelled: run.cancelled
    completed --> [*]
    failed --> [*]
    cancelled --> [*]
```

- The initial state is `running`; there is no `queued` state.
- The terminal state is decided by events, not by the HTTP response.
- `Run.Emit` rejects events after a terminal event; `Stream` closes after forwarding it.

### 3.3 Subscriber lifecycle

A run can have many independent subscribers. Subscriber state is independent of run state:

```text
idle → connecting → open ⇄ reconnecting → closed
                         ↘ error
```

- A subscriber may attach at any time; historical events are replayed first.
- Disconnecting a subscriber does **not** cancel the run.
- Subscribing after a terminal event replays the log and closes immediately.

---

## 4. HTTP protocol

### 4.1 Create: `POST /runs`

```http
POST /runs
Authorization: Bearer <token>
Content-Type: application/json

{"prompt":"Inspect the repository","history":[{"role":"user","content":"..."}]}
```

```http
HTTP/1.1 202 Accepted
Content-Type: application/json

{
  "run_id": "run_7f3a91c2d4e6b805",
  "status": "running",
  "events_url": "/runs/run_7f3a91c2d4e6b805/events",
  "cancel_url": "/runs/run_7f3a91c2d4e6b805/cancel",
  "created_at": "2026-12-14T06:35:18.047513Z"
}
```

Semantics:

- The handler returns immediately; the agent runs asynchronously.
- Requests must use `Content-Type: application/json`; non-JSON returns 415 (shared guard with the cancel endpoint, blocking cross-site form POSTs).
- `/runs` and `/api` require an API token: `Authorization: Bearer <token>`, or `?token=` for `EventSource` clients that cannot set headers.
- The request context is detached with `context.WithoutCancel`; an HTTP handler returning must not kill the run.
- Runs are cancelled by `POST /runs/{id}/cancel` or `Manager.Close` only.
- `history` accepts `user` / `assistant` text only; tool results do not cross runs.
- Limits: 4 MiB body, 200 history entries, 200,000 chars per message.
- A request `model` must match the server model, otherwise 400.

### 4.2 Subscribe: `GET /runs/{run_id}/events`

```http
GET /runs/{run_id}/events
Accept: text/event-stream
Last-Event-ID: 41
```

`?last_event_id=41` is also accepted. When both are present, the larger value wins.

Response headers:

```http
Content-Type: text/event-stream; charset=utf-8
Cache-Control: no-cache, no-transform
Connection: keep-alive
X-Accel-Buffering: no
```

Frame format:

```text
retry: 2000

id: 42
event: text.delta
data: {"seq_id":42,"run_id":"run_7f3...","type":"text.delta","turn":1,"timestamp":"2026-12-14T06:35:18.123Z","data":{"text":"你","kind":"content"}}

```

| SSE field | Value |
|-----------|-------|
| `id` | `seq_id`, starting at 1 |
| `event` | `AgentEvent.type` |
| `data` | full event envelope JSON (single line) |
| `retry` | 2000 ms hint for native EventSource reconnects |
| `: ping` | comment frame every 15 s |

Semantics:

- Replay only events with `seq_id > lastEventID`.
- After replay, keep the connection open for live events.
- Send the terminal event, flush, then close.
- Events are appended to the log before broadcast, so slow subscribers cannot block the agent.

### 4.3 Cancel: `POST /runs/{run_id}/cancel`

```http
POST /runs/{run_id}/cancel
Content-Type: application/json
```

- Running: `202 Accepted`, snapshot with `cancel_requested=true`.
- Finished: `200 OK`, idempotent snapshot.
- Missing: `404`.
- Non-JSON Content-Type: `415`. Both write endpoints (`/runs` and `/cancel`) require JSON, blocking cross-site simple form POSTs.
- `/runs` and `/api` require the API token.

Cancellation is asynchronous: the endpoint signals context cancellation; the final `run.cancelled` arrives on the SSE stream.

### 4.4 Auxiliary endpoints

| Method | Path | Purpose |
|--------|------|---------|
| `GET` | `/runs?limit=20` | recent run snapshots (limit 1..100) |
| `GET` | `/runs/{run_id}` | single run snapshot |
| `GET` | `/healthz` | health check |
| `GET` | `/api/info` | model, workdir, provider, event types, endpoints |
| `GET` | `/` | optional SPA static assets (`--static`) |

The `provider` and `model` fields in `GET /api/info` show the startup configuration without calling the model. With only `KUNAVO_API_KEY` set, they are `kunavo` and `claude-haiku-4-5`.

### 4.5 Error model

```json
{"error":{"code":"run_not_found","message":"run 不存在或已被淘汰"}}
```

| HTTP | code | Condition |
|------|------|-----------|
| 400 | `invalid_json` | malformed JSON / >4 MiB |
| 400 | `empty_prompt` | empty prompt |
| 400 | `history_too_large` | >200 entries |
| 400 | `message_too_large` | >200,000 chars |
| 400 | `invalid_role` | role is not user/assistant |
| 400 | `model_mismatch` | request model differs from server |
| 400 | `invalid_last_event_id` | non-integer Last-Event-ID |
| 401 | `unauthorized` | missing or invalid API token on `/runs` or `/api` |
| 403 | `host_not_allowed` / `origin_not_allowed` | Host or Origin is not allowlisted |
| 404 | `run_not_found` | missing or evicted run |
| 415 | `invalid_content_type` | `/runs` or `/cancel` without JSON |
| 500 | `create_failed` / `cancel_failed` | internal error |
| 503 | `service_closed` | manager closed |

### 4.6 CORS and local security

- Binds to `127.0.0.1` by default.
- Default origins: `localhost:5173`, `127.0.0.1:5173`, `localhost:4173`, `127.0.0.1:4173`.
- Additional origins via `CORS_ORIGINS`.
- Every request checks `Host`. Loopback names are accepted by default; extra names come from `HARNESS9_ALLOWED_HOSTS` or a non-loopback listen host.
- A request with `Origin` must be same-origin with the current Host or present in the CORS allowlist. Disallowed origins return 403 on every method, including GET and POST.
- Non-browser clients may omit `Origin`.
- Startup prints a console URL with `?token=`. The web UI stores the token in `sessionStorage` and removes it from the address bar.

> The service can execute `bash` and write files. Do not expose it to untrusted networks.

---

## 5. AgentEvent protocol

### 5.1 Envelope

```json
{
  "seq_id": 42,
  "run_id": "run_7f3a91c2d4e6b805",
  "type": "text.delta",
  "turn": 1,
  "timestamp": "2026-12-14T06:35:18.123Z",
  "data": {"text": "你", "kind": "content"}
}
```

| Field | Type | Required | Meaning |
|-------|------|:--------:|---------|
| `seq_id` | uint64 | yes | per-run monotonic sequence assigned by `runs.Manager` |
| `run_id` | string | yes | owning run |
| `type` | string | yes | one of nine standard events |
| `turn` | int | no | turn number; 0 for `task.started` / terminal |
| `timestamp` | RFC3339 | yes | event creation time (UTC) |
| `data` | object | no | event-specific payload |

`seq_id` is **per run**, not global. Every new run restarts at `#1`.

### 5.2 Event catalog

| Event | When | Payload | Producer |
|-------|------|---------|----------|
| `task.started` | run begins | prompt, model, work_dir, tool_count | AgentEngine |
| `text.delta` | per token | text, kind=content\|thinking | AgentEngine |
| `tool.started` | tool begins | tool_call_id, name, arguments | AgentEngine |
| `tool.completed` | tool ends | tool_call_id, name, output, is_error, duration_ms | AgentEngine |
| `model.finished` | one LLM call ends | turn, has_tool_calls, tool_call_count, content_chars | AgentEngine |
| `model.usage` | usage available | turn, input/output/total tokens, context_window | AgentEngine |
| `run.completed` | normal convergence | turns, duration_ms, output | AgentEngine |
| `run.failed` | failure | code, message, turns, duration_ms | AgentEngine / Manager |
| `run.cancelled` | user cancel | reason, turns, duration_ms | AgentEngine / Manager |

### 5.3 text.delta and thinking

Thinking reuses `text.delta`:

```json
{"type":"text.delta","data":{"text":"The user asks","kind":"thinking"}}
```

- `kind=content`: answer body.
- `kind=thinking`: reasoning content, shown in a collapsible block.
- Thinking is not written back into assistant history.

### 5.4 Ordering and causality

1. `task.started` is always first.
2. `model.finished` precedes `tool.started` for that turn.
3. Every `tool.started` has exactly one `tool.completed`.
4. Concurrent tools may complete out of start order; `tool_call_id` correlates them.
5. The terminal event is always last.
6. `seq_id` provides a total order for dedup and resume.

### 5.5 Exactly one terminal event

Three layers:

1. **AgentEngine**: `finish` closure + `finished` flag covers success, failure, cancel, panic, and deferred exits.
2. **Manager**: if the runner exits without a terminal event, it emits `run.cancelled` or `run.failed` based on `ctx.Err()`.
3. **Run.Emit**: rejects all events after a terminal event.

### 5.6 seq semantics

- `seq_id` is assigned at append time, starting at 1, contiguous.
- `text.delta` consumes seq too, so a long answer can end at `#406`.
- The timeline lists only key events; token deltas are rendered inline, hence jumps such as `#1 → #404`.
- The UI shows the **`#first → #latest` range**, not "starts at #406".
- Every new run restarts at `#1`.

### 5.7 Extension and versioning

- New event types must be defined in `internal/agentevent` and whitelisted.
- `Run.Emit` rejects unknown types.
- The client registers known types; unknown events are ignored safely.
- Payload changes are additive and optional.
- The terminal set stays closed: `run.completed` / `run.failed` / `run.cancelled`.

---

## 6. Server implementation

### 6.1 ModelProvider

```text
provider.LLMProvider (vendor stream)
        │
        ▼
modelprovider.Adapter
        ├── EventTextDelta
        ├── EventThinkingDelta
        ├── EventFinished (Message + Usage)
        └── EventError
        │
        ▼
agentengine (consumes ModelEvent only)
```

| `schema.StreamChunk` | `modelprovider.Event` |
|----------------------|-----------------------|
| `StreamChunkTextDelta` | `EventTextDelta` |
| `StreamChunkThinkingDelta` | `EventThinkingDelta` |
| `StreamChunkDone` | `EventFinished` |
| `StreamChunkError` | `EventError` |
| closed without Done/Error | `EventError("模型流在完成事件之前关闭")` |

The adapter drains the upstream channel after Done, closes cleanly on ctx cancellation, and returns `ErrNilProvider` when unbound. New providers only implement the port; the engine and HTTP layers do not change.

### 6.2 AgentEngine

```mermaid
sequenceDiagram
    participant C as Client
    participant H as httpapi
    participant R as runs.Run
    participant E as AgentEngine
    participant M as ModelProvider

    C->>H: POST /runs
    H->>R: Create(run)
    R-->>H: run_id
    H-->>C: 202 {run_id}
    C->>H: GET /runs/{id}/events
    H->>R: Stream(afterSeq)
    R-->>E: run.Emit(task.started)
    E->>M: Stream(messages, tools)
    loop tokens
        M-->>E: text_delta
        E-->>R: text.delta
    end
    M-->>E: finished(message, usage)
    E-->>R: model.finished + model.usage
    alt tool calls
        E-->>R: tool.started
        E->>E: execute concurrently
        E-->>R: tool.completed
        E->>E: inject observations, next turn
    else final answer
        E-->>R: run.completed
    end
```

Key behavior:

- `MaxTurns` defaults to 50; exceeding emits `run.failed(code=max_turns_exceeded)`.
- Tool concurrency defaults to 4; tool timeout defaults to 120s.
- Tool errors do not terminate the run; they are returned as `is_error=true` observations.
- Panic is recovered into `run.failed(code=panic)`.
- `model.usage` is emitted only when the provider supplies usage.

### 6.3 Runs: sequence, log, replay, eviction

`Run` holds the prompt, model, status, cancel func, a bounded event slice, `seq`, and a broadcast `notify` channel.

`Emit`:

1. lock;
2. reject if terminal/closed;
3. reject unknown type;
4. `seq++`, set `SeqID` / `RunID` / `Timestamp`;
5. append;
6. update terminal status if needed;
7. close `notify` if present. Subscribers create a shared channel on demand.

`Stream(ctx, afterSeq)` finds the first event with `SeqID > afterSeq`, captures a read-only slice of the append-only log under the lock, sends it after unlocking, returns if closed, otherwise waits for `notify` or ctx.

Retention: 100 runs by default, 100,000 events per run. Overflow emits `run.failed(code=event_buffer_overflow)` **and cancels the runner context** so no further model/tool work continues. Eviction removes the oldest terminal runs; open subscribers are unaffected, and old run IDs become 404.

### 6.4 httpapi

1. Check run exists.
2. Parse `Last-Event-ID` / `last_event_id`.
3. Require `http.Flusher`.
4. Write SSE headers + `retry: 2000`.
5. Stream events.
6. Marshal `id/event/data`, flush each frame.
7. `: ping` every 15s.
8. Close after terminal.

---

## 7. Client rendering protocol

### 7.1 EventSource lifecycle

The client registers one listener per event type. On a terminal event it closes the source manually, preventing the browser from treating the normal close as an error.

### 7.2 seq_id dedup

`SeqTracker` accepts only strictly increasing IDs. Replayed overlaps are dropped.

### 7.3 Automatic reconnect

```mermaid
stateDiagram-v2
    [*] --> connecting: start(runId)
    connecting --> open: onopen
    open --> reconnecting: onerror
    reconnecting --> open: success
    reconnecting --> reconnecting: backoff
    open --> closed: terminal event
    reconnecting --> error: >8 failures
    error --> connecting: manual retry
```

Backoff: 1s → 2s → 4s → 8s → 15s, with 0–250ms jitter. The next URL includes `?last_event_id=<lastSeq>`. After 8 failures the UI enters `error` and offers retry. After a terminal event, reconnection stops.

### 7.4 requestAnimationFrame batching

`RafDeltaBuffer` accumulates content and thinking separately, flushes at most once per frame, and flushes immediately at tool/model/terminal boundaries to preserve timeline order.

### 7.5 State assembly

`useAgentRun` maps events into messages, streaming content, tool cards, timeline, usage, `firstSeq`/`seq`, stream status, and errors. It also invalidates an in-flight `createRun` response on reset (cancelling the orphaned run), and bounds outgoing history to the server limits: the latest 200 messages, 45,000 chars per message, and a 300,000-char budget.

### 7.6 seq display

- No run: `seq #0`
- One event: `seq #1`
- Many events: `seq #1→#N`
- Run panel: `#first → #latest`
- Timeline explains that token deltas are not listed individually.

---

## 8. Failure and edge cases

| Scenario | Server behavior | Terminal event | Client |
|----------|-----------------|----------------|--------|
| Normal completion | no tool calls | `run.completed` | finalize message |
| Cancel at any stage | cancel ctx | `run.cancelled` | show cancelled |
| Cancel during tool | tool ctx cancelled | `run.cancelled` | tool card may show cancel error |
| Model error | stop | `run.failed(model_error)` | error banner |
| MaxTurns exceeded | stop | `run.failed(max_turns_exceeded)` | error banner |
| Engine panic | recover | `run.failed(panic)` | error banner |
| Event buffer overflow | synthesize failure + cancel runner | `run.failed(event_buffer_overflow)` | error banner |
| Client disconnect | run continues | none | reconnect and replay |
| Server restart | runs lost | connection closes | 404 / error |
| Duplicate replay | send `seq > after` | normal | dedup drops |
| Concurrent tools finish out of order | completion order | normal | correlate by tool_call_id |
| Invalid Last-Event-ID | 400 | none | protocol error |
| Evicted run | 404 | none | error after retries |
| Slow client | log first, then broadcast | normal | delayed but no loss |

---

## 9. Security

1. Loopback bind by default.
2. Host allowlist: loopback names by default, extra names via `HARNESS9_ALLOWED_HOSTS`.
3. CORS / Origin allowlist (Vite 5173/4173 by default). Disallowed origins are rejected on every method.
4. API token from `--token`, `HARNESS9_API_TOKEN`, or a value generated at startup. `/runs` and `/api` require a Bearer token or `?token=`.
5. Both write endpoints (`/runs` and `/cancel`) require JSON Content-Type to block cross-site form POSTs.
6. Body/history/message limits.
7. Static hosting path-traversal checks.
8. File tools keep their workspace sandbox; `bash` follows harness9's YOLO model — do not expose the service.
9. Provider API keys are read from `.env` / environment and never logged. Startup logs print the current API token so the local console can be opened.

---

## 10. Observability and tests

- Desktop logs: `~/.harness9/desktop/logs/app.log`, `sse-server.log`, `sse-console.url`.
- `GET /runs/{id}` exposes status and sequence counters.
- `curl -N` and `Last-Event-ID` are useful for debugging.

Test layers: agentevent JSON contract, modelprovider mapping, agentengine sequences/cancel/failure, runs replay/eviction, httpapi SSE/CORS/errors, web dedup/rAF/reconnect, real-provider E2E.

```bash
go test ./...
(cd desktop && go test ./...)
(cd web && npm ci && npm test && npm run build)
```

---

Measure allocations for 1,000 events per operation. `BenchmarkEmitUnobserved` writes without a subscriber. `BenchmarkReplay` reads a closed log. The browser ignores late frames from replaced connections and clears pending retries before reconnecting manually.

```bash
go test ./internal/runs -bench 'Benchmark(EmitUnobserved|Replay)$' -benchmem
```

## 11. Deployment and desktop integration

Standalone:

```bash
(cd web && npm ci && npm run build)
go run ./cmd/harness9-server --mock --addr 127.0.0.1:8787 --static web/dist
```

macOS desktop app bundles:

```text
harness9.app/Contents/Resources/
├── harness9-server
└── web/
```

The sidebar“SSE 控制台”button and `SSE → 打开 SSE 控制台` menu start (or reuse) the child server on a random loopback port, wait for `/healthz`, then open the console in the Mac client with an optional external browser action. The URL is written to `sse-console.url`; logs go to `sse-server.log`; the child is terminated on app exit.

Flags: `--sse-console`, `--sse-mock`, `--sse-workdir`. Without `--sse-mock`, the server loads `<workdir>/.env` (`OPENAI_BASE_URL`, `OPENAI_API_KEY`, `LLM_MODEL`, …).

---

## 12. Appendix

### 12.1 Example event trace

```text
#1  task.started
#2  text.delta (thinking)
#27 text.delta (content)
#28 model.finished          has_tool_calls=true
#29 model.usage             1379 / 54
#30 tool.started            bash {"command":"pwd"}
#31 tool.completed          /Users/a/Desktop/harness/harness9
#32 text.delta (content)
#35 model.finished          has_tool_calls=false
#36 model.usage             1412 / 20
#37 run.completed           2 turns
```

### 12.2 curl examples

```bash
# Replace TOKEN with the API token printed at server startup.
curl -sS -X POST http://127.0.0.1:8787/runs \
  -H "Authorization: Bearer $TOKEN" \
  -H 'Content-Type: application/json' \
  -d '{"prompt":"run pwd and reply with the path only"}'

curl -N http://127.0.0.1:8787/runs/<run_id>/events \
  -H "Authorization: Bearer $TOKEN" \
  -H 'Last-Event-ID: 10'

curl -X POST http://127.0.0.1:8787/runs/<run_id>/cancel \
  -H "Authorization: Bearer $TOKEN" \
  -H 'Content-Type: application/json'
```

### 12.3 Code map

| Concern | File |
|---------|------|
| Event types/payloads | `internal/agentevent/event.go` |
| Provider normalization | `internal/modelprovider/provider.go`, `adapter.go` |
| Agent loop | `internal/agentengine/engine.go`, `prompt.go` |
| Run log/replay | `internal/runs/run.go`, `manager.go` |
| HTTP/SSE | `internal/httpapi/server.go`, `sse.go` |
| Server entry | `cmd/harness9-server/main.go` |
| Web SSE/dedup/rAF | `web/src/lib/sse.ts`, `dedup.ts`, `rafBuffer.ts` |
| Web state machine | `web/src/hooks/useAgentRun.ts` |
| Desktop entry | `desktop/sse_console.go`, `desktop/main.go` |
