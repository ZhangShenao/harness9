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
	r *bufio.Reader
}

func newSSEReader(r io.Reader) *sseReader {
	return &sseReader{r: bufio.NewReaderSize(r, 64*1024)}
}

// next 读取下一条事件。流结束时返回 io.EOF。
func (s *sseReader) next() (sseEvent, error) {
	ev := sseEvent{Retry: -1}
	var data []string
	gotField := false
	total := 0

	for {
		line, err := s.r.ReadString('\n')
		if err != nil && len(line) == 0 {
			if err == io.EOF && gotField {
				ev.Data = strings.Join(data, "\n")
				return ev, nil
			}
			return sseEvent{}, err
		}
		total += len(line)
		if total > sseMaxEventBytes {
			return sseEvent{}, fmt.Errorf("sse event exceeds %d bytes", sseMaxEventBytes)
		}

		line = strings.TrimRight(line, "\r\n")
		if line == "" {
			if !gotField {
				if err == io.EOF {
					return sseEvent{}, io.EOF
				}
				continue
			}
			ev.Data = strings.Join(data, "\n")
			return ev, nil
		}
		if strings.HasPrefix(line, ":") {
			if err == io.EOF {
				if gotField {
					ev.Data = strings.Join(data, "\n")
					return ev, nil
				}
				return sseEvent{}, io.EOF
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
			ev.Data = strings.Join(data, "\n")
			return ev, nil
		}
	}
}
