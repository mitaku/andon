package triage

import (
	"io"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"

	ledgercli "andon/internal/ledger"
	"andon/internal/ledger/ledgertest"
)

// トリアージの apply が課題を閉じる途中（報告に「不要」の行を足す kanban report --append と、kanban done の、前・ファイルと log.jsonl の
// 間・後）のどこで止まっても、次のトリアージが同じ課題を閉じ直したあと、課題は done で、報告の「不要」の行は1つだけ。
// 打ち直しは次のトリアージ（別の id と日付）で、次の collect が課題の key を出したときだけ、その key で閉じる（done なら collect は出さない）。
// 変種: 閉じる前に報告が無い課題（足す行が報告の全部になる）・報告がある課題（行の前に改行が足される）・止まった回のあとでタイトルが
// 変わった課題（key が変わる。印は課題の id で引く）。
func TestApplyCloseNotNotedTwiceAfterAnyStop(t *testing.T) {
	const repo = "github.com/example/sample-site"
	const title = "要らない課題"
	f := ledgertest.NewFault(t)
	for _, c := range []struct {
		name    string
		report  string // 閉じる前の課題の報告（空なら報告が無い）
		retitle string // 打ち直す前に変えるタイトル（空なら変えない）
	}{
		{name: "報告が無い課題"},
		{name: "報告がある課題", report: "## Report\n書きかけ"},
		{name: "止まった回のあとでタイトルが変わった課題", retitle: "要らない課題（改め）"},
	} {
		t.Run(c.name, func(t *testing.T) {
			var l *ledger
			key := itemKey("sample-site", "T-0001", "issue", title)
			items := func(k string) []item {
				return []item{{"key": k, "decision": "close", "closing": "done", "reason": "もう要らない"}}
			}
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
				f.Kanban(root, "", nil, "add", title, "--repo", repo)
				if c.report != "" {
					f.Kanban(root, c.report, nil, "report", "T-0001")
				}
				f.Kanban(root, "", nil, "add", "トリアージ")
				f.Kanban(root, "", nil, "add", "次のトリアージ")
				l = &ledger{cli: "kanban", root: root, slug: "sample-site", dir: filepath.Join(root, "kanban"), now: time.Now()}
				// 当てる前の collect は閉じる課題の key を出す（出さなければ、下の打ち直しは何も閉じていない）
				if got := collectedKeys(t, l); !slices.Contains(got, key) {
					t.Fatalf("当てる前の collect が key %s を出さない: %v", key, got)
				}
			}
			run := func() error {
				base := filepath.Join(l.dir, "library", "triage", "2026-11-23-T-0002")
				return l.applyItems("T-0002", "2026-11-23", base, obj{"goal": "未担当を減らす"}, items(key), nil, nil, io.Discard)
			}
			retry := func() error {
				k := key
				if c.retitle != "" {
					f.Kanban(l.root, "", nil, "set", "T-0001", "title="+c.retitle)
					k = itemKey("sample-site", "T-0001", "issue", c.retitle)
				}
				if !slices.Contains(collectedKeys(t, l), k) {
					return nil // 課題はもう done で、次のトリアージは閉じに来ない
				}
				base := filepath.Join(l.dir, "library", "triage", "2026-11-24-T-0003")
				return l.applyItems("T-0003", "2026-11-24", base, obj{"goal": "未担当を減らす"}, items(k), nil, nil, io.Discard)
			}
			state := func(t *testing.T) string {
				issues, err := ledgercli.At(l.root).List()
				if err != nil {
					t.Fatal(err)
				}
				status := ""
				for _, is := range issues {
					if is.Str("id") == "T-0001" {
						status = is.Str("status")
					}
				}
				b, err := os.ReadFile(filepath.Join(l.dir, "issues", "T-0001", "report.md"))
				if err != nil {
					t.Fatal(err)
				}
				var notes []string
				for ln := range strings.Lines(string(b)) {
					if strings.HasPrefix(ln, "不要（") {
						notes = append(notes, strings.TrimSpace(ln))
					}
				}
				head := strings.TrimSuffix(c.report, "\n")
				if !strings.HasPrefix(string(b), head) {
					t.Errorf("閉じる前の報告が残らない:\n%s", b)
				}
				return "status: " + status + "\n不要の行: " + strconv.Itoa(len(notes))
			}
			f.Converge(t, ledgertest.Case{Setup: setup, Run: run, Retry: retry, State: state})
		})
	}
}

// 止まった回の印があるのに出どころの課題の報告を読めなければ、行が在るかを決められないので、足さずに誤りを返す
// （無いと読むと、止まった回の行を足し直す）。印が無ければ報告を読まない。報告が無ければ在らない。
func TestNotedRefusesUnreadableReport(t *testing.T) {
	dir := t.TempDir()
	l := &ledger{root: dir, slug: "sample-site", dir: filepath.Join(dir, "kanban")}
	report := filepath.Join(l.dir, "issues", "T-0001", "report.md")
	notes := []closingMark{{path: "x", note: "不要（T-0002・2026-11-23）: もう要らない\n"}}
	if got, err := l.noted("T-0001", notes); err != nil || got {
		t.Fatalf("報告が無いのに在ると読むか断る: %v %v", got, err)
	}
	if err := os.MkdirAll(report, 0o755); err != nil { // 報告の場所にフォルダを置いて読めなくする
		t.Fatal(err)
	}
	if got, err := l.noted("T-0001", nil); err != nil || got {
		t.Errorf("印が無いのに報告を読んで断る: %v %v", got, err)
	}
	if _, err := l.noted("T-0001", notes); err == nil || !strings.Contains(err.Error(), "課題 T-0001 の報告を読めない") {
		t.Errorf("読めない報告で断らない: %v", err)
	}
}
