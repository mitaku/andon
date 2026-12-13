package dispatcher

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"

	"andon/internal/contract"
)

// 誰が決めたかの印（decidedBy）のある答えは印で見分け、印が machine なら手直しに数えない。印の無い答え（印を書く前の答え）と
// 3 つの値のどれでもない印の答えは、今までどおり答えの文の一致で見分ける（ADR-0049 決めたこと 4・5・6）。
func TestCorrectionsDecidedBy(t *testing.T) {
	const settled = "オーナーがマージした（https://github.com/example/sample-site/pull/438）"
	gateQ := func() *contract.Question {
		return q("line", "gate", "オーナーが PR を読んでマージする", "直させる")
	}
	usersQ := func() *contract.Question { return q("users", "issue", "CSV だけ", "CSV と Excel") }
	cases := []struct {
		name string
		qa   QA
		want string
	}{
		// 印が machine: 文の一致に無い答えでも数えない（gate の問いも、gate の外の問いも）
		{"gate・machine・文の一致に無い答え", QA{Answer: "gate を閉じた（新しい書き手）", DecidedBy: "machine", Q: gateQ()}, `[]`},
		{"gate・machine・前からの形の答え", QA{Answer: settled, DecidedBy: "machine", Q: gateQ()}, `[]`},
		{"gate の外・machine・推奨と違う答え", QA{Answer: "CSV と Excel", DecidedBy: "machine", Q: usersQ()}, `[]`},
		// 印が無い: 今までどおり
		{"gate・印なし・前からの形の答え", QA{Answer: settled, Q: gateQ()}, `[]`},
		{"gate・印なし・オーナーの答え", QA{Answer: "直させる", Q: gateQ()},
			`[{"kind":"override","question":1,"recommended":"オーナーが PR を読んでマージする","answer":"直させる"}]`},
		{"gate の外・印なし・推奨と違う答え", QA{Answer: "CSV と Excel", Q: usersQ()},
			`[{"kind":"answer","question":1,"decision_kind":"users","recommended":"CSV だけ","picked":"CSV と Excel"}]`},
		// 印が owner・chief-of-staff: 印で決め、文が前からの形でも数える
		{"gate・owner・前からの形の答え", QA{Answer: settled, DecidedBy: "owner", Q: gateQ()},
			`[{"kind":"override","question":1,"recommended":"オーナーが PR を読んでマージする","answer":"` + settled + `"}]`},
		{"gate・chief-of-staff・答え", QA{Answer: "直させる", DecidedBy: "chief-of-staff", Q: gateQ()},
			`[{"kind":"override","question":1,"recommended":"オーナーが PR を読んでマージする","answer":"直させる"}]`},
		{"gate の外・owner・推奨と違う答え", QA{Answer: "CSV と Excel", DecidedBy: "owner", Q: usersQ()},
			`[{"kind":"answer","question":1,"decision_kind":"users","recommended":"CSV だけ","picked":"CSV と Excel"}]`},
		// 3 つの値のどれでもない印・文字列でない印は、印が無いものとして読む
		{"gate・知らない印・前からの形の答え", QA{Answer: settled, DecidedBy: "Machine", Q: gateQ()}, `[]`},
		{"gate・知らない印・オーナーの答え", QA{Answer: "直させる", DecidedBy: "person", Q: gateQ()},
			`[{"kind":"override","question":1,"recommended":"オーナーが PR を読んでマージする","answer":"直させる"}]`},
		{"gate・文字列でない印・前からの形の答え", QA{Answer: settled, DecidedBy: []any{"machine"}, Q: gateQ()}, `[]`},
		{"gate の外・文字列でない印・推奨と違う答え", QA{Answer: "CSV と Excel", DecidedBy: []any{"machine"}, Q: usersQ()},
			`[{"kind":"answer","question":1,"decision_kind":"users","recommended":"CSV だけ","picked":"CSV と Excel"}]`},
	}
	for _, c := range cases {
		c.qa.N, c.qa.Status = 1, "received"
		if got := asJSON(t, Corrections([]QA{c.qa}, nil, "", nil, nil)); got != c.want {
			t.Errorf("%s:\n got %s\nwant %s", c.name, got, c.want)
		}
	}
}

// kanban show --json の問いの decidedBy を読み、印が machine の答えを corrections.json に書かない。
// 文字列でない印があっても課題を読み落とさない（印が無いものとして読む）。
func TestCorrectionsReadsDecidedBy(t *testing.T) {
	tools := newScripted(t, "kanban", "gh")
	var log strings.Builder
	p := gluedProject(t, &log)
	gateJSON := `{"kind":"line","question":"マージするか","options":[{"label":"オーナーが PR を読んでマージする","pick":true},{"label":"直させる"}],"from":"gate"}`
	for n := range 4 {
		writeLib(t, p, "D-0003", filepath.Join("questions", strconv.Itoa(n+1)+".json"), gateJSON)
	}
	tools.reply("kanban show D-0003 --json", `{"issue":{"id":"D-0003","status":"done","profile":"claude"},"questions":[`+
		`{"n":1,"status":"received","answer":"gate を閉じた（新しい書き手）","decidedBy":"machine"},`+
		`{"n":2,"status":"received","answer":"オーナーがマージした（https://github.com/example/app/pull/1）"},`+
		`{"n":3,"status":"received","answer":"直させる","decidedBy":"owner"},`+
		`{"n":4,"status":"received","answer":"オーナーがマージした（https://github.com/example/app/pull/1）","decidedBy":["machine"]}]}`)
	p.st.Corrections.Add("D-0003")
	p.corrections()
	b, err := os.ReadFile(filepath.Join(p.l.Library("D-0003"), "corrections.json"))
	if err != nil {
		t.Fatalf("corrections.json を書いていない: %v\n%s", err, log.String())
	}
	var v map[string]any
	if err := json.Unmarshal(b, &v); err != nil {
		t.Fatal(err)
	}
	want := `[{"answer":"直させる","kind":"override","question":3,"recommended":"オーナーが PR を読んでマージする"}]`
	if got := asJSON(t, v["corrections"]); got != want {
		t.Errorf("印で見分けていない:\n got %s\nwant %s", got, want)
	}
}
