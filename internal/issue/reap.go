package issue

import (
	"fmt"
	"os/exec"
	"strings"
	"time"

	"andon/internal/spawn"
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
//
// 終わった端末の印は pid の環境から読めないので、課題の端末を起動した所が起動のあとに印をラベル scope に控え（spawn.RecordScope）、
// resume とレビュアーの付け替え（internal/dispatcher の fallback）は替える前の端末を消さずに残す。finish は課題の端末を終わったものも
// 含めて引くので、前の世代の端末の印も控えから読み、その端末が残したプロセスを止める。止める先は、ラベルを引いた端末の番号と控えた印の組で、組の端末の番号は控えの中身からは取らない。

// reapWait は、止める合図を送ってから終わりを待つ長さ（TERM と KILL のそれぞれ）。検査が差し替える。
var reapWait = 3 * time.Second

// proc は、止めた・止められなかった・残したプロセスの1つ。
type proc struct {
	pid int
	cmd string
}

// termScope は、端末の印と、その印を持つプロセスが環境に持つはずの端末の番号。止めるのは、HC_SCOPE と HC_TERMINAL_ID の
// 両方が合うプロセスだけ（ラベルが書き換えられても、ほかの端末のプロセスは番号が違うので止めない）。
type termScope struct {
	addr, scope string
}

// retireShell は、素のシェルに替わった前の端末を、印を控えてから止める（keep を外して kill）。消さない（hc rm を打たない）。
// finish が終わった端末として引き、控えた印で、前の端末の中で起動したハーネスが残したプロセスを止める。
// 起動のときの控えに、シェルの pid の環境の印を足して控え直す（起き直して印が変わっても、起動のときの印を捨てない）。
// 印を読めない（控えも pid の環境の印も無い）か控え直せなければ、止めずに理由を返す（止めると今の印を読む口が無くなる）。
// 返すのは控えた印の並び。
func retireShell(addr string) (string, error) {
	r, err := spawn.ReadScopes(addr, true)
	if err != nil {
		return "", fmt.Errorf("%v（端末の印を読めないので、端末を止めない）", err)
	}
	// 控えも無く、pid の環境からも印を読めない（印が無い・番号が違う・pid が読めない）: 止めると前の端末が残したプロセスを
	// finish で止める口が無くなるので、止めずに理由を返す。片付けをしない所（Linux の外）は今までどおり止める
	if spawn.ScopeSupported && len(r.List) == 0 {
		return "", fmt.Errorf("端末 %s の印（HC_SCOPE）を控えからも pid の環境からも読めない（hc get %s --json の pid と、その環境の HC_SCOPE・HC_TERMINAL_ID で確かめる）。端末を止めない", addr, addr)
	}
	if err := r.Label(addr); err != nil {
		return "", fmt.Errorf("%v（端末の印を控えられないので、端末を止めない）", err)
	}
	for _, args := range [][]string{{"keep", addr, "--off"}, {"kill", addr}} {
		if err := exec.Command("hc", args...).Run(); err != nil {
			return r.Joined(), fmt.Errorf("hc %s に失敗", strings.Join(args, " "))
		}
	}
	return r.Joined(), nil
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
