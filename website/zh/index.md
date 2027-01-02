---
layout: home
title: harness9 — 本地优先的 Go Agent Harness
titleTemplate: false
description: harness9 是用 Go 编写、MIT 许可、本地优先的开源 Agent Harness，提供 macOS 编程 Agent 工作台、Go SDK 和 HTTP/SSE 控制台。
hero:
  name: harness9
  text: 在 Mac 上调试和审查代码
  tagline: 在一个窗口里查看 Agent 的计划，审批工具调用，检查测试结果和 Git 差异。
  image:
    src: /assets/mac-workspace.png
    animation: /assets/mac-workspace.gif
    alt: 在 Mac 工作台打开 cart 项目，查看可用工具并填入任务
  actions:
    - theme: brand
      text: 开始使用 Mac 客户端
      link: /zh/docs/desktop-app
    - theme: alt
      text: 下载 v2.5.0
      link: https://github.com/ZhangShenao/harness9/releases/tag/v2.5.0
features:
  - title: Mac 工作台
    details: 搜索会话，查看技能和 MCP 工具，运行 Go 测试或 SWE-bench。内置免密钥演示。
    link: /zh/docs/desktop-app
    linkText: 安装与配置
  - title: Go SDK
    details: 选择模型和工具，订阅类型化事件，通过 context 取消任务。
    link: /zh/docs/quick-start
    linkText: 运行首个示例
  - title: HTTP / SSE
    details: 从控制台发起任务，跟踪工具输出与用量。断线后按事件序号继续。
    link: /zh/docs/sse-protocol
    linkText: 查看接口
---

<script setup>
import MotionPicture from "../.vitepress/theme/MotionPicture.vue"
</script>

## 从失败的测试到一行修复

单价 12，买 3 件，总价却是 15。看看 Mac 客户端如何显示失败输出、请求编辑许可，再展示通过的测试和一行 Git 差异。

<MotionPicture src="/assets/mac-review.png" animation="/assets/mac-review.gif"
  alt="Mac 客户端展示 TestTotal 失败，批准修改 cart.go 后测试通过，右侧展示加法改乘法的差异" label="桌面端修复演示" />

演示使用脚本化模型和临时 Git 项目中的实际运行记录。用 Go 1.25.3+ 和 Bash 运行[同一案例的 SDK 示例](https://github.com/ZhangShenao/harness9/blob/master/examples/fix-test/main.go)，无需密钥。

```bash
git clone https://github.com/ZhangShenao/harness9.git
cd harness9
go run ./examples/fix-test
```

SDK 默认不注册工具。服务端和开启内置工具的 SDK 都会在宿主机执行 bash。操作实际文件前请先了解[执行边界](/zh/docs/sandbox)。

harness9 是一个用 Go 编写、MIT 许可、本地优先的开源 Agent Harness：它负责把模型的决策变成工具调用、文件修改和 shell 命令，并提供 MCP、可选沙箱后端和 OpenTelemetry。可以作为 macOS 编程 Agent 工作台使用，也可以嵌入 Go 服务，或运行 HTTP/SSE 服务。

## 常见问题

**harness9 是什么？**  
harness9 是一个用 Go 编写、MIT 许可、本地优先的开源 Agent Harness。

**它和编程 Agent 是什么关系？**  
编程 Agent 需要模型和运行时。harness9 是其中的运行时，负责把模型决策变成工具调用。你可以把它当作 macOS 编程 Agent 客户端，也可以把同一套运行时嵌入 Go 服务，或通过 HTTP/SSE 服务调用。

**工具默认会进沙箱吗？**  
公开 Go SDK 和 HTTP/SSE 服务的内置工具（包括 bash）默认在本地执行。只有 macOS 桌面应用在沙箱设置未指定时默认使用 Docker。Linux bubblewrap 是行为护栏，不是安全边界。

## 深入了解运行机制

- [桌面端的 Agent 循环](/zh/docs/agent-loop) · [上下文管理](/zh/docs/context-engineering) · [工具审批](/zh/docs/human-in-the-loop)
- [SWE-bench 评测方法](/zh/docs/benchmark) · [已登官方 Lite 榜单：266/300](/zh/blog/swebench-lite-887/)
- [模型服务集成](https://github.com/ZhangShenao/harness9/blob/master/ECOSYSTEM.zh-CN.md) · [参与贡献](https://github.com/ZhangShenao/harness9/blob/master/CONTRIBUTING.zh-CN.md)
