# harness9 Public Roadmap

English | [简体中文](ROADMAP.zh-CN.md)

This roadmap outlines our technical and community milestones as **harness9** evolves from a production-ready Go Agent Harness into a vendor-neutral, community-governed open-source project targeting **Apache Software Foundation (ASF) Incubator** readiness.

We welcome community feedback and contributions on every item below—see [CONTRIBUTING.md](CONTRIBUTING.md) and our [open issues](https://github.com/ZhangShenao/harness9/issues).

---

## Milestone 1: Open-Source Foundation & Public Go SDK (Q4 2026 – Q1 2027)

- [x] Standard Go module path (`github.com/ZhangShenao/harness9/v2`) enabling direct `go get`
- [x] Minimal stable public Go SDK (`package harness9`) wrapping the event-driven `AgentEngine`, providers, and tools
- [x] Open-source governance suite (`CONTRIBUTING.md`, `CODE_OF_CONDUCT.md`, `SECURITY.md`, `ADOPTERS.md`, issue/PR templates)
- [x] Automated DCO sign-off & ASF Category A/B dependency license compliance checks in CI
- [ ] Expand public SDK ergonomics: pluggable permission hooks, sandbox options, MCP integration helpers, and rich `examples/`
- [ ] Complete English API documentation & `pkg.go.dev` examples across all exported packages

## Milestone 2: Ecosystem & Multi-Platform Runtime (Q1 – Q2 2027)

- [ ] **Providers**: Native Ollama (local models), Google Gemini, and AWS Bedrock adapters
- [ ] **Sandbox**: Linux native sandbox backend (`bubblewrap` / `nsjail`) alongside macOS Seatbelt and Docker
- [ ] **MCP**: Streamable HTTP & SSE transport support (`internal/mcp`), resource/prompt primitives
- [ ] **Observability**: Align spans and metrics with the latest OpenTelemetry GenAI semantic conventions
- [ ] **Eval Suite**: Grow the hermetic golden dataset from 29 to 60+ cases covering multi-turn recovery, MCP, and sandbox boundaries
- [ ] **Web Console**: Theme support, transcript export, and interactive tool-approval workflow in `web/`

## Milestone 3: Community Diversity & ASF Incubator Readiness (Q2 – Q4 2027)

- [ ] **Multi-organization maintainer base**: Grow to 3–5 active module maintainers from distinct organizations
- [ ] **Public Adopters**: Document 5+ production/research adopters in [ADOPTERS.md](ADOPTERS.md). Provider integrations and packaging stay in [ECOSYSTEM.md](ECOSYSTEM.md) and do not count toward this goal.
- [ ] **IP & Licensing**: Coordinate contributor consent for Apache-2.0 relicensing, full SPDX license headers, and `NOTICE` file generation
- [ ] **Brand / Trademark**: Complete Podling Name Search (PNS) clearance
- [ ] **Governance**: Establish open RFC (`HIP`) process and recurring public community syncs
- [ ] **ASF Incubator Proposal**: Recruit Champion + 3+ IPMC Mentors and submit formal proposal to `general@incubator.apache.org`
