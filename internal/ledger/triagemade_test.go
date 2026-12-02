package ledger

import (
	"encoding/json"
	"os"
	"path/filepath"
	"testing"
)

// TestTriageMadeAddingReview は TriageMade の review の数え方を見る。課題を作った項目（created_issue）が記録にあれば
// その項目の review だけで決まる。無ければ、記録の中の印の項目（adding）のどれかが on なら on で、t のタイトルでない印の項目も数える。
func TestTriageMadeAddingReview(t *testing.T) {
	const title = "足した課題"
	item := func(created, title, review string, adding bool) map[string]any {
		it := map[string]any{"decision": "fix", "issue": map[string]any{"title": title, "review": review}}
		if created != "" {
			it["created_issue"] = created
		}
		if adding {
			it["adding"] = true
			it["adding_at"] = "2026-11-01T00:00:00Z"
		}
		return it
	}
	for _, c := range []struct {
		name  string
		items []map[string]any
		want  string
	}{
		{"印の項目が t だけで off", []map[string]any{item("", title, "off", true)}, "off"},
		{"印の項目が t だけで on", []map[string]any{item("", title, "on", true)}, "on"},
		{"t でない印の項目の on も数える", []map[string]any{item("", title, "off", true), item("", "別の課題", "on", true)}, "on"},
		{"印の項目がどれも off", []map[string]any{item("", title, "off", true), item("", "別の課題", "off", true)}, "off"},
		{"作った項目があれば印の項目は数えない", []map[string]any{item("A-0005", title, "off", false), item("", "別の課題", "on", true)}, "off"},
		{"作った項目の on", []map[string]any{item("A-0005", title, "on", false), item("", "別の課題", "off", true)}, "on"},
	} {
		t.Run(c.name, func(t *testing.T) {
			root := t.TempDir()
			l := At(root)
			dir := filepath.Join(l.Dir, "library", "triage")
			if err := os.MkdirAll(dir, 0o755); err != nil {
				t.Fatal(err)
			}
			if err := os.WriteFile(filepath.Join(l.Dir, "config.yaml"), []byte("chief_of_staff: tc\n"), 0o644); err != nil {
				t.Fatal(err)
			}
			b, err := json.Marshal(map[string]any{"items": c.items})
			if err != nil {
				t.Fatal(err)
			}
			if err := os.WriteFile(filepath.Join(dir, "2026-11-01-T-0001.json"), b, 0o644); err != nil {
				t.Fatal(err)
			}
			rows := []Row{{By: "terminal:tc", ID: "A-0005", Change: map[string]any{"add": true}}}
			is := Issue{"id": "A-0005", "title": title, "created": "2026-11-01T00:00:01Z"}
			name, review := l.TriageMade(rows, is)
			if name != "T-0001" || review != c.want {
				t.Errorf("TriageMade = (%q, %q), want (T-0001, %q)", name, review, c.want)
			}
		})
	}
}
