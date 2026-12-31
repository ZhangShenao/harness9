# Contributing to harness9

English | [简体中文](CONTRIBUTING.zh-CN.md)

Thank you for your interest in contributing to **harness9**! We welcome contributors from all backgrounds and organizations—whether you are fixing a bug, adding a new LLM provider, improving documentation, expanding the evaluation dataset, or proposing architectural changes.

<p align="center">
  <picture>
    <source media="(prefers-color-scheme: dark)" srcset="docs/assets/harness9-developer-flow-dark.png">
    <source media="(prefers-color-scheme: light)" srcset="docs/assets/harness9-developer-flow.png">
    <img alt="harness9 developer flow: install, configure, run, and extend" src="docs/assets/harness9-developer-flow.png" width="100%">
  </picture>
</p>

Start from the public Go SDK (`go get github.com/ZhangShenao/harness9/v2`), then read the [Quick Start](https://zhangshenao.github.io/harness9/docs/quick-start), [examples](examples/README.md), and [ecosystem notes](ECOSYSTEM.md). The public SDK has no session-persistence option and no tool-authorization option. Built-in tools, including bash, run locally.

## Table of Contents

- [Code of Conduct](#code-of-conduct)
- [Governance](#governance)
- [Development Setup](#development-setup)
- [Documentation Map](#documentation-map)
- [Finding Something to Work On](#finding-something-to-work-on)
- [Pull Request Workflow](#pull-request-workflow)
- [Developer Certificate of Origin (DCO)](#developer-certificate-of-origin-dco)
- [Coding Standards](#coding-standards)
- [Architectural Proposals (HIPs / RFCs)](#architectural-proposals-hips--rfcs)
- [Community & Recognition](#community--recognition)

## Code of Conduct

All contributors and community members are expected to uphold our [Code of Conduct](CODE_OF_CONDUCT.md).

## Governance

Project roles, meritocratic progression, lazy consensus, voting, and the `[HIP]` process are defined in [GOVERNANCE.md](GOVERNANCE.md).

## Development Setup

### Prerequisites

- **Go 1.25+** (`go.mod` specifies `go 1.25.3`)
- **Node.js 22+** (optional, for `web/`, `desktop/frontend/`, and `jscpd` duplication checks)
- **Docker** (optional, for Docker sandbox integration tests)

### Clone and Verify

```bash
git clone https://github.com/ZhangShenao/harness9.git
cd harness9

# Build all packages
go build ./...

# Run unit tests with race detector
go test -race ./...

# Run hermetic evaluation suite (no API key required)
HARNESS9_EVAL_HERMETIC=1 go test ./internal/evals/... ./internal/evals/dataset/... -v -count=1
```

## Documentation Map

Browse the [documentation map](docs/README.md). Edit both source languages and put shared artwork in `docs/assets/`. With Node.js 22, verify generated pages and links using the same commands as CI.

```bash
(cd website && npm ci && npm test && npm run build)
```


| Doc | Audience |
|---|---|
| [README.md](README.md) | Project introduction and install paths |
| [Quick Start](https://zhangshenao.github.io/harness9/docs/quick-start) | First SDK, desktop, or server run |
| [examples/README.md](examples/README.md) | Runnable SDK programs |
| [AGENTS.md](AGENTS.md) | Repository conventions for humans and coding agents |
| [ECOSYSTEM.md](ECOSYSTEM.md) | Provider integrations, packaging, and listings |
| [ADOPTERS.md](ADOPTERS.md) | Production, internal, or evaluation use |
| [SECURITY.md](SECURITY.md) | Vulnerability reporting and sandbox boundaries |
| [GOVERNANCE.md](GOVERNANCE.md) | Roles, decision-making, and HIP process |
| [ROADMAP.md](ROADMAP.md) | Public milestones |

When you change `docs/核心功能/`, also update the matching file in `docs/core-features-en/`. Website pages under `website/docs/` are generated from those sources.

## Finding Something to Work On

- Look for issues labeled **`good first issue`** or **`help wanted`** on [GitHub Issues](https://github.com/ZhangShenao/harness9/issues).
- High-leverage contribution areas:
  - **Public Go SDK** (`harness.go` and `examples/`)
  - **LLM Providers** (`internal/provider/`)
  - **Built-in Tools** (`internal/tools/`)
  - **Sandbox Backends** (`internal/sandbox/`)
  - **MCP Transports & Adapters** (`internal/mcp/`)
  - **Hermetic Eval Dataset Cases** (`internal/evals/dataset/`)
  - **Web Console & Documentation** (`web/`, `docs/`)

Before starting a large change, please comment on the relevant issue (or open a new one) to align on design and avoid duplicated effort.

## Pull Request Workflow

1. Fork the repository and create a descriptive feature branch from `master`:
   ```bash
   git checkout -b feat/my-feature
   ```
2. Keep pull requests focused and small enough for thorough review.
3. Add or update unit tests for every behavioral change. All tests must pass deterministically without real LLM API keys unless explicitly marked as live tests.
4. Run formatting and checks locally before pushing:
   ```bash
   gofmt -w .
   go vet ./...
   go test -race ./...
   ```
5. Sign off your commits with DCO (`git commit -s`).
6. Open a pull request against `master` using the PR template and write a clear summary in English.

## Developer Certificate of Origin (DCO)

Every commit must include a `Signed-off-by` line certifying that you have the right to submit the contribution under the project's license:

```bash
git commit -s -m "feat(provider): add Ollama local provider"
```

If you forgot to sign off your last commit:

```bash
git commit --amend --no-edit -s
```

By signing off, you agree to the [Developer Certificate of Origin v1.1](https://developercertificate.org/).

## Coding Standards

- **Simplicity first**: Avoid unnecessary abstraction layers; keep direct dependencies minimal.
- **Formatting**: All Go files must pass `gofmt` and `goimports`.
- **Error handling**: Explicitly check every returned `error`; wrap errors with `fmt.Errorf("context: %w", err)`. Never ignore errors with `_`.
- **Concurrency**: Propagate `context.Context` everywhere; ensure every goroutine has a clear shutdown path; pass `go test -race ./...`.
- **Logging**: Use `internal/logfmt` helpers rather than bare `log.Printf` / `log.Println`.
- **Testing**: Prefer Go's standard `testing` package and table-driven tests (no third-party assertion frameworks).
- **Licensing**: Only introduce third-party dependencies with ASF Category A compatible licenses (Apache-2.0, MIT, BSD-2-Clause, BSD-3-Clause, ISC).

## Architectural Proposals (HIPs / RFCs)

For major changes—such as new public SDK interfaces, protocol extensions, or breaking configuration changes—please open a GitHub Issue or Discussion titled `[HIP] <short title>` describing:

1. **Motivation & Problem Statement**
2. **Proposed Design & Public API**
3. **Alternatives Considered**
4. **Compatibility & Migration Impact**
5. **Security & Licensing Considerations**

Decisions follow the lazy-consensus, voting, and HIP rules in [GOVERNANCE.md](GOVERNANCE.md).

## Community & Recognition

All contributors are acknowledged in release notes and project history. Contributors who consistently deliver high-quality reviews, issues, and pull requests may be nominated as Reviewers or Committers / Module Maintainers as described in [GOVERNANCE.md](GOVERNANCE.md).
