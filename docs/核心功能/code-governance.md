# 代码与文档检查

在本地复现 CI 检查，区分阻断合并的错误与文档漂移警告。

修改文档站时，用 Node.js 22 在仓库根目录运行以下命令。直接编辑双语 Markdown 源文件与 `docs/assets/`，构建时会生成侧栏、页面和网站图片。

```bash
cd website
npm ci
npm test
npm run build
```

## 重复度门禁

### 检测原理

重复度门禁基于 [jscpd](https://github.com/kucherenko/jscpd)（copy-paste detector），工作流程分三步：

1. **token 化**：按语言语法（本项目为 Go）将源码解析成统一的 token 流，剥离空白与格式差异，只保留语义单元；
2. **相似片段窗口匹配**：在 token 流上做滑动窗口哈希匹配，连续片段长度 ≥ `minTokens` 且行数 ≥ `minLines` 的两段相同代码被记为一个 clone；
3. **重复行百分比**：统计所有 clone 覆盖的行数占总行数的比例，与 `threshold` 比较——超过即非零退出。

### 门禁配置

配置位于仓库根目录 `.jscpd.json`，CI 与本地 `npx jscpd@5.0.16 .` 共用这一份：

| 字段 | 值 | 含义 |
|------|-----|------|
| `path` | `["internal", "cmd"]` | 只扫描生产代码目录，不动 skills、docs 等 |
| `formats` | `["go"]` | 只检查 Go 源码 |
| `minTokens` | `50` | 片段至少 50 个 token 才计为 clone（过滤无意义的短重复） |
| `minLines` | `5` | 且至少 5 行 |
| `threshold` | `5` | 重复行百分比上限，超过则 exit 1（CI 阻断） |
| `reporters` | `["consoleFull", "json"]` | 控制台输出完整报告 + 生成 JSON 报告（质量报告的数据源） |
| `output` | `jscpd-report` | JSON 报告落盘目录（实测产物为 `jscpd-report/jscpd-report.json`） |
| `gitignore` | `true` | 遵循 `.gitignore`，生成产物自动排除 |
| `ignore` | `["**/*_test.go"]` | 文件级排除测试代码 |

`ignore` 排除测试文件是**数据驱动**的决策：实测中约 86% 的重复行来自 `*_test.go`（表驱动测试的 case 表与 setup 样板属合理的测试样板重复，并非生产代码坏味道），排除后才能让门禁聚焦真正需要关注的实现代码。

### 先测量，再定阈值

阈值不是拍脑袋定的。门禁落地前先对存量代码做基线测量（jscpd 5.0.16，`internal/` + `cmd/` 全量口径）：

| 口径 | 文件数 | 总行数 | Clones | Duplicated lines |
|------|-------|--------|--------|------------------|
| 全量（internal + cmd） | 209 | 36365 | 87 | 754（**2.07%**） |
| 排除 `*_test.go`（门禁实际观测口径） | 110 | 19396 | 13 | 107（0.55%） |

threshold 按固定公式计算：

```
threshold = ceil(基线重复行百分比) + 2
          = ceil(2.07) + 2
          = 5
```

「基线 + 2」的策略意味着：**只防恶化，不炸存量**。存量代码里的合理重复不会被误伤，任何人往仓库里塞大段复制粘贴代码时门禁才会亮红灯。随着重构推进，基线下降后可同步下调 threshold，逐步收紧。

### CI 中的行为

`duplication` job 每次跑 `npx jscpd@5.0.16 .`（版本显式锁定，不用 `@latest`）：

```yaml
- name: Run jscpd
  shell: bash
  run: set -o pipefail; npx jscpd@5.0.16 . 2>&1 | tee jscpd-output.txt

- name: Report summary
  if: always()
  run: |
    echo "## Duplication Report" >> $GITHUB_STEP_SUMMARY
    grep -E "Clone|duplicated" jscpd-output.txt | head -50 >> $GITHUB_STEP_SUMMARY || true
```

两个细节：`set -o pipefail` 保证 jscpd 超阈值的非零退出码能穿透 `tee` 使 job 失败；`if: always()` 保证即使超阈值失败，重复度报告仍会写入 PR 的 Step Summary，方便直接查看 clone 列表定位问题。

---

## 文档漂移检测

### 映射表

`docs/doc-map.json` 是代码模块与技术方案文档之间的映射表，当前共 **22 条**条目，每条结构为：

```json
{ "paths": ["cmd/harness9-server"], "docs": ["docs/核心功能/sse-protocol.md"] }
```

- `paths`：glob 模式数组，匹配该模块的源码路径（如 `cmd/harness9-server`，或直接给目录 `internal/engine`）；
- `docs`：中文源文件路径。脚本同时检查同名英文页面，只报告缺失的文件；
- `docs` 为空数组 `[]` 表示该模块暂无对应文档，**仅登记、不检查**——这是「先登记模块、后补文档」的渐进路径，避免因为暂时没有文档而无法登记模块。

### 检测算法

`scripts/check-doc-drift.sh` 的检测流程：

1. **取变更集**：`git diff --name-only <base>...HEAD`（默认 `origin/master...HEAD`，依次回退 `master...HEAD`、HEAD 工作区；也可显式传 base-ref）；`git -c core.quotepath=off` 保证 `docs/核心功能/` 等中文路径不被转义，路径比对不会因为引号转义而失配；
2. **测试文件豁免**：`*_test.go` 的变更不触发文档检查——测试内部调整（case 增删、断言微调）不要求文档跟着动；
3. **路径匹配**：变更文件依次与映射条目的 `paths` 做 glob 匹配；pattern 为目录时按目录前缀匹配，命中其下所有文件；
4. **文档同步核对**：某模块被命中后，其 `docs` 列表中的**所有**文档必须出现在本次变更集中，否则报 `DRIFT: 代码已变更但文档未同步`。

### 退出码与 warn/strict 分级

| 退出码 | 含义 |
|-------|------|
| `0` | 通过；或 warn 模式下存在漂移（仅告警，不阻断） |
| `1` | strict 模式下存在漂移（CI 阻断） |
| `2` | 环境错误（缺少 `jq` 依赖、`doc-map.json` 缺失） |

检测分两级：设 `DOC_DRIFT_STRICT=1` 时漂移导致退出码 1（阻断合并）；默认 warn 模式只输出 `::warning::` 不阻断。

分级是刻意的演进策略：**先 warn 观察期，再 strict 反转默认值**。映射表刚建立时难免有疏漏（某些代码变更确实无需文档更新），直接 strict 会制造大量误报、逼人绕过门禁；先以 warn 模式观察映射表的准确率，确认无误报后再把 CI 中的默认值反转为 1。当前 CI 中显式设置 `DOC_DRIFT_STRICT: "0"`，处于观察期。

### 与 CI 的接入点

::: v-pre
漂移检测跑在 `lint` job 中：PR 触发时以 `origin/${{ github.base_ref }}` 为 base 比对（即「这个 PR 相对目标分支改了什么」）；push 到 master 时显式与 `origin/master` 比对——此时 HEAD 已是最新提交，diff 为空，检查显式通过（真正的门禁发生在 PR 阶段）。
:::

---

## 注释与文档格式化

### autocorrect：中英文混排格式

[autocorrect](https://github.com/huacnlee/autocorrect) 按文件类型解析源码，**识别出注释区与文案区**（如 Go 的 `//` 注释、Markdown 正文），只处理注释、字符串与正文内容，不碰代码逻辑——格式化永远不会改变程序行为。

核心规则两类：

- **CJK 空格规则**：中文与英文单词、数字、行内代码之间补空格（`配置位于仓库根目录.jscpd.json` → `配置位于仓库根目录 .jscpd.json`）；
- **全角/半角标点规则**：中文语境下的标点转全角、英文语境转半角、全角字母数字转半角。

配置位于 `.autocorrectrc`，关键项：

| 规则 | 级别 | 说明 |
|------|------|------|
| `space-word` / `space-punctuation` / `space-bracket` / `space-backticks` | 1 | CJK 与单词/标点/括号/反引号之间补空格 |
| `fullwidth` / `no-space-fullwidth` | 1 | CJK 语境标点转全角，全角标点附近去空格 |
| `halfwidth-word` / `halfwidth-punctuation` | 1 | 全角字母数字与英文语境标点转半角 |
| `spellcheck` | 0 | **拼写检查关闭**——由 typos 专职负责，避免两套词典互相打架 |
| `context.codeblock` | 1 | Markdown 代码块内容不纠正（代码就是代码） |

`.autocorrectignore` 排除非文案资产：`.worktrees/`（嵌套 worktree 完整副本）、`benchmarks/`、`swebench-baseline-v1/`、`test_fixtures/`、`*.svg`、`*.png`。

### typos：拼写检测与白名单

[typos](https://github.com/crate-ci/typos) 基于内置词典检测源码与文档中的英文拼写错误，覆盖注释、字符串与标识符。误报通过 `_typos.toml` 白名单豁免，当前白名单：

```toml
[default]
extend-ignore-identifiers-re = [
  "UDDG",       # DuckDuckGo 加密 URL 参数名（decodeUDDG）
  "harness9",
  "Ratatui",    # Rust 桌面端框架名，非 Ratatouille 拼写错误
  "HASS",       # Home Assistant 令牌前缀（HASS_TOKEN）
  "provid",     # AGENTS.md 架构图 ASCII 盒子里 provider 的有意截断
]

[default.extend-words]
harness9 = "harness9"
```

白名单策略是「**随实际误报逐步补充**」：不预先罗列猜测性条目，每次 CI 撞上误报就把专有名词加进来，白名单始终与项目实际术语表一致。

### 换行策略决策：不做 prose wrap

autocorrect 与多数英文 lint 工具不同，**不启用自动硬折行**（prose wrap）。原因：中文文档若按固定列宽硬折行，一句话的局部修改会导致整段重新折行，git diff 产生大段噪音，review 与 blame 全部失效。段落按语义自然成行，行长度交给编辑器软换行处理。

### 已知局限

- typos 的词典机制只能检测**英文**拼写错误；中文错别字（如「的地得」、形近字）目前没有成熟的开源检测方案，只能靠 review 兜底；
- autocorrect 修正的是「格式」而非「内容」，语法与表述问题不在其管辖范围。

---

## 双语文档发布流程

1. 同步编辑 `docs/核心功能` 与 `docs/core-features-en` 下的同名文件。仓库测试会核对文件名。
2. 使用一个一级标题和简洁的首段，供侧栏和搜索摘要使用。新增页面时更新两份文档地图。
3. 在 `website` 目录执行 `npm run sync`，生成页面和侧栏。脚本会把文件名中的下划线转换为连字符。可在 `scripts/sync-docs.mjs` 中为新主题选择分组。
4. 执行 `npm run build`，构建后自动检查 `/harness9/` 下的站内页面、语言切换和图片路径。翻译准确性和示例可用性仍需单独核对。

## 本地使用

### 工具安装

```bash
# autocorrect（macOS 用 Homebrew，或 Rust 工具链）
brew install autocorrect
cargo install autocorrect-cli

# typos
brew install typos-cli
cargo install typos-cli

# jscpd 无需安装，npx 直接运行
```

### 常用命令速查

| 命令 | 作用 |
|------|------|
| `autocorrect --fix .` | 全仓自动修复文案格式（提交前跑一次） |
| `autocorrect --lint` | CI 同款格式检查，只报不改 |
| `typos` | 全仓拼写检查 |
| `typos -w` | 自动修复拼写错误（改动前建议先 `git diff` 确认） |
| `npx jscpd@5.0.16 .` | 本地重复度报告（读取 `.jscpd.json`） |
| `scripts/check-doc-drift.sh` | 文档漂移检测，默认 warn 模式 |
| `DOC_DRIFT_STRICT=1 scripts/check-doc-drift.sh` | strict 模式，漂移时退出码 1 |

CI 中的 jscpd 已锁定为同一版本（`npx jscpd@5.0.16`）；升级 jscpd 时应同步更新 CI 与本处的版本号，并复测重复度基线。


---

## CI 集成总览

`.github/workflows/ci.yml` 中与本主题相关的检查项全景：

| Job | 检查项 | 实现 | 失败行为 |
|-----|--------|------|---------|
| lint | gofmt | `gofmt -l .` 输出非空即失败 | 阻断 |
| lint | goimports | `goimports -l .`（v0.33.0） | 阻断 |
| lint | 静态检查 | `go vet ./...` | 阻断 |
| lint | 文案格式 | `huacnlee/autocorrect-action@main` | 阻断 |
| lint | 拼写 | `crate-ci/typos@v1.49.1` | 阻断 |
| lint | 文档漂移 | `scripts/check-doc-drift.sh`（`DOC_DRIFT_STRICT: "0"`） | warn 告警，不阻断 |
| duplication | 代码重复度 | `npx jscpd@5.0.16 .`（threshold 5） | 阻断 + Step Summary 报告 |
| build | 编译 | `go build ./...` | 阻断 |
| test | 测试 | `go test -race ./...`（附覆盖率采集） | 阻断 |
| quality-report | 质量报告 | `scripts/quality-report.sh`（sticky 评论） | 不阻断，见下节 |

### CI 质量报告

`quality-report` job 在 PR 的四个门禁 job（lint / build / test / duplication）全部结束后运行（`if: always()`，部分失败也会出报告；push 到 master 不触发）。它把分散在各 job 的质量信号聚合成一条 markdown 评论，发到 PR 内并**持续更新同一条**：

| 指标 | 来源 | 说明 |
|------|------|------|
| 门禁矩阵 | 四个 job 的 result | 每个门禁一行，✅ success / ❌ failure / ⏭ skipped 一目了然 |
| 单元测试覆盖率 | `coverage.out`（test job artifact） | 总覆盖率 + 按包聚合明细表（升序）；**当前为参考值，不设阈值门禁** |
| 代码重复率 | jscpd metrics json（duplication job artifact） | 百分比与 threshold 的对比、clone 数与重复行数 |
| 文档漂移警告数 | lint job 的 `drifts` 输出 | warn 模式计数，按映射核对文档 |
| Eval 状态 | `gh api` 按 head SHA 查 Eval CI run（best-effort） | 结论徽标 + 运行链接；查询失败降级为一行提示，不影响报告 |

更新机制依赖评论开头的 HTML marker（`<!-- harness9-ci-quality-report -->`）：脚本先列出 PR 评论，按 marker 找到既有报告则 PATCH 更新，找不到才 POST 创建——同一个 PR 反复 push 只会有一条报告评论，不会刷屏。

数据管线：test job 把 `coverage.out`、duplication job 把 jscpd metrics json 分别作为 artifact 上传，`quality-report` job 通过 `actions/download-artifact` 拉取后交给 `scripts/quality-report.sh` 渲染。两个产物都已加入 `.gitignore`。报告始终写入 Actions Job Summary（`GITHUB_STEP_SUMMARY`）；对于外部贡献者的 fork PR（GitHub Actions 会将 `GITHUB_TOKEN` 降级为只读权限）或返回 HTTP 403 权限不足的场景，脚本自动跳过 PR 评论并正常退出，避免阻断外部 PR；评论 payload 用 `jq -n --arg` 构造，杜绝注入。

后续演进方向：漂移检测结束 warn 观察期后将 `DOC_DRIFT_STRICT` 反转为 `1`；threshold 随基线下降逐步收紧；覆盖率观察稳定后可评估是否引入阈值。三者都只改配置值，不动结构。
