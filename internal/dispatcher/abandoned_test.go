package dispatcher

import (
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"andon/internal/contract"
	"andon/internal/ledger"
)

func TestWaitedGone(t *testing.T) {
	p := routeProject(t)
	bin := t.TempDir()
	calls := filepath.Join(bin, "calls")
	gh := "#!/bin/sh\necho \"$3\" >> " + calls + "\ncase \"$3\" in\n" +
		"1) echo '{\"state\":\"MERGED\",\"mergeCommit\":{\"oid\":\"x\"},\"mergedAt\":\"2026-11-20T00:00:00Z\"}' ;;\n" +
		"2) echo '{\"state\":\"CLOSED\",\"mergeCommit\":null,\"mergedAt\":null}' ;;\n" +
		"3) echo '{\"state\":\"OPEN\",\"mergeCommit\":null,\"mergedAt\":null}' ;;\n" +
		"*) echo 'HTTP 502' >&2; exit 1 ;;\nesac\n"
	if err := os.WriteFile(filepath.Join(bin, "gh"), []byte(gh), 0o755); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", bin+string(os.PathListSeparator)+os.Getenv("PATH"))

	repo := "github.com/example/app"
	write := func(id, file, body string) {
		dir := p.l.Library(id)
		if err := os.MkdirAll(filepath.Dir(filepath.Join(dir, file)), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(dir, file), []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	report := func(id string, pr int) {
		write(id, "report.json", `{"commit":"9c4e1b0d7a3f5e2c8b6d4a1f0e9c7b5a3d2e1f08","pr":"https://github.com/example/app/pull/`+string(rune('0'+pr))+`"}`)
	}
	done := func(id string, kv ...string) {
		t2 := ledger.Issue{"id": id, "status": "done", "profile": "claude", "repo": repo}
		for i := 0; i+1 < len(kv); i += 2 {
			t2[kv[i]] = kv[i+1]
		}
		p.tasks = append(p.tasks, t2)
	}
	done("E-0001")
	write("E-0001", "outcome.json", `{"result":"merged"}`)
	done("E-0002")
	report("E-0002", 4)
	write("E-0002", "gate/9c4e1b0d7a3f5e2c8b6d4a1f0e9c7b5a3d2e1f08.json", `{"head":"9c4e1b0d7a3f5e2c8b6d4a1f0e9c7b5a3d2e1f08","at":"2026-11-20T00:00:00Z","tier":"B","decision":"approve","reasons":[],"merged":true}`)
	done("E-0003")
	report("E-0003", 1)
	done("E-0011")
	write("E-0011", "outcome.json", `{"result":"closed"}`)
	done("E-0012")
	done("E-0013")
	report("E-0013", 2)
	done("E-0014")
	report("E-0014", 3)
	done("E-0021")
	report("E-0021", 4)
	p.tasks = append(p.tasks,
		ledger.Issue{"id": "E-0031", "status": "done", "profile": "claude"},
		ledger.Issue{"id": "E-0032", "status": "done", "profile": "claude", "repo": repo, "deliverable": "candidates"},
		ledger.Issue{"id": "E-0033", "status": "done", "who": "person", "repo": repo},
	)
	// 報告の課題（deliverable: report。ADR-0066 決めたこと 6・10）: どれも done・結果の記録が none。E-0041 は Chief of Staff が書いた
	// report で pr 無し、E-0042 は Chief of Staff が書いたあと起き直して端末が替わった、E-0043 は閉じた PR を持つ、
	// E-0044 は担当の端末が書いた report、E-0045 は印の無い同じ記録の課題
	for _, id := range []string{"E-0041", "E-0042", "E-0043", "E-0044", "E-0045"} {
		if id == "E-0045" {
			done(id)
		} else {
			done(id, "deliverable", "report")
		}
		write(id, "outcome.json", `{"result":"none"}`)
	}
	report("E-0043", 2)
	cosRow := func(v string) ledger.Row { return ledger.Row{By: "andon", Config: map[string]any{"chief_of_staff": v}} }
	setRow := func(by, id string) ledger.Row {
		return ledger.Row{By: "terminal:" + by, ID: id, Change: map[string]any{"deliverable": "report"}}
	}
	p.rows = []ledger.Row{cosRow("t4"), setRow("t4", "E-0042"), cosRow("t5"),
		setRow("t5", "E-0041"), setRow("t5", "E-0043"), setRow("t9", "E-0044")}

	after := func(ids ...string) ledger.Issue {
		a := make([]any, len(ids))
		for i, s := range ids {
			a[i] = s
		}
		return ledger.Issue{"id": "E-0100", "status": "todo", "after": a}
	}
	cases := []struct {
		name         string
		after        []string
		gone, unsure []string
	}{
		{"マージで片付いた待つ相手は返さない", []string{"E-0001", "E-0002", "E-0003"}, nil, nil},
		{"やめになった待つ相手を返す", []string{"E-0001", "E-0011", "E-0012", "E-0013", "E-0014"}, []string{"E-0011", "E-0012", "E-0013", "E-0014"}, nil},
		{"確かめられない待つ相手は unsure", []string{"E-0021", "E-0013"}, []string{"E-0013"}, []string{"E-0021"}},
		{"PR を成果にしない待つ相手は見ない", []string{"E-0031", "E-0032", "E-0033"}, nil, nil},
		{"報告の課題は見分けない（起き直しのあとも、閉じた PR を持っても）", []string{"E-0041", "E-0042", "E-0043"}, nil, nil},
		{"担当の端末が書いた report と印の無い課題は、今までどおりやめ", []string{"E-0044", "E-0045"}, []string{"E-0044", "E-0045"}, nil},
		{"待つ相手が無い", nil, nil, nil},
	}
	for _, c := range cases {
		gone, unsure := p.waitedGone(after(c.after...))
		if !slices.Equal(gone, c.gone) || !slices.Equal(unsure, c.unsure) {
			t.Errorf("%s: gone %v unsure %v, want %v %v", c.name, gone, unsure, c.gone, c.unsure)
		}
	}
	// kanban の履歴を読み切れなかった巡では、値が report の課題を照合できない。やめと言い切らず、確かめられない（unchecked）に入れる。
	// 印の無い課題は今までどおり見分ける
	p.rowsErr = errors.New("bufio.Scanner: token too long")
	if gone, unsure := p.waitedGone(after("E-0041", "E-0044", "E-0045")); len(gone) != 1 || gone[0] != "E-0045" || !slices.Equal(unsure, []string{"E-0041", "E-0044"}) {
		t.Errorf("履歴を読み切れない巡: gone %v unsure %v", gone, unsure)
	}
	p.rowsErr = nil
	b, _ := os.ReadFile(calls)
	if got := strings.Fields(string(b)); !slices.Equal(got, []string{"1", "2", "3", "4", "2"}) {
		t.Fatalf("gh を打った PR が違う: %q", got)
	}

	os.Remove(calls)
	p.st.GHReset = "2999-01-01T00:00:00Z"
	if gone, unsure := p.waitedGone(after("E-0013", "E-0012")); !slices.Equal(gone, []string{"E-0012"}) || !slices.Equal(unsure, []string{"E-0013"}) {
		t.Fatalf("gh の上限の間: gone %v unsure %v", gone, unsure)
	}
	if _, err := os.Stat(calls); err == nil {
		t.Fatal("gh の上限の間に gh を打った")
	}
}

// kanban の履歴に JSON として壊れた行があれば、その巡は読み切れなかったと数える。壊れた行が Chief of Staff の交代
// （t5 → t9）で、交代のあとに前の端末 t5 が report を書いた課題は、照合できないので「確かめられない」に入れる（やめの見分けを
// 止めない・報告の課題とも信じない）。壊れた行の無い履歴は読み切れたと数える
func TestLoadLogBadRow(t *testing.T) {
	p := routeProject(t)
	os.WriteFile(filepath.Join(p.l.Dir, "config.yaml"), []byte("version: 3\nchief_of_staff: t9\n"), 0o644)
	p.tasks = append(p.tasks, ledger.Issue{"id": "E-0051", "status": "done", "profile": "claude", "repo": "github.com/example/app", "deliverable": "report"})
	os.MkdirAll(p.l.Library("E-0051"), 0o755)
	os.WriteFile(filepath.Join(p.l.Library("E-0051"), "outcome.json"), []byte(`{"result":"none"}`), 0o644)
	logf := filepath.Join(p.l.Dir, "log.jsonl")
	good := `{"by":"andon","config":{"chief_of_staff":"t5"}}` + "\n"
	set := `{"by":"terminal:t5","id":"E-0051","change":{"deliverable":"report"}}` + "\n"
	os.WriteFile(logf, []byte(good+`{"by":"andon","config":{"chief_of_staff":"t9"`+"\n"+set), 0o644)
	p.loadLog()
	if p.rowsErr == nil || len(p.rows) != 2 {
		t.Fatalf("壊れた行のある履歴: rows %d err %v", len(p.rows), p.rowsErr)
	}
	a := ledger.Issue{"id": "E-0100", "status": "todo", "after": []any{"E-0051"}}
	if gone, unsure := p.waitedGone(a); gone != nil || !slices.Equal(unsure, []string{"E-0051"}) {
		t.Errorf("壊れた行のある履歴: gone %v unsure %v", gone, unsure)
	}
	os.WriteFile(logf, []byte(good+"\n"+set), 0o644)
	p.loadLog()
	if p.rowsErr != nil || len(p.rows) != 2 {
		t.Fatalf("空行だけの履歴: rows %d err %v", len(p.rows), p.rowsErr)
	}
	os.Remove(logf)
	if p.loadLog(); p.rowsErr != nil || p.rows != nil {
		t.Fatalf("履歴が無い kanban: rows %v err %v", p.rows, p.rowsErr)
	}
}

func TestReadyLine(t *testing.T) {
	cases := []struct {
		detail contract.Detail
		want   string
	}{
		{contract.ReadyDetail{Title: "続き"}, "E-0100 ready: 「続き」"},
		{contract.ReadyDetail{Title: "続き", Routine: "nightly"}, "E-0100 ready: 「続き」（ルーチン nightly）"},
		{contract.ReadyDetail{Title: "続き", Abandoned: []string{"E-0011"}}, "E-0100 ready: 「続き」。待つ相手 E-0011 がやめになった"},
		{contract.ReadyDetail{Title: "続き", Abandoned: []string{"E-0011", "E-0012"}, Unchecked: []string{"E-0021"}},
			"E-0100 ready: 「続き」。待つ相手 E-0011、E-0012 がやめになった。待つ相手 E-0021 がマージされたか確かめられない"},
		{contract.ReadyDetail{Title: "続き", Routine: "nightly", Abandoned: []string{"E-0011"}}, "E-0100 ready: 「続き」（ルーチン nightly）。待つ相手 E-0011 がやめになった"},
	}
	for _, c := range cases {
		if got := line(Notification{Issue: "E-0100", Kind: "ready", Detail: c.detail}); got != c.want {
			t.Errorf("got %q, want %q", got, c.want)
		}
	}
	n := Notification{Issue: "E-0100", Kind: "ready", Detail: contract.ReadyDetail{Title: "続き", Abandoned: []string{"E-0011"}}}
	b, _ := json.Marshal(n)
	var back Notification
	if err := json.Unmarshal(b, &back); err != nil {
		t.Fatal(err)
	}
	if line(back) != line(n) {
		t.Fatalf("読み直した通知の文が違う: %q / %q", line(back), line(n))
	}
}
