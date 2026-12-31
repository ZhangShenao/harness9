# harness9 Ecosystem

This page records **documented relationships** around harness9: provider integrations merged into this repository, packaging of release binaries, directory listings, and the project's SWE-bench Lite leaderboard listing.

It is not an adopter list. Production or research use belongs in [ADOPTERS.md](ADOPTERS.md). A listing, a packaging recipe, or a provider adapter is not evidence that an organization runs harness9 in production, and it is not a formal partnership unless a separate public source says so.

<p align="center">
  <picture>
    <source media="(prefers-color-scheme: dark)" srcset="docs/assets/harness9-ecosystem-dark.png">
    <source media="(prefers-color-scheme: light)" srcset="docs/assets/harness9-ecosystem.png">
    <img alt="harness9 ecosystem: provider integrations, AUR packaging, SWE-bench Lite leaderboard listing, and directory listings" src="docs/assets/harness9-ecosystem.png" width="100%">
  </picture>
</p>

Chinese version: [ECOSYSTEM.zh-CN.md](ECOSYSTEM.zh-CN.md)

## How to read the relationships

| Kind | Meaning |
|---|---|
| **Provider integration** | An adapter in `internal/provider/` that lets harness9 call that model API. |
| **Packaging** | A third-party recipe that installs harness9 release binaries. Packaging is not SDK embedding. |
| **Leaderboard listing** | An official SWE-bench Lite leaderboard entry for a harness9 run. |
| **Directory listing** | An awesome-list or catalog mention. Listings are not integrations or partnerships. |
| **SDK embedding** | An external project that imports `github.com/ZhangShenao/harness9/v2`. |

## Provider integrations

These adapters ship in this repository. Where a contributor disclosed an affiliation, that disclosure is quoted from the merged pull request.

| Provider | Relationship | Evidence |
|---|---|---|
| OpenAI and Anthropic | Built-in adapters in `internal/provider/`. | Source in this repository. |
| OpenRouter | OpenAI-compatible endpoint used by the OpenAI adapter. | Quick Start and provider code. |
| [OrcaRouter](https://orcarouter.ai) | Optional OpenAI-compatible gateway, added by the harness9 maintainer. This is a provider integration, not a documented partnership. | [PR #115](https://github.com/ZhangShenao/harness9/pull/115) by ZhangShenao |
| [Nodecode](https://nodecode.ai/zero-data-retention) | Optional OpenAI-compatible inference API. The contributor wrote: "Disclosure: I am affiliated with Foresight Labs (the team behind Nodecode)." | [PR #127](https://github.com/ZhangShenao/harness9/pull/127) by ThomShark |
| [Atlara](https://atlara.ai) | Optional OpenAI-compatible API. The contributor wrote: "Disclosure: I work on Atlara." | [PR #128](https://github.com/ZhangShenao/harness9/pull/128) by sachinkrgarg |
| [Kunavo](https://kunavo.com) | Optional chat and tool-call provider. The contributor wrote: "I operate Kunavo". | [PR #130](https://github.com/ZhangShenao/harness9/pull/130) by cooldk |

Setup for these providers is in the [Quick Start Guide](https://zhangshenao.github.io/harness9/docs/quick-start).

## Packaging

| Project | Relationship | Evidence |
|---|---|---|
| [harness9-bin](https://aur.archlinux.org/packages/harness9-bin) | Arch User Repository package that installs Linux release binaries. As of this writing the package is **2.0.0-1**, last updated 2026-11-28, and installs the v2.0.0 `harness9` CLI archives. The AUR maintainer is `ahp`. GitHub user [Panahifarah](https://github.com/Panahifarah) opened [Discussion #154](https://github.com/ZhangShenao/harness9/discussions/154) stating that they maintain `harness9-bin`. Public profiles identify Panahifarah and AUR `ahp` as Amir Husayn Panahifar. | [AUR package](https://aur.archlinux.org/packages/harness9-bin), [PKGBUILD](https://aur.archlinux.org/cgit/aur.git/tree/PKGBUILD?h=harness9-bin), [Discussion #154](https://github.com/ZhangShenao/harness9/discussions/154) |

[v2.2.0](https://github.com/ZhangShenao/harness9/releases/tag/v2.2.0) includes Linux and macOS server archives and an Apple Silicon desktop zip. The AUR recipe still targets the older v2.0.0 CLI binary name. Packaging those binaries is not the same as embedding the Go SDK.

## Leaderboard listing

| Project | Relationship | Evidence |
|---|---|---|
| [harness9 + Kimi K3 on SWE-bench Lite](https://www.swebench.com/index.html) | Officially listed at 88.67% (266/300, strict pass@1), tied for the highest score and highest among open-source systems. Public trajectories and logs: [SWE-bench-submissions/lite_20260913_harness9_kimi-k3](https://github.com/SWE-bench-submissions/lite_20260913_harness9_kimi-k3). Original artifacts: [ZhangShenao/swebench-lite-20260913](https://github.com/ZhangShenao/swebench-lite-20260913). Official `submission.yaml` has `checked: false`. | [Technical report](https://zhangshenao.github.io/harness9/blog/swebench-lite-887/) · [experiments commit 87b306a9](https://github.com/SWE-bench/experiments/commit/87b306a9a0322f4da1c345266a759374d60427ef) |

This score belongs to the framework-plus-model pair.

## External SDK embedding

GitHub code search for `github.com/ZhangShenao/harness9` and `github.com/ZhangShenao/harness9/v2`, plus the [pkg.go.dev imported-by page](https://pkg.go.dev/github.com/ZhangShenao/harness9/v2?tab=importedby), did not show an external repository that imports or embeds the public Go module. Search hits outside this repository were directory listings, skill-file mirrors, or the AUR packaging recipe.

If you embed the SDK, please add your project to [ADOPTERS.md](ADOPTERS.md).

## Directory listings

These pages mention harness9. They are listings, not adopters, integrations, or partnerships:

- [Awesome Agentic Atlas — harnesses and runtime infra](https://aaa.jeremyfhall.com/topic/harnesses-runtime-infra/target/mcp/)
- [promacanthus/awesome-golang-ai](https://github.com/promacanthus/awesome-golang-ai)
- [crazy54/awesome-agentic-atlas](https://github.com/crazy54/awesome-agentic-atlas)

## Related community docs

- [ADOPTERS.md](ADOPTERS.md)
- [CONTRIBUTING.md](CONTRIBUTING.md)
- [GOVERNANCE.md](GOVERNANCE.md)
- [ROADMAP.md](ROADMAP.md)
- [SECURITY.md](SECURITY.md)
