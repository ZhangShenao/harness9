import { ChatView } from "./components/ChatView";
import { Composer } from "./components/Composer";
import { Header } from "./components/Header";
import { ProcessPanel } from "./components/ProcessPanel";
import { useAgentRun } from "./hooks/useAgentRun";

export default function App() {
  const { state, send, cancel, reset, retryConnection, dismissError } = useAgentRun();

  return (
    <div className="app-shell">
      <Header state={state} onReset={reset} />
      <div className="app-body">
        <main className="chat-column">
          <ChatView
            state={state}
            onPick={(prompt) => void send(prompt)}
            onRetry={retryConnection}
            onDismissError={dismissError}
          />
          <Composer busy={state.busy} onSend={(prompt) => void send(prompt)} onCancel={() => void cancel()} />
        </main>
        <ProcessPanel state={state} />
      </div>
    </div>
  );
}
