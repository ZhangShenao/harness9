import type { ToolCard } from "../types";

interface Props {
  tool: ToolCard;
}

export function ToolCardView({ tool }: Props) {
  return (
    <article
      className={`tool-card ${tool.running ? "is-running" : ""} ${
        tool.isError ? "is-error" : ""
      }`}
    >
      <div className="tool-head">
        <span className="tool-icon" aria-hidden="true">
          {tool.isError ? "!" : tool.running ? "···" : "✓"}
        </span>
        <span className="tool-name">{tool.name}</span>
        <span className="tool-state">
          {tool.running
            ? "执行中"
            : tool.isError
              ? "失败"
              : tool.durationMs
                ? `${tool.durationMs}ms`
                : "完成"}
        </span>
      </div>
      {tool.argumentsText ? (
        <details className="tool-details">
          <summary>参数</summary>
          <pre>{tool.argumentsText}</pre>
        </details>
      ) : null}
      {tool.output ? (
        <details className="tool-details" open={tool.isError}>
          <summary>
            输出 · {tool.output.length.toLocaleString()} 字符
          </summary>
          <pre>{tool.output}</pre>
        </details>
      ) : null}
    </article>
  );
}
