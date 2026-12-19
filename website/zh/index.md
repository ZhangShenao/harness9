---
layout: home

hero:
  name: "harness9"
  text: "把一套本地优先的 Agent 运行时嵌进 Go"
  tagline: 从公开 SDK 开始 — go get github.com/ZhangShenao/harness9/v2。桌面端和 HTTP/SSE 是另外两种入口。
  image:
    src: /assets/harness9-banner-dark.png
    alt: harness9
  actions:
    - theme: brand
      text: 快速开始 →
      link: /zh/docs/quick-start
    - theme: alt
      text: 查看文档
      link: /zh/docs/quick-start

features:
  - icon: 📦
    title: 公开 Go SDK
    details: 导入 github.com/ZhangShenao/harness9/v2。内置工具（包括 bash）在本地执行。v2.1.4 的 SDK 没有会话持久化选项，也没有工具授权选项；更早的消息通过 history 传入。
  - icon: 🎯
    title: 简洁
    details: 最小化抽象层，代码直白易读，极少的直接依赖。引入 harness9 不意味着引入一套复杂的概念体系。
  - icon: ✅
    title: 完备
    details: 覆盖 Agent 运行所需的全部核心模块——Engine、Provider、Schema、Tools、Env，开箱即用。
  - icon: 🚀
    title: 生产可用
    details: 错误恢复、上下文管理、超时控制、并发工具执行、Path Traversal 防护，不只是 demo。
  - icon: 💻
    title: macOS 桌面客户端
    details: Wails + React 工作台：会话管理、流式对话、审批弹窗、Plan/Diff 审查。选中 Seatbelt 时走原生沙箱；沙箱设置未指定时 bash 走 Docker。
  - icon: 🌐
    title: Web / SSE 控制台
    details: 标准 HTTP/SSE 协议驱动的 Web 客户端，支持 seq 去重、rAF 合批、断线续传与执行过程可视化。harness9-server 的内置工具在本地执行。
  - icon: 🧠
    title: Context Engineering
    details: LLM 摘要压缩、桌面运行时的 SQLite 会话持久化、80% 阈值自动触发。
  - icon: 🗃️
    title: Long-Term Memory
    details: 跨会话长期记忆，SQLite + FTS5 持久化，MEMORY.md 物化视图实时注入，显式工具 / 压缩前提取 / nudge 三路触发，零新增依赖。
  - icon: 📋
    title: Planning 模块
    details: Plan Mode 先规划后执行，TodoStore 状态机校验，工具层权限过滤，自动续跑 + 停滞检测。
  - icon: 🔀
    title: 并发工具执行
    details: 同 Turn 内多工具并发执行，每工具独立超时控制。执行失败时错误原样回传 LLM，触发自动重试。
  - icon: 🤖
    title: 子代理委派
    details: 把边界清晰的子任务交给隔离子代理，独立上下文、受限工具集，支持前台/后台并行。
---

## 架构总览

![harness9 项目架构](/assets/harness9-architecture-dark.png)

公开 SDK 与 `harness9-server` 共用 `internal/agentengine`，内置工具在本地执行。macOS 桌面端走 `internal/appservice` 与 `internal/engine`。

---

## 开发者路径

![harness9 developer flow](/assets/harness9-developer-flow-dark.png)

安装公开 SDK，配置 Provider Key，运行 `agent.Run` 或 `RunStream`，再用自定义工具和示例程序扩展。v2.1.4 的 SDK 没有会话持久化选项，也没有工具授权选项。

## 生态

![harness9 ecosystem](/assets/harness9-ecosystem-dark.png)

本仓库中的 Provider 适配器包括 OpenAI、Anthropic、OpenRouter、OrcaRouter、Nodecode、Atlara 和 Kunavo。这些是把模型 API 接入 harness9 的集成。Nodecode、Atlara 与 Kunavo 的贡献者披露了与对应 Provider 的所属关系。OrcaRouter 支持由维护者接入；没有找到单独的公开合作证据。

AUR 软件包 [harness9-bin](https://aur.archlinux.org/packages/harness9-bin) 目前打包 v2.0.0 的 Linux CLI 二进制。打包不等于嵌入 SDK。GitHub 代码搜索和 pkg.go.dev 没有发现导入该公开 Go 模块的外部项目。awesome-list 提及属于收录，不是采用者。

详见 [ECOSYSTEM.zh-CN.md](https://github.com/ZhangShenao/harness9/blob/master/ECOSYSTEM.zh-CN.md) 与 [ADOPTERS.zh-CN.md](https://github.com/ZhangShenao/harness9/blob/master/ADOPTERS.zh-CN.md)。

## 快速开始

### 嵌入 Go SDK

```bash
go get github.com/ZhangShenao/harness9/v2
```

### 构建桌面客户端

```bash
git clone https://github.com/ZhangShenao/harness9
cd harness9
go install github.com/wailsapp/wails/v2/cmd/wails@latest
cd desktop && wails build
open build/bin/harness9.app
```

### 配置 API Key

```bash
# OpenAI / OpenRouter
export OPENAI_API_KEY="sk-..."

# 或 Anthropic
export ANTHROPIC_API_KEY="sk-ant-..."
```

### 启动 Web 控制台

```bash
go run ./cmd/harness9-server --workdir /your/project
# 另开终端
cd web && npm install && npm run dev
```

> 更多配置选项见 [快速启动指南](/zh/docs/quick-start)。

自评 88.7%（266/300，kimi-k3，严格 pass@1，产物公开在 [ZhangShenao/swebench-lite-20260913](https://github.com/ZhangShenao/swebench-lite-20260913)，官方提交 [SWE-bench/experiments#483](https://github.com/SWE-bench/experiments/pull/483) 审核中）。
