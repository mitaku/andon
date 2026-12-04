package triage

import (
	"fmt"
	"io"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	ledgercli "andon/internal/ledger"
	"andon/internal/ledger/ledgertest"
)

// トリアージの apply が person（判断・手作業）をオーナーの課題にする途中で止まっても、課題を足したあとなら、次の collect は
// 同じ key を出し直さない（出し直すと、次のトリアージが同じ key からもう1つ課題を足す。手作業はタイトルの重なりも見ない）。
// 止める所は kanban に書く所の全部（オーナーの課題の add・set・ask と、手作業の add・set の、前・ファイルと log.jsonl の間・後）。
func TestApplyPersonNotAddedTwiceAfterAnyStop(t *testing.T) {
	const repo = "github.com/example/sample-site"
	const hand = "- 実機で表示を確かめる"
	const decide = "- どちらの画面にするか決める"
	f := ledgertest.NewFault(t)
	var l *ledger
	base := ""
	handKey := itemKey("sample-site", "T-0001", "next", hand)
	decideKey := itemKey("sample-site", "T-0001", "next", decide)
	items := func() []item {
		return []item{
			{"key": handKey, "decision": "person", "only_owner": "実機はオーナーの手元にだけある", "question": "実機で表示を確かめる",
				"reason": "目視が完了条件"},
			{"key": decideKey, "decision": "person", "kind": "users", "question": "どちらの画面にするか",
				"options": []any{"一覧", "表"}, "reason": "使い勝手の好み"},
		}
	}
	// 項目の key ごとに、その項目が足す課題のタイトル
	titles := map[string]string{handKey: "実機で表示を確かめる", decideKey: "どちらの画面にするか" + ownerSuffix}
	setup := func(t *testing.T) {
		t.Setenv("HC_TERMINAL_ID", "t5")
		// collect は hc で端末の一覧を読む。セルの本物を読まないよう、端末の無い偽の hc を置く
		bin := t.TempDir()
		if err := os.WriteFile(filepath.Join(bin, "hc"), []byte("#!/bin/sh\necho '{\"terminals\": []}'\n"), 0o755); err != nil {
			t.Fatal(err)
		}
		t.Setenv("PATH", bin+string(os.PathListSeparator)+os.Getenv("PATH"))
		root := filepath.Join(t.TempDir(), "sample-site")
		f.Kanban(root, "", nil, "init", "--root", root, "--prefix", "T", "--repo", repo)
		f.Kanban(root, "", nil, "config", "set", "chief_of_staff=t5")
		f.Kanban(root, "", nil, "add", "元の課題", "--repo", repo)
		f.Kanban(root, "", []string{"HC_TERMINAL_ID=t6"}, "start", "T-0001")
		f.Kanban(root, "## Report\n作業した\n## Next\n"+hand+"\n"+decide+"\n", []string{"HC_TERMINAL_ID=t6"}, "report", "T-0001")
		f.Kanban(root, "", []string{"HC_TERMINAL_ID=t6"}, "review", "T-0001")
		f.Kanban(root, "", nil, "add", "トリアージ")
		l = &ledger{cli: "kanban", root: root, slug: "sample-site", dir: filepath.Join(root, "kanban"), now: time.Now()}
		base = filepath.Join(l.dir, "library", "triage", "2026-11-23-T-0002")
		// 当てる前の collect は2つの key を出す（出さなければ、下の「出し直さない」は何も見ていない）
		got := collectedKeys(t, l)
		for _, k := range []string{handKey, decideKey} {
			if !slices.Contains(got, k) {
				t.Fatalf("当てる前の collect が key %s を出さない: %v", k, got)
			}
		}
	}
	run := func() error {
		data := obj{"goal": "未担当を減らす"}
		return l.applyItems("T-0002", "2026-11-23", base, data, items(), nil, nil, io.Discard)
	}
	after := func(t *testing.T, n int) {
		issues, err := ledgercli.At(l.root).List()
		if err != nil {
			t.Fatal(err)
		}
		got := collectedKeys(t, l)
		for key, title := range titles {
			added := slices.ContainsFunc(issues, func(is ledgercli.Issue) bool { return is.Str("title") == title })
			if added && slices.Contains(got, key) {
				t.Errorf("%d 番目の所で止めたあと、課題「%s」を足したのに、次の collect が同じ key %s を出し直す（次のトリアージが2つ目の課題を足す）", n, title, key)
			}
			// 課題を足す前に止まった key は、記録で仕分け済みにせず、次の collect が出し直す（出さないと、課題の無いまま key が消える）
			if !added && !slices.Contains(got, key) {
				t.Errorf("%d 番目の所で止めたあと、課題「%s」は無いのに、次の collect が key %s を出さない（課題の無いまま仕分け済みになる）", n, title, key)
			}
		}
	}
	f.Converge(t, ledgertest.Case{Setup: setup, Run: run, After: after})
}

func collectedKeys(t *testing.T, l *ledger) []string {
	t.Helper()
	items, err := l.collect()
	if err != nil {
		t.Fatal(err)
	}
	keys := make([]string, len(items))
	for i, it := range items {
		keys[i] = it.Key
	}
	return keys
}

// unmarkPerson の変種: 印より前に作った同じタイトルの課題（前のトリアージが足して片付いた課題・判断の person が使い回す課題）は
// 足した課題と数えずに外す。印より後の課題は足した課題と数えて残す。kanban を読めなければ外さずに残し、誤りの文で key を名指す。
func TestUnmarkPersonVariants(t *testing.T) {
	const title = "実機で表示を確かめる"
	key := "sample-site:T-0001:next:" + strings.Repeat("0", 40)
	newLedger := func(t *testing.T, list string, rc int) *ledger {
		t.Helper()
		dir := t.TempDir()
		cli := filepath.Join(dir, "kanban")
		if err := os.WriteFile(filepath.Join(dir, "list.json"), []byte(list), 0o644); err != nil {
			t.Fatal(err)
		}
		script := fmt.Sprintf("#!/bin/sh\n[ \"$1\" = list ] || exit 9\ncat '%s'\nexit %d\n", filepath.Join(dir, "list.json"), rc)
		if err := os.WriteFile(cli, []byte(script), 0o755); err != nil {
			t.Fatal(err)
		}
		return &ledger{cli: cli, root: dir, slug: "sample-site", dir: filepath.Join(dir, "kanban"), now: time.Now()}
	}
	mark := "2026-12-04T10:00:00Z"
	for _, c := range []struct {
		name, list string
		rc         int
		kept       bool
		say        string
	}{
		{"印より前の同じタイトルの課題", `[{"id":"T-0002","title":"` + title + `","status":"done","created":"2026-12-04T09:59:59Z"}]`, 0, false, ""},
		{"同じ秒に作った課題", `[{"id":"T-0002","title":"` + title + `","status":"todo","created":"2026-12-04T10:00:00Z"}]`, 0, true, ""},
		{"印より後の課題", `[{"id":"T-0002","title":"` + title + `","status":"todo","created":"2026-12-04T10:00:03Z"}]`, 0, true, ""},
		{"タイトルの違う課題", `[{"id":"T-0002","title":"別の課題","status":"todo","created":"2026-12-04T10:00:03Z"}]`, 0, false, ""},
		{"kanban list が落ちる", `[]`, 1, true, "key " + key + " は記録に残した"},
		{"kanban list が読めない", `not json`, 0, true, "key " + key + " は記録に残した"},
	} {
		t.Run(c.name, func(t *testing.T) {
			l := newLedger(t, c.list, c.rc)
			it := item{"key": key, "decision": "person", "only_owner": "実機はオーナーの手元にだけある", "question": title, "adding": true, "adding_at": mark}
			done := []item{{"key": "other", "decision": "close"}, it}
			saves := 0
			cause := fmt.Errorf("kanban: stopped")
			err := l.unmarkPerson(it, &done, func() error { saves++; return nil }, cause)
			if err == nil || !strings.Contains(err.Error(), "kanban: stopped") {
				t.Fatalf("落ちた誤りを返さない: %v", err)
			}
			if kept := len(done) == 2; kept != c.kept {
				t.Errorf("記録に残したか %v（want %v）: %v", kept, c.kept, done)
			}
			if !c.kept && saves != 1 {
				t.Errorf("外したのに記録を書き直さない（%d 回）", saves)
			}
			if c.say != "" && !strings.Contains(err.Error(), c.say) {
				t.Errorf("残したことを言わない: %v", err)
			}
		})
	}
}
