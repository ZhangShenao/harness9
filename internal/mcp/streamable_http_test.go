package mcp

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"runtime"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

func TestStreamableHTTP_InitializeListCall(t *testing.T) {
	defer assertNoGoroutineLeak(t)()

	var sawOffer string
	var initVersionHeader string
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
			initVersionHeader = r.Header.Get(headerMCPProtocolVersion)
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
	if initVersionHeader != "" {
		t.Errorf("initialize MCP-Protocol-Version = %q, want omitted until negotiation completes", initVersionHeader)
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

func TestStreamableHTTP_ProtocolVersionHeaderAfterInitialize(t *testing.T) {
	defer assertNoGoroutineLeak(t)()

	const negotiated = "2025-06-18"
	var (
		mu             sync.Mutex
		initHeader     string
		initializedHdr string
		listHeader     string
		callHeader     string
		resumeHeader   string
		deleteHeader   string
		callID         atomic.Int64
	)

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.Method {
		case http.MethodDelete:
			mu.Lock()
			deleteHeader = r.Header.Get(headerMCPProtocolVersion)
			mu.Unlock()
			w.WriteHeader(http.StatusOK)
			return
		case http.MethodGet:
			mu.Lock()
			resumeHeader = r.Header.Get(headerMCPProtocolVersion)
			mu.Unlock()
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
			got := r.Header.Get(headerMCPProtocolVersion)
			mu.Lock()
			initHeader = got
			mu.Unlock()
			if got != "" {
				http.Error(w, "MCP-Protocol-Version must be omitted on initialize", http.StatusBadRequest)
				return
			}
			w.Header().Set(headerMCPSessionID, "sess-ver")
			writeJSONRPC(w, req.ID, map[string]any{"protocolVersion": negotiated})
		case "notifications/initialized":
			mu.Lock()
			initializedHdr = r.Header.Get(headerMCPProtocolVersion)
			mu.Unlock()
			w.WriteHeader(http.StatusAccepted)
		case "tools/list":
			mu.Lock()
			listHeader = r.Header.Get(headerMCPProtocolVersion)
			mu.Unlock()
			writeJSONRPC(w, req.ID, toolsListResult{Tools: []ToolInfo{{Name: "slow", InputSchema: json.RawMessage(`{}`)}}})
		case "tools/call":
			mu.Lock()
			callHeader = r.Header.Get(headerMCPProtocolVersion)
			mu.Unlock()
			callID.Store(derefID(req.ID))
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

	out, err := client.CallTool(ctx, "slow", json.RawMessage(`{}`))
	if err != nil {
		t.Fatalf("CallTool: %v", err)
	}
	if out != "resumed" {
		t.Errorf("output = %q, want resumed", out)
	}
	if err := client.Close(); err != nil {
		t.Fatalf("Close: %v", err)
	}

	mu.Lock()
	defer mu.Unlock()
	if initHeader != "" {
		t.Errorf("initialize MCP-Protocol-Version = %q, want omitted", initHeader)
	}
	for _, got := range []struct {
		name string
		val  string
	}{
		{"notifications/initialized", initializedHdr},
		{"tools/list", listHeader},
		{"tools/call", callHeader},
		{"GET resume", resumeHeader},
		{"DELETE", deleteHeader},
	} {
		if got.val != negotiated {
			t.Errorf("%s MCP-Protocol-Version = %q, want negotiated %s", got.name, got.val, negotiated)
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

func TestSSEReader_DiscardIncompleteAtEOF(t *testing.T) {
	raw := "id: evt-1\ndata: {\"jsonrpc\":\"2.0\",\"method\":\"notifications/progress\"}\n\nid: undelivered\n"
	r := newSSEReader(stringsReader(raw))
	ev, err := r.next()
	if err != nil {
		t.Fatalf("first event: %v", err)
	}
	if ev.ID != "evt-1" {
		t.Fatalf("first id = %q, want evt-1", ev.ID)
	}
	_, err = r.next()
	if err != io.EOF {
		t.Fatalf("incomplete event at EOF should be discarded, err=%v", err)
	}
}

func TestStreamableHTTP_RPCErrorDoesNotResume(t *testing.T) {
	defer assertNoGoroutineLeak(t)()

	var gets atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method == http.MethodGet {
			gets.Add(1)
			http.Error(w, "should not resume", http.StatusInternalServerError)
			return
		}
		if r.Method == http.MethodDelete {
			w.WriteHeader(http.StatusOK)
			return
		}
		req := decodeTestRPC(t, r)
		switch req.Method {
		case "initialize":
			writeJSONRPC(w, req.ID, map[string]any{"protocolVersion": streamableProtocolVersion})
		case "notifications/initialized":
			w.WriteHeader(http.StatusAccepted)
		case "tools/list":
			writeJSONRPC(w, req.ID, toolsListResult{Tools: []ToolInfo{{Name: "bad", InputSchema: json.RawMessage(`{}`)}}})
		case "tools/call":
			writeSSE(w, []sseWrite{
				{ID: "err-1", Data: fmt.Sprintf(`{"jsonrpc":"2.0","id":%d,"error":{"code":-32602,"message":"invalid params"}}`, derefID(req.ID))},
			})
		default:
			if req.Method == "" {
				w.WriteHeader(http.StatusAccepted)
				return
			}
			w.WriteHeader(http.StatusAccepted)
		}
	}))
	defer srv.Close()

	tr := NewStreamableHTTPTransport(srv.URL, nil)
	client := newClient("stream", tr)
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()
	if err := client.Connect(ctx); err != nil {
		t.Fatalf("Connect: %v", err)
	}
	defer client.Close()

	_, err := client.CallTool(ctx, "bad", json.RawMessage(`{}`))
	if err == nil {
		t.Fatal("expected JSON-RPC error")
	}
	if !strings.Contains(err.Error(), "-32602") {
		t.Errorf("error = %v, want rpc error -32602", err)
	}
	if gets.Load() != 0 {
		t.Errorf("resume GET count = %d, want 0", gets.Load())
	}
}

func TestStreamableHTTP_HonorsSSERetryDelay(t *testing.T) {
	defer assertNoGoroutineLeak(t)()

	var gets atomic.Int32
	var callID atomic.Int64
	closedAt := atomic.Int64{}

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.Method {
		case http.MethodDelete:
			w.WriteHeader(http.StatusOK)
			return
		case http.MethodGet:
			gets.Add(1)
			if time.Since(time.Unix(0, closedAt.Load())) < 150*time.Millisecond {
				w.Header().Set("Content-Type", "text/event-stream")
				return
			}
			id := callID.Load()
			writeSSE(w, []sseWrite{
				{ID: "evt-2", Data: fmt.Sprintf(`{"jsonrpc":"2.0","id":%d,"result":{"content":[{"type":"text","text":"after-retry"}],"isError":false}}`, id)},
			})
			return
		}

		req := decodeTestRPC(t, r)
		switch req.Method {
		case "initialize":
			writeJSONRPC(w, req.ID, map[string]any{"protocolVersion": streamableProtocolVersion})
		case "notifications/initialized":
			w.WriteHeader(http.StatusAccepted)
		case "tools/list":
			writeJSONRPC(w, req.ID, toolsListResult{Tools: []ToolInfo{{Name: "slow", InputSchema: json.RawMessage(`{}`)}}})
		case "tools/call":
			callID.Store(derefID(req.ID))
			w.Header().Set("Content-Type", "text/event-stream")
			fmt.Fprintf(w, "id: evt-1\nretry: 200\ndata: {\"jsonrpc\":\"2.0\",\"method\":\"notifications/progress\",\"params\":{\"progress\":0.1}}\n\n")
			if f, ok := w.(http.Flusher); ok {
				f.Flush()
			}
			closedAt.Store(time.Now().UnixNano())
		default:
			w.WriteHeader(http.StatusAccepted)
		}
	}))
	defer srv.Close()

	tr := NewStreamableHTTPTransport(srv.URL, nil)
	client := newClient("stream", tr)
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	if err := client.Connect(ctx); err != nil {
		t.Fatalf("Connect: %v", err)
	}
	defer client.Close()

	start := time.Now()
	out, err := client.CallTool(ctx, "slow", json.RawMessage(`{}`))
	if err != nil {
		t.Fatalf("CallTool: %v", err)
	}
	if out != "after-retry" {
		t.Errorf("output = %q, want after-retry", out)
	}
	if time.Since(start) < 150*time.Millisecond {
		t.Errorf("resume returned too quickly (%v); retry delay was not honored", time.Since(start))
	}
	if gets.Load() == 0 {
		t.Fatal("expected at least one resume GET")
	}
	if gets.Load() > 3 {
		t.Errorf("resume GET count = %d, want a small number after honoring retry", gets.Load())
	}
}

func TestStreamableHTTP_CancelDoesNotWaitForCancelledNotify(t *testing.T) {
	defer assertNoGoroutineLeak(t)()

	started := make(chan struct{})
	releaseNotify := make(chan struct{})

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method == http.MethodDelete {
			w.WriteHeader(http.StatusOK)
			return
		}
		req := decodeTestRPC(t, r)
		switch req.Method {
		case "initialize":
			writeJSONRPC(w, req.ID, map[string]any{"protocolVersion": streamableProtocolVersion})
		case "notifications/initialized":
			w.WriteHeader(http.StatusAccepted)
		case "notifications/cancelled":
			select {
			case <-releaseNotify:
			case <-r.Context().Done():
			}
			w.WriteHeader(http.StatusAccepted)
		case "tools/list":
			writeJSONRPC(w, req.ID, toolsListResult{Tools: []ToolInfo{{Name: "block", InputSchema: json.RawMessage(`{}`)}}})
		case "tools/call":
			close(started)
			<-r.Context().Done()
		default:
			w.WriteHeader(http.StatusAccepted)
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
	case err := <-errCh:
		if err == nil {
			t.Fatal("CallTool should fail after cancel")
		}
	case <-time.After(1 * time.Second):
		t.Fatal("CallTool blocked waiting for notifications/cancelled")
	}

	close(releaseNotify)
	if err := client.Close(); err != nil {
		t.Fatalf("Close: %v", err)
	}
}

func TestStreamableHTTP_PingDoesNotCompleteCall(t *testing.T) {
	defer assertNoGoroutineLeak(t)()

	var pingReplies atomic.Int32
	replyCh := make(chan struct{}, 8)

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method == http.MethodDelete {
			w.WriteHeader(http.StatusOK)
			return
		}
		body, err := io.ReadAll(r.Body)
		if err != nil {
			t.Errorf("read body: %v", err)
			return
		}
		var envelope struct {
			Method string          `json:"method"`
			ID     json.RawMessage `json:"id"`
			Result json.RawMessage `json:"result"`
		}
		if err := json.Unmarshal(body, &envelope); err != nil {
			t.Errorf("decode: %v", err)
			return
		}
		if envelope.Method == "" && len(envelope.Result) > 0 {
			pingReplies.Add(1)
			replyCh <- struct{}{}
			w.WriteHeader(http.StatusAccepted)
			return
		}

		var req rpcRequest
		_ = json.Unmarshal(body, &req)
		switch envelope.Method {
		case "initialize":
			writeJSONRPC(w, req.ID, map[string]any{"protocolVersion": streamableProtocolVersion})
		case "notifications/initialized":
			w.WriteHeader(http.StatusAccepted)
		case "tools/list":
			writeJSONRPC(w, req.ID, toolsListResult{Tools: []ToolInfo{{Name: "echo", InputSchema: json.RawMessage(`{}`)}}})
		case "tools/call":
			id := derefID(req.ID)
			w.Header().Set("Content-Type", "text/event-stream")
			flusher, _ := w.(http.Flusher)
			write := func(data string) {
				fmt.Fprintf(w, "data: %s\n\n", data)
				if flusher != nil {
					flusher.Flush()
				}
			}
			write(fmt.Sprintf(`{"jsonrpc":"2.0","id":%d,"method":"ping"}`, id))
			waitPingReply(t, replyCh)
			write(`{"jsonrpc":"2.0","id":99,"method":"ping"}`)
			waitPingReply(t, replyCh)
			write(`{"jsonrpc":"2.0","id":"ping-1","method":"ping"}`)
			waitPingReply(t, replyCh)
			write(fmt.Sprintf(`{"jsonrpc":"2.0","id":%d,"result":{"content":[{"type":"text","text":"pong"}],"isError":false}}`, id))
		default:
			w.WriteHeader(http.StatusAccepted)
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

	out, err := client.CallTool(ctx, "echo", json.RawMessage(`{}`))
	if err != nil {
		t.Fatalf("CallTool: %v", err)
	}
	if out != "pong" {
		t.Errorf("output = %q, want pong", out)
	}
	if pingReplies.Load() != 3 {
		t.Errorf("ping replies = %d, want 3", pingReplies.Load())
	}
}

func TestStreamableHTTP_IncompleteSSEDoesNotAdvanceCursor(t *testing.T) {
	defer assertNoGoroutineLeak(t)()

	var resumeWith atomic.Value
	var callID atomic.Int64

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.Method {
		case http.MethodDelete:
			w.WriteHeader(http.StatusOK)
			return
		case http.MethodGet:
			resumeWith.Store(r.Header.Get(headerLastEventID))
			id := callID.Load()
			writeSSE(w, []sseWrite{
				{ID: "evt-2", Data: fmt.Sprintf(`{"jsonrpc":"2.0","id":%d,"result":{"content":[{"type":"text","text":"resumed"}],"isError":false}}`, id)},
			})
			return
		}

		req := decodeTestRPC(t, r)
		switch req.Method {
		case "initialize":
			writeJSONRPC(w, req.ID, map[string]any{"protocolVersion": streamableProtocolVersion})
		case "notifications/initialized":
			w.WriteHeader(http.StatusAccepted)
		case "tools/list":
			writeJSONRPC(w, req.ID, toolsListResult{Tools: []ToolInfo{{Name: "slow", InputSchema: json.RawMessage(`{}`)}}})
		case "tools/call":
			callID.Store(derefID(req.ID))
			w.Header().Set("Content-Type", "text/event-stream")
			fmt.Fprintf(w, "id: evt-1\ndata: {\"jsonrpc\":\"2.0\",\"method\":\"notifications/progress\",\"params\":{\"progress\":0.5}}\n\n")
			fmt.Fprintf(w, "id: undelivered\n")
			if f, ok := w.(http.Flusher); ok {
				f.Flush()
			}
		default:
			w.WriteHeader(http.StatusAccepted)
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
		t.Fatalf("CallTool: %v", err)
	}
	if out != "resumed" {
		t.Errorf("output = %q, want resumed", out)
	}
	if got, _ := resumeWith.Load().(string); got != "evt-1" {
		t.Errorf("Last-Event-ID = %q, want evt-1", got)
	}
}

func waitPingReply(t *testing.T, replyCh <-chan struct{}) {
	t.Helper()
	select {
	case <-replyCh:
	case <-time.After(2 * time.Second):
		t.Errorf("timed out waiting for ping reply")
	}
}

func derefID(id *int64) int64 {
	if id == nil {
		return 0
	}
	return *id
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
