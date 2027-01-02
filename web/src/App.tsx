import { useState } from "react";
import { ChatView } from "./components/ChatView";
import { Composer } from "./components/Composer";
import { Header } from "./components/Header";
import { ProcessPanel } from "./components/ProcessPanel";
import { useAgentRun } from "./hooks/useAgentRun";

export default function App() {
  const [draft, setDraft] = useState("");
  const { state, send, cancel, reset, retryConnection, dismissError } = useAgentRun();
  const showProcess =
    Boolean(state.runID) || state.timeline.length > 0 || state.tools.length > 0;

  return (
    <div className="app-shell">
      <Header state={state} onReset={() => { setDraft(""); reset(); }} />
      <div className={`app-body ${showProcess ? "" : "app-body-home"}`}>
        <main className="chat-column">
          <ChatView
            state={state}
            onPick={(prompt) => {
              setDraft(prompt);
              document.getElementById("prompt-input")?.focus();
            }}
            onRetry={retryConnection}
            onDismissError={dismissError}
          />
          <Composer value={draft} onChange={setDraft} busy={state.busy} onSend={(prompt) => void send(prompt)} onCancel={() => void cancel()} />
        </main>
        {showProcess ? <ProcessPanel state={state} /> : null}
      </div>
    </div>
  );
}
