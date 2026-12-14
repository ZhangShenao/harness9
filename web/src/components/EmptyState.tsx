import type { AgentState } from "../hooks/useAgentRun";

interface Props {
  state: AgentState;
  onPick: (prompt: string) => void;
}

type CapabilityIconName = "plan" | "tools" | "agents" | "memory" | "shield" | "trace";

const DEFAULT_PROMPT =
  "分析当前仓库的架构，指出三个最值得改进的问题，并给出可执行的修复建议。";

const CAPABILITIES: Array<{
  icon: CapabilityIconName;
  title: string;
  desc: string;
}> = [
  {
    icon: "plan",
    title: "自主规划",
    desc: "把复杂目标拆成可执行步骤，按计划推进并持续校验。",
  },
  {
    icon: "tools",
    title: "真实动手",
    desc: "读写文件、运行命令、联网检索，不停留在“给建议”。",
  },
  {
    icon: "agents",
    title: "子代理并行",
    desc: "把独立子任务交给隔离子代理，汇总结论而不污染上下文。",
  },
  {
    icon: "memory",
    title: "长期记忆",
    desc: "跨会话记住项目知识、偏好与关键决策。",
  },
  {
    icon: "shield",
    title: "安全隔离",
    desc: "Seatbelt / Docker 沙箱，让自主执行有边界。",
  },
  {
    icon: "trace",
    title: "可观测 & 评估",
    desc: "全链路追踪与可回归的黄金数据集，持续验证 Agent 行为。",
  },
];

const WORKFLOW = [
  {
    step: "01",
    title: "理解目标",
    desc: "读取上下文、拆解任务，必要时先制定执行计划。",
  },
  {
    step: "02",
    title: "调用工具",
    desc: "写代码、跑命令、查资料，把每一步结果变成下一步依据。",
  },
  {
    step: "03",
    title: "验证交付",
    desc: "运行测试、检查边界，用可验证的结果收尾而不是猜测。",
  },
];

const SUGGESTIONS = [
  "分析当前仓库的架构，指出三个最值得改进的问题。",
  "修复一个失败的测试，并运行完整测试验证。",
  "调研一个技术主题，整理成带引用的 Markdown 报告。",
];

export function EmptyState({ state, onPick }: Props) {
  return (
    <section className="home">
      <div className="home-top">
        <div className="home-hero">
          <div className="eyebrow">
            <span className="eyebrow-line" />
            GENERAL-PURPOSE AI AGENT
          </div>
          <h1>
            让 AI 真正完成工作
            <br />
            <span className="hero-gradient">而不只是回答问题</span>
          </h1>
          <p className="home-lead">
            harness9 是一个能自主规划、调用工具、验证结果的通用 AI Agent 框架。
            从读写代码、运行命令到检索资料、并行委派子代理，它可以在安全沙箱中走完
            “理解 → 执行 → 验证 → 交付”的完整闭环。
          </p>
          <div className="home-actions">
            <button
              type="button"
              className="home-cta"
              onClick={() => document.getElementById("prompt-input")?.focus()}
            >
              开始一个任务 <span aria-hidden="true">→</span>
            </button>
            <div className="home-meta">
              <span>本地优先</span>
              <span>工具执行</span>
              <span>安全沙箱</span>
            </div>
          </div>
        </div>

        <div className="capability-grid" aria-label="harness9 核心能力">
          {CAPABILITIES.map((capability) => (
            <article className="capability-card" key={capability.title}>
              <span className={`capability-icon icon-${capability.icon}`}>
                <CapabilityIcon name={capability.icon} />
              </span>
              <div>
                <h3>{capability.title}</h3>
                <p>{capability.desc}</p>
              </div>
            </article>
          ))}
        </div>
      </div>

      <section className="home-workflow">
        <div className="workflow-head">
          <div className="eyebrow">
            <span className="eyebrow-line" />
            HOW IT WORKS
          </div>
          <h2>从目标到交付，Agent 自己推进</h2>
        </div>
        <div className="workflow-steps">
          {WORKFLOW.map((item) => (
            <div className="workflow-step" key={item.step}>
              <span className="workflow-step-number">{item.step}</span>
              <strong>{item.title}</strong>
              <p>{item.desc}</p>
            </div>
          ))}
        </div>
      </section>

      {state.infoError ? (
        <div className="inline-note warn-note">
          <strong>本地 Agent 服务未就绪</strong>
          <span>
            {state.infoError}
            <br />
            启动服务后即可使用：<code>go run ./cmd/harness9-server</code>
          </span>
        </div>
      ) : null}

      <section className="suggestions home-suggestions">
        <div className="suggestions-title">从一个真实任务开始</div>
        {SUGGESTIONS.map((prompt) => (
          <button
            type="button"
            className="suggestion"
            key={prompt}
            onClick={() => onPick(prompt)}
          >
            <span className="suggestion-arrow" aria-hidden="true">
              ↗
            </span>
            {prompt}
          </button>
        ))}
        <button
          type="button"
          className="suggestion suggestion-featured"
          onClick={() => onPick(DEFAULT_PROMPT)}
        >
          <span className="suggestion-arrow" aria-hidden="true">
            ✦
          </span>
          推荐：先让 harness9 体检当前仓库
        </button>
      </section>
    </section>
  );
}

function CapabilityIcon({ name }: { name: CapabilityIconName }) {
  const common = {
    width: 20,
    height: 20,
    viewBox: "0 0 24 24",
    fill: "none",
    stroke: "currentColor",
    strokeWidth: 1.7,
    strokeLinecap: "round" as const,
    strokeLinejoin: "round" as const,
    "aria-hidden": true,
  };

  switch (name) {
    case "plan":
      return (
        <svg {...common}>
          <path d="M9 6h11M9 12h11M9 18h11" />
          <circle cx="4.5" cy="6" r="1.3" />
          <circle cx="4.5" cy="12" r="1.3" />
          <circle cx="4.5" cy="18" r="1.3" />
        </svg>
      );
    case "tools":
      return (
        <svg {...common}>
          <path d="M4 6l4 4-4 4M11 17h9" />
        </svg>
      );
    case "agents":
      return (
        <svg {...common}>
          <circle cx="6" cy="6" r="2.2" />
          <circle cx="18" cy="6" r="2.2" />
          <circle cx="12" cy="18" r="2.2" />
          <path d="M8 7.2l3 9M16 7.2l-3 9" />
        </svg>
      );
    case "memory":
      return (
        <svg {...common}>
          <path d="M4 7h16M4 12h16M4 17h16" />
          <path d="M7 4.5v15M17 4.5v15" opacity=".45" />
        </svg>
      );
    case "shield":
      return (
        <svg {...common}>
          <path d="M12 3l7 3v5.2c0 4.4-2.9 7.4-7 9.3-4.1-1.9-7-4.9-7-9.3V6l7-3z" />
          <path d="M9 12l2 2 4-4" />
        </svg>
      );
    case "trace":
      return (
        <svg {...common}>
          <path d="M4 19V5M4 19h16" />
          <path d="M7 15l4-5 3 3 5-7" />
        </svg>
      );
  }
}
