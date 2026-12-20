# AGENTS.md — harness9

Go 1.25+ Agent Harness (`github.com/ZhangShenao/harness9/v2`).

## Verification
- `go test ./...` (includes AST/contract guardrails in `internal/repoguard/` and hermetic evals in `internal/evals/dataset/`)
- `go vet ./...` and `gofmt -l .`

## Irreducible Invariants
- Define interfaces on the consumer side; avoid circular imports.
- Tool failures return `ToolResult{IsError: true}` as Observations rather than aborting the ReAct loop.
- Anthropic Messages API requires strict user/assistant alternation and a single system prompt.
- New built-in tools must enforce `safePath()` and be registered in `cmd/harness9-server/main.go` and `internal/appservice/assembly.go`.
- Features affecting Agent behavior require hermetic evals in `internal/evals/dataset/` (`evals.SetupHermeticEnv(t)`).
