// Package terminal は、Chief of Staff の端末を herdr-core のその場の再開で同じ端末のまま戻す葉を持つ（ADR-0082 決めたこと 6・7・11）。
//
//   - andon terminal arm: Chief of Staff の template の起動行の頭で打つ。親（端末の最初のプロセス）の pid で再開の合図を出す。
//     再開の command は <andon> terminal resume。
//   - andon terminal resume: herdr-core が端末を戻すときに起動する。今の template の行を読み、合図を出し直し、起動の記録を足し、
//     ラベル resumed に自分の pid を書いてから、その行に再開の文を足した command に替わる（exec）。
//   - andon terminal session: Claude Code の SessionStart のフックが打つ。Chief of Staff の端末でだけ、今のセッションの id を
//     端末のラベル session に書く。
//
// どの葉も、自分の端末（HC_TERMINAL_ID）のラベルが role=chief-of-staff のときだけ働く。
package terminal

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"strconv"
	"syscall"

	"andon/internal/chiefofstaff"
	"andon/internal/dispatcher"
	"andon/internal/launch"
	"andon/internal/ledger"
	"andon/internal/spawn"
)

const (
	ArmUsage = "usage: andon terminal arm\n" +
		"Chief of Staff の template の起動行の頭で打つ。自分の端末のラベルが role=chief-of-staff なら、親（端末の最初のプロセス）の pid で\n" +
		"herdr-core に再開の合図を出す（再開の command は <andon> terminal resume、作業フォルダは今の作業フォルダ）。\n" +
		"ほかの端末・hc の端末の外・OSC7577_TOKEN の無い端末では何も書かない。合図を出せなくても終了コードは 0（起動を止めない）。\n"
	ResumeUsage = "usage: andon terminal resume\n" +
		"herdr-core がその場の再開で起動する（合図の command。オーナーは打たない）。自分の端末のラベルが role=chief-of-staff でなければ 1。\n" +
		"ラベル session のセッションの記録があれば template chief-of-staff-resume の行で、無ければ新しい id をラベルに書いて template\n" +
		"chief-of-staff の行で、再開の文を最後の引数に足して起動する。その前に合図を出し直し、起動の記録（resume か fresh）を足し、\n" +
		"ラベル resumed に自分の pid を書く。途中で失敗したら 1（端末は終わるか素のシェルになり、andon open で戻す）。\n"
	SessionUsage = "usage: andon terminal session < hook.json\n" +
		"Claude Code の SessionStart のフックが打つ。自分の端末のラベルが role=chief-of-staff なら、入力の session_id を端末のラベル session に書く。\n" +
		"ほかの端末では何もしない。標準出力には何も出さず、いつも終了コード 0。\n"
)

// ResumeText は、その場で戻った Chief of Staff に起動の引数で渡す再開の文（ADR-0082 決めたこと 10）。
var ResumeText = spawn.Mark(spawn.FromResume, "Chief of Staff の続き。セルか herdr-core が起き直し、同じ端末で起動し直した。"+
	"これはオーナーの依頼ではない。オーナーを待たずに、手引き wake.md の「起動したら1回」をする。")

// 検査が差し替える口。
var (
	execFn = syscall.Exec
	shell  = "/bin/sh"
	ppid   = os.Getppid
	selfID = os.Getpid
)

func usage(args []string, text string, stderr io.Writer) bool {
	if len(args) > 0 {
		fmt.Fprint(stderr, text)
		return false
	}
	return true
}

// self は自分の端末（HC_TERMINAL_ID）を hc get で読む。Chief of Staff の端末でなければ ok は false。
func self() (addr string, t *spawn.Term, ok bool, err error) {
	addr = os.Getenv("HC_TERMINAL_ID")
	if addr == "" {
		return "", nil, false, errors.New("hc の端末の外（HC_TERMINAL_ID が無い）")
	}
	out, err := spawn.Output(nil, "", "hc", "get", addr, "--json")
	if err != nil {
		return addr, nil, false, fmt.Errorf("hc get %s に失敗: %v", addr, err)
	}
	t = &spawn.Term{}
	if err := json.Unmarshal([]byte(out), t); err != nil {
		return addr, nil, false, fmt.Errorf("hc get %s の返事が読めない: %v", addr, err)
	}
	return addr, t, t.Labels["role"] == chiefofstaff.Profile, nil
}

func resumeArgv() []string { return []string{dispatcher.ResumeHead(), "terminal", "resume"} }

// Arm は andon terminal arm。
func Arm(args []string, _ io.Reader, _, stderr io.Writer) int {
	if !usage(args, ArmUsage, stderr) {
		return 2
	}
	if os.Getenv("HC_TERMINAL_ID") == "" || os.Getenv(spawn.ResumeKeyEnv) == "" {
		return 0
	}
	_, _, ok, err := self()
	if err != nil {
		fmt.Fprintf(stderr, "andon terminal arm: 再開の合図を出さない: %v\n", err)
		return 0
	}
	if !ok {
		return 0
	}
	cwd, err := os.Getwd()
	if err == nil {
		err = spawn.ArmResume(ppid(), resumeArgv(), cwd)
	}
	if err != nil {
		fmt.Fprintf(stderr, "andon terminal arm: 再開の合図を出せなかった（端末を失ったら andon open で戻す）: %v\n", err)
	}
	return 0
}

// Resume は andon terminal resume。
func Resume(args []string, _ io.Reader, _, stderr io.Writer) int {
	if !usage(args, ResumeUsage, stderr) {
		return 2
	}
	die := func(format string, a ...any) int {
		fmt.Fprintf(stderr, "andon terminal resume: "+format+"\n", a...)
		return 1
	}
	addr, t, ok, err := self()
	if err != nil {
		return die("%v", err)
	}
	if !ok {
		return die("%s は Chief of Staff の端末でない（ラベル role=%s）", addr, t.Labels["role"])
	}
	cwd, err := os.Getwd()
	if err != nil {
		return die("作業フォルダが分からない: %v", err)
	}
	root, err := spawn.OutputIn(cwd, nil, "", ledger.CLI, "root")
	if err != nil || root == "" {
		return die("kanban が見つからない（%s）", cwd)
	}
	l := ledger.At(root)

	// 続きから戻すのは、ラベル session の id のセッションの記録があり、template chief-of-staff-resume があるときだけ
	how, template, session := launch.LaunchResume, chiefofstaff.Profile+"-resume", t.Labels[spawn.SessionLabel]
	var command string
	found := false
	if spawn.SessionRe.MatchString(session) {
		// UUID の形のときだけ探す（形の崩れた session は、探さずに新しい会話にする）
		if _, found, err = spawn.ClaudeRecord(session); err != nil {
			return die("セッションの記録の置き場を探せない（続きから戻せるかが分からない）: %v", err)
		}
	}
	if !found {
		how = launch.LaunchFresh
	} else if c, found, err := spawn.TemplateCommand(template); err != nil {
		return die("%v", err)
	} else if !found {
		fmt.Fprintf(stderr, "andon terminal resume: template %s が無いので、新しい会話で起動する\n", template)
		how = launch.LaunchFresh
	} else {
		command = c
	}
	if how == launch.LaunchFresh {
		template, session = chiefofstaff.Profile, spawn.NewSession()
		c, found, err := spawn.TemplateCommand(template)
		if err != nil {
			return die("%v", err)
		}
		if !found {
			return die("プロファイル %s の template が無い（hc templates で確かめる）", template)
		}
		command = c
		if _, err := spawn.Output(nil, "", "hc", "label", addr, spawn.SessionLabel+"="+session); err != nil {
			return die("hc label %s %s= に失敗: %v", addr, spawn.SessionLabel, err)
		}
	}

	// 合図を出し直す（出さないと、2 回目に失ったときは素のシェルに戻る）。出せなくても起動は続ける
	if err := spawn.ArmResume(selfID(), resumeArgv(), cwd); err != nil {
		fmt.Fprintf(stderr, "andon terminal resume: 再開の合図を出し直せなかった（起動は続ける）: %v\n", err)
	}
	rec := launch.Gather(launch.Spec{Role: launch.RoleChiefOfStaff, Launch: how, Profile: chiefofstaff.Profile, Template: template,
		Command: &command, Session: session, Brand: ledger.Brand(chiefofstaff.Profile)})
	rec.Terminal = addr
	if err := launch.Append(launch.ChiefOfStaffPath(l.Dir), rec); err != nil {
		fmt.Fprintf(stderr, "andon terminal resume: 起動の記録を書けない（起動は続ける）: %v\n", err)
	}
	pid := selfID()
	if _, err := spawn.Output(nil, "", "hc", "label", addr, spawn.ResumedLabel+"="+strconv.Itoa(pid)); err != nil {
		return die("hc label %s %s= に失敗: %v", addr, spawn.ResumedLabel, err)
	}

	text := ResumeText
	if how == launch.LaunchFresh {
		text = spawn.WithBody(chiefofstaff.Profile, chiefofstaff.FirstMessage(l.Slug, l.Dir)) + "\n\n" + ResumeText
	}
	// 起動行の最後に、再開の文を 1 語として足す（ADR-0082 決めたこと 10）
	err = execFn(shell, []string{"sh", "-c", command + ` "$1"`, "sh", text}, os.Environ())
	return die("%s に替われない: %v", shell, err)
}

// Session は andon terminal session（SessionStart のフック）。
func Session(args []string, stdin io.Reader, _, stderr io.Writer) int {
	if len(args) > 0 {
		fmt.Fprint(stderr, SessionUsage)
		return 0
	}
	if os.Getenv("HC_TERMINAL_ID") == "" {
		return 0
	}
	var in struct {
		SessionID string `json:"session_id"`
	}
	if err := json.NewDecoder(stdin).Decode(&in); err != nil {
		fmt.Fprintf(stderr, "andon terminal session: フックの入力が読めない: %v\n", err)
		return 0
	}
	addr, t, ok, err := self()
	switch {
	case err != nil:
		fmt.Fprintf(stderr, "andon terminal session: %v\n", err)
		return 0
	case !ok:
		return 0
	case !spawn.SessionRe.MatchString(in.SessionID):
		fmt.Fprintf(stderr, "andon terminal session: session_id が UUID でない: %q\n", in.SessionID)
		return 0
	case t.Labels[spawn.SessionLabel] == in.SessionID:
		return 0
	}
	if _, err := spawn.Output(nil, "", "hc", "label", addr, spawn.SessionLabel+"="+in.SessionID); err != nil {
		fmt.Fprintf(stderr, "andon terminal session: hc label %s に失敗: %v\n", addr, err)
	}
	return 0
}
