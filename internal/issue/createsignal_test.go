package issue

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"andon/internal/signal"
)

const (
	ciKey    = "github.com/example/sample-site/tests.yml@main"
	ciURL    = "https://github.com/example/sample-site/actions/runs/123"
	bugKey   = "github.com/example/sample-site#12"
	otherKey = "github.com/example/sample-site/lint.yml@main"
	goneKey  = "github.com/example/sample-site/e2e.yml@main"
	bugURL   = "https://github.com/example/sample-site/issues/12"
	prURL    = "https://github.com/example/sample-site/pull/7"
	repro    = "再現: bash tests/x.sh が落ちる。andon issue record <id> --expect fail -- bash tests/x.sh\n"
	sigBody  = "# 信号の課題\n解決すべき問題: main の CI が赤い。\n"
)

// writeSignals は sample-site の信号の記録（main の CI の now と、issue の later）を置く。
func writeSignals(t *testing.T) {
	t.Helper()
	rec := func(source, key, url, weight string, active ...bool) map[string]any {
		return map[string]any{"source": source, "project": "sample-site", "key": key, "url": url, "title": "t", "weight": weight,
			"fingerprint": signal.Fingerprint(source, key), "first_seen": "2026-12-01T00:00:00Z", "last_seen": "2026-12-01T00:00:00Z",
			"count": 1, "active": len(active) == 0, "episodes": 1, "delivered_episode": 0}
	}
	path := signal.Path("sample-site")
	os.MkdirAll(filepath.Dir(path), 0o755)
	body := js(map[string]any{"signals": []any{rec("github-ci", ciKey, ciURL, "now"), rec("github-issues", bugKey, bugURL, "later"),
		rec("github-ci", otherKey, "https://github.com/example/sample-site/actions/runs/124", "now"), rec("github-ci", goneKey, "https://github.com/example/sample-site/actions/runs/5", "now", false)}})
	if err := os.WriteFile(path, []byte(body), 0o644); err != nil {
		t.Fatal(err)
	}
}

func (f *startFixture) createBrief(brief string, args ...string) (int, string, string) {
	f.t.Helper()
	os.Remove(f.log)
	var out, errb bytes.Buffer
	rc := Create(append(args, "--brief", "-"), strings.NewReader(brief), &out, &errb)
	return rc, out.String(), errb.String()
}

// 信号から切る課題: --signal の key を記録で引き、links に url と key と --link を書く。依頼書に「再現:」の行を求める。
func TestCreateSignalWritesLinks(t *testing.T) {
	f := newCreate(t)
	writeSignals(t)
	rc, out, errs := f.createBrief(sigBody+ciURL+"\n"+repro, "Fix CI", "--profile", "claude", "review=off", "--signal", ciKey, "--link", prURL)
	if rc != 0 || errs != "" {
		t.Fatalf("rc=%d out=%q err=%q", rc, out, errs)
	}
	if want := "kanban set S-0008 review=off links=" + ciURL + "," + ciKey + "," + prURL + "\n"; !strings.Contains(f.logged(), want) {
		t.Fatalf("links を書かない: %s", f.logged())
	}
	// 予約キーが無くても links は書く
	if rc, _, errs := f.createBrief(sigBody+repro, "Fix CI", "--profile", "claude", "--signal", ciKey); rc != 0 ||
		!strings.Contains(f.logged(), "kanban set S-0008 links="+ciURL+","+ciKey+"\n") {
		t.Fatalf("予約キーの無い --signal: rc=%d err=%q %s", rc, errs, f.logged())
	}
	// later の信号も --signal で名指せる
	if rc, _, errs := f.createBrief(sigBody+repro, "Fix bug", "--profile", "claude", "--signal", bugKey); rc != 0 ||
		!strings.Contains(f.logged(), "links="+bugURL+","+bugKey+"\n") {
		t.Fatalf("later の --signal: rc=%d err=%q %s", rc, errs, f.logged())
	}
}

// 断る形: 何も足さない（kanban add を打たない）。
func TestCreateSignalRefuses(t *testing.T) {
	f := newCreate(t)
	writeSignals(t)
	for _, c := range []struct {
		name, brief string
		args        []string
		rc          int
		want        string
	}{
		{"key なしで依頼書が run の url を指す", sigBody + "失敗の run: " + ciURL + "\n", nil, exitFail, "依頼書が信号 " + ciKey + " を指している。信号から切る課題は --signal <key> を渡す"},
		{"key なしで依頼書が key を指す", sigBody + "信号の key は " + ciKey + "。\n", nil, exitFail, "依頼書が信号 " + ciKey + " を指している"},
		{"key なしで url のあとに句点", sigBody + ciURL + ".\n", nil, exitFail, "依頼書が信号 " + ciKey},
		{"key なしで job の url", sigBody + ciURL + "/job/9\n", nil, exitFail, "依頼書が信号 " + ciKey},
		{"key なしで url にクエリ", sigBody + ciURL + "?pr=1#step\n", nil, exitFail, "依頼書が信号 " + ciKey},
		{"key なしで key= の形", sigBody + "key=" + ciKey + ":\n", nil, exitFail, "依頼書が信号 " + ciKey},
		{"key なしで依頼書が括弧の中の url を指す", sigBody + "run（" + ciURL + "）\n", nil, exitFail, "依頼書が信号 " + ciKey + " を指している"},
		{"記録に無い key", sigBody + repro, []string{"--signal", "github.com/example/sample-site/other.yml@main"}, exitFail, "は信号の記録（"},
		{"再現の行が無い", sigBody, []string{"--signal", ciKey}, exitFail, "の課題の依頼書に「再現:」の行が無い"},
		{"再現の行が空", sigBody + "再現:\n", []string{"--signal", ciKey}, exitFail, "の課題の依頼書に「再現:」の行が無い"},
		{"再現の行が「なし」", sigBody + "再現: なし\n", []string{"--signal", ciKey}, exitFail, "の課題の依頼書に「再現:」の行が無い"},
		{"再現の行が全角の空白だけ", sigBody + "再現：\u3000\n", []string{"--signal", ciKey}, exitFail, "の課題の依頼書に「再現:」の行が無い"},
		{"再現の行が雛形のまま", sigBody + "再現: <失敗を再現する command>。直す前の木で andon issue record <id> --expect fail -- <command> を撮る\n", []string{"--signal", ciKey}, exitFail, "の課題の依頼書に「再現:」の行が無い"},
		{"--signal のほかの信号も指す", sigBody + repro + otherKey + "\n", []string{"--signal", ciKey}, exitFail, "依頼書が --signal " + ciKey + " のほかに信号 " + otherKey + " も指している"},
		{"key なしで古い run の url", sigBody + "https://github.com/example/sample-site/actions/runs/99\n", nil, exitFail, "依頼書が信号 " + ciKey + "・" + otherKey + " を指している"},
		{"--link だけ", sigBody, []string{"--link", prURL}, exitUsage, "--link は --signal と一緒に渡す"},
		{"--link が URL でない", sigBody, []string{"--signal", ciKey, "--link", "pr-7"}, exitUsage, "--link は空白とコンマを含まない https:// の URL にする"},
		{"--signal にコンマ", sigBody, []string{"--signal", "a,b"}, exitUsage, "--signal は空白とコンマを含まない信号の key にする"},
	} {
		rc, _, errs := f.createBrief(c.brief, append([]string{"Fix CI", "--profile", "claude", "review=off"}, c.args...)...)
		if rc != c.rc || !strings.Contains(errs, c.want) || strings.Contains(f.logged(), "kanban add") {
			t.Errorf("%s: rc=%d err=%q %s", c.name, rc, errs, f.logged())
		}
	}
	// --dry-run も同じに断る
	if rc, _, errs := f.createBrief(sigBody+ciURL+"\n", "Fix CI", "--profile", "claude", "--dry-run"); rc != exitFail || !strings.Contains(errs, "依頼書が信号 ") {
		t.Errorf("--dry-run: rc=%d err=%q", rc, errs)
	}
	// 依頼書が無い --signal
	os.Remove(f.log)
	var out, errb bytes.Buffer
	if rc := Create([]string{"Fix CI", "--profile", "claude", "--signal", ciKey}, strings.NewReader(""), &out, &errb); rc != exitFail ||
		!strings.Contains(errb.String(), "--signal の課題は依頼書（--brief）が要る") || f.logged() != "" {
		t.Errorf("依頼書の無い --signal: rc=%d err=%q %s", rc, errb.String(), f.logged())
	}
}

// 信号でない課題の切り方は変えない: 信号を指さない依頼書・later の信号だけを指す依頼書・長い URL の頭が当たるだけの依頼書・
// 記録が無いか壊れている（理由を1行出して続ける）ときは、今までどおり足し、links を書かない。
func TestCreateNonSignalUnchanged(t *testing.T) {
	f := newCreate(t)
	plain := func(name, brief, wantErr string) {
		t.Helper()
		rc, _, errs := f.createBrief(brief, "Add the button", "--profile", "claude", "review=off")
		if rc != 0 || !strings.Contains(errs, wantErr) || (wantErr == "" && errs != "") ||
			!strings.Contains(f.logged(), "kanban set S-0008 review=off\n") || strings.Contains(f.logged(), "links=") {
			t.Errorf("%s: rc=%d err=%q %s", name, rc, errs, f.logged())
		}
	}
	plain("記録が無い", sigBody+ciURL+"\n", "")
	os.MkdirAll(filepath.Dir(signal.Path("sample-site")), 0o755)
	os.WriteFile(signal.Path("sample-site"), []byte("{"), 0o644)
	plain("記録が壊れている", "# x\n", "andon issue create: 依頼書が信号を指すかを確かめられない（続ける）: ")
	writeSignals(t)
	plain("信号を指さない", "# x\n解決すべき問題: ボタンを足す。\n", "")
	plain("later の信号だけ", "# x\n"+bugURL+" の件\n", "")
	plain("長い key の頭と別の repo の run", "# x\n"+ciKey+"x と https://github.com/example/other/actions/runs/123 と "+bugURL+"3\n", "")
	plain("active でない now の信号", "# x\n"+goneKey+" の揺れを調べる\n", "")
	// 依頼書の無い課題も今までどおり
	if rc, _, errs := f.create("Add the button", "--profile", "claude", "review=off"); rc != 0 || errs != "" {
		t.Errorf("依頼書の無い課題: rc=%d err=%q", rc, errs)
	}
}

// 同じ key を links に持つ done でない課題があれば断る。done の課題なら足す。
func TestCreateSignalRefusesDuplicate(t *testing.T) {
	f := newCreate(t)
	writeSignals(t)
	list := func(status string) {
		os.WriteFile(filepath.Join(f.root, "list.json"), []byte(js([]any{map[string]any{"id": "S-0003", "title": "前の直し", "status": status, "links": []any{ciURL, ciKey}}})), 0o644)
	}
	list("doing")
	rc, _, errs := f.createBrief(sigBody+repro, "Fix CI", "--profile", "claude", "--signal", ciKey)
	if rc != exitFail || !strings.Contains(errs, "--signal "+ciKey+" は S-0003（前の直し）の links にもう在る") || strings.Contains(f.logged(), "kanban add") {
		t.Fatalf("2件目を断らない: rc=%d err=%q %s", rc, errs, f.logged())
	}
	list("done")
	if rc, _, errs := f.createBrief(sigBody+repro, "Fix CI", "--profile", "claude", "--signal", ciKey); rc != 0 || !strings.Contains(f.logged(), "kanban add") {
		t.Fatalf("done の課題で断った: rc=%d err=%q", rc, errs)
	}
}

// --brief <ファイル> でも、確かめた中身を stdin で kanban add に渡す（確かめたあとにファイルが書き換わっても、確かめた中身を足す）。
func TestCreateBriefFilePassedAsChecked(t *testing.T) {
	f := newCreate(t)
	path := filepath.Join(t.TempDir(), "brief.md")
	os.WriteFile(path, []byte("# x\n"), 0o644)
	var out, errb bytes.Buffer
	os.Remove(f.log)
	if rc := Create([]string{"Add the button", "--profile", "claude", "--brief", path}, strings.NewReader(""), &out, &errb); rc != 0 ||
		!strings.Contains(f.logged(), "kanban add --profile claude --brief - -- Add the button\n") {
		t.Fatalf("rc=%d err=%q %s", rc, errb.String(), f.logged())
	}
}
