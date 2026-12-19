# Public Go SDK Design & Stability Plan

To enable Go teams and services to adopt **harness9** via `go get github.com/ZhangShenao/harness9/v2`, the repository now exposes a minimal, stable root package (`package harness9`) while keeping fast-evolving implementation details encapsulated under `internal/`.

## Design Principles

1. **Zero `internal/` Leakage**: Callers only import `"github.com/ZhangShenao/harness9/v2"`. Types are cleanly aliased/wrapped from the canonical event-driven runtime (`internal/agentengine`, `internal/agentevent`, `internal/schema`).
2. **Minimal Interface Surface**:
   - `Provider`: Single-method blocking contract (`Generate`) for custom models or deterministic mocks; built-in constructors (`NewProviderFromEnv`, `NewOpenAIProvider`, `NewAnthropicProvider`) transparently preserve native token streaming.
   - `Tool` + `NewFuncTool`: Ergonomic custom tool registration alongside `DefaultTools(workDir)`.
   - `Agent`: Dual execution API — `Run` (blocking, returns aggregated `RunResult`) and `RunStream` (event-driven callback emitting standard `Event` envelopes).
3. **Gradual Stabilization**: Additional capabilities from `internal/` will graduate into the public SDK once their contracts stabilize through community RFCs (`HIP`s):
   - **Still planned after v2.1.4**: Permission / Tool Hooks (`WithHooks`), Sandbox backend selection (`WithSandbox`), and OpenTelemetry observer wiring (`WithObserver`). The current public SDK has no session-persistence option and no tool-authorization option; callers pass earlier messages via `history`.
   - **Later**: MCP server manager attachment (`WithMCPConfig`), Sub-Agent delegation (`WithSubAgents`), and Long-Term Memory stores (`WithMemoryStore`).

## Quick Example

See [examples/quickstart/main.go](../../examples/quickstart/main.go) for a complete runnable program.

Behavior past that basic call is covered by three deterministic programs (no API key):

- [examples/cancellation](../../examples/cancellation/main.go) — cancelling the `Run` context ends the run with `context.Canceled` and one `run.cancelled` event, before the model is called or while a tool is still executing.
- [examples/concurrent-sessions](../../examples/concurrent-sessions/main.go) — one `Agent` serves overlapping `Run` calls; each call keeps its own history, run id, and context.
- [examples/tool-failure](../../examples/tool-failure/main.go) — a custom tool error is a `tool.completed` observation (`is_error`), and the run stays open so the model can retry.
