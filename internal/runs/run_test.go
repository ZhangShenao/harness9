package runs

import (
	"context"
	"testing"
	"time"

	"github.com/ZhangShenao/harness9/v2/internal/agentevent"
)

func TestStreamIndependentSubscribers(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	r := newRun("test", "", "", nil, 1000)
	slow := r.Stream(ctx, 0)
	fast := r.Stream(ctx, 0)
	for i := 1; i <= 200; i++ {
		r.Emit(agentevent.Event{Type: agentevent.TextDelta})
		if ev := <-fast; ev.SeqID != uint64(i) {
			t.Fatalf("fast subscriber got %d, want %d", ev.SeqID, i)
		}
	}
	r.Close()
	if _, ok := <-fast; ok || ctx.Err() != nil {
		t.Fatal("Close did not wake the waiting subscriber")
	}
	for i := 1; i <= 200; i++ {
		if ev := <-slow; ev.SeqID != uint64(i) {
			t.Fatalf("slow subscriber got %d, want %d", ev.SeqID, i)
		}
	}
	if _, ok := <-slow; ok || ctx.Err() != nil {
		t.Fatal("slow subscriber did not finish replay")
	}
}

func BenchmarkEmitUnobserved(b *testing.B) {
	b.ReportAllocs()
	for i := 0; i < b.N; i++ {
		r := newRun("bench", "", "", nil, 1000)
		for j := 0; j < 1000; j++ {
			r.Emit(agentevent.Event{Type: agentevent.TextDelta})
		}
	}
}

func BenchmarkReplay(b *testing.B) {
	r := newRun("bench", "", "", nil, 1000)
	for i := 0; i < 1000; i++ {
		r.Emit(agentevent.Event{Type: agentevent.TextDelta})
	}
	r.Close()
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		for range r.Stream(context.Background(), 0) {
		}
	}
}
