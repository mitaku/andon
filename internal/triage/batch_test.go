package triage

import (
	"encoding/json"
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
	"andon/internal/task"
)

// batchSetup は、元の課題（報告の Next に hands の行）と、トリアージの課題を置いた kanban を、本物の kanban の CLI を包んだ偽の
// CLI（f）で作る。collect が読む hc は端末の無い偽物。
func batchSetup(t *testing.T, f *ledgertest.Fault, hands []string) *ledger {
	t.Helper()
	const repo = "github.com/example/sample-site"
	t.Setenv("HC_TERMINAL_ID", "t5")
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
	f.Kanban(root, "## Report\n作業した\n## Next\n"+strings.Join(hands, "\n")+"\n", []string{"HC_TERMINAL_ID=t6"}, "report", "T-0001")
	f.Kanban(root, "", []string{"HC_TERMINAL_ID=t6"}, "review", "T-0001")
	f.Kanban(root, "", nil, "add", "トリアージ")
	return &ledger{cli: "kanban", root: root, slug: "sample-site", dir: filepath.Join(root, "kanban"), now: time.Now()}
}

// batchState は、束（予約キー batch を持つ課題）の状態・印と、記録の足した行の番号と鍵と、依頼書と、課題の数を、比べられる文字列にする。
func batchState(t *testing.T, l *ledger) string {
	t.Helper()
	cli := ledgercli.At(l.root)
	issues, err := cli.List()
	if err != nil {
		t.Fatal(err)
	}
	var b strings.Builder
	fmt.Fprintf(&b, "issues %d\n", len(issues))
	for _, is := range issues {
		id := is.Str("id")
		if is.Str("batch") == "" {
			fmt.Fprintf(&b, "issue %s title=%s who=%s only_owner=%s\n", id, is.Str("title"), is.Str("who"), is.Str("only_owner"))
			continue
		}
		fmt.Fprintf(&b, "batch %s status=%s batch=%s later=%s who=%s\n", id, is.Str("status"), is.Str("batch"), is.Str("later"), is.Str("who"))
		rows, err := task.Read(cli, id)
		if err != nil {
			t.Fatal(err)
		}
		for _, r := range rows {
			fmt.Fprintf(&b, "row %s %s %d %s %s\n", id, r.Event, r.N, r.Key, r.Text)
		}
		brief, _ := os.ReadFile(filepath.Join(l.dir, "issues", id, "brief.md"))
		fmt.Fprintf(&b, "brief %s\n%s", id, brief)
	}
	return b.String()
}

// handItem は、key の手作業の person（束 batch の行。batch が空なら束でない呼ぶ手作業）。
func handItem(key, question, batch string) item {
	it := item{"key": key, "decision": "person", "only_owner": "手元の画面はオーナーにだけ見える", "question": question,
		"reason": "目視が完了条件", "steps": "operate.md の置き直す節", "check": "無し", "due": "次の作り直し"}
	if batch != "" {
		it["batch"], it["see"] = batch, true
	} else {
		it["later"] = false
	}
	return it
}

// トリアージの apply に、batch が rebuild の手作業の項目を 2 つ渡すと、課題は 1 本の束で行が 2 行になる。kanban に書くどの所
// （束の add・set、依頼書の brief の、前・ファイルと log.jsonl の間・後）で止めても、次のトリアージ（collect が出し直した key を
// 同じ判定で当て直す）のあと、束は 1 本で行は 2 行のまま、止めなかった回と同じ課題と記録と依頼書に揃う（ADR-0074 受け入れ条件 14）。
// 前からある置いてある束があれば、新しい束を作らずにそこへ足す。
func TestApplyBatchRowsConvergeAfterAnyStop(t *testing.T) {
	hands := []string{"- 部品を置き直して画面を見る", "- ボードの Done を見る"}
	for _, pre := range []bool{false, true} {
		t.Run(fmt.Sprintf("置いてある束が前から在る=%v", pre), func(t *testing.T) {
			f := ledgertest.NewFault(t)
			var l *ledger
			var keys []string
			tries := 0
			apply := func(only []string) error {
				var items []item
				for i, k := range keys {
					if only == nil || slices.Contains(only, k) {
						items = append(items, handItem(k, strings.TrimPrefix(hands[i], "- "), task.Rebuild))
					}
				}
				tries++
				base := filepath.Join(l.dir, "library", "triage", fmt.Sprintf("2026-12-%02d-T-0002", tries))
				return l.applyItems("T-0002", "2026-12-08", base, obj{"goal": "未担当を減らす"}, items, nil, nil, io.Discard)
			}
			f.Converge(t, ledgertest.Case{
				Setup: func(t *testing.T) {
					l = batchSetup(t, f, hands)
					keys = []string{itemKey("sample-site", "T-0001", "next", hands[0]), itemKey("sample-site", "T-0001", "next", hands[1])}
					if pre {
						w := task.Work{Text: "前からある行", OnlyOwner: "x", Key: "pre", Batch: task.Rebuild}
						if _, err := task.Create(ledgercli.At(l.root), w, time.Now(), true); err != nil {
							t.Fatal(err)
						}
					}
					tries = 0
				},
				Run: func() error { return apply(nil) },
				// 次のトリアージ: collect が出し直した key だけを、同じ判定で当てる
				Retry: func() error {
					got := collectedKeys(t, l)
					var offered []string
					for _, k := range keys {
						if slices.Contains(got, k) {
							offered = append(offered, k)
						}
					}
					if len(offered) == 0 {
						return nil
					}
					return apply(offered)
				},
				Tries: 2,
				State: func(t *testing.T) string {
					s := batchState(t, l)
					want := 2
					if pre {
						want = 3
					}
					if strings.Count(s, "\nbatch ") != 1 || strings.Count(s, " add ") != want {
						t.Errorf("束が 1 本で行が %d 行でない:\n%s", want, s)
					}
					return s
				},
			})
		})
	}
}

// batch の無い手作業の項目は、今までどおり 1 本の課題になり、依頼書は ADR-0074 決めたこと 12 の型（してほしいこと・オーナーにしか
// できない理由・出どころ・期限の目安・手順の正・済んだかの確かめ・済んだら Chief of Staff に言う）の順である（受け入れ条件 14）。
func TestApplyHandWorkBriefOrder(t *testing.T) {
	hands := []string{"- 実機で表示を確かめる"}
	f := ledgertest.NewFault(t)
	l := batchSetup(t, f, hands)
	key := itemKey("sample-site", "T-0001", "next", hands[0])
	base := filepath.Join(l.dir, "library", "triage", "2026-12-08-T-0002")
	if err := l.applyItems("T-0002", "2026-12-08", base, obj{"goal": "g"}, []item{handItem(key, "実機で表示を確かめる", "")}, nil, nil, io.Discard); err != nil {
		t.Fatal(err)
	}
	b, err := os.ReadFile(base + ".json")
	if err != nil {
		t.Fatal(err)
	}
	var rec struct {
		Items []struct {
			Created string `json:"created_issue"`
		} `json:"items"`
	}
	if err := json.Unmarshal(b, &rec); err != nil || len(rec.Items) != 1 || rec.Items[0].Created == "" {
		t.Fatalf("記録: %s %v", b, err)
	}
	id := rec.Items[0].Created
	is, err := ledgercli.At(l.root).Show(id)
	if err != nil || is.Str("who") != "person" || is.Str("only_owner") != "手元の画面はオーナーにだけ見える" || is.Str("batch") != "" || is.Str("title") != "実機で表示を確かめる" {
		t.Fatalf("手作業の課題: %v %v", is, err)
	}
	brief, _ := os.ReadFile(filepath.Join(l.dir, "issues", id, "brief.md"))
	want := "してほしいこと: 実機で表示を確かめる\nオーナーにしかできない理由: 手元の画面はオーナーにだけ見える\n出どころ: " + key +
		"\n期限の目安: 次の作り直し\n手順の正: operate.md の置き直す節\n済んだかの確かめ: 無し\n済んだら Chief of Staff に言う。\n"
	if string(brief) != want {
		t.Errorf("依頼書の型が違う:\n%s\nwant\n%s", brief, want)
	}
}

// 束に足す手作業の person を、Chief of Staff でない端末で当てると、kanban にも記録の置き場にも手を入れずに断る（束を作るときに
// 置いておく印を書く。ADR-0074 決めたこと 12 の細部）。
func TestApplyBatchRefusedFromNonChiefOfStaff(t *testing.T) {
	hands := []string{"- 部品を置き直して画面を見る"}
	f := ledgertest.NewFault(t)
	l := batchSetup(t, f, hands)
	key := itemKey("sample-site", "T-0001", "next", hands[0])
	lib := filepath.Join(l.dir, "issues", "T-0002", "library")
	if err := os.MkdirAll(lib, 0o755); err != nil {
		t.Fatal(err)
	}
	items, err := l.collect()
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(lib, "items.json"), marshalJSON(obj{"items": items, "commits": map[string]string{"github.com/example/sample-site": strings.Repeat("a", 40)}}), 0o644); err != nil {
		t.Fatal(err)
	}
	it := handItem(key, "部品を置き直して画面を見る", task.Rebuild)
	it["commit"] = strings.Repeat("a", 40)
	b, _ := json.Marshal(obj{"goal": "g", "collected": "2026-12-08T00:00:00Z", "items": []any{it}})
	if err := os.WriteFile(filepath.Join(lib, "decisions.json"), b, 0o644); err != nil {
		t.Fatal(err)
	}
	before := batchState(t, l)
	t.Setenv("HC_TERMINAL_ID", "t9")
	err = runApply(l, "T-0002", 3, false, time.Now(), io.Discard)
	if err == nil || !strings.Contains(err.Error(), "batch で束に足すのは Chief of Staff の端末だけ") {
		t.Fatalf("断らないか理由が違う: %v", err)
	}
	if after := batchState(t, l); after != before {
		t.Errorf("断ったのに kanban が変わった:\n%s", after)
	}
	if _, err := os.Stat(filepath.Join(l.dir, "library", "triage")); err == nil {
		t.Error("断ったのに記録の置き場を作った")
	}
}

// トリアージの apply が束の行を足す途中で止まったら、次の collect は、束の記録に鍵のある行の key を出し直さず、鍵の無い行の key を
// 出し直す（足した手作業の読み方を、依頼書の出どころの行でなく束の記録の出どころの鍵で決める。前からある束は印より前に作られている）。
// 変種: 束をこの apply が作る（印より後に作った課題）・前からある置いてある束（印より前に作った課題）。kanban に書く所で止める
// ので、行を記録に足した直後に落ちた回は作れない。その回は TestCollectReoffersBatchRowNotAdded が記録を直に置いて見る。
func TestCollectReadsBatchKeysAfterAnyStop(t *testing.T) {
	for _, pre := range []bool{false, true} {
		t.Run(fmt.Sprintf("置いてある束が前から在る=%v", pre), func(t *testing.T) { collectReadsBatchKeys(t, pre) })
	}
}

func collectReadsBatchKeys(t *testing.T, pre bool) {
	hands := []string{"- 部品を置き直して画面を見る", "- ボードの Done を見る"}
	f := ledgertest.NewFault(t)
	var l *ledger
	var keys []string
	f.Converge(t, ledgertest.Case{
		Setup: func(t *testing.T) {
			l = batchSetup(t, f, hands)
			keys = []string{itemKey("sample-site", "T-0001", "next", hands[0]), itemKey("sample-site", "T-0001", "next", hands[1])}
			if pre {
				// 前からある置いてある束（印より前に作った課題。作った時刻を前の日にする）
				cli := ledgercli.At(l.root)
				cli.Env = []string{"DECK_NOW=2026-12-01T00:00:00Z"}
				w := task.Work{Text: "前からある行", OnlyOwner: "x", Key: "pre", Batch: task.Rebuild}
				if _, err := task.Create(cli, w, time.Now(), true); err != nil {
					t.Fatal(err)
				}
			}
		},
		Run: func() error {
			items := []item{handItem(keys[0], "部品を置き直して画面を見る", task.Rebuild), handItem(keys[1], "ボードの Done を見る", task.Rebuild)}
			base := filepath.Join(l.dir, "library", "triage", "2026-12-08-T-0002")
			return l.applyItems("T-0002", "2026-12-08", base, obj{"goal": "g"}, items, nil, nil, io.Discard)
		},
		After: func(t *testing.T, n int) {
			cli := ledgercli.At(l.root)
			issues, err := cli.List()
			if err != nil {
				t.Fatal(err)
			}
			have, err := task.Keys(cli, issues)
			if err != nil {
				t.Fatal(err)
			}
			got := collectedKeys(t, l)
			for _, k := range keys {
				switch {
				case have[k] && slices.Contains(got, k):
					t.Errorf("%d 番目の所で止めたあと、束に足した行の key %s を collect が出し直す", n, k)
				case !have[k] && !slices.Contains(got, k):
					t.Errorf("%d 番目の所で止めたあと、束に無い行の key %s を collect が出さない（行の無いまま仕分け済みになる）", n, k)
				}
			}
		},
	})
}

// トリアージの apply が束の行を記録に足した直後に落ちた（記録には足している印だけが残る）なら、次の collect は、束の記録に鍵のある
// key を出し直さない。束は印より前に作った課題でもよい（依頼書と作った時刻では決めない）。記録に鍵の無い key は出し直す。束の記録を
// 読めなければ、足したかを決められないので誤り。
func TestCollectReoffersBatchRowNotAdded(t *testing.T) {
	hand, other := "- 部品を置き直して画面を見る", "- ボードの Done を見る"
	handKey, otherKey := itemKey("demo", "T-1", "next", hand), itemKey("demo", "T-1", "next", other)
	mark := "2026-12-04T10:00:00Z"
	row := `{"event":"add","n":1,"at":"2026-12-01T00:00:00Z","do":"see","text":"部品を置き直して画面を見る","only_owner":"x","from":"` + handKey + `","key":"` + handKey + `"}` + "\n"
	for _, c := range []struct {
		name, record string
		offered      []string
		missing      []string
		err          string
	}{
		{name: "束の記録に鍵がある", record: row, offered: []string{otherKey}, missing: []string{handKey}},
		{name: "束の記録に鍵が無い", record: "", offered: []string{handKey, otherKey}},
		{name: "束の記録を読めない", record: "{\n", err: "束 T-2 の記録の 1 行目"},
	} {
		t.Run(c.name, func(t *testing.T) {
			dir := t.TempDir()
			t.Setenv("PATH", filepath.Join(dir, "nobin"))
			write := func(path, body string) {
				t.Helper()
				if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
					t.Fatal(err)
				}
				if err := os.WriteFile(path, []byte(body), 0o755); err != nil {
					t.Fatal(err)
				}
			}
			list, _ := json.Marshal([]map[string]any{
				{"id": "T-1", "title": "元の課題", "status": "done", "created": "2026-12-01T00:00:00Z"},
				// 置いてある束（印より後に作った課題。依頼書を記録より先に書く）
				{"id": "T-2", "title": task.Title(task.Rebuild), "status": "todo", "created": "2026-12-05T00:00:00Z", "who": "person", "batch": task.Rebuild, "later": "x"},
			})
			write(filepath.Join(dir, "list.json"), string(list)+"\n")
			cli := filepath.Join(dir, "cli")
			write(cli, "#!/bin/sh\nwhile IFS= read -r ln; do printf '%s\\n' \"$ln\"; done < '"+filepath.Join(dir, "list.json")+"'\n")
			write(filepath.Join(dir, "kanban", "issues", "T-1", "report.md"), "## Report\n作業\n## Next\n"+hand+"\n"+other+"\n")
			// 束の依頼書が出どころの行を行頭に持っていても、足したかは記録だけで決める
			write(filepath.Join(dir, "kanban", "issues", "T-2", "brief.md"), "# 束\n出どころ: "+handKey+"\n出どころ: "+otherKey+"\n")
			if c.record != "" {
				write(filepath.Join(dir, "kanban", "issues", "T-2", "library", "batch.jsonl"), c.record)
			}
			rec, _ := json.Marshal(map[string]any{"collected": "2026-12-04T09:00:00Z", "items": []map[string]any{
				{"key": handKey, "decision": "person", "batch": task.Rebuild, "adding": true, "adding_at": mark},
				{"key": otherKey, "decision": "person", "batch": task.Rebuild, "adding": true, "adding_at": mark}}})
			write(filepath.Join(dir, "kanban", "library", "triage", "2026-12-04-T-0.json"), string(rec))
			l := &ledger{cli: cli, root: dir, slug: "demo", dir: filepath.Join(dir, "kanban"), now: time.Date(2026, 12, 4, 12, 0, 0, 0, time.UTC)}
			items, err := l.collect()
			if c.err != "" {
				if err == nil || !strings.Contains(err.Error(), c.err) {
					t.Fatalf("束の記録を読めないのに断らない: %v", err)
				}
				return
			}
			if err != nil {
				t.Fatal(err)
			}
			var keys []string
			for _, it := range items {
				keys = append(keys, it.Key)
			}
			for _, k := range c.offered {
				if !slices.Contains(keys, k) {
					t.Errorf("束に無い行の key %s を collect が出し直さない: %v", k, keys)
				}
			}
			for _, k := range c.missing {
				if slices.Contains(keys, k) {
					t.Errorf("束の記録に鍵のある key %s を collect が出し直す", k)
				}
			}
		})
	}
}
