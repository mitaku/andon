package issue

import (
	"bytes"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// edit-check の判定（contract.md §9）。kanban の CLI は ready と同じ偽物で、課題 T-0001 の worktree は f.wt。
// hc は読まない（HC_TERMINAL_ID を空にし、id を引数で渡す）。hc を読ませるのは editCheckHC。
func (f *fixture) editCheck(in string) string {
	f.t.Setenv("HC_TERMINAL_ID", "")
	return f.runEditCheck([]string{"T-0001"}, in)
}

func (f *fixture) runEditCheck(args []string, in string) string {
	if _, ok := f.task["repo"]; !ok {
		f.task["repo"] = "github.com/example/app"
	}
	f.write("show-T-0001.json", js(map[string]any{"issue": f.task}))
	var out, errb bytes.Buffer
	if rc := editCheck(args, strings.NewReader(in), &out, &errb); rc != 0 {
		f.t.Fatalf("rc=%d stderr=%s", rc, errb.String())
	}
	return out.String()
}

// editCheckHC は自分の端末を t1（ラベル issue=T-0001、作られた時刻 created）にし、偽の hc で id を省いて回す。
func (f *fixture) editCheckHC(in string, created time.Time) string {
	return f.editCheckHCLabels(in, created, map[string]any{"issue": "T-0001", "project": "proj"}, "")
}

// editCheckHCLabels は端末のラベルを labels にし、偽の hc の get の前に before（sh の文）を打たせて回す。
func (f *fixture) editCheckHCLabels(in string, created time.Time, labels map[string]any, before string) string {
	dir := f.t.TempDir()
	self := map[string]any{"address": "t1", "state": "live", "created_ms": created.UnixMilli(), "labels": labels}
	os.WriteFile(filepath.Join(dir, "hc-t1.json"), []byte(js(self)), 0o644)
	os.WriteFile(filepath.Join(dir, "hc"), []byte(`#!/bin/sh
d=$(dirname "$0")
`+before+`
case $1 in
  get) cat "$d/hc-$2.json" 2>/dev/null || exit 3 ;;
  *) exit 99 ;;
esac
`), 0o755)
	f.t.Setenv("PATH", dir+string(os.PathListSeparator)+os.Getenv("PATH"))
	f.t.Setenv("HC_TERMINAL_ID", "t1")
	return f.runEditCheck(nil, in)
}

// editIn は書く道具の PreToolUse の入力を返す（トランスクリプトは lines を書いたもの）。
func (f *fixture) editIn(tool, path string, lines ...map[string]any) string {
	var in map[string]any
	json.Unmarshal([]byte(f.transcript(lines...)), &in)
	key := "file_path"
	if tool == "NotebookEdit" {
		key = "notebook_path"
	}
	return js(map[string]any{"hook_event_name": "PreToolUse", "tool_name": tool, "tool_input": map[string]any{key: path, "content": "x"},
		"transcript_path": in["transcript_path"], "cwd": f.wt})
}

func denied(out string) bool {
	var v map[string]map[string]string
	if json.Unmarshal([]byte(out), &v) != nil {
		return false
	}
	h := v["hookSpecificOutput"]
	return h["hookEventName"] == "PreToolUse" && h["permissionDecision"] == "deny" &&
		strings.Contains(h["permissionDecisionReason"], agentID) && !strings.Contains(h["permissionDecisionReason"], "\n")
}

// 根拠の形: 反論役を裏のサブエージェントで起動し、結果が届く前に同じ worktree のファイルを Edit・Write で書き換えた。
func TestEditCheckDeniesWhileSubagentPending(t *testing.T) {
	f := newFixture(t)
	at := time.Now().Add(-time.Minute).UTC().Format(time.RFC3339Nano)
	for _, tool := range []string{"Edit", "Write", "MultiEdit", "NotebookEdit"} {
		for name, path := range map[string]string{
			"worktree の中のファイル":       filepath.Join(f.wt, "internal", "a_test.go"),
			"まだ無いフォルダの新しいファイル":       filepath.Join(f.wt, "new", "dir", "b.go"),
			"worktree の中の相対パス":       "docs/a.md",
			"worktree を .. で出入りするパス": filepath.Join(f.wt, "x", "..", "c.md"),
		} {
			if out := f.editCheck(f.editIn(tool, path, bgAgent(at))); !denied(out) {
				t.Errorf("%s %s: 結果が届く前のサブエージェントがあるのに断らなかった: %q", tool, name, out)
			}
		}
	}
	// 片方だけ届いた（もう1つの反論役がまだ動いている）
	other := bgAgent(at)
	other["toolUseResult"].(map[string]any)["agentId"] = "a0000000000000001"
	if out := f.editCheck(f.editIn("Edit", filepath.Join(f.wt, "a.go"), other, bgAgent(at), delivered("a0000000000000001"))); !denied(out) {
		t.Errorf("1つ目の結果だけが届いたのに断らなかった: %q", out)
	}
	// symlink で worktree を指すパス
	link := filepath.Join(t.TempDir(), "link")
	if err := os.Symlink(f.wt, link); err != nil {
		t.Fatal(err)
	}
	if out := f.editCheck(f.editIn("Write", filepath.Join(link, "d.md"), bgAgent(at))); !denied(out) {
		t.Errorf("symlink 越しに worktree へ書くのを断らなかった: %q", out)
	}
}

// 結果が届いたあと・サブエージェントが無い・worktree の外・ほかの道具・読めない入力は今までどおり通す。
func TestEditCheckPasses(t *testing.T) {
	f := newFixture(t)
	at := time.Now().Add(-time.Minute).UTC().Format(time.RFC3339Nano)
	in := filepath.Join(f.wt, "a.go")
	outside := filepath.Join(filepath.Dir(f.wt), "wt-other", "a.go")
	for name, s := range map[string]string{
		"結果が渡された":                 f.editIn("Edit", in, bgAgent(at), delivered(agentID)),
		"結果が積まれた":                 f.editIn("Edit", in, bgAgent(at), queued(agentID)),
		"TaskStop で止めた":           f.editIn("Edit", in, bgAgent(at), taskStop(agentID)),
		"2時間より前の起動":               f.editIn("Edit", in, bgAgent(time.Now().Add(-maxBackground-time.Minute).UTC().Format(time.RFC3339Nano))),
		"裏のサブエージェントが無い":           f.editIn("Edit", in),
		"裏の Bash だけ":              f.editIn("Edit", in, bgBash(at)),
		"Monitor だけ":              f.editIn("Edit", in, bgMonitor(time.Now().Add(-time.Minute), 30*60*1000, false)),
		"サブエージェントの中の起動":           f.editIn("Edit", in, func() map[string]any { l := bgAgent(at); l["isSidechain"] = true; return l }()),
		"worktree の外":             f.editIn("Edit", outside, bgAgent(at)),
		"名前が worktree で始まる隣のフォルダ": f.editIn("Write", f.wt+"-x/a.go", bgAgent(at)),
		"kanban の library":        f.editIn("Write", filepath.Join(f.root, "kanban", "issues", "T-0001", "library", "journal.md"), bgAgent(at)),
		"Bash の道具":                strings.Replace(f.editIn("Edit", in, bgAgent(at)), `"Edit"`, `"Bash"`, 1),
		"Read の道具":                strings.Replace(f.editIn("Edit", in, bgAgent(at)), `"Edit"`, `"Read"`, 1),
		"トランスクリプトがフォルダ":           js(map[string]any{"tool_name": "Edit", "tool_input": map[string]any{"file_path": in}, "transcript_path": f.wt}),
		"トランスクリプトが無い":             js(map[string]any{"tool_name": "Edit", "tool_input": map[string]any{"file_path": in}, "transcript_path": "/nonexistent/s.jsonl"}),
		"壊れた入力":                   "not json",
		"空の入力":                    "",
	} {
		if out := f.editCheck(s); out != "" {
			t.Errorf("%s: 通すはずの書き込みを断った: %s", name, out)
		}
	}
	// 課題の worktree が読めない（kanban に無い）
	f.task["worktree"] = ""
	if out := f.editCheck(f.editIn("Edit", in, bgAgent(at))); out != "" {
		t.Errorf("worktree の無い課題で断った: %s", out)
	}
}

// hc の中では、自分の端末が作られる前に起動したサブエージェント（起き直す前のセッションのもの）を数えない。
// 端末のラベル issue= から課題を引く。端末が読めなければ通す。
func TestEditCheckOwnTerminal(t *testing.T) {
	f := newFixture(t)
	created := time.Now().Add(-time.Hour)
	in := filepath.Join(f.wt, "a.go")
	after := bgAgent(created.Add(time.Minute).UTC().Format(time.RFC3339Nano))
	before := bgAgent(created.Add(-time.Minute).UTC().Format(time.RFC3339Nano))
	if out := f.editCheckHC(f.editIn("Edit", in, after), created); !denied(out) {
		t.Errorf("端末のあとに起動したサブエージェントの結果を待つ間の書き込みを断らなかった: %q", out)
	}
	if out := f.editCheckHC(f.editIn("Edit", in, before), created); out != "" {
		t.Errorf("端末より前に起動したサブエージェント（起き直す前）で断った: %s", out)
	}
	if out := f.editCheckHC(f.editIn("Edit", in, after), time.UnixMilli(0)); out != "" {
		t.Errorf("端末の作られた時刻が読めないのに断った: %s", out)
	}
	f.t.Setenv("HC_TERMINAL_ID", "t9") // 偽の hc に無い端末
	if out := f.runEditCheck(nil, f.editIn("Edit", in, after)); out != "" {
		t.Errorf("端末が読めないのに断った: %s", out)
	}
}

// Chief Engineer は読むだけのサブエージェントを裏に回し、待つ間も worktree の docs/ に文書を書く（CE skill）。stop-check と同じく外す。
func TestEditCheckPassesChiefEngineer(t *testing.T) {
	f := newFixture(t)
	at := time.Now().Add(-time.Minute).UTC().Format(time.RFC3339Nano)
	f.task["profile"] = "chief-engineer"
	if out := f.editCheck(f.editIn("Write", filepath.Join(f.wt, "docs", "design.md"), bgAgent(at))); out != "" {
		t.Errorf("Chief Engineer の課題で書き込みを断った: %s", out)
	}
	for _, p := range []string{"claude", "claude-medium", "claude-review"} {
		f.task["profile"] = p
		if out := f.editCheck(f.editIn("Write", filepath.Join(f.wt, "docs", "design.md"), bgAgent(at))); !denied(out) {
			t.Errorf("profile %s の課題で断らなかった: %q", p, out)
		}
	}
}

// worktree の外に置いた、worktree の中のまだ無いものを指す symlink（行き先の無い symlink）越しに書くと、Write はリンクを辿って
// worktree に作る。外のパスとして通さない。
func TestEditCheckDanglingSymlink(t *testing.T) {
	f := newFixture(t)
	at := time.Now().Add(-time.Minute).UTC().Format(time.RFC3339Nano)
	out := t.TempDir()
	link := func(name, to string) string {
		p := filepath.Join(out, name)
		if err := os.Symlink(to, p); err != nil {
			t.Fatal(err)
		}
		return p
	}
	rel, err := filepath.Rel(out, filepath.Join(f.wt, "zz-rel.go"))
	if err != nil {
		t.Fatal(err)
	}
	direct := link("dangling", filepath.Join(f.wt, "zz-new.go"))
	for name, p := range map[string]string{
		"行き先の無い symlink":             direct,
		"相対で書いた行き先の無い symlink":       link("relative", rel),
		"行き先の無い symlink を指す symlink": link("chain", direct),
		"行き先の無いフォルダの symlink の下":     filepath.Join(link("dir", filepath.Join(f.wt, "newdir")), "a.go"),
	} {
		if o := f.editCheck(f.editIn("Write", p, bgAgent(at))); !denied(o) {
			t.Errorf("%s: worktree の中へ辿る書き込みを断らなかった: %q", name, o)
		}
	}
	// 行き先の無い symlink が worktree の外を指すなら通す。輪になった symlink も止まって通す
	link("loop-a", filepath.Join(out, "loop-b"))
	link("loop-b", filepath.Join(out, "loop-a"))
	for name, p := range map[string]string{
		"外を指す行き先の無い symlink": link("outside", filepath.Join(out, "nothing", "x.go")),
		"輪になった symlink":      filepath.Join(out, "loop-a"),
	} {
		if o := f.editCheck(f.editIn("Write", p, bgAgent(at))); o != "" {
			t.Errorf("%s: worktree の外への書き込みを断った: %s", name, o)
		}
	}
}

// 端末のラベルに issue= が無い・形が違う端末は担当でないので通す。hc が返らなくても、フックの期限（10 秒）より前に通す。
func TestEditCheckTerminalLabelsAndHang(t *testing.T) {
	f := newFixture(t)
	created := time.Now().Add(-time.Hour)
	in := f.editIn("Edit", filepath.Join(f.wt, "a.go"), bgAgent(created.Add(time.Minute).UTC().Format(time.RFC3339Nano)))
	for name, labels := range map[string]map[string]any{
		"issue の無い端末":   {"role": "chief-of-staff"},
		"issue の形が違う端末": {"issue": "not-an-id"},
	} {
		if out := f.editCheckHCLabels(in, created, labels, ""); out != "" {
			t.Errorf("%s: 担当でない端末で断った: %s", name, out)
		}
	}
	start := time.Now()
	if out := f.editCheckHCLabels(in, created, map[string]any{"issue": "T-0001"}, "sleep 30"); out != "" {
		t.Errorf("hc が返らないのに断った: %s", out)
	}
	if d := time.Since(start); d > 8*time.Second {
		t.Errorf("hc が返らない間、%v 待った（フックの期限 10 秒の前に通す）", d)
	}
}

// 直した疑いの変種: 端末のラベルから課題を引く道の Chief Engineer と、子を持たずに固まる hc。
func TestEditCheckVariants(t *testing.T) {
	f := newFixture(t)
	created := time.Now().Add(-time.Hour)
	in := f.editIn("Write", filepath.Join(f.wt, "docs", "d.md"), bgAgent(created.Add(time.Minute).UTC().Format(time.RFC3339Nano)))
	f.task["profile"] = "chief-engineer"
	if out := f.editCheckHC(in, created); out != "" {
		t.Errorf("ラベルから引いた Chief Engineer の課題で断った: %s", out)
	}
	f.task["profile"] = "claude"
	start := time.Now()
	if out := f.editCheckHCLabels(in, created, map[string]any{"issue": "T-0001"}, "exec sleep 30"); out != "" {
		t.Errorf("hc が返らない（exec sleep）のに断った: %s", out)
	}
	if d := time.Since(start); d > 8*time.Second {
		t.Errorf("hc が返らない間、%v 待った", d)
	}
}

// kanban の worktree は ~ で書いてよい（schema/ledger/issue.v3）。HOME に展開して比べる。指摘の形と、同じ照合を通る変種。
func TestEditCheckTildeWorktree(t *testing.T) {
	for name, wt := range map[string]string{"tilde": "~/wt", "tilde-slash": "~/wt/", "tilde-unclean": "~/x/../wt"} {
		t.Run(name, func(t *testing.T) {
			f := newFixture(t)
			t.Setenv("HOME", filepath.Dir(f.wt))
			f.task["repo"] = "github.com/example/app"
			f.task["worktree"] = wt
			at := time.Now().Add(-time.Minute).UTC().Format(time.RFC3339Nano)
			if out := f.editCheck(f.editIn("Edit", filepath.Join(f.wt, "file.go"), bgAgent(at))); !denied(out) {
				t.Errorf("worktree %s の中への書き込みを断らなかった: %q", wt, out)
			}
			if out := f.editCheck(f.editIn("Edit", filepath.Join(filepath.Dir(f.wt), "other", "file.go"), bgAgent(at))); out != "" {
				t.Errorf("worktree %s の外への書き込みを断った: %s", wt, out)
			}
		})
	}
}

// repo の無い課題は、作業フォルダが kanban の issues/<id> で、worktree にセルの repo の根が書かれることがある。守る worktree が無いので通す。
func TestEditCheckPassesWithoutRepo(t *testing.T) {
	f := newFixture(t)
	f.task["repo"] = ""
	at := time.Now().Add(-time.Minute).UTC().Format(time.RFC3339Nano)
	if out := f.editCheck(f.editIn("Edit", filepath.Join(f.wt, "a.go"), bgAgent(at))); out != "" {
		t.Errorf("repo の無い課題で断った: %s", out)
	}
}

// bashIn は Bash の道具の PreToolUse の入力を返す（作業フォルダは cwd、トランスクリプトは lines を書いたもの）。
func (f *fixture) bashIn(cmd, cwd string, lines ...map[string]any) string {
	var in map[string]any
	json.Unmarshal([]byte(f.transcript(lines...)), &in)
	return js(map[string]any{"hook_event_name": "PreToolUse", "tool_name": "Bash", "tool_input": map[string]any{"command": cmd},
		"transcript_path": in["transcript_path"], "cwd": cwd})
}

// 根拠の形: 反論役の結果を待つ間に、Bash の道具（python の heredoc で文書の行をつなぎ直す・テストのファイルを足す）で
// worktree のファイルを書き換え、Edit を断るフックを通らなかった。Edit・Write と同じに理由の1行で断る。
func TestEditCheckBashDeniesWhileSubagentPending(t *testing.T) {
	f := newFixture(t)
	at := time.Now().Add(-time.Minute).UTC().Format(time.RFC3339Nano)
	for name, cmd := range map[string]string{
		"python の heredoc で文書を書き換える": "python3 - <<'EOF'\np='docs/cut.md'\ns=open(p).read().replace('a\\nb','a b')\nopen(p,'w').write(s)\nEOF",
		"cat の heredoc でテストを足す":      "cat >> internal/x/a_test.go <<'EOF'\nfunc TestA(t *testing.T) {}\nEOF",
	} {
		if out := f.editCheck(f.bashIn(cmd, f.wt, bgAgent(at))); !denied(out) {
			t.Errorf("%s: 結果が届く前のサブエージェントがあるのに Bash の書き込みを断らなかった: %q", name, out)
		}
	}
	// 結果が届いたあとは同じ呼び出しを通す
	cmd := "sed -i 's/a/b/' docs/a.md"
	if out := f.editCheck(f.bashIn(cmd, f.wt, bgAgent(at), delivered(agentID))); out != "" {
		t.Errorf("結果が届いたあとの Bash の書き込みを断った: %s", out)
	}
	if out := f.editCheck(f.bashIn(cmd, f.wt)); out != "" {
		t.Errorf("裏のサブエージェントが無いのに Bash の書き込みを断った: %s", out)
	}
	if out := f.editCheck(f.bashIn(cmd, f.wt, bgAgent(at))); !denied(out) || !strings.Contains(out, "sed -i") {
		t.Errorf("sed -i を断らないか、理由に書き方が無い: %q", out)
	}
	// Chief Engineer の課題・worktree の無い課題は通す
	f.task["profile"] = "chief-engineer"
	if out := f.editCheck(f.bashIn(cmd, f.wt, bgAgent(at))); out != "" {
		t.Errorf("Chief Engineer の課題で Bash の書き込みを断った: %s", out)
	}
}

// 字面から書き込みを探す読み手（bashWrite）の、書く形と通す形。作業フォルダは worktree の中。
func TestEditCheckBashWrite(t *testing.T) {
	wt := filepath.Join(t.TempDir(), "wt")
	os.MkdirAll(filepath.Join(wt, "docs"), 0o755)
	t.Setenv("HOME", filepath.Dir(wt))
	other := filepath.Join(filepath.Dir(wt), "other")
	lib := filepath.Join(filepath.Dir(wt), "proj", "kanban", "issues", "T-0001", "library")
	writes := []string{
		"echo x > docs/a.md",
		"echo x >> docs/a.md",
		"echo x >| docs/a.md",
		"echo x &> docs/a.md",
		"echo x 2>&1 >docs/a.md",
		"echo x > " + wt + "/docs/a.md",
		`echo x > "$HOME/wt/a.md"`,
		"echo x > ~/wt/a.md",
		`echo x > "$PWD/a.md"`,
		"printf 'a' | tee docs/a.md",
		"printf 'a' 2>&1 | tee -a docs/a.md >/dev/null",
		"sed -i 's/a/b/' docs/a.md",
		"sed -i.bak -e 's/a/b/' docs/a.md",
		"sed -Ei 's/a/b/' docs/*.md",
		"sed --in-place 's/a/b/' docs/a.md",
		"perl -pi -e 's/a/b/' docs/a.md",
		"perl -i -pe 's/a/b/' docs/a.md",
		"ruby -i -pe 'gsub(/a/, %q(b))' docs/a.md",
		"python3 -c \"open('docs/a.md','w').write('x')\"",
		"python3 -c \"import pathlib; pathlib.Path('docs/a.md').write_text('x')\"",
		"python3 <<'EOF'\nopen('docs/a.md','a').write('x')\nEOF",
		"python3 - <<<\"open('a.md','w').write('x')\"",
		"cd /tmp && python3 - <<'EOF'\nopen('" + wt + "/docs/a.md','w').write('x')\nEOF",
		"python3 - <<'EOF'\nimport os\nopen(os.path.join('docs','a.md'),'w').write('x')\nEOF",
		"node -e \"require('fs').writeFileSync('docs/a.md','x')\"",
		"perl -e 'open(my $f, \">\", \"docs/a.md\"); print $f 1'",
		"cp /tmp/a.md docs/a.md",
		"cp /tmp/a.md -t docs",
		"mv docs/a.md docs/b.md",
		"rm -f docs/a.md",
		"touch docs/new.md",
		"mkdir -p docs/new",
		"ln -s /tmp/x docs/x",
		"chmod +x docs/a.sh",
		"truncate -s 0 docs/a.md",
		"dd if=/dev/zero of=docs/a.bin count=1",
		"gofmt -w internal/a.go",
		"git commit -m x",
		"git add docs/a.md",
		"git checkout -- docs/a.md",
		"git stash push -m x",
		"git apply /tmp/p.diff",
		"cd /tmp && git -C " + wt + " commit -m x",
		"go generate ./...",
		"go mod tidy",
		"patch -p1 < /tmp/p.diff",
		"find docs -name '*.md' -exec sed -i 's/a/b/' {} +",
		"find . -name '*.orig' -delete",
		"grep -l a docs/*.md | xargs sed -i 's/a/b/'",
		"ls docs | xargs -I{} rm docs/{}",
		"bash -c 'echo x > docs/a.md'",
		"sh -ec \"sed -i 's/a/b/' docs/a.md\"",
		"bash <<'EOF'\necho x > docs/a.md\nEOF",
		"eval 'echo x > docs/a.md'",
		"echo $(echo x > docs/a.md)",
		"x=\"$(sed -i 's/a/b/' docs/a.md)\"",
		"echo `touch docs/a.md`",
		"sudo -u me tee docs/a.md < /tmp/x",
		"env A=1 python3 -c \"open('docs/a.md','w').write('x')\"",
		"timeout 10 sed -i 's/a/b/' docs/a.md",
		"mise exec -- gofmt -w docs/a.go",
		"if true; then echo x > docs/a.md; fi",
		"for f in docs/*.md; do sed -i 's/a/b/' \"$f\"; done",
		"A=1 echo x > docs/a.md",
		"cd docs && echo x > a.md",
		"cd /tmp; cd " + wt + "; echo x > a.md",
		"diff <(cat a) <(cat b) > docs/d.txt",
		"echo x > >(tee docs/a.md)",
		"cat > /tmp/fix.py <<'EOF'\nopen('" + wt + "/docs/a.md','w').write('x')\nEOF",
		"cat <<'EOF' >docs/a.md\nx\nEOF",
		"hc run --bg -- sed -i 's/a/b/' docs/a.md",
		"/usr/bin/sed -i 's/a/b/' docs/a.md",
		"echo x > docs/a.md # 注釈",
		"echo x \\\n  > docs/a.md",
	}
	for _, cmd := range writes {
		if how := bashWrite(cmd, wt, wt); how == "" {
			t.Errorf("worktree の中へ書く command を見落とした: %q", cmd)
		}
	}
	reads := []string{
		"ls -la",
		"cat docs/a.md",
		"grep -n '>' docs/a.md",
		"grep -rn 'echo x > docs/a.md' .",
		"sed -n 1,20p docs/a.md",
		"sed 's/a/b/' docs/a.md",
		"sed 's/a/b/' docs/a.md > /tmp/a.md",
		"git diff origin/main...HEAD",
		"git status --short",
		"git log --oneline -5",
		"git stash list",
		"git apply --check /tmp/p.diff",
		"go test ./internal/issue -run EditCheck",
		"go build ./... && go vet ./internal/issue",
		"echo x > /dev/null",
		"echo x 2>/dev/null",
		"cmd 2>&1 | tee /tmp/out.txt",
		"echo x > /tmp/a.md",
		`echo x > "${TMPDIR:-/tmp}/a.md"`,
		`echo x > "$TMPDIR/a.md"`,
		"echo x > " + other + "/a.md",
		"echo x >> " + lib + "/journal.md",
		"echo x > " + wt + "-x/a.md",
		"cp docs/a.md /tmp/a.md",
		"cp -r docs /tmp/d",
		"rm -f /tmp/a.md",
		"mkdir -p /tmp/x",
		"cd /tmp && echo x > a.md",
		"cd \"$d\" && echo x > a.md",
		"python3 -c \"print(open('docs/a.md').read())\"",
		"python3 - <<'EOF'\nimport json\nprint(json.load(open('docs/a.json')))\nEOF",
		"python3 - <<'EOF'\nimport sys\nsys.stdout.write(open('docs/a.md').read())\nEOF",
		"python3 - <<'EOF'\nopen('/tmp/out.md','w').write(open('docs/a.md').read())\nEOF",
		"python3 /tmp/fix.py",
		"node -e \"console.log(require('fs').readFileSync('docs/a.md','utf8'))\"",
		"cat <<'EOF' > /tmp/body.md\n本文の > 記号と open('docs/a.md','w') の字\nEOF",
		"andon issue report T-0001 <<'EOF'\n## Report\necho x > docs/a.md\nEOF",
		"find . -name '*.md'",
		"find . -name '*.md' -exec grep -l a {} +",
		"grep -l a docs/*.md | xargs grep -n b",
		"bash tests/run --changed",
		"tests/run tests/package.sh > /tmp/out.txt 2>&1",
		"hc run --json --bg --name x -- bash -c 'tests/run --changed > /tmp/out.txt 2>&1'",
		"echo 'echo x > docs/a.md'",
		"jq -r '.x' docs/a.json > /tmp/x",
		"gofmt -l .",
		"git -C " + other + " commit -m x",
		"patch --dry-run -p1 < /tmp/p.diff",
		"",
		"'unterminated",
		"echo $(",
	}
	for _, cmd := range reads {
		if how := bashWrite(cmd, wt, wt); how != "" {
			t.Errorf("worktree へ書かない command を書き込みと見た（%s）: %q", how, cmd)
		}
	}
	// 作業フォルダが worktree の外なら、相対パスの書き込みは外へ書く
	for _, cmd := range []string{"echo x > a.md", "sed -i 's/a/b/' a.md", "git commit -m x", "python3 -c \"open('a.md','w').write('x')\""} {
		if how := bashWrite(cmd, other, wt); how != "" {
			t.Errorf("worktree の外で打った %q を書き込みと見た（%s）", cmd, how)
		}
	}
	// 作業フォルダが分からないなら、相対パスは外と見る（絶対パスは見る）
	if how := bashWrite("echo x > a.md", "", wt); how != "" {
		t.Errorf("作業フォルダが分からない相対パスを書き込みと見た（%s）", how)
	}
	if how := bashWrite("echo x > "+wt+"/a.md", "", wt); how == "" {
		t.Errorf("作業フォルダが分からなくても絶対パスの書き込みは見る")
	}
}

// 反論の段で返った疑い: 書くのに通っていた形と、読むだけなのに断っていた形。
func TestEditCheckBashRebuttal(t *testing.T) {
	wt := filepath.Join(t.TempDir(), "wt")
	os.MkdirAll(filepath.Join(wt, "docs"), 0o755)
	t.Setenv("HOME", filepath.Dir(wt))
	link := filepath.Join(filepath.Dir(wt), "zzlink")
	writes := []string{
		"cat <<'EOF' | python3 -\nopen('docs/a.md','w').write('x')\nEOF",
		"cat <<'EOF' | bash\necho x > docs/a.md\nEOF",
		"echo 'echo x > docs/a.md' | sh",
		"printf '%s' \"open('docs/a.md','w').write('x')\" | python3",
		"(cd /tmp && true); echo x > docs/a.md",
		"pushd /tmp >/dev/null; popd >/dev/null; echo x > docs/a.md",
		"cd \"$(git rev-parse --show-toplevel)\" && sed -i s/a/b/ docs/a.md",
		"hc run --bg sed -i s/a/b/ docs/a.md",
		"hc run --json --bg --name x bash -c 'echo x > docs/a.md'",
		"python3 -X utf8 -c \"open('docs/a.md','w').write('x')\"",
		"python3 -W ignore - <<'EOF'\nopen('docs/a.md','w').write('x')\nEOF",
		"node -r ./x -e \"require('fs').writeFileSync('docs/a.md','x')\"",
		"golangci-lint run --fix ./...",
		"go fix ./...",
		"shfmt -w tests/x.sh",
		"npx prettier --write docs/a.md",
		"python3 -c \"f=open('docs/a.md','r+'); f.write('x')\"",
		"python3 - <<'EOF'\nimport fileinput\nfor l in fileinput.input('docs/a.md', inplace=True): print(l, end='')\nEOF",
		"cd /tmp && python3 -c \"import os; os.system('sed -i s/a/b/ " + wt + "/docs/a.md')\"",
		"cd /tmp && python3 -c \"import subprocess; subprocess.run('echo x > " + wt + "/docs/a.md', shell=True)\"",
		"node -e \"const fs=require('fs'); const f=fs.openSync('docs/a.md','w'); fs.writeSync(f,'x')\"",
		"node -e \"require('fs').cpSync('/tmp/a','docs/a')\"",
		"perl -MFile::Copy -e 'copy(\"/tmp/a\", \"docs/a.md\")'",
		"python3 - <<'EOF'\nimport sys\nsys.path.insert(0,'/opt/x')\nopen('docs'+'/a.md','w').write('x')\nEOF",
		"cd /tmp && python3 - " + wt + "/docs/a.md <<'EOF'\nimport sys\nopen(sys.argv[1],'w').write('x')\nEOF",
		"awk -i inplace '{print}' docs/a.md",
		"tar -xf /tmp/a.tar -C docs",
		"tar xf /tmp/a.tar",
		"unzip -o /tmp/a.zip -d docs",
		"curl -sSo docs/a.md https://example.com/a",
		"curl -s https://example.com/a --output docs/a.md",
		"wget -qO docs/a.md https://example.com/a",
		"sort docs/a.md | sponge docs/a.md",
		"split -l 10 /tmp/a docs/part-",
		"ex -sc '%s/a/b/|x' docs/a.md",
		"vim -c 'wq' docs/a.md",
		"sed -n '/a/w docs/out.md' /tmp/a",
		"git format-patch -o docs HEAD~1",
		"git worktree add docs/wt2",
		"flock /tmp/l sed -i s/a/b/ docs/a.md",
		"setsid sed -i s/a/b/ docs/a.md",
		"busybox sed -i s/a/b/ docs/a.md",
		"time -p sed -i s/a/b/ docs/a.md",
		"coproc sed -i s/a/b/ docs/a.md",
		"uv run python -c \"open('docs/a.md','w').write('x')\"",
		"deno eval \"Deno.writeTextFileSync('docs/a.md','x')\"",
		". /dev/stdin <<'EOF'\necho x > docs/a.md\nEOF",
		"source /dev/stdin <<'EOF'\necho x > docs/a.md\nEOF",
		"trap 'echo x > docs/a.md' EXIT",
		"function f { sed -i s/a/b/ docs/a.md; }",
		"bash -s -- x <<'EOF'\necho x > docs/a.md\nEOF",
		"cat <<EOF\n$(rm docs/a.md)\nEOF",
		"echo x > docs/$(echo a).md",
		"cd /tmp && echo x > \"$OLDPWD/docs/a.md\"",
		"echo x > " + filepath.Join(filepath.Dir(wt), "w?") + "/docs/a.md",
		"cd /tmp && find " + wt + " -name '*.go' | xargs gofmt -w",
		"cd /tmp && git -C " + wt + " ls-files | sed 's#^#" + wt + "/#' | xargs sed -i s/a/b/",
		"ln -sfn " + wt + " " + link + " && echo x > " + link + "/docs/a.md",
	}
	for _, cmd := range writes {
		if how := bashWrite(cmd, wt, wt); how == "" {
			t.Errorf("worktree の中へ書く command を見落とした: %q", cmd)
		}
	}
	reads := []string{
		"if (( n > 3 )); then echo y; fi",
		"(( i >= 3 )) && echo y",
		"echo \"$((1>0))\"",
		"echo $(( 5 > 3 ))",
		"[[ b > a ]] && echo y",
		"python3 -c \"import shutil; print(shutil.which('go'))\"",
		"python3 -c \"import io; io.StringIO().write('x')\"",
		"python3 -c \"print('rename unlink')\"",
		"node -e \"console.log('unlink')\"",
		"python3 - /tmp/out.md <<'EOF'\nimport sys\nopen(sys.argv[1],'w').write('x')\nEOF",
		"git checkout --help",
		"git add -n .",
		"git add --dry-run docs/a.md",
		"f='$f'; echo x > \"$f$x\"",
		"f='$g'; g='$f'; echo x > \"$f$x\"",
	}
	for _, cmd := range reads {
		if how := bashWrite(cmd, wt, wt); how != "" {
			t.Errorf("worktree へ書かない command を書き込みと見た（%s）: %q", how, cmd)
		}
	}
}

// 直した疑いの変種: 同じ読み（パイプの標準入力・サブシェルと pushd の作業フォルダ・hc run の option・変数の輪・算術と [[ の比べ・
// os.system の文字列・ln -s のリンク・tar の取り出し・sed の w）を通る別の形。
func TestEditCheckBashVariants(t *testing.T) {
	wt := filepath.Join(t.TempDir(), "wt")
	os.MkdirAll(filepath.Join(wt, "docs"), 0o755)
	t.Setenv("HOME", filepath.Dir(wt))
	l := filepath.Join(filepath.Dir(wt), "l")
	writes := []string{
		"cat <<'EOF' | python3\nopen('docs/a.md','w').write('x')\nEOF",
		"cat <<'EOF' |& bash\necho x > docs/a.md\nEOF",
		"printf 'sed -i s/a/b/ docs/a.md' | bash -s",
		"( cd /tmp ) ; sed -i s/a/b/ docs/a.md",
		"(cd /tmp; (cd /var)); echo x > docs/a.md",
		"cd docs; pushd /tmp; popd; echo x > a.md",
		"cd /tmp && hc run --cwd " + wt + " sed -i s/a/b/ docs/a.md",
		"hc run --label k=v --timeout 5 -- tee docs/a.md",
		"node --require ./x -e \"require('fs').writeFileSync('docs/a.md','x')\"",
		"f='$f$f'; echo x > docs/a.md",
		"[[ -n x ]] && echo x > docs/a.md",
		"echo $(( 1 > 0 )) > docs/a.md",
		"if (( 1 > 0 )); then sed -i s/a/b/ docs/a.md; fi",
		"python3 -c \"import subprocess; subprocess.call('rm docs/a.md', shell=True)\"",
		"python3 -c \"import os; os.popen('echo x > docs/a.md')\"",
		"ln -s " + filepath.Join(wt, "docs", "a.md") + " " + l + " && echo x > " + l,
		"tar -C docs -xzf /tmp/a.tgz",
		"sed '/x/w docs/o.md' /tmp/a",
		"sed 's/a/b/w docs/o.md' /tmp/a",
		"cd /tmp && find " + wt + "/docs -type f | xargs sed -i s/a/b/",
	}
	for _, cmd := range writes {
		if how := bashWrite(cmd, wt, wt); how == "" {
			t.Errorf("worktree の中へ書く command を見落とした: %q", cmd)
		}
	}
	reads := []string{
		"(( n < 3 )) && echo y",
		"while (( i > 0 )); do i=$((i-1)); done",
		"[[ \"$a\" < \"$b\" ]] && echo y",
		"git worktree list",
		"git format-patch -o /tmp/p HEAD~1",
		"tar -tf /tmp/a.tar",
		"tar -czf /tmp/a.tgz docs",
		"unzip -l /tmp/a.zip",
		"curl -sSo /tmp/x https://example.com/a",
		"ln -s " + wt + " " + l + " && cat " + l + "/docs/a.md",
		"cd /tmp && python3 -c \"import subprocess; subprocess.call('rm a.md', shell=True)\"",
		"(cd /tmp && echo x > a.md)",
		"cd /tmp && hc run --cwd /var sed -i s/a/b/ a.md",
		"cat <<'EOF' | grep x\necho x > docs/a.md\nEOF",
		"find /tmp -type f | xargs sed -i s/a/b/ || true",
	}
	for _, cmd := range reads {
		if how := bashWrite(cmd, wt, wt); how != "" {
			t.Errorf("worktree へ書かない command を書き込みと見た（%s）: %q", how, cmd)
		}
	}
}

// レビューの指摘と変種: 変数で置いたフォルダへ作業フォルダを移す・名指す（cd "$dir"・pushd・env -C・git -C・hc run --cwd・go -C・
// for の変数）と、その先への相対パスの書き込み。
func TestEditCheckBashCdVar(t *testing.T) {
	wt := filepath.Join(t.TempDir(), "wt")
	os.MkdirAll(filepath.Join(wt, "docs"), 0o755)
	t.Setenv("HOME", filepath.Dir(wt))
	for i, cmd := range []string{
		"dir=docs; cd \"$dir\"; echo x > contract.md",
		"dir=docs; cd \"${dir}\" && sed -i s/a/b/ contract.md",
		"dir=docs; pushd \"$dir\"; echo x > contract.md",
		"for d in docs; do cd \"$d\"; echo x > contract.md; done",
		"cd /tmp; w=" + wt + "; cd \"$w\"; echo x > a.md",
		"cd /tmp; w=" + wt + "; env -C \"$w\" sed -i s/a/b/ a.md",
		"cd /tmp; w=" + wt + "; git -C \"$w\" commit -m x",
		"cd /tmp; w=" + wt + "; hc run --cwd \"$w\" sed -i s/a/b/ a.md",
		"cd /tmp; w=" + wt + "; go -C \"$w\" generate ./...",
		"d=docs; cd \"$d/\"; touch new.md",
	} {
		t.Run(fmt.Sprintf("w%02d", i+1), func(t *testing.T) {
			if how := bashWrite(cmd, wt, wt); how == "" {
				t.Errorf("変数で置いたフォルダの中への書き込みを見落とした: %q", cmd)
			}
		})
	}
	for i, cmd := range []string{
		"dir=/tmp; cd \"$dir\"; echo x > a.md",
		"cd /tmp; w=/var; git -C \"$w\" commit -m x",
	} {
		t.Run(fmt.Sprintf("r%02d", i+1), func(t *testing.T) {
			if how := bashWrite(cmd, wt, wt); how != "" {
				t.Errorf("worktree の外の変数のフォルダへの書き込みを書き込みと見た（%s）: %q", how, cmd)
			}
		})
	}
}
