package digest

import (
	"slices"
	"strings"
	"testing"

	"andon/internal/contract"
)

// sent.json の kind tray の行の形（ADR-0064 決めたこと 11）。tests/schema.sh は tray を名指せないので、ここで見る。
func TestSentTrayRowShape(t *testing.T) {
	const head = `{"issue": "S-0100", "since": "2026-11-20T10:00:00Z", "until": "2026-11-21T10:00:00Z", "destinations": [` +
		`{"kind": "files", "at": "2026-11-21T10:01:00Z", "ok": true, "url": "http://tray.cell.localhost:1355/r/01"}, `
	for _, c := range []struct {
		row  string
		pass bool
		why  string
	}{
		{`{"kind": "tray", "at": "2026-11-21T10:01:00Z", "ok": true, "url": "https://tray.example.com/r/01"}`, true, "Cloudflare の tray に届いた"},
		{`{"kind": "tray", "at": "2026-11-21T10:01:00Z", "ok": false, "error": "HTTP 503"}`, true, "送りそこねた"},
		{`{"kind": "tray", "at": "2026-11-21T10:01:00Z", "ok": true}`, false, "届いたのに url が無い"},
		{`{"kind": "tray", "at": "2026-11-21T10:01:00Z", "ok": true, "url": "https://tray.example.com/r/01", "path": "files/a.html"}`, false, "path を持つ"},
		{`{"kind": "tray", "at": "2026-11-21T10:01:00Z", "ok": true, "url": "https://tray.example.com/r/01", "channel": "C01"}`, false, "channel を持つ"},
		{`{"kind": "tray", "at": "2026-11-21T10:01:00Z", "ok": false, "error": "x", "url": "https://tray.example.com/r/01"}`, false, "送りそこねたのに url"},
	} {
		err := contract.SchemaDigestSent.Check([]byte(head + c.row + `]}`))
		if (err == nil) != c.pass {
			t.Errorf("%s: err=%v（%s）", c.why, err, strings.TrimSpace(c.row))
		}
	}
}

// plan は、Cloudflare の tray を選んだかを読めないとき、前に送りそこねた tray の行を残す（落とすと、送りそこねたことが sent.json から
// 消え、送り直せないと言う誤りも出ない）。読めて選んでいないときは落とし、済んだ行は読めても読めなくても残す。
func TestPlanKeepsFailedTrayWhenUnread(t *testing.T) {
	const now = "2026-11-21T10:05:00Z"
	files := Destination{Kind: kindFiles, At: "2026-11-21T10:01:00Z", OK: true, URL: "http://tray.cell.localhost:1355/r/01"}
	failed := Destination{Kind: kindTray, At: "2026-11-21T10:01:00Z", Error: "HTTP 503"}
	sent := Destination{Kind: kindTray, At: "2026-11-21T10:01:00Z", OK: true, URL: "https://tray.example.com/r/01"}
	for _, c := range []struct {
		why                  string
		old                  Destination
		remote, remoteUnread bool
		want                 []Destination
	}{
		{"選んだかを読めない・送りそこねた行", failed, false, true, []Destination{files, failed}},
		{"選んだかを読めない・済んだ行", sent, false, true, []Destination{files, sent}},
		{"選んでいない・送りそこねた行", failed, false, false, []Destination{files}},
		{"選んでいない・済んだ行", sent, false, false, []Destination{files, sent}},
		{"選んでいる・送りそこねた行", failed, true, false, []Destination{files, {Kind: kindTray, At: now, Error: notSent}}},
	} {
		got := plan([]Destination{files, c.old}, nil, false, c.remote, c.remoteUnread, now)
		if !slices.Equal(got, c.want) {
			t.Errorf("%s: plan = %+v, want %+v", c.why, got, c.want)
		}
	}
}
