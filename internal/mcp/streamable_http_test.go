package mcp

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"runtime"
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

func TestStreamableHTTP_InitializeListCall(t *testing.T) {
	defer assertNoGoroutineLeak(t)()

	var sawOffer string
	var versionsAfterInit []string
	var mu sync.Mutex

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method == http.MethodDelete {
			w.WriteHeader(http.StatusOK)
			return
		}
		if r.Method != http.MethodPost {
			http.Error(w, "method", http.StatusMethodNotAllowed)
			return
		}
		req := decodeTestRPC(t, r)
		switch req.Method {
		case "initialize":
			var params initializeParams
			if err := json.Unmarshal(req.Params, &params); err != nil {
				t.Errorf("initialize params: %v", err)
			}
			sawOffer = params.ProtocolVersion
			w.Header().Set(headerMCPSessionID, "sess-1")
			writeJSONRPC(w, req.ID, map[string]any{
				"protocolVersion": "2025-06-18",
				"capabilities":    map[string]any{},
				"serverInfo":      map[string]any{"name": "test", "version": "1.0.0"},
			})
		case "notifications/initialized":
			if r.Header.Get(headerMCPSessionID) != "sess-1" {
				t.Errorf("initialized missing session id")
			}
			w.WriteHeader(http.StatusAccepted)
		case "tools/list":
			mu.Lock()
			versionsAfterInit = append(versionsAfterInit, r.Header.Get(headerMCPProtocolVersion))
			mu.Unlock()
			if r.Header.Get(headerMCPSessionID) != "sess-1" {
				t.Errorf("tools/list missing session id")
			}
			writeJSONRPC(w, req.ID, toolsListResult{Tools: []ToolInfo{
				{Name: "echo", Description: "echo", InputSchema: json.RawMessage(`{}`)},
			}})
		case "tools/call":
			mu.Lock()
			versionsAfterInit = append(versionsAfterInit, r.Header.Get(headerMCPProtocolVersion))
			mu.Unlock()
			writeSSE(w, []sseWrite{
				{ID: "1", Data: `{"jsonrpc":"2.0","method":"notifications/progress","params":{"progress":1}}`},
				{ID: "2", Data: mustJSON(rpcResponse{JSONRPC: "2.0", ID: req.ID, Result: json.RawMessage(`{"content":[{"type":"text","text":"pong"}],"isError":false}`)})},
			})
		default:
			http.Error(w, "unknown method", http.StatusBadRequest)
		}
	}))
	defer srv.Close()

	tr := NewStreamableHTTPTransport(srv.URL, nil)
	client := newClient("stream", tr)
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()

	if err := client.Connect(ctx); err != nil {
		t.Fatalf("Connect: %v", err)
	}
	if sawOffer != streamableProtocolVersion {
		t.Errorf("initialize offered %q, want %q (must negotiate, not hardcode 2024-11-05)", sawOffer, streamableProtocolVersion)
	}
	if len(client.Tools) != 1 || client.Tools[0].Name != "echo" {
		t.Fatalf("tools = %+v", client.Tools)
	}

	out, err := client.CallTool(ctx, "echo", json.RawMessage(`{}`))
	if err != nil {
		t.Fatalf("CallTool: %v", err)
	}
	if out != "pong" {
		t.Errorf("CallTool output = %q, want pong", out)
	}
	if err := client.Close(); err != nil {
		t.Fatalf("Close: %v", err)
	}

	mu.Lock()
	defer mu.Unlock()
	if len(versionsAfterInit) == 0 {
		t.Fatal("expected protocol version header on requests after initialize")
	}
	for _, v := range versionsAfterInit {
		if v != "2025-06-18" {
			t.Errorf("MCP-Protocol-Version = %q, want negotiated 2025-06-18", v)
		}
	}
}

func TestStreamableHTTP_ResumeToolsCallOnce(t *testing.T) {
	defer assertNoGoroutineLeak(t)()

	var calls atomic.Int32
	var callID atomic.Int64
	var resumeWith atomic.Value

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.Method {
		case http.MethodDelete:
			w.WriteHeader(http.StatusOK)
			return
		case http.MethodGet:
			last := r.Header.Get(headerLastEventID)
			resumeWith.Store(last)
			if last != "evt-1" {
				http.Error(w, "bad last event id", http.StatusBadRequest)
				return
			}
			id := callID.Load()
			writeSSE(w, []sseWrite{
				{ID: "evt-2", Data: fmt.Sprintf(`{"jsonrpc":"2.0","id":%d,"result":{"content":[{"type":"text","text":"resumed"}],"isError":false}}`, id)},
			})
			return
		case http.MethodPost:
		default:
			http.Error(w, "method", http.StatusMethodNotAllowed)
			return
		}

		req := decodeTestRPC(t, r)
		switch req.Method {
		case "initialize":
			w.Header().Set(headerMCPSessionID, "sess-resume")
			writeJSONRPC(w, req.ID, map[string]any{"protocolVersion": streamableProtocolVersion})
		case "notifications/initialized":
			w.WriteHeader(http.StatusAccepted)
		case "tools/list":
			writeJSONRPC(w, req.ID, toolsListResult{Tools: []ToolInfo{{Name: "slow", InputSchema: json.RawMessage(`{}`)}}})
		case "tools/call":
			calls.Add(1)
			if req.ID != nil {
				callID.Store(*req.ID)
			}
			// 先发出带 id 的事件，然后在写出 JSON-RPC 响应前中断流。
			writeSSE(w, []sseWrite{
				{ID: "evt-1", Data: `{"jsonrpc":"2.0","method":"notifications/progress","params":{"progress":0.5}}`},
			})
		default:
			if req.ID == nil {
				w.WriteHeader(http.StatusAccepted)
				return
			}
			http.Error(w, "unknown", http.StatusBadRequest)
		}
	}))
	defer srv.Close()

	tr := NewStreamableHTTPTransport(srv.URL, nil)
	client := newClient("stream", tr)
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	if err := client.Connect(ctx); err != nil {
		t.Fatalf("Connect: %v", err)
	}
	defer client.Close()

	out, err := client.CallTool(ctx, "slow", json.RawMessage(`{}`))
	if err != nil {
		t.Fatalf("CallTool after resume: %v", err)
	}
	if out != "resumed" {
		t.Errorf("output = %q, want resumed", out)
	}
	if got := calls.Load(); got != 1 {
		t.Errorf("tools/call handler ran %d times, want 1", got)
	}
	if got, _ := resumeWith.Load().(string); got != "evt-1" {
		t.Errorf("Last-Event-ID = %q, want evt-1", got)
	}
}

func TestStreamableHTTP_CancelUnblocksHandler(t *testing.T) {
	defer assertNoGoroutineLeak(t)()

	started := make(chan struct{})
	finished := make(chan struct{})

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method == http.MethodDelete {
			w.WriteHeader(http.StatusOK)
			return
		}
		req := decodeTestRPC(t, r)
		switch req.Method {
		case "initialize":
			writeJSONRPC(w, req.ID, map[string]any{"protocolVersion": streamableProtocolVersion})
		case "notifications/initialized", "notifications/cancelled":
			w.WriteHeader(http.StatusAccepted)
		case "tools/list":
			writeJSONRPC(w, req.ID, toolsListResult{Tools: []ToolInfo{{Name: "block", InputSchema: json.RawMessage(`{}`)}}})
		case "tools/call":
			close(started)
			<-r.Context().Done()
			close(finished)
		default:
			if req.ID == nil {
				w.WriteHeader(http.StatusAccepted)
				return
			}
			http.Error(w, "unknown", http.StatusBadRequest)
		}
	}))
	defer srv.Close()

	tr := NewStreamableHTTPTransport(srv.URL, nil)
	client := newClient("stream", tr)
	connCtx, connCancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer connCancel()
	if err := client.Connect(connCtx); err != nil {
		t.Fatalf("Connect: %v", err)
	}
	defer client.Close()

	ctx, cancel := context.WithCancel(context.Background())
	errCh := make(chan error, 1)
	go func() {
		_, err := client.CallTool(ctx, "block", json.RawMessage(`{}`))
		errCh <- err
	}()

	select {
	case <-started:
	case <-time.After(2 * time.Second):
		t.Fatal("handler did not start")
	}
	cancel()

	select {
	case <-finished:
	case <-time.After(2 * time.Second):
		t.Fatal("handler did not return after client cancel")
	}
	select {
	case err := <-errCh:
		if err == nil {
			t.Fatal("CallTool should fail after cancel")
		}
	case <-time.After(2 * time.Second):
		t.Fatal("CallTool did not return after cancel")
	}
}

func TestStreamableHTTP_UnsupportedNegotiatedVersion(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		req := decodeTestRPC(t, r)
		if req.Method == "initialize" {
			writeJSONRPC(w, req.ID, map[string]any{"protocolVersion": "2024-11-05"})
			return
		}
		w.WriteHeader(http.StatusAccepted)
	}))
	defer srv.Close()

	tr := NewStreamableHTTPTransport(srv.URL, nil)
	client := newClient("stream", tr)
	err := client.Connect(context.Background())
	if err == nil {
		t.Fatal("expected error when server negotiates unsupported version")
	}
	_ = client.Close()
}

func TestSSEReader_MultilineAndID(t *testing.T) {
	raw := "id: abc\nevent: message\ndata: {\"a\":\ndata: 1}\n\n"
	r := newSSEReader(stringsReader(raw))
	ev, err := r.next()
	if err != nil {
		t.Fatalf("next: %v", err)
	}
	if ev.ID != "abc" {
		t.Errorf("id = %q", ev.ID)
	}
	if ev.Data != "{\"a\":\n1}" {
		t.Errorf("data = %q", ev.Data)
	}
}

type stringReader struct {
	s string
	i int
}

func stringsReader(s string) *stringReader { return &stringReader{s: s} }

func (r *stringReader) Read(p []byte) (int, error) {
	if r.i >= len(r.s) {
		return 0, io.EOF
	}
	n := copy(p, r.s[r.i:])
	r.i += n
	return n, nil
}

type sseWrite struct {
	ID   string
	Data string
}

func writeJSONRPC(w http.ResponseWriter, id *int64, result any) {
	raw, _ := json.Marshal(result)
	resp := rpcResponse{JSONRPC: "2.0", ID: id, Result: raw}
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(resp)
}

func writeSSE(w http.ResponseWriter, events []sseWrite) {
	w.Header().Set("Content-Type", "text/event-stream")
	flusher, _ := w.(http.Flusher)
	for _, ev := range events {
		if ev.ID != "" {
			fmt.Fprintf(w, "id: %s\n", ev.ID)
		}
		fmt.Fprintf(w, "data: %s\n\n", ev.Data)
		if flusher != nil {
			flusher.Flush()
		}
	}
}

func decodeTestRPC(t *testing.T, r *http.Request) rpcRequest {
	t.Helper()
	defer r.Body.Close()
	var req rpcRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		t.Errorf("decode rpc: %v", err)
	}
	return req
}

func mustJSON(v any) string {
	b, err := json.Marshal(v)
	if err != nil {
		panic(err)
	}
	return string(b)
}

func assertNoGoroutineLeak(t *testing.T) func() {
	t.Helper()
	before := runtime.NumGoroutine()
	return func() {
		deadline := time.Now().Add(2 * time.Second)
		for time.Now().Before(deadline) {
			runtime.GC()
			if runtime.NumGoroutine() <= before+3 {
				return
			}
			time.Sleep(20 * time.Millisecond)
		}
		t.Errorf("possible goroutine leak: before=%d after=%d", before, runtime.NumGoroutine())
	}
}
