package mcp

import (
	"bufio"
	"fmt"
	"io"
	"strconv"
	"strings"
)

const sseMaxEventBytes = 1024 * 1024

// sseEvent 是一条已分发的 Server-Sent Event。
type sseEvent struct {
	ID    string
	Event string
	Data  string
	Retry int // 毫秒；-1 表示未设置
}

// sseReader 按 SSE 规范从流中读取事件。
type sseReader struct {
	r     *bufio.Reader
	retry int // 最近一次完整事件携带的 retry；-1 表示尚未设置
}

func newSSEReader(r io.Reader) *sseReader {
	return &sseReader{r: bufio.NewReaderSize(r, 64*1024), retry: -1}
}

// next 读取下一条完整事件。流结束时返回 io.EOF。
// 按 WHATWG SSE 规范，EOF 时丢弃尚未以空行结束的不完整事件。
func (s *sseReader) next() (sseEvent, error) {
	ev := sseEvent{Retry: -1}
	var data []string
	gotField := false
	total := 0

	for {
		line, err := s.r.ReadString('\n')
		if err != nil && len(line) == 0 {
			return sseEvent{Retry: -1}, err
		}
		total += len(line)
		if total > sseMaxEventBytes {
			return sseEvent{Retry: -1}, fmt.Errorf("sse event exceeds %d bytes", sseMaxEventBytes)
		}

		if err == io.EOF && !strings.HasSuffix(line, "\n") {
			// 最后一行没有换行且流已结束：事件不完整，丢弃。
			return sseEvent{Retry: -1}, io.EOF
		}

		line = strings.TrimRight(line, "\r\n")
		if line == "" {
			if !gotField {
				if err == io.EOF {
					return sseEvent{Retry: -1}, io.EOF
				}
				continue
			}
			ev.Data = strings.Join(data, "\n")
			if ev.Retry >= 0 {
				s.retry = ev.Retry
			} else {
				ev.Retry = s.retry
			}
			return ev, nil
		}
		if strings.HasPrefix(line, ":") {
			if err == io.EOF {
				return sseEvent{Retry: -1}, io.EOF
			}
			continue
		}

		field, value, _ := strings.Cut(line, ":")
		value = strings.TrimPrefix(value, " ")
		gotField = true
		switch field {
		case "id":
			ev.ID = value
		case "event":
			ev.Event = value
		case "data":
			data = append(data, value)
		case "retry":
			if n, convErr := strconv.Atoi(value); convErr == nil && n >= 0 {
				ev.Retry = n
			}
		}

		if err == io.EOF {
			return sseEvent{Retry: -1}, io.EOF
		}
	}
}
