package triage

import (
	"encoding/json"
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

// トリアージの apply が person の課題を足す途中で止まり、記録に足している印だけが残った key は、依頼書の出どころにその key を持つ
// 課題があれば仕分け済み、無ければ collect が出し直す。印を残したあとプロセスが終わった（kanban add を打つ前に落ちた）記録も、
// 同じ形（印があり created_issue が無い）なので同じに読む。変種: 同じタイトルで同じ秒に作った別の key の課題は足した課題と数えない・
// 判断の依頼書（出どころの行が「key / 事実」）・印より前に作った課題は読まない・依頼書を読めなければ誤り・作った課題を記録した key と
// fix の印は今までどおり仕分け済み。
func TestCollectReoffersPersonNotAdded(t *testing.T) {
	now := time.Date(2026, 12, 4, 12, 0, 0, 0, time.UTC)
	mark := "2026-12-04T10:00:00Z"
	hand, decide := "- 実機で表示を確かめる", "- どちらの画面にするか決める"
	handKey, decideKey := itemKey("demo", "T-1", "next", hand), itemKey("demo", "T-1", "next", decide)
	other := itemKey("demo", "T-1", "next", "- 別の行")
	type issue struct{ id, title, created, brief string }
	for _, c := range []struct {
		name    string
		issues  []issue
		records []map[string]any
		dir     string // 依頼書の代わりにフォルダを置く課題（読めない依頼書）
		offered []string
		missing []string
		err     string
	}{
		{name: "課題を足す前に止まった（落ちた・プロセスが終わった）",
			records: []map[string]any{{"key": handKey, "decision": "person", "adding": true, "adding_at": mark}},
			offered: []string{handKey}},
		{name: "手作業の課題を足した",
			issues:  []issue{{"T-2", "実機で表示を確かめる", "2026-12-04T10:00:00Z", "出どころ: " + handKey + "\nオーナーにしかできない理由: 実機\n"}},
			records: []map[string]any{{"key": handKey, "decision": "person", "adding": true, "adding_at": mark}},
			missing: []string{handKey}},
		{name: "判断の課題を足した",
			issues: []issue{{"T-2", "どちらの画面にするか（オーナーの判断待ち）", "2026-12-04T10:00:01Z",
				"# どちらの画面にするか（オーナーの判断待ち）\n\nオーナーの判断を待つ課題。\n\n出どころ: " + decideKey + " / トリアージは種類を決めきれなかった: x\nkind: users\n"}},
			records: []map[string]any{{"key": decideKey, "decision": "person", "adding": true, "adding_at": mark}},
			missing: []string{decideKey}},
		{name: "同じタイトルで同じ秒に作った別の key の課題",
			issues:  []issue{{"T-2", "実機で表示を確かめる", "2026-12-04T10:00:00Z", "出どころ: " + other + "\n"}},
			records: []map[string]any{{"key": handKey, "decision": "person", "adding": true, "adding_at": mark}},
			offered: []string{handKey}},
		{name: "印より前に作った課題の依頼書は読まない",
			issues:  []issue{{"T-2", "実機で表示を確かめる", "2026-12-04T09:59:59Z", "出どころ: " + handKey + "\n"}},
			records: []map[string]any{{"key": handKey, "decision": "person", "adding": true, "adding_at": mark}},
			offered: []string{handKey}},
		{name: "依頼書を読めない",
			issues:  []issue{{"T-2", "実機で表示を確かめる", "2026-12-04T10:00:00Z", ""}},
			dir:     "T-2",
			records: []map[string]any{{"key": handKey, "decision": "person", "adding": true, "adding_at": mark}},
			err:     "課題 T-2 の依頼書を読めない"},
		{name: "作った課題を記録した key と fix の印",
			records: []map[string]any{{"key": handKey, "decision": "person", "created_issue": "T-9"},
				{"key": decideKey, "decision": "fix", "adding": true, "adding_at": mark}},
			missing: []string{handKey, decideKey}},
	} {
		t.Run(c.name, func(t *testing.T) {
			dir := t.TempDir()
			t.Setenv("PATH", filepath.Join(dir, "nobin"))
			write := func(path, body string, mode os.FileMode) {
				t.Helper()
				if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
					t.Fatal(err)
				}
				if err := os.WriteFile(path, []byte(body), mode); err != nil {
					t.Fatal(err)
				}
			}
			list := []map[string]any{{"id": "T-1", "title": "元の課題", "status": "done", "created": "2026-12-01T00:00:00Z"}}
			for _, is := range c.issues {
				list = append(list, map[string]any{"id": is.id, "title": is.title, "status": "todo", "created": is.created, "who": "person"})
				if is.id == c.dir {
					if err := os.MkdirAll(filepath.Join(dir, "kanban", "issues", is.id, "brief.md"), 0o755); err != nil {
						t.Fatal(err)
					}
				} else {
					write(filepath.Join(dir, "kanban", "issues", is.id, "brief.md"), is.brief, 0o644)
				}
			}
			b, err := json.Marshal(list)
			if err != nil {
				t.Fatal(err)
			}
			write(filepath.Join(dir, "list.json"), string(b)+"\n", 0o644)
			cli := filepath.Join(dir, "cli")
			write(cli, "#!/bin/sh\nwhile IFS= read -r ln; do printf '%s\\n' \"$ln\"; done < '"+filepath.Join(dir, "list.json")+"'\n", 0o755)
			write(filepath.Join(dir, "kanban", "issues", "T-1", "report.md"), "## Report\n作業\n## Next\n"+hand+"\n"+decide+"\n", 0o644)
			rec, err := json.Marshal(map[string]any{"collected": "2026-12-04T09:00:00Z", "items": c.records})
			if err != nil {
				t.Fatal(err)
			}
			write(filepath.Join(dir, "kanban", "library", "triage", "2026-12-04-T-0.json"), string(rec), 0o644)
			l := &ledger{cli: cli, root: dir, slug: "demo", dir: filepath.Join(dir, "kanban"), now: now}
			items, err := l.collect()
			if c.err != "" {
				if err == nil || !strings.Contains(err.Error(), c.err) {
					t.Fatalf("依頼書を読めないのに断らない: %v", err)
				}
				return
			}
			if err != nil {
				t.Fatal(err)
			}
			keys := make([]string, len(items))
			for i, it := range items {
				keys[i] = it.Key
			}
			for _, k := range c.offered {
				if !slices.Contains(keys, k) {
					t.Errorf("課題を足していない key %s を collect が出し直さない: %v", k, keys)
				}
			}
			for _, k := range c.missing {
				if slices.Contains(keys, k) {
					t.Errorf("仕分け済みの key %s を collect が出し直す", k)
				}
			}
		})
	}
}
