package issue

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"

	"andon/internal/contract"
	"andon/internal/dispatcher"
	"andon/internal/flock"
	"andon/internal/ledger"
	"andon/internal/ledger/ledgertest"
)

// gateflow は、gate とマージの場面（tests/andon-dispatcher.sh から移した節。ADR-0034 決めたこと 12（言及））を Go で回す土台。
// 本物の kanban の CLI・git・gate（package/gate.json）と、偽の gh・hc で、dispatcher が巡ごとに打つ andon issue merge と
// andon issue settle をこの process の中で打つ。dispatcher の役（通知を積む・待つ）は打たず、merge が返す通知の行き先は
// dispatcher.RouteOf で見る。
//
// 置き場（シェルの検査と同じ形）: 案件 repo example/app の origin（PR の head と main を持つ）と、ghq の clone（担当の worktree の元）。
// セルの repo（オーナーが条件表 gate.local.json と委譲を commit した）の下の projects/demo の kanban。Chief of Staff は t5、担当は t7、
// dispatcher は dispatcher。偽の gh は PR 7 の事実を f.gh の下のファイルに持つ（台本の説明は flowGH の頭）。
type gateflow struct {
	t      *testing.T
	l      *ledger.Ledger
	root   string // kanban の置き場（セルの repo の projects/demo）
	plant  string // セルの repo
	origin string // 案件 repo の origin
	app    string // ghq の clone
	ws     string // ANDON_WORKSPACE（担当の worktree の置き場の上）
	gh     string // 偽の gh の答えと記録
	hc     string // 偽の hc の答えと記録
	head   string // 最後に work が push した commit
}

func newGateflow(t *testing.T) *gateflow {
	t.Helper()
	for _, c := range []string{"git", "jq", "bash"} {
		if _, err := exec.LookPath(c); err != nil {
			t.Skipf("%s が無い", c)
		}
	}
	pkg, err := filepath.Abs(filepath.Join("..", "..", "package"))
	if err != nil {
		t.Fatal(err)
	}
	tmp := t.TempDir()
	// dispatcher が切り離して起動した andon issue publish は、検査の終わりより後まで一時フォルダに書くことがある。片付けの前に、
	// セルで 1 つの lock（子が持つ）が外れるのを待つ（t.Cleanup は後に足したものから回るので、TempDir の片付けより先に回る）
	t.Cleanup(func() {
		slot := filepath.Join(tmp, "state", "andon", "dispatcher", ".publish.lock")
		if _, err := os.Stat(slot); err != nil {
			return
		}
		for end := time.Now().Add(60 * time.Second); time.Now().Before(end); time.Sleep(100 * time.Millisecond) {
			if release, err := flock.TryLock(slot); err == nil {
				release()
				return
			}
		}
		t.Errorf("andon issue publish が 60 秒で終わらない")
	})
	f := &gateflow{t: t, plant: filepath.Join(tmp, "plant"), origin: filepath.Join(tmp, "origin"), gh: filepath.Join(tmp, "gh"), hc: filepath.Join(tmp, "hc")}
	f.ws = f.plant
	f.app = filepath.Join(tmp, "ghq", "github.com", "example", "app")
	f.root = filepath.Join(f.plant, "projects", "demo")
	bin := filepath.Join(tmp, "bin")
	for _, d := range []string{bin, f.gh, f.hc, filepath.Join(tmp, "home"), f.root} {
		if err := os.MkdirAll(d, 0o755); err != nil {
			t.Fatal(err)
		}
	}
	kanban := ledgertest.Kanban(t)
	t.Setenv("PATH", bin+string(os.PathListSeparator)+kanban+string(os.PathListSeparator)+os.Getenv("PATH"))
	t.Setenv("HOME", filepath.Join(tmp, "home"))
	t.Setenv("XDG_CONFIG_HOME", filepath.Join(tmp, "config"))
	t.Setenv("XDG_STATE_HOME", filepath.Join(tmp, "state"))
	t.Setenv("GIT_CONFIG_GLOBAL", filepath.Join(tmp, "gitconfig"))
	t.Setenv("GIT_CONFIG_NOSYSTEM", "1")
	t.Setenv("GIT_COMMITTER_NAME", "c")
	t.Setenv("GIT_COMMITTER_EMAIL", "c@example.com")
	t.Setenv("GIT_AUTHOR_NAME", "a")
	t.Setenv("GIT_AUTHOR_EMAIL", "agent@example.com")
	t.Setenv("ANDON_HOME", pkg)
	t.Setenv("ANDON_WORKSPACE", f.ws)
	t.Setenv("GHQ_ROOT", filepath.Join(tmp, "ghq"))
	t.Setenv("CLAUDE_CONFIG_DIR", "")
	t.Setenv("CODEX_HOME", "")
	t.Setenv("HC_TERMINAL_ID", "")
	t.Setenv("KANBAN_ROOT", "")
	t.Setenv("DECK_NOW", "")
	// 裏で自動の保守（git gc --auto の worktree prune）を走らせない（作りかけの worktree を消さない。tests/lib/isolate.sh と同じ）
	f.git("", "config", "--global", "gc.auto", "0")
	f.git("", "config", "--global", "maintenance.auto", "false")
	f.git("", "init", "-q", "-b", "main", f.origin)
	// main は初めから docs/a.md を持つ（条件表の検査 test -f docs/a.md。シェルの検査では節 1 のマージが入れていた）
	f.write(filepath.Join(f.origin, "docs", "a.md"), "a\n")
	f.git(f.origin, "add", "-A")
	f.git(f.origin, "commit", "-q", "-m", "base")
	f.git(f.origin, "config", "receive.denyCurrentBranch", "ignore")
	f.git("", "clone", "-q", f.origin, f.app)
	f.git("", "config", "--global", "url.file://"+f.origin+".insteadOf", "https://github.com/example/app")
	for name, body := range map[string]string{
		"gh": "#!/bin/sh\nD=" + f.gh + "\nO=" + f.origin + "\n" + flowGH,
		"hc": "#!/bin/bash\nH=" + f.hc + "\n" + flowHC,
	} {
		if err := os.WriteFile(filepath.Join(bin, name), []byte(body), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	f.checks("COMPLETED", "SUCCESS")
	f.write(filepath.Join(f.hc, "live"), "t5 chief-of-staff\n")
	// セルの repo（オーナーのもの）: 条件表（squash・検査）と委譲（merge B）を owner が commit する
	f.git("", "init", "-q", f.plant)
	f.write(filepath.Join(f.plant, "andon.toml"), "owner = \"owner@example.com\"\n")
	f.write(filepath.Join(f.plant, "gate.local.json"), `{"repos": {"github.com/example/app": {"merge": "squash", "check": ["test -f docs/a.md"]}}}`+"\n")
	f.write(filepath.Join(f.root, "project.json"), `{"version": 1, "project": {"title": "Demo", "prefix": "D"}, "repos": ["github.com/example/app"], "delegation": {"version": 1, "project": "demo", "preset": "work"}}`+"\n")
	f.owner(f.plant, "add", "-A")
	f.owner(f.plant, "commit", "-qm", "plant")
	f.kanban("", "", "init", "--prefix", "D", "--repo", "github.com/example/app")
	t.Setenv("KANBAN_ROOT", f.root)
	f.l = ledger.At(f.root)
	f.kanban("t5", "", "config", "set", "chief_of_staff=t5")
	return f
}

func (f *gateflow) write(path, body string) {
	f.t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		f.t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(body), 0o644); err != nil {
		f.t.Fatal(err)
	}
}

func (f *gateflow) read(path string) string {
	b, err := os.ReadFile(path)
	if err != nil && !os.IsNotExist(err) {
		f.t.Fatal(err)
	}
	return string(b)
}

func (f *gateflow) exists(path string) bool {
	_, err := os.Lstat(path)
	return err == nil
}

// git は dir（空ならどこでも）で git を打つ。
func (f *gateflow) git(dir string, args ...string) string {
	f.t.Helper()
	if dir != "" {
		args = append([]string{"-C", dir}, args...)
	}
	out, err := exec.Command("git", args...).CombinedOutput()
	if err != nil {
		f.t.Fatalf("git %v: %v %s", args, err, out)
	}
	return strings.TrimSpace(string(out))
}

// owner は、オーナー（andon.toml の owner）として dir で git を打つ。
func (f *gateflow) owner(dir string, args ...string) {
	f.t.Helper()
	c := exec.Command("git", append([]string{"-C", dir}, args...)...)
	c.Env = append(os.Environ(), "GIT_AUTHOR_NAME=o", "GIT_AUTHOR_EMAIL=owner@example.com")
	if out, err := c.CombinedOutput(); err != nil {
		f.t.Fatalf("git %v: %v %s", args, err, out)
	}
}

// kanban は端末 term（空なら無し）として、dir（空なら kanban の置き場）で kanban の CLI を打つ。
func (f *gateflow) kanban(term, dir string, args ...string) string {
	f.t.Helper()
	out, err := f.kanbanErr(term, dir, args...)
	if err != nil {
		f.t.Fatalf("kanban %v: %v %s", args, err, out)
	}
	return out
}

func (f *gateflow) kanbanErr(term, dir string, args ...string) (string, error) {
	if dir == "" {
		dir = f.root
	}
	c := exec.Command("kanban", args...)
	c.Dir = dir
	c.Env = append(os.Environ(), "HC_TERMINAL_ID="+term)
	var errb bytes.Buffer
	c.Stderr = &errb
	out, err := c.Output()
	if err != nil {
		return strings.TrimSpace(string(out) + errb.String()), err
	}
	return strings.TrimSpace(string(out)), nil
}

// andon は端末 term として、dir（空なら kanban の置き場）で andon issue <args> をこの process の中で打ち、終了コードと出力を返す。
func (f *gateflow) andon(term, dir, stdin string, args ...string) (int, string, string) {
	f.t.Helper()
	if dir == "" {
		dir = f.root
	}
	f.t.Chdir(dir)
	f.t.Setenv("HC_TERMINAL_ID", term)
	var out, errb bytes.Buffer
	rc := Main(args, strings.NewReader(stdin), &out, &errb)
	f.t.Setenv("HC_TERMINAL_ID", "")
	return rc, out.String(), errb.String()
}

func (f *gateflow) worktree(id string) string {
	return filepath.Join(f.ws, ".worktrees", "app", "demo-"+id)
}

// newIssue は Chief of Staff（t5）が課題を切り（review: on・must_fix: major・merge）、担当 t7 が worktree で始めた形にする（andon issue start の代わり）。
func (f *gateflow) newIssue(title, merge string) string {
	f.t.Helper()
	id := f.kanban("t5", "", "add", title, "--profile", "claude", "--repo", "github.com/example/app")
	f.kanban("t5", "", "set", id, "review=on", "must_fix=major", "merge="+merge)
	f.git(f.app, "fetch", "-q", "origin")
	f.git(f.app, "worktree", "add", "-q", "-b", "demo/"+id, f.worktree(id), "origin/main")
	f.kanban("t5", "", "set", id, "branch=demo/"+id, "worktree="+f.worktree(id))
	f.kanban("t7", f.worktree(id), "start", id)
	f.appendTo(filepath.Join(f.hc, "live"), "t7 "+id+"\n")
	return id
}

func (f *gateflow) appendTo(path, s string) {
	f.t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		f.t.Fatal(err)
	}
	fh, err := os.OpenFile(path, os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0o644)
	if err != nil {
		f.t.Fatal(err)
	}
	defer fh.Close()
	if _, err := fh.WriteString(s); err != nil {
		f.t.Fatal(err)
	}
}

// work は担当が path を commit して push し、PR 7 の事実をその head にする。
func (f *gateflow) work(id, path string) {
	f.t.Helper()
	wt := f.worktree(id)
	f.appendTo(filepath.Join(wt, path), fmt.Sprintf("x%d\n", time.Now().UnixNano()))
	f.git(wt, "add", "-A")
	f.git(wt, "commit", "-qm", path)
	f.git(wt, "push", "-q", "origin", "HEAD:demo/"+id)
	f.head = f.git(wt, "rev-parse", "HEAD")
	f.setView(map[string]any{"state": "OPEN", "isDraft": false, "headRefName": "demo/" + id, "headRefOid": f.head, "baseRefName": "main",
		"mergeStateStatus": "CLEAN", "author": map[string]any{"login": "plant-bot"}, "changedFiles": 1, "isCrossRepository": false})
	files, _ := json.Marshal([][]map[string]any{{{"filename": path, "additions": 1, "deletions": 0}}})
	f.write(filepath.Join(f.gh, "files.json"), string(files)+"\n")
	f.write(filepath.Join(f.gh, "diff"), "+++ b/"+path+"\n+x\n")
	_ = os.Remove(filepath.Join(f.gh, "merged"))
}

func (f *gateflow) setView(v map[string]any) {
	f.t.Helper()
	b, _ := json.Marshal(v)
	f.write(filepath.Join(f.gh, "view.json"), string(b)+"\n")
}

// view は偽の gh の PR の事実（view.json）を読む。
func (f *gateflow) view() map[string]any {
	f.t.Helper()
	v := map[string]any{}
	if err := json.Unmarshal([]byte(f.read(filepath.Join(f.gh, "view.json"))), &v); err != nil {
		f.t.Fatal(err)
	}
	return v
}

// checks は GitHub の checks（statusCheckRollup）を1つ（test）の status と conclusion にする。
func (f *gateflow) checks(status, conclusion string) {
	b, _ := json.Marshal([]map[string]string{{"__typename": "CheckRun", "name": "test", "status": status, "conclusion": conclusion}})
	f.write(filepath.Join(f.gh, "rollup.json"), string(b)+"\n")
}

// worker は担当 t7 として worktree で andon issue <verb> を打つ。報告は反論の段の行を持ち、レビュアーの課題があれば変種の行も持つ。
func (f *gateflow) worker(id, verb string, args ...string) {
	f.t.Helper()
	md := "## Report\n反論: 自分で。疑い 0 件。\n"
	if rv := f.lastReviewer(id); rv != "" {
		md += "変種: " + rv + " の指摘のうち直した 1 件。当てた変種 1 件（記録 " + strconv.Itoa(f.variantRun(id, rv)) + "）。\n"
	}
	if rc, out, errb := f.andon("t7", f.worktree(id), md, append([]string{verb, id}, args...)...); rc != 0 {
		f.t.Fatalf("andon issue %s %s: 終了コード %d %s %s", verb, id, rc, out, errb)
	}
}

// variantRun は、レビュアーの課題 rv が見た commit の木で変種が落ちた記録を、課題 id の library/runs/ に次の番号で置き、番号を返す
// （andon issue record が書く形。頼み直しの変種の行が指す）と、同じ command を今の HEAD で通した記録を n+1 に置く。rv の findings.json がまだ無ければ置かずに 0 を返す。
func (f *gateflow) variantRun(id, rv string) int {
	f.t.Helper()
	fs, err := contract.ReadFindings(filepath.Join(f.l.Library(rv), "findings.json"))
	if err != nil {
		return 0
	}
	dir := filepath.Join(f.l.Library(id), "runs")
	n := 1
	for ; ; n++ {
		if _, err := os.Stat(filepath.Join(dir, strconv.Itoa(n)+".json")); errors.Is(err, os.ErrNotExist) {
			break
		}
	}
	head, err := exec.Command("git", "-C", f.worktree(id), "rev-parse", "HEAD").Output()
	if err != nil {
		f.t.Fatal(err)
	}
	now := time.Now().UTC().Format(time.RFC3339)
	// n は前の回の木で落ちた記録、n+1 は同じ command を今の HEAD の変更の無い木で通した記録（頼み直しは両方を求める）
	cmd := []string{"go", "test", "-run", "TestVariant" + strconv.Itoa(n), "./..."}
	for i, r := range []struct {
		expect, commit string
		code           int
		dirty          bool
	}{{"fail", fs.Commit, 1, true}, {"pass", strings.TrimSpace(string(head)), 0, false}} {
		m := n + i
		b, _ := json.Marshal(map[string]any{"id": m, "command": cmd, "expect": r.expect, "exit_code": r.code,
			"commit": r.commit, "dirty": r.dirty, "started_at": now, "finished_at": now, "output": contract.RunOutput(m), "output_bytes": 0, "truncated": false})
		f.write(filepath.Join(dir, strconv.Itoa(m)+".json"), string(b)+"\n")
		f.write(filepath.Join(dir, strconv.Itoa(m)+".log"), "")
	}
	return n
}

// lastReviewer は課題 id のレビュアーの子課題のうち最後のもの（無ければ空）。
func (f *gateflow) lastReviewer(id string) string {
	f.t.Helper()
	last := ""
	for _, t := range f.list() {
		if t.Str("parent") == id && strings.HasSuffix(t.Str("profile"), "-review") {
			last = t.Str("id")
		}
	}
	return last
}

func (f *gateflow) list() []ledger.Issue {
	f.t.Helper()
	ts, err := f.l.List()
	if err != nil {
		f.t.Fatal(err)
	}
	return ts
}

// review は、dispatcher がレビュアーの子課題（<id>-r<回>。codex-review）を足し、レビュアーが今の head について findings を書いて
// review で返した形にする（dispatcher の起動の代わり。起動は reviewloop_test.go の TestDispatcherReviewLoop が見る）。返すのはレビュアーの課題の id。
func (f *gateflow) review(id, findings string) string {
	f.t.Helper()
	round := 1
	for _, t := range f.list() {
		if t.Str("parent") == id {
			round++
		}
	}
	rev := f.kanban("dispatcher", "", "add", id+" のレビュー", "--profile", "codex-review", "--parent", id, "--round", fmt.Sprint(round), "--repo", "github.com/example/app")
	f.git(f.app, "fetch", "-q", "origin")
	f.git(f.app, "worktree", "add", "-q", "--detach", f.worktree(rev), f.head)
	f.kanban("dispatcher", "", "set", rev, "worktree="+f.worktree(rev))
	f.kanban("t9", "", "start", rev)
	f.write(filepath.Join(f.l.Library(rev), "findings.json"), fmt.Sprintf(`{"commit": %q, "findings": %s}`+"\n", f.head, findings))
	f.write(filepath.Join(f.root, "kanban", "issues", rev, "report.md"), "Commit: "+f.head+"\n")
	f.kanban("t9", "", "review", rev)
	return rev
}

// toReview は、担当が work・報告（PR 7）・レビュー（findings）・submit まで進めた形にする。
func (f *gateflow) toReview(id, path, findings string) {
	f.t.Helper()
	f.work(id, path)
	f.worker(id, "report", "--pr", "https://github.com/example/app/pull/7")
	f.worker(id, "review-request")
	f.review(id, findings)
	f.worker(id, "submit")
}

// merge は dispatcher の 1 巡と同じに andon issue merge を打ち、出力を返す。
func (f *gateflow) merge(id string) contract.Merge {
	f.t.Helper()
	rc, out, errb := f.andon(dispatcher.Name, "", "", "merge", id)
	if rc != 0 {
		f.t.Fatalf("andon issue merge %s: 終了コード %d %s", id, rc, errb)
	}
	var res contract.Merge
	if err := json.Unmarshal([]byte(out), &res); err != nil {
		f.t.Fatalf("merge の出力が読めない: %v %s", err, out)
	}
	return res
}

// settle は dispatcher の見回りと同じに andon issue settle を打つ（オーナーのマージを見る。dispatcher.md §2.7）。出力を返す。
func (f *gateflow) settle(id string) contract.Settle {
	f.t.Helper()
	rc, out, errb := f.andon(dispatcher.Name, "", "", "settle", id)
	if rc != 0 {
		f.t.Fatalf("andon issue settle %s: 終了コード %d %s", id, rc, errb)
	}
	var res contract.Settle
	if err := json.Unmarshal([]byte(out), &res); err != nil {
		f.t.Fatalf("settle の出力が読めない: %v %s", err, out)
	}
	return res
}

// round は、dispatcher の 1 巡が review の課題に打つもの（andon issue merge のあと andon issue settle）を打つ。
func (f *gateflow) round(id string) (contract.Merge, contract.Settle) {
	f.t.Helper()
	m := f.merge(id)
	return m, f.settle(id)
}

// settleRecord は settle の記録（課題 → 行）。
func (f *gateflow) settleRecord() map[string]contract.Settled {
	f.t.Helper()
	rec := map[string]contract.Settled{}
	if b := f.read(dispatcher.SettlePath(f.l.Slug)); b != "" {
		if err := json.Unmarshal([]byte(b), &rec); err != nil {
			f.t.Fatal(err)
		}
	}
	return rec
}

// settleDue は、settle の記録の課題 id の at を昔にし、次の settle で PR を GitHub に聞かせる（1分たった形。シェルの検査の watch_due）。
func (f *gateflow) settleDue(id string) {
	f.t.Helper()
	rec := f.settleRecord()
	w, ok := rec[id]
	if !ok || w.At == "" {
		return
	}
	w.At = "2000-01-01T00:00:00Z"
	rec[id] = w
	b, _ := json.Marshal(rec)
	f.write(dispatcher.SettlePath(f.l.Slug), string(b))
}

// personMerges は、オーナーが GitHub で PR 7 を今の head でマージした形にする（origin の main を進め、merged に head を書く）。
func (f *gateflow) personMerges() {
	f.t.Helper()
	f.git(f.origin, "update-ref", "refs/heads/main", f.head)
	f.write(filepath.Join(f.gh, "merged"), f.head+"\n")
}

// states は、merge の読み直しと settle が PR を GitHub に聞いた回数（偽の gh の states の行）。
func (f *gateflow) states() int { return len(f.lines(filepath.Join(f.gh, "states"))) }

// mergeRecord は merge の記録の課題 id の行。
func (f *gateflow) mergeRecord(id string) contract.Merging {
	f.t.Helper()
	rec := map[string]contract.Merging{}
	if b := f.read(dispatcher.MergePath(f.l.Slug)); b != "" {
		if err := json.Unmarshal([]byte(b), &rec); err != nil {
			f.t.Fatal(err)
		}
	}
	return rec[id]
}

// hv は merge の記録の「決めたこと head」。
func (f *gateflow) hv(id string) string {
	w := f.mergeRecord(id)
	return w.Decision + " " + w.Sha
}

// due は、merge の記録の課題 id の polled を昔にし、次の merge で PR の head を GitHub に聞かせる（1分たった形。シェルの検査の mpoll）。
func (f *gateflow) due(id string) {
	f.t.Helper()
	path := dispatcher.MergePath(f.l.Slug)
	rec := map[string]contract.Merging{}
	if err := json.Unmarshal([]byte(f.read(path)), &rec); err != nil {
		f.t.Fatal(err)
	}
	w := rec[id]
	if w.Polled == "" {
		return // 聞いた時刻が無い（止めて判定を捨てたあとなど）: 次の merge はもともとすぐ聞く
	}
	w.Polled = "2000-01-01T00:00:00Z"
	rec[id] = w
	b, _ := json.Marshal(rec)
	f.write(path, string(b))
}

// lines は f.gh か f.hc の下の記録のファイルの行（無ければ空）。
func (f *gateflow) lines(path string) []string {
	s := strings.TrimRight(f.read(path), "\n")
	if s == "" {
		return nil
	}
	return strings.Split(s, "\n")
}

func (f *gateflow) count(path, prefix string) int {
	n := 0
	for _, l := range f.lines(path) {
		if strings.HasPrefix(l, prefix) {
			n++
		}
	}
	return n
}

// sent は偽の hc に hc send した文（宛先 TAB 文）。
func (f *gateflow) sent() []string { return f.lines(filepath.Join(f.hc, "sent")) }

// merges は偽の gh に打った gh pr merge の数。
func (f *gateflow) merges() int { return len(f.lines(filepath.Join(f.gh, "merges"))) }

func (f *gateflow) status(id string) string {
	f.t.Helper()
	is, err := f.l.Show(id)
	if err != nil {
		f.t.Fatal(err)
	}
	return is.Str("status")
}

// question は課題 id の n 番の問いの JSON。
func (f *gateflow) question(id string, n int) contract.Question {
	f.t.Helper()
	var q contract.Question
	b := f.read(filepath.Join(f.l.Library(id), "questions", fmt.Sprintf("%d.json", n)))
	if b == "" {
		f.t.Fatalf("%s の問い %d が無い", id, n)
	}
	if err := json.Unmarshal([]byte(b), &q); err != nil {
		f.t.Fatal(err)
	}
	return q
}

// gateRecord は課題 id の head の gate の記録（無ければ nil）。
func (f *gateflow) gateRecord(id, head string) map[string]any {
	f.t.Helper()
	b := f.read(filepath.Join(f.l.Library(id), "gate", head+".json"))
	if b == "" {
		return nil
	}
	v := map[string]any{}
	if err := json.Unmarshal([]byte(b), &v); err != nil {
		f.t.Fatal(err)
	}
	return v
}

// notices は merge の出力の kind の通知の Detail を JSON の並びで返す。
func notices(res contract.Merge, kind string) []string {
	var out []string
	for _, n := range res.Notify {
		if n.Kind == kind {
			b, _ := json.Marshal(n.Detail)
			out = append(out, string(b))
		}
	}
	return out
}

func hasLog(res contract.Merge, sub string) bool {
	for _, l := range res.Log {
		if strings.Contains(l, sub) {
			return true
		}
	}
	return false
}

// flowGH は偽の gh の台本（tests/andon-dispatcher.sh の偽の gh の写し。D は答えと記録の置き場、O は origin）。PR 7 の事実は
// $D/view.json・files.json・diff・rollup.json。マージは origin の main をその head に進め、merged にその head を書く。打ったものは
// calls、pr view の読みの種類は reads、gh pr merge は merges、PR への書き込みは posted に足す。答えを変える置き場: ghfail（gate の最初の
// pr view がその文で落ちる）・limitat（数えてその回目の gh が上限で落ちる。数は limitn）・pollfail（判定のあとの head の読み直しが1回その文で落ちる）・race（オーナーが直前に同じ head でマージしていた）・mergefail・closed・merged・hook（gate の最後の書き込みの
// あとに打つ）・mergehook・rate_limit.json・compare.json・rules.json・branchfail・rulesfail。PR の Artifact の PUT（dispatcher が切り離して
// 起動する andon issue publish が打つ）は artifacts に足すだけで、calls と limitat の数えに入れない（別のプロセスの呼び出しで数えが揺れる）。
const flowGH = `if [ "$1 $2 $3" = "api -X PUT" ]; then case "$4" in repos/example/app/pulls/7/artifacts/*) cat >/dev/null; echo "$4" >> $D/artifacts; exit 0 ;; esac; fi
echo "$*" >> $D/calls
d=$D
if [ -f $d/limitat ]; then   # limitat があれば、数えて limitat 回目の gh を上限で落とす（gate の落ち方の型の確かめ）
  n=$(( $(cat $d/limitn 2>/dev/null || echo 0) + 1 )); echo $n > $d/limitn
  [ "$n" != "$(cat $d/limitat)" ] || { echo "API rate limit exceeded for user ID 1." >&2; exit 1; }
fi
if [ "$1 $2" = "pr view" ]; then
  set -e
  f= q= p=
  for a; do case $p in --json) f=$a ;; -q|--jq) q=$a ;; esac; p=$a; done
  has() { case ",$f," in *",$1,"*) ;; *) return 1 ;; esac; }
  sig=; for m in mergeCommit headRefOid statusCheckRollup mergedAt commits isDraft baseRefName headRefName autoMergeRequest; do ! has $m || sig=$sig,$m; done
  t=$3; [ "$4" != --repo ] || t="$3 $5"
  k=; case "$t" in https://*) u=1 ;; *) u= ;; esac
  if has mergeCommit; then
    if has statusCheckRollup; then k=settle; elif has mergedAt; then k=outcome
    elif [ -n "$u" ]; then [ -n "$q" ] || k=impact
    elif [ "$(cat $d/lastmerge 2>/dev/null)" = ok ]; then k=remerge; else k=reread; fi
  elif has commits; then k=corrections
  elif has isDraft; then k=gate
  elif has autoMergeRequest; then k=view
  elif [ -n "$q" ]; then if has headRefOid || has headRefName || [ -z "$u" ]; then k=view; fi
  elif has headRefOid; then k=poll
  elif has baseRefName; then k=prev
  else k=view; fi
  case "$k:$t" in
    *:"7 example/app") [ "$k" != prev ] || k=view ;;
    impact:https://github.com/example/app/pull/7|view:https://github.com/example/app/pull/7) ;;
    *) k= ;;
  esac
  [ -n "$k" ] || { echo "unexpected gh $*" >&2; exit 99; }
  echo "$k ${t%% *}" >> $d/reads
  case "$k ${t%% *}" in
    "gate 7") [ ! -f $d/ghfail ] || { cat $d/ghfail >&2; exit 1; }
      v=$(cat $d/view.json) ;;
    "poll 7"|"view 7"|"view https://github.com/example/app/pull/7")
      if [ "$k" = poll ] && [ -f $d/pollfail ]; then cat $d/pollfail >&2; rm $d/pollfail; exit 1; fi
      if [ "${sig#,}" = autoMergeRequest ]; then v='{}'; else v=$(cat $d/view.json); fi
      if has autoMergeRequest; then
        v=$(printf '%s\n' "$v" | jq --arg t "$(cat $d/auto 2>/dev/null || :)" '. + {autoMergeRequest: (if $t == "" then null else {enabledAt: $t} end)}')
      fi ;;
    "remerge 7"|"reread 7")
      echo x >> $d/states
      x=viewfail; [ "$k" = remerge ] || x=rereadfail
      if [ -f $d/$x ]; then cat $d/$x >&2; rm $d/$x; exit 1
      elif [ "$k" = remerge ]; then
        if [ -f $d/closed ]; then v='{"state":"CLOSED","mergeCommit":null}'
        elif [ -f $d/merged ]; then v=$(jq -n --arg o "$(cat $d/merged)" '{state:"MERGED",mergeCommit:{oid:$o}}'); else v='{"state":"OPEN","mergeCommit":null}'; fi
      elif [ -f $d/closed ]; then v=$(jq '. + {state:"CLOSED",mergeCommit:null}' $d/view.json)
      elif [ -f $d/merged ]; then v=$(jq --arg o "$(cat $d/merged)" '. + {state:"MERGED",mergeCommit:{oid:$o}}' $d/view.json)
      else v=$(jq '. + {state:"OPEN",mergeCommit:null}' $d/view.json); fi ;;
    "settle 7")
      echo x >> $d/states
      h=$(jq -r .headRefOid $d/view.json); m=$(cat $d/marks/$h 2>/dev/null || :)
      r=$(jq -n --arg m "$m" 'if $m == "" then [] else [{__typename: "StatusContext", context: "andon/gate", state: ($m | ascii_upcase)}] end')
      a=$(if [ -f $d/auto ]; then jq -n --arg t "$(cat $d/auto)" '{enabledAt: $t}'; else echo null; fi)
      if [ -f $d/closed ]; then v=$(jq --argjson r "$r" '. + {state:"CLOSED",mergeCommit:null,statusCheckRollup:$r,autoMergeRequest:null,mergeable:"UNKNOWN"}' $d/view.json)
      elif [ -f $d/merged ]; then v=$(jq --arg o "$(cat $d/merged)" --argjson r "$r" '. + {state:"MERGED",mergeCommit:{oid:$o},statusCheckRollup:$r,autoMergeRequest:null,mergeable:"UNKNOWN"}' $d/view.json)
      else v=$(jq --argjson r "$r" --argjson a "$a" '. + {state:"OPEN",mergeCommit:null,statusCheckRollup:$r,autoMergeRequest:$a,mergeable:"MERGEABLE"}' $d/view.json); fi ;;
    "corrections 7")
      v=$(jq --arg s "$(if [ -f $d/merged ]; then echo MERGED; else echo OPEN; fi)" '. + {state:$s,commits:[{oid:.headRefOid,messageHeadline:"x"}],comments:[],reviews:[]}' $d/view.json) ;;
    "outcome 7")
      if [ -f $d/closed ]; then v='{"state":"CLOSED","mergeCommit":null,"mergedAt":null}'
      elif [ -f $d/merged ]; then v=$(jq -n --arg o "$(cat $d/merged)" '{state:"MERGED",mergeCommit:{oid:$o},mergedAt:"2026-11-19T10:00:00Z"}')
      else v='{"state":"OPEN","mergeCommit":null,"mergedAt":null}'; fi ;;
    "impact https://github.com/example/app/pull/7")
      if [ -f $d/merged ]; then v=$(jq -n --arg o "$(cat $d/merged)" '{state:"MERGED",mergeCommit:{oid:$o}}')
      else v='{"state":"OPEN","mergeCommit":null}'; fi ;;
  esac
  o=$(printf '%s\n' "$v" | jq -c --arg f "$f" '. as $v | reduce ($f | split(","))[] as $k ({}; .[$k] = $v[$k])')
  [ -z "$o" ] || if [ -n "$q" ]; then printf '%s\n' "$o" | jq -r "$q"; else printf '%s\n' "$o"; fi
  exit
fi
case "$*" in
  "api rate_limit") cat $d/rate_limit.json ;;
  "pr merge 7 --repo example/app --disable-auto") echo "disable" >> $d/posted; rm -f $d/auto ;;
  "repo view example/"*" --json defaultBranchRef -q .defaultBranchRef.name") echo main ;;
  "api repos/example/app/commits/main/check-runs?per_page=100 "*) echo '{"check_runs":[]}' ;;
  "api repos/example/app/commits/main/status "*) echo '{"statuses":[]}' ;;
  "api repos/example/app/commits/"*)
    sha=${2##*/}; if [ -f $d/commits/$sha.json ]; then cat $d/commits/$sha.json; else echo '{"files":[{"filename":"docs/b.md"}]}'; fi ;;
  "api --paginate --slurp repos/example/app/pulls/7/comments") echo '[[]]' ;;
  "api graphql "*)
    off=$(printf '%s\n' "$@" | sed -n 's/^after=//p'); echo "graphql ${off:-0}" >> $d/pages
    jq --argjson off "${off:-0}" --slurpfile v $d/view.json '{data: {viewer: {login: "plant-bot"}, repository: {defaultBranchRef: {name: "main"}, pullRequest: {headRefOid: $v[0].headRefOid,
      commits: {nodes: [{commit: {oid: $v[0].headRefOid, statusCheckRollup: (if length == 0 then null else
        {contexts: {pageInfo: {hasNextPage: (length > $off + 100), endCursor: (($off + 100) | tostring)}, nodes: .[$off:$off + 100]}} end)}}]}}}}}' $d/rollup.json ;;
  "api --paginate --slurp repos/example/app/pulls/7/files") cat $d/files.json ;;
  "pr diff 7 --repo example/app") cat $d/diff ;;
  "api repos/example/app/compare/"*)
    if [ -f $d/compare.json ]; then cat $d/compare.json; else echo '{"ahead_by":0,"files":[]}'; fi ;;
  "api repos/example/app --jq .default_branch")
    if [ -f $d/branchfail ]; then cat $d/branchfail >&2; exit 1; fi; echo main ;;
  "api repos/example/app/rules/branches/main?per_page=100")
    if [ -f $d/rulesfail ]; then cat $d/rulesfail >&2; exit 1; elif [ -f $d/rules.json ]; then cat $d/rules.json; else echo '[]'; fi ;;
  "api -X POST repos/example/app/statuses/"*) echo "status $*" >> $d/posted
    sha=${4##*/}; mkdir -p $d/marks; printf '%s\n' "$@" | sed -n 's/^state=//p' > $d/marks/$sha ;;
  "pr comment 7 --repo example/app --body "*) echo "comment" >> $d/posted
    if [ -f $d/hook ]; then sh $d/hook; rm -f $d/hook; fi
    echo "https://github.com/example/app/pull/7#issuecomment-1" ;;
  "pr merge 7 --repo example/app "*)
    echo "$*" >> $d/merges
    echo fail > $d/lastmerge
    if [ -f $d/mergehook ]; then sh $d/mergehook; rm -f $d/mergehook; fi
    if [ -f $d/mergefail ]; then cat $d/mergefail >&2; exit 1; fi
    h=$(jq -r .headRefOid $d/view.json)
    git -C $O update-ref refs/heads/main "$h" && echo "$h" > $d/merged
    if [ -f $d/race ]; then rm $d/race; echo "Pull request example/app#7 was already merged" >&2; exit 1; fi
    echo ok > $d/lastmerge ;;
  *) echo "unexpected gh $*" >&2; exit 99 ;;
esac
`

// flowHC は偽の hc の台本（tests/andon-dispatcher.sh の偽の hc の写し。H は答えと記録の置き場）。生きている端末は $H/live
// （address issue の行）、hc send は $H/sent（宛先 TAB 文）、打ったものは $H/log。run は t10, t11 … を返して live に足し、
// 起動した時の課題の kanban の worktree を wt-at-run-<課題> に書く。run の first_message は $H/first の中身（無ければ届いた）。
const flowHC = `d=$H
echo "$*" >> $d/log
case $1 in
  get) grep -q "^$2 " $d/live || { echo '{"error":{"kind":"not_found","message":"no terminal"}}' >&2; exit 3; }
       [ "${3:-}" != --json ] || cat $d/term-$2.json 2>/dev/null ;;
  read) cat $d/screen-$2 2>/dev/null || : ;;
  label) echo "$2 $3" >> $d/labels ;;
  run) n=$(( $(cat $d/next 2>/dev/null || echo 9) )); echo $((n + 1)) > $d/next
       task=$(printf '%s\n' "$@" | sed -n 's/^issue=//p')
       [ -z "$task" ] || kanban show "$task" --json 2>/dev/null | jq -r '.issue.worktree // ""' > "$d/wt-at-run-$task" || :
       echo "t$n $task" >> $d/live
       printf '{"address":"t%s","first_message":%s}\n' "$n" "$(cat $d/first 2>/dev/null || echo '{"sent":true,"started":true}')" ;;
  templates) echo '{"templates":[{"name":"claude"},{"name":"claude-resume"}]}' ;;
  send) [ "$2" != --if ] || shift 2
        printf '%s\t%s\n' "$2" "$3" >> $d/sent ;;
  ls) task=$(printf '%s\n' "$@" | sed -n 's/^issue=//p')
      awk -v t="$task" '$2 == t { printf "%s{\"address\":\"%s\",\"state\":\"live\"}", (n++ ? "," : ""), $1 }' $d/live | { printf '{"terminals":['; cat; printf ']}\n'; } ;;
  kill|keep) ;;
  rm) sed -i "/^$2 /d" $d/live ;;
  *) exit 99 ;;
esac
`

// 土台の確かめ: review に入った merge: auto の課題は、gate が approve を決め、squash で head を固定してマージし、片付ける。
func TestGateflowApproveMerges(t *testing.T) {
	f := newGateflow(t)
	id := f.newIssue("docs を直す", "auto")
	f.toReview(id, "docs/a.md", `[]`)
	res := f.merge(id)
	rec := f.gateRecord(id, f.head)
	if rec == nil || rec["decision"] != "approve" || rec["merged"] != true || rec["tier"] != "B" {
		t.Fatalf("gate の記録が approve・merged・tier B でない: %v（merge の出力 %+v）", rec, res)
	}
	if got := f.lines(filepath.Join(f.gh, "merges")); len(got) != 1 || got[0] != "pr merge 7 --repo example/app --squash --match-head-commit "+f.head {
		t.Fatalf("マージの打ち方が違う: %q", got)
	}
	if s := f.status(id); s != "done" {
		t.Fatalf("課題が done でない: %s（%+v）", s, res)
	}
}
