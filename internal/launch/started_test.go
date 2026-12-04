package launch

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// LastStarted は、起動の記録のうち続きからでない最後の行の at を返す（ADR-0070 決めたこと 29）。続きからの行は飛ばし、
// 記録が無いか続きからでない行が無ければ ok は false。JSON でない行と時刻でない at は誤り。
func TestLastStarted(t *testing.T) {
	dir := t.TempDir()
	put := func(body string) string {
		p := filepath.Join(dir, "launches.jsonl")
		os.WriteFile(p, []byte(body), 0o644)
		return p
	}
	if at, ok, err := LastStarted(filepath.Join(dir, "none.jsonl")); ok || err != nil || !at.IsZero() {
		t.Fatalf("記録が無い: %v %v %v", at, ok, err)
	}
	p := put(`{"at":"2026-12-05T01:00:00Z","launch":"start"}
{"at":"2026-12-05T02:00:00Z","launch":"fallback"}

{"at":"2026-12-05T03:00:00Z","launch":"fresh"}
{"at":"2026-12-05T04:00:00Z","launch":"resume"}
{"at":"2026-12-05T05:00:00Z","launch":"resume"}
`)
	at, ok, err := LastStarted(p)
	if !ok || err != nil || !at.Equal(time.Date(2026, 12, 5, 3, 0, 0, 0, time.UTC)) {
		t.Fatalf("続きからの行の前の fresh の時刻でない: %v %v %v", at, ok, err)
	}
	if at, ok, err := LastStarted(put(`{"at":"2026-12-05T04:00:00Z","launch":"resume"}` + "\n")); ok || err != nil || !at.IsZero() {
		t.Fatalf("続きからの行だけ: %v %v %v", at, ok, err)
	}
	for body, why := range map[string]string{
		`{"at":"2026-12-05T01:00:00Z","launch":"start"}` + "\n" + `{"at":` + "\n": "JSON でない",
		`{"at":"yesterday","launch":"start"}` + "\n":                              "時刻でない",
	} {
		if _, ok, err := LastStarted(put(body)); ok || err == nil || !strings.Contains(err.Error(), why) {
			t.Errorf("%q: %v %v（%q の誤りでない）", body, ok, err, why)
		}
	}
}
