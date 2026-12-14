import { useEffect, useRef } from "react";
import type { AgentState } from "../hooks/useAgentRun";
import { EmptyState } from "./EmptyState";
import { MessageBubble, StreamingBubble } from "./MessageBubble";

interface Props {
  state: AgentState;
  onPick: (prompt: string) => void;
  onRetry: () => void;
  onDismissError: () => void;
}

export function ChatView({ state, onPick, onRetry, onDismissError }: Props) {
  const scrollRef = useRef<HTMLDivElement>(null);
  const stickRef = useRef(true);
  const runningTool = state.tools.find((tool) => tool.running)?.name;
  const empty = state.messages.length === 0 && !state.streaming;

  useEffect(() => {
    const el = scrollRef.current;
    if (!el) return;
    // 空状态应始终从顶部开始展示；只有会话已有内容时才自动跟随到底部。
    if (empty) {
      el.scrollTop = 0;
      return;
    }
    if (!stickRef.current) return;
    el.scrollTop = el.scrollHeight;
  }, [empty, state.messages.length, state.streaming?.content, state.streaming?.thinking, state.timeline.length]);

  const handleScroll = () => {
    const el = scrollRef.current;
    if (!el) return;
    const distance = el.scrollHeight - el.scrollTop - el.clientHeight;
    stickRef.current = distance < 120;
  };

  return (
    <div className="chat-scroll" ref={scrollRef} onScroll={handleScroll}>
      <div className="chat-inner">
        {empty ? (
          <EmptyState state={state} onPick={onPick} />
        ) : (
          <div className="message-list">
            {state.messages.map((message) => (
              <MessageBubble key={message.id} message={message} />
            ))}
            {state.streaming ? (
              <StreamingBubble
                content={state.streaming.content}
                thinking={state.streaming.thinking}
                runningTool={runningTool}
              />
            ) : null}
            {state.busy && !state.streaming ? (
              <div className="message message-assistant">
                <div className="avatar avatar-live" aria-hidden="true">
                  H
                </div>
                <div className="message-body">
                  <div className="typing">
                    <span />
                    <span />
                    <span />
                  </div>
                </div>
              </div>
            ) : null}
          </div>
        )}

        {state.error ? (
          <div className="error-banner" role="alert">
            <span className="error-icon" aria-hidden="true">
              !
            </span>
            <div>
              <strong>请求或事件流出错</strong>
              <p>{state.error}</p>
            </div>
            <div className="error-actions">
              {state.runID && state.runStatus === "running" ? (
                <button type="button" className="ghost-button" onClick={onRetry}>
                  重新连接
                </button>
              ) : null}
              <button
                type="button"
                className="icon-button"
                aria-label="关闭错误提示"
                onClick={onDismissError}
              >
                ×
              </button>
            </div>
          </div>
        ) : null}
      </div>
    </div>
  );
}
