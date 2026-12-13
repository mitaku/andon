package issue

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"andon/internal/contract"
	"andon/internal/ledger"
)

func TestSendFix(t *testing.T) {
	d := t.TempDir()
	bin := filepath.Join(d, "bin")
	os.MkdirAll(bin, 0o755)
	os.WriteFile(filepath.Join(bin, "hc"), []byte("#!/bin/sh\nprintf '%s\\n' \"$*\" >> "+filepath.Join(d, "sent")+"\n[ ! -e "+filepath.Join(d, "sendfail")+" ] || { echo 'no terminal' >&2; exit 3; }\n"), 0o755)
	t.Setenv("PATH", bin+string(os.PathListSeparator)+os.Getenv("PATH"))
	const record = "/k/issues/D-0001/library/gate/x.json"
	gr := gateResult{Decision: "fix", Reasons: []string{"Must fix 以上が 1 件"}}
	fix := func(agent string) (*contract.Merge, string) {
		t.Helper()
		os.Remove(filepath.Join(d, "sent"))
		c := &ctx{l: &ledger.Ledger{Root: d, Slug: "demo", Dir: filepath.Join(d, "kanban")}, id: "D-0001",
			issue: ledger.Issue{"id": "D-0001", "title": "説明を足す", "agent": agent}}
		res := &contract.Merge{Notify: []contract.Notice{{Kind: "gate", Detail: contract.GateDetail{Decision: "fix", Reasons: gr.Reasons, Record: record}}}}
		c.sendFix(gr, record, res)
		b, _ := os.ReadFile(filepath.Join(d, "sent"))
		return res, string(b)
	}
	res, sent := fix("t7")
	if !strings.HasPrefix(sent, "send t7 [gate] D-0001（説明を足す）: gate が fix を返した。理由: Must fix 以上が 1 件。記録は "+record+"。") {
		t.Errorf("fix を担当へ送っていない・文が違う: %q", sent)
	}
	if d := res.Notify[0].Detail.(contract.GateDetail); d.Unsent != "" || d.NoAgent || len(res.Notify) != 1 {
		t.Errorf("送れた fix に印を書いた: %+v", res.Notify)
	}
	os.WriteFile(filepath.Join(d, "sendfail"), nil, 0o644)
	res, _ = fix("t7")
	if d := res.Notify[0].Detail.(contract.GateDetail); d.Unsent != "t7" || d.Record != record || len(res.Notify) != 1 {
		t.Errorf("送れなかった fix に unsent を書いていない（理由と記録を残していない）: %+v", res.Notify)
	}
	if len(res.Log) != 1 || !strings.HasPrefix(res.Log[0], "D-0001 の担当 t7 に fix を送れない") {
		t.Errorf("送れなかったことをログに書かない: %q", res.Log)
	}
	res, sent = fix("")
	if d := res.Notify[0].Detail.(contract.GateDetail); !d.NoAgent || d.Unsent != "" || d.Record != record || len(res.Notify) != 1 || sent != "" {
		t.Errorf("担当がいない fix に no_agent を書いていない・誰かに送った: %+v %q", res.Notify, sent)
	}
	if len(res.Log) != 1 || !strings.HasPrefix(res.Log[0], "D-0001 の gate が fix だが担当（agent）がいない") {
		t.Errorf("担当がいないことをログに書かない: %q", res.Log)
	}
}

// TestSendFixCarried は ADR-0068 受け入れ条件 9 の差し戻しの文: 取り込みの形の head（gate が gate/<head>.seen を控えた）で差し戻すときだけ、
// git pull --ff-only の 1 文を足す。
func TestSendFixCarried(t *testing.T) {
	d := t.TempDir()
	bin := filepath.Join(d, "bin")
	os.MkdirAll(bin, 0o755)
	os.WriteFile(filepath.Join(bin, "hc"), []byte("#!/bin/sh\nprintf '%s\\n' \"$*\" >> "+filepath.Join(d, "sent")+"\n"), 0o755)
	t.Setenv("PATH", bin+string(os.PathListSeparator)+os.Getenv("PATH"))
	const carried, plain = "1111111111111111111111111111111111111111", "2222222222222222222222222222222222222222"
	l := &ledger.Ledger{Root: d, Slug: "demo", Dir: filepath.Join(d, "kanban")}
	os.MkdirAll(filepath.Join(l.Library("D-0001"), "gate"), 0o755)
	os.WriteFile(filepath.Join(l.Library("D-0001"), "gate", carried+".seen"), nil, 0o644)
	send := func(head string) string {
		t.Helper()
		os.Remove(filepath.Join(d, "sent"))
		c := &ctx{l: l, id: "D-0001", issue: ledger.Issue{"id": "D-0001", "title": "説明を足す", "agent": "t7"}}
		c.sendFix(gateResult{Decision: "fix", Head: head, Reasons: []string{"GitHub の checks が落ちた"}}, "", &contract.Merge{})
		b, _ := os.ReadFile(filepath.Join(d, "sent"))
		return string(b)
	}
	if s := send(carried); !strings.Contains(s, "git pull --ff-only") {
		t.Errorf("取り込みの形の head の差し戻しに git pull --ff-only の 1 文が無い: %q", s)
	}
	if s := send(plain); strings.Contains(s, "git pull") {
		t.Errorf("ふつうの head の差し戻しに git pull の 1 文を足した: %q", s)
	}
}

// TestFixedAfterCarry は ADR-0068 受け入れ条件 9（ADR-0068 決めたこと 12）の問いの文: gate が最後に差し戻した判定が取り込みの形の head についてのもので、
// 担当が直して head が変わったときだけ真。
func TestFixedAfterCarry(t *testing.T) {
	d := t.TempDir()
	l := &ledger.Ledger{Root: d, Slug: "demo", Dir: filepath.Join(d, "kanban")}
	g := filepath.Join(l.Library("D-0001"), "gate")
	os.MkdirAll(g, 0o755)
	const report, carried, fixed, later = "1111111111111111111111111111111111111111", "2222222222222222222222222222222222222222",
		"3333333333333333333333333333333333333333", "4444444444444444444444444444444444444444"
	put := func(head, decision, at string) {
		os.WriteFile(filepath.Join(g, head+".json"), []byte(`{"head":"`+head+`","decision":"`+decision+`","at":"`+at+`"}`), 0o644)
	}
	c := &ctx{l: l, id: "D-0001", issue: ledger.Issue{"id": "D-0001"}}
	put(report, "needs_human", "2026-12-01T00:00:00Z")
	if c.fixedAfterCarry(fixed) {
		t.Fatal("差し戻しの無い課題で真")
	}
	put(carried, "fix", "2026-12-01T01:00:00Z")
	os.WriteFile(filepath.Join(g, carried+".seen"), nil, 0o644)
	if !c.fixedAfterCarry(fixed) {
		t.Fatal("取り込んだ head の差し戻しのあと直した head で偽")
	}
	if c.fixedAfterCarry(carried) {
		t.Fatal("差し戻した head のままで真（担当はまだ直していない）")
	}
	put(fixed, "fix", "2026-12-01T02:00:00Z") // 直した head もふつうに差し戻された
	if c.fixedAfterCarry(later) {
		t.Fatal("最後の差し戻しがふつうの head なのに真")
	}
}
