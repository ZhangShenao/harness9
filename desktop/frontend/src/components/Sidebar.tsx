// Sidebar.tsx — 左栏：会话列表 + 新建任务 + 底部状态（模型/沙箱/设置）。
import { useEffect, useRef, useState } from "react";
import { reportError, useStore } from "../store";

function formatTime(unix: number): string {
  if (!unix) return "";
  const d = new Date(unix * 1000);
  const now = new Date();
  const sameDay = d.toDateString() === now.toDateString();
  const hm = `${String(d.getHours()).padStart(2, "0")}:${String(d.getMinutes()).padStart(2, "0")}`;
  if (sameDay) return hm;
  return `${d.getMonth() + 1}/${d.getDate()} ${hm}`;
}

function sandboxBadge(label: string): { text: string; cls: string } {
  switch (label) {
    case "seatbelt":
      return { text: "Seatbelt 沙箱", cls: "badge-green" };
    case "docker":
      return { text: "Docker 沙箱", cls: "badge-green" };
    case "bwrap":
      return { text: "bubblewrap 沙箱", cls: "badge-green" };
    case "docker-degraded":
    case "bwrap-degraded":
      return { text: "沙箱降级", cls: "badge-red" };
    default:
      return { text: "沙箱关闭", cls: "badge-gray" };
  }
}

export function Sidebar(props: { checks: () => void; guide: () => void; change: () => void; console: () => void }) {
  const [query, setQuery] = useState("");
  const [pending, setPending] = useState<string | null>(null);
  const switching = useStore((s) => s.switching);
  const sessions = useStore((s) => s.sessions);
  const activeId = useStore((s) => s.activeSession?.id);
  const running = useStore((s) => s.running);
  const modelInfo = useStore((s) => s.modelInfo);
  const sandboxLabel = useStore((s) => s.sandboxLabel);
  const degradedReason = useStore((s) => s.degradedReason);
  const workDir = useStore((s) => s.workDir);
  const newSession = useStore((s) => s.newSession);
  const openSession = useStore((s) => s.openSession);
  const deleteSession = useStore((s) => s.deleteSession);
  const renameSession = useStore((s) => s.renameSession);
  const setSettingsOpen = useStore((s) => s.setSettingsOpen);
  const blocked = running || switching;
  const filtered = sessions.filter((s) => (s.title || "新会话").toLowerCase().includes(query.trim().toLowerCase()));

  const [editingId, setEditingId] = useState<string | null>(null);
  const [editText, setEditText] = useState("");
  const editRef = useRef<HTMLInputElement>(null);

  useEffect(() => {
    if (editingId) editRef.current?.focus();
  }, [editingId]);

  const badge = sandboxBadge(sandboxLabel);
  const shortDir = workDir.split("/").filter(Boolean).slice(-2).join("/");

  return (
    <aside className="sidebar">
      <div className="sidebar-head">
        <div className="logo-row">
          <span className="logo-dot" />
          <span className="logo-text">harness9</span>
        </div>
        <button className="btn btn-primary btn-block" disabled={blocked} title="⌘N" onClick={() => { setQuery(""); void newSession(); }}>
          ＋ 新建任务
        </button>
        <button className="btn dir-row" disabled={blocked} title={workDir} onClick={props.change}>切换项目 · {shortDir}</button>
        <input id="session-filter" className="input" type="search" placeholder="搜索会话标题 ⌘K" value={query} onChange={(e) => setQuery(e.target.value)} />
      </div>

      <div className="session-list">
        {filtered.map((sess) => (
          <div
            key={sess.id}
            className={`session-item ${sess.id === activeId ? "active" : ""}`}
            tabIndex={blocked ? -1 : 0}
            onKeyDown={(e) => { if (e.key === "Enter" && e.target === e.currentTarget) void openSession(sess.id); }}
            onClick={() => !blocked && openSession(sess.id)}
          >
            {editingId === sess.id ? (
              <input
                ref={editRef}
                className="rename-input"
                value={editText}
                onChange={(e) => setEditText(e.target.value)}
                onBlur={() => {
                  if (editText.trim()) renameSession(sess.id, editText.trim()).catch(reportError);
                  setEditingId(null);
                }}
                onKeyDown={(e) => {
                  if (e.key === "Enter") (e.target as HTMLInputElement).blur();
                  if (e.key === "Escape") setEditingId(null);
                }}
                onClick={(e) => e.stopPropagation()}
              />
            ) : (
              <>
                <div className="session-title">
                  {sess.title || "新会话"}
                  {sess.id === activeId && running && <span className="pulse-dot" />}
                </div>
                <div className="session-meta">
                  <span>{formatTime(sess.updated_at)}</span>
                  <span>{sess.msg_count} 条</span>
                  <button
                    className="icon-btn"
                    title="重命名"
                    onClick={(e) => {
                      e.stopPropagation();
                      setEditingId(sess.id);
                      setEditText(sess.title);
                    }}
                  >
                    ✎
                  </button>
                  <button
                    className="icon-btn"
                    title="删除" disabled={blocked}
                    onClick={(e) => {
                      e.stopPropagation();
                      setPending(sess.id);
                    }}
                  >
                    ×
                  </button>
                </div>
              </>
            )}
          </div>
        ))}
        {filtered.length === 0 && <div className="dim small pad8">没有匹配的会话</div>}
        {pending && <div className="modal-mask" role="alertdialog" aria-label="删除会话">
          <div className="settings-card">
            <h3>删除「{sessions.find((s) => s.id === pending)?.title || "新会话"}」？</h3>
            <p className="dim pad8">会话历史和计划将被永久删除，工作目录中的修改会保留。</p>
            <div className="settings-actions">
              <button className="btn" autoFocus onClick={() => setPending(null)}>取消</button>
              <button className="btn btn-danger" disabled={blocked} onClick={() => {
                deleteSession(pending).catch(reportError);
                setPending(null);
              }}>确认删除</button>
            </div>
          </div>
        </div>}
      </div>

      <div className="sidebar-foot">
        {degradedReason && <div className="degraded-tip" title={degradedReason}>⚠ {degradedReason}</div>}
        <div className="status-row">
          <span className={`badge ${badge.cls}`}>{badge.text}</span>
          <span className="dim small" title={modelInfo.model}>
            {modelInfo.model}
          </span>
        </div>
        <div className="start-links">
          <button className="btn btn-block" title="⌘⇧S" onClick={props.console}>SSE 控制台</button>
          <button className="btn" disabled={blocked} onClick={props.checks}>开发与评测</button>
        </div>
        <div className="start-links">
          <button className="btn btn-ghost" onClick={props.guide}>离线指南</button>
          <button className="btn btn-ghost" onClick={() => setSettingsOpen(true)}>设置 ⌘,</button>
        </div>
      </div>
    </aside>
  );
}
