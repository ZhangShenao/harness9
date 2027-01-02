<h1 align="center">harness9</h1>

<p align="center">
  <a href="LICENSE"><img alt="License: MIT" src="https://img.shields.io/badge/License-MIT-yellow.svg"></a>
  <a href="go.mod"><img alt="Go Version" src="https://img.shields.io/badge/Go-1.25.3-00ADD8?logo=go"></a>
  <a href="https://pkg.go.dev/github.com/ZhangShenao/harness9/v2"><img alt="Go Reference" src="https://pkg.go.dev/badge/github.com/ZhangShenao/harness9/v2.svg"></a>
  <a href="https://zhangshenao.github.io/harness9/zh/"><img alt="Docs" src="https://img.shields.io/badge/docs-website-blue"></a>
  <a href="https://github.com/ZhangShenao/harness9/actions/workflows/ci.yml"><img alt="CI" src="https://github.com/ZhangShenao/harness9/actions/workflows/ci.yml/badge.svg?branch=master"></a>
</p>

[English](README.md) · 简体中文 · [文档中心](https://zhangshenao.github.io/harness9/zh/) · [示例](examples/README.zh-CN.md) · [下载](https://github.com/ZhangShenao/harness9/releases)

**在 Mac 上运行编程 Agent，也可以把它嵌入 Go 服务。**

harness9 是一个用 Go 编写、MIT 许可、本地优先的开源 Agent Harness：它负责把模型的决策变成工具调用、文件修改和 shell 命令，并提供 MCP、可选沙箱后端和 OpenTelemetry。可以作为 macOS 编程 Agent 工作台使用，也可以通过 `go get github.com/ZhangShenao/harness9/v2` 嵌入 Go 服务，或运行 HTTP/SSE 服务。最新版本：[v2.5.0](https://github.com/ZhangShenao/harness9/releases/tag/v2.5.0)。

打开项目，先检查可用工具和沙箱，再发起任务。运行中可以审批或拒绝工具调用，完成后在同一个窗口审查 Git 差异、搜索历史会话和导出对话。欢迎页的「开发与评测」还可以运行 Go 测试、离线评估和 SWE-bench。

[Mac 安装与使用](docs/核心功能/desktop-app.md) · [下载各版本](https://github.com/ZhangShenao/harness9/releases) · [Go SDK 快速开始](docs/核心功能/quick_start.md)

<picture>
  <source media="(prefers-reduced-motion: reduce)" srcset="docs/assets/mac-workspace.png">
  <img src="docs/assets/mac-workspace.gif" alt="在 macOS 客户端打开项目，查看工具并填入任务" width="100%">
</picture>

## 在 Mac 上审查一次修复

单价 12，买 3 件，总价却是 15。桌面工作台先展示失败的测试，等你批准编辑后将加法改成乘法，再次测试得到 36。

<picture>
  <source media="(prefers-reduced-motion: reduce)" srcset="docs/assets/mac-review.png">
  <img src="docs/assets/mac-review.gif" alt="在工作台审批对 cart.go 的修改，查看复测结果和 Git 差异" width="100%">
</picture>

动图展示当前源码版桌面界面，使用脚本化模型和临时项目中的实际工具事件。已发布版本可能有差异。要在终端复现同一案例，使用 Go 1.25.3+ 和 Bash 运行 [SDK 示例](examples/fix-test/main.go)，无需密钥。

```bash
git clone https://github.com/ZhangShenao/harness9.git
cd harness9
go run ./examples/fix-test
```

## 选择运行方式

| 目标 | 从这里开始 | 执行与状态 |
|---|---|---|
| 在 Mac 上开发 | [桌面客户端](docs/核心功能/desktop-app.md) · [下载](https://github.com/ZhangShenao/harness9/releases) | 保存会话，审批工具调用，查看计划和文件差异。 |
| 嵌入 Go 服务 | `go get github.com/ZhangShenao/harness9/v2` · [SDK 指南](docs/核心功能/quick_start.md) | 调用方选择工具并传入会话历史。 |
| 接入浏览器 | `go run ./cmd/harness9-server --mock` · [Web 控制台](web/README.zh-CN.md) | 通过 HTTP/SSE 订阅、回放和取消任务，事件保存在内存中。 |

<details>
<summary>下载并校验 v2.5.0 的 Linux 或 macOS 预编译包</summary>

[v2.5.0](https://github.com/ZhangShenao/harness9/releases/tag/v2.5.0) 发布了 Linux / macOS 的 `harness9-server`，以及 macOS 桌面应用。该 Release 里的 `harness9_2.5.0_SHA256SUMS` 覆盖全部文件。之后的版本见 [GitHub Releases](https://github.com/ZhangShenao/harness9/releases)。

| 文件 | 内容 |
|---|---|
| `harness9-server_2.5.0_linux_amd64.tar.gz` | Server，Linux x86_64。压缩包顶层是 `harness9-server` 和 `README.md`。 |
| `harness9-server_2.5.0_linux_arm64.tar.gz` | Server，Linux arm64。布局相同。 |
| `harness9-server_2.5.0_darwin_amd64.tar.gz` | Server，macOS Intel。布局相同。 |
| `harness9-server_2.5.0_darwin_arm64.tar.gz` | Server，macOS Apple Silicon。布局相同。 |
| `harness9_2.5.0_darwin_arm64.zip` | 桌面应用，仅 Apple Silicon，ad hoc 签名。压缩包内是 `harness9.app`。 |

```bash
# Linux x86_64 的 server。其他平台换成对应文件名。
curl -fsSL -O https://github.com/ZhangShenao/harness9/releases/download/v2.5.0/harness9-server_2.5.0_linux_amd64.tar.gz
curl -fsSL -O https://github.com/ZhangShenao/harness9/releases/download/v2.5.0/harness9_2.5.0_SHA256SUMS
grep linux_amd64 harness9_2.5.0_SHA256SUMS | sha256sum -c -
tar -xzf harness9-server_2.5.0_linux_amd64.tar.gz
./harness9-server -version   # harness9-server 2.5.0
./harness9-server --mock     # 打开启动日志中带 ?token= 的控制台 URL，无需模型 API Key
```

```bash
# macOS Apple Silicon 桌面应用
curl -fsSL -O https://github.com/ZhangShenao/harness9/releases/download/v2.5.0/harness9_2.5.0_darwin_arm64.zip
curl -fsSL -O https://github.com/ZhangShenao/harness9/releases/download/v2.5.0/harness9_2.5.0_SHA256SUMS
grep darwin_arm64.zip harness9_2.5.0_SHA256SUMS | shasum -a 256 -c -
unzip harness9_2.5.0_darwin_arm64.zip
open harness9.app
```

</details>

### 嵌入 Go SDK

在自己的 Go 模块中执行上面的 `go get`。下例会调用真实模型，默认不开放工具。请先在进程环境中设置 `OPENAI_API_KEY` 和 `OPENAI_BASE_URL=https://api.openai.com/v1`。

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

接下来可以试试[工具报错后重试](examples/tool-failure/main.go)、[自定义工具与流式输出](examples/quickstart/main.go)、[取消任务](examples/cancellation/main.go)和[并发会话](examples/concurrent-sessions/main.go)。

## 执行模型与安全边界

SDK 和服务端共用 [agentengine](internal/agentengine/)。服务端启动时注册文件、命令行和网络工具，SDK 可通过 `WithDefaultTools` 开启这些工具。两者的 **bash 都在宿主机上执行**。建议服务端只监听回环地址，SDK 用 `WithTools` 按需注册工具。模型服务会收到提示词和工具执行结果。

桌面工作区使用 [appservice](internal/appservice/) 和 [engine](internal/engine/)。默认通过 Docker 执行 bash，关闭沙箱后命令在本地运行。详见[沙箱选项](docs/核心功能/sandbox.md)和[安全政策](SECURITY.zh-CN.md)。

## 常见问题

**harness9 是什么？**  
harness9 是一个用 Go 编写、MIT 许可、本地优先的开源 Agent Harness。

**它和编程 Agent 是什么关系？**  
编程 Agent 需要模型和运行时。harness9 是其中的运行时，负责把模型决策变成工具调用。你可以把它当作 macOS 编程 Agent 客户端，也可以把同一套运行时嵌入 Go 服务，或通过 `harness9-server` 调用。

**工具默认会进沙箱吗？**  
公开 Go SDK 和 `harness9-server` 的内置工具（包括 bash）默认在本地执行。只有 macOS 桌面应用在沙箱设置未指定时默认使用 Docker。Linux bubblewrap 是行为护栏，不是安全边界。

<details>
<summary>查看架构图</summary>


![SDK、HTTP 服务与桌面端的运行路径](docs/assets/harness9-architecture.svg)

</details>

## SWE-bench Lite

harness9 + Kimi K3 已登上 [SWE-bench Lite 官方榜单](https://www.swebench.com/index.html)，成绩为 **88.67%**（**266/300**，严格 pass@1），与榜首并列，也是开源系统中的最高分。轨迹与日志公开。[技术报告](https://zhangshenao.github.io/harness9/zh/blog/swebench-lite-887/) · [复现方法](docs/核心功能/benchmark.md) · [官方产物](https://github.com/SWE-bench-submissions/lite_20260913_harness9_kimi-k3) · [原始产物](https://github.com/ZhangShenao/swebench-lite-20260913)

## 文档与社区

- [文档地图](docs/README.zh-CN.md) · [SSE 协议](docs/核心功能/sse-protocol.md) · [技术博客](https://zhangshenao.github.io/harness9/zh/blog/)
- [生态](ECOSYSTEM.zh-CN.md) · [使用案例](ADOPTERS.zh-CN.md) · [路线图](ROADMAP.zh-CN.md) · [Star History](star-history.svg)
- [参与贡献](CONTRIBUTING.zh-CN.md) · [治理](GOVERNANCE.zh-CN.md) · [适合新贡献者的议题](https://github.com/ZhangShenao/harness9/labels/good%20first%20issue) · [行为准则](CODE_OF_CONDUCT.zh-CN.md) · [MIT](LICENSE)
