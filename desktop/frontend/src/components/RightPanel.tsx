// RightPanel.tsx — 右侧审查面板：计划、变更、工具及长期记忆。
// diff 按 "diff --git" 切分为每文件折叠块，+/- 行着色。
import { useEffect, useMemo, useState } from "react";
import { reportError, useStore } from "../store";

const statusIcon: Record<string, string> = {
  pending: "○",
  in_progress: "◐",
  completed: "●",
  cancelled: "⊘",
};

function PlanTab() {
  const plan = useStore((s) => s.plan);
  if (plan.length === 0) {
    return <div className="dim small pad8">尚无计划。Agent 处理复杂任务时会通过 plan_write 生成执行计划。</div>;
  }
  const done = plan.filter((p) => p.status === "completed").length;
  return (
    <div className="plan-list">
      <div className="plan-progress">
        <div className="plan-progress-track">
          <div className="plan-progress-fill" style={{ width: `${(done / plan.length) * 100}%` }} />
        </div>
        <span className="dim small">
          {done}/{plan.length} 完成
        </span>
      </div>
      {plan.map((p) => (
        <div key={p.id} className={`plan-item status-${p.status}`}>
          <span className="plan-icon">{statusIcon[p.status] ?? "○"}</span>
          <span className={p.status === "completed" ? "strike dim" : ""}>{p.content}</span>
        </div>
      ))}
    </div>
  );
}

function DiffTab() {
  const diff = useStore((s) => s.diff);
  const refresh = useStore((s) => s.refreshDiff);
  const [openFiles, setOpenFiles] = useState<Set<string>>(new Set());

  const files = useMemo(() => {
    if (!diff?.patch) return [];
    return diff.patch.split(/^diff --git /m).filter((x) => x.trim()).map((chunk) => {
      const firstLineEnd = chunk.indexOf("\n");
      const header = chunk.slice(0, firstLineEnd);
      const m = header.match(/ b\/(.+)$/);
      return { name: m ? m[1] : header, body: "diff --git " + chunk };
    });
  }, [diff]);

  if (!diff?.is_git_repo) {
    return <div className="dim small pad8">当前工作目录不是 git 仓库，无法生成变更审查。</div>;
  }

  const toggle = (name: string) => {
    setOpenFiles((prev) => {
      const next = new Set(prev);
      if (next.has(name)) next.delete(name);
      else next.add(name);
      return next;
    });
  };

  return (
    <div className="diff-list">
      <div className="diff-head">
        <span className="badge badge-blue">{diff.branch || "detached"}</span>
        <button className="icon-btn" title="刷新" onClick={() => refresh().catch(() => {})}>
          ⟳
        </button>
      </div>
      {!diff.dirty && <div className="dim small pad8">工作区干净，没有未提交变更。</div>}
      {diff.truncated && <div className="dim small pad8">仅预览前 512 KiB。请用 git diff HEAD 查看完整补丁。</div>}
      {diff.stat && <pre className="diff-stat">{diff.stat}</pre>}
      {diff.untracked && diff.untracked.length > 0 && (
        <div className="untracked">
          <div className="dim small">未跟踪文件（{diff.untracked.length}）</div>
          {diff.untracked.map((f) => (
            <div key={f} className="untracked-file">
              ＋ {f}
            </div>
          ))}
        </div>
      )}
      {files.map((f) => (
        <div key={f.name} className="diff-file">
          <div className="diff-file-head" onClick={() => toggle(f.name)}>
            <span>{openFiles.has(f.name) ? "▾" : "▸"}</span>
            <span className="diff-file-name">{f.name}</span>
          </div>
          {openFiles.has(f.name) && (
            <pre className="diff-body">
              {f.body.split("\n").map((line, i) => (
                <div
                  key={i}
                  className={
                    line.startsWith("+") && !line.startsWith("+++")
                      ? "line-add"
                      : line.startsWith("-") && !line.startsWith("---")
                        ? "line-del"
                        : line.startsWith("@@")
                          ? "line-hunk"
                          : ""
                  }
                >
                  {line}
                </div>
              ))}
            </pre>
          )}
        </div>
      ))}
    </div>
  );
}

function Inspector() {
  const skills = useStore((s) => s.skills);
  const label = useStore((s) => s.sandboxLabel);
  const boxes = useStore((s) => s.sandboxStatus);
  const refresh = useStore((s) => s.refreshSandbox);
  const [info, setInfo] = useState<import("../types").RuntimeInfo>();
  const [skill, setSkill] = useState("");
  const [content, setContent] = useState("");

  useEffect(() => {
    let active = true;
    const load = async () => {
      const snapshot = await window.go.main.App.RuntimeInfo();
      if (active) setInfo(snapshot);
    };
    void refresh();
    load().catch(reportError);
    const id = setInterval(() => load().catch(reportError), 3000);
    return () => { active = false; clearInterval(id); };
  }, [refresh]);

  useEffect(() => {
    let active = true;
    setContent("");
    if (skill) window.go.main.App.GetSkillContent(skill).then((text) => {
      if (active) setContent(text);
    }).catch(reportError);
    return () => { active = false; };
  }, [skill]);

  return <div className="inspect">
    <h3>执行环境</h3>
    <p>沙箱 · {label} 权限 · {info?.mode}</p>
    {boxes.map((box, i) => <p className="dim small" key={i}>{box.Image || box.ID} {["准备中", "运行中", "停止中", "已终止", "失败"][box.State ?? 0]}</p>)}
    <h3>工具 · {info?.tools.length ?? 0}</h3>
    <div className="tool-grid">{info?.tools.map((name) => <code key={name}>{name}</code>)}</div>
    <h3>技能 · {skills.length}</h3>
    {skills.length === 0 && <p className="dim">从项目 skills/ 目录加载。</p>}
    {skills.map((name) => <button className="btn" key={name} onClick={() => setSkill(name === skill ? "" : name)}>/{name}</button>)}
    {skill && <>
      <pre>{content}</pre>
      <button className="btn" onClick={() => {
        useStore.getState().setDraft("/" + skill + " " + useStore.getState().draft);
        document.getElementById("task-input")?.focus();
      }}>插入输入框</button>
    </>}
    <h3>MCP 服务</h3>
    {!info?.servers?.length && <p className="dim">尚无服务，配置文件为 .mcp.json。</p>}
    {info?.servers?.map((server) => <details key={server.Name}>
      <summary>{server.Name} · {server.Status} · {server.ToolsLen} 个工具</summary>
      {server.ToolDetails?.map((tool) => <p key={tool.AdapterName}>{tool.AdapterName} · {tool.Description}</p>)}
    </details>)}
    <h3>后台子代理</h3>
    {!info?.tasks?.length && <p className="dim">本次会话尚无后台任务。</p>}
    {info?.tasks?.map((task) => <details key={task.ID}>
      <summary>{task.AgentName} · {["运行中", "完成", "失败"][task.State]} · {task.LogLines} 条记录</summary>
      <p>{task.Prompt}</p>
    </details>)}
  </div>;
}

function MemoryTab() {
  const [entries, setEntries] = useState<import("../types").MemoryEntry[]>([]);
  const [query, setQuery] = useState("");
  useEffect(() => {
    window.go.main.App.Memories().then((items) => setEntries(items ?? [])).catch(reportError);
  }, []);
  const matches = entries.filter((e) => (e.title + " " + e.content).toLowerCase().includes(query.trim().toLowerCase()));
  return <div className="inspect">
    <h3>长期记忆 · {matches.length}</h3>
    <p className="dim small">跨项目共享，按重要度展示前 100 条。</p>
    <input className="input" type="search" placeholder="筛选标题和正文" value={query} onChange={(e) => setQuery(e.target.value)} />
    {matches.map((entry) => <details key={entry.id}>
      <summary>{entry.title || entry.category || entry.id}</summary><pre>{entry.content}</pre>
    </details>)}
    {!matches.length && <p className="dim">暂无匹配的记忆。</p>}
  </div>;
}

const tabs = { plan: "计划", diff: "变更", runtime: "工具", memory: "记忆" };

export function RightPanel() {
  const tab = useStore((s) => s.rightTab);
  const setTab = useStore((s) => s.setRightTab);
  const hasPlan = useStore((s) => s.plan.length > 0);
  const dirty = useStore((s) => s.diff?.dirty);

  useEffect(() => {
    if (hasPlan && !useStore.getState().rightTab) setTab("plan");
  }, [hasPlan, setTab]);

  const buttons = (Object.keys(tabs) as (keyof typeof tabs)[]).map((id) =>
    <button key={id} className={tab ? "right-tab" + (tab === id ? " active" : "") : "rail-btn"}
      onClick={() => setTab(id)}>{tabs[id]}{id === "diff" && dirty && <span className="change-dot" />}</button>);
  if (!tab) return <div className="right-rail">{buttons}</div>;
  return (
    <aside className="right-panel">
      <div className="right-tabs">{buttons}
        <button className="icon-btn right-close" aria-label="收起面板" onClick={() => setTab(null)}>✕</button>
      </div>
      <div className="right-body">
        {tab === "plan" && <PlanTab />}
        {tab === "diff" && <DiffTab />}
        {tab === "runtime" && <Inspector />}
        {tab === "memory" && <MemoryTab />}
      </div>
    </aside>
  );
}
