package retro

import (
	"bytes"
	"os"
	"strings"
	"testing"

	"andon/internal/ledger"
)

// 振り返りの apply が足す直す課題の依頼書にも、andon issue create と同じ「決定の記録:」の行（ledger.DecisionsLine）が1つ載る。
// 行は根拠の節（セルの中の記録）の前に置き、Settings の写しより前にある。置き場の無い repo の依頼書とオーナーの課題の依頼書には
// 載せず、checkout を読めない repo では、andon issue create と同じ理由の1行を出して載せずに課題を足す。
func TestApplyAddsDecisionsLine(t *testing.T) {
	const repo = "github.com/example/app"
	add := func(t *testing.T, files ...string) (worker, owner, errs string) {
		t.Helper()
		l, _ := applyFixture(t, "S-0010|ほかの課題||||0\n")
		if len(files) > 0 {
			factsOrigin(t, repo, files...)
		} else {
			t.Setenv("GHQ_ROOT", t.TempDir()) // clone の無い置き場
		}
		var errb bytes.Buffer
		rec := Applied{Retro: "S-0020"}
		if err := addPlans(l, "S-0020", andonPlans(), &rec, "person", func() error { return nil }, &errb); err != nil {
			t.Fatal(err)
		}
		read := func(id string) string {
			b, err := os.ReadFile(os.Getenv("FAKE_STATE") + ".brief." + id)
			if err != nil {
				t.Fatalf("%s の依頼書が無い: %v", id, err)
			}
			return string(b)
		}
		return read("S-0021"), read("S-0022"), errb.String()
	}

	worker, owner, errs := add(t, ledger.DecisionsDir+"/2026-01-01-sample.md")
	if errs != "" || strings.Count(worker, ledger.DecisionsLine) != 1 {
		t.Fatalf("置き場を持つ repo の直す課題の依頼書に行が1つでない: err=%q\n%s", errs, worker)
	}
	line, evidence, settings := strings.Index(worker, "\n"+ledger.DecisionsLine+"\n"), strings.Index(worker, evidenceHead), strings.Index(worker, "## Settings")
	if line < 0 || evidence < 0 || settings < 0 || line > evidence || evidence > settings {
		t.Errorf("行が根拠の節の前・Settings の前の1行でない:\n%s", worker)
	}
	if strings.Contains(owner, "決定の記録:") {
		t.Errorf("オーナーの課題の依頼書に行を載せた:\n%s", owner)
	}

	if worker, _, errs := add(t, "docs/other.md"); errs != "" || strings.Contains(worker, "決定の記録:") {
		t.Errorf("置き場の無い repo の依頼書に行を載せた: err=%q\n%s", errs, worker)
	}

	worker, _, errs = add(t)
	want := "andon retro: repo " + repo + " の決定の記録の置き場（" + ledger.DecisionsDir + "）を読めない（続ける。"
	if !strings.HasPrefix(errs, want) || strings.Count(errs, "\n") != 1 || !strings.Contains(errs, "次の行を写す: "+ledger.DecisionsLine+"）") ||
		strings.Contains(worker, "決定の記録:") {
		t.Errorf("checkout を読めない repo: err=%q\n%s", errs, worker)
	}
}
