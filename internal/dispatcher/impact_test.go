package dispatcher

import (
	"strings"
	"testing"

	"andon/internal/contract"
)

func TestImpactDetail(t *testing.T) {
	sha := strings.Repeat("a", 40)
	many := make([]string, 25)
	for i := range many {
		many[i] = "f" + string(rune('a'+i))
	}
	res := contract.Impact{Issue: "A-1", PR: "https://github.com/example/app/pull/1", Sha: sha, Issues: []contract.ImpactIssue{
		{Issue: "A-2", Contains: true, Conflict: true, Overlap: []string{"x"}},
		{Issue: "A-3", Overlap: []string{}, BriefRefs: []string{}},
		{Issue: "A-4", Conflict: true, ConflictFiles: []string{"x"}, Overlap: many, BriefRefs: []string{"docs/a.md"}},
		{Issue: "A-5", Error: "branch demo/A-5 が読めない"},
		{Issue: "A-6", Status: "review", Overlap: []string{}, BriefRefs: []string{}},
	}}
	typed, ok := ImpactDetail(res)
	d := jsonDetail(typed)
	if !ok || d["pr"] != res.PR || d["sha"] != sha || d["reserve_update"] != false {
		t.Fatalf("detail = %v", d)
	}
	rows := d["issues"].([]any)
	if len(rows) != 2 {
		t.Fatalf("影響のある課題は A-4・A-5 の2件のはず: %v", rows)
	}
	a4, a5 := rows[0].(map[string]any), rows[1].(map[string]any)
	if a4["issue"] != "A-4" || a4["conflict"] != true || len(a4["overlap"].([]any)) != 20 || len(a4["brief_refs"].([]any)) != 1 || a4["error"] != nil {
		t.Errorf("A-4 = %v", a4)
	}
	if a5["issue"] != "A-5" || a5["error"] == nil || len(a5["overlap"].([]any)) != 0 {
		t.Errorf("A-5 = %v", a5)
	}
	for _, r := range rows {
		if _, ok := r.(map[string]any)["checks_moved"]; ok {
			t.Errorf("通知の行に checks_moved を書いた（ADR-0086 決めたこと 3）: %v", r)
		}
	}
	if _, ok := ImpactDetail(contract.Impact{PR: res.PR, Sha: sha, Issues: res.Issues[:2]}); ok {
		t.Error("影響のある課題が無いのに detail を作った")
	}

	got := line(Notification{Issue: "A-1", Kind: "impact", Detail: typed})
	want := "A-1 impact: https://github.com/example/app/pull/1 のマージ（aaaaaaaaaaaa）で A-4（衝突・重なり 20・依頼書 1）; A-5（読めない）。andon issue impact A-1 で事実を読む"
	if got != want {
		t.Errorf("line =\n %s\nwant\n %s", got, want)
	}

	got = line(Notification{Issue: "A-1", Kind: "impact", Detail: contract.ImpactDetail{PR: res.PR, Error: "3 回打って失敗: exit status 1"}})
	want = "A-1 impact: https://github.com/example/app/pull/1 のマージの影響を集められなかった（3 回打って失敗: exit status 1）。andon issue impact A-1 を打って読む"
	if got != want {
		t.Errorf("line =\n %s\nwant\n %s", got, want)
	}
}
