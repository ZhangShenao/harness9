import {
  isValidElement,
  useEffect,
  useRef,
  useState,
  type ReactNode,
} from "react";
import ReactMarkdown, { type Components } from "react-markdown";
import remarkGfm from "remark-gfm";
import { copyMarkdownToClipboard } from "../lib/transcript";

interface Props {
  text: string;
  className?: string;
}

type CopyStatus = "idle" | "copied" | "failed";

const COPY_FEEDBACK_MS = 2000;

/**
 * Returns the plain text of a React node tree, such as the children of a
 * fenced code block's `<code>` element.
 */
export function extractCodeText(node: ReactNode): string {
  if (node === null || node === undefined || typeof node === "boolean") {
    return "";
  }
  if (typeof node === "string" || typeof node === "number") {
    return String(node);
  }
  if (Array.isArray(node)) {
    return node.map(extractCodeText).join("");
  }
  if (isValidElement<{ children?: ReactNode }>(node)) {
    return extractCodeText(node.props.children);
  }
  return "";
}

/**
 * Copies one fenced code block's text and reports the outcome for the button.
 */
export async function copyCode(code: string): Promise<CopyStatus> {
  return (await copyMarkdownToClipboard(code)) ? "copied" : "failed";
}

function CodeBlock({
  language,
  code,
  children,
}: {
  language?: string;
  code: string;
  children: ReactNode;
}) {
  const [copyStatus, setCopyStatus] = useState<CopyStatus>("idle");
  const timerRef = useRef<ReturnType<typeof setTimeout> | null>(null);
  const mountedRef = useRef(true);

  useEffect(() => {
    mountedRef.current = true;
    return () => {
      mountedRef.current = false;
      if (timerRef.current !== null) {
        clearTimeout(timerRef.current);
        timerRef.current = null;
      }
    };
  }, []);

  const handleCopy = async () => {
    const status = await copyCode(code);
    if (!mountedRef.current) return;
    setCopyStatus(status);
    if (timerRef.current !== null) {
      clearTimeout(timerRef.current);
    }
    timerRef.current = setTimeout(() => {
      timerRef.current = null;
      setCopyStatus("idle");
    }, COPY_FEEDBACK_MS);
  };

  const buttonLabel =
    copyStatus === "copied"
      ? "Copied"
      : copyStatus === "failed"
        ? "Copy failed"
        : "Copy";

  return (
    <div className="code-block-wrap">
      <pre className="code-block">
        {language ? <span className="code-lang">{language}</span> : null}
        {children}
      </pre>
      <button
        type="button"
        className="code-copy-button"
        aria-label="Copy code"
        onClick={() => void handleCopy()}
      >
        {buttonLabel}
      </button>
    </div>
  );
}

export const components: Components = {
  pre({ children }) {
    const child = Array.isArray(children) ? children[0] : children;
    const className = isValidElement<{ className?: string }>(child)
      ? (child.props.className ?? "")
      : "";
    const language = /language-([\w-]+)/.exec(className)?.[1];
    return (
      <CodeBlock
        language={language}
        code={extractCodeText(children)}
      >
        {children}
      </CodeBlock>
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
