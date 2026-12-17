# harness9

[![License: MIT](https://img.shields.io/badge/License-MIT-yellow.svg)](LICENSE)
[![Go Version](https://img.shields.io/badge/Go-1.25.3-00ADD8?logo=go)](go.mod)
[![Go Reference](https://pkg.go.dev/badge/github.com/ZhangShenao/harness9/v2.svg)](https://pkg.go.dev/github.com/ZhangShenao/harness9/v2)
[![Docs](https://img.shields.io/badge/docs-website-blue)](https://zhangshenao.github.io/harness9/zh/)

**Local-First · 轻量级 · 功能完备 · 生产可用的通用 Agent 框架**

[English](README.md) | 简体中文

---

## 为什么选择 harness9？

大多数 Agent 框架要么过于臃肿（满屏抽象层、数百个依赖），要么过于简陋（仅能跑个 demo）。harness9 走中间路线：

| 原则 | 说明 |
|---|---|
| **Local-First** | 数据全部存储在本机（SQLite、tool_results、plans），工具在本地 Docker 容器内执行，无云端依赖，代码不离机 |
| **轻量级** | 最小化抽象层，代码直白易读，极少的直接依赖 |
| **功能完备** | 覆盖 Agent 运行所需的全部核心模块 |
| **生产可用** | 错误恢复、上下文管理、超时控制、并发工具执行等生产级特性 |

---

## 快速开始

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

自定义工具与流式事件（`RunStream`）完整示例见 [examples/quickstart/main.go](examples/quickstart/main.go)。

下面三个程序展示一次运行在基础调用之外的行为。它们都使用进程内的确定性 Provider，不需要 API Key：

```bash
go run ./examples/cancellation
go run ./examples/concurrent-sessions
go run ./examples/tool-failure
```

| 程序 | 行为 |
|---|---|
| [cancellation](examples/cancellation/main.go) | 取消传给 `Run` 的 context 会以 `context.Canceled` 和一个 `run.cancelled` 事件结束这次运行。context 在调用前就已取消时，模型不会被调用。工具执行过程中取消，会传给该工具。 |
| [concurrent-sessions](examples/concurrent-sessions/main.go) | 同一个 `Agent` 可以同时服务多个重叠的 session。每次 `Run` 保留自己的历史、run id 和 context。 |
| [tool-failure](examples/tool-failure/main.go) | 自定义工具返回的错误会变成 `is_error` 为真的 `tool.completed` 观察结果。这次运行继续，模型可以修正参数后再完成。 |

### 桌面客户端（macOS）

harness9 提供原生 macOS 桌面客户端（对标 Codex 的工作台：会话管理、流式对话、人类审批、Plan/Diff 审查、Seatbelt 原生沙箱）：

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

Agent 运行时同时以标准 HTTP/SSE 服务提供，任何 Web 客户端都可以在不依赖 Wails 绑定的情况下创建、订阅与取消任务：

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

## 核心特性

以下每项特性均链接到[官网](https://zhangshenao.github.io/harness9/zh/)上的完整技术方案。

- **[macOS 桌面客户端](https://zhangshenao.github.io/harness9/zh/docs/desktop-app)** —— Wails + React 工作台：会话管理、流式对话、审批弹窗、Plan/Diff 审查与 Seatbelt 原生沙箱。
- **[Web / SSE 控制台](https://zhangshenao.github.io/harness9/zh/docs/sse-protocol)** —— 标准 HTTP/SSE 协议驱动的 Web 客户端，支持断线续传与执行过程可视化。
- **[Context Engineering](https://zhangshenao.github.io/harness9/zh/docs/context-engineering)** —— SQLite 会话持久化，80% 阈值自动触发 LLM 摘要压缩。
- **[Long-Term Memory](https://zhangshenao.github.io/harness9/zh/docs/long-term-memory)** —— 跨会话记忆持久化到 SQLite + FTS5，MEMORY.md 物化视图实时注入 System Prompt。
- **[Agent Skills](https://zhangshenao.github.io/harness9/zh/docs/agent-skills)** —— Progressive Disclosure：领域知识按需加载，System Prompt 始终精简。
- **[Human-in-the-Loop 权限控制](https://zhangshenao.github.io/harness9/zh/docs/human-in-the-loop)** —— 规则引擎自动评估风险，只有真正需要人类判断的操作才会暂停审批。
- **[Planning 模块](https://zhangshenao.github.io/harness9/zh/docs/planning)** —— 规划是 Agent 原生能力：LLM 通过 `plan_write` 自主规划复杂任务，配合写时检查点、压缩免疫与停滞检测。
- **[文件系统能力](https://zhangshenao.github.io/harness9/zh/docs/file-system)** —— OffloadHook 把超大工具输出转存到磁盘，FilePlanWriter 把计划持久化为 markdown。
- **[Sub-Agent 子代理委派](https://zhangshenao.github.io/harness9/zh/docs/sub-agent)** —— 把边界清晰的子任务委派给受限工具集的独立子代理。
- **[Observability](https://zhangshenao.github.io/harness9/zh/docs/eval)** —— OpenTelemetry Span + Metrics 贯穿引擎、LLM 调用与工具执行，开箱支持接入 Langfuse/Grafana/Jaeger。
- **[Test & Eval](https://zhangshenao.github.io/harness9/zh/docs/eval)** —— 确定性 `ScriptedProvider` + 断言体系 + 29 用例黄金数据集，CI 质量门禁。
- **[Sandbox](https://zhangshenao.github.io/harness9/zh/docs/sandbox)** —— 默认在加固过的 Docker 容器内执行所有工具调用，Docker 不可用时自动降级为本地执行。
- **[AutoDev（`/autodev`）](https://zhangshenao.github.io/harness9/zh/docs/autodev)** —— 自举开发闭环：需求澄清 → Spec 确认 → 委派 dev sub-agent 编码、测试、创建 PR。
- **[MCP 工具集成](https://zhangshenao.github.io/harness9/zh/docs/mcp)** —— 通过 `.mcp.json` 接入任意 Model Context Protocol Server，工具透明注入注册表。
- **[网页搜索与抓取](https://zhangshenao.github.io/harness9/zh/docs/web-search)** —— `web_search`/`web_fetch` 工具内置 SSRF 防护，无需任何 API Key。
- **[前后端分离 SSE 协议](https://zhangshenao.github.io/harness9/zh/docs/sse-protocol)** —— 标准 `POST /runs` + `GET /runs/{id}/events` + `POST /runs/{id}/cancel`，ModelProvider 归一化，AgentEngine 事件驱动，按 seq 去重与断线续传。
- **标准 ReAct 循环** —— 每个 Turn 携带完整工具列表调用一次 LLM；并发工具执行 + 自愈能力（工具错误原样回传给 LLM，触发自动重试）。
- **双运行模式** —— 阻塞式 `Run` 与流式 `RunStream` 共享同一引擎实例，供桌面端与评测链路复用。

---

## 架构总览

```mermaid
flowchart LR
  Client[桌面端 / Web 控制台] --> Runtime[harness9-server / appservice]
  Runtime --> Engine[engine / agentengine]
  Engine --> Provider[Provider]
  Engine --> Tools[Tools / Sandbox / MCP]
  Engine --> Memory[Memory / LTM / Planning]
```

---

## 核心模块

| 模块 | 说明 |
|---|---|
| **Desktop** | macOS 桌面工作台：会话管理、流式对话、审批弹窗、Plan/Diff 审查、Seatbelt 沙箱；内置 SSE 控制台 |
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
| **Sandbox** | Docker 容器级隔离：进程沙箱、Agent 级独立容器、孤儿回收；默认开启 |
| **Observability** | OpenTelemetry 链路追踪：贯穿引擎、LLM 调用与工具执行；默认 noop |
| **Evals** | 自动化评估框架、黄金数据集、CI 质量门禁 |
| **MCP** | Model Context Protocol 客户端集成，工具透明注入 |
| **AutoDev** | 自举开发闭环（`/autodev` Skill + dev sub-agent） |
| **Env** | 零依赖 `.env` 加载器 |

---

## 对标框架

| 框架 | 来源 | 与 harness9 的差异 |
|---|---|---|
| DeepAgents | LangChain | Python，图编排（LangGraph StateGraph）；harness9 显式 ReAct 循环，无图引擎依赖，Go 原生 |
| OpenHarness | HKUDS | Python，asyncio 并发；harness9 goroutine 并发模型，Go 原生 |
| OpenCode | Anomaly | TypeScript，委托 Vercel AI SDK streamText，放弃循环控制权；harness9 自持显式循环 |
| OpenClaw | OpenClaw | TypeScript，多代理路由，委托 AI SDK；harness9 Go 原生单 Agent |
| HermesAgent | NousResearch | Python，ThreadPool 并发工具，三级上下文压缩；harness9 goroutine 并发，更轻量 |
| Claude Agent SDK | Anthropic | 官方 SDK，仅支持 Anthropic，黑盒循环；harness9 多 Provider，透明可控 |
| OpenAI Agent SDK | OpenAI | Python，Handoffs 多 Agent，依赖 OpenAI Compaction API；harness9 Go 原生，自持压缩 |

---

## Star History

[![Star History Chart](star-history.svg)](https://github.com/ZhangShenao/harness9/stargazers)

> GitHub 于 2026-06-30 起限制了 stargazers API 的访问权限（仅 owner/collaborator 可读），star-history.com 等第三方实时徽章因此普遍失效。上图由 [`.github/workflows/star-history.yml`](.github/workflows/star-history.yml) 每日用仓库自身 `GITHUB_TOKEN` 离线生成并提交为静态文件，不依赖任何第三方服务的实时可用性。

---

## SWE-bench Benchmark

harness9 在 [SWE-bench Lite](https://github.com/princeton-nlp/SWE-bench) 上评估 Agent 能力，完整方法论与运行步骤见[基准测试技术方案](https://zhangshenao.github.io/harness9/zh/docs/benchmark)。

---

## 文档

完整文档、架构解析与技术博客见[官网](https://zhangshenao.github.io/harness9/zh/)，包括驱动本仓库自身 Agent 的 [AGENTS.md](AGENTS.md) 项目规范。

---

## License

[MIT](LICENSE)
