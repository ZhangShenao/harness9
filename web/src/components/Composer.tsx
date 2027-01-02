import { useEffect, useRef } from "react";

interface Props {
  value: string;
  onChange: (value: string) => void;
  busy: boolean;
  onSend: (prompt: string) => void;
  onCancel: () => void;
}

export function Composer({ value, onChange: setValue, busy, onSend, onCancel }: Props) {
  const textareaRef = useRef<HTMLTextAreaElement>(null);

  useEffect(() => {
    const el = textareaRef.current;
    if (!el) return;
    el.style.height = "0px";
    el.style.height = `${Math.min(el.scrollHeight, 220)}px`;
  }, [value]);

  const submit = () => {
    const prompt = value.trim();
    if (!prompt || busy) return;
    setValue("");
    onSend(prompt);
  };

  return (
    <div className="composer">
      <div className="composer-inner">
        <label className="sr-only" htmlFor="prompt-input">
          向 Agent 发送消息
        </label>
        <textarea
          id="prompt-input"
          ref={textareaRef}
          className="composer-input"
          value={value}
          rows={1}
          placeholder={busy ? "Agent 正在执行，可输入下一条消息…" : "描述任务，Enter 发送 · Shift+Enter 换行"}
          onChange={(event) => setValue(event.target.value)}
          onKeyDown={(event) => {
            if (event.key === "Enter" && !event.shiftKey && !event.nativeEvent.isComposing && event.keyCode !== 229) {
              event.preventDefault();
              submit();
            }
          }}
        />
        <div className="composer-actions">
          <span className="composer-hint">
            {busy ? (
              <>
                <span className="spinner" aria-hidden="true" />
                事件流进行中
              </>
            ) : (
              <>Enter 发送 · Shift+Enter 换行</>
            )}
          </span>
          {busy ? (
            <button type="button" className="cancel-button" onClick={onCancel}>
              停止任务
            </button>
          ) : null}
          <button
            type="button"
            className="send-button"
            onClick={submit}
            disabled={busy || !value.trim()}
            aria-label="发送"
          >
            <span>发送</span>
            <svg viewBox="0 0 20 20" aria-hidden="true">
              <path d="M3.5 10h12M11 5.5 15.5 10 11 14.5" />
            </svg>
          </button>
        </div>
      </div>
      <div className="composer-foot">
        <span>HTTP / SSE · Bash 使用宿主机环境</span>
        {busy ? <span className="foot-live">AI 正在操作你的工作目录</span> : null}
      </div>
    </div>
  );
}
