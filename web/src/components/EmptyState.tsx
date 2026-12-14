import type { AgentState } from "../hooks/useAgentRun";

interface Props {
  state: AgentState;
  onPick: (prompt: string) => void;
}

const SUGGESTIONS = [
  "用三句话解释这个仓库的架构，并列出最关键的三个模块。",
  "扫描 internal/ 下的所有 Go 包，总结每个包的职责。",
  "运行 go test ./...，如果有失败请定位并修复。",
];

const PROTOCOLS = [
  {
    method: "POST",
    path: "/runs",
    title: "创建任务",
    desc: "立即返回 run_id，Agent 在后台异步执行。",
  },
  {
    method: "GET",
    path: "/runs/{run_id}/events",
    title: "订阅事件",
    desc: "SSE 实时推送 delta token 与工具过程。",
  },
  {
    method: "POST",
    path: "/runs/{run_id}/cancel",
    title: "取消任务",
    desc: "触发 context 取消，最终事件为 run.cancelled。",
  },
];

export function EmptyState({ state, onPick }: Props) {
  return (
    <section className="empty-state">
      <div className="eyebrow">
        <span className="eyebrow-line" />
        FRONTEND / BACKEND DECOUPLED
      </div>
      <h1>
        让 Agent 的每一步
        <br />
        都变成可见的事件流
      </h1>
      <p className="empty-lead">
        Create → Subscribe → Cancel。客户端只依赖标准 SSE 协议，后端按{" "}
        <code>AgentEvent</code> 调度执行；token 通过 requestAnimationFrame
        合批渲染，断线后按 <code>seq_id</code> 精确续传。
      </p>

      <div className="protocol-grid">
        {PROTOCOLS.map((item) => (
          <div className="protocol-card" key={item.path}>
            <div className="protocol-top">
              <span className={`method method-${item.method.toLowerCase()}`}>
                {item.method}
              </span>
              <span className="protocol-title">{item.title}</span>
            </div>
            <code className="protocol-path">{item.path}</code>
            <p>{item.desc}</p>
          </div>
        ))}
      </div>

      <div className="feature-row" aria-label="客户端能力">
        <span>EventSource</span>
        <span>seq_id 去重</span>
        <span>rAF 合批</span>
        <span>指数退避重连</span>
        <span>Last-Event-ID 续传</span>
      </div>

      {state.infoError ? (
        <div className="inline-note warn-note">
          {state.infoError}
          <span>
            启动方式：<code>go run ./cmd/harness9-server</code>
          </span>
        </div>
      ) : null}

      <div className="suggestions">
        <div className="suggestions-title">试试这样开始</div>
        {SUGGESTIONS.map((prompt) => (
          <button
            type="button"
            className="suggestion"
            key={prompt}
            onClick={() => onPick(prompt)}
          >
            <span className="suggestion-arrow">↗</span>
            {prompt}
          </button>
        ))}
      </div>
    </section>
  );
}
