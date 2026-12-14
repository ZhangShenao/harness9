import type { AgentState } from "../hooks/useAgentRun";
import type { AgentEventType, TimelineEntry } from "../types";
import { ToolCardView } from "./ToolCardView";

interface Props {
  state: AgentState;
}

const EVENT_LEGEND: AgentEventType[] = [
  "task.started",
  "text.delta",
  "tool.started",
  "tool.completed",
  "model.finished",
  "model.usage",
  "run.completed",
  "run.failed",
  "run.cancelled",
];

const RUN_STATUS_LABEL: Record<string, string> = {
  running: "执行中",
  completed: "已完成",
  failed: "失败",
  cancelled: "已取消",
};

export function ProcessPanel({ state }: Props) {
  const seen = new Set(state.timeline.map((entry) => entry.type));
  const runningTool = state.tools.find((tool) => tool.running);

  return (
    <aside className="process-panel" aria-label="Agent 执行过程">
      <div className="panel-head">
        <div>
          <div className="panel-kicker">LIVE TRACE</div>
          <h2>执行过程</h2>
        </div>
        <span className="panel-count">{state.timeline.length} 条关键事件</span>
      </div>

      <div className="panel-scroll">
        <section className="panel-section">
          <div className="panel-section-title">Run</div>
          <div className="run-meta">
            <div className="run-meta-row">
              <span>run_id</span>
              <code title={state.runID ?? undefined}>
                {state.runID ? shortID(state.runID) : "—"}
              </code>
            </div>
            <div className="run-meta-row">
              <span>状态</span>
              <strong className={`run-status run-${state.runStatus ?? "idle"}`}>
                {state.runStatus ? (RUN_STATUS_LABEL[state.runStatus] ?? state.runStatus) : "未开始"}
              </strong>
            </div>
            <div className="run-meta-row">
              <span>seq_id</span>
              <code title="单次 run 内的事件序号范围；每个新 run 都从 #1 开始">
                {state.firstSeq > 0
                  ? state.firstSeq === state.seq
                    ? `#${state.seq}`
                    : `#${state.firstSeq} → #${state.seq}`
                  : "—"}
              </code>
            </div>
          </div>
        </section>

        <section className="panel-section">
          <div className="panel-section-title">Token 用量</div>
          <div className="usage-grid">
            <div>
              <span>输入</span>
              <strong>{formatNumber(state.usage.inputTokens)}</strong>
            </div>
            <div>
              <span>输出</span>
              <strong>{formatNumber(state.usage.outputTokens)}</strong>
            </div>
            <div>
              <span>累计</span>
              <strong>{formatNumber(state.usage.totalTokens)}</strong>
            </div>
            <div>
              <span>上下文窗口</span>
              <strong>{formatNumber(state.usage.contextWindow)}</strong>
            </div>
          </div>
        </section>

        {state.tools.length > 0 ? (
          <section className="panel-section">
            <div className="panel-section-title">
              工具调用
              {runningTool ? <span className="live-tag">LIVE</span> : null}
            </div>
            <div className="tool-list">
              {state.tools.map((tool) => (
                <ToolCardView key={tool.toolCallId} tool={tool} />
              ))}
            </div>
          </section>
        ) : null}

        <section className="panel-section">
          <div className="panel-section-title">事件时间线</div>
          {state.seq > 0 ? (
            <p className="panel-hint">
              <code>seq_id</code> 是本次 run 内的事件序号（从 #1 开始）。逐 token 的{" "}
              <code>text.delta</code> 直接渲染在对话区，不逐条进入时间线，因此时间线会出现{" "}
              <code>{`#${state.firstSeq} → #${state.seq}`}</code>{" "}
              这样的跳号。
            </p>
          ) : null}
          {state.timeline.length === 0 ? (
            <p className="panel-empty">
              发送任务后，<code>AgentEvent</code> 会按 seq_id 实时出现在这里。
            </p>
          ) : (
            <ol className="timeline">
              {state.timeline.map((entry) => (
                <TimelineItem key={entry.id} entry={entry} />
              ))}
            </ol>
          )}
        </section>

        <section className="panel-section legend-section">
          <div className="panel-section-title">协议事件</div>
          <div className="legend">
            {EVENT_LEGEND.map((type) => (
              <span
                className={`legend-chip ${seen.has(type) ? "is-seen" : ""}`}
                key={type}
              >
                {type}
              </span>
            ))}
          </div>
        </section>
      </div>
    </aside>
  );
}

function TimelineItem({ entry }: { entry: TimelineEntry }) {
  return (
    <li className={`timeline-item tone-${entry.tone}`}>
      <span className="timeline-dot" aria-hidden="true" />
      <div className="timeline-body">
        <div className="timeline-title">
          {entry.title}
          {entry.turn ? <span className="turn-badge">T{entry.turn}</span> : null}
          <span className="seq-badge">#{entry.seq}</span>
        </div>
        {entry.detail ? <div className="timeline-detail">{entry.detail}</div> : null}
      </div>
    </li>
  );
}

function shortID(id: string): string {
  return id.length > 18 ? `${id.slice(0, 10)}…${id.slice(-5)}` : id;
}

function formatNumber(value: number): string {
  if (!value) return "—";
  if (value >= 1_000_000) return `${(value / 1_000_000).toFixed(1)}M`;
  if (value >= 1_000) return `${(value / 1_000).toFixed(1)}k`;
  return String(value);
}
