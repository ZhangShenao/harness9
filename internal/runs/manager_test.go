package runs

import (
	"context"
	"sync"
	"testing"
	"time"

	"github.com/ZhangShenao/harness9/v2/internal/agentengine"
	"github.com/ZhangShenao/harness9/v2/internal/agentevent"
)

// runnerFunc 把函数适配为 runs.Runner。
type runnerFunc func(ctx context.Context, req agentengine.Request, emit agentengine.EmitFunc) error

func (f runnerFunc) Run(ctx context.Context, req agentengine.Request, emit agentengine.EmitFunc) error {
	return f(ctx, req, emit)
}

func collectRun(t *testing.T, run *Run, from uint64) []agentevent.Event {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	var out []agentevent.Event
	for ev := range run.Stream(ctx, from) {
		out = append(out, ev)
	}
	return out
}

func TestCreateAssignsRunIDAndSeq(t *testing.T) {
	manager := NewManager(runnerFunc(func(_ context.Context, _ agentengine.Request, emit agentengine.EmitFunc) error {
		emit(agentevent.Event{Type: agentevent.TaskStarted, Data: agentevent.TaskStartedData{Prompt: "hi"}})
		emit(agentevent.Event{Type: agentevent.TextDelta, Data: agentevent.TextDeltaData{Text: "你"}})
		emit(agentevent.Event{Type: agentevent.TextDelta, Data: agentevent.TextDeltaData{Text: "好"}})
		emit(agentevent.Event{Type: agentevent.RunCompleted, Data: agentevent.RunCompletedData{Turns: 1}})
		// 终止事件之后的迟到事件必须被丢弃。
		emit(agentevent.Event{Type: agentevent.TextDelta, Data: agentevent.TextDeltaData{Text: "late"}})
		// 非标准事件不得进入日志。
		emit(agentevent.Event{Type: "unknown.event"})
		return nil
	}), Config{})
	run, err := manager.Create(context.Background(), CreateRequest{Prompt: "hi"})
	if err != nil {
		t.Fatalf("Create: %v", err)
	}
	events := collectRun(t, run, 0)
	if len(events) != 4 {
		t.Fatalf("事件数量 = %d, want 4", len(events))
	}
	for i, ev := range events {
		if ev.SeqID != uint64(i+1) {
			t.Errorf("第 %d 个事件 seq_id = %d, want %d", i, ev.SeqID, i+1)
		}
		if ev.RunID != run.ID() {
			t.Errorf("事件 run_id = %s, want %s", ev.RunID, run.ID())
		}
		if ev.Timestamp.IsZero() {
			t.Errorf("事件缺少 timestamp")
		}
	}
	snap := run.Snapshot()
	if snap.Status != StatusCompleted || snap.LastSeqID != 4 || snap.EventCount != 4 {
		t.Fatalf("快照错误：%+v", snap)
	}
	if snap.FinishedAt == nil {
		t.Error("终态 run 缺少 finished_at")
	}
}

func TestStreamReplaysFromLastSeq(t *testing.T) {
	manager := NewManager(runnerFunc(func(_ context.Context, _ agentengine.Request, emit agentengine.EmitFunc) error {
		for i := 0; i < 5; i++ {
			emit(agentevent.Event{Type: agentevent.TextDelta, Data: agentevent.TextDeltaData{Text: "x"}})
		}
		emit(agentevent.Event{Type: agentevent.RunCompleted})
		return nil
	}), Config{})
	run, err := manager.Create(context.Background(), CreateRequest{Prompt: "hi"})
	if err != nil {
		t.Fatalf("Create: %v", err)
	}
	all := collectRun(t, run, 0)
	if len(all) != 6 {
		t.Fatalf("初次订阅事件数 = %d, want 6", len(all))
	}
	replay := collectRun(t, run, 4)
	if len(replay) != 2 {
		t.Fatalf("断点续传事件数 = %d, want 2: %+v", len(replay), replay)
	}
	if replay[0].SeqID != 5 || replay[1].SeqID != 6 {
		t.Errorf("断点续传 seq 错误：%d, %d", replay[0].SeqID, replay[1].SeqID)
	}
}

func TestStreamLateSubscriberReceivesAllEvents(t *testing.T) {
	started := make(chan struct{})
	release := make(chan struct{})
	manager := NewManager(runnerFunc(func(_ context.Context, _ agentengine.Request, emit agentengine.EmitFunc) error {
		emit(agentevent.Event{Type: agentevent.TaskStarted})
		close(started)
		<-release
		emit(agentevent.Event{Type: agentevent.RunCompleted})
		return nil
	}), Config{})
	run, err := manager.Create(context.Background(), CreateRequest{Prompt: "hi"})
	if err != nil {
		t.Fatalf("Create: %v", err)
	}
	<-started
	// 订阅发生在 task.started 之后，仍应收到完整回放。
	close(release)
	events := collectRun(t, run, 0)
	if len(events) != 2 || events[0].Type != agentevent.TaskStarted || events[1].Type != agentevent.RunCompleted {
		t.Fatalf("晚订阅回放错误：%+v", events)
	}
}

func TestCancelEmitsRunCancelled(t *testing.T) {
	manager := NewManager(runnerFunc(func(ctx context.Context, _ agentengine.Request, emit agentengine.EmitFunc) error {
		emit(agentevent.Event{Type: agentevent.TaskStarted})
		<-ctx.Done()
		emit(agentevent.Event{Type: agentevent.RunCancelled, Data: agentevent.RunCancelledData{Reason: "cancelled"}})
		return ctx.Err()
	}), Config{})
	run, err := manager.Create(context.Background(), CreateRequest{Prompt: "long"})
	if err != nil {
		t.Fatalf("Create: %v", err)
	}
	// 等待任务开始。
	for run.Snapshot().EventCount == 0 {
		time.Sleep(time.Millisecond)
	}
	snap, requested, err := manager.Cancel(run.ID())
	if err != nil {
		t.Fatalf("Cancel: %v", err)
	}
	if !requested {
		t.Error("首次取消失败")
	}
	if !snap.CancelRequested {
		t.Error("快照未标记 cancel_requested")
	}
	events := collectRun(t, run, 0)
	last := events[len(events)-1]
	if last.Type != agentevent.RunCancelled {
		t.Fatalf("最后事件 = %s, want run.cancelled", last.Type)
	}
	// 幂等：再次取消不触发。
	if _, requested, _ := manager.Cancel(run.ID()); requested {
		t.Error("已结束任务的取消应返回 false")
	}
}

func TestCreateDetachesRequestContext(t *testing.T) {
	manager := NewManager(runnerFunc(func(ctx context.Context, _ agentengine.Request, emit agentengine.EmitFunc) error {
		emit(agentevent.Event{Type: agentevent.TaskStarted})
		if ctx.Err() != nil {
			t.Error("后台任务不应继承请求 ctx 的取消")
		}
		emit(agentevent.Event{Type: agentevent.RunCompleted})
		return nil
	}), Config{})
	requestCtx, cancel := context.WithCancel(context.Background())
	cancel()
	run, err := manager.Create(requestCtx, CreateRequest{Prompt: "hi"})
	if err != nil {
		t.Fatalf("Create: %v", err)
	}
	events := collectRun(t, run, 0)
	if events[len(events)-1].Type != agentevent.RunCompleted {
		t.Fatalf("任务未正常完成：%+v", events)
	}
}

func TestCreateValidationAndClose(t *testing.T) {
	manager := NewManager(runnerFunc(func(context.Context, agentengine.Request, agentengine.EmitFunc) error {
		return nil
	}), Config{})
	if _, err := manager.Create(context.Background(), CreateRequest{Prompt: "   "}); err != ErrEmptyPrompt {
		t.Fatalf("空 prompt 错误 = %v", err)
	}
	manager.Close()
	if _, err := manager.Create(context.Background(), CreateRequest{Prompt: "hi"}); err != ErrClosed {
		t.Fatalf("关闭后 Create 错误 = %v", err)
	}
}

func TestConcurrentSubscribers(t *testing.T) {
	manager := NewManager(runnerFunc(func(_ context.Context, _ agentengine.Request, emit agentengine.EmitFunc) error {
		for i := 0; i < 50; i++ {
			emit(agentevent.Event{Type: agentevent.TextDelta, Data: agentevent.TextDeltaData{Text: "x"}})
		}
		emit(agentevent.Event{Type: agentevent.RunCompleted})
		return nil
	}), Config{})
	run, err := manager.Create(context.Background(), CreateRequest{Prompt: "hi"})
	if err != nil {
		t.Fatalf("Create: %v", err)
	}
	var wg sync.WaitGroup
	for i := 0; i < 8; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			events := collectRun(t, run, 0)
			if len(events) != 51 {
				t.Errorf("订阅者收到 %d 个事件，want 51", len(events))
			}
		}()
	}
	wg.Wait()
}

func TestEventBufferOverflowEmitsRunFailed(t *testing.T) {
	cancelled := make(chan struct{})
	manager := NewManager(runnerFunc(func(ctx context.Context, _ agentengine.Request, emit agentengine.EmitFunc) error {
		emit(agentevent.Event{Type: agentevent.TaskStarted})
		emit(agentevent.Event{Type: agentevent.TextDelta, Data: agentevent.TextDeltaData{Text: "a"}})
		emit(agentevent.Event{Type: agentevent.TextDelta, Data: agentevent.TextDeltaData{Text: "b"}})
		// 溢出后必须取消底层执行，runner 不应继续产生后续事件。
		<-ctx.Done()
		close(cancelled)
		emit(agentevent.Event{Type: agentevent.RunCompleted})
		return ctx.Err()
	}), Config{MaxEventsPerRun: 2})
	run, err := manager.Create(context.Background(), CreateRequest{Prompt: "overflow"})
	if err != nil {
		t.Fatalf("Create: %v", err)
	}
	events := collectRun(t, run, 0)
	if len(events) != 3 {
		t.Fatalf("事件数量 = %d, want 3: %+v", len(events), events)
	}
	last := events[len(events)-1]
	if last.Type != agentevent.RunFailed {
		t.Fatalf("最后事件 = %s, want run.failed", last.Type)
	}
	data, ok := last.Data.(agentevent.RunFailedData)
	if !ok || data.Code != "event_buffer_overflow" {
		t.Fatalf("run.failed 载荷错误：%+v", last.Data)
	}
	if snap := run.Snapshot(); snap.Status != StatusFailed || snap.LastSeqID != 3 {
		t.Fatalf("快照错误：%+v", snap)
	}
	select {
	case <-cancelled:
	case <-time.After(2 * time.Second):
		t.Fatal("事件溢出后未取消底层 runner")
	}
}
