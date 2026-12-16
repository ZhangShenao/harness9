package httpapi

import (
	"encoding/json"
	"fmt"
	"net/http"
	"strconv"
	"strings"

	"github.com/ZhangShenao/harness9/v2/internal/agentevent"
)

// handleEvents 把 run 的事件日志编码为标准 SSE 流。
//
// 断点续传：优先读取 SSE 标准头 Last-Event-ID（浏览器 EventSource 自动携带），
// 其次读取 ?last_event_id= 查询参数（便于调试与自研客户端）。
// 服务端只发送 seq_id 大于该值的事件，因此重连不会重复。
func (s *Server) handleEvents(w http.ResponseWriter, r *http.Request) {
	run, ok := s.cfg.Manager.Get(r.PathValue("runID"))
	if !ok {
		writeError(w, http.StatusNotFound, "run_not_found", "run 不存在或已被淘汰")
		return
	}
	after, err := parseResumeSeq(r)
	if err != nil {
		writeError(w, http.StatusBadRequest, "invalid_last_event_id", err.Error())
		return
	}
	flusher, ok := w.(http.Flusher)
	if !ok {
		writeError(w, http.StatusInternalServerError, "streaming_unsupported", "服务器不支持流式响应")
		return
	}

	header := w.Header()
	header.Set("Content-Type", "text/event-stream; charset=utf-8")
	header.Set("Cache-Control", "no-cache, no-transform")
	header.Set("Connection", "keep-alive")
	header.Set("X-Accel-Buffering", "no")
	w.WriteHeader(http.StatusOK)

	// retry 控制浏览器 EventSource 的原生重连间隔；前端另有指数退避兜底。
	if _, err := fmt.Fprint(w, "retry: 2000\n\n"); err != nil {
		return
	}
	flusher.Flush()

	subscription := run.Stream(r.Context(), after)
	ticker := newTicker(s.heartbeat)
	defer ticker.Stop()

	for {
		select {
		case ev, open := <-subscription:
			if !open {
				return
			}
			if err := writeSSEFrame(w, ev); err != nil {
				return
			}
			flusher.Flush()
		case <-ticker.C:
			if _, err := fmt.Fprint(w, ": ping\n\n"); err != nil {
				return
			}
			flusher.Flush()
		case <-r.Context().Done():
			return
		}
	}
}

// writeSSEFrame 写一个完整的 SSE 事件帧。
//
//	data 使用完整事件信封（含 seq_id / run_id / type / turn / timestamp / data），
//	因此客户端既可以依赖 SSE 的 event 字段路由，也可以从 data 中恢复上下文。
func writeSSEFrame(w http.ResponseWriter, ev agentevent.Event) error {
	data, err := json.Marshal(ev)
	if err != nil {
		return fmt.Errorf("序列化事件失败：%w", err)
	}
	_, err = fmt.Fprintf(w, "id: %d\nevent: %s\ndata: %s\n\n", ev.SeqID, ev.Type, data)
	return err
}

// parseResumeSeq 解析断点位置。Header 与 query 同时存在时取较大值，
// 避免客户端已经把游标推进到更后面时服务端重复回放。
func parseResumeSeq(r *http.Request) (uint64, error) {
	raw := strings.TrimSpace(r.Header.Get("Last-Event-ID"))
	if query := strings.TrimSpace(r.URL.Query().Get("last_event_id")); query != "" {
		if raw == "" {
			raw = query
		} else {
			headerSeq, headerErr := strconv.ParseUint(raw, 10, 64)
			querySeq, queryErr := strconv.ParseUint(query, 10, 64)
			if queryErr == nil && (headerErr != nil || querySeq > headerSeq) {
				raw = query
			}
		}
	}
	if raw == "" {
		return 0, nil
	}
	seq, err := strconv.ParseUint(raw, 10, 64)
	if err != nil {
		return 0, fmt.Errorf("last_event_id 必须是整数：%q", raw)
	}
	return seq, nil
}
