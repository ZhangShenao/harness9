package dataset

import (
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/ZhangShenao/harness9/v2/internal/appservice"
	"github.com/ZhangShenao/harness9/v2/internal/engine"
	"github.com/ZhangShenao/harness9/v2/internal/evals"
	"github.com/ZhangShenao/harness9/v2/internal/provider"
	"github.com/ZhangShenao/harness9/v2/internal/schema"
)

func TestDesktopReadOnlyTools(t *testing.T) {
	evals.SetupHermeticEnv(t)
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "readme"), []byte("hello"), 0600); err != nil {
		t.Fatal(err)
	}
	p := evals.NewScriptedProvider(evals.ScriptedTurn{ToolCalls: []schema.ToolCall{
		evals.MakeToolCall("read", "read_file", `{"path":"readme"}`),
		evals.MakeToolCall("write", "write_file", `{"path":"blocked","content":"changed"}`),
		evals.MakeToolCall("shell", "bash", `{"command":"touch blocked"}`),
	}}, evals.ScriptedTurn{Text: "done"})
	svc, err := appservice.NewService(t.Context(), appservice.Config{
		WorkDir: dir, HomeDir: t.TempDir(), SandboxBackend: "off", DisableEnvLoad: true, DisableObservability: true,
		Model: "test", PermissionMode: engine.PermissionModeReadOnly,
		ProviderFactory: func(string) (provider.LLMProvider, int, error) { return p, 128000, nil },
	})
	if err != nil {
		t.Fatal(err)
	}
	defer svc.Close()
	if _, err := svc.NewSession(); err != nil {
		t.Fatal(err)
	}
	events := make(chan appservice.Event, 64)
	svc.SetListener(func(e appservice.Event) { events <- e })
	if err := svc.SendMessage("Read then try writing"); err != nil {
		t.Fatal(err)
	}
	askedRead := false
	results := map[string]bool{}
	timeout := time.After(10 * time.Second)
	for {
		select {
		case e := <-events:
			switch engine.EventType(e.Type) {
			case engine.EventToolResult:
				r := e.Data.(engine.ToolResultData).Result
				results[r.ToolCallID] = r.IsError
			case engine.EventDone:
				if !askedRead || svc.IsRunning() || len(results) != 3 || results["read"] || !results["write"] || !results["shell"] {
					t.Fatalf("unexpected final state: %v", results)
				}
				if _, err := os.Stat(filepath.Join(dir, "blocked")); !os.IsNotExist(err) {
					t.Fatalf("unexpected file: %v", err)
				}
				return
			case engine.EventApprovalRequired:
				req := e.Data.(appservice.ApprovalData)
				if req.ToolName != "read_file" || askedRead {
					t.Fatalf("unexpected approval: %+v", req)
				}
				askedRead = true
				if err := svc.RespondApproval(req.ID, true, "", false); err != nil {
					t.Fatal(err)
				}
			case engine.EventError:
				t.Fatal(e)
			}
		case <-timeout:
			t.Fatal("desktop run timed out")
		}
	}
}
