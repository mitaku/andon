package retro

import (
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"andon/internal/triage"
)

// factsOrigin は、GHQ_ROOT を一時の置き場に向け、repo の clone（origin は既定の branch が main の bare の repo）を置く。
// files を 1 つの commit で origin の main に入れ、その commit を返す。clone の手元の branch は origin より古いまま
// （apply が origin から取り直すことを見るため）。
func factsOrigin(t *testing.T, repo string, files ...string) string {
	t.Helper()
	tmp := t.TempDir()
	ghq := filepath.Join(tmp, "ghq")
	t.Setenv("GHQ_ROOT", ghq)
	t.Setenv("HOME", tmp) // apply の git もセルの ~/.gitconfig を読まない
	t.Setenv("GIT_CONFIG_NOSYSTEM", "1")
	run := func(dir string, args ...string) string {
		t.Helper()
		c := exec.Command("git", append([]string{"-C", dir, "-c", "user.name=t", "-c", "user.email=t@example.com"}, args...)...)
		c.Env = append(os.Environ(), "GIT_CONFIG_GLOBAL=/dev/null", "GIT_CONFIG_NOSYSTEM=1")
		out, err := c.CombinedOutput()
		if err != nil {
			t.Fatalf("git %v: %v %s", args, err, out)
		}
		return strings.TrimSpace(string(out))
	}
	origin := filepath.Join(tmp, "origin.git")
	run(tmp, "init", "-q", "--bare", "-b", "main", origin)
	clone := filepath.Join(ghq, repo)
	if err := os.MkdirAll(filepath.Dir(clone), 0o755); err != nil {
		t.Fatal(err)
	}
	run(tmp, "clone", "-q", origin, clone)
	run(clone, "commit", "-q", "--allow-empty", "-m", "はじめ")
	run(clone, "push", "-q", "origin", "HEAD:main")
	work := filepath.Join(tmp, "work")
	run(tmp, "clone", "-q", origin, work)
	for _, f := range files {
		p := filepath.Join(work, f)
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, []byte("1\n"), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	run(work, "add", ".")
	run(work, "commit", "-q", "-m", "足す")
	run(work, "push", "-q", "origin", "HEAD:main")
	return run(work, "rev-parse", "HEAD")
}

// 振り返りが切る直す課題の依頼書にも、トリアージの apply と同じ、名指すパスを repo の既定の branch で確かめた事実の行が載る。
// 入力は、直す先の paths に既定の branch に無いテスト・根の直下に無いファイル・根からは無い手引きを名指し、期待する効果の文が
// 無いパスを名指すパターンと、名指すパスが全部在るパターンと、オーナーの課題になるパターンと、捨てるパターン。事実の行は
// レビューの行の下・根拠の節の前に置き、足す課題の数と判定と、事実の行の外の依頼書の文は変えない。
func TestApplyBriefFactsNameMissingPaths(t *testing.T) {
	repo := "github.com/example/sample-site"
	head := factsOrigin(t, repo, "tests/pr-title.sh", "AGENTS.md", "docs/guide/README.md")
	in := patternsInput()
	missing := pattern("S-0012", "S-0013")
	missing.Target.Paths = []string{"tests/pr-title.sh", "tests/missing.sh", "CONTRIBUTING.md", "AGENTS.md", "guide/README.md:4"}
	missing.Effect = "tests/also-missing.sh が CI で落ちる"
	present := pattern("S-0012", "S-0013")
	present.ID, present.Summary = "p2", "在るパスだけを名指す"
	present.Target.Paths = []string{"tests/pr-title.sh", "AGENTS.md"}
	person := pattern("S-0012", "S-0013")
	person.ID, person.Summary, person.Level, person.NotUpstream = "p3", "Andon の手引き", "skill", "手順の抜けで、機械が確かめる値が無い"
	person.Target = Target{Kind: "andon", Repo: "github.com/example/andon", Paths: []string{"package/skills/worker/SKILL.md"}}
	drop := pattern("S-0012", "S-0013")
	drop.ID, drop.Decision, drop.Reason = "p4", "drop", "外の障害"
	patterns := []Pattern{missing, present, person, drop}

	plans, dropped := plansOf("S-0020", patterns, in, repos, "", triage.PathFacts())
	bare, bareDropped := plansOf("S-0020", patterns, in, repos, "", func(string, []string, []string) []string { return nil })
	if len(plans) != 3 || len(bare) != 3 || !slices.Equal(dropped, bareDropped) || len(dropped) != 1 {
		t.Fatalf("足す課題か捨てたパターンが変わった: %d 件・%v（事実の行なしで %d 件・%v）", len(plans), dropped, len(bare), bareDropped)
	}
	for i := range plans {
		if plans[i].Pattern != bare[i].Pattern || plans[i].Who != bare[i].Who || plans[i].Title != bare[i].Title || plans[i].Repo != bare[i].Repo {
			t.Errorf("%d 番目の課題の判定が変わった: %+v（事実の行なしで %+v）", i, plans[i], bare[i])
		}
	}
	want := []string{
		"apply が " + repo + " の既定の branch（" + head[:12] + "）で確かめた、依頼の文が名指すパス（着手の前に実物と照らす）:",
		"- 無い: tests/missing.sh",
		"- 無い: CONTRIBUTING.md",
		"- 根からは無い: guide/README.md（同じ名前で終わるパスが 1 件ある）",
		"- 無い: tests/also-missing.sh",
	}
	block := reviewLine + "\n" + strings.Join(want, "\n") + "\n\n" + evidenceHead + "\n"
	if !strings.Contains(plans[0].Brief, block) {
		t.Errorf("無いパスを名指す依頼書に事実の行が無い:\nwant に含む\n%s\ngot\n%s", block, plans[0].Brief)
	}
	if strings.Replace(plans[0].Brief, strings.Join(want, "\n")+"\n", "", 1) != bare[0].Brief {
		t.Errorf("事実の行の外の依頼書の文が変わった:\n%s\n---\n%s", plans[0].Brief, bare[0].Brief)
	}
	if plans[1].Brief != bare[1].Brief {
		t.Errorf("名指すパスが全部在る依頼書に行を足した:\n%s", plans[1].Brief)
	}
	if plans[2].Who != "person" || plans[2].Brief != bare[2].Brief {
		t.Errorf("オーナーの課題の依頼書に行を足した:\n%s", plans[2].Brief)
	}
}

// 既定の branch の commit を取れない repo（clone が無い）では、事実の行を足さず、確かめられなかった理由を 1 行で書く。apply は止まらない。
func TestApplyBriefFactsSayWhenUnchecked(t *testing.T) {
	t.Setenv("GHQ_ROOT", t.TempDir())
	p := pattern("S-0012", "S-0013")
	p.Target.Paths = []string{"tests/missing.sh"}
	plans, _ := plansOf("S-0020", []Pattern{p}, patternsInput(), repos, "", triage.PathFacts())
	brief := plans[0].Brief
	line := "apply は依頼の文が名指すパスを確かめられなかった（既定の branch の commit を取れない: checkout が無い: "
	if !strings.Contains(brief, reviewLine+"\n"+line) || !strings.Contains(brief, "）。着手の前に実物と照らす\n\n"+evidenceHead) {
		t.Errorf("確かめられなかった理由の行が無い:\n%s", brief)
	}
	if strings.Contains(brief, "既定の branch（") || strings.Contains(brief, "- 無い: ") {
		t.Errorf("確かめられないのに事実の行を足した:\n%s", brief)
	}
}

// withFacts は、根拠の節が無い依頼書と、行が無いときは依頼書を変えない。
func TestWithFactsKeepsBrief(t *testing.T) {
	if got := withFacts("a\n", []string{"x"}); got != "a\n" {
		t.Errorf("根拠の節の無い依頼書を変えた: %q", got)
	}
	b := "a\n\n" + evidenceHead + "\n- r\n"
	if got := withFacts(b, nil); got != b {
		t.Errorf("行が無いのに変えた: %q", got)
	}
	if got := withFacts(b, []string{"x", "y"}); got != "a\nx\ny\n\n"+evidenceHead+"\n- r\n" {
		t.Errorf("置き場が違う: %q", got)
	}
}

// 直す先の paths のうちパスの形で照らせない名前（空白・glob・. の段を含む）は、黙って落とさず、照らしていないと 1 行ずつ書く。
func TestApplyBriefFactsNameUncheckedPaths(t *testing.T) {
	factsOrigin(t, "github.com/example/sample-site", "tests/pr-title.sh")
	p := pattern("S-0012", "S-0013")
	odd := []string{"docs/a b.md", "tests/*.sh", "a/./b.md", "../up.md", "/abs/p.md", "https://example.com/a/b", "~/.config/x", "src/ファイル.md"}
	p.Target.Paths = append([]string{"tests/pr-title.sh"}, odd...)
	plans, _ := plansOf("S-0020", []Pattern{p}, patternsInput(), repos, "", triage.PathFacts())
	for _, n := range odd {
		if want := "- パスの形でないので照らしていない: " + n; !strings.Contains(plans[0].Brief, "\n"+want+"\n") {
			t.Errorf("照らせない名前を黙って落とした（%q が無い）:\n%s", want, plans[0].Brief)
		}
	}
}

// 確かめられなかった理由の行に、セルの clone の置き場（GHQ_ROOT の下の絶対パス）を書かない。行は根拠の節の外に置くので、PR に写りうる。
func TestApplyBriefFactsHideClonePath(t *testing.T) {
	for name, prepare := range map[string]func(dir string) error{
		"clone が無い":        func(string) error { return nil },
		"clone が repo でない": func(dir string) error { return os.MkdirAll(dir, 0o755) },
		"origin が無い":       func(dir string) error { return exec.Command("git", "init", "-q", dir).Run() },
	} {
		t.Run(name, func(t *testing.T) {
			root := t.TempDir()
			t.Setenv("GHQ_ROOT", root)
			t.Setenv("HOME", root)
			if err := prepare(filepath.Join(root, "github.com/example/sample-site")); err != nil {
				t.Fatal(err)
			}
			p := pattern("S-0012", "S-0013")
			plans, _ := plansOf("S-0020", []Pattern{p}, patternsInput(), repos, "", triage.PathFacts())
			if !strings.Contains(plans[0].Brief, "確かめられなかった") {
				t.Fatalf("検査の前提: 理由の行が無い:\n%s", plans[0].Brief)
			}
			if strings.Contains(plans[0].Brief, root) {
				t.Errorf("理由の行にセルの clone の置き場を書いた:\n%s", plans[0].Brief)
			}
		})
	}
}
