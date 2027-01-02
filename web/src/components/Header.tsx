import { useEffect, useRef, useState } from "react";
import type { AgentState } from "../hooks/useAgentRun";
import {
  buildTranscriptFilename,
  copyMarkdownToClipboard,
  downloadMarkdownFile,
  formatTranscriptMarkdown,
  hasExportableTranscript,
} from "../lib/transcript";
import type { StreamStatus } from "../types";

type CopyStatus = "idle" | "copied" | "failed";

const COPY_FEEDBACK_MS = 2000;

interface Props {
  state: AgentState;
  onReset: () => void;
}

const STATUS_LABEL: Record<StreamStatus, string> = {
  idle: "待命",
  connecting: "连接中",
  open: "SSE 已连接",
  reconnecting: "重连中",
  closed: "已结束",
  error: "连接失败",
};

const RUN_LABEL: Record<string, string> = {
  running: "执行中",
  completed: "已完成",
  failed: "失败",
  cancelled: "已取消",
};

export function Header({ state, onReset }: Props) {
  const canExport = hasExportableTranscript(state);
  const [copyStatus, setCopyStatus] = useState<CopyStatus>("idle");
  const copyTimerRef = useRef<ReturnType<typeof setTimeout> | null>(null);
  const mountedRef = useRef(true);

  useEffect(() => {
    mountedRef.current = true;
    return () => {
      mountedRef.current = false;
      if (copyTimerRef.current !== null) {
        clearTimeout(copyTimerRef.current);
        copyTimerRef.current = null;
      }
    };
  }, []);

  const handleExport = () => {
    if (!canExport) return;
    const now = new Date();
    const markdown = formatTranscriptMarkdown(state, { exportedAt: now });
    const filename = buildTranscriptFilename(state, now);
    downloadMarkdownFile(filename, markdown);
  };

  const handleCopy = async () => {
    if (!canExport) return;
    const markdown = formatTranscriptMarkdown(state, {
      exportedAt: new Date(),
    });
    const ok = await copyMarkdownToClipboard(markdown);
    if (!mountedRef.current) return;
    setCopyStatus(ok ? "copied" : "failed");
    if (copyTimerRef.current !== null) {
      clearTimeout(copyTimerRef.current);
    }
    copyTimerRef.current = setTimeout(() => {
      copyTimerRef.current = null;
      setCopyStatus("idle");
    }, COPY_FEEDBACK_MS);
  };

  const copyLabel = !canExport
    ? "Copy Markdown"
    : copyStatus === "copied"
      ? "Copied"
      : copyStatus === "failed"
        ? "Copy failed"
        : "Copy Markdown";

  const seqText =
    state.firstSeq > 0
      ? state.firstSeq === state.seq
        ? `seq #${state.seq}`
        : `seq #${state.firstSeq}→#${state.seq}`
      : "seq #0";
  const statusTone =
    state.runStatus === "completed"
      ? "ok"
      : state.runStatus === "failed" || state.streamStatus === "error"
        ? "bad"
        : state.runStatus === "cancelled" ||
            state.streamStatus === "reconnecting" ||
            state.streamStatus === "connecting"
          ? "warn"
          : state.streamStatus === "open"
            ? "ok"
            : "idle";

  // 终态优先展示任务结果（已完成 / 失败 / 已取消），
  // 运行中则同时展示 SSE 连接状态与 run 状态。
  const statusText =
    state.runStatus && state.runStatus !== "running"
      ? (RUN_LABEL[state.runStatus] ?? state.runStatus)
      : state.runStatus === "running"
        ? `${STATUS_LABEL[state.streamStatus]} · 执行中`
        : STATUS_LABEL[state.streamStatus];

  return (
    <header className="app-header">
      <div className="brand">
        <div className="brand-mark" aria-hidden="true">
          H9
        </div>
        <div className="brand-text">
          <div className="brand-title">
            harness9 <span>AI Agent Harness</span>
          </div>
          <div className="brand-sub">本地控制台 · HTTP / SSE</div>
        </div>
      </div>

      <div className="header-meta">
        {state.info ? (
          <span className="meta-chip" title={`Provider: ${state.info.provider}`}>
            {state.info.model || "unknown model"}
          </span>
        ) : null}
        {state.runID || state.seq > 0 ? (
          <span
            className="meta-chip seq-chip"
            title="本次 run 的事件序号区间；每个新 run 都从 #1 开始"
          >
            {seqText}
          </span>
        ) : null}
        <span
          className={`status-pill status-${statusTone}`}
          aria-live="polite"
          title={state.streamDetail || undefined}
        >
          <span className="status-dot" aria-hidden="true" />
          {statusText}
        </span>
        <button
          type="button"
          className="ghost-button"
          onClick={handleExport}
          disabled={!canExport}
          title={
            canExport
              ? "Export session transcript as Markdown"
              : "No transcript data to export yet"
          }
        >
          Export Markdown
        </button>
        <button
          type="button"
          className="ghost-button"
          onClick={() => void handleCopy()}
          disabled={!canExport}
          title={
            canExport
              ? "Copy session transcript as Markdown"
              : "No transcript data to copy yet"
          }
        >
          {copyLabel}
        </button>
        <button
          type="button"
          className="ghost-button"
          disabled={state.busy}
          onClick={onReset}
          title="清空当前会话并停止订阅"
        >
          + 新对话
        </button>
      </div>
      {state.streamStatus === "open" ? (
        <span className="sr-only">SSE 连接已建立</span>
      ) : null}
    </header>
  );
}
