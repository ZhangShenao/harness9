package agentevent

import (
	"encoding/json"
	"strings"
	"testing"
)

func TestAllTypesAreValidAndUnique(t *testing.T) {
	seen := make(map[Type]bool)
	for _, typ := range AllTypes() {
		if !typ.Valid() {
			t.Errorf("AllTypes 返回了非法类型 %q", typ)
		}
		if seen[typ] {
			t.Errorf("事件类型 %q 重复", typ)
		}
		seen[typ] = true
	}
	if len(seen) != 9 {
		t.Errorf("标准事件数量 = %d, want 9", len(seen))
	}
}

func TestTerminalTypes(t *testing.T) {
	cases := []struct {
		typ  Type
		want bool
	}{
		{TaskStarted, false},
		{TextDelta, false},
		{ToolStarted, false},
		{ToolCompleted, false},
		{ModelFinished, false},
		{ModelUsage, false},
		{RunCompleted, true},
		{RunFailed, true},
		{RunCancelled, true},
	}
	for _, tc := range cases {
		if got := tc.typ.Terminal(); got != tc.want {
			t.Errorf("%s.Terminal() = %v, want %v", tc.typ, got, tc.want)
		}
	}
}

func TestEventJSONUsesSeqID(t *testing.T) {
	ev := Event{
		SeqID: 7,
		RunID: "run_abc",
		Type:  TextDelta,
		Turn:  2,
		Data:  TextDeltaData{Text: "你好", Kind: TextKindContent},
	}
	data, err := json.Marshal(ev)
	if err != nil {
		t.Fatalf("json.Marshal: %v", err)
	}
	text := string(data)
	for _, want := range []string{`"seq_id":7`, `"run_id":"run_abc"`, `"type":"text.delta"`, `"kind":"content"`} {
		if !strings.Contains(text, want) {
			t.Errorf("JSON 缺少 %s: %s", want, text)
		}
	}
}

func TestValidate(t *testing.T) {
	if err := (Event{Type: "unknown"}).Validate(); err == nil {
		t.Fatal("未知类型应校验失败")
	}
	if err := (Event{Type: TextDelta, SeqID: 1}).Validate(); err == nil {
		t.Fatal("已编号事件缺少 run_id 应校验失败")
	}
	if err := (Event{Type: TextDelta}).Validate(); err == nil {
		t.Fatal("未编号事件也必须带 run_id")
	}
	if err := (Event{Type: TextDelta, RunID: "run_x"}).Validate(); err != nil {
		t.Fatalf("合法事件校验失败: %v", err)
	}
}
