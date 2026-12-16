package agentengine

import (
	"context"
	"encoding/json"
	"errors"
	"sync"
	"testing"
	"time"

	"github.com/ZhangShenao/harness9/v2/internal/agentevent"
	"github.com/ZhangShenao/harness9/v2/internal/modelprovider"
	"github.com/ZhangShenao/harness9/v2/internal/schema"
)

// fakeProvider 按 Turn 返回脚本化模型事件。
type fakeProvider struct {
	mu        sync.Mutex
	scripts   [][]modelprovider.Event
	calls     int
	blockOn   bool
	streamErr error
	panicOn   bool
	received  [][]schema.Message
}

func (f *fakeProvider) Stream(ctx context.Context, messages []schema.Message, _ []schema.ToolDefinition) (<-chan modelprovider.Event, error) {
	f.mu.Lock()
	call := f.calls
	f.calls++
	block := f.blockOn
	streamErr := f.streamErr
	panicOn := f.panicOn
	f.received = append(f.received, append([]schema.Message(nil), messages...))
	var events []modelprovider.Event
	if call < len(f.scripts) {
		events = f.scripts[call]
	}
	f.mu.Unlock()

	if panicOn {
		panic("fake provider panic")
	}
	if streamErr != nil {
		return nil, streamErr
	}
	ch := make(chan modelprovider.Event, len(events)+1)
	if block {
		go func() {
			<-ctx.Done()
			close(ch)
		}()
		return ch, nil
	}
	for _, ev := range events {
		ch <- ev
	}
	close(ch)
	return ch, nil
}

// fakeToolbox 记录调用并返回预设输出。
type fakeToolbox struct {
	mu      sync.Mutex
	calls   []schema.ToolCall
	outputs map[string]string
	errs    map[string]bool
	delays  map[string]time.Duration
}

func (f *fakeToolbox) GetAvailableTools() []schema.ToolDefinition {
	return []schema.ToolDefinition{{Name: "read_file", Description: "read"}}
}

func (f *fakeToolbox) Execute(ctx context.Context, call schema.ToolCall) schema.ToolResult {
	f.mu.Lock()
	f.calls = append(f.calls, call)
	delay := f.delays[call.Name]
	f.mu.Unlock()
	if delay > 0 {
		select {
		case <-ctx.Done():
			return schema.ToolResult{ToolCallID: call.ID, Output: "cancelled", IsError: true}
		case <-time.After(delay):
		}
	}
	output := f.outputs[call.Name]
	if output == "" {
		output = "ok"
	}
	return schema.ToolResult{
		ToolCallID: call.ID,
		Output:     output,
		IsError:    f.errs[call.Name],
	}
}

// collector 并发安全地收集引擎事件。
type collector struct {
	mu     sync.Mutex
	events []agentevent.Event
}

func (c *collector) emit(ev agentevent.Event) {
	c.mu.Lock()
	c.events = append(c.events, ev)
	c.mu.Unlock()
}

func (c *collector) snapshot() []agentevent.Event {
	c.mu.Lock()
	defer c.mu.Unlock()
	out := make([]agentevent.Event, len(c.events))
	copy(out, c.events)
	return out
}

func typesOf(events []agentevent.Event) []agentevent.Type {
	out := make([]agentevent.Type, len(events))
	for i, ev := range events {
		out[i] = ev.Type
	}
	return out
}

func TestRunEmitsStandardEventSequence(t *testing.T) {
	usage := &schema.Usage{InputTokens: 12, OutputTokens: 3}
	provider := &fakeProvider{scripts: [][]modelprovider.Event{
		{
			{Type: modelprovider.EventThinkingDelta, Text: "想一下"},
			{Type: modelprovider.EventTextDelta, Text: "读取文件"},
			{Type: modelprovider.EventFinished, Message: &schema.Message{
				Role:    schema.RoleAssistant,
				Content: "读取文件",
				ToolCalls: []schema.ToolCall{{
					ID:        "call_1",
					Name:      "read_file",
					Arguments: json.RawMessage(`{"path":"a.txt"}`),
				}},
			}, Usage: usage},
		},
		{
			{Type: modelprovider.EventTextDelta, Text: "完成"},
			{Type: modelprovider.EventFinished, Message: &schema.Message{
				Role:    schema.RoleAssistant,
				Content: "完成",
			}, Usage: usage},
		},
	}}
	toolbox := &fakeToolbox{outputs: map[string]string{"read_file": "hello"}}
	engine := New(provider, toolbox, Config{Model: "test-model", WorkDir: "/tmp/work", MaxTurns: 5})
	var c collector

	if err := engine.Run(context.Background(), Request{RunID: "run_1", Prompt: "读文件"}, c.emit); err != nil {
		t.Fatalf("Run: %v", err)
	}
	events := c.snapshot()
	want := []agentevent.Type{
		agentevent.TaskStarted,
		agentevent.TextDelta, // thinking
		agentevent.TextDelta, // content
		agentevent.ModelFinished,
		agentevent.ModelUsage,
		agentevent.ToolStarted,
		agentevent.ToolCompleted,
		agentevent.TextDelta,
		agentevent.ModelFinished,
		agentevent.ModelUsage,
		agentevent.RunCompleted,
	}
	got := typesOf(events)
	if len(got) != len(want) {
		t.Fatalf("事件数量 = %d, want %d: %v", len(got), len(want), got)
	}
	for i := range want {
		if got[i] != want[i] {
			t.Fatalf("第 %d 个事件 = %s, want %s\nall=%v", i, got[i], want[i], got)
		}
	}

	thinking := events[1].Data.(agentevent.TextDeltaData)
	if thinking.Kind != agentevent.TextKindThinking {
		t.Errorf("推理增量 kind = %s", thinking.Kind)
	}
	toolStarted := events[5].Data.(agentevent.ToolStartedData)
	if toolStarted.Name != "read_file" || string(toolStarted.Arguments) != `{"path":"a.txt"}` {
		t.Errorf("tool.started 载荷错误：%+v", toolStarted)
	}
	toolDone := events[6].Data.(agentevent.ToolCompletedData)
	if toolDone.Output != "hello" || toolDone.IsError || toolDone.ToolCallID != "call_1" {
		t.Errorf("tool.completed 载荷错误：%+v", toolDone)
	}
	completed := events[len(events)-1].Data.(agentevent.RunCompletedData)
	if completed.Turns != 2 || completed.Output != "完成" {
		t.Errorf("run.completed 载荷错误：%+v", completed)
	}

	// 终止事件必须恰好一个。
	terminal := 0
	for _, ev := range events {
		if ev.Type.Terminal() {
			terminal++
		}
	}
	if terminal != 1 {
		t.Errorf("终止事件数量 = %d, want 1", terminal)
	}
}

func TestRunCancellationEmitsRunCancelled(t *testing.T) {
	provider := &fakeProvider{blockOn: true}
	engine := New(provider, &fakeToolbox{}, Config{Model: "test", MaxTurns: 3})
	var c collector

	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan error, 1)
	go func() { done <- engine.Run(ctx, Request{Prompt: "hi"}, c.emit) }()

	// 等到 task.started 后再取消，避免取消发生在启动之前。
	deadline := time.Now().Add(2 * time.Second)
	for len(c.snapshot()) == 0 {
		if time.Now().After(deadline) {
			t.Fatal("等待 task.started 超时")
		}
		time.Sleep(time.Millisecond)
	}
	cancel()
	err := <-done
	if !errors.Is(err, context.Canceled) {
		t.Fatalf("Run 返回 %v, want context.Canceled", err)
	}
	events := c.snapshot()
	last := events[len(events)-1]
	if last.Type != agentevent.RunCancelled {
		t.Fatalf("最后一个事件 = %s, want run.cancelled", last.Type)
	}
}

func TestRunModelErrorEmitsRunFailed(t *testing.T) {
	provider := &fakeProvider{streamErr: errors.New("bad gateway")}
	engine := New(provider, &fakeToolbox{}, Config{MaxTurns: 3})
	var c collector
	if err := engine.Run(context.Background(), Request{Prompt: "hi"}, c.emit); err == nil {
		t.Fatal("模型错误应返回 error")
	}
	events := c.snapshot()
	last := events[len(events)-1]
	if last.Type != agentevent.RunFailed {
		t.Fatalf("最后一个事件 = %s, want run.failed", last.Type)
	}
	if data, ok := last.Data.(agentevent.RunFailedData); !ok || data.Code != "model_error" {
		t.Fatalf("run.failed 载荷错误：%+v", last.Data)
	}
}

func TestRunMaxTurnsEmitsRunFailed(t *testing.T) {
	toolCall := schema.ToolCall{ID: "c1", Name: "read_file", Arguments: json.RawMessage(`{}`)}
	provider := &fakeProvider{scripts: [][]modelprovider.Event{
		{{Type: modelprovider.EventFinished, Message: &schema.Message{Role: schema.RoleAssistant, ToolCalls: []schema.ToolCall{toolCall}}}},
	}}
	engine := New(provider, &fakeToolbox{}, Config{MaxTurns: 1})
	var c collector
	if err := engine.Run(context.Background(), Request{Prompt: "loop"}, c.emit); err == nil {
		t.Fatal("超过 MaxTurns 应返回 error")
	}
	events := c.snapshot()
	last := events[len(events)-1]
	if last.Type != agentevent.RunFailed {
		t.Fatalf("最后一个事件 = %s", last.Type)
	}
	if data, ok := last.Data.(agentevent.RunFailedData); !ok || data.Code != "max_turns_exceeded" {
		t.Fatalf("失败码 = %+v", last.Data)
	}
}

func TestRunToolErrorIsObservationNotRunFailure(t *testing.T) {
	usage := &schema.Usage{InputTokens: 1, OutputTokens: 1}
	toolCall := schema.ToolCall{ID: "c1", Name: "read_file", Arguments: json.RawMessage(`{}`)}
	provider := &fakeProvider{scripts: [][]modelprovider.Event{
		{{Type: modelprovider.EventFinished, Message: &schema.Message{Role: schema.RoleAssistant, ToolCalls: []schema.ToolCall{toolCall}}, Usage: usage}},
		{{Type: modelprovider.EventFinished, Message: &schema.Message{Role: schema.RoleAssistant, Content: "继续"}, Usage: usage}},
	}}
	toolbox := &fakeToolbox{errs: map[string]bool{"read_file": true}, outputs: map[string]string{"read_file": "permission denied"}}
	engine := New(provider, toolbox, Config{MaxTurns: 5})
	var c collector
	if err := engine.Run(context.Background(), Request{Prompt: "go"}, c.emit); err != nil {
		t.Fatalf("工具错误不应终止 run: %v", err)
	}
	events := c.snapshot()
	if events[len(events)-1].Type != agentevent.RunCompleted {
		t.Fatalf("最后一个事件 = %s, want run.completed", events[len(events)-1].Type)
	}
	found := false
	for _, ev := range events {
		if ev.Type == agentevent.ToolCompleted {
			if data := ev.Data.(agentevent.ToolCompletedData); data.IsError {
				found = true
			}
		}
	}
	if !found {
		t.Error("未找到 is_error 的 tool.completed")
	}
}

func TestBuildMessagesFiltersHistory(t *testing.T) {
	history := []schema.Message{
		{Role: schema.RoleSystem, Content: "stale"},
		{Role: schema.RoleUser, Content: "第一轮"},
		{Role: schema.RoleAssistant, Content: "回复"},
		{Role: schema.RoleUser, Content: "", ToolCallID: "ignored"},
	}
	messages := buildMessages("sys", history, "新问题")
	if len(messages) != 4 {
		t.Fatalf("消息数量 = %d, want 4: %+v", len(messages), messages)
	}
	if messages[0].Role != schema.RoleSystem || messages[0].Content != "sys" {
		t.Errorf("system 消息错误：%+v", messages[0])
	}
	if messages[3].Content != "新问题" {
		t.Errorf("末尾 user 消息错误：%+v", messages[3])
	}
}

func TestRunPanicProducesSingleRunFailed(t *testing.T) {
	engine := New(&fakeProvider{panicOn: true}, &fakeToolbox{}, Config{MaxTurns: 2})
	var c collector

	if err := engine.Run(context.Background(), Request{RunID: "run_panic", Prompt: "hi"}, c.emit); err == nil {
		t.Fatal("provider panic 应返回 error")
	}
	events := c.snapshot()
	if len(events) != 2 {
		t.Fatalf("事件数量 = %d, want task.started + run.failed: %+v", len(events), events)
	}
	if events[0].Type != agentevent.TaskStarted || events[1].Type != agentevent.RunFailed {
		t.Fatalf("事件序列错误: %v", typesOf(events))
	}
	data, ok := events[1].Data.(agentevent.RunFailedData)
	if !ok || data.Code != "panic" {
		t.Fatalf("run.failed 载荷错误：%+v", events[1].Data)
	}
	terminal := 0
	for _, ev := range events {
		if ev.Type.Terminal() {
			terminal++
		}
	}
	if terminal != 1 {
		t.Fatalf("终止事件数量 = %d, want 1", terminal)
	}
}

func TestConcurrentToolsCompleteOutOfOrderButObservationsStayAligned(t *testing.T) {
	toolCalls := []schema.ToolCall{
		{ID: "c1", Name: "slow", Arguments: json.RawMessage(`{}`)},
		{ID: "c2", Name: "medium", Arguments: json.RawMessage(`{}`)},
		{ID: "c3", Name: "fast", Arguments: json.RawMessage(`{}`)},
	}
	provider := &fakeProvider{scripts: [][]modelprovider.Event{
		{{Type: modelprovider.EventFinished, Message: &schema.Message{
			Role:      schema.RoleAssistant,
			ToolCalls: toolCalls,
		}}},
		{
			{Type: modelprovider.EventTextDelta, Text: "done"},
			{Type: modelprovider.EventFinished, Message: &schema.Message{
				Role:    schema.RoleAssistant,
				Content: "done",
			}},
		},
	}}
	toolbox := &fakeToolbox{
		outputs: map[string]string{
			"slow":   "out_slow",
			"medium": "out_medium",
			"fast":   "out_fast",
		},
		delays: map[string]time.Duration{
			"slow":   150 * time.Millisecond,
			"medium": 75 * time.Millisecond,
			"fast":   5 * time.Millisecond,
		},
	}
	engine := New(provider, toolbox, Config{MaxTurns: 3, MaxConcurrentTools: 3})
	var c collector
	if err := engine.Run(context.Background(), Request{RunID: "run_tools", Prompt: "go"}, c.emit); err != nil {
		t.Fatalf("Run: %v", err)
	}

	var completedIDs []string
	for _, ev := range c.snapshot() {
		if ev.Type == agentevent.ToolCompleted {
			completedIDs = append(completedIDs, ev.Data.(agentevent.ToolCompletedData).ToolCallID)
		}
	}
	if len(completedIDs) != 3 {
		t.Fatalf("tool.completed 数量 = %d, want 3", len(completedIDs))
	}
	// 延迟 150/75/5ms，完成顺序应为 c3 → c2 → c1，而不是启动顺序。
	if completedIDs[0] != "c3" || completedIDs[1] != "c2" || completedIDs[2] != "c1" {
		t.Fatalf("tool.completed 顺序 = %v, want [c3 c2 c1]", completedIDs)
	}

	provider.mu.Lock()
	received := append([][]schema.Message(nil), provider.received...)
	provider.mu.Unlock()
	if len(received) < 2 {
		t.Fatalf("模型调用次数 = %d, want 2", len(received))
	}
	var observations []schema.Message
	for _, msg := range received[1] {
		if msg.Role == schema.RoleUser && msg.ToolCallID != "" {
			observations = append(observations, msg)
		}
	}
	wantIDs := []string{"c1", "c2", "c3"}
	wantOutputs := []string{"out_slow", "out_medium", "out_fast"}
	if len(observations) != len(wantIDs) {
		t.Fatalf("Observation 数量 = %d, want %d", len(observations), len(wantIDs))
	}
	for i := range wantIDs {
		if observations[i].ToolCallID != wantIDs[i] || observations[i].Content != wantOutputs[i] {
			t.Errorf("Observation[%d] = (%s,%q), want (%s,%q)",
				i, observations[i].ToolCallID, observations[i].Content, wantIDs[i], wantOutputs[i])
		}
	}
}
