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

func newEngineerStaleFixture(t *testing.T) *engineerStaleFixture {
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
func (f *engineerStaleFixture) align(have gate.Mark) (string, []string) {
	f.t.Helper()
	is, err := f.l.Show("T-0001")
	if err != nil {
		f.t.Fatal(err)
	}
	os.Remove(filepath.Join(f.gh, "posted"))
	c := &ctx{l: f.l, id: "T-0001", issue: is}
	var res contract.Settle
	c.alignMark("example/sample-site", f.head, have, &res)
	return f.read("posted"), res.Log
}

var docGreen = gate.Mark{State: "success"}

// ADR-0086 決めたこと 3: 文書の PR は、既定ブランチで検査の置き場が動いても緑を保つ（古い base で赤にしない）。
// 既定ブランチとの比べ・PR のファイル・ruleset を聞かない。偽の gh は、聞かれたら古い base に当たる答えを返す。
func TestAlignMarkEngineerStaleBase(t *testing.T) {
	stale := `{"ahead_by":2,"files":[{"filename":"tests/adr-index.sh","previous_filename":null}]}`
	own := `[[{"filename":"docs/adr/0002-design.md"},{"filename":"tests/adr-index.sh"}]]`
	t.Run("分かれ目より後に検査の置き場が変わっても緑を保つ", func(t *testing.T) {
		f := newEngineerStaleFixture(t)
		f.answer("compare", stale)
		f.answer("files", own)
		if posted, log := f.align(docGreen); posted != "" {
			t.Errorf("古い base の文書の PR の緑を書き直した: %q\nlog: %v", posted, log)
		}
		if posted, log := f.align(gate.Mark{}); !strings.Contains(posted, "statuses/"+f.head) || !strings.Contains(posted, "state=success") {
			t.Errorf("古い base の文書の PR に緑を書かない: %q\nlog: %v", posted, log)
		}
		if a := f.read("asked"); a != "" {
			t.Errorf("既定ブランチとの比べ・PR のファイル・ruleset を聞いた: %q", a)
		}
	})
	t.Run("前のバージョンが書いた古い base の赤を緑に直す", func(t *testing.T) {
		f := newEngineerStaleFixture(t)
		f.answer("compare", stale)
		if posted, log := f.align(gate.Mark{State: "failure"}); !strings.Contains(posted, "state=success") {
			t.Errorf("古い base の赤を残した: %q\nlog: %v", posted, log)
		}
	})
	t.Run("比べが読めなくても印を決める", func(t *testing.T) {
		f := newEngineerStaleFixture(t)
		f.fail("compare")
		f.fail("rules")
		if posted, log := f.align(gate.Mark{}); !strings.Contains(posted, "state=success") {
			t.Errorf("比べが読めないので緑を書かない: %q\nlog: %v", posted, log)
		}
	})
	t.Run("古い base で止めたら、緑を黄にする", func(t *testing.T) {
		f := newEngineerStaleFixture(t)
		f.run("set", "T-0001", "hold=T-0009")
		f.answer("compare", stale)
		if posted, log := f.align(docGreen); !strings.Contains(posted, "state=pending") {
			t.Errorf("止めた文書の PR の緑を黄にしない: %q\nlog: %v", posted, log)
		}
	})
}
