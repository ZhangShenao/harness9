# Public Go SDK Design & Stability Plan

To enable Go teams and services to adopt **harness9** via `go get github.com/ZhangShenao/harness9/v2`, the repository now exposes a minimal, stable root package (`package harness9`) while keeping fast-evolving implementation details encapsulated under `internal/`.

## Design Principles

1. **Zero `internal/` Leakage**: Callers only import `"github.com/ZhangShenao/harness9/v2"`. Types are cleanly aliased/wrapped from the canonical event-driven runtime (`internal/agentengine`, `internal/agentevent`, `internal/schema`).
2. **Minimal Interface Surface**:
   - `Provider`: Single-method blocking contract (`Generate`) for custom models or deterministic mocks; built-in constructors (`NewProviderFromEnv`, `NewOpenAIProvider`, `NewAnthropicProvider`) transparently preserve native token streaming.
   - `Tool` + `NewFuncTool`: Ergonomic custom tool registration alongside `DefaultTools(workDir)`.
   - `Agent`: Dual execution API — `Run` (blocking, returns aggregated `RunResult`) and `RunStream` (event-driven callback emitting standard `Event` envelopes).
3. **Gradual Stabilization**: Additional capabilities from `internal/` will graduate into the public SDK once their contracts stabilize through community RFCs (`HIP`s):
   - **Next (v2.1)**: Permission / Tool Hooks (`WithHooks`), Sandbox backend selection (`WithSandbox`), and OpenTelemetry observer wiring (`WithObserver`).
   - **Later (v2.2+)**: MCP server manager attachment (`WithMCPConfig`), Sub-Agent delegation (`WithSubAgents`), and Long-Term Memory stores (`WithMemoryStore`).

## Quick Example

See [examples/quickstart/main.go](../../examples/quickstart/main.go) for a complete runnable program.
