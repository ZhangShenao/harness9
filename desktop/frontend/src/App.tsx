import { useEffect, useState } from "react";
import { reportError, useStore } from "./store";
import { Sidebar } from "./components/Sidebar";
import { Chat } from "./components/Chat";
import { Composer } from "./components/Composer";
import { ApprovalModal } from "./components/ApprovalModal";
import { RightPanel } from "./components/RightPanel";
import { SettingsDialog } from "./components/SettingsDialog";
import { QuitConfirmModal } from "./components/QuitConfirmModal";
import { Welcome } from "./components/Welcome";
import { Checks } from "./components/Checks";
import { Guide } from "./components/Guide";

const app = () => window.go.main.App;

export default function App() {
  const phase = useStore((s) => s.phase);
  const errorMsg = useStore((s) => s.errorMsg);
  const settingsOpen = useStore((s) => s.settingsOpen);
  const hasApprovals = useStore((s) => s.approvals.length > 0);
  const [checks, setChecks] = useState(false);
  const [guide, setGuide] = useState(false);
  const [url, setURL] = useState("");
  const [visible, setVisible] = useState(false);
  const [busy, setBusy] = useState(false);
  const [confirmStop, setConfirmStop] = useState(false);
  const [failed, setFailed] = useState("");
  const [demoMode, setDemoMode] = useState(false);

  async function showConsole(demo = false) {
    setVisible(true);
    if (url || busy) return;
    setDemoMode(demo);
    setBusy(true);
    setFailed("");
    try {
      setURL(await app().StartConsole(demo));
    } catch (e) {
      setFailed(String(e));
    } finally {
      setBusy(false);
    }
  }

  async function stopConsole() {
    await app().StopConsole();
    setURL("");
    setVisible(false);
    setConfirmStop(false);
  }

  useEffect(() => {
    const off = window.runtime.EventsOn("agent:event", useStore.getState().handleEvent);
    const quit = window.runtime.EventsOn("app:quit-requested", () => useStore.getState().setQuitConfirmOpen(true));
    let mounted = true;
    app().Preferences().then(({ settings, permission_modes }) => {
      if (!mounted) return;
      useStore.setState({ settings, permissionModes: permission_modes });
      useStore.getState().setWelcome(settings.recent_workdirs ?? []);
    }).catch((error) => {
      if (!mounted) return;
      reportError(error);
      useStore.getState().setWelcome([]);
    });
    app().ConsoleAutoOpen().then((auto) => {
      if (mounted && auto) void showConsole();
    }).catch(reportError);
    return () => { mounted = false; off(); quit(); };
  }, []);

  useEffect(() => window.runtime.EventsOn("app:console", () => void showConsole(useStore.getState().phase === "welcome")), [url, busy]);

  useEffect(() => {
    if (!url) return;
    let active = true;
    const check = () => app().ConsoleRunning().then((running) => {
      if (!active || running) return;
      setURL("");
      setConfirmStop(false);
      setFailed("SSE 服务已退出。重新启动会创建新的控制台会话。");
    }).catch(reportError);
    const off = window.runtime.EventsOn("app:console-exited", check);
    // Cover exits before the listener mounted and revalidate when returning.
    void check();
    return () => { active = false; off(); };
  }, [url, visible]);

  useEffect(() => {
    const shortcut = (e: KeyboardEvent) => {
      const state = useStore.getState();
      if (checks || state.quitConfirmOpen || state.approvals.length || e.isComposing) return;
      if (e.key === "Escape" && (guide || settingsOpen)) {
        setGuide(false);
        state.setSettingsOpen(false);
        return;
      }
      if (!e.metaKey || visible || guide || settingsOpen || phase !== "ready") return;
      if (e.key === ",") state.setSettingsOpen(true);
      else if (e.key === "n") void state.newSession();
      else if (e.key === "k") document.getElementById("session-filter")?.focus();
      else return;
      e.preventDefault();
    };
    window.addEventListener("keydown", shortcut);
    return () => window.removeEventListener("keydown", shortcut);
  }, [phase, visible, settingsOpen, guide, checks]);

  const openGuide = () => setGuide(true);
  const changeWorkspace = async () => {
    if (url || busy) {
      useStore.getState().setError("切换工作区前，请先在 SSE 控制台停止服务。");
      return;
    }
    useStore.getState().setWelcome((await app().RecentWorkDirs()) ?? []);
  };

  return (
    <>
      <div hidden={checks || guide || visible} style={{ height: "100%" }}>
      {phase === "loading" && <div className="center-screen">正在启动 harness9…</div>}
      {phase === "welcome" && <Welcome guide={openGuide} checks={() => setChecks(true)} demo={() => showConsole(true)} consoleActive={!!url || busy} />}
      {phase === "ready" && (
        <div className="app-layout">
          <Sidebar guide={openGuide} checks={() => setChecks(true)} change={() => changeWorkspace().catch(reportError)} console={() => showConsole()} />
          <main className="main-col"><Chat /><Composer /></main>
          <RightPanel />
        </div>
      )}
      </div>
      {(visible || url) && (
        <section className="surface" hidden={!visible || guide || checks}>
          <header className="surface-head">
            <button className="btn" onClick={() => { setVisible(false); setConfirmStop(false); }}>← 返回</button>
            <strong>SSE 控制台</strong>
            <span className="dim small">独立会话 · Bash 在宿主机执行 · 返回后保留进度</span>
            <div className="spacer" />
            {url && (confirmStop ? <>
              <span>中断任务并清空控制台？</span>
              <button className="btn btn-danger" onClick={() => stopConsole().catch(reportError)}>确认停止</button>
              <button className="btn" onClick={() => setConfirmStop(false)}>取消</button>
            </> : <>
              <button className="btn" onClick={() => app().OpenSSEConsole().catch(reportError)}>浏览器打开 ↗</button>
              <button className="btn btn-danger" onClick={() => setConfirmStop(true)}>停止服务</button>
            </>)}
          </header>
          {url ? <iframe title="harness9 SSE" src={url} sandbox="allow-scripts allow-same-origin allow-downloads" referrerPolicy="no-referrer" /> :
            <div className="console-state" role="status">
              {failed || "正在启动本地服务…"}
              {failed && !busy && <button className="btn btn-primary" onClick={() => showConsole(demoMode)}>重新启动</button>}
            </div>}
        </section>
      )}
      {checks && <Checks close={() => setChecks(false)} />}
      {guide && <Guide close={() => setGuide(false)} />}
      {settingsOpen && <SettingsDialog />}
      {hasApprovals && <ApprovalModal />}
      <QuitConfirmModal />
      {errorMsg && <button className="toast toast-error" role="alert" onClick={useStore.getState().clearError}>{errorMsg} ×</button>}
    </>
  );
}
