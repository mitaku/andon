package waiting

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"andon/internal/ledger/ledgertest"
)

// andon issue start が断る、Chief Engineer の文書の PR が main に入る前の課題（文書から切った課題）を、stackable に出さない。
// 切った課題の見分け方は start と同じ ledger.DesignCut。GitHub を読まないので、片付いた Chief Engineer の課題は結果の記録が
// merged のときだけ待ち終えたと読む。StackOf（start が積む前に打つ）の答えは変えない（start の断る条件を変えない）。
func TestStackableWaitsForDesign(t *testing.T) {
	const repo = "repo: github.com/example/sample-site"
	const docPR = "https://github.com/example/sample-site/pull/77"
	base := func(f *fake, nextKeys ...string) {
		f.issue("S-0001", "review", "profile: claude", "merge: person", repo)
		f.report("S-0001")
		f.gate("S-0001", head, "2026-11-21T03:10:00Z", "approve", false)
		f.row("2026-11-21T03:00:00Z", "terminal:t9", "S-0001", `{"status":"review"}`)
		keys := []string{"profile: claude", repo}
		if !slices.ContainsFunc(nextKeys, func(k string) bool { return strings.HasPrefix(k, "after:") }) {
			keys = append(keys, "after: [S-0001]")
		}
		f.issue("S-0002", "queued", append(keys, nextKeys...)...)
	}
	ce := func(f *fake, status string, keys ...string) {
		f.issue("S-0005", status, append([]string{"profile: chief-engineer", repo, "branch: andon/S-0005-design"}, keys...)...)
		f.write("kanban/issues/S-0005/library/report.json", `{"commit": "`+head+`", "pr": "`+docPR+`"}`)
	}
	cases := []struct {
		name      string
		set       func(f *fake)
		stackable bool
	}{
		{"Chief Engineer の課題が無い", func(f *fake) { base(f) }, true},
		{"parent が作業中の Chief Engineer の課題", func(f *fake) { ce(f, "review"); base(f, "parent: S-0005") }, false},
		{"parent をたどると作業中の Chief Engineer の課題", func(f *fake) {
			ce(f, "doing")
			f.issue("S-0004", "todo", "profile: claude", repo, "parent: S-0005")
			base(f, "parent: S-0004")
		}, false},
		{"after に片付いたがマージ済みと読めない Chief Engineer の課題", func(f *fake) {
			ce(f, "done")
			base(f, "after: [S-0001, S-0005]")
		}, false},
		{"依頼書が文書の PR を指す", func(f *fake) {
			ce(f, "review")
			base(f)
			f.write("kanban/issues/S-0002/brief.md", "ADR は #77 で決めた。\n")
		}, false},
		{"links が文書の PR を指す", func(f *fake) { ce(f, "review"); base(f, "links: [example/sample-site#77]") }, false},
		{"依頼書が文書の branch を指す", func(f *fake) {
			ce(f, "review")
			base(f)
			f.write("kanban/issues/S-0002/brief.md", "andon/S-0005-design の ADR を読む\n")
		}, false},
		{"関係の無い作業中の Chief Engineer の課題", func(f *fake) {
			ce(f, "review")
			base(f)
			f.write("kanban/issues/S-0002/brief.md", "#770 と andon/S-0005-design-x は別のもの\n")
		}, true},
		{"YAML の merge key で parent を持つ（kanban の CLI は読まないが、隠す側に倒れる）", func(f *fake) {
			ce(f, "review")
			base(f, "x: &p\n  parent: S-0005", "<<: *p")
		}, false},
		{"片付いたが結果の記録が無い", func(f *fake) { ce(f, "done"); base(f, "parent: S-0005") }, false},
		{"片付いたが結果の記録が closed", func(f *fake) {
			ce(f, "done")
			f.write("kanban/issues/S-0005/library/outcome.json", `{"result": "closed"}`)
			base(f, "parent: S-0005")
		}, false},
		{"片付いて文書の PR がマージ済み", func(f *fake) {
			ce(f, "done")
			f.write("kanban/issues/S-0005/library/outcome.json", `{"result": "merged"}`)
			base(f, "parent: S-0005")
		}, true},
		{"片付いた文書を書かなかった課題", func(f *fake) {
			f.issue("S-0005", "done", "profile: chief-engineer", repo)
			base(f, "parent: S-0005")
		}, true},
		{"Chief Engineer の課題の report.json が読めない", func(f *fake) {
			ce(f, "done")
			f.write("kanban/issues/S-0005/library/report.json", "{")
			base(f)
		}, false},
		{"読めない issue.yaml がある", func(f *fake) {
			base(f)
			f.write("kanban/issues/S-0009/issue.yaml", "id: [\n")
		}, false},
		{"parent が正規でない id", func(f *fake) { ce(f, "review"); base(f, "parent: S-5") }, false},
		{"after が正規でない id の片付いたがマージ済みと読めない Chief Engineer の課題", func(f *fake) { ce(f, "done"); base(f, "after: [S-1, S-05]") }, false},
		{"親の parent が正規でない id", func(f *fake) {
			ce(f, "doing")
			f.issue("S-0004", "todo", "profile: claude", repo, "parent: S-5")
			base(f, "parent: S-4")
		}, false},
		{"最後の列が done でない kanban で、片付いて文書の PR がマージ済み", func(f *fake) {
			f.write("kanban/config.yaml", "version: 3\nprefix: S\nchief_of_staff: t1\ncolumns: [todo, queued, doing, review, closed]\n")
			ce(f, "closed")
			f.write("kanban/issues/S-0005/library/outcome.json", `{"result": "merged"}`)
			base(f, "parent: S-5")
		}, true},
		{"最後の列が done でない kanban で、done の字面の Chief Engineer の課題は片付いていない", func(f *fake) {
			f.write("kanban/config.yaml", "version: 3\nprefix: S\nchief_of_staff: t1\ncolumns: [todo, queued, doing, review, done, closed]\n")
			ce(f, "done")
			f.write("kanban/issues/S-0005/library/outcome.json", `{"result": "merged"}`)
			base(f, "parent: S-0005")
		}, false},
		{"依頼書が読む上限を超える", func(f *fake) {
			ce(f, "review")
			base(f)
			f.write("kanban/issues/S-0002/brief.md", strings.Repeat("あ", maxBriefBytes/3+1))
		}, false},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			f := newFake(t, 2)
			c.set(f)
			r := f.read()
			got := slices.Equal(r.Stackable, []Stack{{ID: "S-0002", On: "S-0001"}})
			if got != c.stackable || !got && len(r.Stackable) != 0 {
				t.Fatalf("stackable %v（積める: %t のはず）", r.Stackable, c.stackable)
			}
			// StackOf は文書の待ちを見ない（start は waitDesign で先に断り、そのあとの積む確かめは今までどおり）
			if _, why, err := StackOf(f.root, "S-0002", now); err != nil || why != "" {
				t.Fatalf("StackOf の答えが変わった: 理由 %q・%v", why, err)
			}
		})
	}
}

// 依頼書が普通のファイルでない（読めない）と、文書の PR を指すか決められないので積めると出さない。
func TestStackableDesignBriefUnreadable(t *testing.T) {
	f := newFake(t, 2)
	f.issue("S-0005", "review", "profile: chief-engineer", "repo: github.com/example/sample-site")
	f.issue("S-0001", "review", "profile: claude", "merge: person", "repo: github.com/example/sample-site")
	f.report("S-0001")
	f.gate("S-0001", head, "2026-11-21T03:10:00Z", "approve", false)
	f.row("2026-11-21T03:00:00Z", "terminal:t9", "S-0001", `{"status":"review"}`)
	f.issue("S-0002", "queued", "profile: claude", "repo: github.com/example/sample-site", "after: [S-0001]")
	if err := os.MkdirAll(filepath.Join(f.root, "kanban/issues/S-0002/brief.md"), 0o755); err != nil {
		t.Fatal(err)
	}
	if r := f.read(); len(r.Stackable) != 0 {
		t.Fatalf("読めない依頼書で積めると出した: %v", r.Stackable)
	}
}

// 文書の待ちを決められずに積める課題を隠したときは、warn に理由を出す（積める課題が無いのと見分けられるように）。
func TestStackableDesignWarns(t *testing.T) {
	cases := []struct {
		name string
		set  func(f *fake)
		want string
	}{
		{"Chief Engineer の課題の report.json が読めない", func(f *fake) {
			f.write("kanban/issues/S-0005/library/report.json", "{")
		}, "S-0005 の report.json が読めない"},
		{"依頼書が読めない", func(f *fake) {
			if err := os.MkdirAll(filepath.Join(f.root, "kanban/issues/S-0002/brief.md"), 0o755); err != nil {
				t.Fatal(err)
			}
		}, "S-0002 の依頼書が読めない"},
		{"依頼書が読む上限を超える", func(f *fake) {
			f.write("kanban/issues/S-0002/brief.md", strings.Repeat("a", maxBriefBytes+1))
		}, "S-0002 の依頼書が読めない"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			f := newFake(t, 2)
			f.issue("S-0005", "done", "profile: chief-engineer", "repo: github.com/example/sample-site")
			f.issue("S-0001", "review", "profile: claude", "merge: person", "repo: github.com/example/sample-site")
			f.report("S-0001")
			f.gate("S-0001", head, "2026-11-21T03:10:00Z", "approve", false)
			f.row("2026-11-21T03:00:00Z", "terminal:t9", "S-0001", `{"status":"review"}`)
			f.issue("S-0002", "queued", "profile: claude", "repo: github.com/example/sample-site", "after: [S-0001]")
			c.set(f)
			f.write("kanban/log.jsonl", ledgertest.Log(t, f.log...))
			r, warn, err := Read(f.root, now)
			if err != nil {
				t.Fatal(err)
			}
			if len(r.Stackable) != 0 || !slices.ContainsFunc(warn, func(w string) bool { return strings.Contains(w, c.want) }) {
				t.Fatalf("stackable %v・warn %q（%q を含むはず）", r.Stackable, warn, c.want)
			}
		})
	}
}

// DesignWait は片付いていない課題のうち、文書の PR が main に入るのを待つ課題（andon issue start が断る課題）。Chief Engineer の
// 課題そのもの・parent のあるレビュアーの課題・片付いた課題・関係の無い課題は入れない。読めない issue.yaml がある kanban では、
// 待つのでなく決められないだけなので入れない。
func TestDesignWaitListsCutIssues(t *testing.T) {
	const repo = "repo: github.com/example/sample-site"
	setup := func(f *fake) {
		f.issue("S-0005", "review", "profile: chief-engineer", repo, "branch: andon/S-0005-design")
		f.write("kanban/issues/S-0005/library/report.json", `{"commit": "`+head+`", "pr": "https://github.com/example/sample-site/pull/77"}`)
		f.issue("S-0002", "todo", "profile: claude", repo, "parent: S-5")
		f.issue("S-0003", "todo", "profile: claude", repo)
		f.issue("S-0004", "done", "profile: claude", repo, "parent: S-0005")
		f.issue("S-0006", "todo", "profile: codex-review", repo, "parent: S-0005")
	}
	f := newFake(t, 2)
	setup(f)
	if r := f.read(); !slices.Equal(r.DesignWait, []string{"S-0002"}) {
		t.Fatalf("DesignWait = %v（S-0002 だけのはず）", r.DesignWait)
	}
	f = newFake(t, 2)
	setup(f)
	f.write("kanban/issues/S-0009/issue.yaml", "id: [\n")
	if r := f.read(); len(r.DesignWait) != 0 {
		t.Fatalf("読めない issue.yaml のある kanban で DesignWait に入れた: %v", r.DesignWait)
	}
	// 決められないだけの課題（積める課題の見分けでは待つ側に倒す）は入れない: 待つのが文書でなく壊れたファイルか、
	// start が GitHub を読んで起動するかもしれない課題で、空きの知らせから黙って消えると誰も気づかない
	for name, set := range map[string]func(f *fake){
		"Chief Engineer の課題の report.json が読めない": func(f *fake) { f.write("kanban/issues/S-0005/library/report.json", "{") },
		"依頼書が読めない": func(f *fake) {
			f.issue("S-0007", "todo", "profile: claude", repo)
			if err := os.MkdirAll(filepath.Join(f.root, "kanban/issues/S-0007/brief.md"), 0o755); err != nil {
				t.Fatal(err)
			}
		},
		"片付いた Chief Engineer の課題の文書の PR がマージ済みと読めない": func(f *fake) {
			f.issue("S-0005", "done", "profile: chief-engineer", repo, "branch: andon/S-0005-design")
		},
		// 変種: 同じ道（report.json を読む・依頼書を読む・結果の記録を読む）を別の形で決められなくする
		"Chief Engineer の課題の report.json がフォルダ": func(f *fake) {
			if err := os.Remove(filepath.Join(f.root, "kanban/issues/S-0005/library/report.json")); err != nil {
				t.Fatal(err)
			}
			if err := os.MkdirAll(filepath.Join(f.root, "kanban/issues/S-0005/library/report.json"), 0o755); err != nil {
				t.Fatal(err)
			}
		},
		"依頼書が読む上限を超える": func(f *fake) {
			f.issue("S-0007", "todo", "profile: claude", repo)
			f.write("kanban/issues/S-0007/brief.md", strings.Repeat("a", maxBriefBytes+1))
		},
		"片付いた Chief Engineer の課題の結果の記録が closed": func(f *fake) {
			f.issue("S-0005", "done", "profile: chief-engineer", repo, "branch: andon/S-0005-design")
			f.write("kanban/issues/S-0005/library/outcome.json", `{"result": "closed"}`)
		},
	} {
		f := newFake(t, 2)
		setup(f)
		set(f)
		if r := f.read(); slices.ContainsFunc(r.DesignWait, func(id string) bool { return id != "S-0002" }) ||
			!strings.HasPrefix(name, "依頼書が") && len(r.DesignWait) != 0 {
			t.Errorf("%s: 決められないだけの課題を DesignWait に入れた: %v", name, r.DesignWait)
		}
	}
}
