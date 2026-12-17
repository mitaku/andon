package triage

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	ledgercli "andon/internal/ledger"
)

// トリアージの apply が fix で足す担当の課題の依頼書にも、andon issue create と同じ「決定の記録:」の行（ledger.DecisionsLine）が
// 守ることの下・Settings の写しの前に1つ載る。置き場を読むのは origin の既定の branch の木で、手元の checkout は origin より古いまま。
// 同じ行を写した依頼書にも2つ目を足さない。origin の木に置き場が無い repo の依頼書と、Chief Engineer とレビュアーの課題には載せない。
// clone を読めなければ、足した課題と写す先を添えた理由の1行を課題ごとに出す。
func TestApplyAddsDecisionsLine(t *testing.T) {
	briefs := []string{"出どころ: T-0004 の Next。直す。", "出どころ: T-0004 の Next。直す。\n" + ledgercli.DecisionsLine}
	var ids []string
	apply := func(t *testing.T, record bool, profile string, before ...func(*testing.T)) (got []string, errs string) {
		t.Helper()
		ids = nil
		f := newFactsFixture(t, []string{"- 直す", "- 写した行を持つ"})
		origin := filepath.Join(t.TempDir(), "origin.git")
		f.git("2026-12-06T07:00:00Z", "init", "-q", "--bare", "-b", "main", origin)
		f.git("2026-12-06T07:00:00Z", "remote", "add", "origin", origin)
		f.git("2026-12-06T07:00:00Z", "push", "-q", "origin", "main")
		if record {
			work := filepath.Join(t.TempDir(), "work")
			f.git("2026-12-06T07:00:00Z", "clone", "-q", origin, work)
			if err := os.MkdirAll(filepath.Join(work, ledgercli.DecisionsDir), 0o755); err != nil {
				t.Fatal(err)
			}
			if err := os.WriteFile(filepath.Join(work, ledgercli.DecisionsDir, "2026-01-01-sample.md"), []byte("# sample\n"), 0o644); err != nil {
				t.Fatal(err)
			}
			f.git("2026-12-06T07:00:00Z", "-C", work, "add", ".")
			f.git("2026-12-06T07:00:00Z", "-C", work, "commit", "-q", "-m", "決定の記録")
			f.git("2026-12-06T07:00:00Z", "-C", work, "push", "-q", "origin", "HEAD:main")
		}
		f.place(t, map[string]string{f.repo: f.head}, briefs)
		if profile != "claude" {
			setProfile(t, f, profile)
		}
		for _, fn := range before {
			fn(t)
		}
		var errb bytes.Buffer
		f.l.stderr = &errb
		now := time.Now()
		if err := runApply(f.l, "T-0002", 5, false, now, &bytes.Buffer{}); err != nil {
			t.Fatal(err)
		}
		b, err := os.ReadFile(filepath.Join(f.l.dir, "library", "triage", now.Format("2006-01-02")+"-T-0002.json"))
		if err != nil {
			t.Fatal(err)
		}
		var rec struct {
			Items []struct {
				Key     string `json:"key"`
				Created string `json:"created_issue"`
			} `json:"items"`
		}
		if err := json.Unmarshal(b, &rec); err != nil {
			t.Fatal(err)
		}
		created := map[string]string{}
		for _, it := range rec.Items {
			created[it.Key] = it.Created
		}
		for _, k := range f.keys {
			body, err := os.ReadFile(filepath.Join(f.l.dir, "issues", created[k], "brief.md"))
			if err != nil {
				t.Fatalf("課題 %q の依頼書を読めない: %v", created[k], err)
			}
			got = append(got, string(body))
			ids = append(ids, created[k])
		}
		return got, errb.String()
	}

	got, errs := apply(t, true, "claude")
	for i, body := range got {
		block := "守ること: 依頼の範囲内で作業する。\n\n" + ledgercli.DecisionsLine + "\n\n## Settings"
		if i == 1 {
			// 依頼から写した行も、依頼の段落に残さず Settings の前に1つ置く
			block = "守ること: 依頼の範囲内で作業する。\n"
		}
		if strings.Count(body, ledgercli.DecisionsLine) != 1 || !strings.Contains(body, block) || !strings.Contains(body, "\n"+ledgercli.DecisionsLine+"\n\n## Settings") {
			t.Errorf("%d 番目の依頼書に行が1つでないか、置く所が違う（%q を含まない）:\n%s", i, block, body)
		}
	}
	if errs != "" {
		t.Errorf("置き場を読めたのに理由の行を出した: %q", errs)
	}

	got, errs = apply(t, false, "claude")
	if strings.Contains(got[0], "決定の記録:") || strings.Contains(errs, "決定の記録") {
		t.Errorf("置き場の無い repo の依頼書に行を載せた: err=%q\n%s", errs, got[0])
	}

	// Chief Engineer とレビュアーのプロファイルの課題には、andon issue create と同じに足さない
	for _, profile := range []string{"chief-engineer", "codex-review"} {
		if got, errs := apply(t, true, profile); strings.Contains(got[0], "決定の記録:") || errs != "" {
			t.Errorf("%s の課題の依頼書に行を載せた: err=%q\n%s", profile, errs, got[0])
		}
	}

	// clone を読めなければ、理由の1行を足した課題と写す先を添えて課題ごとに出し、行を足さずに課題を足す
	got, errs = apply(t, true, "claude", func(t *testing.T) { t.Setenv("GHQ_ROOT", t.TempDir()) })
	lines := strings.Split(strings.TrimSuffix(errs, "\n"), "\n")
	if strings.Contains(got[0], "決定の記録:") || len(lines) != 2 {
		t.Fatalf("clone の無い repo: err=%q\n%s", errs, got[0])
	}
	for i, ln := range lines {
		want := "andon triage: repo " + factsRepo + " の決定の記録の置き場（" + ledgercli.DecisionsDir + "）を読めない（続ける。"
		if !strings.HasPrefix(ln, want) || !strings.Contains(ln, "足した課題 "+ids[i]+" の brief.md の ## Settings の前に次の行を写す: "+ledgercli.DecisionsLine+"）") {
			t.Errorf("%d 番目の理由の行: %q", i, ln)
		}
	}
}

// 束ねた項目が、中身の違う依頼のどれにも「決定の記録:」の行を写していても、束の依頼書に行は1つ（Settings の前）。
func TestGroupBriefWritesDecisionsLineOnce(t *testing.T) {
	b := func(key, brief string) item {
		f := item(fix(key, "t"))
		f["decision"], f["bundle"] = "bundle", "docs"
		f["issue"].(map[string]any)["brief"] = brief
		return f
	}
	got := groupBrief([]item{b(k1, "一つ目。\n"+ledgercli.DecisionsLine), b(k2, "二つ目。\n"+ledgercli.DecisionsLine+"\r")}, nil, "", nil, nil)
	if strings.Count(got, ledgercli.DecisionsLine) != 1 || !strings.Contains(got, "\n"+ledgercli.DecisionsLine+"\n\n## Settings") ||
		!strings.HasPrefix(got, "解決すべき問題:\n一つ目。\n\n二つ目。\nなぜ:") {
		t.Errorf("束の依頼書の行が1つでない:\n%s", got)
	}
}

// setProfile は、place が置いた判定の課題のプロファイルを profile に書き換える。
func setProfile(t *testing.T, f *factsFixture, profile string) {
	t.Helper()
	p := filepath.Join(f.l.dir, "issues", "T-0002", "library", "decisions.json")
	b, err := os.ReadFile(p)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(p, bytes.ReplaceAll(b, []byte(`"profile":"claude"`), []byte(`"profile":"`+profile+`"`)), 0o644); err != nil {
		t.Fatal(err)
	}
}

// 依頼に箇条書きや字下げで写した「決定の記録:」の行も除き、束の依頼書の末尾（Settings の前）に1つだけ置く。
// ledger の WithBriefLine と同じ比べ方でないと、行が中ほどに残るか2つ残る。
func TestGroupBriefDropsCopiedDecisionsLine(t *testing.T) {
	b := func(key, brief string) item {
		f := item(fix(key, "t"))
		f["decision"], f["bundle"] = "bundle", "docs"
		f["issue"].(map[string]any)["brief"] = brief
		return f
	}
	for name, pair := range map[string][2]string{
		"箇条書きと素の行":    {"一つ目。\n- " + ledgercli.DecisionsLine, "二つ目。\n" + ledgercli.DecisionsLine},
		"箇条書きと字下げ":    {"一つ目。\n- " + ledgercli.DecisionsLine, "二つ目。\n  - " + ledgercli.DecisionsLine},
		"全角の字下げと引用":   {"一つ目。\n\u3000" + ledgercli.DecisionsLine, "二つ目。\n> " + ledgercli.DecisionsLine},
		"番号とチェックボックス": {"一つ目。\n1. " + ledgercli.DecisionsLine, "二つ目。\n- [ ] " + ledgercli.DecisionsLine},
	} {
		got := groupBrief([]item{b(k1, pair[0]), b(k2, pair[1])}, nil, "", nil, nil)
		if strings.Count(got, ledgercli.DecisionsLine) != 1 || !strings.Contains(got, "\n\n"+ledgercli.DecisionsLine+"\n\n## Settings") ||
			!strings.HasPrefix(got, "解決すべき問題:\n一つ目。\n\n二つ目。\nなぜ:") {
			t.Errorf("%s: 束の依頼書の行が末尾に1つでない:\n%s", name, got)
		}
	}
}
