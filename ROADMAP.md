# harness9 Public Roadmap

English | [简体中文](ROADMAP.zh-CN.md)

This roadmap outlines our technical and community milestones as **harness9** evolves from a production-ready Go Agent Harness into a vendor-neutral, community-governed open-source project targeting **Apache Software Foundation (ASF) Incubator** readiness.

We welcome community feedback and contributions on every item below—see [CONTRIBUTING.md](CONTRIBUTING.md), [GOVERNANCE.md](GOVERNANCE.md), and our [open issues](https://github.com/ZhangShenao/harness9/issues).

---

## Milestone 1: Open-Source Foundation & Public Go SDK (Q4 2026 – Q1 2027)

- [x] Standard Go module path (`github.com/ZhangShenao/harness9/v2`) enabling direct `go get`
- [x] Minimal stable public Go SDK (`package harness9`) wrapping the event-driven `AgentEngine`, providers, and tools
- [x] Open-source governance suite (`CONTRIBUTING.md`, `CODE_OF_CONDUCT.md`, `SECURITY.md`, `GOVERNANCE.md`, `ADOPTERS.md`, issue/PR templates)
- [x] Automated DCO sign-off & ASF Category A/B dependency license compliance checks in CI
- [ ] Expand public SDK ergonomics: pluggable permission hooks, sandbox options, MCP integration helpers, and rich `examples/`
  - Done on `master`: `WithHooks` ([#178](https://github.com/ZhangShenao/harness9/pull/178)), `WithTelemetry` ([#180](https://github.com/ZhangShenao/harness9/pull/180)), and additional runnable programs under `examples/`
  - Still open: public SDK sandbox options and MCP integration helpers
- [x] Complete English API documentation & `pkg.go.dev` examples across all exported packages
  - Public `package harness9` GoDoc is English, with runnable `Example*` tests in `example_test.go`
  - Extension-package GoDoc for providers, tools, sandbox, and `providertest` was translated in [#177](https://github.com/ZhangShenao/harness9/pull/177), [#185](https://github.com/ZhangShenao/harness9/pull/185), [#193](https://github.com/ZhangShenao/harness9/pull/193), and [#196](https://github.com/ZhangShenao/harness9/pull/196) ([issue #146](https://github.com/ZhangShenao/harness9/issues/146))

## Milestone 2: Ecosystem & Multi-Platform Runtime (Q1 – Q2 2027)

- [x] **Providers**: Native Ollama (local models), Google Gemini, and AWS Bedrock adapters
  - Landed on `master` in [#176](https://github.com/ZhangShenao/harness9/pull/176), [#182](https://github.com/ZhangShenao/harness9/pull/182), and [#181](https://github.com/ZhangShenao/harness9/pull/181)
- [ ] **Sandbox**: Linux native sandbox backend (`bubblewrap` / `nsjail`) alongside macOS Seatbelt and Docker
  - Done on `master`: Linux `bubblewrap` backend ([#192](https://github.com/ZhangShenao/harness9/pull/192)), selected with `sandbox_backend: "bwrap"` or `SANDBOX_BACKEND=bwrap` in the desktop / `appservice` path
  - Still open: `nsjail` backend. The public SDK and `harness9-server` still run bash unsandboxed
- [ ] **MCP**: Streamable HTTP & SSE transport support (`internal/mcp`), resource/prompt primitives
  - Done on `master`: Streamable HTTP transport, including `text/event-stream` responses and `Last-Event-ID` resume ([#164](https://github.com/ZhangShenao/harness9/pull/164), [#169](https://github.com/ZhangShenao/harness9/pull/169))
  - Still open: a distinct legacy SSE transport type, and MCP resource / prompt primitives
- [ ] **Observability**: Align spans and metrics with the latest OpenTelemetry GenAI semantic conventions
  - Done on `master`: `gen_ai.operation.name` and `gen_ai.tool.name` on model and tool spans ([#195](https://github.com/ZhangShenao/harness9/pull/195))
  - Still open: provider attributes (`gen_ai.system` / `gen_ai.provider.name`), convention span names, and GenAI metric alignment
- [ ] **Eval Suite**: Grow the hermetic golden dataset from 29 to 60+ cases covering multi-turn recovery, MCP, and sandbox boundaries
  - Current `master` count is 48 golden cases: the original 29 plus AutoDev (3), error recovery (6), MCP (7), and public SDK hook (3) cases
  - Seatbelt sandbox cases remain in the original 29; Linux `bubblewrap` behavior is covered by unit tests, not yet by additional golden eval cases
- [ ] **Web Console**: Theme support, transcript export, and interactive tool-approval workflow in `web/`
  - Done on `master`: session transcript Markdown export ([#191](https://github.com/ZhangShenao/harness9/pull/191), multi-turn tool-call fix in [#197](https://github.com/ZhangShenao/harness9/pull/197))
  - Still open: theme support and an interactive tool-approval workflow in `web/`

## Milestone 3: Community Diversity & ASF Incubator Readiness (Q2 – Q4 2027)

- [ ] **Multi-organization maintainer base**: Grow to 3–5 active module maintainers from distinct organizations
- [ ] **Public Adopters**: Document 5+ production/research adopters in [ADOPTERS.md](ADOPTERS.md). Provider integrations and packaging stay in [ECOSYSTEM.md](ECOSYSTEM.md) and do not count toward this goal.
- [ ] **IP & Licensing**: Coordinate contributor consent for Apache-2.0 relicensing, full SPDX license headers, and `NOTICE` file generation
- [ ] **Brand / Trademark**: Complete Podling Name Search (PNS) clearance
- [ ] **Governance**: Establish open RFC (`HIP`) process and recurring public community syncs
  - Done on `master`: [GOVERNANCE.md](GOVERNANCE.md) documents roles, lazy consensus, voting, and the `[HIP]` workflow used by [issue #149](https://github.com/ZhangShenao/harness9/issues/149)
  - Still open: recurring public community syncs
- [ ] **ASF Incubator Proposal**: Recruit Champion + 3+ IPMC Mentors and submit formal proposal to `general@incubator.apache.org`
