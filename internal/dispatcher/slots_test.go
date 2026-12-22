package dispatcher

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// slotsRig は担当の課題 2 本（doing）とレビュアーの課題 1 本（doing）を持ち、上限が 3 の kanban。
func slotsRig(t *testing.T) (p *project, log *strings.Builder) {
	t.Helper()
	log = &strings.Builder{}
	p = gluedProject(t, log)
	slotsFile(t, filepath.Join(p.l.Root, "project.json"), `{"version":1,"project":{"title":"x","prefix":"T"},"repos":[],"chief_of_staff":{"parallel":3}}`)
	slotsFile(t, filepath.Join(p.l.Dir, "log.jsonl"), "")
	for id, profile := range map[string]string{"T-0001": "claude-medium", "T-0002": "claude-medium", "T-0001-r1": "codex-review"} {
		slotsFile(t, filepath.Join(p.l.Dir, "issues", id, "issue.yaml"), "title: x\nstatus: doing\nprofile: "+profile+"\n")
	}
	return p, log
}

func slotsFile(t *testing.T, path, body string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(body), 0o644); err != nil {
		t.Fatal(err)
	}
}

func slotsLines(t *testing.T) []string {
	t.Helper()
	b, err := os.ReadFile(SlotsPath("demo"))
	if os.IsNotExist(err) {
		return nil
	}
	if err != nil {
		t.Fatal(err)
	}
	return strings.Split(strings.TrimSuffix(string(b), "\n"), "\n")
}

func recordAt(t *testing.T, p *project, at time.Time) int {
	t.Helper()
	p.recordSlots(at)
	return len(slotsLines(t))
}

func TestRecordSlots(t *testing.T) {
	p, log := slotsRig(t)
	at := time.Date(2026, 12, 22, 5, 0, 0, 0, time.UTC)
	recordAt(t, p, at)
	want := `{"at":"2026-12-22T05:00:00Z","limit":3,"working":2,"waiting":0,"behind":0,"reserved":0,"free":1}`
	if got := slotsLines(t); len(got) != 1 || got[0] != want {
		t.Fatalf("最初の行が違う:\n%q\n%q のはず", got, want)
	}
	if n := recordAt(t, p, at.Add(slotsEvery-time.Second)); n != 1 {
		t.Errorf("5 分たたずに足した: %d 行", n)
	}
	slotsFile(t, filepath.Join(p.l.Dir, "issues", "T-0002", "issue.yaml"), "title: x\nstatus: done\nprofile: claude-medium\n")
	if n := recordAt(t, p, at.Add(slotsEvery)); n != 2 {
		t.Fatalf("5 分たっても足さない: %d 行", n)
	}
	if got := slotsLines(t)[1]; !strings.Contains(got, `"at":"2026-12-22T05:05:00Z"`) || !strings.Contains(got, `"working":1`) {
		t.Errorf("今の数でない: %s", got)
	}
	// 時計が戻ったら、前の行に追いつくのを待たない
	if n := recordAt(t, p, at.Add(-time.Hour)); n != 3 {
		t.Errorf("時計が戻ったあとに足さない: %d 行", n)
	}
	if log.Len() != 0 {
		t.Errorf("通った記録でログを書いた: %s", log)
	}
}

// 上限を読めない回は、既定の上限で数えた行だと分かるように理由を残す。
func TestRecordSlotsWarn(t *testing.T) {
	p, _ := slotsRig(t)
	slotsFile(t, filepath.Join(p.l.Root, "project.json"), "{")
	recordAt(t, p, time.Date(2026, 12, 22, 5, 0, 0, 0, time.UTC))
	var l SlotsLine
	if got := slotsLines(t); len(got) != 1 || json.Unmarshal([]byte(got[0]), &l) != nil {
		t.Fatalf("行が読めない: %q", got)
	}
	if l.Limit != 2 || l.Working != 2 || len(l.Warn) != 1 || !strings.Contains(l.Warn[0], "project.json") {
		t.Errorf("上限を読めなかった理由が行に無い: %+v", l)
	}
}

// 数えられない・書けない回は行を足さず、ログは同じ理由で 1 行。戻れば次の巡で足す。
func TestRecordSlotsFailure(t *testing.T) {
	at := time.Date(2026, 12, 22, 5, 0, 0, 0, time.UTC)
	for name, brk := range map[string]func(*testing.T, *project) (mend func()){
		"履歴が無い": func(t *testing.T, p *project) func() {
			path := filepath.Join(p.l.Dir, "log.jsonl")
			if err := os.Remove(path); err != nil {
				t.Fatal(err)
			}
			return func() { slotsFile(t, path, "") }
		},
		"途中まで書いて落ちる": func(t *testing.T, _ *project) func() {
			old := write
			t.Cleanup(func() { write = old })
			write = func(f *os.File, b []byte) (int, error) {
				n, _ := f.Write(b[:5])
				return n, os.ErrClosed
			}
			return func() { write = old }
		},
	} {
		t.Run(name, func(t *testing.T) {
			p, log := slotsRig(t)
			mend := brk(t, p)
			p.recordSlots(at)
			p.recordSlots(at)
			if b, err := os.ReadFile(SlotsPath("demo")); err == nil && len(b) != 0 {
				t.Errorf("書けなかった回の行が残った: %q", b)
			}
			if n := strings.Count(log.String(), "並行の枠の数を記録できない"); n != 1 {
				t.Errorf("ログが %d 行（1 行のはず）: %s", n, log)
			}
			mend()
			p.recordSlots(at)
			if got := slotsLines(t); len(got) != 1 || !strings.HasPrefix(got[0], `{"at":"2026-12-22T05:00:00Z","limit":3,`) {
				t.Errorf("戻った巡で足さない: %q", got)
			}
		})
	}
}

// 書きかけの行や読めない行で終わったファイルにも、次の行を 1 行として足す。
func TestRecordSlotsBrokenTail(t *testing.T) {
	for _, tail := range []string{`{"at":"2026-12-22T04:5`, "{\n", `{"at":"x"}` + "\n", ""} {
		p, _ := slotsRig(t)
		slotsFile(t, SlotsPath("demo"), tail)
		recordAt(t, p, time.Date(2026, 12, 22, 5, 0, 0, 0, time.UTC))
		got := slotsLines(t)
		if !strings.HasPrefix(got[len(got)-1], `{"at":"2026-12-22T05:00:00Z",`) {
			t.Errorf("末尾が %q のとき、1 行として足さない: %q", tail, got)
		}
	}
}

// 巡（Pass）は、端末を確かめられずに見回りを飛ばした kanban でも記録し、chief_of_staff の無い kanban では記録しない。
func TestPassRecordsSlots(t *testing.T) {
	for _, tc := range []struct {
		name, config string
		want         int
	}{
		{"Chief of Staff の端末を確かめられない", "version: 3\nchief_of_staff: t6\n", 1},
		{"chief_of_staff が無い", "version: 3\n", 0},
	} {
		t.Run(tc.name, func(t *testing.T) {
			newScripted(t, "kanban", "hc", "herdr")
			t.Setenv("XDG_STATE_HOME", t.TempDir())
			ws := t.TempDir()
			slotsFile(t, filepath.Join(ws, "projects", "demo", "kanban", "config.yaml"), tc.config)
			var log strings.Builder
			c := &Dispatcher{WS: ws, Log: &log}
			c.Pass("")
			c.Pass("")
			if got := slotsLines(t); len(got) != tc.want {
				t.Errorf("%d 行（%d 行のはず）: %q\n%s", len(got), tc.want, got, &log)
			}
		})
	}
}
