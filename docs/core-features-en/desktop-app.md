# macOS desktop

Open a project, approve tools and review the plan and Git diff in one window. The bundled SSE console has its own HTTP sessions. Offline guides work before a model is configured.

## First launch

1. Choose a Mac build from [Releases](https://github.com/ZhangShenao/harness9/releases) and verify its checksum. This guide covers the current source tree. Build from source for features missing in older releases.
2. Select **免密钥体验 SSE** on the welcome screen to try the scripted provider without a key. Return keeps the console alive. Stop the server before opening a workspace.
3. Choose permissions and a sandbox under **设置** on the welcome screen. [Configure a provider](quick_start.md) in the launch environment or the project’s `.env`. Open only trusted directories. The app reads project instructions, skills and MCP configuration and may start local services.
4. Check the sandbox indicator at the bottom left. A degraded backend may execute Bash on the host. Change the backend in Settings and restart to verify. See [Shell isolation](sandbox.md).
5. Ask the agent to locate the entry point and list the test commands. Check arguments before approving calls. Review the entire working tree under **变更**, including edits made before the task.

## Workspace controls

| Task | How |
|---|---|
| Resume work | ⌘N starts a session. ⌘K searches titles. Click to reopen, use the pencil to rename and × to request deletion. Sessions are shared across projects. Check the current directory before resuming. |
| Compose | Enter sends, Shift+Enter adds a line and Esc in the composer interrupts a run. Type `/` for skills, `/new` or `/compact`. |
| Inspect tools | **工具** lists active tools, skill contents, MCP connections and background agents. Late MCP connections can add tools on the next send. |
| Browse memory | **记忆** filters up to 100 shared entries by title or body, ordered by importance. Browsing leaves usage counts unchanged. |
| Set permissions | ⌘, opens Settings. Reopen the session or start another to apply permissions. Read-only exposes file reading, directory listing, Git status and diff, and skill reading. Project approval rules still apply to reads. Session records still persist. |
| Export | After the run, copy or save Markdown with user messages and answers. Review expanded skill content before sharing. |
| Change projects | Finish the task, stop the console and choose **切换项目** at the top left. |
| Resume a draft | Return to the same session in the same project to restore unsent text. Drafts stay in memory until you delete the session or quit the app. |
| Read offline | Open **离线指南** from the welcome screen or sidebar, switch languages, filter by title or filename and press Esc to return. |

---

## Development and evaluation

Open **开发与评测** from the welcome screen or sidebar. Select a trusted directory and an action. Choose **准备运行**, review the settings and confirm. Stop a running job from this panel, which retains the last 64 KiB of output. These user-initiated processes run independently of agent permissions and sandbox settings.

- **Go tests and checks** run `go test ./...` or `go vet ./...` on the host. Install Go first. Tests execute project code.
- **[Offline evaluation](eval.md)** runs `go test -count=1 ./internal/evals/dataset` from the harness9 source root without a model key.
- **[SWE-bench](benchmark.md)** requires Docker, Git, a trusted JSONL dataset and a configured provider. The runner loads the project’s `.env` and incurs model fees. Sampling applies per repository. Resume skips existing nonempty patches, appends results to `swebench-results` and updates the summary. Use a separate directory for a fresh run.
- **Export** reads `swebench-results/predictions.jsonl` under the selected folder and writes local artifacts to a new `swebench-export-*` folder. Check `EXPORT_MANIFEST.md` for missing files. Official scoring is a separate step.

## File Layout

```
desktop/                            # Nested Go module (Wails desktop app)
├── go.mod                          # module github.com/ZhangShenao/harness9/v2/desktop + replace ../
├── wails.json                      # Wails project config (product name/version/frontend build)
├── main.go                         # Entry: Wails runtime assembly + log redirection
├── app.go                          # Binding layer: appservice → frontend methods + event bridge
├── sse_console.go                  # Bundled SSE console: start/reuse the harness9-server child
├── build/
│   ├── appicon.png                 # App icon (1024x1024)
│   └── bin/harness9.app            # Build artifact (ad-hoc signed)
└── frontend/                       # React + TypeScript + Vite
    └── src/
        ├── types.ts                # Type contract mirroring the Go DTOs
        ├── store.ts                # zustand store + event assembly (mirrors desktop app handleEvent)
        ├── App.tsx                 # Layout skeleton and bootstrap flow
        └── components/
            ├── Sidebar.tsx         # Session list / new task / sandbox & model status
            ├── Chat.tsx            # Conversation: Markdown/Thinking/tool cards/token bar
            ├── Composer.tsx        # Input: slash completion (/skill + built-ins)
            ├── ApprovalModal.tsx   # Five-option approval dialog (queued approvals)
            ├── RightPanel.tsx      # Plan / Diff / Tools / Memory tabbed panel
            ├── SettingsDialog.tsx  # Settings (model/permission mode/sandbox backend)
            └── Welcome.tsx         # Working-directory picker
internal/appservice/                # Application service layer (core, see below)
```

---

## Architecture: the Codex-style Three Layers

Codex's product line (CLI / IDE extension / macOS app) shares one Rust core, with a JSON-RPC app-server protocol on top serving multiple clients. harness9 adopts the same layering: the Wails workspace remains in-process, while the SSE console added in 2026-12 uses an independent HTTP/SSE channel (see [SSE Protocol Design](sse-protocol.md)).

```
┌─ harness9.app (Wails v2) ─────────────────────────────┐
│  React frontend (WKWebView)                            │
│   ▲ agent:event pushes          ▼ bound methods        │
│  app.go thin binding layer (no business logic)         │
└──────────────┬────────────────────────────────────────┘
               │ in-process calls (desktop module replaces main module)
┌──────────────▼────────────────────────────────────────┐
│  internal/appservice — application service layer       │
│   sharedStack (cross-session) + SessionStack (per chat)│
│   event pump · approval bridge · sessions · diff       │
└──────┬───────────────────┬────────────────────────────┘
       │                   │
  engine / tools /      internal/sandbox
  hooks / memory        (Docker + Seatbelt backends)
  (reused as-is)
```

Key decisions:

- **`internal/appservice` is the single source of assembly truth.** The old terminal entry's assembly sequence (env → observability → skills → provider → sandbox → memory → ltm → tools → mcp → hooks → subagent → compactor → engine) is parameterized and extracted; the desktop app no longer duplicates entry wiring.
- **A nested Go module solves `internal/` visibility.** Go's internal rule is a lexical directory-tree check: `desktop/go.mod` references the main module via `replace github.com/ZhangShenao/harness9/v2 => ../`, and the importing directory sits inside the main module's tree, so `internal/` packages are importable. The nested module is also skipped automatically by the main module's `go build ./...`.
- **DTO first.** Every service-layer data structure crossing the boundary is JSON-serializable (`SessionInfoDTO`/`ApprovalData`/`HistoryItem`/`DiffResult`…). The 2026-12 frontend/backend split already shipped as a standalone HTTP/SSE service (see [SSE Protocol Design](sse-protocol.md)); a future JSON-RPC-over-stdio app-server can reuse the same DTOs.

### sharedStack vs SessionStack

| Stack | Lifetime | Contents |
|-------|----------|----------|
| sharedStack | Service (per workDir) | provider, OTEL, skills index, sandbox environment, memory.Manager, LTM Store/Precis, MCP Manager, common hooks (perm/danger/obs) |
| SessionStack | Session (rebuilt on open/create) | engine, HookRegistry, tool registry (incl. task tool), PlanStore, OffloadHook, CompactionOffloader, ProgressiveCompactor, SubAgent Runner |

Rebuilding the whole session stack is deliberate: OffloadHook / FilePlanWriter / CompactionOffloader all bind to a sessionID, so per-session rebuilds keep offload files and compaction records attributed correctly. The cost is a few struct initializations; heavyweight resources like the provider and sandbox containers stay shared.

---

## Wails Workspace Event Protocol (in-process)

`Service.SendMessage` starts `engine.RunStream` with single-flight semantics; a background goroutine pumps events to the listener (forwarded by the desktop app as Wails `EventsEmit("agent:event", evt)`):

| Event Type | Payload | Frontend rendering |
|------------|---------|--------------------|
| `action_delta` | string | streaming Markdown reply |
| `thinking_delta` | string | dark collapsible block (auto-expanded while streaming) |
| `tool_start` | `schema.ToolCall` | tool card (running state) |
| `tool_result` | `engine.ToolResultData` | card backfilled with output/duration/error state |
| `token_update` | `engine.TokenUpdateData` | bottom token gauge (green/yellow/red tiers) |
| `compaction` | `memory.CompactionRecord` | "context compacted" notice |
| `sub_agent` | `schema.SubAgentUpdate` | sub-agent progress card (aggregated per agent) |
| `approval_required` | **`ApprovalData`** (service DTO, not the raw engine struct) | queued into the approval dialog |
| `done` / `error` | nil / string | finalize: flush stream buffers, refresh Plan & Diff |

Two key concurrency decisions:

1. **Approvals never block the pump.** The engine's event channel is unbuffered; the appservice pump registers approval requests into `pendingApprovals` and keeps consuming, so concurrent tool approvals cannot deadlock and the UI simply queues dialogs.
2. **Exactly-once, non-blocking responses.** `RespondApproval(id, ...)` delivers the decision to the engine's `ResponseCh`; if the run was already cancelled (receiver gone), the response is dropped after a 30s timeout and the goroutine exits with the Service context.

Frontend assembly rules (`store.ts`): streaming deltas accumulate into buffers; tool boundaries (tool_start / done / error) flush them into timeline entries. Opening a historical session renders directly from the `HistoryItem` timeline (tool calls and results merged into one card).

> The table above is the desktop workspace's **internal event model**. The new decoupled protocol uses `task.started` / `text.delta` / `tool.started` / `tool.completed` / `model.finished` / `model.usage` / `run.completed` / `run.failed` / `run.cancelled` over HTTP/SSE; see [SSE Protocol Design](sse-protocol.md).

---

## Bundled SSE console

The sidebar, SSE menu and ⌘⇧S open the console in the client. **浏览器打开** launches a separate browser view of the same server with its own conversation. The server binds a random loopback port and must pass `/healthz`. Returning to the workspace preserves the page. When the server exits, its in-memory events are lost. After an unexpected exit, select **重新启动** to start a new session in the same mode.

**Execution boundary** — With a real provider, server Bash runs on the host without desktop approvals, read-only mode or desktop sandbox settings. Check the directory before sending. See `sse-server.log` in `~/.harness9/desktop/logs/` for diagnostics. Keep the token-bearing `sse-console.url` private.

```bash
open desktop/build/bin/harness9.app --args --sse-console --sse-mock --sse-workdir /path/to/repo
```

| Flag | Meaning |
|------|---------|
| `--sse-console` | open the console automatically on launch |
| `--sse-mock` | use the deterministic mock provider (no API key) |
| `--sse-workdir` | working directory for the SSE server (loads its `.env`) |

Without `--sse-mock`, the real provider configuration from `<workdir>/.env` is used.

---

## Human-in-the-Loop Approvals

The approval dialog uses four-option semantics:

| Option | Behavior |
|--------|----------|
| Allow once | `ApprovalResponse{Approved: true}` |
| Always allow | `Approved: true, Remember: true` + whitelist write |
| Deny | `Approved: false` (tool returns an IsError result to the LLM) |
| Deny with feedback | `Approved: false, Feedback: "…"` (feedback returned verbatim, triggering self-healing) |

"Always allow" persists a whitelist rule: bash builds a glob from the command's first word (e.g. `bash(*git*)`), other tools are allowed by tool name, written to `<workDir>/.harness9/settings.json`. `permission.NewFileHook` re-reads the file on every tool call, so rules take effect immediately.

The dialog header is colored by `RiskLevel` (high/medium from DangerHook, or the default ask from permission rules) and previews the arguments JSON. Multiple simultaneous approvals are queued and handled one at a time.

---

## Plan / Diff Review Loop

Benchmarked against Codex's review loop:

- **Plan panel**: the right-hand tab renders the `PlanStore` item states (pending ○ / in_progress ◐ / completed ● / cancelled ⊘) with a progress bar; refreshed automatically after `done`. The desktop app only displays; planning and execution are driven by the engine.
- **Diff panel**: `GetSessionDiff` runs `git status --porcelain` + `git diff HEAD` (--stat + patch) in the workDir; the frontend splits the patch per file into collapsible blocks with +/- line coloring and lists untracked files separately. Phase-1 semantics are "all uncommitted changes in the workDir" (no worktree task isolation yet; once phase 2 lands, diffs will be scoped precisely to the task branch).

---

## Seatbelt: the macOS Native Sandbox (new backend)

Following Codex's approach on macOS, a new `sandbox.SeatbeltEnvironment` (`internal/sandbox/seatbelt.go`) implements the existing `Environment` interface:

- Every `RunBash` spawns the child via `sandbox-exec -p <profile> bash -c <cmd>` with a **deny-by-default** profile: `(deny default)` + `(import "system.sb")` + full read + process exec/fork;
- The **workspace-write** tier adds writable roots (workDir / TMPDIR / ~/.harness9, all symlink-resolved — macOS /tmp and /var point into /private, and unresolved roots fail silently) plus network;
- The **read-only** tier denies writes and network, suited to read-only exploration;
- File tools (read_file/write_file) still use host IO + the `safePath` path sandbox, matching the Docker backend's bind-mount semantics.

Relationship to the Docker backend: Seatbelt has no container lifecycle (no Manager, no daemon dependency, instant start). An unset desktop sandbox setting follows the Docker path (`internal/appservice` treats `""` / `"docker"` as Docker, and `SANDBOX_ENABLED=false` runs bash locally). Select Seatbelt in the settings dialog when you want `sandbox-exec`. Docker offers stronger container-grade hard isolation. The positioning is a behavior guardrail, not an adversarial security boundary (same threat-model wording as NetworkBlockedHosts). The public Go SDK and `harness9-server` do not use these backends.

Three companion semantics keep the backend consistent: **sub-agent delegation inherits the parent environment** (under Seatbelt the child base tools explicitly share the parent environment, closing the escalation hole where the parent session is sandboxed but delegated work is not; the Docker backend still has the Runner create a separate container per child); **a dedicated system-prompt section** (`WithSeatbeltContext` uses its own copy that honestly states "real macOS, not root, workspace-writable only" — reusing the Docker copy of "root in Ubuntu, operations cannot affect the real system" would be false and dangerous); **behavior-level evals** (the two `sandbox_backend` cases drive a real sandbox-exec and assert both allow and deny sides, with the deny side proven by the side effect that the file must not land).

Desktop settings persist in `~/.harness9/desktop/settings.json` (model / permission mode / sandbox backend / recent workdirs). Effective timing: permission mode applies on the next opened session (read during session-stack rebuild); model and sandbox backend require an app restart. API keys still come from the workDir's `.env` and never enter the settings file.

---

## Session Management

| Capability | Implementation |
|------------|----------------|
| List | `memory.Manager.ListSessions` (updated_at DESC, with title/message count) |
| Create | Every launch and "＋ New Task" creates a new session |
| Resume | `OpenSession` rebuilds the session stack + returns the `HistoryItem` timeline |
| Title | `sessions` table gains a `title` column (PRAGMA probe + idempotent ALTER TABLE, lossless for old DBs); auto-derived from the first line of the first message (30 chars); rename via the pencil in the sidebar |
| Delete | `DeleteSession` cascades messages/plans/offload dirs/compaction records; running sessions cannot be deleted |

---

## Build & Run

```bash
# Prerequisites: Go 1.25.3+, Node.js 22, Xcode CLT, wails CLI
cd desktop
version="$(go list -m -f '{{.Version}}' github.com/wailsapp/wails/v2)"
go install "github.com/wailsapp/wails/v2/cmd/wails@${version}"
wails build
cd ..
(cd web && npm ci)
./scripts/package-sse-console.sh
open desktop/build/bin/harness9.app
```

Development mode (frontend hot reload): `cd desktop && wails dev`.

Runtime logs go to `~/.harness9/desktop/logs/app.log` (all stdlib log output redirected, since stderr is invisible in GUI processes).

---

## Testing

- `internal/appservice` unit tests: session lifecycle, event pump (including concurrent approvals: allow+whitelist persistence, deny+feedback round-trip), `historyToItems` merging, git diff collection, settings round-trip, permission mode conversion;
- `internal/sandbox/seatbelt_test.go`: real `sandbox-exec` smoke tests (workspace-write can write workDir / out-of-root writes denied / read-only denies writes and network / network tiers), auto-skipped off darwin;
- Existing engine tests and the eval golden dataset show zero regression.

---

## References

| Framework | Borrowed ideas |
|-----------|----------------|
| OpenAI Codex | app-server layering (core → service → multi-client), approval-policy/sandbox-policy separation, macOS Seatbelt sandbox, diff review loop, thread title/persistence/resume |
| Claude Code | four-option approval interaction (allow / always allow / deny / deny with feedback), tool-card information density |
| Wails v2 | single-language Go desktop shell, in-process bindings, WKWebView packaging |
