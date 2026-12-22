---
layout: home
hero:
  name: harness9
  text: Run an AI agent in your Go service
  tagline: Choose the tools, stream each step and cancel through context. Try the full loop without an API key.
  image:
    src: /assets/harness9-summit.webp
    alt: ""
  actions:
    - theme: brand
      text: Quick start
      link: /docs/quick-start
    - theme: alt
      text: Go reference
      link: https://pkg.go.dev/github.com/ZhangShenao/harness9/v2
features:
  - title: Go SDK
    details: Give the model a function to call. Follow tool results, usage and text as typed Go events.
    link: https://github.com/ZhangShenao/harness9/tree/master/examples
    linkText: Run examples
  - title: HTTP and SSE
    details: Start a task from a browser, watch its progress and resume the event stream after a disconnect.
    link: /docs/sse-protocol
    linkText: Explore the protocol
  - title: macOS desktop
    details: Pick a workspace, resume a session, approve commands and inspect file changes.
    link: /docs/desktop-app
    linkText: Open the desktop guide
---

## Follow one tool call

Run this example with Go 1.25.3 or later. A scripted model makes a mistake, reads the tool error and corrects its next call.

```bash
git clone https://github.com/ZhangShenao/harness9.git
cd harness9
go run ./examples/tool-failure
```

![Division by zero, a corrected call and a final answer of five](/assets/tool-recovery.svg)

The SDK starts with no tools. The server and the SDK’s optional built-in tools execute bash on the host. Review [execution boundaries](/docs/sandbox) before working with real files.

## Explore the runtime

- [How the desktop agent loop works](/docs/agent-loop) · [Where context goes](/docs/context-engineering) · [Tool approvals](/docs/human-in-the-loop)
- [SWE-bench methodology](/docs/benchmark) · [Kimi K3 self-evaluation, 266 of 300 tasks](/blog/swebench-lite-887/)
- [Provider integrations](https://github.com/ZhangShenao/harness9/blob/master/ECOSYSTEM.md) · [Contributing](https://github.com/ZhangShenao/harness9/blob/master/CONTRIBUTING.md)
