package issue

import (
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"andon/internal/contract"
	"andon/internal/dispatcher"
)

// quietSnap は、打っても何も変わらないことを見るための形: 偽の gh に打った数・merge と settle の記録・履歴の行の数・問い。
type quietSnap struct {
	calls, rows             int
	merge, settle, question string
	issue, hc               string // 課題の置き場の全部のファイル（library の gate の記録・問いの控え・予約の控えを含む）と、偽の hc に打ったもの
}

func (f *gateflow) quietSnap(id string) quietSnap {
	f.t.Helper()
	return quietSnap{
		calls:    len(f.lines(filepath.Join(f.gh, "calls"))),
		rows:     len(f.rows()),
		merge:    f.read(dispatcher.MergePath(f.l.Slug)),
		settle:   f.read(dispatcher.SettlePath(f.l.Slug)),
		question: f.read(filepath.Join(f.l.Dir, "issues", id, "questions.yaml")),
		issue:    f.tree(filepath.Join(f.l.Dir, "issues", id)),
		hc:       f.tree(f.hc),
	}
}

// tree は dir の下の全部のファイルのパスと中身を並べた文字列。
func (f *gateflow) tree(dir string) string {
	f.t.Helper()
	var b strings.Builder
	err := filepath.WalkDir(dir, func(path string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() {
			return err
		}
		body, err := os.ReadFile(path)
		if err != nil {
			return err
		}
		fmt.Fprintf(&b, "%s\n%s\n", path, body)
		return nil
	})
	if err != nil {
		f.t.Fatal(err)
	}
	return b.String()
}

// dispatcher は、andon issue merge と settle を打っても答えが変わらない間は打たない（dispatcher.MergeQuiet・SettleQuiet。
// dispatcher.md §2.1.1 の 5）。その判定が通る間に打っても、gh を 1 回も打たず、記録・履歴・問いを変えず、通知もログも返さないことを、
// merge: person の needs_human（オーナーのマージ待ち）と、作業中に戻した課題の settle で確かめる。判定の式が merge・settle の
// 早く返る道とずれたら落ちる。窓が過ぎれば判定は通らず、merge と settle は GitHub に聞く。
func TestQuietWindowsChangeNothing(t *testing.T) {
	f := newGateflow(t)
	id := f.newIssue("オーナーのマージを待つ課題", "person")
	f.toReview(id, "package/gate.json", `[]`)
	f.round(id)
	f.round(id) // 決めたあとの merge が PR の head を聞き、polled を書く
	if f.question(id, 1).From != "gate" || f.mergeRecord(id).Decision != "needs_human" {
		t.Fatalf("前提: needs_human で止まっていない: %+v", f.mergeRecord(id))
	}
	repo := ""
	for _, x := range f.list() {
		if x.Str("id") == id {
			repo = x.Str("repo")
		}
	}
	quiet := func() (bool, bool) {
		t.Helper()
		rep, err := contract.ReadReport(filepath.Join(f.l.Library(id), "report.json"))
		if err != nil {
			t.Fatal(err)
		}
		s, ok := f.settleRecord()[id]
		now := time.Now()
		return dispatcher.MergeQuiet(f.mergeRecord(id), true, true, now), dispatcher.SettleQuiet(s, ok, repo, rep, now)
	}
	mq, sq := quiet()
	if !mq || !sq {
		t.Fatalf("前提: 判定が通らない（merge %v・settle %v）: %+v %+v", mq, sq, f.mergeRecord(id), f.settleRecord()[id])
	}
	before := f.quietSnap(id)
	m, s := f.round(id)
	if after := f.quietSnap(id); after != before {
		t.Fatalf("打たずに済むと決めた間に打った merge・settle が何かを変えた:\n前 %+v\n後 %+v", before, after)
	}
	if len(m.Notify) != 0 || len(m.Log) != 0 || len(s.Notify) != 0 || len(s.Log) != 0 {
		t.Fatalf("打たずに済むと決めた間に打った merge・settle が通知かログを返した: %+v %+v", m, s)
	}

	// 窓が過ぎれば（1 分たった形）、判定は通らず、merge と settle は PR を GitHub に聞く
	f.due(id)
	f.settleDue(id)
	if mq, sq := quiet(); mq || sq {
		t.Fatalf("1 分たったのに打たずに済むと決めた（merge %v・settle %v）", mq, sq)
	}
	n := f.states()
	reads := len(f.lines(filepath.Join(f.gh, "calls")))
	f.round(id)
	if f.states() == n || len(f.lines(filepath.Join(f.gh, "calls"))) == reads {
		t.Fatal("窓が過ぎたのに merge・settle が GitHub に聞かない")
	}

	// 閉じた PR（CLOSED を聞いたあと）: settle の判定が通る間に打っても何も変えない（閉じた知らせは聞いた巡に 1 回だけ）
	f.write(filepath.Join(f.gh, "closed"), "")
	f.settleDue(id)
	f.due(id)
	f.round(id)
	if f.settleRecord()[id].State != "CLOSED" {
		t.Fatalf("前提: settle が PR を閉じたと記録しない: %+v", f.settleRecord()[id])
	}
	if mq, sq := quiet(); !sq {
		t.Fatalf("前提: 閉じた PR で settle の判定が通らない（merge %v）: %+v", mq, f.settleRecord()[id])
	}
	before = f.quietSnap(id)
	if s := f.settle(id); len(s.Notify) != 0 || len(s.Log) != 0 {
		t.Fatalf("閉じた PR で、打たずに済むと決めた間の settle が通知かログを返した: %+v", s)
	}
	if after := f.quietSnap(id); after != before {
		t.Fatalf("閉じた PR で、打たずに済むと決めた間の settle が何かを変えた:\n前 %+v\n後 %+v", before, after)
	}
	if err := os.Remove(filepath.Join(f.gh, "closed")); err != nil {
		t.Fatal(err)
	}

	// 作業中に戻した課題: settle の判定が通る間に打っても何も変えない
	f.kanban("t7", f.worktree(id), "start", id)
	if _, sq := quiet(); !sq {
		t.Fatalf("前提: 作業中の課題で settle の判定が通らない: %+v", f.settleRecord()[id])
	}
	before = f.quietSnap(id)
	if s := f.settle(id); len(s.Notify) != 0 || len(s.Log) != 0 {
		t.Fatalf("作業中の課題で、打たずに済むと決めた間の settle が通知かログを返した: %+v", s)
	}
	if after := f.quietSnap(id); after != before {
		t.Fatalf("作業中の課題で、打たずに済むと決めた間の settle が何かを変えた:\n前 %+v\n後 %+v", before, after)
	}
}
