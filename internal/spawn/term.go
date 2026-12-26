package spawn

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"time"
)

// 作り直し（herdr-core が自分の状態から端末を戻す）や core の起き直しのあと、端末は名前とラベルをそのままに、
// 中身が素のシェルに替わって live で戻ってくる。戻った端末は top-level の argv ごとシェルに替わる（P7 の実測: argv ["/bin/bash"]）。
// 起動した役の端末の top-level の argv は template の command（sh -c '… claude …'）のまま。
// ラベルと live だけでは「動いている」と言えないので、top-level の argv と、hc の agent の情報（status.app）で見分ける。

var Shells = map[string]bool{"sh": true, "bash": true, "zsh": true, "dash": true, "ash": true, "fish": true, "nu": true}

// BareShell は argv が引数の無いシェル（戻った端末の中身・オーナーが抜けたあと）か。sh -c '…' のような起動の途中は含めない。
func BareShell(argv []string) bool {
	return len(argv) == 1 && Shells[strings.TrimPrefix(filepath.Base(argv[0]), "-")]
}

// ShellArgv は argv が、command を渡していないシェル（素のシェルと、bash -l のような引数つきで戻ったシェル）か。役の端末の argv は
// template の command（sh -c '…'）なので当たらない。
func ShellArgv(argv []string) bool {
	return len(argv) > 0 && Shells[strings.TrimPrefix(filepath.Base(argv[0]), "-")] && (len(argv) == 1 || argv[1] != "-c")
}

// Resuming は argv が herdr-core の再開の途中に前に出るものか（ADR-0082 決めたこと 5）。herdr-core 0.1.23 は、
// 再開の合図を出した端末を、シェルの起動の指定（bash -lic '<台本>' … など）で起動し、そのシェルが再開の helper
// （<herdr-core> __resume <ファイル> …。argv の頭と名前が herdr-core）に替わり、helper が合図の command に替わる。前の2つを再開の途中と読む。
// 引数の無いシェル（素のシェルに戻った端末）は含めない。name は前に出ているプロセスの名前（hc get の foreground.name）。
// シェルの起動の指定と読むのは、名前もシェルのときだけにする。シェルを直に指す shebang の台本（#!/bin/bash の ./run）は、
// argv の頭がシェルでも名前が台本の名前になるので、オーナーが動かしているものとして再開の途中と読まない。
// herdr-core は shell から helper、helper から合図の command へ exec でつなぐので、再開の途中の名前はシェルか helper になる。
// 再開の helper は herdr-core の実行ファイル（current_exe）で、hc は herdr-core への symlink の名前。
// argv の頭と名前の両方がこれのときだけ helper と読む（2 語目が __resume のほかのプログラムは触らない）。
var resumeHelpers = map[string]bool{"herdr-core": true, "hc": true}

func Resuming(name string, argv []string) bool {
	switch {
	case len(argv) >= 3 && argv[1] == "__resume" && resumeHelpers[filepath.Base(argv[0])] && resumeHelpers[name]:
		return true
	case len(argv) >= 2 && Shells[strings.TrimPrefix(filepath.Base(argv[0]), "-")] && Shells[strings.TrimPrefix(name, "-")]:
		return true
	}
	return false
}

type Term struct {
	Address    string            `json:"address"`
	Name       string            `json:"name"`
	Cwd        string            `json:"cwd"`
	State      string            `json:"state"`
	Pid        int               `json:"pid"`
	Argv       []string          `json:"argv"`
	Labels     map[string]string `json:"labels"`
	Foreground *struct {
		Argv []string `json:"argv"`
		Name string   `json:"name"`
	} `json:"foreground"`
	Status *struct {
		App string `json:"app"`
	} `json:"status"`
}

// Agent は hc の agent の情報（status.app。エージェントの連携が報告する。報告が無ければ空）。
func (t *Term) Agent() string {
	if t.Status == nil {
		return ""
	}
	return t.Status.App
}

type Kind int

const (
	Unsure   Kind = iota // 動いているとも戻った端末とも言えない（片付けず、動いているとも数えない）
	Running              // Claude Code が動いている
	Restored             // 作り直しで中身が素のシェルに替わって戻った端末（片付けてよい）
)

// AgentApp は役の端末で動いているはずのもの（hc の agent の値）。
const AgentApp = "claude-code"

// ResumedLabel は、その場の再開で戻った Chief of Staff の端末に andon terminal resume が付けるラベルの名前（ADR-0082 決めたこと 7・12）。
// 値は葉の pid（端末の最初のプロセス。葉が起動行に替わっても同じ pid）。herdr-core が端末を戻してもラベルは消えないので、
// 値が今の最初のプロセスの pid（hc get の pid）と同じときだけ、その場で戻った端末と読む。
const ResumedLabel = "resumed"

// Kind は端末を見分ける。戻った端末は top-level の argv も前に出ているものも引数の無いシェル
// （役のラベルの付いた端末は Andon の持ち物で、オーナーがシェルとして使う場所ではない、と決めた。decisions.md §16）
// （top-level がシェルでも前に別のものが出ていれば、オーナーが中で何かしているとみて Unsure）。
// 動いているのは、top-level の argv がシェルでなく、hc の agent が Claude Code のとき。
// その場の再開で戻った端末（herdr-core が top-level の argv をシェルに替える）は、ラベル resumed の値が最初のプロセスの pid と同じで、
// agent が Claude Code なら動いていると読む（ADR-0082 決めたこと 12）。
// agent の情報が無い・別のもの・前に出ているものが取れないは Unsure。
func (t *Term) Kind() Kind {
	switch {
	case BareShell(t.Argv):
		switch {
		case t.Shell():
			return Restored
		case t.ResumedHere() && t.Agent() == AgentApp && t.Foreground != nil && len(t.Foreground.Argv) > 0:
			// 前に出ているものが取れて、引数の無いシェルでないときだけ（取れなければ Unsure。古い agent の報告で使わない）
			return Running
		}
		return Unsure
	case t.Agent() == AgentApp:
		return Running
	}
	return Unsure
}

// ResumedHere は、ラベル resumed の値が端末の最初のプロセスの pid と同じか（その場の再開で、今の最初のプロセスが戻した端末）。
func (t *Term) ResumedHere() bool {
	return t.Pid > 0 && t.Labels[ResumedLabel] == strconv.Itoa(t.Pid)
}

func (t *Term) Shell() bool { return t.Foreground != nil && BareShell(t.Foreground.Argv) }

func (t *Term) Describe() string {
	fg := "取れない"
	if t.Foreground != nil {
		fg = strings.Join(t.Foreground.Argv, " ")
	}
	agent := t.Agent()
	if agent == "" {
		agent = "無し"
	}
	return fmt.Sprintf("argv %s・前に %s・agent %s", strings.Join(t.Argv, " "), fg, agent)
}

var (
	SettleWait = 5 * time.Second
	settlePoll = 500 * time.Millisecond
)

// Look は hc get addr。見分け（Kind）が Unsure のあいだ（前に出ているものが取れない・起動の直後で agent の情報がまだ無い）は
// SettleWait まで読み直す。上限を過ぎても Unsure なら最後に読んだものを返す（呼び手は「確かめられない」として扱う）。
func Look(addr string) (*Term, error) {
	end := time.Now().Add(SettleWait)
	for {
		out, err := Output(nil, "", "hc", "get", addr, "--json")
		if err != nil {
			return nil, fmt.Errorf("hc get %s に失敗: %v", addr, err)
		}
		var t Term
		if err := json.Unmarshal([]byte(out), &t); err != nil {
			return nil, fmt.Errorf("hc get %s の返事が読めない: %v", addr, err)
		}
		if t.Kind() != Unsure || !time.Now().Before(end) {
			return &t, nil
		}
		time.Sleep(settlePoll)
	}
}

// Discard は端末を片付ける（keep を外して kill・rm。address で打つ）。中身がシェルに替わった役の端末に使う。
// シェルには打ち込まない（入力欄にオーナーの打ちかけがあれば、それに足して実行してしまう）。
func Discard(addr string) error { return DiscardWith("hc", addr) }

func DiscardWith(hc, addr string) error {
	for _, args := range [][]string{{"keep", addr, "--off"}, {"kill", addr}, {"rm", addr}} {
		if _, err := Output(nil, "", hc, args...); err != nil {
			return fmt.Errorf("hc %s に失敗: %v", strings.Join(args, " "), err)
		}
	}
	return nil
}

// Listed は hc ls の返事の端末1つ（ls の返事はラベルを持たない）。
type Listed struct {
	Address string `json:"address"`
	State   string `json:"state"`
	Turn    int    `json:"turn"`
}

// IssueTerminals は端末を課題で引く口。プロジェクト slug の課題 id の端末（ラベル project=<slug>・issue=<id>）を返す。
// 課題の id はプロジェクトをまたいで同じことがあるので、2つのラベルで絞る（hc ls --label は全部のラベルを持つ端末だけを返す）。
// all は終わった端末も含める。HC_TERMINAL_ID は渡さない（hc の子の扱いにしない）。
func IssueTerminals(slug, id string, all bool) ([]Listed, error) {
	args := []string{"ls"}
	if all {
		args = append(args, "--all")
	}
	c := exec.Command("hc", append(args, "--json", "--label", "project="+slug, "--label", "issue="+id)...)
	for _, e := range os.Environ() {
		if !strings.HasPrefix(e, "HC_TERMINAL_ID=") {
			c.Env = append(c.Env, e)
		}
	}
	out, err := c.Output()
	if err != nil {
		return nil, errors.New("hc ls に失敗")
	}
	var ls struct {
		Terminals []Listed `json:"terminals"`
	}
	if err := json.Unmarshal(out, &ls); err != nil {
		return nil, errors.New("hc ls の返事が読めない")
	}
	return ls.Terminals, nil
}
