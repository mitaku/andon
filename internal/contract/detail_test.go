package contract

import (
	"encoding/json"
	"testing"
)

// DecodeDetail は kind の型で読めるものだけを型にし、読めないもの（知らない項目・型の違う値・書き戻すと形が変わる値・
// 知らない kind）は読んだ JSON のまま持って、そのまま書き戻す。
func TestDecodeDetail(t *testing.T) {
	typed := []struct {
		kind, raw string
		want      Detail
	}{
		{"asked", `{"kind":"line","n":1,"question":"q"}`, AskedDetail{Kind: "line", N: 1, Question: "q"}},
		{"stalled", `{"agent":"t9","status_ms":1794357000000}`, TerminalDetail{Agent: "t9", StatusMs: 1794357000000}},
		{"idle", `{"fired":[],"free":1,"lint":0,"unstarted":[]}`, IdleDetail{Fired: []string{}, Free: 1, Unstarted: []string{}}},
	}
	for _, c := range typed {
		got := DecodeDetail(c.kind, json.RawMessage(c.raw))
		b, _ := json.Marshal(got)
		if _, raw := got.(RawDetail); raw || string(b) != c.raw {
			t.Errorf("%s %s: %T %s", c.kind, c.raw, got, b)
		}
	}
	if got := DecodeDetail("asked", json.RawMessage(`{"kind":"line","n":1,"question":"q"}`)); got != typed[0].want {
		t.Errorf("asked の値が違う: %#v", got)
	}
	kept := []struct{ kind, raw string }{
		{"asked", `{"kind":"line","n":"1","question":"q"}`},         // 型の違う値
		{"asked", `{"kind":"line","n":1.5,"question":"q"}`},         // 整数でない
		{"asked", `{"extra":1,"kind":"line","n":1,"question":"q"}`}, // 知らない項目
		{"report", `{}`}, // 書き戻すと無い項目が足される
		{"merged", `{"held":"","pr":"x","sha":"y"}`}, // 書き戻すと空の項目が落ちる
		{"report", `[1,2]`},                          // object でない
		{"later", `{"a":1}`},                         // 知らない kind
	}
	for _, c := range kept {
		got := DecodeDetail(c.kind, json.RawMessage(c.raw))
		b, err := json.Marshal(got)
		if _, raw := got.(RawDetail); !raw || err != nil || string(b) != c.raw {
			t.Errorf("%s %s: 読んだ JSON のまま持たない: %T %s %v", c.kind, c.raw, got, b, err)
		}
	}
	// 否定の確かめが当たる場合: 型で読める値は RawDetail にしない（上の typed）。無い・null は nil（null と書き戻す）
	for _, raw := range []string{"", "null", " null "} {
		if got := DecodeDetail("report", json.RawMessage(raw)); got != nil {
			t.Errorf("%q: nil でない: %#v", raw, got)
		}
	}
}

// andon issue merge・settle の出力の通知（Notice）も、detail を kind の型で読む。
func TestNoticeDetail(t *testing.T) {
	var s Settle
	if err := json.Unmarshal([]byte(`{"issue":"A-1","state":"held","notify":[{"kind":"merged","detail":{"by":"person","held":"why","pr":"x","sha":"y"}}]}`), &s); err != nil {
		t.Fatal(err)
	}
	if len(s.Notify) != 1 || s.Notify[0].Detail != (MergedDetail{By: "person", Held: "why", PR: "x", Sha: "y"}) {
		t.Fatalf("Notice の detail を型で読まない: %+v", s.Notify)
	}
	b, _ := json.Marshal(s.Notify[0])
	if string(b) != `{"kind":"merged","detail":{"by":"person","held":"why","pr":"x","sha":"y"}}` {
		t.Errorf("書き戻すと形が変わる: %s", b)
	}
}
