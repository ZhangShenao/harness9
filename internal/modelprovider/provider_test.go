package modelprovider

import (
	"context"
	"errors"
	"strings"
	"testing"

	"github.com/ZhangShenao/harness9/v2/internal/schema"
)

// fakeLLM 是测试用的底层 Provider，按脚本返回 StreamChunk。
type fakeLLM struct {
	chunks []schema.StreamChunk
	err    error
}

func (f *fakeLLM) Generate(context.Context, []schema.Message, []schema.ToolDefinition) (*schema.Message, *schema.Usage, error) {
	return nil, nil, errors.New("not implemented")
}

func (f *fakeLLM) GenerateStream(context.Context, []schema.Message, []schema.ToolDefinition) (<-chan schema.StreamChunk, error) {
	if f.err != nil {
		return nil, f.err
	}
	ch := make(chan schema.StreamChunk, len(f.chunks))
	for _, chunk := range f.chunks {
		ch <- chunk
	}
	close(ch)
	return ch, nil
}

func collect(t *testing.T, ch <-chan Event) []Event {
	t.Helper()
	var out []Event
	for ev := range ch {
		out = append(out, ev)
	}
	return out
}

func TestAdapterMapsTextThinkingDoneAndUsage(t *testing.T) {
	usage := &schema.Usage{InputTokens: 10, OutputTokens: 5}
	llm := &fakeLLM{chunks: []schema.StreamChunk{
		{Type: schema.StreamChunkThinkingDelta, Delta: "思考"},
		{Type: schema.StreamChunkTextDelta, Delta: "你"},
		{Type: schema.StreamChunkTextDelta, Delta: "好"},
		{Type: schema.StreamChunkDone, Message: &schema.Message{Role: schema.RoleAssistant, Content: "你好"}, Usage: usage},
		// Done 之后的脏 chunk 必须被忽略
		{Type: schema.StreamChunkTextDelta, Delta: "ignored"},
	}}
	stream, err := New(llm).Stream(context.Background(), nil, nil)
	if err != nil {
		t.Fatalf("Stream: %v", err)
	}
	events := collect(t, stream)
	if len(events) != 4 {
		t.Fatalf("事件数量 = %d, want 4: %+v", len(events), events)
	}
	if events[0].Type != EventThinkingDelta || events[0].Text != "思考" {
		t.Errorf("thinking 事件错误：%+v", events[0])
	}
	if events[1].Text+events[2].Text != "你好" {
		t.Errorf("正文增量错误：%+v", events)
	}
	if events[3].Type != EventFinished {
		t.Fatalf("最后一个事件 = %s, want finished", events[3].Type)
	}
	if events[3].Usage != usage {
		t.Errorf("Usage 未透传：%+v", events[3].Usage)
	}
}

func TestAdapterMapsErrorChunk(t *testing.T) {
	llm := &fakeLLM{chunks: []schema.StreamChunk{{Type: schema.StreamChunkError, Error: "boom"}}}
	stream, err := New(llm).Stream(context.Background(), nil, nil)
	if err != nil {
		t.Fatalf("Stream: %v", err)
	}
	events := collect(t, stream)
	if len(events) != 1 || events[0].Type != EventError {
		t.Fatalf("want 单个 error 事件，got %+v", events)
	}
	if !strings.Contains(events[0].Error(), "boom") {
		t.Errorf("错误文本丢失: %q", events[0].Error())
	}
}

func TestAdapterClosedWithoutDone(t *testing.T) {
	llm := &fakeLLM{chunks: []schema.StreamChunk{{Type: schema.StreamChunkTextDelta, Delta: "partial"}}}
	stream, err := New(llm).Stream(context.Background(), nil, nil)
	if err != nil {
		t.Fatalf("Stream: %v", err)
	}
	events := collect(t, stream)
	if len(events) != 2 || events[1].Type != EventError {
		t.Fatalf("缺少完成事件时应产生 protocol error: %+v", events)
	}
}

func TestAdapterStartError(t *testing.T) {
	llm := &fakeLLM{err: errors.New("network down")}
	if _, err := New(llm).Stream(context.Background(), nil, nil); err == nil {
		t.Fatal("启动错误应返回")
	}
	if _, err := New(nil).Stream(context.Background(), nil, nil); !errors.Is(err, ErrNilProvider) {
		t.Fatalf("nil provider 错误 = %v", err)
	}
}

func TestAdapterCancellationClosesStream(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	llm := &fakeLLM{chunks: []schema.StreamChunk{
		{Type: schema.StreamChunkTextDelta, Delta: "a"},
		{Type: schema.StreamChunkTextDelta, Delta: "b"},
	}}
	stream, err := New(llm).Stream(ctx, nil, nil)
	if err != nil {
		t.Fatalf("Stream: %v", err)
	}
	<-stream // 至少收到一个事件
	cancel()
	// 取消后 channel 必须最终关闭，不能永久阻塞。
	for range stream {
	}
}
