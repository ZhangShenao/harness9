---
layout: home
hero:
  name: harness9
  text: 在 Go 服务中运行 AI Agent
  tagline: 选择工具，实时查看每一步，通过 context 取消任务。无需 API Key 即可跑通完整示例。
  image:
    src: /assets/harness9-summit.webp
    alt: ""
  actions:
    - theme: brand
      text: 快速开始
      link: /zh/docs/quick-start
    - theme: alt
      text: Go API 参考
      link: https://pkg.go.dev/github.com/ZhangShenao/harness9/v2
features:
  - title: Go SDK
    details: 将自定义函数交给模型调用，通过 Go 事件流接收文本、工具结果和用量。
    link: https://github.com/ZhangShenao/harness9/blob/master/examples/README.zh-CN.md
    linkText: 运行示例
  - title: HTTP 与 SSE
    details: 从浏览器发起任务，订阅执行进度。断线重连后，从上次收到的事件继续。
    link: /zh/docs/sse-protocol
    linkText: 查看协议
  - title: macOS 桌面端
    details: 选择工作区，恢复上次会话，在执行前审批命令，在执行后审查文件变更。
    link: /zh/docs/desktop-app
    linkText: 阅读桌面端指南
---

## 跟踪一次工具调用

使用 Go 1.25.3 或更高版本运行示例。模拟模型第一次传入错误参数，读到工具返回的错误后，修正参数并再次调用。

```bash
git clone https://github.com/ZhangShenao/harness9.git
cd harness9
go run ./examples/tool-failure
```

![除零失败，修正参数后得到答案 5](/assets/tool-recovery.svg)

SDK 默认不注册工具。服务端和开启内置工具的 SDK 都会在宿主机执行 bash。操作实际文件前请先了解[执行边界](/zh/docs/sandbox)。

## 深入了解运行机制

- [桌面端的 Agent 循环](/zh/docs/agent-loop) · [上下文管理](/zh/docs/context-engineering) · [工具审批](/zh/docs/human-in-the-loop)
- [SWE-bench 评测方法](/zh/docs/benchmark) · [搭配 Kimi K3 的自测报告，通过 266/300 个任务](/zh/blog/swebench-lite-887/)
- [模型服务集成](https://github.com/ZhangShenao/harness9/blob/master/ECOSYSTEM.zh-CN.md) · [参与贡献](https://github.com/ZhangShenao/harness9/blob/master/CONTRIBUTING.zh-CN.md)
