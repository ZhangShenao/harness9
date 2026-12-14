import type { ChatMessage } from "../types";
import { MarkdownText } from "./MarkdownText";

interface Props {
  message: ChatMessage;
}

const STATUS_TEXT: Record<NonNullable<ChatMessage["status"]>, string> = {
  completed: "",
  cancelled: "已取消",
  failed: "失败",
};

export function MessageBubble({ message }: Props) {
  if (message.role === "user") {
    return (
      <div className="message message-user">
        <div className="user-bubble">{message.content}</div>
      </div>
    );
  }

  const status = message.status ? STATUS_TEXT[message.status] : "";
  return (
    <div className="message message-assistant">
      <div className="avatar" aria-hidden="true">
        H
      </div>
      <div className="message-body">
        {message.thinking ? (
          <details className="thinking-block">
            <summary>
              思考过程 <span>{message.thinking.length.toLocaleString()} 字符</span>
            </summary>
            <pre>{message.thinking}</pre>
          </details>
        ) : null}
        {message.content ? (
          <MarkdownText text={message.content} />
        ) : (
          <p className="muted-text">（没有文本输出）</p>
        )}
        {status ? <div className={`message-status status-${message.status}`}>{status}</div> : null}
      </div>
    </div>
  );
}

interface StreamingProps {
  content: string;
  thinking: string;
  runningTool?: string;
}

export function StreamingBubble({ content, thinking, runningTool }: StreamingProps) {
  return (
    <div className="message message-assistant message-streaming" aria-live="polite">
      <div className="avatar avatar-live" aria-hidden="true">
        H
      </div>
      <div className="message-body">
        {thinking ? (
          <details className="thinking-block" open>
            <summary>
              正在思考 <span>{thinking.length.toLocaleString()} 字符</span>
            </summary>
            <pre>{thinking}</pre>
          </details>
        ) : null}
        {content ? (
          <MarkdownText text={content} />
        ) : !thinking ? (
          <div className="typing">
            <span />
            <span />
            <span />
          </div>
        ) : null}
        {runningTool ? (
          <div className="running-tool">
            <span className="spinner" aria-hidden="true" />
            正在调用 <code>{runningTool}</code>
          </div>
        ) : null}
        <span className="stream-caret" aria-hidden="true" />
      </div>
    </div>
  );
}
