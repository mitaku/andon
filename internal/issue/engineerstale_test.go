package issue

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"andon/internal/contract"
	"andon/internal/gate"
	"andon/internal/ledger"
	"andon/internal/ledger/ledgertest"
)

// engineerStaleFixture は、review にいる Chief Engineer の文書の PR の課題と、GitHub の答えをファイルで切り替える偽の gh。
// 偽の gh は、ファイルがあればその中身を返し、<名前>.fail があれば落ちる。印を書く呼び出しは posted に控える。
type engineerStaleFixture struct {
	t    *testing.T
	l    *ledger.Ledger
	gh   string // 答えのファイルの置き場
	head string
}

func newEngineerStaleFixture(t *testing.T, strip string) *engineerStaleFixture {
	t.Helper()
	const repo = "github.com/example/sample-site"
	bin := ledgertest.Kanban(t)
	fake := filepath.Join(t.TempDir(), "bin")
	d := t.TempDir()
	if err := os.MkdirAll(fake, 0o755); err != nil {
		t.Fatal(err)
	}
	gh := `#!/bin/sh
d=` + d + `
answer() { if [ -e "$d/$1.fail" ]; then echo "gh: $1 offline" >&2; exit 1; fi; cat "$d/$1"; }
case "$*" in
  "api repos/example/sample-site/compare/"*) echo "$*" >> "$d/asked"; answer compare ;;
  "api --paginate --slurp repos/example/sample-site/pulls/7/files") echo PRFILES >> "$d/asked"; answer files ;;
  "api repos/example/sample-site/rules/branches/"*) echo "$*" >> "$d/asked"; answer rules ;;
  "api -X POST repos/example/sample-site/statuses/"*) echo "$*" >> "$d/posted" ;;
  *) echo "unexpected gh $*" >&2; exit 99 ;;
esac
`
	if err := os.WriteFile(filepath.Join(fake, "gh"), []byte(gh), 0o755); err != nil {
		t.Fatal(err)
	}
	for name, body := range map[string]string{
		"compare": `{"ahead_by":0,"files":[]}`,
		"files":   `[[{"filename":"docs/adr/0002-design.md"}]]`,
		"rules":   `[]`,
	} {
		if err := os.WriteFile(filepath.Join(d, name), []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	t.Setenv("PATH", fake+string(os.PathListSeparator)+bin+string(os.PathListSeparator)+os.Getenv("PATH"))
	t.Setenv("HOME", filepath.Join(t.TempDir(), "home"))
	t.Setenv("XDG_STATE_HOME", filepath.Join(t.TempDir(), "state"))
	t.Setenv("ANDON_WORKSPACE", t.TempDir())
	pkg := t.TempDir()
	t.Setenv("ANDON_HOME", pkg)
	t.Setenv("CLAUDE_CONFIG_DIR", "")
	t.Setenv("CODEX_HOME", "")
	t.Setenv("HC_TERMINAL_ID", "t5")
	// 条件表はパッケージのもの（検査の置き場の読みは repo の行だけを使う）に repo の行を重ねる
	pb, err := os.ReadFile(filepath.Join("..", "..", "package", "gate.json"))
	if err != nil {
		t.Fatal(err)
	}
	table := map[string]any{}
	if err := json.Unmarshal(pb, &table); err != nil {
		t.Fatal(err)
	}
	table["repos"] = map[string]any{}
	if strip != "" {
		table["repos"] = map[string]any{repo: map[string]any{"strip_prefix": strip}}
	}
	b, _ := json.Marshal(table)
	if err := os.WriteFile(filepath.Join(pkg, "gate.json"), b, 0o644); err != nil {
		t.Fatal(err)
	}
	root := filepath.Join(t.TempDir(), "sample-site")
	t.Setenv("KANBAN_ROOT", root)
	f := &engineerStaleFixture{t: t, l: ledger.At(root), gh: d, head: strings.Repeat("c", 40)}
	f.run("init", "--root", root, "--prefix", "T", "--repo", repo)
	f.run("config", "set", "chief_of_staff=t5")
	f.run("add", "設計の文書", "--repo", repo, "--profile", "chief-engineer")
	f.run("start", "T-0001")
	f.run("review", "T-0001")
	return f
}

func (f *engineerStaleFixture) run(args ...string) {
	f.t.Helper()
	if out, err := f.l.Run("", args...); err != nil {
		f.t.Fatalf("kanban %v: %v %s", args, err, out)
	}
}

func (f *engineerStaleFixture) answer(name, body string) {
	f.t.Helper()
	if err := os.WriteFile(filepath.Join(f.gh, name), []byte(body), 0o644); err != nil {
		f.t.Fatal(err)
	}
}

func (f *engineerStaleFixture) fail(name string) { f.answer(name+".fail", "") }

func (f *engineerStaleFixture) read(name string) string {
	b, err := os.ReadFile(filepath.Join(f.gh, name))
	if err != nil && !os.IsNotExist(err) {
		f.t.Fatal(err)
	}
	return string(b)
}

// align は settle の印を揃える読みを 1 回打ち、書いた印の行（無ければ空）と log を返す。
func (f *engineerStaleFixture) align(base string, have gate.Mark) (string, []string) {
	f.t.Helper()
	is, err := f.l.Show("T-0001")
	if err != nil {
		f.t.Fatal(err)
	}
	os.Remove(filepath.Join(f.gh, "posted"))
	c := &ctx{l: f.l, id: "T-0001", issue: is}
	var res contract.Settle
	c.alignMark("example/sample-site", "7", f.head, base, have, &res)
	return f.read("posted"), res.Log
}

var docGreen = gate.Mark{State: "success"}

// ADR-0056 決めたこと 19: 文書の PR の印を、実装の PR の gate の「base が古い」と同じ読みで決める。
func TestAlignMarkEngineerStaleBase(t *testing.T) {
	stale := `{"ahead_by":2,"files":[{"filename":"tests/adr-index.sh","previous_filename":null}]}`
	t.Run("分かれ目より後に検査の置き場が変わったら赤", func(t *testing.T) {
		f := newEngineerStaleFixture(t, "")
		f.answer("compare", stale)
		posted, log := f.align("main", docGreen)
		if !strings.Contains(posted, "statuses/"+f.head) || !strings.Contains(posted, "state=failure") || !strings.Contains(posted, "tests/adr-index.sh") {
			t.Errorf("古い base の文書の PR を赤にしない: %q\nlog: %v", posted, log)
		}
		if a := f.read("asked"); !strings.Contains(a, "compare/"+f.head+"...main") || !strings.Contains(a, "rules/branches/main") {
			t.Errorf("PR の base と比べていない・ruleset を PR の base で読んでいない: %q", a)
		}
	})
	t.Run("検査の置き場でない変更だけなら緑", func(t *testing.T) {
		f := newEngineerStaleFixture(t, "")
		f.answer("compare", `{"ahead_by":1,"files":[{"filename":"docs/m.md","previous_filename":null}]}`)
		posted, log := f.align("main", gate.Mark{})
		if !strings.Contains(posted, "state=success") {
			t.Errorf("古くない文書の PR に緑を書かない: %q\nlog: %v", posted, log)
		}
	})
	t.Run("一覧が上限で切れたら赤", func(t *testing.T) {
		f := newEngineerStaleFixture(t, "")
		var files []string
		for i := range 300 {
			files = append(files, `{"filename":"docs/f`+string(rune('a'+i%26))+`.md","previous_filename":null}`)
		}
		f.answer("compare", `{"ahead_by":300,"files":[`+strings.Join(files, ",")+`]}`)
		if posted, log := f.align("main", docGreen); !strings.Contains(posted, "state=failure") {
			t.Errorf("読み切れない比べで緑を残す: %q\nlog: %v", posted, log)
		}
	})
	t.Run("PR 自身が検査の置き場を変え、既定ブランチが進んだら赤", func(t *testing.T) {
		f := newEngineerStaleFixture(t, "")
		f.answer("compare", `{"ahead_by":1,"files":[{"filename":"docs/m.md","previous_filename":null}]}`)
		f.answer("files", `[[{"filename":"docs/adr/0002-design.md"},{"filename":"tests/adr-index.sh"}]]`)
		if posted, log := f.align("main", docGreen); !strings.Contains(posted, "state=failure") {
			t.Errorf("逆の向きの古い base で緑を残す: %q\nlog: %v", posted, log)
		}
	})
	t.Run("既定ブランチが進んでいなければ PR のファイルを聞かない", func(t *testing.T) {
		f := newEngineerStaleFixture(t, "")
		f.fail("files")
		if posted, log := f.align("main", gate.Mark{}); !strings.Contains(posted, "state=success") || strings.Contains(f.read("asked"), "PRFILES") {
			t.Errorf("進んでいないのに PR のファイルを聞いた・緑を書かない: %q asked=%q\nlog: %v", posted, f.read("asked"), log)
		}
	})
	t.Run("strip_prefix を外して置き場を見る", func(t *testing.T) {
		f := newEngineerStaleFixture(t, "sub/")
		f.answer("compare", `{"ahead_by":1,"files":[{"filename":"sub/tests/x.sh","previous_filename":null}]}`)
		if posted, log := f.align("main", docGreen); !strings.Contains(posted, "state=failure") {
			t.Errorf("strip_prefix の下の検査の置き場を見ない: %q\nlog: %v", posted, log)
		}
	})
	t.Run("条件表に repo の行が無くても置き場を見る", func(t *testing.T) {
		f := newEngineerStaleFixture(t, "")
		f.answer("compare", stale)
		if posted, log := f.align("main", docGreen); !strings.Contains(posted, "state=failure") {
			t.Errorf("repo の行の無い文書の PR で緑を残す: %q\nlog: %v", posted, log)
		}
	})
	t.Run("base の最新を求める ruleset が働く repo では見ない", func(t *testing.T) {
		f := newEngineerStaleFixture(t, "")
		f.answer("compare", stale)
		f.answer("rules", `[{"type":"required_status_checks","parameters":{"strict_required_status_checks_policy":true,"required_status_checks":[{"context":"andon/gate"}]}}]`)
		if posted, log := f.align("main", gate.Mark{}); !strings.Contains(posted, "state=success") {
			t.Errorf("働く repo で古い base を見た: %q\nlog: %v", posted, log)
		}
	})
	for _, c := range []struct{ name, fail, compare string }{
		{"比べ", "compare", stale},
		{"PR のファイル", "files", `{"ahead_by":1,"files":[{"filename":"docs/m.md","previous_filename":null}]}`},
	} {
		t.Run(c.name+"を読めなければ印を変えない", func(t *testing.T) {
			f := newEngineerStaleFixture(t, "")
			f.answer("compare", c.compare)
			f.fail(c.fail)
			for _, have := range []gate.Mark{{}, {State: "failure"}} {
				posted, log := f.align("main", have)
				if posted != "" || !strings.Contains(strings.Join(log, "\n"), "base が古いかを読めない") {
					t.Errorf("読めないのに印を書いた・log に書かない（前は %q）: %q\nlog: %v", have.State, posted, log)
				}
			}
		})
	}
	t.Run("ruleset が読めなければ働かない repo と読んで赤（gate と同じ）", func(t *testing.T) {
		f := newEngineerStaleFixture(t, "")
		f.answer("compare", stale)
		f.fail("rules")
		if posted, log := f.align("main", docGreen); !strings.Contains(posted, "state=failure") {
			t.Errorf("ruleset が読めないので緑を残した: %q\nlog: %v", posted, log)
		}
	})
	t.Run("PR の向き先が空なら印を変えない", func(t *testing.T) {
		f := newEngineerStaleFixture(t, "")
		if posted, log := f.align("", gate.Mark{}); posted != "" || f.read("asked") != "" {
			t.Errorf("向き先の無い PR に印を書いた・聞いた: %q %q\nlog: %v", posted, f.read("asked"), log)
		}
	})
	t.Run("止めていて読めなければ、緑を黄にする", func(t *testing.T) {
		f := newEngineerStaleFixture(t, "")
		f.run("set", "T-0001", "hold=T-0009")
		f.fail("compare")
		if posted, log := f.align("main", docGreen); !strings.Contains(posted, "state=pending") {
			t.Errorf("止めた文書の PR の緑を、比べが読めないので残した: %q\nlog: %v", posted, log)
		}
	})
	t.Run("古い base で止めたら、緑を黄でなく赤にする", func(t *testing.T) {
		f := newEngineerStaleFixture(t, "")
		f.run("set", "T-0001", "hold=T-0009")
		f.answer("compare", stale)
		if posted, log := f.align("main", docGreen); !strings.Contains(posted, "state=failure") {
			t.Errorf("止めた古い base の文書の PR の緑を赤にしない: %q\nlog: %v", posted, log)
		}
	})
	t.Run("古い base で止めても、赤を黄にしない", func(t *testing.T) {
		f := newEngineerStaleFixture(t, "")
		f.run("set", "T-0001", "hold=T-0009")
		f.answer("compare", stale)
		if posted, log := f.align("main", gate.Mark{State: "failure"}); posted != "" {
			t.Errorf("古い base の赤を、止めたので黄にした: %q\nlog: %v", posted, log)
		}
	})
}
