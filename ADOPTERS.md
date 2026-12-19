# harness9 Adopters

English | [简体中文](ADOPTERS.zh-CN.md)

This file lists organizations, engineering teams, and research groups using **harness9** in production, internal tooling, or benchmark evaluations.

Provider integrations, Linux packaging, and awesome-list mentions are documented separately in [ECOSYSTEM.md](ECOSYSTEM.md). Those relationships are not production adoption.

If you are using **harness9**, we would love to feature your team here. Public adopter records help the community prioritize features.

## How to Add Your Organization

Open a pull request adding an entry to the table below with:

- **Organization / Project**: Name and link
- **Use Case**: Short description of how you use `harness9` (e.g., Go SDK embedding, coding agent, SWE-bench evaluation, desktop workbench, SSE agent server)
- **Contact / Reference** (optional): GitHub handle or public blog post

---

## Adopters List

| Organization / Project | Use Case | Reference |
| ---------------------- | -------- | --------- |
| [harness9 SWE-bench Evaluation](https://github.com/ZhangShenao/swebench-lite-20260913) | Self-evaluated 88.7% (266/300, kimi-k3, strict pass@1; artifacts public in ZhangShenao/swebench-lite-20260913; official submission SWE-bench/experiments#483 under review) using the Go runtime + Docker sandbox in `cmd/swebench` | [Technical Report](https://zhangshenao.github.io/harness9/blog/swebench-lite-887) |
| *Your organization here* | *Tell us how you run harness9!* | *Submit a PR to add your team* |

No external production adopter has been documented yet. GitHub code search and [pkg.go.dev](https://pkg.go.dev/github.com/ZhangShenao/harness9/v2?tab=importedby) did not show an external project importing the public Go module. See [ECOSYSTEM.md](ECOSYSTEM.md) for provider integrations and packaging.
