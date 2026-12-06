package dispatcher

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"andon/internal/contract"
)

// jsonDetail は detail を書き出した JSON の値（数は float64、配列は []any）で見る。記録に書く形を確かめる検査が使う。
func jsonDetail(d contract.Detail) map[string]any {
	b, err := json.Marshal(d)
	if err != nil {
		panic(err)
	}
	var m map[string]any
	if err := json.Unmarshal(b, &m); err != nil {
		panic(err)
	}
	return m
}

// 前のバージョン（detail が map[string]any のころ）が書いた控えの通知を、kind ごとの型で読む。
// testdata/old-notifications.jsonl は前のコードが書く形の行（前のコードで読んで書き戻すと同じバイトになる）で、
// testdata/old-notifications.txt は前のコードがその行から描いた <news> の文。どちらも前の木で作って確かめた。
// 文の例外は記録の無い gate（behind）の行だけで、前のコードが描いた「記録  nil 」を落とした形にしてある。
func TestOldStateDetails(t *testing.T) {
	src, err := os.ReadFile("testdata/old-notifications.jsonl")
	if err != nil {
		t.Fatal(err)
	}
	lines := bytes.Split(bytes.TrimSpace(src), []byte("\n"))
	txt, err := os.ReadFile("testdata/old-notifications.txt")
	if err != nil {
		t.Fatal(err)
	}
	want := strings.Split(strings.TrimSuffix(string(txt), "\n"), "\n")
	if len(lines) < 2 || len(want) != len(lines) {
		t.Fatalf("見本が読めない: 行 %d・文 %d", len(lines), len(want))
	}
	p := routeProject(t)
	state := append(append([]byte(`{"reviewers":{},"pending":[`), bytes.Join(lines, []byte(","))...), "]}"...)
	if err := os.MkdirAll(filepath.Dir(StatePath("demo")), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(StatePath("demo"), state, 0o644); err != nil {
		t.Fatal(err)
	}
	st, _, err := LoadState("demo")
	if err != nil {
		t.Fatalf("前のバージョンの控えが読めない: %v", err)
	}
	if len(st.Pending) != len(lines) {
		t.Fatalf("待ちの通知が %d 件（%d 件のはず）", len(st.Pending), len(lines))
	}
	seen := map[string]bool{}
	for i, n := range st.Pending {
		if _, raw := n.Detail.(contract.RawDetail); raw || n.Detail == nil {
			t.Errorf("%d 行目（%s）の detail を kind の型で読めない: %T %v", i+1, n.Kind, n.Detail, n.Detail)
		}
		seen[n.Kind] = true
		b, err := contract.EncodeLine(contract.SchemaNotification, n)
		if err != nil || !bytes.Equal(b, lines[i]) {
			t.Errorf("%d 行目（%s）を書き戻すと形が変わる: %v\n got %s\nwant %s", i+1, n.Kind, err, b, lines[i])
		}
		if got := line(n); got != want[i] {
			t.Errorf("%d 行目（%s）の文が前と違う:\n got %q\nwant %q", i+1, n.Kind, got, want[i])
		}
	}
	// 見本は schema の kind を全部持つ（kind を足したら、その kind の行と文を見本に足す）
	var sch struct {
		Properties struct {
			Kind struct {
				Enum []string `json:"enum"`
			} `json:"kind"`
		} `json:"properties"`
	}
	b, err := os.ReadFile(filepath.Join("..", "..", "schema", "notification.schema.json"))
	if err != nil || json.Unmarshal(b, &sch) != nil || len(sch.Properties.Kind.Enum) == 0 {
		t.Fatalf("schema の kind が読めない: %v", err)
	}
	for _, k := range sch.Properties.Kind.Enum {
		if !seen[k] {
			t.Errorf("見本に kind %s の行が無い", k)
		}
	}

	// 前は2つの型を受けていた読み手が、控えから読んだ通知と、作った直後の通知を同じに扱う
	p.st = st
	p.st.Push(Notification{At: "2026-11-11T02:00:00Z", Project: "demo", Issue: "S-0001", Kind: "asked", Detail: contract.AskedDetail{N: 2, Kind: "users", Question: "置き換え"}})
	p.st.Push(Notification{At: "2026-11-11T02:00:00Z", Project: "demo", Issue: "S-0001", Kind: "asked", Detail: contract.AskedDetail{N: 3, Kind: "users", Question: "別の問い"}})
	var asked []string
	for _, n := range p.st.Pending {
		if d, ok := n.Detail.(contract.AskedDetail); ok && n.Issue == "S-0001" {
			asked = append(asked, d.Question)
		}
	}
	if !slices.Equal(asked, []string{"置き換え", "別の問い"}) {
		t.Errorf("控えの問い 2 を同じ問いの新しい通知で置き換えない（問い 3 は別に残す）: %q", asked)
	}
	p.pushIdle(1, []string{"S-0009"}, nil, 0)
	var idle []contract.IdleDetail
	for _, n := range p.st.Pending {
		if d, ok := n.Detail.(contract.IdleDetail); ok {
			idle = append(idle, d)
		}
	}
	if len(idle) != 1 || idle[0].Free != 1 || !slices.Equal(idle[0].Unstarted, []string{"S-0001", "S-0009"}) ||
		!slices.Equal(idle[0].Fired, []string{"triage"}) || idle[0].Lint != 3 {
		t.Errorf("控えの idle の unstarted・fired・lint を新しい idle に足さない: %+v", idle)
	}
	if err := p.st.Save("demo"); err != nil {
		t.Fatalf("読んだ控えを書き戻せない: %v", err)
	}
}

// andon issue merge の出力（JSON）の通知 asked は、問いの番号を整数で読み、問いの控えに付ける（loop.go）。
func TestMergeAskedNotice(t *testing.T) {
	p := routeProject(t)
	andon := filepath.Join(t.TempDir(), "andon")
	out := `{"issue":"D-0001","state":"needs_human","auto":false,"log":[],"notify":[{"kind":"asked","detail":{"kind":"line","n":1,"question":"gate がオーナーに回した"}}]}`
	os.WriteFile(andon, []byte("#!/bin/sh\n[ \"$*\" = 'issue merge D-0001' ] || exit 9\ncat <<'EOF'\n"+out+"\nEOF\n"), 0o755)
	p.c.Andon = andon
	p.merge(p.tasks[0])
	if !p.st.Asked["D-0001#1"] || len(p.st.Asked) != 1 {
		t.Errorf("merge の出力の問いを控えに付けない: %v", p.st.Asked)
	}
	if len(p.st.Pending) != 1 || p.st.Pending[0].Detail != (contract.AskedDetail{N: 1, Kind: "line", Question: "gate がオーナーに回した"}) {
		t.Errorf("merge の出力の問いを型で積まない: %+v", p.st.Pending)
	}
}
