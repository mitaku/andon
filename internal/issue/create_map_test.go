package issue

import (
	"bytes"
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

// mapKanban は createKanban と同じ偽物で、add が受けた依頼書を $FAKE_ROOT/added に残す。本物の kanban add と同じく、
// --brief - なら stdin を、--brief <ファイル> ならそのファイルを読む。
const mapKanban = `#!/usr/bin/env bash
printf 'kanban %s\n' "$*" >>"$LOG"
case $1 in
  root) echo "$FAKE_ROOT" ;;
  add)
    b=''
    while [ $# -gt 0 ]; do [ "$1" = --brief ] && b=$2; shift; done
    if [ "$b" = - ]; then cat >"$FAKE_ROOT/added"; elif [ -n "$b" ]; then cat -- "$b" >"$FAKE_ROOT/added"; fi
    echo S-0008 ;;
  set) echo "$2 updated" ;;
  show) cat "$FAKE_ROOT/show-$2.json" ;;
  *) echo "unexpected kanban $1" >&2; exit 9 ;;
esac
`

// mapBrief は、範囲を直す所だけに絞った依頼書（守ることが1つの置き場だけを範囲に書き、地図を名指さない）。
const mapBrief = "# board の読み口が rename 直後のファイルを symlink と取り違える\n" +
	"解決すべき問題: 読み口が rename の瞬間を symlink と取り違える。\n" +
	"完了条件: (1) rename 直後のファイルを取り違えない。(2) rename を挟む入力で落ちる検査を足す。\n" +
	"守ること: 範囲は internal/board。読み手の他の包みは広げない。\n"

// createMap は andon issue create を打ち、kanban add が受けた依頼書と、--json の出力の依頼書を返す（足さなかったら added は空）。
func (f *startFixture) createMap(stdin string, args ...string) (rc int, added, brief, errs string) {
	f.t.Helper()
	os.Remove(f.log)
	os.Remove(filepath.Join(f.root, "added"))
	var out, errb bytes.Buffer
	rc = Create(append(args, "--json"), strings.NewReader(stdin), &out, &errb)
	b, _ := os.ReadFile(filepath.Join(f.root, "added"))
	var plan struct{ Brief string }
	if rc == 0 {
		if err := json.Unmarshal(out.Bytes(), &plan); err != nil {
			f.t.Fatalf("--json が読めない: %v %q", err, out.String())
		}
	}
	return rc, string(b), plan.Brief, errb.String()
}

// mapReadme は検証の地図の目次のパス。地図を持つ repo の依頼書にも、andon issue create は地図の段落を足さない。
const mapReadme = ".claude/skills/verify-andon/features/README.md"

// 検証の地図を持つ repo の担当の課題でも、andon issue create は依頼書に地図の段落（「検証の地図:」の行）を足さない（ADR-0080 決めたこと 10）。
// 範囲を直す所だけに絞った依頼書を、stdin・--brief <ファイル>・--dry-run のどれで渡しても、依頼書は渡したままになる。
func TestCreateAddsNoVerifyMapLine(t *testing.T) {
	f := newCreate(t)
	if err := os.WriteFile(filepath.Join(f.plant, "bin", "kanban"), []byte(mapKanban), 0o755); err != nil {
		t.Fatal(err)
	}
	repo := "github.com/example/sample-site"
	base := []string{"Fix the reader", "--repo", repo, "--profile", "claude", "--brief", "-", "review=on", "estimate=medium"}
	other := filepath.Join(t.TempDir(), "other")
	origin := strings.TrimSpace(gitOut(t, f.repoDir, "remote", "get-url", "origin"))
	gitT(t, "", "clone", "-q", origin, other)
	commitOrigin(t, other, map[string]string{mapReadme: "# 地図\n"})
	gitT(t, f.repoDir, "fetch", "-q", "origin")
	gitT(t, f.repoDir, "remote", "set-head", "origin", "main")
	if !strings.Contains(gitOut(t, f.repoDir, "ls-tree", "-r", "--name-only", "refs/remotes/origin/main"), mapReadme) {
		t.Fatal("origin の既定の branch の木に地図が無い（検査が地図を持つ repo を作れていない）")
	}

	rc, added, _, errs := f.createMap(mapBrief, base...)
	if rc != 0 || errs != "" || added != mapBrief {
		t.Fatalf("地図を持つ repo の依頼書を書き換えた: rc=%d err=%q added=%q", rc, errs, added)
	}
	rc, added, brief, errs := f.createMap(mapBrief, append(base, "--dry-run")...)
	if rc != 0 || errs != "" || added != "" || strings.Contains(brief, "検証の地図:") || !strings.Contains(brief, mapBrief) {
		t.Fatalf("--dry-run の依頼書: rc=%d err=%q added=%q brief=%q", rc, errs, added, brief)
	}
	bf := filepath.Join(t.TempDir(), "brief.md")
	os.WriteFile(bf, []byte(mapBrief), 0o644)
	if rc, added, _, errs := f.createMap("", "Fix the reader", "--repo", repo, "--profile", "claude", "--brief", bf, "review=on", "estimate=medium"); rc != 0 || errs != "" || added != mapBrief {
		t.Errorf("--brief <ファイル>: rc=%d err=%q added=%q", rc, errs, added)
	}

	// checkout が無い repo は、決定の記録の置き場だけを読めないと1行出して、足さずに課題を足す（地図には触れない）
	rc, added, _, errs = f.createMap(mapBrief, "Fix the reader", "--repo", "github.com/example/none", "--profile", "claude", "--brief", "-", "review=on", "estimate=medium")
	if rc != 0 || added != mapBrief || !strings.HasPrefix(errs, "andon issue create: repo github.com/example/none の決定の記録の置き場（"+decisionsDir+"）を読めない（続ける。") || strings.Count(errs, "\n") != 1 || !strings.Contains(errs, "足した課題の brief.md の末尾に次の行を写す: "+decisionsLine+"）") || strings.Contains(errs, "検証の地図") {
		t.Fatalf("読めない checkout: rc=%d err=%q added=%q", rc, errs, added)
	}
}

// 置き場の有無は、origin に既定の branch を聞いて取り直した木で決める。fetch していない checkout（origin の追跡が置き場の無い古い commit
// のまま）でも、origin の既定の branch に置き場があれば足す。origin に聞けなければ、置き場が無いと読まずに写す行を添えて理由を1行出す。
func TestCreateDecisionsFreshOrigin(t *testing.T) {
	g := newCreate(t)
	if err := os.WriteFile(filepath.Join(g.plant, "bin", "kanban"), []byte(mapKanban), 0o755); err != nil {
		t.Fatal(err)
	}
	base := []string{"Fix the record", "--repo", "github.com/example/sample-site", "--profile", "claude", "--brief", "-", "review=on", "estimate=medium"}
	other := filepath.Join(t.TempDir(), "other")
	origin := strings.TrimSpace(gitOut(t, g.repoDir, "remote", "get-url", "origin"))
	gitT(t, "", "clone", "-q", origin, other)
	record := decisionsDir + "/2026-01-01-sample.md"
	with := decBriefs[0] + "\n" + decisionsLine + "\n"
	commitOrigin(t, other, map[string]string{record: "# sample\n"})
	if rc, added, _, errs := g.createMap(decBriefs[0], base...); rc != 0 || errs != "" || added != with {
		t.Errorf("fetch していない checkout: rc=%d err=%q added=%q", rc, errs, added)
	}
	// 変種: origin/HEAD を古い commit のまま持つ checkout でも足す。origin で置き場を消せば、手元の追跡に置き場が残っていても足さない
	gitT(t, g.repoDir, "fetch", "-q", "origin")
	gitT(t, g.repoDir, "remote", "set-head", "origin", "main")
	commitOrigin(t, other, map[string]string{decisionsDir: ""})
	if rc, added, _, errs := g.createMap(decBriefs[0], base...); rc != 0 || errs != "" || added != decBriefs[0] {
		t.Errorf("origin で置き場を消した repo（手元の追跡には置き場が残る）: rc=%d err=%q added=%q", rc, errs, added)
	}
	gitT(t, other, "-c", "user.name=t", "-c", "user.email=t@example.com", "revert", "--no-edit", "HEAD")
	gitT(t, other, "push", "-q", "origin", "HEAD:main")
	if rc, added, _, errs := g.createMap(decBriefs[0], base...); rc != 0 || errs != "" || added != with {
		t.Errorf("origin/HEAD を古い commit のまま持つ checkout: rc=%d err=%q added=%q", rc, errs, added)
	}
	// 変種: 既定の branch が main でない repo では、その branch の木を読む（main に置き場が無くても trunk にあれば足す）
	gitT(t, other, "push", "-q", "origin", "HEAD:trunk")
	commitOrigin(t, other, map[string]string{decisionsDir: ""})
	gitT(t, "", "--git-dir", origin, "symbolic-ref", "HEAD", "refs/heads/trunk")
	if rc, added, _, errs := g.createMap(decBriefs[0], base...); rc != 0 || errs != "" || added != with {
		t.Errorf("既定の branch が trunk の repo: rc=%d err=%q added=%q", rc, errs, added)
	}

	// origin に既定の branch を聞けない（origin が無い）checkout は、置き場が無いと読まず、写す行を添えて理由を1行出す
	gitT(t, g.repoDir, "remote", "set-url", "origin", filepath.Join(t.TempDir(), "gone.git"))
	if rc, added, _, errs := g.createMap(decBriefs[0], base...); rc != 0 || added != decBriefs[0] || !strings.Contains(errs, "を読めない（続ける。") || !strings.Contains(errs, "次の行を写す: "+decisionsLine) || strings.Count(errs, "\n") != 1 {
		t.Errorf("origin を読めない checkout: rc=%d err=%q added=%q", rc, errs, added)
	}
}

// 足す行は、repo のどのファイルのパスも名前も含まない。含むと、そのファイルに触れたマージのたびに、マージのあとの影響（BriefRefs）が
// 決定の記録の置き場を持つ repo の担当の課題を全部「影響あり」に数え、Chief of Staff に止めさせる。
func TestBriefLinesReferNoFile(t *testing.T) {
	out, err := exec.Command("git", "-C", filepath.Join("..", ".."), "ls-files").Output()
	if err != nil {
		t.Skipf("repo のファイルを読めない: %v", err)
	}
	files := strings.Fields(string(out))
	if len(files) < 100 || !strings.Contains(string(out), "internal/issue/create.go\n") {
		t.Fatalf("repo のファイルの一覧が読めていない（%d 件）", len(files))
	}
	if got := BriefRefs(decisionsLine, files); len(got) > 0 {
		t.Fatalf("行が repo のファイルを名指す（マージのたびに影響ありに数える）: %v: %q", got, decisionsLine)
	}
	// 検査が当たる場合: 記録の書き方の文書の名前を書いた行は当たる
	if got := BriefRefs(decisionsLine+"（書き方は `docs/decisions.md` の冒頭）", files); len(got) == 0 {
		t.Fatal("記録の書き方の文書の名前を書いた行でも当たらない（検査が見ていない）")
	}
}

// decBriefs は、根拠の出来事を写した依頼書。守ることが範囲を ADR の1つの節や1つのファイルに絞り、依頼書が書く形（行末への追記）を
// 指していて、決定の記録の置き場を名指さない。担当はこの依頼書に従って記録を足さず、1回目のレビューで決定の記録が無いと返った。
var decBriefs = []string{
	"# ADR の価値の仮説の数え方を書き足す\n" +
		"解決すべき問題: 仮説の割合の数え方が、数えたい変更を分けていない。\n" +
		"完了条件: 価値の仮説の行に、除く変更と数え方の訂正が日付つきで入る。\n" +
		"守ること: ADR のほかの節と決めたことは変えない。コードは変えない。\n",
	"# 決定の記録の1行を今の決まりに合わせる\n" +
		"解決すべき問題: 決定の記録の1行が、あとで狭まった決まりを広いまま書いている。\n" +
		"完了条件: その行の末尾に、狭まった旨と日付と今の決まりへの指し先を追記し、元の文は消さない。\n" +
		"守ること: この1ファイルだけ。\n",
}

// countLine は text の中の line と同じ行の数。
func countLine(text, line string) int {
	n := 0
	for _, l := range strings.Split(text, "\n") {
		if l == line {
			n++
		}
	}
	return n
}

// commitOrigin は、origin の clone（other）に files を置いて commit し、origin の main へ push する。中身が空の名前は消す。
func commitOrigin(t *testing.T, other string, files map[string]string) {
	t.Helper()
	for name, body := range files {
		p := filepath.Join(other, name)
		if body == "" {
			gitT(t, other, "rm", "-q", "-r", name)
			continue
		}
		os.MkdirAll(filepath.Dir(p), 0o755)
		os.WriteFile(p, []byte(body), 0o644)
		gitT(t, other, "add", name)
	}
	gitT(t, other, "-c", "user.name=t", "-c", "user.email=t@example.com", "commit", "-q", "-m", "change")
	gitT(t, other, "push", "-q", "origin", "HEAD:main")
}

// 決定の記録の置き場を持つ repo の担当の課題は、依頼書の守ることが範囲を絞っていても、依頼書が書く形を指していても、andon issue create が
// 依頼書に「決定の記録:」の行を1つ足し、決定を変える差分に記録を足すことを範囲の中と読ませる。置き場を読むのは origin の既定の branch の木で、
// 置き場の無い repo・置き場と同じ名前のファイルしか無い repo・手元にだけ置き場がある repo・Chief Engineer とレビュアーの課題・repo の無い課題には
// 足さない。地図も持つ repo にも、記録の行だけを足す（地図の段落は足さない）。
func TestCreateAddsDecisionsLine(t *testing.T) {
	f := newCreate(t)
	if err := os.WriteFile(filepath.Join(f.plant, "bin", "kanban"), []byte(mapKanban), 0o755); err != nil {
		t.Fatal(err)
	}
	repo := "github.com/example/sample-site"
	base := []string{"Fix the record", "--repo", repo, "--profile", "claude", "--brief", "-", "review=on", "estimate=medium"}
	other := filepath.Join(t.TempDir(), "other")
	origin := strings.TrimSpace(gitOut(t, f.repoDir, "remote", "get-url", "origin"))
	gitT(t, "", "clone", "-q", origin, other)
	record := decisionsDir + "/2026-01-01-sample.md"

	// 置き場の無い repo には足さず、何も言わない
	for _, in := range decBriefs {
		if rc, added, _, errs := f.createMap(in, base...); rc != 0 || errs != "" || strings.Contains(added, "決定の記録:") {
			t.Fatalf("置き場の無い repo: rc=%d err=%q added=%q", rc, errs, added)
		}
	}

	// 手元の checkout にだけ置き場があり、origin の既定の branch の木に無ければ足さない
	os.MkdirAll(filepath.Join(f.repoDir, decisionsDir), 0o755)
	os.WriteFile(filepath.Join(f.repoDir, record), []byte("# sample\n"), 0o644)
	gitT(t, f.repoDir, "add", ".")
	gitT(t, f.repoDir, "-c", "user.name=t", "-c", "user.email=t@example.com", "commit", "-q", "-m", "local record")
	if rc, added, _, errs := f.createMap(decBriefs[0], base...); rc != 0 || errs != "" || strings.Contains(added, "決定の記録:") {
		t.Fatalf("手元にだけ置き場がある repo に足した: rc=%d err=%q added=%q", rc, errs, added)
	}
	gitT(t, f.repoDir, "reset", "-q", "--hard", "HEAD~1")

	// 置き場と同じ名前のファイル（フォルダでない）しか無い repo には足さない
	commitOrigin(t, other, map[string]string{decisionsDir: "not a folder\n"})
	if rc, added, _, errs := f.createMap(decBriefs[0], base...); rc != 0 || errs != "" || strings.Contains(added, "決定の記録:") {
		t.Fatalf("置き場の名前のファイルしか無い repo に足した: rc=%d err=%q added=%q", rc, errs, added)
	}
	commitOrigin(t, other, map[string]string{decisionsDir: ""})

	// origin の既定の branch が置き場を持てば、根拠の出来事を写した依頼書のどれにも1つ足す（fetch していない checkout でも）
	commitOrigin(t, other, map[string]string{record: "# sample\n"})
	for _, in := range decBriefs {
		rc, added, _, errs := f.createMap(in, base...)
		if rc != 0 || errs != "" || added != in+"\n"+decisionsLine+"\n" {
			t.Fatalf("置き場を持つ repo の依頼書に行を足さない: rc=%d err=%q added=%q", rc, errs, added)
		}
		rc, added, brief, errs := f.createMap(in, append(base, "--dry-run")...)
		if rc != 0 || errs != "" || added != "" || countLine(brief, decisionsLine) != 1 {
			t.Fatalf("--dry-run の依頼書: rc=%d err=%q added=%q brief=%q", rc, errs, added, brief)
		}
	}
	for _, want := range []string{"この repo は決定の記録の置き場（" + decisionsDir + "/）を持つ", "skill や手引きの文だけの決まりも含む",
		"守ることが範囲を狭く書いていても、依頼書が直す所や書く形を指していても、この課題の範囲の中", "レビュアーは記録の追加を範囲の外と指さない"} {
		if !strings.Contains(decisionsLine, want) {
			t.Fatalf("行が範囲の中と読ませない（%q が無い）: %q", want, decisionsLine)
		}
	}
	// 同じ行を既に持つ依頼書・末尾に改行の無い依頼書でも1つ
	for _, in := range []string{
		strings.TrimSuffix(decBriefs[1], "\n"),
		decBriefs[1] + decisionsLine + "\n",
		decBriefs[1] + decisionsLine + "\r\n",
	} {
		rc, added, _, errs := f.createMap(in, base...)
		if rc != 0 || errs != "" || countLine(strings.ReplaceAll(added, "\r", ""), decisionsLine) != 1 {
			t.Errorf("%q: 行が1つでない: rc=%d err=%q added=%q", in, rc, errs, added)
		}
	}
	// --brief <ファイル> で渡した依頼書にも足し、元のファイルは変えない
	bf := filepath.Join(t.TempDir(), "brief.md")
	os.WriteFile(bf, []byte(decBriefs[1]), 0o644)
	if rc, added, _, errs := f.createMap("", "Fix the record", "--repo", repo, "--profile", "claude", "--brief", bf, "review=on", "estimate=medium"); rc != 0 || errs != "" || added != decBriefs[1]+"\n"+decisionsLine+"\n" {
		t.Errorf("--brief <ファイル>: rc=%d err=%q added=%q", rc, errs, added)
	}
	if b, _ := os.ReadFile(bf); string(b) != decBriefs[1] {
		t.Errorf("--brief <ファイル> の元のファイルを書き換えた: %q", b)
	}

	// 地図も持つ repo には、記録の行だけを1つ足す（地図の段落は足さない）
	commitOrigin(t, other, map[string]string{mapReadme: "# 地図\n"})
	if rc, added, _, errs := f.createMap(decBriefs[0], base...); rc != 0 || errs != "" || added != decBriefs[0]+"\n"+decisionsLine+"\n" {
		t.Errorf("地図と置き場を持つ repo: rc=%d err=%q added=%q", rc, errs, added)
	}

	// origin で置き場を消せば、手元の追跡に置き場が残っていても足さない（地図があっても何も足さない）
	gitT(t, f.repoDir, "fetch", "-q", "origin")
	commitOrigin(t, other, map[string]string{decisionsDir: ""})
	if rc, added, _, errs := f.createMap(decBriefs[0], base...); rc != 0 || errs != "" || added != decBriefs[0] {
		t.Errorf("origin で置き場を消した repo: rc=%d err=%q added=%q", rc, errs, added)
	}
	commitOrigin(t, other, map[string]string{record: "# sample\n"})

	// Chief Engineer とレビュアーの課題・repo の無い課題には足さない
	for _, args := range [][]string{
		{"Fix the record", "--repo", repo, "--profile", "chief-engineer", "--brief", "-", "review=on", "estimate=medium"},
		{"Fix the record", "--repo", repo, "--profile", "codex-review", "--brief", "-"},
		{"Fix the record", "--profile", "claude", "--brief", "-", "review=on", "estimate=medium"},
	} {
		if rc, added, _, errs := f.createMap(decBriefs[0], args...); rc != 0 || errs != "" || strings.Contains(added, "決定の記録:") {
			t.Errorf("%q: 足さない課題に足した: rc=%d err=%q added=%q", args, rc, errs, added)
		}
	}
}
