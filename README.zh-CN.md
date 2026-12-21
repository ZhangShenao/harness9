<p align="center">
  <picture>
    <source media="(prefers-color-scheme: dark)" srcset="docs/assets/harness9-banner-dark.png">
    <source media="(prefers-color-scheme: light)" srcset="docs/assets/harness9-banner.png">
    <img alt="harness9 — 把一套本地优先的 Agent 运行时嵌进 Go 服务" src="docs/assets/harness9-banner.png" width="100%">
  </picture>
</p>

<h1 align="center">harness9</h1>

<p align="center">
  <a href="LICENSE"><img alt="License: MIT" src="https://img.shields.io/badge/License-MIT-yellow.svg"></a>
  <a href="go.mod"><img alt="Go Version" src="https://img.shields.io/badge/Go-1.25.3-00ADD8?logo=go"></a>
  <a href="https://pkg.go.dev/github.com/ZhangShenao/harness9/v2"><img alt="Go Reference" src="https://pkg.go.dev/badge/github.com/ZhangShenao/harness9/v2.svg"></a>
  <a href="https://zhangshenao.github.io/harness9/zh/"><img alt="Docs" src="https://img.shields.io/badge/docs-website-blue"></a>
</p>

<p align="center">
  <strong>一个显式、可嵌入 Go 服务的 Agent 循环。</strong><br>
  公开 Go SDK：<code>go get github.com/ZhangShenao/harness9/v2</code>
</p>

<p align="center">
  <a href="README.md">English</a> | 简体中文
</p>

<p align="center">
  <img alt="harness9 桌面端演示：选择工作目录、流式工具调用、审批命令，并审查 Plan/Diff" src="docs/assets/harness9-demo.gif" width="100%">
</p>

harness9 把可调用工具的 Agent 循环嵌进你自己的 Go 服务，支持流式事件、`context` 取消、工具超时和并发工具执行。想要界面而不是 `import` 时，用 macOS 桌面端或 `harness9-server` HTTP/SSE 服务。

- **无需 API Key 试用：** `go run ./examples/tool-failure`（见[快速开始](#快速开始)）。
- **SWE-bench Lite 自评 88.7%**（266/300，kimi-k3，严格 pass@1，[详见](#swe-bench-benchmark)）。

| 入口 | 适合谁 | 怎么开始 |
|---|---|---|
| **Go SDK（`/v2`）** | 把 Agent 嵌进 Go 服务 | `go get github.com/ZhangShenao/harness9/v2` |
| **macOS 桌面端** | 本地工作台：会话、对话、审批、Plan/Diff | [v2.2.0 Apple Silicon 应用](https://github.com/ZhangShenao/harness9/releases/download/v2.2.0/harness9_2.2.0_darwin_arm64.zip) |
| **`harness9-server`** | 任意 Web 客户端，走 HTTP/SSE | [v2.2.0 Linux 与 macOS 二进制](https://github.com/ZhangShenao/harness9/releases/tag/v2.2.0) |

**目录：** [为什么选择 harness9？](#为什么选择-harness9) · [快速开始](#快速开始) · [参与贡献](#参与贡献) · [架构总览](#架构总览) · [核心特性](#核心特性) · [生态](#生态) · [执行模型与安全边界](#执行模型与安全边界) · [SWE-bench](#swe-bench-benchmark) · [文档](#文档)

---

## 为什么选择 harness9？

| | |
|---|---|
| **显式 Go 循环** | 工具调用循环是本仓库里的普通 Go 代码，不是由其他框架编译出来的图。你可以阅读、单步调试并扩展它。 |
| **可嵌入的公开 SDK** | `github.com/ZhangShenao/harness9/v2` 提供 `Agent`、`Run` / `RunStream`、通过 `NewFuncTool` 注册的自定义工具，以及带类型的事件流。 |
| **可控的运行** | `context` 取消、`WithToolTimeout`、`WithMaxTurns` 和 `WithMaxConcurrentTools`。自定义工具错误会作为 `tool.completed` 观察结果返回，模型可以据此修正调用。 |
| **三种运行方式** | Go SDK、`harness9-server` HTTP/SSE 服务，以及 macOS 桌面端。内置 OpenTelemetry 追踪与指标，MCP 服务器通过 `.mcp.json` 接入。SWE-bench Lite 自评 88.7%（[详见](#swe-bench-benchmark)）。 |

内置工具在哪里执行、公开 SDK 不包含哪些能力，见[执行模型与安全边界](#执行模型与安全边界)。

---

## 快速开始

### 无需 API Key 试用

克隆仓库后，运行其中一个进程内的确定性示例：

```bash
git clone https://github.com/ZhangShenao/harness9.git
cd harness9
go run ./examples/tool-failure
```

输出（录自 v2.2.0）：

```text
events: task.started model.finished model.usage tool.started tool.completed model.finished model.usage tool.started tool.completed text.delta model.finished model.usage run.completed
tool divide is_error=true output="Error executing divide: division by zero"
tool divide is_error=false output="5"
run.completed turns=3 output="10 / 2 = 5"
```

`divide` 工具在除数为 0 时失败。错误会作为 `is_error=true` 的 `tool.completed` 观察结果返回给模型，模型修正参数后重试，这次运行随后完成。

```bash
go run ./examples/concurrent-sessions
```

```text
billing session: billing: invoice 1042
billing events: task.started text.delta model.finished model.usage run.completed
support session: support: ticket 88
support events: task.started text.delta model.finished model.usage run.completed
distinct runs: true
concurrent: overlapped
```

同一个 `Agent` 同时服务两个重叠的 session，每次 `Run` 保留自己的历史和 run id。

| 程序 | 行为 | API Key |
|---|---|---|
| [tool-failure](examples/tool-failure/main.go) | 自定义工具错误会变成带 `is_error` 的 `tool.completed` 观察结果。这次运行继续，模型可以修正参数后再完成。 | 不需要 |
| [concurrent-sessions](examples/concurrent-sessions/main.go) | 同一个 `Agent` 可以同时服务多个重叠的 session。每次 `Run` 保留自己的历史、run id 和 context。 | 不需要 |
| [cancellation](examples/cancellation/main.go) | 取消传给 `Run` 的 context 会以 `context.Canceled` 和一个 `run.cancelled` 事件结束这次运行。context 在调用前就已取消时，模型不会被调用。工具执行过程中取消，会传给该工具。 | 不需要 |

<p align="center">
  <picture>
    <source media="(prefers-color-scheme: dark)" srcset="docs/assets/harness9-developer-flow-dark.png">
    <source media="(prefers-color-scheme: light)" srcset="docs/assets/harness9-developer-flow.png">
    <img alt="harness9 developer flow: install, configure, run, and extend" src="docs/assets/harness9-developer-flow.png" width="100%">
  </picture>
</p>

### Go SDK（直接嵌入你的 Go 服务）

```bash
go get github.com/ZhangShenao/harness9/v2
```

```go
package main

import (
	"context"
	"fmt"
	"log"

	"github.com/ZhangShenao/harness9/v2"
)

func main() {
	p, err := harness9.NewProviderFromEnv("gpt-4o")
	if err != nil {
		log.Fatal(err)
	}
	agent, err := harness9.New(p, harness9.WithWorkDir("."), harness9.WithDefaultTools("."))
	if err != nil {
		log.Fatal(err)
	}
	res, err := agent.Run(context.Background(), "Summarize go.mod in this repository.")
	if err != nil {
		log.Fatal(err)
	}
	fmt.Println(res.Output)
}
```

这个程序会调用真实模型，需要 Provider API Key。自定义工具与流式事件（`RunStream`）完整示例见 [examples/quickstart/main.go](examples/quickstart/main.go)。全部示例见 [examples 说明](examples/README.zh-CN.md)。

### 预编译二进制

[v2.2.0](https://github.com/ZhangShenao/harness9/releases/tag/v2.2.0) 发布了 Linux / macOS 的 `harness9-server`，以及 macOS 桌面应用。该 Release 里的 `harness9_2.2.0_SHA256SUMS` 覆盖全部文件。之后的版本见 [GitHub Releases](https://github.com/ZhangShenao/harness9/releases)。

| 文件 | 内容 |
|---|---|
| `harness9-server_2.2.0_linux_amd64.tar.gz` | Server，Linux x86_64。压缩包顶层是 `harness9-server` 和 `README.md`。 |
| `harness9-server_2.2.0_linux_arm64.tar.gz` | Server，Linux arm64。布局相同。 |
| `harness9-server_2.2.0_darwin_amd64.tar.gz` | Server，macOS Intel。布局相同。 |
| `harness9-server_2.2.0_darwin_arm64.tar.gz` | Server，macOS Apple Silicon。布局相同。 |
| `harness9_2.2.0_darwin_arm64.zip` | 桌面应用，仅 Apple Silicon，ad hoc 签名。压缩包内是 `harness9.app`。 |

```bash
# Linux x86_64 的 server。其他平台换成对应文件名。
curl -fsSL -O https://github.com/ZhangShenao/harness9/releases/download/v2.2.0/harness9-server_2.2.0_linux_amd64.tar.gz
curl -fsSL -O https://github.com/ZhangShenao/harness9/releases/download/v2.2.0/harness9_2.2.0_SHA256SUMS
grep linux_amd64 harness9_2.2.0_SHA256SUMS | sha256sum -c -
tar -xzf harness9-server_2.2.0_linux_amd64.tar.gz
./harness9-server -version   # harness9-server 2.2.0
./harness9-server --mock     # http://127.0.0.1:8787，无需 API Key
```

```bash
# macOS Apple Silicon 桌面应用
curl -fsSL -O https://github.com/ZhangShenao/harness9/releases/download/v2.2.0/harness9_2.2.0_darwin_arm64.zip
unzip harness9_2.2.0_darwin_arm64.zip
open harness9.app
```

v2.2.0 没有 Intel Mac 的桌面应用。Intel Mac 可用上面的 server 包，或按下一节从源码构建桌面端。

### 桌面客户端（macOS）

预编译的 Apple Silicon 应用见上一节。从源码构建原生客户端（会话管理、流式对话、人类审批、Plan/Diff 审查）。沙箱设置未指定时 bash 走 Docker；`SANDBOX_ENABLED=false` 时 bash 在本地执行；选中 Seatbelt 后端时走 `sandbox-exec`：

```bash
# 配置 API Key（也可放在项目目录的 .env）
export OPENAI_API_KEY="sk-..."

# 依赖：Go 1.25+、Node 18+、Xcode CLT、wails CLI
go install github.com/wailsapp/wails/v2/cmd/wails@latest

cd desktop && wails build
open build/bin/harness9.app
```

架构详解见 [Desktop App 技术方案](https://zhangshenao.github.io/harness9/zh/docs/desktop-app)。

### Web / SSE 控制台（前后端分离）

预编译的 `harness9-server` 见上一节。从源码启动时，同一套 HTTP/SSE 服务让任意 Web 客户端在不依赖 Wails 绑定的情况下创建、订阅与取消任务：

```bash
# 后端（127.0.0.1:8787）
go run ./cmd/harness9-server

# Web 客户端（Vite dev server 代理 /runs 与 /api）
cd web && npm install && npm run dev

# 没有 API Key？用确定性 Mock Provider 联调完整事件流
go run ./cmd/harness9-server --mock
```

核心协议：`POST /runs` → `GET /runs/{run_id}/events`（SSE）→ `POST /runs/{run_id}/cancel`。事件携带单调递增的 `seq_id`；客户端据此去重，用 `requestAnimationFrame` 合批 token 增量，断线后通过 `last_event_id` 精确续传。

macOS 桌面客户端已内置该控制台：使用侧栏「⚡ SSE 控制台」按钮或菜单「SSE」即可打开。

协议、事件表与分层设计见 [SSE 协议设计](https://zhangshenao.github.io/harness9/zh/docs/sse-protocol)。

> 完整安装选项、Anthropic/OpenRouter/OrcaRouter/Nodecode/Atlara/Kunavo 配置、AGENTS.md 设置和常见问题，见[快速启动指南](https://zhangshenao.github.io/harness9/zh/docs/quick-start)。

---

## 参与贡献

欢迎贡献。开发环境、PR 流程和 DCO 签名（`git commit -s`）见 [CONTRIBUTING.zh-CN.md](CONTRIBUTING.zh-CN.md)。开始前请先在对应 issue 下留言，避免重复工作。

适合新手的 issue：

| Issue | 领域 | 要做什么 |
|---|---|---|
| [#132 用公开 Go SDK 增加多轮交互 CLI 示例](https://github.com/ZhangShenao/harness9/issues/132) | SDK 示例 | 新增 `examples/chat/main.go`，包含多轮 `history`、`RunStream` 输出和优雅取消。英文原题：Add multi-turn interactive CLI example using the public Go SDK。 |
| [#138 增加只读的 git_status 与 git_diff 内置工具](https://github.com/ZhangShenao/harness9/issues/138) | 工具 | 两个只读 git 工具，带工作区范围限制、输出上限和表驱动测试。英文原题：Add read-only git_status and git_diff built-in tools。 |
| [#139 增加感知 .gitignore 的工作区目录树工具](https://github.com/ZhangShenao/harness9/issues/139) | 工具 | `list_tree` 工具，带深度与条目上限、`.gitignore` 过滤和路径穿越检查。英文原题：Add workspace directory tree tool with .gitignore awareness。 |
| [#142 用多轮工具错误恢复用例扩展 hermetic 黄金数据集](https://github.com/ZhangShenao/harness9/issues/142) | 评测 | 5 个以上确定性评测用例，覆盖工具错误恢复，无需 API Key。英文原题：Expand hermetic golden dataset with multi-turn tool error recovery cases。 |
| [#146 为导出的公开 SDK 与 Provider 辅助函数补齐英文 GoDoc](https://github.com/ZhangShenao/harness9/issues/146) | SDK 文档 | 打磨公开 API 的 GoDoc 注释和可运行的 `Example*` 测试。英文原题：Add English GoDoc comments across exported public SDK and provider helpers。 |

更多：[全部 good first issue](https://github.com/ZhangShenao/harness9/issues?q=is%3Aissue+is%3Aopen+label%3A%22good+first+issue%22) · [help wanted](https://github.com/ZhangShenao/harness9/labels/help%20wanted)

---

## 架构总览

<p align="center">
  <picture>
    <source media="(prefers-color-scheme: dark)" srcset="docs/assets/harness9-architecture-dark.png">
    <source media="(prefers-color-scheme: light)" srcset="docs/assets/harness9-architecture.png">
    <img alt="harness9 架构：公开 Go SDK、harness9-server 与 macOS 桌面端" src="docs/assets/harness9-architecture.png" width="100%">
  </picture>
</p>

公开 SDK 与 `harness9-server` 共用 `internal/agentengine`，内置工具在本地执行。macOS 桌面端走 `internal/appservice` 与 `internal/engine`。SVG 源文件与 PNG 导出都在 [`docs/assets/`](docs/assets/)。

```mermaid
flowchart LR
  SDK[公开 Go SDK] --> AgentEngine[internal/agentengine]
  Server[harness9-server] --> AgentEngine
  Desktop[macOS 桌面端] --> AppService[internal/appservice]
  AppService --> Engine[internal/engine]
  AgentEngine --> LocalTools[本地内置工具]
  Engine --> DesktopExec[Docker / 本地 / Seatbelt]
```

---

## 核心特性

以下每项特性均链接到[官网](https://zhangshenao.github.io/harness9/zh/)上的完整技术方案。

- **[macOS 桌面客户端](https://zhangshenao.github.io/harness9/zh/docs/desktop-app)** —— Wails + React 工作台：会话管理、流式对话、审批弹窗、Plan/Diff 审查。沙箱设置未指定时 bash 走 Docker；`SANDBOX_ENABLED=false` 时 bash 在本地执行；选中 Seatbelt 后端时走 `sandbox-exec`。
- **[Web / SSE 控制台](https://zhangshenao.github.io/harness9/zh/docs/sse-protocol)** —— 标准 HTTP/SSE 协议驱动的 Web 客户端，支持断线续传与执行过程可视化。
- **[Context Engineering](https://zhangshenao.github.io/harness9/zh/docs/context-engineering)** —— SQLite 会话持久化，80% 阈值自动触发 LLM 摘要压缩。
- **[Long-Term Memory](https://zhangshenao.github.io/harness9/zh/docs/long-term-memory)** —— 跨会话记忆持久化到 SQLite + FTS5，MEMORY.md 物化视图实时注入 System Prompt。
- **[Agent Skills](https://zhangshenao.github.io/harness9/zh/docs/agent-skills)** —— Progressive Disclosure：领域知识按需加载，System Prompt 始终精简。
- **[Human-in-the-Loop 权限控制](https://zhangshenao.github.io/harness9/zh/docs/human-in-the-loop)** —— 规则引擎自动评估风险，只有真正需要人类判断的操作才会暂停审批。
- **[Planning 模块](https://zhangshenao.github.io/harness9/zh/docs/planning)** —— 规划是 Agent 原生能力：LLM 通过 `plan_write` 自主规划复杂任务，配合写时检查点、压缩免疫与停滞检测。
- **[文件系统能力](https://zhangshenao.github.io/harness9/zh/docs/file-system)** —— OffloadHook 把超大工具输出转存到磁盘，FilePlanWriter 把计划持久化为 markdown。
- **[Sub-Agent 子代理委派](https://zhangshenao.github.io/harness9/zh/docs/sub-agent)** —— 把边界清晰的子任务委派给受限工具集的独立子代理。
- **[Observability](https://zhangshenao.github.io/harness9/zh/docs/eval)** —— OpenTelemetry Span + Metrics 贯穿引擎、LLM 调用与工具执行，开箱支持接入 Langfuse/Grafana/Jaeger。
- **[Test & Eval](https://zhangshenao.github.io/harness9/zh/docs/eval)** —— 确定性 `ScriptedProvider`、断言体系，以及作为 CI 质量门禁的黄金数据集。
- **[Sandbox](https://zhangshenao.github.io/harness9/zh/docs/sandbox)** —— 公开 SDK 没有沙箱选项：`WithDefaultTools` 让 bash 和文件工具在本地执行，除非你传入别的工具。`harness9-server` 注册的是同一套未加沙箱的工具。macOS 桌面端在沙箱设置未指定时把 bash 送进 Docker（`SANDBOX_ENABLED=false` 时 bash 在本地执行），选中 Seatbelt 后端时走 `sandbox-exec`。
- **[AutoDev（`/autodev`）](https://zhangshenao.github.io/harness9/zh/docs/autodev)** —— 自举开发闭环：需求澄清 → Spec 确认 → 委派 dev sub-agent 编码、测试、创建 PR。
- **[MCP 工具集成](https://zhangshenao.github.io/harness9/zh/docs/mcp)** —— 通过 `.mcp.json` 接入任意 Model Context Protocol Server，工具透明注入注册表。
- **[网页搜索与抓取](https://zhangshenao.github.io/harness9/zh/docs/web-search)** —— `web_search`/`web_fetch` 工具内置 SSRF 防护，无需任何 API Key。
- **[前后端分离 SSE 协议](https://zhangshenao.github.io/harness9/zh/docs/sse-protocol)** —— 标准 `POST /runs` + `GET /runs/{id}/events` + `POST /runs/{id}/cancel`，ModelProvider 归一化，AgentEngine 事件驱动，按 seq 去重与断线续传。
- **标准 ReAct 循环** —— 每个 Turn 携带完整工具列表调用一次 LLM；并发工具执行 + 自愈能力（工具错误原样回传给 LLM，触发自动重试）。
- **双运行模式** —— 阻塞式 `Run` 与流式 `RunStream` 共享同一引擎实例，供桌面端与评测链路复用。

---

## 核心模块

| 模块 | 说明 |
|---|---|
| **Desktop** | macOS 桌面工作台：会话管理、流式对话、审批弹窗、Plan/Diff 审查；内置 SSE 控制台。沙箱设置未指定时 bash 走 Docker；`SANDBOX_ENABLED=false` 时 bash 在本地执行；选中后走 Seatbelt。 |
| **Web / SSE** | React + TypeScript 控制台：EventSource 订阅、seq 去重、rAF 合批、断线续传、执行过程时间线 |
| **Engine** | 标准 ReAct 主循环，阻塞 + 流式双模式，事件流（Token 更新、压缩、工具结果、思维增量） |
| **Hooks** | 工具拦截器：HookRegistry（洋葱模型）+ OffloadHook + FilePlanWriter + DangerHook |
| **Permission** | Human-in-the-Loop：PermissionHook（JSON 规则）+ 五选项审批对话框 + 动态白名单 + 敏感路径硬保护 |
| **Sub-Agent** | 子代理委派：内置 general-purpose 子代理、文件式定义（`.harness9/agents/*.md`）、前台/后台 `task` 工具 |
| **Planning** | 原生规划能力：PlanStore（Session 级状态机）、`plan_write` 工具（防作弊校验）、写时检查点、压缩免疫、子代理隔离 |
| **Memory** | 会话持久化（SQLite WAL）、SummarizationCompactor（默认）+ TokenBudgetCompactor（回退） |
| **LTM** | 长期记忆存储（SQLite + FTS5）、MEMORY.md 物化视图、Extractor、Phase 3 接缝（Provider/Embedder/Consolidator） |
| **Context** | System Prompt 组装：基础 + AGENTS.md + Skills 索引 + planning/offload/sandbox/LTM 段落 |
| **Skills** | Skills 解析、索引、按需加载（`use_skill` 工具） |
| **Provider** | LLM 统一接口，OpenAI/Anthropic 适配器，实际 Token 用量提取 |
| **Schema** | 跨组件共享的核心数据类型（Message、ToolCall、Usage 等） |
| **Tools** | 工具注册表 + 内置工具（bash、read_file、write_file、edit_file、plan_write、memory_write/search、web_search/web_fetch） |
| **Sandbox** | 公开 SDK 与 `harness9-server` 的内置工具在本地执行。macOS 桌面端未指定时把 bash 送进 Docker（`SANDBOX_ENABLED=false` 时 bash 在本地），选中后走 Seatbelt。 |
| **Observability** | OpenTelemetry 链路追踪：贯穿引擎、LLM 调用与工具执行；默认 noop |
| **Evals** | 自动化评估框架、黄金数据集、CI 质量门禁 |
| **MCP** | Model Context Protocol 客户端集成，工具透明注入 |
| **AutoDev** | 自举开发闭环（`/autodev` Skill + dev sub-agent） |
| **Env** | 零依赖 `.env` 加载器 |

---

## 对标框架

| 框架 | 来源 | 与 harness9 的差异 |
|---|---|---|
| DeepAgents | LangChain | Python。`libs/deepagents/deepagents/graph.py` 里的 `create_deep_agent` 通过 LangChain `create_agent` 返回 LangGraph 的 `CompiledStateGraph`。harness9 的显式 Go ReAct 循环在本仓库里。 |
| OpenHarness | HKUDS | Python（GitHub 主语言）。harness9 是 Go，同一 Turn 内的工具调用用 goroutine 并发。 |
| OpenCode | Anomaly | Rust（GitHub 主语言）。编码 Agent 的 CLI 与桌面应用。harness9 是可嵌入的 Go SDK，ReAct 循环实现在本仓库。 |
| OpenClaw | OpenClaw | TypeScript（GitHub 主语言）。harness9 是可嵌入的 Go 运行时，带显式 ReAct 循环和可选子代理。 |
| HermesAgent | NousResearch | Python（GitHub 主语言）。harness9 是 Go；同一 Turn 的工具调用跑在 goroutine 上，上下文压缩实现在本仓库。 |
| Claude Agent SDK | Anthropic | Anthropic 面向 Claude 的官方 SDK。harness9 接入多家 Provider，循环源码在本仓库。 |
| OpenAI Agent SDK | OpenAI | Python，通过 Handoffs 做多 Agent。harness9 是 Go，上下文压缩由本仓库自己实现。 |

---

## Star History

[![Star History Chart](star-history.svg)](https://github.com/ZhangShenao/harness9/stargazers)

> GitHub 于 2026-06-30 起限制了 stargazers API 的访问权限（仅 owner/collaborator 可读），star-history.com 等第三方实时徽章因此普遍失效。上图由 [`.github/workflows/star-history.yml`](.github/workflows/star-history.yml) 每日用仓库自身 `GITHUB_TOKEN` 离线生成并提交为静态文件，不依赖任何第三方服务的实时可用性。

---

## 生态

<p align="center">
  <picture>
    <source media="(prefers-color-scheme: dark)" srcset="docs/assets/harness9-ecosystem-dark.png">
    <source media="(prefers-color-scheme: light)" srcset="docs/assets/harness9-ecosystem.png">
    <img alt="harness9 ecosystem: provider integrations, AUR packaging, self-evaluation, and listings" src="docs/assets/harness9-ecosystem.png" width="100%">
  </picture>
</p>

与 harness9 有关的已核实关系收集在 [ECOSYSTEM.zh-CN.md](ECOSYSTEM.zh-CN.md)。它们不是合作名单，也不是生产采用。

- **本仓库中的 Provider 适配器：** OpenAI、Anthropic、OpenRouter、[OrcaRouter](https://github.com/ZhangShenao/harness9/pull/115)、[Nodecode](https://github.com/ZhangShenao/harness9/pull/127)、[Atlara](https://github.com/ZhangShenao/harness9/pull/128) 和 [Kunavo](https://github.com/ZhangShenao/harness9/pull/130)。MCP 服务器（包括 [v2.2.0](https://github.com/ZhangShenao/harness9/releases/tag/v2.2.0) 新增的 Streamable HTTP 传输）通过 `.mcp.json` 接入。
- **打包：** AUR 上的 [harness9-bin](https://aur.archlinux.org/packages/harness9-bin) 打包 harness9 的 Linux CLI 二进制（[Discussion #154](https://github.com/ZhangShenao/harness9/discussions/154)）。
- **目录收录：** [Awesome Agentic Atlas](https://aaa.jeremyfhall.com/topic/harnesses-runtime-infra/target/mcp/)、[promacanthus/awesome-golang-ai](https://github.com/promacanthus/awesome-golang-ai) 和 [crazy54/awesome-agentic-atlas](https://github.com/crazy54/awesome-agentic-atlas)。
- **公开评测产物：** SWE-bench Lite 自评的预测、日志和轨迹在 [ZhangShenao/swebench-lite-20260913](https://github.com/ZhangShenao/swebench-lite-20260913)。

外部 SDK 嵌入和采用者的现状记录在 [ECOSYSTEM.zh-CN.md](ECOSYSTEM.zh-CN.md) 和 [ADOPTERS.zh-CN.md](ADOPTERS.zh-CN.md)。

---

## 执行模型与安全边界

- **公开 Go SDK：** 公开 SDK 没有沙箱选项。`WithDefaultTools` 会在本地进程执行内置工具（包括 bash），除非你传入自己的工具。
- **`harness9-server`：** 与公开 SDK 共用 `internal/agentengine`，注册同样的内置工具，没有沙箱环境，因此在本地执行。
- **macOS 桌面端：** 经过 `internal/appservice` 和 `internal/engine`。沙箱设置未指定时，bash 通过 Docker 执行；`SANDBOX_ENABLED=false` 时 bash 在本地执行；选中 Seatbelt 后端时使用 `sandbox-exec`。
- **公开 SDK 选项：** v2.2.0 的公开 SDK 没有会话持久化选项，也没有工具授权选项。更早的消息由调用方通过 `history` 传入。
- **本地数据：** 会话数据留在本机（SQLite、tool_results、plans）。代码留在本机，除非你启用的工具把它发出去。
- **不是安全边界：** 内置工具不构成安全边界。

见 [Sandbox](https://zhangshenao.github.io/harness9/zh/docs/sandbox) 和 [SECURITY.zh-CN.md](SECURITY.zh-CN.md)。

---

## SWE-bench Benchmark

自评 **88.7%**（266/300，kimi-k3，严格 pass@1，产物公开在 [ZhangShenao/swebench-lite-20260913](https://github.com/ZhangShenao/swebench-lite-20260913)，官方提交 [SWE-bench/experiments#483](https://github.com/SWE-bench/experiments/pull/483) 审核中）。

该轮跑完完整 [SWE-bench Lite](https://github.com/princeton-nlp/SWE-bench) 300 例，Wilson 95% 置信区间 [84.6%, 91.8%]，使用经 OpenRouter 调用的 `moonshotai/kimi-k3`、官方 `swebench` 4.1.0 评分器，并在 Docker 内屏蔽 GitHub 域名，避免 Agent 拉取上游答案。

这个分数属于「框架 + 模型」组合（harness9 + Kimi K3），是自评结果，不是官方榜单排名。提交仍在审核中，尚未合并。

- 技术报告：[全量 300 例 88.7%](https://zhangshenao.github.io/harness9/zh/blog/swebench-lite-887)（[English](https://zhangshenao.github.io/harness9/blog/swebench-lite-887)）
- 公开产物（预测、日志、轨迹）：[ZhangShenao/swebench-lite-20260913](https://github.com/ZhangShenao/swebench-lite-20260913)
- 用 `cmd/swebench` 复现：[基准测试技术方案](https://zhangshenao.github.io/harness9/zh/docs/benchmark)

---

## 文档

完整文档、架构解析与技术博客见[官网](https://zhangshenao.github.io/harness9/zh/)，包括驱动本仓库自身 Agent 的 [AGENTS.md](AGENTS.md) 项目规范。

| 文档 | 内容 |
|---|---|
| [快速启动](https://zhangshenao.github.io/harness9/zh/docs/quick-start) | SDK、桌面端、服务、Provider、常见问题 |
| [示例](examples/README.zh-CN.md) | 可运行的 SDK 程序 |
| [Sandbox](https://zhangshenao.github.io/harness9/zh/docs/sandbox) | 哪个入口会给 bash 加沙箱 |
| [执行模型与安全边界](#执行模型与安全边界) | 内置工具在哪里执行，以及公开 SDK 不包含哪些能力 |
| [贡献指南](CONTRIBUTING.zh-CN.md) | 环境、DCO、Pull Request |
| [生态](ECOSYSTEM.zh-CN.md) | Provider 集成、打包、目录收录 |
| [采用者](ADOPTERS.zh-CN.md) | 已记录的生产、内部或评估用途 |
| [安全](SECURITY.zh-CN.md) | 漏洞报告与沙箱边界 |
| [路线图](ROADMAP.zh-CN.md) | 公开里程碑 |

---

## License

[MIT](LICENSE)
