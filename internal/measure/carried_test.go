package measure

import (
	"path/filepath"
	"strings"
	"testing"
)

// TestMeasureSkipsCarried は ADR-0068 決めたこと 8: 取り込みの形の head で前の判定を引き継いだ記録（carried_from のある記録）を、
// 差し戻しの率の分母にも分子にも数えない（同じ変更を 2 度数えない）。効率の節とプロファイルごとの節の両方で見る。
func TestMeasureSkipsCarried(t *testing.T) {
	root := fakeLedger(t)
	before, err := Measure(opts(root))
	if err != nil {
		t.Fatal(err)
	}
	lib := filepath.Join(root, "kanban/issues/S-0002/library/gate")
	put(t, filepath.Join(lib, "dddd.json"),
		`{"at": "2026-11-02T09:00:00Z", "id": "S-0002", "pr": "`+repoURL+`2", "tier": "B", "decision": "needs_human", "merged": false, "carried_from": "`+strings.Repeat("a", 40)+`"}`)
	res, err := Measure(opts(root))
	if err != nil {
		t.Fatal(err)
	}
	if got, want := res.Efficiency.Gate, before.Efficiency.Gate; got.Records != want.Records || got.NeedsHuman != want.NeedsHuman {
		t.Errorf("引き継いだ記録を数えた: %+v（前 %+v）", got, want)
	}
	if got, want := profileGate(res), profileGate(before); got != want {
		t.Errorf("プロファイルごとの節が引き継いだ記録を数えた: %v want %v", got, want)
	}
	// 数えないのは carried_from のある記録だけ（同じ形で無いものは数える）
	put(t, filepath.Join(lib, "eeee.json"),
		`{"at": "2026-11-02T09:30:00Z", "id": "S-0002", "pr": "`+repoURL+`2", "tier": "B", "decision": "needs_human", "merged": false}`)
	if res, err = Measure(opts(root)); err != nil {
		t.Fatal(err)
	}
	if got, want := res.Efficiency.Gate, before.Efficiency.Gate; got.Records != want.Records+1 || got.NeedsHuman != want.NeedsHuman+1 {
		t.Errorf("印の無い記録を数えない: %+v（前 %+v）", got, want)
	}
}
