package issue

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"os/exec"
	"strings"
	"time"

	"andon/internal/gate"
)

// checks は担当が PR の checks の終わりを 1 回の呼び出しで待つ口（worker skill §3 の 4）。
// gh pr checks --watch と hc wait は終わりの前に返ることがある（checks がまだ出ない・hc wait の途中の返り）ので、
// 終わったと言えるまで自分で読み直し、結果を 1 行と終了コードで返す。読むだけで何も書かない。
//   - PR の head が worktree の HEAD と違う間は待つ（push の直後は GitHub の PR の head が古いまま残る）。
//   - checks の数え方は gate と同じ（gate.SummarizeChecks。gate 自身の印 andon/gate は数えない。同じ check は最新だけ）。
//   - PR の head が HEAD に追いついてから checksAppear の間は「通った」と「checks が無い」を言わない。push の直後は checks が
//     全部はまだ出ず、先に出た checks だけで通ったと読む誤りと、まだ出ないのを無いと読む誤りを防ぐ。待ち始めからでなく追いついて
//     から数えるのは、head が遅れて追いついた直後の checks がまだ出揃っていないから。落ちたはすぐ言う。

const (
	exitChecksNone    = 3 // checks が無い
	exitChecksTimeout = 4 // 待つ上限を過ぎた
	exitChecksUnread  = 5 // PR が読めない・開いていない・head が HEAD に追いつかない
)

// checksAppear・checksEvery・checksTries は、checks が出るのを待つ長さ・読み直す間隔・続けて読めないのを許す回数（検査は短くする）。
var (
	checksAppear = 90 * time.Second
	checksEvery  = 15 * time.Second
	checksTries  = 5
)

// checksView は gh pr view で読む PR の状態。
type checksView struct {
	State  string           `json:"state"`
	Head   string           `json:"headRefOid"`
	Rollup []gate.CheckItem `json:"statusCheckRollup"`
}

// checksWait は待ちの 1 回分。view・now・sleep は検査が差し替える。
type checksWait struct {
	view   func() (checksView, error)
	head   string // worktree の HEAD
	now    func() time.Time
	sleep  func(time.Duration)
	appear time.Duration
	every  time.Duration
	limit  time.Duration
	tries  int
}

// exitCode は終了コードを持つ誤り（leaf が理由を出してその終了コードで返す）。
type exitCode struct {
	code int
	msg  string
}

func (e exitCode) Error() string { return e.msg }

// run は checks が終わるまで読み直し、終了コードと結果の 1 行を返す。
func (w checksWait) run() (int, string) {
	start := w.now()
	fails := 0
	var caught time.Time // PR の head が HEAD に追いついた時（追いついていなければ零）
	for {
		v, err := w.view()
		now := w.now()
		since := now.Sub(start)
		switch {
		case err != nil:
		case v.Head != w.head:
			caught = time.Time{} // 追いついたあとで head が離れたら（push し直したなど）、追いつき直してから数え直す
		case caught.IsZero():
			caught = now
		}
		settled := time.Duration(0)
		if !caught.IsZero() {
			settled = now.Sub(caught)
		}
		if err != nil {
			if fails++; fails >= w.tries {
				return exitChecksUnread, fmt.Sprintf("PR が読めない（%d 回続けて）: %v", fails, err)
			}
		} else {
			fails = 0
			if code, line, done := w.judge(v, since, settled); done {
				return code, line
			}
		}
		if since >= w.limit {
			return exitChecksTimeout, fmt.Sprintf("%s 待ってもまだ終わらない%s。読み直すなら打ち直す", w.limit, w.pending(v, err))
		}
		w.sleep(w.every)
	}
}

// judge は 1 回の読みで終わったと言えるか。since は待ち始めから、settled は PR の head が HEAD に追いついてからの時間。
func (w checksWait) judge(v checksView, since, settled time.Duration) (int, string, bool) {
	switch v.State {
	case "OPEN":
	case "":
		return exitChecksUnread, "PR の state が読めない", true
	default:
		return exitChecksUnread, fmt.Sprintf("PR は %s で、開いていない", v.State), true
	}
	if v.Head != w.head {
		if since >= w.appear {
			return exitChecksUnread, fmt.Sprintf("PR の head %s が worktree の HEAD %s に追いつかない（push したか、待ち始めたあとに HEAD を進めたかを確かめる。進めたなら打ち直す）", shortSHA(v.Head), shortSHA(w.head)), true
		}
		return 0, "", false
	}
	g := gate.SummarizeChecks(v.Rollup)
	names := strings.Join(g.Names, "・")
	switch g.State {
	case "failure":
		return 1, fmt.Sprintf("落ちた（%s）。commit %s", names, shortSHA(w.head)), true
	case "unknown":
		return 1, fmt.Sprintf("通ったと言えない状態の checks がある（%s）。commit %s", names, shortSHA(w.head)), true
	case "success":
		if settled >= w.appear {
			return 0, fmt.Sprintf("通った（%s）。commit %s", names, shortSHA(w.head)), true
		}
	case "none":
		if settled >= w.appear {
			return exitChecksNone, fmt.Sprintf("checks が無い（%s 待っても 1 つも出なかった）。commit %s", w.appear, shortSHA(w.head)), true
		}
	}
	return 0, "", false
}

// pending は上限を過ぎたときに添える、まだ終わっていない checks の名前。
func (w checksWait) pending(v checksView, err error) string {
	if err != nil || v.Head != w.head {
		return ""
	}
	if g := gate.SummarizeChecks(v.Rollup); g.State == "pending" {
		return "（" + strings.Join(g.Names, "・") + "）"
	}
	return ""
}

func shortSHA(sha string) string {
	if sha == "" {
		return "（空）"
	}
	return short12(sha)
}

// viewChecks は gh pr view で PR の state・head・checks を読む。
func viewChecks(pr string) (checksView, error) {
	var errb bytes.Buffer
	cmd := exec.Command("gh", "pr", "view", pr, "--json", "state,headRefOid,statusCheckRollup")
	cmd.Stderr = &errb
	out, err := cmd.Output()
	if err != nil {
		return checksView{}, fmt.Errorf("gh pr view: %v %s", err, firstLine(errb.String()))
	}
	var v checksView
	if err := json.Unmarshal(out, &v); err != nil {
		return checksView{}, fmt.Errorf("gh pr view の返事が読めない: %v", err)
	}
	return v, nil
}

func (c *ctx) checks(stdout io.Writer, limit time.Duration) error {
	if !c.hasRepo() {
		return exitCode{exitChecksUnread, "repo の無い課題には PR が無い"}
	}
	r, err := c.previous()
	if err != nil {
		return exitCode{exitChecksUnread, err.Error()}
	}
	if r == nil || r.PR == "" {
		return exitCode{exitChecksUnread, "report.json に pr が無い（andon issue report --pr <url> で書いてから打つ）"}
	}
	head, err := c.head()
	if err != nil {
		return exitCode{exitChecksUnread, err.Error()}
	}
	code, line := newChecksWait(func() (checksView, error) { return viewChecks(r.PR) }, head, limit, time.Now, time.Sleep).run()
	fmt.Fprintf(stdout, "%s checks: %s\n", c.id, line)
	if code != 0 {
		return exitCode{code, ""}
	}
	return nil
}

// newChecksWait は既定の間隔で待ちを組む。上限が出揃いの待ち（checksAppear）より短ければ、出揃いの待ちを上限で切る
// （切らないと、通った PR も checks の無い repo も上限を過ぎたで返る）。
func newChecksWait(view func() (checksView, error), head string, limit time.Duration, now func() time.Time, sleep func(time.Duration)) checksWait {
	return checksWait{view: view, head: head, now: now, sleep: sleep,
		appear: min(checksAppear, limit), every: checksEvery, limit: limit, tries: checksTries}
}

// parseChecksArgs は --timeout <分> を読む（既定 60 分）。
func parseChecksArgs(rest []string) (time.Duration, error) {
	limit := 60 * time.Minute
	switch {
	case len(rest) == 0:
	case len(rest) == 2 && rest[0] == "--timeout":
		var m int
		if _, err := fmt.Sscanf(rest[1], "%d", &m); err != nil || m < 1 || fmt.Sprint(m) != rest[1] {
			return 0, errUsage
		}
		limit = time.Duration(m) * time.Minute
	default:
		return 0, errUsage
	}
	return limit, nil
}
