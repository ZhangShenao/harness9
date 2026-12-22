---
title: From individual runs to coordinated local work
date: 2026-07-29
tags: [harness9, agent, milestone, multi-agent]
---

# From individual runs to coordinated local work

*English summary of the [July 2026 milestone retrospective](/zh/blog/m1-to-local-agent-os/). The milestone names refer to that development cycle.*

A long task can outlive the session that started it. Imagine reopening a repository after an agent prepared a patch, another ran tests and a third stopped for approval. A transcript might show all three conversations. A developer still needs to know which patch the tests covered and which decisions remain open.

## What the first milestone established

The engine could execute tools, feed failures back to the model and compact long conversations. The desktop workspace added permission checks, session history and review. Each capability answered a different question about the work.

| Question | Where to look |
|---|---|
| What can this worker do? | [Sub-agent tool selection](/docs/sub-agent) |
| Which actions need a decision? | [Tool approvals](/docs/human-in-the-loop) |
| What was the agent trying to finish? | [Plans and tasks](/docs/planning) |
| What evidence supports the result? | [Tests and evaluations](/docs/eval) |

## What remained open

The next design goal was to connect plans, approvals, execution and verification across handoffs. For a patch, the useful handoff includes the specific change, the check that ran against it and the remaining decision. A new worker can then resume from evidence without replaying the entire conversation.

That was the direction described in July. See the [public roadmap](https://github.com/ZhangShenao/harness9/blob/master/ROADMAP.md) for the project’s broader goals.
