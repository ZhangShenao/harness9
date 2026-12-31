# harness9 Governance

English | [简体中文](GOVERNANCE.zh-CN.md)

This document describes how **harness9** makes decisions, how people earn responsibility, and how the project stays vendor-neutral as it prepares for [Apache Software Foundation (ASF) Incubator](https://incubator.apache.org/) readiness. It follows the Apache Way: community over code, merit, openness, consensus, and independence from any single employer.

The repository currently uses the MIT license. Relicensing to Apache-2.0 is tracked separately in [[HIP] Proposal: Relicense harness9 from MIT to Apache-2.0](https://github.com/ZhangShenao/harness9/issues/149) and requires contributor consent. This governance document does not change `LICENSE`.

Related documents:

- [CONTRIBUTING.md](CONTRIBUTING.md) — setup, pull requests, DCO, and coding standards
- [CODE_OF_CONDUCT.md](CODE_OF_CONDUCT.md) — community standards and enforcement
- [SECURITY.md](SECURITY.md) — vulnerability reporting
- [ROADMAP.md](ROADMAP.md) — public milestones

## Principles

1. **Community over code.** Healthy collaboration outranks any single feature or employer priority.
2. **Merit.** Responsibility is earned through sustained, high-quality public work, not by job title or company.
3. **Openness.** Design discussion, review, and decisions happen in public GitHub Issues, Discussions, and pull requests whenever the topic is not a private security report.
4. **Lazy consensus.** Routine work proceeds when no sustained objection remains after a reasonable review window.
5. **Vendor neutrality.** No employer, cloud, model provider, or distribution channel owns the project direction. Interfaces stay portable.
6. **Diversity of affiliation.** A durable maintainer base includes people from more than one organization. Nominations should widen that mix when qualified candidates exist.

Until the project has at least three Committers from distinct organizations, the current maintainers apply this document in public threads and record decisions on the relevant issue or pull request.

## Roles

Anyone may use harness9, file issues, join Discussions, and propose changes. Roles below are additive: a Committer is also a Reviewer and a Contributor.

### Contributor

A Contributor is anyone who participates in the project. Typical work includes:

- bug reports, reproductions, and feature discussion
- pull requests for code, tests, documentation, evaluations, or packaging
- review comments, translations, and community support

Every commit must include a Developer Certificate of Origin `Signed-off-by` trailer, as described in [CONTRIBUTING.md](CONTRIBUTING.md). Contributors do not need write access.

### Reviewer / Triage

Reviewers help keep the public queue healthy. They may label and triage issues, request changes, guide first-time contributors, and recommend merge. They do not receive merge rights solely from this role.

A Contributor may be nominated as a Reviewer / Triage member when they have:

- a sustained record of constructive public reviews, issue triage, or documentation fixes
- working knowledge of the contribution workflow, DCO, and Code of Conduct
- respectful collaboration with people from other organizations or backgrounds

Nomination is made by a Committer on a public issue. Lazy consensus among Committers is enough to confirm the role. Reviewers are listed in the nomination thread until a dedicated roster file exists.

### Committer / Module Maintainer

Committers have write access and may merge pull requests in the modules they maintain. A Module Maintainer is a Committer whose primary responsibility is a named area, such as the public Go SDK, providers, tools, sandbox backends, MCP, evaluations, the web console, or documentation.

A Reviewer, or a Contributor with an equivalent public record, may be nominated as a Committer / Module Maintainer when they have:

- a sustained series of high-quality contributions and reviews in one or more modules
- sound technical judgment, including tests, compatibility, security, and licensing awareness
- a habit of mentoring others and documenting decisions
- willingness to uphold vendor-neutral defaults and the Code of Conduct

Nomination is made by a Committer on a public issue and stays open for at least 72 hours. Consensus among current Committers is required. A single well-reasoned objection must be addressed before the nomination proceeds. When two candidates are similarly qualified, Committers should prefer the nomination that improves multi-organization diversity.

Committers are expected to:

- review and merge work in their modules without using merge rights to bypass review of their own significant changes
- keep public discussion civil and on-topic
- disclose conflicts of interest (see below)
- participate in HIP discussions that affect their modules

## Decision-making

Discussion and decisions use public GitHub Issues, Discussions, and pull requests. Private channels may coordinate logistics, but they do not replace a public record for project decisions.

### Lazy consensus for routine changes

Most work is routine: bug fixes, tests, documentation, internal refactors that preserve public behavior, and small features that fit an existing design.

1. Open a focused pull request against `master`.
2. Allow review. Silence is not approval on day one; give reviewers a reasonable window, typically 72 hours for non-urgent changes.
3. If no sustained objection remains, a Committer may merge.
4. A `-1` objection must include a technical reason. The author and reviewers work to resolve it. Unresolved objections escalate to a Committer vote.

Urgent security fixes follow [SECURITY.md](SECURITY.md) and may merge on a shorter timeline, with public notes after coordinated disclosure.

### Votes for significant changes

Significant changes need an explicit public vote. Examples include adding or removing a supported provider or sandbox backend, changing default security posture, adding a required dependency, or altering the release process.

Committers vote with:

- `+1` — approve
- `+0` — no opinion
- `-1` — object, with a technical rationale

A significant change passes when a majority of current Committers vote `+1` and no unresolved `-1` remains. Votes stay open for at least 72 hours, or seven days when the change affects external users. If the project still has only one Committer, that person records the decision and the rationale on the issue; the vote rules take full effect as soon as additional Committers are confirmed.

### Harness Improvement Proposals (HIPs)

Architectural changes, new public SDK interfaces, protocol extensions, and breaking configuration or behavior changes require a Harness Improvement Proposal.

1. Open a GitHub Issue or Discussion titled `[HIP] <short title>`. The relicensing discussion in [issue #149](https://github.com/ZhangShenao/harness9/issues/149) is the current example of this format.
2. Include:
   - Motivation and problem statement
   - Proposed design and public API
   - Alternatives considered
   - Compatibility and migration impact
   - Security and licensing considerations
3. Leave the HIP open for public comment for at least seven days.
4. Resolve objections on the HIP thread. Breaking changes and other significant outcomes use the Committer vote above.
5. Implementation pull requests reference the accepted HIP. Merging code does not skip the HIP when the change is architectural or breaking.

Routine bug fixes do not need a HIP. When it is unclear whether a change is routine, open a HIP or ask on the issue before writing a large patch.

The [feature request template](.github/ISSUE_TEMPLATE/feature_request.yml) and [CONTRIBUTING.md](CONTRIBUTING.md) describe the same `[HIP]` title and required sections.

## Stepping down and Emeritus status

Any role holder may step down by stating so on a public issue. Committers should also step down from merge duties they can no longer perform.

A Committer or Reviewer who has been inactive in public project work for six months may be moved to Emeritus status after a public notice and 30 days without renewed activity. Emeritus members keep recognition for past work and may continue to comment and contribute. They do not hold binding votes or merge rights.

An Emeritus member may return to an active role through the same nomination and consensus path used for new appointments.

Removal for Code of Conduct violations follows [CODE_OF_CONDUCT.md](CODE_OF_CONDUCT.md) and is independent of Emeritus status.

## Conflicts of interest and vendor neutrality

harness9 is developed in the open so that no single employer controls the roadmap, brand, or compatibility promises.

- Disclose employment, contracting, or financial interests when they are relevant to a proposal, review, or vote.
- Abstain from a binding vote when a decision would uniquely benefit your employer or product and you cannot review it impartially. You may still provide technical facts.
- Do not add defaults, telemetry, trademarks, or required services that lock users into one vendor without a public HIP and consensus.
- Provider adapters and packaging notes belong in the ecosystem documentation. They do not grant governance authority.
- Security reports stay private until coordinated disclosure, as described in [SECURITY.md](SECURITY.md).

## Changing this document

Changes to this governance model are significant. Propose them on a public issue, allow at least seven days of comment, and use a Committer vote. Until additional Committers are confirmed, the current maintainers may land clarifying edits that do not weaken vendor neutrality, meritocratic progression, or the HIP requirement for architectural and breaking changes.

## Recognition

Contributors are acknowledged in release notes and project history. Advancement to Reviewer or Committer is a recognition of sustained public work and a responsibility to the wider community.
