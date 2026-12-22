---
title: When should an agent stop retrying?
date: 2026-08-31
tags: [harness9, agent, golang, agent-loop, guardrails]
---

# When should an agent stop retrying?

*English summary of the [original article in Chinese](/zh/blog/agent-loop-guardrails/), covering the desktop engine in [PR #106](https://github.com/ZhangShenao/harness9/pull/106).*

A model runs the same failing test ten times. Sometimes that is exactly what a developer wants. The difference is what happened **between** attempts. Did the agent edit the implementation, or did it simply try the same command again?

![A tool returning the same result on successive turns](/blog/agent-loop-guardrails/images/runaway-loop-01.png)

## Look for progress

The repetition detector groups calls by tool name and normalized arguments. A different JSON key order still describes the same request. A turn containing `edit_file` or `write_file` resets the counters, allowing a new test cycle after a patch.

When configured, the detector first sends a reminder that identifies the repeated call. The reminder goes into the next model request, leaving stored history unchanged. If repetition continues, the engine can stop the run. At most one reminder wins each turn, in order of repetition, stalled progress and memory.

## Stop at a predictable point

The loop checks turn, time and token budgets at turn boundaries. A separate deadline bounds tool execution. Controlled stops share a termination path so the recorded trajectory includes the work leading up to the stop.

To diagnose a run, compare the last few tool calls with intervening writes and the terminal reason. For implementation details see the [desktop loop](/docs/agent-loop). The [SDK and HTTP server](/docs/sse-protocol) use a separate engine.
