import { isValidElement } from "react";
import ReactMarkdown, { type Components } from "react-markdown";
import remarkGfm from "remark-gfm";

interface Props {
  text: string;
  className?: string;
}

const components: Components = {
  pre({ children }) {
    const child = Array.isArray(children) ? children[0] : children;
    const className = isValidElement<{ className?: string }>(child)
      ? (child.props.className ?? "")
      : "";
    const language = /language-([\w-]+)/.exec(className)?.[1];
    return (
      <pre className="code-block">
        {language ? <span className="code-lang">{language}</span> : null}
        {children}
      </pre>
    );
  },
  code({ className, children }) {
    return (
      <code className={className ?? "inline-code"}>{children}</code>
    );
  },
  a({ href, children, title }) {
    return (
      <a href={href} title={title} target="_blank" rel="noreferrer noopener">
        {children}
      </a>
    );
  },
  table({ children }) {
    return (
      <div className="table-wrap">
        <table>{children}</table>
      </div>
    );
  },
};

/**
 * Markdown 渲染：使用 react-markdown 输出 React 节点，不开启 raw HTML，
 * 因此不需要 innerHTML，XSS 面保持在 React 的转义/链接策略内。
 */
export function MarkdownText({ text, className }: Props) {
  return (
    <div className={["markdown", className].filter(Boolean).join(" ")}>
      <ReactMarkdown remarkPlugins={[remarkGfm]} components={components}>
        {text}
      </ReactMarkdown>
    </div>
  );
}
