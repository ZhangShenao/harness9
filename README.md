<h1 align="center">
  <picture>
    <source media="(prefers-reduced-motion: reduce)" srcset="docs/assets/harness9-orbit.webp">
    <img src="docs/assets/harness9-orbit.gif" alt="harness9 — Build AI agents in Go" width="100%">
  </picture>
</h1>

<p align="center">
  <a href="LICENSE"><img alt="License: MIT" src="https://img.shields.io/badge/License-MIT-yellow.svg"></a>
  <a href="go.mod"><img alt="Go Version" src="https://img.shields.io/badge/Go-1.25.3-00ADD8?logo=go"></a>
  <a href="https://pkg.go.dev/github.com/ZhangShenao/harness9/v2"><img alt="Go Reference" src="https://pkg.go.dev/badge/github.com/ZhangShenao/harness9/v2.svg"></a>
  <a href="https://zhangshenao.github.io/harness9/"><img alt="Docs" src="https://img.shields.io/badge/docs-website-blue"></a>
  <a href="https://github.com/ZhangShenao/harness9/actions/workflows/ci.yml"><img alt="CI" src="https://github.com/ZhangShenao/harness9/actions/workflows/ci.yml/badge.svg?branch=master"></a>
</p>

English · [简体中文](README.zh-CN.md) · [Documentation](https://zhangshenao.github.io/harness9/) · [Examples](examples/README.md) · [Releases](https://github.com/ZhangShenao/harness9/releases)

**A tool-calling agent runtime for Go**

Give an agent a model, a prompt and the tools it may call. Get the answer with `Run` or follow text, tool calls and usage with `RunStream`. Cancel through Go’s `context` and set limits on turns, tool timeouts and parallel calls.

## Quick start

Three items at 12 each should cost 36. The cart returns 15. Watch harness9 reproduce the failure, change one line and rerun the test.

<picture>
  <source media="(prefers-reduced-motion: reduce)" srcset="docs/assets/fix-test.webp">
  <img src="docs/assets/fix-test.gif" alt="harness9 runs TestTotal, reads cart.go, replaces price + qty with price * qty and verifies that the test passes" width="100%">
</picture>

Try it with Go 1.25.3 or later and Bash. The [example](examples/fix-test/main.go) scripts the tool choices, so you need no API key. It edits real files and runs Go tests in a temporary directory that it removes on exit.

```bash
git clone https://github.com/ZhangShenao/harness9.git
cd harness9
go run ./examples/fix-test
```

## Choose an entry point

| Goal | Start here | Execution and state |
|---|---|---|
| Embed in Go | `go get github.com/ZhangShenao/harness9/v2` · [SDK guide](docs/core-features-en/quick_start.md) | You select tools and supply conversation history. |
| Connect a browser | `go run ./cmd/harness9-server --mock` · [Web console](web/README.md) | HTTP/SSE with in-memory replay and cancellation. |
| Work on a Mac | [Desktop app](docs/core-features-en/desktop-app.md) · [Releases](https://github.com/ZhangShenao/harness9/releases) | Persistent sessions, tool approvals and Plan/Diff review. |

<details>
<summary>Download and verify v2.2.0 binaries for Linux or macOS</summary>

[v2.2.0](https://github.com/ZhangShenao/harness9/releases/tag/v2.2.0) publishes `harness9-server` for Linux and macOS, and the macOS desktop app. `harness9_2.2.0_SHA256SUMS` covers every file in that release. Later releases are listed on [GitHub Releases](https://github.com/ZhangShenao/harness9/releases).

| File | Contents |
|---|---|
| `harness9-server_2.2.0_linux_amd64.tar.gz` | Server, Linux x86_64. The archive contains `harness9-server` and `README.md` at the top level. |
| `harness9-server_2.2.0_linux_arm64.tar.gz` | Server, Linux arm64. Same layout. |
| `harness9-server_2.2.0_darwin_amd64.tar.gz` | Server, macOS Intel. Same layout. |
| `harness9-server_2.2.0_darwin_arm64.tar.gz` | Server, macOS Apple Silicon. Same layout. |
| `harness9_2.2.0_darwin_arm64.zip` | Desktop app, Apple Silicon only, ad hoc signature. The zip contains `harness9.app`. |

```bash
# Linux x86_64 server. Swap the archive name for your OS and CPU.
curl -fsSL -O https://github.com/ZhangShenao/harness9/releases/download/v2.2.0/harness9-server_2.2.0_linux_amd64.tar.gz
curl -fsSL -O https://github.com/ZhangShenao/harness9/releases/download/v2.2.0/harness9_2.2.0_SHA256SUMS
grep linux_amd64 harness9_2.2.0_SHA256SUMS | sha256sum -c -
tar -xzf harness9-server_2.2.0_linux_amd64.tar.gz
./harness9-server -version   # harness9-server 2.2.0
./harness9-server --mock     # open the printed console URL with ?token=, no model API key
```

```bash
# macOS Apple Silicon desktop app
curl -fsSL -O https://github.com/ZhangShenao/harness9/releases/download/v2.2.0/harness9_2.2.0_darwin_arm64.zip
curl -fsSL -O https://github.com/ZhangShenao/harness9/releases/download/v2.2.0/harness9_2.2.0_SHA256SUMS
grep darwin_arm64.zip harness9_2.2.0_SHA256SUMS | shasum -a 256 -c -
unzip harness9_2.2.0_darwin_arm64.zip
open harness9.app
```

</details>

### Embed the Go SDK

In your Go module, install the package above. This example calls a real model with no tools enabled. Set `OPENAI_API_KEY` and `OPENAI_BASE_URL=https://api.openai.com/v1` in the process environment.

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

See [tool error recovery](examples/tool-failure/main.go), [custom tools and streaming](examples/quickstart/main.go), [cancellation](examples/cancellation/main.go) and [concurrent sessions](examples/concurrent-sessions/main.go).

## Execution model and security

The SDK and server share [agentengine](internal/agentengine/). The server registers file, shell and web tools at startup. The SDK enables them with `WithDefaultTools`. **Bash runs on the host** in both cases. Keep the server on loopback and use `WithTools` to expose only the functions your application needs. The configured model receives prompts and tool results.

The desktop workspace uses [appservice](internal/appservice/) and [engine](internal/engine/). Its default bash backend is Docker. Disabling the sandbox runs commands locally. See [sandbox options](docs/core-features-en/sandbox.md) and [security policy](SECURITY.md).

<details>
<summary>Watch the desktop workflow and inspect the architecture</summary>

![Desktop approval and change review](docs/assets/harness9-demo.gif)

![SDK, HTTP server and desktop runtimes](docs/assets/harness9-architecture.svg)

</details>

## SWE-bench Lite

harness9 + Kimi K3 is officially listed on the [SWE-bench Lite leaderboard](https://www.swebench.com/index.html) at **88.67%** (**266/300**, strict pass@1), tied for the highest score and the highest among open-source systems. Trajectories and logs are public. [Report](https://zhangshenao.github.io/harness9/blog/swebench-lite-887/) · [Methodology](docs/core-features-en/benchmark.md) · [Official artifacts](https://github.com/SWE-bench-submissions/lite_20260913_harness9_kimi-k3) · [Original artifacts](https://github.com/ZhangShenao/swebench-lite-20260913)

## Documentation and community

- [Documentation map](docs/README.md) · [SSE protocol](docs/core-features-en/sse-protocol.md) · [Technical blog](https://zhangshenao.github.io/harness9/blog/)
- [Ecosystem](ECOSYSTEM.md) · [Adopters](ADOPTERS.md) · [Roadmap](ROADMAP.md) · [Star History](star-history.svg)
- [Contributing](CONTRIBUTING.md) · [Governance](GOVERNANCE.md) · [Good first issues](https://github.com/ZhangShenao/harness9/labels/good%20first%20issue) · [Code of conduct](CODE_OF_CONDUCT.md) · [MIT](LICENSE)
