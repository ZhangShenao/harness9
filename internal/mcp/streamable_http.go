package mcp

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strings"
	"sync"
	"sync/atomic"
	"time"
)

const (
	defaultProtocolVersion    = "2024-11-05"
	streamableProtocolVersion = "2025-11-25"
	streamableAccept          = "application/json, text/event-stream"
	streamableMaxResume       = 16
	streamableNotifyTimeout   = 5 * time.Second
	streamableCloseTimeout    = 5 * time.Second
	headerMCPSessionID        = "Mcp-Session-Id"
	headerMCPProtocolVersion  = "MCP-Protocol-Version"
	headerLastEventID         = "Last-Event-ID"
	jsonRPCCancelledMethod    = "notifications/cancelled"
	jsonRPCMethodNotFound     = -32601
)

// protocolVersionTransport 由需要协商 MCP 协议版本的传输实现。
// stdio / 无状态 http 不实现该接口，继续沿用 2024-11-05。
type protocolVersionTransport interface {
	offeredProtocolVersion() string
	applyNegotiatedProtocolVersion(version string) error
}

// rpcCompletedError 表示已经收到匹配的 JSON-RPC 错误响应，请求已结束，不应再恢复 SSE 流。
type rpcCompletedError struct {
	err error
}

func (e *rpcCompletedError) Error() string { return e.err.Error() }
func (e *rpcCompletedError) Unwrap() error { return e.err }

// StreamableHTTPTransport 实现 MCP Streamable HTTP 传输：
// POST JSON-RPC、解析 JSON 或 SSE 响应、跟踪 Mcp-Session-Id，
// 并在 SSE 中断后用 Last-Event-ID 通过 GET 恢复（若服务器支持）。
// 不打开用于非请求通知的长连接 GET 流。
type StreamableHTTPTransport struct {
	url     string
	headers map[string]string
	client  *http.Client
	nextID  atomic.Int64

	mu              sync.Mutex
	sessionID       string
	protocolVersion string
	// negotiated 仅在 initialize 响应带回协议版本后为 true。
	// MCP-Protocol-Version 只在协商完成后发送：initialize 请求本身必须不带该头部，
	// 否则部分服务器会以 HTTP 400 拒绝握手。
	negotiated bool

	lifeCtx    context.Context
	lifeCancel context.CancelFunc
	cancelWG   sync.WaitGroup
}

// NewStreamableHTTPTransport 创建 StreamableHTTPTransport。
func NewStreamableHTTPTransport(url string, headers map[string]string) *StreamableHTTPTransport {
	lifeCtx, lifeCancel := context.WithCancel(context.Background())
	return &StreamableHTTPTransport{
		url:             url,
		headers:         headers,
		client:          &http.Client{},
		protocolVersion: streamableProtocolVersion,
		lifeCtx:         lifeCtx,
		lifeCancel:      lifeCancel,
	}
}

func (t *StreamableHTTPTransport) offeredProtocolVersion() string {
	return streamableProtocolVersion
}

func (t *StreamableHTTPTransport) applyNegotiatedProtocolVersion(version string) error {
	if version == "" {
		version = streamableProtocolVersion
	}
	if !streamableVersionSupported(version) {
		return fmt.Errorf("unsupported protocol version %q", version)
	}
	t.mu.Lock()
	t.protocolVersion = version
	t.negotiated = true
	t.mu.Unlock()
	return nil
}

func streamableVersionSupported(version string) bool {
	switch version {
	case "2025-03-26", "2025-06-18", "2025-11-25", "2026-07-28":
		return true
	default:
		return false
	}
}

// Start 对 Streamable HTTP 无需预建连接。
func (t *StreamableHTTPTransport) Start(_ context.Context) error { return nil }

// Send 发送 JSON-RPC 请求并等待对应响应。SSE 流中断且已收到 event id 时尝试 Last-Event-ID 恢复。
func (t *StreamableHTTPTransport) Send(ctx context.Context, method string, params json.RawMessage) (json.RawMessage, error) {
	id := t.nextID.Add(1)
	req := rpcRequest{
		JSONRPC: "2.0",
		ID:      &id,
		Method:  method,
		Params:  params,
	}
	body, err := json.Marshal(req)
	if err != nil {
		return nil, fmt.Errorf("marshal request: %w", err)
	}

	result, lastEventID, retryMS, err := t.postRPC(ctx, body, id)
	if err == nil {
		return result, nil
	}
	if ctx.Err() != nil {
		t.sendCancelled(id)
		return nil, ctx.Err()
	}
	if isRPCCompleted(err) {
		return nil, err
	}
	if lastEventID == "" {
		return nil, err
	}

	resumed, resumeErr := t.resumeRPC(ctx, id, lastEventID, retryMS)
	if resumeErr != nil {
		if ctx.Err() != nil {
			t.sendCancelled(id)
			return nil, ctx.Err()
		}
		return nil, fmt.Errorf("%v; resume: %w", err, resumeErr)
	}
	return resumed, nil
}

func isRPCCompleted(err error) bool {
	var done *rpcCompletedError
	return errors.As(err, &done)
}

func (t *StreamableHTTPTransport) postRPC(ctx context.Context, body []byte, id int64) (json.RawMessage, string, int, error) {
	httpReq, err := t.newRequest(ctx, http.MethodPost, bytes.NewReader(body))
	if err != nil {
		return nil, "", -1, err
	}
	httpReq.Header.Set("Content-Type", "application/json")
	httpReq.Header.Set("Accept", streamableAccept)

	resp, err := t.client.Do(httpReq)
	if err != nil {
		return nil, "", -1, fmt.Errorf("http post: %w", err)
	}
	defer resp.Body.Close()

	t.captureSessionID(resp)
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		_, _ = io.Copy(io.Discard, io.LimitReader(resp.Body, 4096))
		return nil, "", -1, fmt.Errorf("http post: status %d", resp.StatusCode)
	}

	ct := mediaType(resp.Header.Get("Content-Type"))
	switch ct {
	case "application/json":
		result, decErr := decodeRPCResult(resp.Body, id)
		if decErr != nil {
			return nil, "", -1, &rpcCompletedError{err: decErr}
		}
		return result, "", -1, nil
	case "text/event-stream":
		return t.readSSEUntilResponse(ctx, resp.Body, id)
	default:
		_, _ = io.Copy(io.Discard, io.LimitReader(resp.Body, 4096))
		return nil, "", -1, fmt.Errorf("unexpected content type %q", resp.Header.Get("Content-Type"))
	}
}

func (t *StreamableHTTPTransport) resumeRPC(ctx context.Context, id int64, lastEventID string, retryMS int) (json.RawMessage, error) {
	var lastErr error
	for attempt := 0; attempt < streamableMaxResume; attempt++ {
		if err := waitRetry(ctx, retryMS); err != nil {
			return nil, err
		}
		httpReq, err := t.newRequest(ctx, http.MethodGet, nil)
		if err != nil {
			return nil, err
		}
		httpReq.Header.Set("Accept", "text/event-stream")
		httpReq.Header.Set(headerLastEventID, lastEventID)

		resp, err := t.client.Do(httpReq)
		if err != nil {
			lastErr = fmt.Errorf("http get: %w", err)
			continue
		}

		if resp.StatusCode == http.StatusMethodNotAllowed || resp.StatusCode == http.StatusNotFound {
			resp.Body.Close()
			return nil, fmt.Errorf("server does not support Last-Event-ID resume")
		}
		if resp.StatusCode < 200 || resp.StatusCode >= 300 {
			resp.Body.Close()
			return nil, fmt.Errorf("http get: status %d", resp.StatusCode)
		}
		ct := mediaType(resp.Header.Get("Content-Type"))
		if ct != "text/event-stream" {
			resp.Body.Close()
			return nil, fmt.Errorf("resume unexpected content type %q", resp.Header.Get("Content-Type"))
		}

		result, nextID, nextRetry, sseErr := t.readSSEUntilResponse(ctx, resp.Body, id)
		resp.Body.Close()
		if sseErr == nil {
			return result, nil
		}
		if ctx.Err() != nil {
			return nil, ctx.Err()
		}
		if isRPCCompleted(sseErr) {
			return nil, sseErr
		}
		if nextID != "" {
			lastEventID = nextID
		}
		if nextRetry >= 0 {
			retryMS = nextRetry
		}
		lastErr = sseErr
	}
	if lastErr == nil {
		lastErr = fmt.Errorf("sse resume exhausted")
	}
	return nil, lastErr
}

func waitRetry(ctx context.Context, retryMS int) error {
	if retryMS <= 0 {
		return ctx.Err()
	}
	timer := time.NewTimer(time.Duration(retryMS) * time.Millisecond)
	defer timer.Stop()
	select {
	case <-ctx.Done():
		return ctx.Err()
	case <-timer.C:
		return nil
	}
}

// Notify 通过 HTTP POST 发送 JSON-RPC 通知，期望 202 Accepted。
func (t *StreamableHTTPTransport) Notify(method string, params json.RawMessage) error {
	ctx, cancel := context.WithTimeout(t.lifeContext(), streamableNotifyTimeout)
	defer cancel()
	return t.notify(ctx, method, params)
}

func (t *StreamableHTTPTransport) notify(ctx context.Context, method string, params json.RawMessage) error {
	req := rpcRequest{JSONRPC: "2.0", Method: method, Params: params}
	body, err := json.Marshal(req)
	if err != nil {
		return err
	}
	return t.postMessage(ctx, body)
}

func (t *StreamableHTTPTransport) postMessage(ctx context.Context, body []byte) error {
	httpReq, err := t.newRequest(ctx, http.MethodPost, bytes.NewReader(body))
	if err != nil {
		return err
	}
	httpReq.Header.Set("Content-Type", "application/json")
	httpReq.Header.Set("Accept", streamableAccept)

	resp, err := t.client.Do(httpReq)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	t.captureSessionID(resp)
	_, _ = io.Copy(io.Discard, io.LimitReader(resp.Body, 4096))
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return fmt.Errorf("http notify: status %d", resp.StatusCode)
	}
	return nil
}

// Close 取消后台通知、等待其退出，并在存在会话时发送 DELETE。
func (t *StreamableHTTPTransport) Close() error {
	if t.lifeCancel != nil {
		t.lifeCancel()
	}
	t.cancelWG.Wait()

	t.mu.Lock()
	sessionID := t.sessionID
	t.mu.Unlock()

	if sessionID != "" {
		ctx, cancel := context.WithTimeout(context.Background(), streamableCloseTimeout)
		defer cancel()
		httpReq, err := t.newRequest(ctx, http.MethodDelete, nil)
		if err == nil {
			resp, doErr := t.client.Do(httpReq)
			if doErr == nil {
				_, _ = io.Copy(io.Discard, io.LimitReader(resp.Body, 4096))
				resp.Body.Close()
			}
		}
	}
	t.client.CloseIdleConnections()
	return nil
}

func (t *StreamableHTTPTransport) lifeContext() context.Context {
	if t.lifeCtx != nil {
		return t.lifeCtx
	}
	return context.Background()
}

func (t *StreamableHTTPTransport) newRequest(ctx context.Context, method string, body io.Reader) (*http.Request, error) {
	httpReq, err := http.NewRequestWithContext(ctx, method, t.url, body)
	if err != nil {
		return nil, fmt.Errorf("new request: %w", err)
	}
	for k, v := range t.headers {
		httpReq.Header.Set(k, v)
	}
	t.mu.Lock()
	sessionID := t.sessionID
	version := t.protocolVersion
	negotiated := t.negotiated
	t.mu.Unlock()
	if sessionID != "" {
		httpReq.Header.Set(headerMCPSessionID, sessionID)
	}
	// initialize 请求在协议版本协商完成前发出，不能带 MCP-Protocol-Version 头部。
	if negotiated && version != "" {
		httpReq.Header.Set(headerMCPProtocolVersion, version)
	}
	return httpReq, nil
}

func (t *StreamableHTTPTransport) captureSessionID(resp *http.Response) {
	id := resp.Header.Get(headerMCPSessionID)
	if id == "" {
		return
	}
	t.mu.Lock()
	t.sessionID = id
	t.mu.Unlock()
}

func (t *StreamableHTTPTransport) sendCancelled(id int64) {
	params, err := json.Marshal(map[string]any{
		"requestId": id,
		"reason":    "client cancelled",
	})
	if err != nil {
		return
	}
	t.cancelWG.Add(1)
	go func() {
		defer t.cancelWG.Done()
		ctx, cancel := context.WithTimeout(t.lifeContext(), streamableNotifyTimeout)
		defer cancel()
		_ = t.notify(ctx, jsonRPCCancelledMethod, params)
	}()
}

func mediaType(contentType string) string {
	ct, _, _ := strings.Cut(contentType, ";")
	return strings.TrimSpace(strings.ToLower(ct))
}

func decodeRPCResult(r io.Reader, wantID int64) (json.RawMessage, error) {
	var rpcResp rpcResponse
	if err := json.NewDecoder(r).Decode(&rpcResp); err != nil {
		return nil, fmt.Errorf("decode response: %w", err)
	}
	return rpcResult(rpcResp, wantID)
}

func rpcResult(rpcResp rpcResponse, wantID int64) (json.RawMessage, error) {
	if rpcResp.ID != nil && *rpcResp.ID != wantID {
		return nil, fmt.Errorf("rpc response id mismatch")
	}
	if rpcResp.Error != nil {
		return nil, fmt.Errorf("rpc error %d: %s", rpcResp.Error.Code, rpcResp.Error.Message)
	}
	return rpcResp.Result, nil
}

// readSSEUntilResponse 读取 SSE 直到得到匹配 id 的 JSON-RPC 响应。
// 返回的 lastEventID 是目前收到的最后一个完整 event id，供 Last-Event-ID 恢复使用。
func (t *StreamableHTTPTransport) readSSEUntilResponse(ctx context.Context, body io.Reader, wantID int64) (json.RawMessage, string, int, error) {
	reader := newSSEReader(body)
	lastID := ""
	retryMS := -1
	for {
		if err := ctx.Err(); err != nil {
			return nil, lastID, retryMS, err
		}
		ev, err := reader.next()
		if ev.ID != "" {
			lastID = ev.ID
		}
		if ev.Retry >= 0 {
			retryMS = ev.Retry
		}
		if ev.Data != "" {
			result, done, parseErr := t.handleSSEData(ctx, ev.Data, wantID)
			if parseErr != nil {
				return nil, lastID, retryMS, parseErr
			}
			if done {
				return result, lastID, retryMS, nil
			}
		}
		if err != nil {
			if err == io.EOF {
				return nil, lastID, retryMS, fmt.Errorf("sse stream ended before json-rpc response")
			}
			return nil, lastID, retryMS, fmt.Errorf("read sse: %w", err)
		}
	}
}

type inboundRPC struct {
	JSONRPC string          `json:"jsonrpc"`
	ID      json.RawMessage `json:"id"`
	Method  string          `json:"method"`
	Result  json.RawMessage `json:"result"`
	Error   *rpcError       `json:"error"`
}

func (t *StreamableHTTPTransport) handleSSEData(ctx context.Context, data string, wantID int64) (json.RawMessage, bool, error) {
	trim := strings.TrimSpace(data)
	if trim == "" {
		return nil, false, nil
	}
	if strings.HasPrefix(trim, "[") {
		var batch []json.RawMessage
		if err := json.Unmarshal([]byte(trim), &batch); err != nil {
			return nil, false, fmt.Errorf("decode sse batch: %w", err)
		}
		for _, item := range batch {
			result, done, err := t.handleSSEMessage(ctx, item, wantID)
			if err != nil || done {
				return result, done, err
			}
		}
		return nil, false, nil
	}
	return t.handleSSEMessage(ctx, json.RawMessage(trim), wantID)
}

func (t *StreamableHTTPTransport) handleSSEMessage(ctx context.Context, raw json.RawMessage, wantID int64) (json.RawMessage, bool, error) {
	var msg inboundRPC
	if err := json.Unmarshal(raw, &msg); err != nil {
		return nil, false, fmt.Errorf("decode sse data: %w", err)
	}
	if msg.Method != "" {
		if hasRPCID(msg.ID) {
			if err := t.replyServerRequest(ctx, msg); err != nil {
				return nil, false, err
			}
		}
		return nil, false, nil
	}
	if !hasRPCID(msg.ID) {
		return nil, false, nil
	}
	id, ok := parseNumericRPCID(msg.ID)
	if !ok || id != wantID {
		return nil, false, nil
	}
	if msg.Error != nil {
		return nil, false, &rpcCompletedError{err: fmt.Errorf("rpc error %d: %s", msg.Error.Code, msg.Error.Message)}
	}
	return msg.Result, true, nil
}

func hasRPCID(id json.RawMessage) bool {
	trim := strings.TrimSpace(string(id))
	return trim != "" && trim != "null"
}

func parseNumericRPCID(id json.RawMessage) (int64, bool) {
	var n int64
	if err := json.Unmarshal(id, &n); err != nil {
		return 0, false
	}
	return n, true
}

func (t *StreamableHTTPTransport) replyServerRequest(ctx context.Context, msg inboundRPC) error {
	reply := map[string]any{
		"jsonrpc": "2.0",
		"id":      json.RawMessage(msg.ID),
	}
	if msg.Method == "ping" {
		reply["result"] = map[string]any{}
	} else {
		reply["error"] = map[string]any{
			"code":    jsonRPCMethodNotFound,
			"message": "method not found",
		}
	}
	body, err := json.Marshal(reply)
	if err != nil {
		return fmt.Errorf("marshal server request reply: %w", err)
	}
	if err := t.postMessage(ctx, body); err != nil {
		return fmt.Errorf("reply server request: %w", err)
	}
	return nil
}
