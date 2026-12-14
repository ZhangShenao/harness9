import type { ReactNode } from "react";

interface Props {
  text: string;
  className?: string;
}

/**
 * 轻量 Markdown 渲染：只处理代码块与行内代码。
 * 不引入第三方 Markdown 依赖，也不使用 innerHTML，避免 XSS 面。
 */
export function MarkdownText({ text, className }: Props) {
  const parts = text.split("```");
  const nodes: ReactNode[] = [];

  parts.forEach((part, index) => {
    if (index % 2 === 1) {
      const newline = part.indexOf("\n");
      const language = newline >= 0 ? part.slice(0, newline).trim() : "";
      const code = newline >= 0 ? part.slice(newline + 1) : part;
      nodes.push(
        <pre className="code-block" key={`code_${index}`}>
          {language ? <span className="code-lang">{language}</span> : null}
          <code>{code.replace(/\n$/, "")}</code>
        </pre>,
      );
      return;
    }
    if (!part) return;
    nodes.push(
      <p className="text-block" key={`text_${index}`}>
        {renderInline(part)}
      </p>,
    );
  });

  return <div className={["markdown", className].filter(Boolean).join(" ")}>{nodes}</div>;
}

function renderInline(text: string): ReactNode[] {
  const pieces = text.split(/(\*\*[^*\n]+\*\*|`[^`\n]+`)/g);
  return pieces.map((piece, index) => {
    if (piece.startsWith("`") && piece.endsWith("`") && piece.length > 2) {
      return (
        <code className="inline-code" key={`inline_${index}`}>
          {piece.slice(1, -1)}
        </code>
      );
    }
    if (piece.startsWith("**") && piece.endsWith("**") && piece.length > 4) {
      return <strong key={`bold_${index}`}>{piece.slice(2, -2)}</strong>;
    }
    return <span key={`span_${index}`}>{piece}</span>;
  });
}
