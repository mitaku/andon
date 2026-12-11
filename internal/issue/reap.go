package issue

import (
	"encoding/json"
	"fmt"
	"os/exec"
	"strings"
	"time"
)

// 端末が残したプロセスの片付け。herdr-core 0.1.19 から、hc kill は端末の program と前面の job だけを止め、setsid や nohup で
// 切り離したプロセスを掃かない。Claude Code の Bash の道具はシェルを自分のセッションで起動するので、担当が裏で起動した
// 開発サーバーは、finish が端末を閉じたあとも残ってポートを掴む。
//
// 端末に結びつく印は、端末の program の環境にある HC_SCOPE（hc が端末ごとに付ける、端末の中で起動したプロセスが引き継ぐ値）で、
// 止める前に端末の pid の環境から読む。HC_SCOPE が同じで、同じユーザーのプロセスだけを止める。端末の番号（HC_TERMINAL_ID）は
// 別の core（検査が起動する core など）でも同じ値になりうるので使わない。worktree か課題のフォルダを cwd にしていても、
// 端末に結びつかないプロセス（オーナーのシェルなど）は止めず、出力に名前だけを残す。端末から手放すセル全体の常駐
// （受け口・tray・portless）と mise install は、起動するときに HC_SCOPE を外すので止めない（otel.WithoutScope）。

// reapWait は、止める合図を送ってから終わりを待つ長さ（TERM と KILL のそれぞれ）。検査が差し替える。
var reapWait = 3 * time.Second

// proc は、止めた・止められなかった・残したプロセスの1つ。
type proc struct {
	pid int
	cmd string
}

// scopeLabel は、finish が端末の HC_SCOPE を控える端末のラベルの名前。止めたあと消す前に落ちて打ち直したとき、
// 終わった端末の印をここから読み直す。
const scopeLabel = "scope"

// termScope は、端末の印と、その印を持つプロセスが環境に持つはずの端末の番号。止めるのは、HC_SCOPE と HC_TERMINAL_ID の
// 両方が合うプロセスだけ（ラベルが書き換えられても、ほかの端末のプロセスは番号が違うので止めない）。
type termScope struct {
	addr, scope string
}

// terminalScope は、端末 addr の HC_SCOPE を読む。生きている端末は hc get の pid の環境から読み（pid の環境の HC_TERMINAL_ID が
// addr でなければ空）、読めたらラベル scopeLabel に控える。生きていない端末は、前の finish が控えたラベルから読む。
// 読めなければ空を返し、何も止めない。
func terminalScope(addr string, live bool) string {
	out, err := exec.Command("hc", "get", addr, "--json").Output()
	if err != nil {
		return ""
	}
	var t struct {
		State  string            `json:"state"`
		Pid    int               `json:"pid"`
		Labels map[string]string `json:"labels"`
	}
	if json.Unmarshal(out, &t) != nil {
		return ""
	}
	if !live || t.State != "live" {
		return t.Labels[scopeLabel]
	}
	if t.Pid <= 1 {
		return ""
	}
	env, ok := procEnv(t.Pid)
	if !ok || env["HC_TERMINAL_ID"] != addr {
		return ""
	}
	s := env["HC_SCOPE"]
	if s != "" {
		// 控えられなくても止めるのは続ける（打ち直しで読み直せないだけ）
		exec.Command("hc", "label", addr, scopeLabel+"="+s).Run() //nolint:errcheck // 控えは打ち直しのためだけ
	}
	return s
}

// within は、cwd が roots のどれかか、その下か。
func within(cwd string, roots []string) bool {
	for _, r := range roots {
		if r != "" && (cwd == r || strings.HasPrefix(cwd, strings.TrimSuffix(r, "/")+"/")) {
			return true
		}
	}
	return false
}

// envOf は /proc/<pid>/environ の中身（NUL で区切った KEY=VALUE）を読む。
func envOf(b []byte) map[string]string {
	env := map[string]string{}
	for _, kv := range strings.Split(string(b), "\x00") {
		if k, v, ok := strings.Cut(kv, "="); ok {
			env[k] = v
		}
	}
	return env
}

// cmdOf は /proc/<pid>/cmdline の中身を、出力の1行に収まる長さの文にする。
func cmdOf(b []byte) string {
	s := strings.TrimSpace(strings.ReplaceAll(string(b), "\x00", " "))
	if r := []rune(s); len(r) > 60 {
		s = string(r[:60]) + "…"
	}
	return s
}

// reapNote は、片付けの出力に足す文。何も無ければ空。
func reapNote(stopped, failed, left []proc, unread string) string {
	list := func(ps []proc) string {
		var s []string
		for _, p := range ps {
			s = append(s, fmt.Sprintf("pid %d（%s）", p.pid, p.cmd))
		}
		return strings.Join(s, "、")
	}
	note := ""
	if unread != "" {
		note += " 端末が残したプロセスを確かめられなかった（" + unread + "）。"
	}
	if len(stopped) > 0 {
		note += " 端末が残したプロセスを止めた: " + list(stopped) + "。"
	}
	if len(failed) > 0 {
		note += " 端末が残したプロセスを止められなかった: " + list(failed) + "。"
	}
	if len(left) > 0 {
		note += " worktree か課題のフォルダで動くが、課題の端末に結びつかないので止めずに残した: " + list(left) + "。"
	}
	return note
}
