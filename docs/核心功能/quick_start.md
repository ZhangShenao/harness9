# harness9 快速启动指南

本文引导你在 5 分钟内完成安装、配置，并运行第一个 harness9 Agent 会话。

从公开 Go SDK 开始：

```bash
go get github.com/ZhangShenao/harness9/v2
```

v2.1.4 的公开 SDK 没有会话持久化选项，也没有工具授权选项。更早的消息通过 `history` 传入。内置工具（包括 bash）在本地执行。示例见 [examples 说明](https://github.com/ZhangShenao/harness9/blob/master/examples/README.zh-CN.md)。

<p align="center">
  <picture>
    <source media="(prefers-color-scheme: dark)" srcset="../assets/harness9-developer-flow-dark.png">
    <img alt="harness9 developer flow" src="../assets/harness9-developer-flow.png" width="100%">
  </picture>
</p>

<p align="center">
  <picture>
    <source media="(prefers-color-scheme: dark)" srcset="../assets/harness9-architecture-dark.png">
    <img alt="harness9 项目架构" src="../assets/harness9-architecture.png" width="100%">
  </picture>
</p>

---

## 1. 安装

### 方式一：公开 Go SDK（推荐）

```go
package main

import (
	"context"
	"fmt"
	"log"

	"github.com/ZhangShenao/harness9/v2"
)

func main() {
	p, err := harness9.NewProviderFromEnv("gpt-4o")
	if err != nil {
		log.Fatal(err)
	}
	agent, err := harness9.New(p, harness9.WithWorkDir("."), harness9.WithDefaultTools("."))
	if err != nil {
		log.Fatal(err)
	}
	res, err := agent.Run(context.Background(), "Summarize go.mod in this repository.")
	if err != nil {
		log.Fatal(err)
	}
	fmt.Println(res.Output)
}
```

### 方式二：macOS 桌面客户端

```bash
git clone https://github.com/ZhangShenao/harness9
cd harness9

# 依赖：Go 1.25+、Node 18+、Xcode CLT、wails CLI
go install github.com/wailsapp/wails/v2/cmd/wails@latest
cd desktop && wails build
open build/bin/harness9.app
```

### 方式三：Web / SSE 控制台

```bash
git clone https://github.com/ZhangShenao/harness9
cd harness9

# 终端 1：后端
go run ./cmd/harness9-server

# 终端 2：Web 客户端
cd web && npm install && npm run dev
```

---

## 2. 配置 API Key

harness9 使用 OpenAI 兼容接口（也支持 Anthropic、OpenRouter 等）。

```bash
export OPENAI_API_KEY="sk-..."
```

建议将上述命令写入 `~/.zshrc` 或 `~/.bashrc`，避免每次重新设置。

### 可选：切换模型

```bash
export LLM_MODEL="openai/gpt-4o"          # 默认：openai/gpt-4o-mini
```

### 可选：使用 OpenRouter 或其他兼容 API

```bash
export OPENAI_BASE_URL="https://openrouter.ai/api/v1"
export OPENAI_API_KEY="<your-openrouter-key>"
export LLM_MODEL="openai/gpt-4o"
```

### 使用 OrcaRouter

[OrcaRouter](https://orcarouter.ai) 是 OpenAI 兼容的模型路由网关，一个 API Key 即可访问多家上游模型（模型名沿用 provider 前缀，如 `openai/gpt-4o-mini`、`deepseek/deepseek-chat`）。支持由 harness9 维护者在 [PR #115](https://github.com/ZhangShenao/harness9/pull/115) 中接入。这是 Provider 集成，不是已公开的合作关系：

```bash
export ORCAROUTER_API_KEY="sk-orca-..."
export LLM_MODEL="openai/gpt-4o-mini"
```

网关地址默认 `https://api.orcarouter.ai/v1`，自建/代理网关时用 `ORCAROUTER_BASE_URL` 覆盖。

当 `OPENAI_API_KEY` 与 `ORCAROUTER_API_KEY` 同时存在时，用 `LLM_PROVIDER` 显式选择：`orcarouter` 或 `openai`；仅配置 OrcaRouter 一个 Key 时自动走 OrcaRouter，无需额外设置。

### 使用 Nodecode

[Nodecode](https://nodecode.ai/zero-data-retention) 是 Foresight Labs（荷兰 / EU）提供的内存零数据留存（ZDR）OpenAI 兼容推理 API（详见 [Cyber v1 文档](https://nodecode.ai/docs/cyber)）。适配器由 [PR #127](https://github.com/ZhangShenao/harness9/pull/127) 贡献，贡献者披露与 Foresight Labs 有所属关系：

```bash
export NODECODE_API_KEY="sk-nc-..."
export LLM_MODEL="nodecode-cyber-v1"
```

接口地址默认 `https://api.nodecode.ai/v1`，未显式设置 `LLM_MODEL` 时自动默认 `nodecode-cyber-v1`；需要代理地址时可用 `NODECODE_BASE_URL` 覆盖。

当同时配置多个 Provider Key 时，用 `LLM_PROVIDER` 显式选择（`nodecode`、`orcarouter` 或 `openai`）；仅配置 `NODECODE_API_KEY` 时自动走 Nodecode，无需额外设置。

### 使用 Atlara

[Atlara](https://atlara.ai) 是 local-first 的 OpenAI 兼容 AI API：一个 Key 即可访问开源模型（DeepSeek、GLM、Qwen）以及 Claude、GPT、Gemini（详见 [API 文档](https://cloud.atlara.ai/docs)；在 [cloud.atlara.ai](https://cloud.atlara.ai) 创建 Key）。适配器由 [PR #128](https://github.com/ZhangShenao/harness9/pull/128) 贡献，贡献者披露在 Atlara 工作：

```bash
export ATLARA_API_KEY="your-atlara-key"
export LLM_MODEL="DeepSeek-V4.1-Flash"
```

接口地址默认 `https://api.atlara.ai/v1`，未显式设置 `LLM_MODEL` 时自动默认 `DeepSeek-V4.1-Flash`；模型 ID 区分大小写（列表见 [atlara.ai/models](https://atlara.ai/models)）。需要代理地址时可用 `ATLARA_BASE_URL` 覆盖。

当同时配置多个 Provider Key 时，用 `LLM_PROVIDER` 显式选择（`atlara`、`nodecode`、`orcarouter` 或 `openai`）；仅配置 `ATLARA_API_KEY` 时自动走 Atlara，无需额外设置。

### 使用 Kunavo

请按 [Kunavo 对话接口文档](https://kunavo.com/zh/docs/chat) 填写完整模型 ID，省略服务商前缀。如果从 `.env.example` 复制了配置，请替换其中的 `LLM_MODEL` 示例值。适配器由 [PR #130](https://github.com/ZhangShenao/harness9/pull/130) 贡献，贡献者披露运营 Kunavo。

```bash
export LLM_PROVIDER=kunavo
export KUNAVO_API_KEY="<your-kunavo-key>"
export LLM_MODEL=claude-haiku-4-5
```

仅配置 `KUNAVO_API_KEY` 时，harness9 自动选择 Kunavo，默认模型为 `claude-haiku-4-5`。如果还有其他密钥，请显式设置 `LLM_PROVIDER=kunavo`。自动选择时 OpenAI 优先，未配置 OpenAI 且存在多个网关密钥时需要明确指定服务商。

默认接口地址为 `https://api.kunavo.com/v1`。仅在使用可信代理时覆盖 `KUNAVO_BASE_URL`。启动服务后，可先用 `GET /api/info` 核对 `provider` 和 `model`。

### 使用 Anthropic

```bash
export ANTHROPIC_API_KEY="sk-ant-..."
export LLM_MODEL="claude-sonnet-4-6"
```

### 使用项目级 `.env` 文件

在项目目录放置 `.env`（**不要提交到 Git**）：

```env
OPENAI_API_KEY=sk-...
LLM_MODEL=openai/gpt-4o-mini
```

> 优先级：`export` 环境变量 > `.env` 文件

---

## 3. 首次运行

### Go SDK

运行方式一里的代码。内置工具在本地执行。若要继续对话，在下一次 `Run` 时通过 `history` 传入更早的消息。

### 桌面客户端

1. 打开 `harness9.app`，选择项目目录作为工作区。
2. 在输入框描述任务并发送，Agent 会自主规划、调用工具并在对话流中展示执行过程。
3. 右侧审批面板会在需要人类确认的高风险操作前暂停。

### Web 控制台

1. 后端默认监听 `127.0.0.1:8787`，也可以显式传入工作目录：

```bash
go run ./cmd/harness9-server --workdir /your/project
```

2. 打开 Vite 输出的本地地址（默认 `http://localhost:5173`），输入任务即可。没有 API Key 时可加 `--mock` 使用确定性 Mock Provider 联调。

---

## 4. 基本操作

| 操作 | 说明 |
|------|------|
| 新建对话 | 清空当前会话并停止订阅，开始新任务 |
| 发送 / 停止 | 运行中可停止当前任务，最终事件为 `run.cancelled` |
| 审批 | 高风险工具调用会在桌面端/控制台弹出审批面板 |
| 执行过程 | 右侧面板展示工具调用、耗时与 token 用量 |
| 会话恢复 | 桌面端从侧栏选择历史会话；Web 控制台通过新建 run 继续任务 |

---

## 5. 配置项目规范（可选）

在项目根目录放置 `AGENTS.md`，启动时自动注入 System Prompt：

```markdown
# 我的项目规范

## 技术栈
- Go 1.25, PostgreSQL 16

## 编码规范
- 所有函数必须有注释
- 禁止直接操作数据库，必须通过 Repository 层
```

---

## 6. 添加 Skills（可选）

在 `skills/<name>/SKILL.md` 下放置 Agent 可按需加载的领域知识：

```bash
mkdir -p skills/refactor-guide
```

```markdown
---
name: refactor-guide
description: Use when refactoring Go code — explains team conventions
---

# 重构规范
1. 先运行 go vet，修复所有 warning
2. 保持函数不超过 50 行
```

---

## 7. 上下文管理

桌面端及相关运行时路径会把会话历史持久化到 `~/.harness9/sessions.db`，桌面端可从侧栏恢复。公开 SDK 不持久化会话：调用方通过 `history` 传入更早的消息。执行过程面板会实时展示 token 用量。

当上下文接近模型限制时，harness9 自动调用 LLM 生成对话摘要（SummarizationCompactor），保留关键信息后继续会话：

压缩记录会通过执行过程事件展示。

---

## 8. Headless / CI 模式

无 GUI 环境可以直接启动 HTTP/SSE 服务，由脚本或 CI 通过 `POST /runs` 创建任务、订阅事件：

```bash
go run ./cmd/harness9-server --workdir /your/project
```

协议与调用示例见 [SSE 协议设计](sse-protocol.md)。

---

## 常见问题

**Q: API Key 不生效？**
确认 `export` 已在当前 shell 中执行，或检查 `.env` 文件是否在正确目录。

**Q: 如何使用 Anthropic Claude 模型？**
设置 `ANTHROPIC_API_KEY` 并将 `LLM_MODEL` 设为 `claude-sonnet-4-6` 等 Claude 模型名称。

**Q: 会话数据存在哪里？**
桌面端运行时把会话存在 `~/.harness9/sessions.db`（SQLite），删除该文件会清空这些历史会话。公开 SDK 不会写这个数据库。

**Q: 如何完全清空当前会话？**
点击桌面端「新对话」创建新会话；旧会话数据仍保留，可在侧栏恢复。

**Q: 公开 SDK 或 `harness9-server` 会给 bash 加沙箱吗？**
不会。两者共用 `internal/agentengine`，内置工具（包括 bash）在本地执行。只有 macOS 桌面端在沙箱设置未指定时把 bash 送进 Docker，`SANDBOX_ENABLED=false` 时在本地执行，选中 Seatbelt 时走 `sandbox-exec`。

**Q: Provider 集成和打包写在哪里？**
见 [ECOSYSTEM.zh-CN.md](https://github.com/ZhangShenao/harness9/blob/master/ECOSYSTEM.zh-CN.md)。Provider 适配器是把对应模型 API 接入 harness9，不是生产采用。
