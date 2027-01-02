import { useEffect, useRef, useState } from "react";
import { reportError, useStore } from "../store";
import type { CheckStatus } from "../types";

const actions = {
  test: "Go 测试 · go test ./...",
  vet: "静态检查 · go vet ./...",
  eval: "harness9 离线评估 · internal/evals/dataset",
  benchmark: "SWE-bench · 运行或续跑",
  export: "SWE-bench · 导出提交材料",
};

export function Checks({ close }: { close: () => void }) {
  const app = window.go.main.App;
  const workDir = useStore((s) => s.phase === "ready" ? s.workDir : "");
  const [dir, setDir] = useState(workDir);
  const [kind, setKind] = useState<keyof typeof actions>("test");
  const [dataset, setDataset] = useState("swe-bench-lite.jsonl");
  const [model, setModel] = useState("");
  const [limits, setLimits] = useState({ sample: 1, parallel: 1, timeout: 30 });
  const [status, setStatus] = useState<CheckStatus>();
  const [starting, setStarting] = useState(false);
  const [confirm, setConfirm] = useState(false);
  const output = useRef<HTMLPreElement>(null);
  const busy = starting || !!status?.running;

  useEffect(() => {
    if (!status?.running) return;
    let active = true;
    const timer = setInterval(() => app.CheckStatus().then((next) => {
      if (active) setStatus(next);
    }).catch(reportError), 600);
    return () => { active = false; clearInterval(timer); };
  }, [status?.running, app]);

  useEffect(() => {
    if (output.current) output.current.scrollTop = output.current.scrollHeight;
  }, [status?.output]);

  const start = async () => {
    setStarting(true);
    setConfirm(false);
    try {
      await app.StartCheck({ dir, kind, dataset, model, ...limits });
      setStatus({ running: true, state: "执行中", output: "" });
    } catch (e) {
      setStatus({ running: false, state: "未启动", output: String(e) });
    } finally {
      setStarting(false);
    }
  };

  return <section className="surface">
    <header className="surface-head">
      <button className="btn" disabled={busy} onClick={close}>← 返回</button>
      <strong>开发与评测</strong><span className="dim small">独立进程 · 不使用会话权限或审批</span>
    </header>
    <div className="checks">
      <div className="checks-form">
        <fieldset disabled={busy || confirm}>
          <label className="field">项目目录
            <button className="btn" onClick={() => app.PickWorkDir().then((path) => {
              if (path) { setDir(path); setStatus(undefined); }
            }).catch(reportError)}>{dir || "选择项目文件夹…"}</button>
          </label>
          <label className="field">操作
            <select className="input" value={kind} onChange={(e) => {
              setKind(e.target.value as keyof typeof actions);
              setStatus(undefined);
            }}>
              {Object.entries(actions).map(([id, name]) => <option key={id} value={id}>{name}</option>)}
            </select>
          </label>
          {kind === "benchmark" && <>
            <label className="field">数据集相对路径<input className="input" value={dataset} onChange={(e) => setDataset(e.target.value)} /></label>
            <label className="field">模型<input className="input" value={model} onChange={(e) => setModel(e.target.value)} placeholder="留空使用评测环境配置" /></label>
            <div className="checks-limits">
              {(["sample", "parallel", "timeout"] as const).map((key, i) =>
                <label key={key} className="field">{["每仓样本", "并发数", "分钟 / 样本"][i]}
                  <input className="input" type="number" min={1} value={limits[key]}
                    onChange={(e) => setLimits({ ...limits, [key]: Number(e.target.value) })} />
                </label>)}
            </div>
          </>}
        </fieldset>
        <p className="dim small">{kind === "benchmark"
          ? "需要 Docker 和模型配置。会读取项目 .env，联网并产生模型费用。追加到 swebench-results，跳过已有非空补丁，更新摘要和模型快照。生成补丁不代表评分通过。"
          : kind === "export"
            ? "读取可信的 swebench-results，在项目内新建 swebench-export-* 目录。仅导出本地文件，不上传。"
            : "需要本机安装 Go。测试可在宿主机执行项目代码，请仅在信任的目录运行。离线评估需要 harness9 源码。"}
        </p>
        <div className="settings-actions">
          {busy ? <button disabled={starting} className="btn btn-danger" onClick={() => app.StopCheck().catch(reportError)}>停止运行</button>
            : confirm ? <>
              <button className="btn" onClick={() => setConfirm(false)}>取消</button>
              <button className="btn btn-primary" onClick={start}>{kind === "benchmark" ? "确认费用并运行" : "确认运行"}</button>
            </> : <button className="btn btn-primary" disabled={!dir} onClick={() => setConfirm(true)}>准备运行</button>}
        </div>
      </div>
      <div className="checks-log">
        <strong role="status">{status?.state || "等待运行"}</strong>
        <pre ref={output}>{status?.output || "此处显示最近 64 KiB 的输出。"}</pre>
      </div>
    </div>
  </section>;
}
