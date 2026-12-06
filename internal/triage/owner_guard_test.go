package triage

import (
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"
)

// fakeGuardKanban は list・show・lint・add・set を受ける偽の kanban の CLI。list は FAKE_LIST、show は FAKE_SHOW、lint は FAKE_LINT の
// 中身を返し（本物と同じく problems が空でなければ終了コード 1）、add は T-0100 を返す。set は FAKE_SET_FAIL が空でなければ終了コード 3 で落ちる。打った command は FAKE_LOG に1行ずつ残す。
const fakeGuardKanban = `#!/usr/bin/env bash
log=$FAKE_LOG
echo "$*" >>"$log"
case $1 in
list) printf '%s\n' "$FAKE_LIST" ;;
show) printf '%s\n' "$FAKE_SHOW" ;;
lint) printf '%s\n' "$FAKE_LINT"; case $FAKE_LINT in *'"problems":[]'*) ;; *) exit 1 ;; esac ;;
add) cat >/dev/null; echo T-0100 ;;
set) [ -z "$FAKE_SET_FAIL" ] || exit 3 ;;
*) exit 9 ;;
esac
`

func guardLedger(t *testing.T) (*ledger, string) {
	t.Helper()
	dir := t.TempDir()
	cli := filepath.Join(dir, "kanban")
	if err := os.WriteFile(cli, []byte(fakeGuardKanban), 0o755); err != nil {
		t.Fatal(err)
	}
	logf := filepath.Join(dir, "log")
	if err := os.WriteFile(logf, nil, 0o644); err != nil {
		t.Fatal(err)
	}
	t.Setenv("FAKE_LOG", logf)
	t.Setenv("FAKE_LIST", "[]")
	t.Setenv("FAKE_SHOW", "{}")
	t.Setenv("FAKE_LINT", `{"ok":true,"problems":[]}`)
	t.Setenv("FAKE_SET_FAIL", "")
	root := filepath.Join(dir, "demo")
	return &ledger{cli: cli, root: root, slug: "demo", dir: filepath.Join(root, "kanban"), now: time.Now()}, logf
}

// 判断の person が足すオーナーの課題と同じタイトルの課題が、問いの置き場を読めない（kanban show --json の questions が null で
// questionsBroken に理由がある）なら、当てる前に断る。問いが無いと読むと、andon issue ask --new と同じ関数がその課題に問いを
// 置こうとして途中で止まり、トリアージの apply は打ち直せない。
func TestCheckOwnerTitlesRefusesBrokenQuestions(t *testing.T) {
	key := "demo:T-5:question:" + strings.Repeat("0", 40)
	decision := item{"key": key, "decision": "person", "kind": "promise", "question": "外へ公開するか", "options": []any{"公開する", "公開しない"}, "reason": "外との約束", "later": false}
	list := `[{"id":"T-0200","title":"外へ公開するか（オーナーの判断待ち）","status":"todo"}]`
	bare := `{"issue":{"id":"T-0200"},"questions":[]}`
	for _, c := range []struct {
		name, list, show, lint, want string
	}{
		{"問いを読めない", list, `{"issue":{"id":"T-0200"},"questions":null,"questionsBroken":"questions.yaml: yaml: did not find expected key"}`, "",
			"同じ問いのオーナーの課題 T-0200 の問いを読めない（questions.yaml: yaml: did not find expected key。"},
		{"問いを持つ", list, `{"issue":{"id":"T-0200"},"questions":[{"n":1,"status":"open"}]}`, "",
			"同じ問いのオーナーの課題 T-0200 がもう問いを持っている"},
		{"問いを持たない", list, bare, "", ""},
		// n の無い要素は kanban show が questions に入れて返すが、kanban ask はその要素で断るので、lint で見る。mapping でない要素は
		// 今の kanban show が questionsBroken に出すが、前のバージョンの kanban show は飛ばして questions を空で返したので、lint でも見る
		{"kanban ask が断る要素がある", list, bare, `{"ok":false,"problems":["T-0200: questions.yaml entry 1 is not a mapping"]}`,
			"同じ問いのオーナーの課題 T-0200 の問いの要素を kanban ask が断る（T-0200: questions.yaml entry 1 is not a mapping。"},
		{"n の無い要素がある", list, bare, `{"ok":false,"problems":["T-0200: questions.yaml entry 2: n is not a whole number of 1 or more"]}`,
			"同じ問いのオーナーの課題 T-0200 の問いの要素を kanban ask が断る（T-0200: questions.yaml entry 2: n is not a whole number of 1 or more。"},
		{"lint の問題がほかの課題と問いでないものだけ", list, bare,
			`{"ok":false,"problems":["T-0201: questions.yaml entry 1 is not a mapping","T-0200: no title","T-0200#1: no text","T-02000: questions.yaml entry 1 is not a mapping"]}`, ""},
		{"lint の出力を読めない", list, bare, "kanban: config.yaml is not a mapping", "kanban を読めない（kanban lint --json）"},
		{"問いを読めない課題が片付いている", `[{"id":"T-0200","title":"外へ公開するか（オーナーの判断待ち）","status":"done"}]`,
			`{"issue":{"id":"T-0200"},"questions":null,"questionsBroken":"questions.yaml: yaml: did not find expected key"}`, "", ""},
		{"問いを読めない課題のタイトルが違う", `[{"id":"T-0200","title":"外へ公開しないか（オーナーの判断待ち）","status":"todo"}]`,
			`{"issue":{"id":"T-0200"},"questions":null,"questionsBroken":"questions.yaml: yaml: did not find expected key"}`, "", ""},
	} {
		t.Run(c.name, func(t *testing.T) {
			l, logf := guardLedger(t)
			t.Setenv("FAKE_LIST", c.list)
			t.Setenv("FAKE_SHOW", c.show)
			if c.lint != "" {
				t.Setenv("FAKE_LINT", c.lint)
			}
			err := l.checkOwnerTitles([]item{decision})
			switch {
			case c.want == "" && err != nil:
				t.Fatalf("通るはずの形が断られた: %v", err)
			case c.want != "" && (err == nil || !strings.Contains(err.Error(), c.want)):
				t.Fatalf("断る理由が違う: %v\nwant %q", err, c.want)
			case c.want != "" && !strings.HasPrefix(c.want, "kanban を読めない") && !strings.HasSuffix(err.Error(), ": "+key):
				t.Fatalf("断る理由に出どころの key が無い: %v", err)
			}
			// 読むだけで、書く command（add・set・ask）は打たない
			for _, line := range readLog(t, logf) {
				if f := strings.Fields(line); f[0] != "list" && f[0] != "show" && f[0] != "lint" {
					t.Errorf("確かめる所で書く command を打った: %s", line)
				}
			}
		})
	}
}

// 手作業の person で、kanban add のあと kanban set（who=person と印）が落ちたら、足した課題の id と、印を書き直す
// kanban set の command を、そのまま貼って打てる形で案内に出す（トリアージの apply は打ち直せない）。
func TestAddHandWorkGuidesRetypingSetWhenSetFails(t *testing.T) {
	key := "demo:T-5:question:" + strings.Repeat("0", 40)
	for _, c := range []struct {
		name string
		it   item
		want string
		args []string
	}{
		{
			name: "印 only_owner",
			it:   item{"key": key, "decision": "person", "only_owner": "実機はオーナーの手元にだけある", "question": "実機で表示を確かめる", "reason": "目視が完了条件", "later": false},
			want: "kanban set T-0100 who=person only_owner=実機はオーナーの手元にだけある を打ち直して",
			args: []string{"set", "T-0100", "who=person", "only_owner=実機はオーナーの手元にだけある"},
		},
		{
			name: "空白と引用符を含む印と later",
			it: item{"key": key, "decision": "person", "only_owner": "鍵は it's mine の手元", "question": "実機で表示を確かめる", "reason": "目視が完了条件",
				"later": "急がない $HOME", "later_until": "2026-12-01"},
			want: `kanban set T-0100 who=person 'only_owner=鍵は it'\''s mine の手元' 'later=急がない $HOME' later_until=2026-12-01 を打ち直して`,
			args: []string{"set", "T-0100", "who=person", "only_owner=鍵は it's mine の手元", "later=急がない $HOME", "later_until=2026-12-01"},
		},
		{
			// CR をそのまま出すと、貼ったとき端末が Enter に読んで途中で打ってしまう
			name: "制御文字を含む印",
			it: item{"key": key, "decision": "person", "only_owner": "鍵は\rオーナーの手元", "question": "実機で表示を確かめる", "reason": "目視が完了条件",
				"later": "急がない\x01 \\ 'x'"},
			want: `kanban set T-0100 who=person $'only_owner=鍵は\rオーナーの手元' $'later=急がない\x01 \\ \'x\'' を打ち直して`,
			args: []string{"set", "T-0100", "who=person", "only_owner=鍵は\rオーナーの手元", "later=急がない\x01 \\ 'x'"},
		},
	} {
		t.Run(c.name, func(t *testing.T) {
			l, _ := guardLedger(t)
			t.Setenv("FAKE_SET_FAIL", "1")
			id, _, err := l.applyGroup("T-0001", "2026-11-23", []item{c.it}, nil, nil)
			if err == nil || id != "" {
				t.Fatalf("applyGroup = %q, %v（set が落ちたのに通った）", id, err)
			}
			if !strings.Contains(err.Error(), c.want) || !strings.Contains(err.Error(), "課題 T-0100 は足した") {
				t.Fatalf("案内に kanban set の打ち直しが無い: %v\nwant %q", err, c.want)
			}
			if i := strings.Index(err.Error(), "を打ち直して"); strings.ContainsFunc(err.Error()[:i], func(r rune) bool { return r < 0x20 || r == 0x7f }) {
				t.Errorf("案内の command に制御文字がそのまま出た: %q", err)
			}
			// 案内の command をシェルに読ませると、apply が打った set と同じ引数になる
			cmd := c.want[len("kanban ") : len(c.want)-len(" を打ち直して")]
			got, err := exec.Command("bash", "-c", "printf '%s\\0' "+cmd).Output()
			if err != nil {
				t.Fatal(err)
			}
			if args := strings.Split(strings.TrimSuffix(string(got), "\x00"), "\x00"); !slices.Equal(args, c.args) {
				t.Errorf("案内の command をシェルで読んだ引数:\n%q\nwant\n%q", args, c.args)
			}
		})
	}
}
