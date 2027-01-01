package digest

import (
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
	"time"
)

// cpuRows は from から to まで 5 分ごとの CPU の記録の行を、日ごとのファイルに足す（to を含む）。
func (f *fake) cpuRows(from, to string) {
	f.t.Helper()
	a, err := time.Parse(timeLayout, from)
	if err != nil {
		f.t.Fatal(err)
	}
	b, err := time.Parse(timeLayout, to)
	if err != nil {
		f.t.Fatal(err)
	}
	for ; !a.After(b); a = a.Add(5 * time.Minute) {
		f.cpuRaw(a.Format("2006-01-02"), `{"at":"`+a.Format(time.RFC3339)+`","secs":300,"cgroup":{"usage_usec":1}}`+"\n")
	}
}

func (f *fake) cpuRaw(day, body string) {
	f.t.Helper()
	if err := os.MkdirAll(f.env.CPU, 0o755); err != nil {
		f.t.Fatal(err)
	}
	file, err := os.OpenFile(filepath.Join(f.env.CPU, day+".jsonl"), os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0o644)
	if err != nil {
		f.t.Fatal(err)
	}
	_, err = file.WriteString(body)
	if cerr := file.Close(); err == nil {
		err = cerr
	}
	if err != nil {
		f.t.Fatal(err)
	}
}

func cpuSkips(in *Input) []string {
	var out []string
	for _, s := range in.Skipped {
		if s.Source == cpuSource {
			out = append(out, s.Reason)
		}
	}
	return out
}

// 受け入れ条件 2・3（ADR-0090 決めたこと 7）: 止まっていた区間が入力と、1 枚の気になることの節に出る。期間は 11-20 10:00 から 11-21 10:00（前のダイジェストが無い）。
func TestStopped(t *testing.T) {
	const row = "<td>セルか dispatcher が止まっていた</td>"
	cases := []struct {
		name  string
		rows  [][2]string
		sent  string // 前のダイジェストの until
		setup func(*fake)
		want  []Stop
		skips []string // skipped の理由に含む文
		html  string
	}{
		{name: "日をまたいで止まった", rows: [][2]string{{"2026-11-20T09:00:00Z", "2026-11-20T16:00:00Z"}, {"2026-11-21T02:30:00Z", "2026-11-21T09:55:00Z"}},
			want: []Stop{{"2026-11-20T16:00:00Z", "2026-11-21T02:30:00Z", 630}}, html: "11/20 16:00 から 11/21 02:30 まで（10 時間 30 分）"},
		{name: "空きがちょうど 15 分", rows: [][2]string{{"2026-11-20T09:00:00Z", "2026-11-20T16:00:00Z"}, {"2026-11-20T16:15:00Z", "2026-11-21T09:55:00Z"}}, want: []Stop{}},
		{name: "空きが 16 分", rows: [][2]string{{"2026-11-20T09:00:00Z", "2026-11-20T16:00:00Z"}, {"2026-11-20T16:16:00Z", "2026-11-21T09:56:00Z"}},
			want: []Stop{{"2026-11-20T16:00:00Z", "2026-11-20T16:16:00Z", 16}}, html: "（16 分）"},
		{name: "期間の前から続く空きは始まりを切らない", rows: [][2]string{{"2026-11-18T09:00:00Z", "2026-11-18T10:00:00Z"}, {"2026-11-20T12:00:00Z", "2026-11-21T09:55:00Z"}},
			want: []Stop{{"2026-11-18T10:00:00Z", "2026-11-20T12:00:00Z", 3000}}, html: "（50 時間 0 分）"},
		{name: "期間の始まりまでに終わった空きは前の 1 枚のもの", rows: [][2]string{{"2026-11-18T09:00:00Z", "2026-11-18T10:00:00Z"}, {"2026-11-20T10:00:00Z", "2026-11-21T09:55:00Z"}}, want: []Stop{}},
		{name: "2 回止まった", rows: [][2]string{{"2026-11-20T09:00:00Z", "2026-11-20T12:00:00Z"}, {"2026-11-20T13:00:00Z", "2026-11-20T14:00:00Z"}, {"2026-11-20T15:00:00Z", "2026-11-21T09:55:00Z"}},
			want: []Stop{{"2026-11-20T12:00:00Z", "2026-11-20T13:00:00Z", 60}, {"2026-11-20T14:00:00Z", "2026-11-20T15:00:00Z", 60}}, html: "（1 時間 0 分）"},
		{name: "記録の置き場が無い", want: []Stop{}, skips: []string{"記録の置き場が無い"}},
		{name: "行が 1 つも無い", setup: func(f *fake) { f.cpuRaw("2026-11-21", "") }, want: []Stop{}, skips: []string{"読める行が無い"}},
		{name: "止まる時に書きかけた行", rows: [][2]string{{"2026-11-20T09:00:00Z", "2026-11-20T16:00:00Z"}, {"2026-11-21T02:30:00Z", "2026-11-21T09:55:00Z"}},
			setup: func(f *fake) { f.cpuRaw("2026-11-20", `{"at":"2026-11-20T16:0`) },
			want:  []Stop{{"2026-11-20T16:00:00Z", "2026-11-21T02:30:00Z", 630}}, skips: []string{"読めない行が 1 行"}, html: "（10 時間 30 分）"},
		{name: "日のファイルが 1 つ読めない", rows: [][2]string{{"2026-11-20T09:00:00Z", "2026-11-20T12:00:00Z"}, {"2026-11-21T02:30:00Z", "2026-11-21T09:55:00Z"}},
			setup: func(f *fake) {
				if err := os.Mkdir(filepath.Join(f.env.CPU, "2026-11-19.jsonl"), 0o755); err != nil {
					f.t.Fatal(err)
				}
			}, want: []Stop{}, skips: []string{"2026-11-19.jsonl が読めない"}},
		{name: "日の名前でないファイルは読まない", rows: [][2]string{{"2026-11-20T09:00:00Z", "2026-11-21T09:55:00Z"}},
			setup: func(f *fake) { f.cpuRaw("memo", "x\n") }, want: []Stop{}},
		{name: "始まりの行が消えた", sent: "2026-11-20T10:00:00Z", rows: [][2]string{{"2026-11-21T02:30:00Z", "2026-11-21T09:55:00Z"}},
			want: []Stop{}, skips: []string{"2026-11-21T02:30:00Z より前の行が無い"}},
		{name: "終わりの行が無い", rows: [][2]string{{"2026-11-20T09:00:00Z", "2026-11-20T12:00:00Z"}},
			want: []Stop{}, skips: []string{"2026-11-20T12:00:00Z より後の行が無い"}},
		{name: "期間に行が無い", rows: [][2]string{{"2026-11-18T09:00:00Z", "2026-11-18T10:00:00Z"}},
			want: []Stop{}, skips: []string{"2026-11-18T10:00:00Z より後の行が無い"}},
		{name: "最後の行が16分前", rows: [][2]string{{"2026-11-20T08:59:00Z", "2026-11-21T09:44:00Z"}},
			want: []Stop{}, skips: []string{"2026-11-21T09:44:00Z より後の行が無い"}},
		{name: "最後の行が15分前", rows: [][2]string{{"2026-11-20T09:00:00Z", "2026-11-21T09:45:00Z"}}, want: []Stop{}},
		{name: "終わりの行が今より後だけ", rows: [][2]string{{"2026-11-20T09:00:00Z", "2026-11-20T12:00:00Z"}, {"2026-11-21T10:05:00Z", "2026-11-21T10:30:00Z"}},
			want: []Stop{}, skips: []string{"2026-11-20T12:00:00Z より後の行が無い"}},
		{name: "前のダイジェストが無く始まりの行も無い", rows: [][2]string{{"2026-11-21T02:30:00Z", "2026-11-21T09:55:00Z"}},
			want: []Stop{}, skips: []string{"2026-11-21T02:30:00Z より前の行が無い"}},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			f := newFake(t)
			f.env.CPU = filepath.Join(filepath.Dir(f.root), "state", "cpu")
			f.merged("S-0001", 1, "2026-11-21T08:00:00Z", sha1, true)
			if c.sent != "" {
				f.issue("S-0090", "done", "routine: daily-digest")
				f.lib("S-0090", "digest/sent.json", `{"issue": "S-0090", "since": "2026-11-01T00:00:00Z", "until": "`+c.sent+`", "destinations": [{"kind": "files", "at": "`+c.sent+`", "ok": true, "url": "http://files.cell.localhost:1355/x.html"}]}`)
			}
			for _, r := range c.rows {
				f.cpuRows(r[0], r[1])
			}
			if c.setup != nil {
				c.setup(f)
			}
			in := f.collect("S-0100")
			if !reflect.DeepEqual(in.Stopped, c.want) {
				t.Errorf("stopped: %+v（want %+v）", in.Stopped, c.want)
			}
			skips := cpuSkips(in)
			if len(skips) != len(c.skips) {
				t.Errorf("skipped: %q（want %q を含む）", skips, c.skips)
			}
			for i := range min(len(skips), len(c.skips)) {
				if !strings.Contains(skips[i], c.skips[i]) {
					t.Errorf("skipped: %q に %q が無い", skips[i], c.skips[i])
				}
			}
			html := buildHTML(t, f, validText())
			_, sec, ok := strings.Cut(html, "<h2>気になること</h2>")
			sec, _, end := strings.Cut(sec, "<h2>")
			if !ok || !end {
				t.Fatal("気になることの節が無い")
			}
			if n := strings.Count(sec, row); n != len(c.want) || strings.Count(html, row) != n {
				t.Errorf("気になることの節の行が %d（want %d）: %s", n, len(c.want), sec)
			}
			if !strings.Contains(sec, c.html) {
				t.Errorf("気になることの節に %q が無い: %s", c.html, sec)
			}
			for _, s := range c.skips {
				if !strings.Contains(html, s) {
					t.Errorf("1 枚に読めなかったことが出ていない: %q", s)
				}
			}
		})
	}
}

// 前のバージョンの入力（stopped の欄が無い）からも組み立てられ、行は出ない。
func TestStoppedOldInput(t *testing.T) {
	f := newFake(t)
	f.merged("S-0001", 1, "2026-11-21T08:00:00Z", sha1, true)
	in := f.collect("S-0100")
	in.Stopped = nil
	path, err := writeInput(f.root, "S-0100", in)
	if err != nil {
		t.Fatal(err)
	}
	b, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(b), `"stopped"`) {
		t.Fatalf("検査の前提: 入力に stopped がある")
	}
	if html := buildHTML(t, f, validText()); strings.Contains(html, "セルか dispatcher が止まっていた") {
		t.Errorf("区間の無い入力から行を出した")
	}
}
