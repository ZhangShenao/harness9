# 快速开始

先用无需密钥的本地示例跑通一次任务，再选择 SDK、HTTP 服务或桌面客户端。

使用 Mac 时，可直接从[桌面工作台](desktop-app.md)开始，先在欢迎页免密钥体验 SSE，再选择真实项目。

## 1. 无需密钥的首次运行

使用 Go 1.25.3 或更高版本。首次构建会下载 Go 模块，示例本身使用进程内模拟模型。

```bash
git clone https://github.com/ZhangShenao/harness9.git
cd harness9
go run ./examples/tool-failure
```

遇到除零错误后，模型收到工具反馈，改用有效除数重试。最后一行应为 `run.completed turns=3 output="10 / 2 = 5"`。

![工具失败、修正参数、返回答案](../assets/tool-recovery.svg)

### 试用 Web 控制台

在仓库根目录执行以下命令，用 Node.js 22 构建客户端。打开启动日志里打印的控制台 URL（带 `?token=`）发送一条消息。

```bash
(cd web && npm ci && npm run build)
go run ./cmd/harness9-server --mock --addr 127.0.0.1:8787 --static web/dist
```

模拟模型也会在本地执行 `pwd && ls -la`。用 Ctrl+C 停止服务。要接入真实模型，请按第 2 节配置，然后去掉 `--mock`。服务端在宿主机执行命令，没有桌面端的审批面板。请使用可信工作区并只监听回环地址。`/runs` 与 `/api` 需要启动时打印的 API token；命令行调用请发送 `Authorization: Bearer <token>`。

### 嵌入 Go 应用

在仓库外新建 Go 模块，将下方程序保存为 `main.go`。按第 2 节配置 OpenAI 后执行 `go run .`。

```bash
mkdir hello-harness9 && cd hello-harness9
go mod init example.com/hello-harness9
go get github.com/ZhangShenao/harness9/v2
```

```go
package main

import (
	"context"
	"fmt"
	"log"

	"github.com/ZhangShenao/harness9/v2"
)

func main() {
	p, err := harness9.NewOpenAIProvider("gpt-4o-mini")
	if err != nil {
		log.Fatal(err)
	}
	agent, err := harness9.New(p, harness9.WithMaxTurns(3))
	if err != nil {
		log.Fatal(err)
	}
	res, err := agent.Run(context.Background(), "What does context cancellation do in Go?")
	if err != nil {
		log.Fatal(err)
	}
	fmt.Println(res.Output)
}
```

SDK 默认不启用工具。用 `WithTools` 注册指定函数，或用 `WithDefaultTools(".")` 开启本地文件、命令行和网络工具。连续对话时通过 `history` 传入之前的用户消息和助手回复。参见[可运行示例](https://github.com/ZhangShenao/harness9/blob/master/examples/README.zh-CN.md)。

### 用 Hook 拦截工具调用

实现 `harness9.Hook` 即可在工具执行前后插入中间件，再用 `WithHooks` 注册。`BeforeTool` 可以放行、拒绝或改写调用参数；`AfterTool` 可以检查或改写执行结果。Hook 按注册顺序在工具前执行，在工具后逆序执行（洋葱模型）。

```go
type auditHook struct{}

func (auditHook) BeforeTool(ctx context.Context, call harness9.ToolCall) (harness9.ToolDecision, error) {
	if call.Name == "bash" {
		return harness9.DenyTool("该部署禁用 bash"), nil
	}
	return harness9.AllowTool(), nil
}

func (auditHook) AfterTool(ctx context.Context, call harness9.ToolCall, result harness9.ToolResult) harness9.ToolResult {
	result.Output = strings.TrimSpace(result.Output)
	return result
}

agent, err := harness9.New(p, harness9.WithDefaultTools("."), harness9.WithHooks(auditHook{}))
```

被拒绝的调用不会到达工具本身。模型会收到拒绝原因作为错误观察（Observation），ReAct 循环继续，模型可据此调整。同一 Turn 内并发执行多个工具时 Hook 会被并发调用，实现必须并发安全。

### 构建 macOS 客户端

安装 Xcode 命令行工具和 Node.js 22。从仓库根目录执行以下命令，使用 `desktop/go.mod` 指定的 Wails 版本。

```bash
cd desktop
version="$(go list -m -f '{{.Version}}' github.com/wailsapp/wails/v2)"
go install "github.com/wailsapp/wails/v2/cmd/wails@${version}"
wails build
cd ..
(cd web && npm ci)
./scripts/package-sse-console.sh
open desktop/build/bin/harness9.app
```

## 2. 接入模型

在启动程序的终端中设置环境变量。模型名称须与接口匹配，OpenAI 适配器同时需要密钥和接口地址。

```bash
export OPENAI_API_KEY="<your-key>"
export OPENAI_BASE_URL="https://api.openai.com/v1"
export LLM_MODEL="gpt-4o-mini"
```

上面的程序直接传入模型名称。如需在 Go 中切换网关，导入 `os` 并改用 `harness9.NewProviderFromEnv(os.Getenv("LLM_MODEL"))`。传入空字符串会选择对应服务的默认模型。切换服务时，清除不用的密钥或显式设置 `LLM_PROVIDER`。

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

### 使用 TrustedRouter

[TrustedRouter](https://trustedrouter.com/docs?utm_source=harness9) 是 OpenAI 兼容的模型路由网关，网关运行在可远程证明的机密计算环境中。在[控制台](https://trustedrouter.com/console/api-keys?utm_source=harness9)创建 Key：

```bash
export TRUSTEDROUTER_API_KEY="your-trustedrouter-key"
export LLM_MODEL="deepseek/deepseek-v4-flash"
```

`LLM_MODEL` 可填写[公开模型列表](https://api.trustedrouter.com/v1/models)（无需 Key）中的任意对话模型 ID，例如 `anthropic/claude-sonnet-5.5`、`openai/gpt-5.4-mini`、`google/gemini-3.5-flash` 或 `z-ai/glm-5.3`。使用 TrustedRouter 且未设置 `LLM_MODEL` 时默认 `deepseek/deepseek-v4-flash`；接口地址默认 `https://api.trustedrouter.com/v1`，需要代理地址时可用 `TRUSTEDROUTER_BASE_URL` 覆盖。

仅配置 `TRUSTEDROUTER_API_KEY` 时自动走 TrustedRouter；如果还有其他密钥，请显式设置 `LLM_PROVIDER=trustedrouter`。请求会携带标明应用名称的 `X-Title: harness9` 请求头。

### 使用 MartLLM

[MartLLM](https://martllm.com/docs?ref=agent:harness9) 是 OpenAI 兼容的模型网关：一个 Key 即可调用多家厂商的对话模型（同一个 Key 也可调用图片、视频、音乐与语音模型）。在[控制台](https://martllm.com/signup?ref=agent:harness9&next=/dashboard/keys)创建 Key：

```bash
export MARTLLM_API_KEY="your-martllm-key"
export LLM_MODEL="deepseek/deepseek-v4-flash"
```

`LLM_MODEL` 可填写[公开模型列表](https://api.martllm.com/v1/models)（无需 Key；`supports_tools: true` 的模型支持工具调用）中的任意对话模型 ID，例如 `z-ai/glm-5.3`、`moonshotai/kimi-k3`、`qwen/qwen3.6-plus` 或 `google/gemini-3.5-flash`。使用 MartLLM 且未设置 `LLM_MODEL` 时默认 `deepseek/deepseek-v4-flash`；接口地址默认 `https://api.martllm.com/v1`，需要代理地址时可用 `MARTLLM_BASE_URL` 覆盖。

仅配置 `MARTLLM_API_KEY` 时自动走 MartLLM；如果还有其他密钥，请显式设置 `LLM_PROVIDER=martllm`。请求会携带标明应用名称的 `X-Title: harness9` 请求头。

### 使用 Atlas Cloud

[Atlas Cloud](https://www.atlascloud.ai/docs?utm_source=github&utm_medium=link&utm_campaign=harness9) 是 OpenAI 兼容的模型网关：一个 Key 即可调用多家厂商的对话模型。在[控制台](https://console.atlascloud.ai/api-keys?utm_source=github&utm_medium=link&utm_campaign=harness9)创建 Key：

```bash
export ATLASCLOUD_API_KEY="your-atlascloud-key"
export LLM_MODEL="deepseek-ai/deepseek-v4.1-flash"
```

`LLM_MODEL` 可填写[模型列表](https://api.atlascloud.ai/v1/models)（需要 Key；`tools` 参数为 `true` 的模型支持工具调用）中的任意对话模型 ID，例如 `zai-org/glm-5.3`、`deepseek-ai/deepseek-v4-pro` 或 `moonshotai/kimi-k2.5`。使用 Atlas Cloud 且未设置 `LLM_MODEL` 时默认 `deepseek-ai/deepseek-v4.1-flash`；接口地址默认 `https://api.atlascloud.ai/v1`，需要代理地址时可用 `ATLASCLOUD_BASE_URL` 覆盖。

仅配置 `ATLASCLOUD_API_KEY` 时自动走 Atlas Cloud；如果还有其他密钥，请显式设置 `LLM_PROVIDER=atlascloud`。

### 使用 AI API（aiapi.network）

[AI API（aiapi.network）](https://docs.aiapi.network)是托管的 OpenAI 兼容 API，提供多家厂商的模型。在[密钥页面](https://aiapi.network/keys)创建 Key：

```bash
export LLM_PROVIDER=aiapi-network
export AI_API_KEY="your-ai-api-key"
export LLM_MODEL=deepseek-v4.1-flash
```

`LLM_MODEL` 可填写[模型列表](https://aiapi.network/models)中的任意文本模型 ID，不带 vendor 前缀，例如 `glm-5.3-flash` 或 `gpt-6.1-terra`。使用 AI API 且未设置 `LLM_MODEL` 时默认 `deepseek-v4.1-flash`；接口地址默认 `https://api.aiapi.network/v1`，需要代理地址时可用 `AI_API_BASE_URL` 覆盖。

`AI_API_KEY` 是通用变量名，可能已被其他工具使用，因此 AI API 不会被自动选择：请显式设置 `LLM_PROVIDER=aiapi-network`。

### 使用 Ollama

[Ollama](https://ollama.com) 在本机运行开源模型，并在 `/v1` 下提供兼容 OpenAI 的接口，因此不需要 API Key：

```bash
export LLM_PROVIDER=ollama
export LLM_MODEL=qwen2.5-coder:7b
```

默认接口地址为 `http://localhost:11434/v1`；当 Ollama 运行在远程主机或容器内时，用 `OLLAMA_BASE_URL` 覆盖。由于没有密钥可供探测，Ollama 不会被自动选择，请显式设置 `LLM_PROVIDER=ollama`。首次使用前先执行 `ollama pull qwen2.5-coder:7b` 拉取模型。

Ollama 会根据可用显存决定模型的上下文长度，最小可能只有 4K，而 harness9 按其已知的模型上限规划（例如 `qwen2.5-coder:7b` 为 32K）。因此上下文压缩可能比 Ollama 实际分配的上下文更晚触发。如果发现提示被截断，可在 Ollama 一侧用 `OLLAMA_CONTEXT_LENGTH` 提高（例如 `export OLLAMA_CONTEXT_LENGTH=32768`）。参见 https://docs.ollama.com/context-length。

### 使用 AWS Bedrock

[Amazon Bedrock](https://aws.amazon.com/bedrock/) 通过厂商无关的 [Converse API](https://docs.aws.amazon.com/bedrock/latest/userguide/conversation-inference.html) 提供 Claude、Nova、Llama 等模型。它使用 AWS 凭证（IAM 角色、SigV4 签名）而不是 API Key 认证，因此可以把 LLM 流量留在自己的 AWS 账户内，并支持 VPC 端点：

```bash
export LLM_PROVIDER=bedrock
export AWS_REGION=us-east-1
export AWS_ACCESS_KEY_ID="<your-access-key-id>"
export AWS_SECRET_ACCESS_KEY="<your-secret-access-key>"
export LLM_MODEL=us.anthropic.claude-sonnet-4-6-v1:0
```

凭证来自上面的环境变量，或 `AWS_PROFILE` 指定的共享凭证文件（默认 `default`）；STS 临时凭证还需要 `AWS_SESSION_TOKEN`。适配器不读取 IMDS / ECS / EKS 角色凭证、`credential_process` 或 SSO profile：依赖这些来源时请导出静态凭证。区域依次读取 `AWS_REGION`、`AWS_DEFAULT_REGION`，最后是 profile 中的 `region`。由于没有密钥可供探测，Bedrock 不会被自动选择，请显式设置 `LLM_PROVIDER=bedrock`。

默认接口地址为 `https://bedrock-runtime.<region>.amazonaws.com`，仅在 VPC 端点或代理场景下用 `BEDROCK_BASE_URL` 覆盖。适配器直接用 HTTP 调用 Converse（`/converse`）与 ConverseStream（`/converse-stream`）并自行完成 SigV4 签名，因此不引入 AWS SDK 依赖。模型 ID 与区域、账户相关：可用 `aws bedrock list-foundation-models` 查看，或直接使用 Bedrock 控制台中显示的 inference profile ID。

### 使用 Google Gemini

Gemini 适配器直连 Google 原生 `generateContent` REST 协议，而不是 OpenAI 兼容层：工具结果映射为 `functionResponse` part，`thought` part 转为推理增量。密钥可在 [Google AI Studio](https://aistudio.google.com/apikey) 获取：

```bash
export LLM_PROVIDER=gemini
export GEMINI_API_KEY="<your-gemini-key>"
export LLM_MODEL=gemini-2.5-flash
```

仅配置 `GEMINI_API_KEY` 时，harness9 自动选择 Gemini，默认模型为 `gemini-2.5-flash`。如果还有其他密钥，请显式设置 `LLM_PROVIDER=gemini`。默认接口地址为 `https://generativelanguage.googleapis.com/v1beta`；仅在可信代理场景覆盖 `GEMINI_BASE_URL`。

### Anthropic Messages API

在 Go 中把创建模型服务的那一行改为 `p, err := harness9.NewAnthropicProvider("claude-sonnet-4-6", 4096)`。该适配器需要同时设置下面两个变量。SDK 的 `NewProviderFromEnv` 与独立服务端只选择兼容 OpenAI 的接口。

```bash
export ANTHROPIC_API_KEY="<your-key>"
export ANTHROPIC_BASE_URL="https://api.anthropic.com"
```

### 工作区配置

服务端从 `--workdir` 读取 `.env`，已导出的环境变量优先。SDK 构造函数读取进程环境，如需使用文件，请在应用中先加载。不要把真实密钥提交到版本库。

## 3. 使用桌面客户端

选择项目，发送任务，查看审批提示和文件变更。详见[桌面会话](desktop-app.md)与[命令执行与沙箱](sandbox.md)。

## 4. 基本操作

| 操作 | 说明 |
|------|------|
| 新建对话 | 清空当前会话并停止订阅，开始新任务 |
| 发送 / 停止 | 运行中可停止当前任务，最终事件为 `run.cancelled` |
| 审批 | 高风险工具调用会在桌面工作区弹出审批面板 |
| 执行过程 | 右侧面板展示工具调用、耗时与 token 用量 |
| 会话恢复 | 桌面端从侧栏选择历史会话；Web 控制台通过新建 run 继续任务 |

---

## 5. 配置项目规范（可选）

在桌面工作区的项目根目录放置 `AGENTS.md`，启动时自动注入 System Prompt：

```markdown
# 我的项目规范

## 技术栈
- Go 1.25, PostgreSQL 16

## 编码规范
- 所有函数必须有注释
- 禁止直接操作数据库，必须通过 Repository 层
```

---

## 6. 添加桌面端技能（可选）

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

桌面端的上下文接近模型限制时，运行时可以[压缩长对话](progressive-compactor.md)。执行轨迹会记录压缩事件。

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
检查进程环境中的密钥和接口地址。使用服务端时，还可以通过 `GET /api/info` 确认实际使用的模型和服务。

**Q: 会话数据存在哪里？**
桌面端运行时把会话存在 `~/.harness9/sessions.db`（SQLite），删除该文件会清空这些历史会话。公开 SDK 不会写这个数据库。

**Q: 如何完全清空当前会话？**
点击桌面端「新对话」创建新会话；旧会话数据仍保留，可在侧栏恢复。

**Q: 公开 SDK 或 `harness9-server` 会给 bash 加沙箱吗？**
不会。两者共用 `internal/agentengine`，内置工具（包括 bash）在本地执行。只有 macOS 桌面端在沙箱设置未指定时把 bash 送进 Docker，`SANDBOX_ENABLED=false` 时在本地执行，选中 Seatbelt 时走 `sandbox-exec`。

**Q: Provider 集成和打包写在哪里？**
见 [ECOSYSTEM.zh-CN.md](https://github.com/ZhangShenao/harness9/blob/master/ECOSYSTEM.zh-CN.md)。Provider 适配器是把对应模型 API 接入 harness9，不是生产采用。
