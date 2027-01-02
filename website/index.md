---
layout: home
title: harness9 — Local-first Go Agent Harness
titleTemplate: false
description: harness9 is an open-source, local-first Agent Harness written in Go, with a macOS coding-agent workspace, a Go SDK and an HTTP/SSE console. MIT licensed.
hero:
  name: harness9
  text: Run a coding agent on your Mac
  tagline: Follow a plan, approve tool calls and inspect the diff in one window. Build your own workflow with the Go SDK.
  image:
    src: /assets/mac-workspace.png
    animation: /assets/mac-workspace.gif
    alt: Opening the cart workspace, inspecting available tools and drafting a task on macOS
  actions:
    - theme: brand
      text: Get started on Mac
      link: /docs/desktop-app
    - theme: alt
      text: Download v2.5.0
      link: https://github.com/ZhangShenao/harness9/releases/tag/v2.5.0
features:
  - title: Mac workspace
    details: Inspect skills and MCP tools, run Go tests or SWE-bench, and try the SSE demo without a key.
    link: /docs/desktop-app
    linkText: Install and configure
  - title: Go SDK
    details: Choose a model and tools, stream typed events and cancel a run through context.
    link: /docs/quick-start
    linkText: Run an example
  - title: HTTP / SSE
    details: Launch a task from the console, track usage and tool results, then resume a stream by event ID.
    link: /docs/sse-protocol
    linkText: Explore the API
---

<script setup>
import MotionPicture from "./.vitepress/theme/MotionPicture.vue"
</script>

## From a failing test to a one-line fix

Three items at 12 each should cost 36. The cart returns 15. Watch the Mac client show the failure, request permission to edit and display the verified change.

<MotionPicture src="/assets/mac-review.png" animation="/assets/mac-review.gif"
  alt="Desktop replay of TestTotal failing, the edit approval and the change from addition to multiplication in cart.go" label="Mac repair demo" />

The desktop replay uses a scripted model and real tool events from a temporary Git project. Run the [SDK version of this example](https://github.com/ZhangShenao/harness9/blob/master/examples/fix-test/main.go) with Go 1.25.3+ and Bash. No key is required.

```bash
git clone https://github.com/ZhangShenao/harness9.git
cd harness9
go run ./examples/fix-test
```

The SDK starts with no tools. The server and the SDK’s optional built-in tools execute bash on the host. Review [execution boundaries](/docs/sandbox) before working with real files.

harness9 is an open-source (MIT), local-first Agent Harness written in Go. It turns a model's decisions into tool calls, file edits and shell commands, with MCP, optional sandbox backends and OpenTelemetry. Use the macOS workspace, embed the Go SDK, or run the HTTP/SSE server.

## FAQ

**What is harness9?**  
harness9 is an open-source (MIT), local-first Agent Harness written in Go.

**How does it relate to a coding agent?**  
A coding agent needs a model and a harness. harness9 is the harness: it runs the loop that turns model decisions into tool calls. You can use the macOS workspace as a coding-agent client, embed the same runtime in a Go service, or drive it through the HTTP/SSE server.

**Does it sandbox tools by default?**  
The public Go SDK and HTTP/SSE server run built-in tools, including bash, locally. Only the macOS desktop app defaults to Docker when the sandbox setting is unset. Linux bubblewrap is a behavior guardrail, not a security boundary.

## Explore the runtime

- [How the desktop agent loop works](/docs/agent-loop) · [Where context goes](/docs/context-engineering) · [Tool approvals](/docs/human-in-the-loop)
- [SWE-bench methodology](/docs/benchmark) · [Official Lite leaderboard listing: 266 of 300 tasks](/blog/swebench-lite-887/)
- [Provider integrations](https://github.com/ZhangShenao/harness9/blob/master/ECOSYSTEM.md) · [Contributing](https://github.com/ZhangShenao/harness9/blob/master/CONTRIBUTING.md)
