import { useState } from "react";
import { useStore } from "../store";
import orbit from "../../../../docs/assets/harness9-orbit.webp";

interface Props {
  checks: () => void;
  guide: () => void;
  demo: () => void;
  consoleActive: boolean;
}

export function Welcome({ checks, guide, demo, consoleActive }: Props) {
  const recent = useStore((s) => s.recentDirs);
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState("");

  async function open(dir?: string) {
    setBusy(true);
    setError("");
    try {
      const path = dir ?? await window.go.main.App.PickWorkDir();
      if (path) await useStore.getState().initialize(path);
    } catch (e) {
      setError(String(e));
    } finally {
      setBusy(false);
    }
  }

  return (
    <main className="center-screen landing">
      <section className="start-grid">
        <div className="start-intro">
          <img src={orbit} alt="harness9" />
          <h1>打开工作区</h1>
          <p className="dim">在本地项目里发起任务，审批工具调用，逐项检查文件变更。</p>
          <button className="btn btn-primary btn-lg" disabled={busy || consoleActive} onClick={() => open()}>
            {busy ? "正在准备工作区…" : "选择项目文件夹…"}
          </button>
          <div className="start-links">
            <button className="btn btn-ghost" disabled={busy} onClick={demo}>{consoleActive ? "返回 SSE 控制台" : "免密钥体验 SSE"}</button>
            <button className="btn btn-ghost" disabled={busy} onClick={() => useStore.getState().setSettingsOpen(true)}>设置</button>
            <button className="btn btn-ghost" onClick={guide}>离线指南</button>
          </div>
        </div>
        <div className="start-recent">
          <div className="start-links">
            <h2>{recent.length ? "最近打开" : "第一次使用"}</h2>
            <div className="spacer" />
            <button className="btn" disabled={busy} onClick={checks}>开发与评测</button>
          </div>
          {recent.length > 0 && <div className="recent-list">
            {recent.map((path) => <button className="recent-item" key={path} title={path}
              disabled={busy || consoleActive} onClick={() => open(path)}>
              <strong>{path.split("/").pop() || "/"}</strong>
              <span className="dim">{path}</span>
            </button>)}
          </div>}
          {recent.length > 0 && <p className="dim small workspace-tip">仅打开信任的项目。工作台会加载目录中的 .env、项目指令和 MCP 服务。切换项目后请确认执行环境。</p>}
          {!recent.length && <ol>
            <li>在项目的 <code>.env</code> 或启动环境里配置模型和 API Key。</li>
            <li>仅打开信任的目录。工作台会读取项目指令、技能和 MCP 配置。</li>
            <li>发送前检查沙箱和权限状态。默认使用 Docker，启动失败时可能降级为本机执行。</li>
          </ol>}
          {consoleActive && <p className="dim">请先停止 SSE 服务，再打开工作区。</p>}
          {error && <div role="alert" className="error-text">{error}</div>}
        </div>
      </section>
    </main>
  );
}
