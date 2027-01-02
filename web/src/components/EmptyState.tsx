import type { AgentState } from "../hooks/useAgentRun";

interface Props {
  state: AgentState;
  onPick: (prompt: string) => void;
}

const suggestions = [
  "列出项目入口和测试命令，先不要修改文件。",
  "检查当前 Git 变更，标明需要补测试的地方。",
  "定位一个失败的测试，先解释原因，再给出最小修改建议。",
];

export function EmptyState({ state, onPick }: Props) {
  const demo = state.info?.provider === "mock";
  return (
    <section className="home">
      <div className="home-hero">
        <div className="eyebrow"><span className="eyebrow-line" />{demo ? "MOCK PROVIDER" : "HTTP / SSE"}</div>
        <h1>{demo ? "体验一次事件回放" : "发起一个任务"}</h1>
        <p className="home-lead">
          {demo ? "使用脚本化响应，无需 API Key。发送任意消息，查看事件顺序、工具结果和用量。" :
            "发送后可实时查看工具调用、事件序号和用量。断线后会自动尝试续传，也可以停止任务。"}
        </p>
        {state.info && <div className="context-line">
          <code>{state.info.work_dir}</code>
          <span>{demo ? "演示模式" : "Bash 在宿主机执行，不使用桌面沙箱或审批"}</span>
        </div>}
      </div>
      {state.infoError && <div className="inline-note warn-note" role="alert">
        <strong>无法连接本地服务</strong>
        <span>{state.infoError}。请检查服务和启动链接，或从桌面端重新打开控制台。</span>
      </div>}
      <section className="suggestions home-suggestions">
        <div className="suggestions-title">选择示例填入输入框，确认后发送</div>
        {suggestions.map((prompt) => (
          <button type="button" className="suggestion" key={prompt} onClick={() => onPick(prompt)}>
            <span className="suggestion-arrow" aria-hidden="true">↘</span>{prompt}
          </button>
        ))}
      </section>
    </section>
  );
}
