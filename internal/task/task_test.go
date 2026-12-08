package task

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"andon/internal/ledger"
	"andon/internal/ledger/ledgertest"
)

var at0 = time.Date(2026, 12, 8, 10, 0, 0, 0, time.UTC)

// faultLedger は本物の kanban の CLI を包んだ偽の CLI（ledgertest.Fault）で打つ、一時の kanban（Chief of Staff は t5）。
func faultLedger(t *testing.T, f *ledgertest.Fault) *ledger.Ledger {
	t.Helper()
	t.Setenv("HC_TERMINAL_ID", "t5")
	root := filepath.Join(t.TempDir(), "demo")
	f.Kanban(root, "", nil, "init", "--root", root, "--prefix", "T")
	f.Kanban(root, "", nil, "config", "set", "chief_of_staff=t5")
	return ledger.At(root)
}

// state は課題（束の予約キーと印）と、束の記録（時刻を除く）と依頼書を、比べられる文字列にする。
func state(t *testing.T, l *ledger.Ledger) string {
	t.Helper()
	issues, err := l.List()
	if err != nil {
		t.Fatal(err)
	}
	var b strings.Builder
	for _, is := range issues {
		id := is.Str("id")
		fmt.Fprintf(&b, "issue %s title=%s status=%s who=%s only_owner=%s batch=%s later=%s later_until=%s\n", id, is.Str("title"), is.Str("status"),
			is.Str("who"), is.Str("only_owner"), is.Str("batch"), is.Str("later"), is.Str("later_until"))
		brief, _ := os.ReadFile(filepath.Join(l.Dir, "issues", id, "brief.md"))
		fmt.Fprintf(&b, "brief %s\n%s", id, brief)
		rows, err := Read(l, id)
		if err != nil {
			t.Fatal(err)
		}
		for _, r := range rows {
			r.At = ""
			j, _ := json.Marshal(r)
			fmt.Fprintf(&b, "row %s %s\n", id, j)
		}
	}
	return b.String()
}

func rowWork(text, key string) Work {
	return Work{Text: text, OnlyOwner: "手元の画面はオーナーにだけ見える", From: "PR " + key, Key: key, Steps: "operate.md の置き直す節",
		Check: "無し", Batch: Rebuild, See: true}
}

// 束に 2 行を足す道（置いてある束を作る add と set・依頼書の brief）は、どこで止めても、同じ command を打ち直せば、止めなかった回と
// 同じ課題と記録と依頼書に揃う（束が 2 本にならず、行が重ならない。ADR-0074 決めたこと 11・受け入れ条件 12）。
func TestCreateBatchConvergesAfterAnyStop(t *testing.T) {
	f := ledgertest.NewFault(t)
	var l *ledger.Ledger
	run := func() error {
		for _, w := range []Work{rowWork("部品を置き直して画面を見る", "k1"), rowWork("ボードの Done を見る", "k2")} {
			if _, err := Create(l, w, at0, true); err != nil {
				return err
			}
		}
		return nil
	}
	f.Converge(t, ledgertest.Case{
		Setup: func(t *testing.T) { l = faultLedger(t, f) },
		Run:   run,
		Tries: 2,
		State: func(t *testing.T) string {
			s := state(t, l)
			if strings.Count(s, "batch=rebuild later=") != 1 || strings.Count(s, `"event":"add"`) != 2 {
				t.Errorf("束が 1 本で行が 2 行でない:\n%s", s)
			}
			return s
		},
	})
}

// 束を呼んで行 2 を持ち越し、新しい行を足し、行 1 を済みにする道は、どこで止めても、同じ command を打ち直せば揃う
// （受け入れ条件 13）。下ごしらえの束（行 1・2）は止めずに作る。
func TestCallCarryCloseConvergesAfterAnyStop(t *testing.T) {
	f := ledgertest.NewFault(t)
	var l *ledger.Ledger
	var first string
	f.Converge(t, ledgertest.Case{
		Setup: func(t *testing.T) {
			l = faultLedger(t, f)
			r, err := Create(l, rowWork("部品を置き直して画面を見る", "k1"), at0, true)
			if err != nil {
				t.Fatal(err)
			}
			if _, err := Create(l, rowWork("ボードの Done を見る", "k2"), at0.Add(time.Minute), true); err != nil {
				t.Fatal(err)
			}
			first = r.ID
		},
		Run: func() error {
			if _, err := Call(l, first, []int{2}, at0.Add(time.Hour)); err != nil {
				return err
			}
			if _, err := Create(l, rowWork("plugin を置き直す", "k3"), at0.Add(2*time.Hour), true); err != nil {
				return err
			}
			_, err := Close(l, first, []int{1}, nil, at0.Add(3*time.Hour))
			return err
		},
		Tries: 2,
		State: func(t *testing.T) string { return state(t, l) },
	})
}

// 束でない手作業（置いておく印つき）は、add のあと set の前に止まっても、打ち直すと同じ課題に印を書き、2 本目を足さない。
func TestCreateTaskConvergesAfterAnyStop(t *testing.T) {
	f := ledgertest.NewFault(t)
	var l *ledger.Ledger
	w := Work{Text: "Slack のトークンを置く", OnlyOwner: "アカウントはオーナーのもの", From: "A-1", Due: "今週",
		Mark: ledger.Mark{Later: "答えを待つ仕事が無い", Until: "2026-12-20"}}
	f.Converge(t, ledgertest.Case{
		Setup: func(t *testing.T) { l = faultLedger(t, f) },
		Run: func() error {
			_, err := Create(l, w, at0, true)
			return err
		},
		State: func(t *testing.T) string { return state(t, l) },
	})
}

// 受け入れ条件 13 の流れを、止めずに打って中身で見る: 呼んだ束は行 1 だけを持ち、新しい置いてある束が行 2 を元の足した日時と鍵の
// まま持つ。そのあとの行は新しい束に足され、行 1 を済みにすると元の束の依頼書に開いている行が無く、記録に 3 種の行が残る。
func TestCallCarriesRowWithItsTime(t *testing.T) {
	f := ledgertest.NewFault(t)
	l := faultLedger(t, f)
	a, err := Create(l, rowWork("部品を置き直して画面を見る", "k1"), at0, true)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := Create(l, rowWork("ボードの Done を見る", "k2"), at0.Add(time.Minute), true); err != nil {
		t.Fatal(err)
	}
	to, err := Call(l, a.ID, []int{2}, at0.Add(time.Hour))
	if err != nil || to == "" || to == a.ID {
		t.Fatalf("Call = %q, %v", to, err)
	}
	called, err := l.Show(a.ID)
	if err != nil || called.Str("later") != "" || called.Str("batch") != Rebuild {
		t.Fatalf("呼んだ束に印が残る: %v %v", called, err)
	}
	moved, err := Read(l, to)
	if err != nil || len(moved) != 1 || moved[0].Key != "k2" || moved[0].At != at0.Add(time.Minute).Format(time.RFC3339) ||
		moved[0].CarriedFrom != a.ID+"#2" || moved[0].N != 1 {
		t.Fatalf("持ち越した行: %+v %v", moved, err)
	}
	r, err := Create(l, rowWork("plugin を置き直す", "k3"), at0.Add(2*time.Hour), true)
	if err != nil || r.ID != to {
		t.Fatalf("呼んだあとの行が新しい束に足されない: %+v %v", r, err)
	}
	left, err := Close(l, a.ID, []int{1}, nil, at0.Add(3*time.Hour))
	if err != nil || left != 0 {
		t.Fatalf("Close = %d, %v", left, err)
	}
	brief, _ := os.ReadFile(filepath.Join(l.Dir, "issues", a.ID, "brief.md"))
	if !strings.Contains(string(brief), "開いている行:\n無し\n") {
		t.Errorf("元の束の依頼書に開いている行が残る:\n%s", brief)
	}
	rows, _ := Read(l, a.ID)
	var events []string
	for _, x := range rows {
		events = append(events, x.Event)
	}
	if !slices.Equal(events, []string{"add", "add", "carry", "close"}) {
		t.Errorf("元の束の記録: %v", events)
	}
	// 済んだ行・持ち越した行・無い行を済みにしようとすると断る（済んだ行は打ち直しとして飛ばす）
	if _, err := Close(l, a.ID, []int{2}, nil, at0); err == nil || !strings.Contains(err.Error(), "持ち越した") {
		t.Errorf("持ち越した行を済みにできた: %v", err)
	}
	if _, err := Close(l, a.ID, []int{9}, nil, at0); err == nil || !strings.Contains(err.Error(), "行 9 が無い") {
		t.Errorf("無い行を済みにできた: %v", err)
	}
	if left, err := Close(l, a.ID, []int{1}, nil, at0); err != nil || left != 0 {
		t.Errorf("済んだ行の打ち直しが断られた: %d %v", left, err)
	}
	if _, err := Close(l, to, nil, []int{2}, at0); err != nil {
		t.Fatal(err)
	}
	if lines := Lines(mustRead(t, l, to)); lines[1].State != "bad" || lines[0].State != "open" {
		t.Errorf("おかしかった行: %+v", lines)
	}
}

func mustRead(t *testing.T, l *ledger.Ledger, id string) []Row {
	t.Helper()
	rows, err := Read(l, id)
	if err != nil {
		t.Fatal(err)
	}
	return rows
}

// 同じ鍵の行は、呼んだ束にあっても足さない。持ち越した行の鍵は先の束で数える。
func TestSameKeyNotAddedTwice(t *testing.T) {
	f := ledgertest.NewFault(t)
	l := faultLedger(t, f)
	a, err := Create(l, rowWork("部品を置き直して画面を見る", "k1"), at0, true)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := Call(l, a.ID, nil, at0); err != nil {
		t.Fatal(err)
	}
	r, err := Create(l, rowWork("部品を置き直して画面を見る（言い直し）", "k1"), at0, true)
	if err != nil || r.Added || r.ID != a.ID || r.N != 1 {
		t.Fatalf("呼んだ束にある鍵の行を足した: %+v %v", r, err)
	}
	issues, _ := l.List()
	if len(issues) != 1 {
		t.Errorf("同じ鍵で束を作った: %d 本", len(issues))
	}
}

// 打ち直しの相手にするのは、依頼書がこの手作業の型の課題だけ。同じタイトルの担当の課題・判断の課題・別の理由の手作業を
// 手作業に書き換えず、新しい課題を作る（相手の課題の予約キーと依頼書は変えない）。
func TestCreateTaskResumeSkipsOtherIssues(t *testing.T) {
	w := Work{Text: "README を直す", OnlyOwner: "repo の設定はオーナーだけが変えられる"}
	for name, setup := range map[string]func(t *testing.T, f *ledgertest.Fault, l *ledger.Ledger){
		"担当の課題": func(t *testing.T, f *ledgertest.Fault, l *ledger.Ledger) {},
		"判断の課題": func(t *testing.T, f *ledgertest.Fault, l *ledger.Ledger) {
			f.Kanban(l.Root, "", nil, "set", "T-0001", "who=person")
		},
		"別の理由の手作業": func(t *testing.T, f *ledgertest.Fault, l *ledger.Ledger) {
			f.Kanban(l.Root, "", nil, "set", "T-0001", "who=person", "only_owner=別の理由")
		},
	} {
		t.Run(name, func(t *testing.T) {
			f := ledgertest.NewFault(t)
			l := faultLedger(t, f)
			f.Kanban(l.Root, "担当の依頼書\n", nil, "add", "--brief", "-", "--", w.Text)
			setup(t, f, l)
			before, _ := l.Show("T-0001")
			r, err := Create(l, w, at0, true)
			if err != nil || !r.Added || r.ID == "T-0001" {
				t.Fatalf("同じタイトルの課題を打ち直しの相手にした: %+v %v", r, err)
			}
			after, _ := l.Show("T-0001")
			brief, _ := os.ReadFile(filepath.Join(l.Dir, "issues", "T-0001", "brief.md"))
			if after.Str("who") != before.Str("who") || after.Str("only_owner") != before.Str("only_owner") || string(brief) != "担当の依頼書\n" {
				t.Errorf("同じタイトルの課題を書き換えた: who=%q only_owner=%q 依頼書=%q", after.Str("who"), after.Str("only_owner"), brief)
			}
		})
	}
}

// 鍵を省いた束の行は、出どころが違えば同じ文でも別の行になる（出どころの違う確かめを 1 行にまとめて取りこぼさない）。
// 出どころも同じなら 1 行のまま。
func TestDefaultKeyIncludesFrom(t *testing.T) {
	f := ledgertest.NewFault(t)
	l := faultLedger(t, f)
	w := Work{Text: "部品を置き直してパネルを見る", OnlyOwner: "手元の画面はオーナーにだけ見える", Batch: Rebuild, See: true}
	var got []string
	for _, from := range []string{"PR 920", "PR 925", "PR 925"} {
		w.From = from
		r, err := Create(l, w, at0, true)
		if err != nil {
			t.Fatal(err)
		}
		got = append(got, fmt.Sprintf("%s#%d %v", r.ID, r.N, r.Added))
	}
	if want := []string{"T-0001#1 true", "T-0001#2 true", "T-0001#2 false"}; !slices.Equal(got, want) {
		t.Errorf("出どころの違う同じ文の行: %v、want %v", got, want)
	}
}

// 済んだ行と片付いた束の行の鍵は、同じ手作業がまた要ることを止めない（次の作り直しで、同じ文の確かめをまた足せる）。
// 開いている行の鍵は、今までどおり足さない。
func TestClosedRowKeyAddsAgain(t *testing.T) {
	for _, done := range []bool{false, true} {
		t.Run(fmt.Sprintf("束を片付けた=%v", done), func(t *testing.T) {
			f := ledgertest.NewFault(t)
			l := faultLedger(t, f)
			a, err := Create(l, rowWork("部品を置き直して画面を見る", "k1"), at0, true)
			if err != nil {
				t.Fatal(err)
			}
			if r, err := Create(l, rowWork("部品を置き直して画面を見る", "k1"), at0, true); err != nil || r.Added {
				t.Fatalf("開いている行の鍵で足した: %+v %v", r, err)
			}
			if _, err := Call(l, a.ID, nil, at0); err != nil {
				t.Fatal(err)
			}
			if _, err := Close(l, a.ID, []int{1}, nil, at0); err != nil {
				t.Fatal(err)
			}
			if done {
				f.Kanban(l.Root, "", nil, "done", a.ID)
			}
			r, err := Create(l, rowWork("部品を置き直して画面を見る", "k1"), at0, true)
			if err != nil || !r.Added || r.ID == a.ID {
				t.Errorf("済んだ行と同じ鍵の行を、置いてある束に足さなかった: %+v %v", r, err)
			}
		})
	}
}

// 記録の読めない行・形の違う行は、黙って飛ばさずに誤り（飛ばすと、足した行を足していないと読んで重ねる）。
func TestReadRefusesBrokenRecord(t *testing.T) {
	for name, body := range map[string]string{
		"JSON でない":   "{\n",
		"知らない event": `{"event":"drop","n":1,"at":"2026-12-08T10:00:00Z"}` + "\n",
		"足した行に鍵が無い":  `{"event":"add","n":1,"at":"2026-12-08T10:00:00Z","do":"do","text":"x","only_owner":"y"}` + "\n",
		"知らないキー":     `{"event":"close","n":1,"at":"2026-12-08T10:00:00Z","result":"ok","x":1}` + "\n",
	} {
		t.Run(name, func(t *testing.T) {
			if _, err := Parse([]byte(body), "T-0001"); err == nil {
				t.Errorf("読めない記録を読んだ: %q", body)
			}
		})
	}
	rows, err := Parse([]byte(`{"event":"close","n":1,"at":"2026-12-08T10:00:00Z","result":"bad"}`), "T-0001")
	if err != nil || len(rows) != 1 {
		t.Errorf("末尾に改行の無い行を読めない: %v", err)
	}
}

// Validate は、束でない手作業の置いておく印に呼び戻す日を求め、束の行に印を付けさせない（ADR-0074 決めたこと 13）。
func TestValidate(t *testing.T) {
	ok := Work{Text: "x", OnlyOwner: "y"}
	for name, w := range map[string]Work{
		"呼ぶ":          ok,
		"置いておく（日付つき）": {Text: "x", OnlyOwner: "y", Mark: ledger.Mark{Later: "z", Until: "2026-12-20"}},
		"束の行":         {Text: "x", OnlyOwner: "y", Batch: "rebuild", See: true},
		"ほかの束の名前":     {Text: "x", OnlyOwner: "y", Batch: "next-release2"},
	} {
		if err := w.Validate(); err != nil {
			t.Errorf("%s が断られた: %v", name, err)
		}
	}
	for name, c := range map[string]struct {
		w    Work
		want string
	}{
		"日付の無い置いておく":   {Work{Text: "x", OnlyOwner: "y", Mark: ledger.Mark{Later: "z"}}, "呼び戻す日（YYYY-MM-DD）が要る"},
		"日付の形が違う":      {Work{Text: "x", OnlyOwner: "y", Mark: ledger.Mark{Later: "z", Until: "2026-12-1"}}, "YYYY-MM-DD にする"},
		"日付だけ":         {Work{Text: "x", OnlyOwner: "y", Mark: ledger.Mark{Until: "2026-12-20"}}, "置いておくときだけ"},
		"束の行に印":        {Work{Text: "x", OnlyOwner: "y", Batch: "rebuild", Mark: ledger.Mark{Later: "z"}}, "束の行に置いておく印は付けない"},
		"束の名前が大文字":     {Work{Text: "x", OnlyOwner: "y", Batch: "Rebuild"}, "束の名前は英小文字"},
		"束でない見る":       {Work{Text: "x", OnlyOwner: "y", See: true}, "束の行にだけ"},
		"理由が無い":        {Work{Text: "x"}, "オーナーにしかできない理由"},
		"してほしいことが 2 行": {Work{Text: "x\ny", OnlyOwner: "y"}, "してほしいこと"},
		"- で始まる":       {Work{Text: "-x", OnlyOwner: "y"}, "- で始めない"},
		"束の行の理由に CR":   {Work{Text: "x", OnlyOwner: "y\rz", Batch: "rebuild"}, "CR を入れない"},
		"束の行の鍵に CR":    {Work{Text: "x", OnlyOwner: "y", Key: "k\r", Batch: "rebuild"}, "CR を入れない"},
		"手順が 2 行":      {Work{Text: "x", OnlyOwner: "y", Steps: "a\nb"}, "1 行にする"},
	} {
		if err := c.w.Validate(); err == nil || !strings.Contains(err.Error(), c.want) {
			t.Errorf("%s: %v（want %q）", name, err, c.want)
		}
	}
}
