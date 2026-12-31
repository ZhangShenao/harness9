# 文档地图

[English](README.md) · 简体中文 · [项目首页](../README.zh-CN.md) · [搜索文档](https://zhangshenao.github.io/harness9/zh/)

嵌入 Go 服务可从 [SDK 示例](../examples/README.zh-CN.md)开始，接入浏览器可先试 [Web 控制台](../web/README.zh-CN.md)。SDK 和服务端使用 `internal/agentengine`，桌面工作区使用 `internal/engine`，并提供审批、会话持久化和 MCP 集成。

![SDK、服务端与桌面端的运行路径](assets/harness9-architecture.svg)

## 开始使用

- [快速开始](核心功能/quick_start.md) — 先用无需密钥的本地示例跑通一次任务，再选择 SDK、HTTP 服务或桌面客户端。
- [macOS 桌面端](核心功能/desktop-app.md) — 在 Wails 客户端中打开工作区、恢复会话、审批工具调用并查看文件差异。
- [HTTP 与 SSE](核心功能/sse-protocol.md) — 创建任务并订阅事件，断线后凭最后收到的事件序号继续读取。

## 运行机制

- [Agent 主循环](核心功能/agent-loop.md) — 跟踪桌面引擎的一轮执行，了解它如何根据模型回复调用工具、回传结果或结束任务。
- [工具调用](核心功能/tool-calling.md) — 从注册到并发执行，追踪一次工具调用，了解错误如何传回模型。
- [计划与任务](核心功能/planning.md) — 了解规划模式如何限制工具，以及计划获批后任务列表如何推进。
- [子 Agent](核心功能/sub-agent.md) — 为子任务分配独立上下文和更小的工具集，再把结果交给主 Agent。

## 上下文与记忆

- [上下文管理](核心功能/context-engineering.md) — 查看项目指令、对话历史和工具结果如何共享模型的上下文窗口。
- [渐进式压缩](核心功能/progressive-compactor.md) — 对比四级压缩策略，了解移出提示词的大型工具结果存放在哪里。
- [长期记忆](核心功能/long-term-memory.md) — 跟踪一条记忆从写入 SQLite、检索到进入下次会话提示词的过程。

## 工具与权限

- [文件访问](核心功能/file-system.md) — 了解文件工具如何解析工作区路径、处理并发编辑和报告失败。
- [网页搜索与抓取](核心功能/web_search.md) — 用 `web_search` 寻找页面，用 `web_fetch` 读取内容，并了解请求前的 URL 检查。
- [工具审批](核心功能/human-in-the-loop.md) — 查看桌面工作区在执行工具前如何决定放行、拒绝或请求用户审批。
- [命令执行与沙箱](核心功能/sandbox.md) — 先确认各入口在哪里运行 bash，再为 macOS 桌面端选择 Docker、Seatbelt 或本地执行。
- [MCP 服务](核心功能/mcp.md) — 将外部工具服务接入桌面工作区，排查连接和工具注册问题。
- [Agent 技能](核心功能/agent-skills.md) — 把项目经验写进 `SKILL.md`，让 Agent 在任务需要时加载完整指令。

## 评测与贡献

- [测试与评估](核心功能/eval.md) — 根据回归问题选择单元测试、隔离评测或真实运行轨迹。
- [SWE-bench 评测](核心功能/benchmark.md) — 准备数据集、生成补丁，再用 SWE-bench 评测工具独立评分。
- [AutoDev 开发流程](核心功能/autodev.md) — 把需求整理成可审查的规格说明，并在独立的 Git 工作树中跟踪实现过程。
- [代码与文档检查](核心功能/code-governance.md) — 在本地复现 CI 检查，区分阻断合并的错误与文档漂移警告。

## 延伸阅读

[技术博客](https://zhangshenao.github.io/harness9/zh/blog/) · [调研资料](技术调研/) · [设计与许可记录](apache-readiness/) · [贡献指南](../CONTRIBUTING.zh-CN.md) · [治理](../GOVERNANCE.zh-CN.md) · [安全政策](../SECURITY.zh-CN.md)

调研和设计记录包含提案及历史决策。当前公开接口请以 [Go API 参考](https://pkg.go.dev/github.com/ZhangShenao/harness9/v2) 为准。
