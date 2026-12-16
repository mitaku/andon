package issue

import (
	"bufio"
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	"andon/internal/contract"
	"andon/internal/dispatcher"
	"andon/internal/flock"
)

// reviewloop は、レビュアーの起動・留守・finish・lock の場面（tests/andon-dispatcher.sh から移した節 0・0d・1・1b・5・5b・5c・
// 6・6b・7・8・lock。ADR-0034 決めたこと 12（言及））を Go で回す土台。gateflow（本物の kanban・git・gate と偽の gh・hc）の上で、
// dispatcher の 1 巡を、焼いた andon の `andon dispatcher run --once` で打つ。見回りは自分（andon）を子に起動するので
// （andon issue merge・settle・impact）、go test のバイナリでなく andon のバイナリで打つ（dispatcher.Main の守り）。
type reviewloop struct {
	*gateflow
	bin  string // 焼いた andon
	dlog string // dispatcher の標準エラー（巡ごとに足す）
}

var (
	andonOnce sync.Once
	andonDir  string // 焼いた andon の置き場（TestMain が消す）
	andonErr  string
)

// builtAndon は repo の andon を 1 回だけ焼いて、そのパスを返す（ファイルの名前は andon。otel.IsAndon）。HOME を一時に
// 向ける前に呼ぶ（go の build cache を HOME の下から読む）。go が無ければ skip。
func builtAndon(t *testing.T) string {
	t.Helper()
	gobin, err := exec.LookPath("go")
	if err != nil {
		t.Skip("go が無い")
	}
	andonOnce.Do(func() {
		d, err := os.MkdirTemp("", "andon-bin-")
		if err != nil {
			andonErr = err.Error()
			return
		}
		andonDir = d
		c := exec.Command(gobin, "build", "-o", filepath.Join(d, "andon"), "./cmd/andon")
		c.Dir = filepath.Join("..", "..")
		if out, err := c.CombinedOutput(); err != nil {
			andonErr = err.Error() + "\n" + string(out)
		}
	})
	if andonErr != "" {
		t.Fatalf("andon を焼けない: %s", andonErr)
	}
	return filepath.Join(andonDir, "andon")
}

func newReviewloop(t *testing.T) *reviewloop {
	t.Helper()
	bin := builtAndon(t)
	f := &reviewloop{gateflow: newGateflow(t), bin: bin}
	f.dlog = filepath.Join(t.TempDir(), "dispatcher.log")
	// レビュアーの起動の口は、起動の記録にハーネスのバージョン（codex --version）を読み、PR の head の mise.toml の道具を
	// mise install で入れる。セルの本物を打たないよう、偽の codex と mise を PATH の先頭に置く（AGENTS.md の起動の口の決まり）
	fake := filepath.Join(t.TempDir(), "bin")
	f.write(filepath.Join(fake, "codex"), "#!/bin/sh\n[ \"$1\" = --version ] || { echo \"unexpected codex $*\" >&2; exit 9; }\necho 'codex 0.0.0-fake'\n")
	f.write(filepath.Join(fake, "mise"), "#!/bin/sh\necho \"unexpected mise $*\" >&2\nexit 9\n")
	for _, n := range []string{"codex", "mise"} {
		if err := os.Chmod(filepath.Join(fake, n), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	t.Setenv("PATH", fake+string(os.PathListSeparator)+os.Getenv("PATH"))
	f.write(filepath.Join(f.hc, "term-t5.json"), `{"address":"t5","state":"live","status":{"state":"working"},"labels":{"role":"chief-of-staff","project":"demo"}}`+"\n")
	return f
}

// dispatch は dispatcher の 1 巡（andon dispatcher run --once --project demo）を打つ。標準エラーは dlog に足す。
func (f *reviewloop) dispatch() {
	f.t.Helper()
	if rc, errb := f.dispatchRC(); rc != 0 {
		f.t.Fatalf("andon dispatcher run が終了コード %d: %s", rc, errb)
	}
}

func (f *reviewloop) dispatchRC() (int, string) {
	f.t.Helper()
	f.t.Chdir(f.root) // 担当の andon issue が移った worktree は、マージの片付けで消える
	c := exec.Command(f.bin, "dispatcher", "run", "--once", "--project", "demo")
	c.Dir = f.root
	c.Env = append(os.Environ(), "HC_TERMINAL_ID=")
	var errb strings.Builder
	c.Stderr = &errb
	err := c.Run()
	f.appendTo(f.dlog, errb.String())
	if ee, ok := err.(*exec.ExitError); ok {
		return ee.ExitCode(), errb.String()
	} else if err != nil {
		f.t.Fatal(err)
	}
	return 0, errb.String()
}

func (f *reviewloop) log() string { return f.read(f.dlog) }

// runs は偽の hc に打った hc run の数。
func (f *reviewloop) runs() int { return f.count(filepath.Join(f.hc, "log"), "run ") }

// runLines は偽の hc に打った hc run の行。
func (f *reviewloop) runLines() []string {
	var out []string
	for _, l := range f.lines(filepath.Join(f.hc, "log")) {
		if strings.HasPrefix(l, "run ") {
			out = append(out, l)
		}
	}
	return out
}

// state は dispatcher の控え（無ければ nil）。
func (f *reviewloop) state() *dispatcher.State {
	f.t.Helper()
	if !f.exists(dispatcher.StatePath("demo")) {
		return nil
	}
	st, _, err := dispatcher.LoadState("demo")
	if err != nil {
		f.t.Fatal(err)
	}
	return st
}

// reviewer は控えの課題 id・今の head のレビュアーの行。
func (f *reviewloop) reviewer(id string) dispatcher.Reviewer {
	f.t.Helper()
	st := f.state()
	if st == nil {
		f.t.Fatal("dispatcher の控えが無い")
	}
	return st.Reviewers[id+"@"+f.head]
}

// pending は控えの待ちのうち、課題 id・kind の最後の通知（無ければ nil）。
func (f *reviewloop) pending(id, kind string) *dispatcher.Notification {
	f.t.Helper()
	var last *dispatcher.Notification
	if st := f.state(); st != nil {
		for i, n := range st.Pending {
			if n.Issue == id && n.Kind == kind {
				last = &st.Pending[i]
			}
		}
	}
	return last
}

// dropPending は控えの待ちから課題 id・kind の通知を消す（Chief of Staff に届いたことにする）。
func (f *reviewloop) dropPending(id, kind string) {
	f.t.Helper()
	path := dispatcher.StatePath("demo")
	var v map[string]any
	if err := json.Unmarshal([]byte(f.read(path)), &v); err != nil {
		f.t.Fatal(err)
	}
	var keep []any
	for _, n := range v["pending"].([]any) {
		m := n.(map[string]any)
		if m["issue"] == id && m["kind"] == kind {
			continue
		}
		keep = append(keep, m)
	}
	if keep == nil {
		keep = []any{}
	}
	v["pending"] = keep
	b, _ := json.Marshal(v)
	f.write(path, string(b))
}

// recorded は記録だけの通知のうち、課題 id・kind の最後のもの（無ければ nil）。
func (f *reviewloop) recorded(id, kind string) *dispatcher.Notification {
	f.t.Helper()
	var last *dispatcher.Notification
	fh, err := os.Open(dispatcher.RecordedPath("demo"))
	if os.IsNotExist(err) {
		return nil
	} else if err != nil {
		f.t.Fatal(err)
	}
	defer fh.Close()
	sc := bufio.NewScanner(fh)
	sc.Buffer(make([]byte, 1<<20), 1<<20)
	for sc.Scan() {
		var n dispatcher.Notification
		if err := json.Unmarshal(sc.Bytes(), &n); err != nil {
			f.t.Fatal(err)
		}
		if n.Issue == id && n.Kind == kind {
			last = &n
		}
	}
	return last
}

// reviewerOf は課題 id のレビュアーの子課題のうち最後のもの（無ければ Fatal）。
func (f *reviewloop) reviewerOf(id string) string {
	f.t.Helper()
	rev := f.lastReviewer(id)
	if rev == "" {
		f.t.Fatalf("%s のレビュアーの子課題が kanban に無い（直前の巡がレビュアーを起動しなかった）: %s", id, f.log())
	}
	return rev
}

var findingsRe = regexp.MustCompile("`([^`]*/findings\\.json)`")

// reviewBy は、レビュアーが依頼書の示す置き場に今の head の findings.json を書いて review で返した形にする。
func (f *reviewloop) reviewBy(rev, findings string) {
	f.t.Helper()
	m := findingsRe.FindAllStringSubmatch(f.read(filepath.Join(f.root, "kanban", "issues", rev, "brief.md")), -1)
	if len(m) != 1 {
		f.t.Fatalf("レビュアーの依頼書に findings.json の置き場が1つでない: %q", m)
	}
	f.write(m[0][1], `{"commit": "`+f.head+`", "findings": `+findings+"}\n")
	f.write(filepath.Join(f.root, "kanban", "issues", rev, "report.md"), "Commit: "+f.head+"\n")
	f.kanban("t9", "", "review", rev)
}

// request は担当が docs/a.md を work し、報告（PR 7）・レビュー依頼まで進めた形にする。
func (f *reviewloop) request(id string) {
	f.t.Helper()
	f.work(id, "docs/a.md")
	f.worker(id, "report", "--pr", "https://github.com/example/app/pull/7")
	f.worker(id, "review-request")
}

// dropLive は偽の hc の生きている端末から address の行を消す。
func (f *reviewloop) dropLive(addr string) {
	f.t.Helper()
	var keep strings.Builder
	for _, l := range f.lines(filepath.Join(f.hc, "live")) {
		if !strings.HasPrefix(l, addr+" ") {
			keep.WriteString(l + "\n")
		}
	}
	f.write(filepath.Join(f.hc, "live"), keep.String())
}

func detailJSON(n *dispatcher.Notification) string {
	if n == nil {
		return "null"
	}
	b, _ := json.Marshal(n.Detail)
	return string(b)
}

// 節 lock: ほかの andon dispatcher が .dispatcher.lock を持っていれば、巡を回さずに 0 で終わる（dispatcher.md §7.2 #1）。
func TestDispatcherLockHeld(t *testing.T) {
	f := newReviewloop(t)
	id := f.newIssue("lock の間のレビュー依頼", "person")
	f.request(id)
	unlock, err := flock.TryLock(dispatcher.SingletonLock())
	if err != nil {
		t.Fatal(err)
	}
	rc, errb := f.dispatchRC()
	unlock()
	if rc != 0 || !strings.Contains(errb, "ほかの andon dispatcher が動いている") {
		t.Fatalf("lock を持たれているのに 0 と理由の1行で終わらない: rc=%d %s", rc, errb)
	}
	if f.exists(dispatcher.StatePath("demo")) || f.runs() != 0 {
		t.Fatalf("lock を持たれていても巡を回した（控えを書いた・レビュアーを起動した）: %v", f.runLines())
	}
	// 当たる場合: lock を放せば同じ巡が回る（上の確かめが、巡の回らない別の理由で通っていない）
	f.dispatch()
	if !f.exists(dispatcher.StatePath("demo")) || f.runs() != 1 {
		t.Fatalf("lock を放しても巡を回さない: %s", f.log())
	}
}

// 節 0: chief_of_staff が設定に無ければ飛ばす。Chief of Staff の留守（端末が無い）でも kanban は回し、初めて見る kanban の
// 済んでいない review_request は拾う（過去の report・ready は流さない。ADR-0017 決めたこと 8）。
func TestDispatcherAwayFirstKanban(t *testing.T) {
	f := newReviewloop(t)
	id := f.newIssue("初めて見た kanban のレビュー依頼", "person")
	f.request(id)
	f.kanban("", "", "config", "set", "chief_of_staff=")
	f.dispatch()
	if f.exists(dispatcher.StatePath("demo")) || f.runs() != 0 {
		t.Fatalf("chief_of_staff が設定に無いのに回った: %v", f.runLines())
	}
	f.kanban("", "", "config", "set", "chief_of_staff=t5")
	f.dropLive("t5")
	f.dispatch()
	if f.runs() != 1 {
		t.Fatalf("留守の初めて見た kanban で済んでいない review_request を拾わない: %v %s", f.runLines(), f.log())
	}
	st := f.state()
	r := st.Reviewers[id+"@"+f.head]
	if len(st.Reviewers) != 1 || !r.Started || len(st.Pending) != 0 || st.Away == nil || st.Away.Since == "" || st.Away.Count != 0 {
		t.Fatalf("初めて見た kanban で控え・通知が違う（report・ready を流した・留守を控えない）: reviewers %+v pending %+v away %+v", st.Reviewers, st.Pending, st.Away)
	}
	if f.recorded(id, "review-requested") == nil {
		t.Fatal("通知 review-requested を記録していない")
	}
	if !strings.Contains(f.log(), `留守（宛先 "t5"`) {
		t.Fatalf("留守の1行がログに無い: %s", f.log())
	}
	f.appendTo(filepath.Join(f.hc, "live"), "t5 chief-of-staff\n")
	f.dispatch()
	if f.runs() != 1 {
		t.Fatalf("同じ review_request で二度起動した: %v", f.runLines())
	}
	if st := f.state(); st.Away != nil {
		t.Fatalf("何も積まなかった留守を戻ったあとも控えに残した: %+v", st.Away)
	}
}

// 節 0d: Chief of Staff が起き直してアドレスが変わると、前の Chief of Staff が書いた予約キーは照合が外れる。その間のレビュー依頼は
// 見送るが、新しい Chief of Staff が予約キーを書き直せば、担当が頼み直さなくても次の見回りで拾い直す（ADR-0034 決めたこと 9 の型 2）。
func TestDispatcherReviewKeysRecheck(t *testing.T) {
	f := newReviewloop(t)
	id := f.newIssue("起き直しをまたぐレビュー依頼", "person")
	f.work(id, "docs/a.md")
	f.worker(id, "report", "--pr", "https://github.com/example/app/pull/7")
	f.kanban("", "", "config", "set", "chief_of_staff=t6")
	f.worker(id, "review-request")
	f.dispatch()
	if f.runs() != 0 {
		t.Fatalf("照合が外れているのに起動した: %v", f.runLines())
	}
	if r := f.reviewer(id); !strings.Contains(r.Skipped, "最後に書いたのが Chief of Staff でない") || !r.Untrusted {
		t.Fatalf("照合で見送った回を控えていない: %+v", r)
	}
	f.dispatch()
	if f.runs() != 0 {
		t.Fatalf("照合が外れたままなのに起動し直した: %v", f.runLines())
	}
	f.kanban("t6", "", "set", id, "review=on", "must_fix=major", "merge=person") // 新しい Chief of Staff が同じ値で書き直す
	f.dispatch()
	if f.runs() != 1 {
		t.Fatalf("予約キーを書き直したのに、照合で見送ったレビュー依頼を拾い直さない: %s", f.log())
	}
	if r := f.reviewer(id); !r.Started {
		t.Fatalf("拾い直した回を起動したと控えていない: %+v", r)
	}
	f.dispatch()
	if f.runs() != 1 {
		t.Fatalf("拾い直した回を二重に起動した: %v", f.runLines())
	}
}

// 節 1: 一周。review-request → レビュアーを起動する → レビュー → ready → gate → マージ → finish。Chief of Staff は留守（端末が無い）
// でも回り、その間 Chief of Staff は kanban に1行も書かず、誰にも hc send しない（ADR-0017 決めたこと 8）。
func TestDispatcherReviewLoop(t *testing.T) {
	f := newReviewloop(t)
	id := f.newIssue("docs を直す", "auto")
	f.dropLive("t5")
	mark := len(f.rows())
	// 担当 t7 は andon issue start のラベルで App の課題の Space の tab にいる（ADR-0003）。レビュアーは同じ値を付ける
	f.write(filepath.Join(f.hc, "term-t7.json"), `{"address":"t7","state":"live","labels":{"issue":"`+id+`","herdr.space":"andon-demo-`+id+`","herdr.tab":"andon-demo-`+id+`","where":"x / y"}}`+"\n")
	f.request(id)
	f.dispatch()
	rev := f.reviewerOf(id)
	if rev != id+"-r1" {
		t.Fatalf("レビュアーの課題の id が <親>-r<回> でない: %s", rev)
	}
	r := f.reviewer(id)
	ri, err := f.l.Show(rev)
	if err != nil {
		t.Fatal(err)
	}
	if ri.Str("profile") != "codex-review" || ri.Str("status") != "doing" || ri.Str("agent") != r.Address || !strings.HasPrefix(r.Address, "t") || ri.Str("parent") != id {
		t.Fatalf("レビュアーの課題の項目が違う: %v（控え %+v）", ri, r)
	}
	added := false
	for _, row := range f.rows() {
		if row.ID == rev && row.Change["add"] != nil {
			added = row.By == "terminal:dispatcher"
		}
	}
	if !added {
		t.Fatal("レビュアーの課題の作成が dispatcher でない")
	}
	rwt := f.worktree(id + "-r1")
	if f.git(rwt, "rev-parse", "HEAD") != f.head || !strings.Contains(f.git(f.app, "worktree", "list", "--porcelain"), "worktree "+rwt+"\n") {
		t.Fatal("detached worktree が head に無い")
	}
	// kanban はセルの git の中にあるが、レビュアーの課題の作業場所は detached worktree（branch は無い）
	if ri.Str("worktree") != rwt || ri.Str("branch") != "" {
		t.Fatalf("レビュアーの課題の worktree・branch が detached worktree でない（セルの本体を書いた）: %s %s", ri.Str("worktree"), ri.Str("branch"))
	}
	runs := f.runLines()
	runRe := regexp.MustCompile(`^run --json --bg --outlive-parent --no-notify --name demo-` + regexp.QuoteMeta(strings.ToLower(rev)) + ` .*--cwd ` + regexp.QuoteMeta(filepath.Join(f.root, "kanban", "issues", rev)) + ` codex-review`)
	if len(runs) != 1 || !runRe.MatchString(runs[0]) {
		t.Fatalf("hc run の形が違う: %q", runs)
	}
	// hc run より前に、レビュアーの課題の kanban に worktree が書いてある（端末の andon tools env が cwd でなく worktree を引く。ADR-0063 受け入れ条件 5）
	if got := strings.TrimSpace(f.read(filepath.Join(f.hc, "wt-at-run-"+rev))); got != rwt {
		t.Fatalf("hc run の時にレビュアーの課題の kanban に worktree が無い: %q", got)
	}
	brief := f.read(filepath.Join(f.root, "kanban", "issues", rev, "brief.md"))
	if !strings.Contains(brief, "hc send t7 ") || !strings.Contains(brief, "Chief of Staff・dispatcher へは送らない") {
		t.Fatal("レビュアーの依頼書に宛先（担当 t7）が無い")
	}
	if !strings.Contains(brief, "commit "+f.head) || strings.Contains(brief, "## Report") {
		t.Fatal("レビュアーの依頼書に commit が無い・担当の報告が入った")
	}
	if n := f.recorded(id, "review-requested"); n == nil || detailJSON(n) != `{"reviewer":"codex-review","reviewer_issue":"`+rev+`","round":1}` {
		t.Fatalf("通知 review-requested を記録していない: %s", detailJSON(n))
	}
	if f.pending(id, "review-requested") != nil {
		t.Fatal("記録だけの review-requested を Chief of Staff への待ちに積んだ")
	}
	if !strings.Contains(runs[0], "--label issue="+rev+" ") || strings.Contains(runs[0], "--label task=") {
		t.Fatalf("レビュアーの端末のラベルが issue=<親>-r<回> でない（task= を書いた。ADR-0008）: %s", runs[0])
	}
	if !strings.Contains(runs[0], "--label herdr.space=andon-demo-"+id+" --label herdr.tab=andon-demo-"+id+" --cwd ") || strings.Contains(runs[0], "where=") {
		t.Fatalf("レビュアーに担当の herdr.space・herdr.tab が無い（where を写した）: %s", runs[0])
	}
	if f.count(filepath.Join(f.hc, "log"), "get t7 --json") == 0 {
		t.Fatal("担当の端末を hc get --json で読んでいない")
	}
	// 起動の記録（contract.md §18。ADR-0028 受け入れ条件 2）: レビュアーの課題に1件。repo は PR の head を読む detached worktree
	launches := f.lines(filepath.Join(f.l.Library(rev), "launches.jsonl"))
	if len(launches) != 1 {
		t.Fatalf("レビュアーの起動の記録が1件でない: %q", launches)
	}
	var lr map[string]any
	if err := json.Unmarshal([]byte(launches[0]), &lr); err != nil {
		t.Fatal(err)
	}
	repo, _ := lr["repo"].(map[string]any)
	if lr["role"] != "reviewer" || lr["launch"] != "start" || lr["issue"] != rev || lr["profile"] != "codex-review" || lr["template"] != "codex-review" ||
		lr["terminal"] != r.Address || lr["session"] != nil || repo["name"] != "github.com/example/app" || repo["path"] != rwt || repo["commit"] != f.head || repo["dirty"] != false {
		t.Fatalf("レビュアーの起動の記録: %s", launches[0])
	}
	os.Remove(filepath.Join(f.hc, "term-t7.json"))
	f.dispatch()
	if f.runs() != 1 {
		t.Fatalf("同じ review_request（issue と commit）で二度起動した: %v", f.runLines())
	}

	f.reviewBy(rev, `[{"severity":"minor","file":"docs/a.md","line":1}]`)
	f.worker(id, "report", "--data", `{"waived":[{"severity":"minor","file":"docs/a.md","line":1,"reason":"起きる条件が無い"}]}`)
	f.worker(id, "submit")
	f.dispatch()
	rec := f.gateRecord(id, f.head)
	if rec == nil || rec["decision"] != "approve" || rec["merged"] != true || rec["tier"] != "B" {
		t.Fatalf("gate の記録が approve・merged でない: %v %s", rec, f.log())
	}
	if got := f.lines(filepath.Join(f.gh, "merges")); len(got) != 1 || got[0] != "pr merge 7 --repo example/app --squash --match-head-commit "+f.head {
		t.Fatalf("マージの打ち方が違う: %q", got)
	}
	if f.status(id) != "done" || f.status(rev) != "done" {
		t.Fatalf("課題（%s）かレビュアーの課題（%s）が done でない", f.status(id), f.status(rev))
	}
	if f.exists(f.worktree(id)) || f.exists(rwt) {
		t.Fatal("worktree が残った")
	}
	if exec.Command("git", "-C", f.app, "show-ref", "--verify", "--quiet", "refs/heads/demo/"+id).Run() == nil {
		t.Fatal("origin/main に入った branch が残った")
	}
	for _, l := range f.lines(filepath.Join(f.hc, "live")) {
		if strings.HasSuffix(l, " "+id) || strings.HasSuffix(l, " "+rev) {
			t.Fatalf("端末が残った: %s", l)
		}
	}
	recPath := filepath.Join(f.l.Library(id), "gate", f.head+".json")
	if n := f.recorded(id, "gate"); detailJSON(n) != `{"decision":"approve","reasons":[],"record":"`+recPath+`"}` {
		t.Fatalf("通知 gate（merge: auto の approve）を記録していない: %s", detailJSON(n))
	}
	if n := f.recorded(id, "merged"); detailJSON(n) != `{"pr":"https://github.com/example/app/pull/7","sha":"`+f.head+`"}` {
		t.Fatalf("通知 merged を記録していない: %s", detailJSON(n))
	}
	for _, k := range []string{"gate", "merged", "review"} {
		if f.pending(id, k) != nil {
			t.Fatalf("記録だけの %s を待ちに積んだ", k)
		}
	}
	if w := f.mergeRecord(id); w.Approved != "" {
		t.Fatalf("マージしたのに approve の待ちを残した: %+v", w)
	}
	if f.recorded(rev, "report") == nil || f.pending(rev, "report") != nil {
		t.Fatal("レビュアーの課題の report を記録だけにしていない")
	}
	for _, row := range f.rows()[mark:] {
		if row.By == "terminal:t5" {
			t.Fatalf("留守の Chief of Staff が kanban に書いた: %+v", row)
		}
	}
	if s := f.sent(); len(s) != 0 {
		t.Fatalf("誰かに hc send した: %q", s)
	}
}

// 節 1b: マージのあと（done の行）、同じ repo の動いている課題への影響を andon issue impact で1回だけ集めて知らせる。
// 同じ docs/a.md を別の行で足した branch（doing）はぶつかり・重なる。判断は Chief of Staff（通知だけ。担当には送らない）。
func TestDispatcherImpactAfterMerge(t *testing.T) {
	f := newReviewloop(t)
	var others []string
	for _, title := range []string{"同じファイルを直す 1", "同じファイルを直す 2"} {
		o := f.newIssue(title, "person")
		f.work(o, "docs/a.md")
		others = append(others, o)
	}
	f.appendTo(filepath.Join(f.root, "kanban", "issues", others[0], "brief.md"), "入力: docs/a.md を読む\n")
	id := f.newIssue("docs を直す", "auto")
	f.request(id)
	f.dispatch()
	f.reviewBy(f.reviewerOf(id), `[]`)
	f.worker(id, "submit")
	f.dispatch()
	if f.status(id) != "done" {
		t.Fatalf("前提: 課題がマージで done でない: %s", f.log())
	}
	f.dispatch()
	n := f.pending(id, "impact")
	d, ok := func() (contract.ImpactDetail, bool) {
		if n == nil {
			return contract.ImpactDetail{}, false
		}
		d, ok := n.Detail.(contract.ImpactDetail)
		return d, ok
	}()
	if !ok || d.PR != "https://github.com/example/app/pull/7" || d.Sha != f.head || d.ReserveUpdate == nil || *d.ReserveUpdate || len(d.Issues) != 2 {
		t.Fatalf("通知 impact が無い・形が違う: %s", detailJSON(n))
	}
	for _, r := range d.Issues {
		if !r.Conflict || strings.Join(r.Overlap, ",") != "docs/a.md" {
			t.Fatalf("ぶつかる・重なる課題の行が違う: %s", detailJSON(n))
		}
		want := ""
		if r.Issue == others[0] {
			want = "docs/a.md"
		}
		if strings.Join(r.BriefRefs, ",") != want {
			t.Fatalf("依頼書が指すファイルが違う（%s）: %s", r.Issue, detailJSON(n))
		}
	}
	if st := f.state(); len(st.Impact) != 0 {
		t.Fatalf("済んだ impact が控えに残った: %v", st.Impact)
	}
	if s := f.sent(); len(s) != 0 {
		t.Fatalf("影響を見て dispatcher が担当に hc send した（判断と依頼は Chief of Staff）: %q", s)
	}
	// 同じ課題・同じ kind の通知は置き換わって数が変わらないので、消してから届かないことを見る
	f.dropPending(id, "impact")
	f.dispatch()
	if n := f.pending(id, "impact"); n != nil {
		t.Fatalf("同じマージの影響を二度知らせた: %s", detailJSON(n))
	}
}

// 節 5: 上限を超えた回（extra）は起動せず通知 report。Chief of Staff が review_rounds を上げたら次の見回りで起動する。
func TestDispatcherOverLimitRound(t *testing.T) {
	f := newReviewloop(t)
	id := f.newIssue("上限を超えて頼む", "person")
	f.request(id)
	f.dispatch()
	f.reviewBy(f.reviewerOf(id), `[]`)
	f.kanban("t5", "", "set", id, "review_rounds=1")
	f.work(id, "docs/a.md")
	f.worker(id, "report")
	f.worker(id, "review-request")
	runs := f.runs()
	f.dispatch()
	if f.runs() != runs {
		t.Fatalf("上限を超えた回でレビュアーを起動した: %v", f.runLines())
	}
	if n := f.pending(id, "report"); n == nil || !strings.HasSuffix(n.Detail.(contract.ReportDetail).Report, "/report.md") {
		t.Fatalf("通知 report が無い: %s", detailJSON(n))
	}
	if !strings.Contains(f.log(), "追加の回（2 回目／上限 1）") {
		t.Fatalf("起動しない理由がログに無い: %s", f.log())
	}
	f.dispatch()
	if f.runs() != runs {
		t.Fatal("上限を超えた回を二度目の見回りで起動した")
	}
	// 照合の外れた review_rounds の上げでは起動しない（担当が上げても、上限は照合を通った値で読む。ADR-0034 決めたこと 9 の型 2）
	f.kanban("t7", f.worktree(id), "set", id, "review_rounds=2")
	f.dispatch()
	if f.runs() != runs {
		t.Fatal("Chief of Staff でない端末が review_rounds を上げたら起動した")
	}
	f.kanban("t5", "", "set", id, "review_rounds=2")
	f.dispatch()
	if f.runs() != runs+1 {
		t.Fatalf("Chief of Staff が review_rounds を上げたのに起動しない: %s", f.log())
	}
}

// 節 5b: deliverable: candidates（調べる課題。Chief of Staff が書いた）はインナーループを通らない: review_request があっても
// レビュアーを起動せず、review に入っても andon issue gate を回さない（通知は届ける）。ADR-0006 受け入れ条件 3。
func TestDispatcherCandidatesSkipLoop(t *testing.T) {
	f := newReviewloop(t)
	src := f.newIssue("写す報告", "person")
	f.request(src)
	f.kanban("t5", "", "done", src, "--force")
	sid := f.newIssue("誤りの候補を調べる", "person")
	f.kanban("t5", "", "set", sid, "deliverable=candidates")
	rep := f.read(filepath.Join(f.l.Library(src), "report.json"))
	if !strings.Contains(rep, `"review_request"`) {
		t.Fatalf("前提: 写す報告に review_request が無い: %s", rep)
	}
	f.write(filepath.Join(f.l.Library(sid), "report.json"), rep) // 形の合う review_request つきの報告
	f.dispatch()
	if f.runs() != 0 {
		t.Fatalf("candidates の課題の review_request でレビュアーを起動した: %v", f.runLines())
	}
	f.kanban("t7", f.worktree(sid), "review", sid)
	f.dispatch()
	if f.count(filepath.Join(f.gh, "posted"), "status") != 0 || f.exists(filepath.Join(f.l.Library(sid), "gate")) {
		t.Fatal("candidates の課題に gate を回した")
	}
	if w := f.mergeRecord(sid); w != (contract.Merging{}) {
		t.Fatalf("candidates の課題に andon issue merge を打った: %+v", w)
	}
	if f.pending(sid, "review") == nil && f.pending(sid, "report") == nil {
		t.Fatalf("candidates の課題の review の通知が無い: %+v", f.state().Pending)
	}
	if f.runs() != 0 {
		t.Fatal("candidates の課題でレビュアーを起動した")
	}
}

// 節 5c: Chief of Staff が起き直してアドレスが変わり、deliverable の照合が外れても（書き直す前でも）、調べる課題は PR の課題として
// 扱わない: gate を回さず（担当に「report.json に pr が無い」の fix を送らない）、返ったことを Chief of Staff に届ける（通知は report）。
func TestDispatcherCandidatesUntrusted(t *testing.T) {
	f := newReviewloop(t)
	sid := f.newIssue("起き直しをまたぐ調べる課題", "person")
	f.kanban("t5", "", "set", sid, "deliverable=candidates")
	f.dispatch() // 初めて見る kanban の巡は通知の元を控えるだけ（返ったことは次の巡から拾う）
	f.kanban("", "", "config", "set", "chief_of_staff=t6")
	f.kanban("t7", f.worktree(sid), "review", sid)
	f.dispatch()
	if f.exists(filepath.Join(f.l.Library(sid), "gate")) || f.count(filepath.Join(f.gh, "posted"), "status") != 0 {
		t.Fatal("照合が外れた調べる課題に gate を回した")
	}
	if w := f.mergeRecord(sid); w != (contract.Merging{}) {
		t.Fatalf("照合が外れた調べる課題に andon issue merge を打った: %+v", w)
	}
	if s := f.sent(); len(s) != 0 {
		t.Fatalf("照合が外れた調べる課題の担当に何か送った: %q", s)
	}
	if f.pending(sid, "report") == nil {
		t.Fatalf("照合が外れた調べる課題が返ったことが Chief of Staff に届かない: %+v", f.state().Pending)
	}
}

// 節 6: andon issue finish（オーナーがマージしたあと Chief of Staff が打つ）はレビュアーの子課題と detached worktree も片付け、
// origin に入っていない branch は残す。Chief of Staff が打った finish（done）も dispatcher が拾い、PR が MERGED でなければ影響を知らせない。
func TestFinishCleansReviewers(t *testing.T) {
	f := newReviewloop(t)
	id := f.newIssue("2 回レビューした", "person")
	f.request(id)
	f.dispatch()
	f.reviewBy(f.reviewerOf(id), `[]`)
	f.request(id)
	f.dispatch()
	open := 0
	for _, c := range f.list() {
		if c.Str("parent") == id && c.Str("status") != "done" {
			open++
		}
	}
	if open < 2 || !f.exists(f.worktree(id+"-r1")) || !f.exists(f.worktree(id+"-r2")) {
		t.Fatalf("前提: レビュアーの子課題（%d 件）・detached worktree が無い: %s", open, f.log())
	}
	if rc, out, errb := f.andon("t5", "", "", "finish", id); rc != 0 {
		t.Fatalf("andon issue finish: 終了コード %d %s %s", rc, out, errb)
	}
	for _, c := range f.list() {
		if (c.Str("id") == id || c.Str("parent") == id) && c.Str("status") != "done" {
			t.Fatalf("子課題が done でない: %v", c)
		}
	}
	for _, w := range []string{f.worktree(id), f.worktree(id + "-r1"), f.worktree(id + "-r2")} {
		if f.exists(w) {
			t.Fatalf("worktree が残った: %s", w)
		}
	}
	if err := exec.Command("git", "-C", f.app, "show-ref", "--verify", "--quiet", "refs/heads/demo/"+id).Run(); err != nil {
		t.Fatal("マージしていない branch を消した")
	}
	f.dispatch()
	if !strings.Contains(f.log(), id+" の PR はマージされていないので影響を見ない") {
		t.Fatalf("Chief of Staff が打った finish（done）を拾って andon issue impact を打っていない: %s", f.log())
	}
}

// 節 6b: kanban の worktree が repo の本体の checkout（git worktree list の先頭）を指していたら、finish は何も消さずに止まる。
func TestFinishRefusesMainCheckout(t *testing.T) {
	f := newReviewloop(t)
	id := f.kanban("t5", "", "add", "本体を指す", "--profile", "claude", "--repo", "github.com/example/app")
	f.kanban("t5", "", "set", id, "worktree="+f.app, "branch=main")
	rc, out, errb := f.andon("t5", "", "", "finish", id)
	if rc == 0 {
		t.Fatalf("本体の checkout を指す課題を finish が片付けた: %s %s", out, errb)
	}
	if !strings.Contains(out+errb, "repo の本体の checkout") {
		t.Fatalf("止まった理由が本体の checkout でない: %s %s", out, errb)
	}
	if !f.exists(filepath.Join(f.app, ".git")) || strings.SplitN(f.git(f.app, "worktree", "list", "--porcelain"), "\n", 2)[0] != "worktree "+f.app {
		t.Fatal("本体の checkout が消えた")
	}
	if f.status(id) == "done" {
		t.Fatal("止まったのに done にした")
	}
}

// 節 7: 最初のメッセージが届かなければ（送れなかった・送ったが動き出さなかった）、端末にラベル first_message.sent=false を付けて
// 起動したことにし、次の見回りで idle のレビュアーへ1回だけ送り直す（担当と同じ。dispatcher.md §5）。課題も端末も二つにしない。
func TestDispatcherResendsReviewerFirst(t *testing.T) {
	for _, first := range []string{`{"sent":false,"reason":"t9 is still starting: its output has not settled"}`, `{"sent":true,"started":false,"turn":1}`} {
		t.Run(first, func(t *testing.T) {
			f := newReviewloop(t)
			id := f.newIssue("最初の文が届かない", "auto")
			f.request(id)
			f.write(filepath.Join(f.hc, "first"), first+"\n")
			f.dispatch()
			os.Remove(filepath.Join(f.hc, "first"))
			r := f.reviewer(id)
			if !r.Started || r.ReviewerIssue == "" || r.Address == "" {
				t.Fatalf("ラベルを付けたのに起動したことにならない: %+v %s", r, f.log())
			}
			addr, rev := r.Address, r.ReviewerIssue
			labels := f.lines(filepath.Join(f.hc, "labels"))
			if !contains(labels, addr+" first_message.sent=false") {
				t.Fatalf("届いていない端末にラベルを付けていない: %q", labels)
			}
			if len(f.sent()) != 0 {
				t.Fatalf("起動した回に送り直した: %q", f.sent())
			}
			// 次の見回り: レビュアーは idle のまま（入力欄が空）。同じ端末へレビュアーの最初のメッセージを1回だけ送り、ラベルを外す
			f.write(filepath.Join(f.hc, "term-"+addr+".json"), `{"address":"`+addr+`","state":"live","status":{"state":"idle"},"status_ms":`+nowMs()+`,"turn":1,"labels":{"first_message.sent":"false"}}`+"\n")
			f.dispatch()
			if f.runs() != 1 {
				t.Fatalf("二重に起動した: %v", f.runLines())
			}
			sent := f.read(filepath.Join(f.hc, "sent"))
			if strings.Count(sent, addr+"\t[dispatcher] 課題 `demo/"+rev+"`。") != 1 {
				t.Fatalf("同じ端末へレビュアーの最初のメッセージを送り直していない: %q", sent)
			}
			if !regexp.MustCompile("(?m)^先に `.*/skills/reviewer/SKILL.md` を読む。").MatchString(sent) {
				t.Fatalf("送り直した文がレビュアーの最初のメッセージでない: %q", sent)
			}
			if !contains(f.lines(filepath.Join(f.hc, "labels")), addr+" first_message.sent=") {
				t.Fatal("送り直したのにラベルを外していない")
			}
			// ラベルが外れたので、idle のままでももう送らない（外しそこねたときは控えの first が守る。first_test.go）
			f.write(filepath.Join(f.hc, "term-"+addr+".json"), `{"address":"`+addr+`","state":"live","status":{"state":"idle"},"status_ms":`+nowMs()+`,"turn":1,"labels":{}}`+"\n")
			f.dispatch()
			if n := strings.Count(f.read(filepath.Join(f.hc, "sent")), addr+"\t"); n != 1 {
				t.Fatalf("二度送った（%d 回）", n)
			}
			kids := 0
			for _, c := range f.list() {
				if c.Str("parent") == id {
					kids++
				}
			}
			if kids != 1 {
				t.Fatalf("レビュアーの課題を %d 件足した", kids)
			}
		})
	}
}

// 節 8: fetch の一時の失敗は控えで成功と分け、次の見回りで起動する（担当の端末のラベルが読めなければ herdr.space・herdr.tab を付けない）。
func TestDispatcherFetchRetry(t *testing.T) {
	f := newReviewloop(t)
	id := f.newIssue("fetch が一度落ちる", "auto")
	f.request(id)
	insteadOf := func(to, from string) {
		_ = exec.Command("git", "config", "--global", "--remove-section", "url.file://"+from).Run()
		f.git("", "config", "--global", "url.file://"+to+".insteadOf", "https://github.com/example/app")
	}
	nowhere := filepath.Join(t.TempDir(), "nowhere")
	insteadOf(nowhere, f.origin)
	f.dispatch()
	insteadOf(f.origin, nowhere)
	if r := f.reviewer(id); f.runs() != 0 || !strings.Contains(r.Failed, "fetch") {
		t.Fatalf("fetch に失敗したのに起動した・控えに失敗が無い: %+v %v", r, f.runLines())
	}
	f.dispatch()
	if r := f.reviewer(id); f.runs() != 1 || !r.Started {
		t.Fatalf("fetch が戻ったのに起動しない: %+v %s", r, f.log())
	}
	if runs := f.runLines(); strings.Contains(runs[0], "herdr.") {
		t.Fatalf("担当の端末のラベルが読めないのに herdr.space・herdr.tab を付けた: %s", runs[0])
	}
}

func contains(ss []string, s string) bool {
	for _, x := range ss {
		if x == s {
			return true
		}
	}
	return false
}

func nowMs() string { return strconv.FormatInt(time.Now().UnixMilli(), 10) }

// 節 5 の変種: 上限を超えて見送ったあと Chief of Staff が起き直し（端末が替わり）、review を書き直さずに review_rounds だけを
// 上げたら、起動はしないが黙って止まらず、照合で見送ったと控えて通知 report を1回だけ積む。review を書き直せば起動する。
func TestDispatcherOverLimitAfterRewake(t *testing.T) {
	f := newReviewloop(t)
	id := f.newIssue("上限のあとに起き直す", "person")
	f.request(id)
	f.dispatch()
	f.reviewBy(f.reviewerOf(id), `[]`)
	f.kanban("t5", "", "set", id, "review_rounds=1")
	f.request(id)
	f.dispatch()
	if r := f.reviewer(id); r.OverLimit != 1 || f.runs() != 1 {
		t.Fatalf("前提: 上限を超えた回を見送っていない: %+v %v", r, f.runLines())
	}
	f.dropPending(id, "report")
	f.kanban("", "", "config", "set", "chief_of_staff=t6")
	f.kanban("t6", "", "set", id, "review_rounds=2")
	f.dispatch()
	if r := f.reviewer(id); f.runs() != 1 || !r.Untrusted || !strings.Contains(r.Skipped, "最後に書いたのが Chief of Staff でない") {
		t.Fatalf("照合の外れた課題で起動した・照合で見送ったと控えない: %+v %v", r, f.runLines())
	}
	if f.pending(id, "report") == nil {
		t.Fatalf("上限を上げたのに見送った理由が Chief of Staff に届かない（黙って止まった）: %s", f.log())
	}
	f.dropPending(id, "report")
	f.dispatch()
	if f.pending(id, "report") != nil || f.runs() != 1 {
		t.Fatal("照合が外れたままの巡で、二度知らせた・起動した")
	}
	f.kanban("t6", "", "set", id, "review=on", "must_fix=major", "merge=person")
	f.dispatch()
	if f.runs() != 2 {
		t.Fatalf("新しい Chief of Staff が review を書き直したのに起動しない: %s", f.log())
	}
}
