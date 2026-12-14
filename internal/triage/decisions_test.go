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
// 同じ行を写した依頼書にも2つ目を足さない。origin の木に置き場が無い repo の依頼書には載せず、何も言わない。
func TestApplyAddsDecisionsLine(t *testing.T) {
	briefs := []string{"出どころ: T-0004 の Next。直す。", "出どころ: T-0004 の Next。直す。\n" + ledgercli.DecisionsLine}
	apply := func(t *testing.T, record bool) (got []string, errs string) {
		t.Helper()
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
		}
		return got, errb.String()
	}

	got, errs := apply(t, true)
	for i, body := range got {
		block := "守ること: 依頼の範囲内で作業する。\n\n" + ledgercli.DecisionsLine + "\n\n## Settings"
		if i == 1 {
			block = ledgercli.DecisionsLine + "\nなぜ: トリアージ "
		}
		if strings.Count(body, ledgercli.DecisionsLine) != 1 || !strings.Contains(body, block) {
			t.Errorf("%d 番目の依頼書に行が1つでないか、置く所が違う（%q を含まない）:\n%s", i, block, body)
		}
	}
	if errs != "" {
		t.Errorf("置き場を読めたのに理由の行を出した: %q", errs)
	}

	got, errs = apply(t, false)
	if strings.Contains(got[0], "決定の記録:") || strings.Contains(errs, "決定の記録") {
		t.Errorf("置き場の無い repo の依頼書に行を載せた: err=%q\n%s", errs, got[0])
	}
}
