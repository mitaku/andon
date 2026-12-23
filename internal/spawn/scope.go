package spawn

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"os/exec"
	"slices"
	"strings"
	"time"
)

// 端末の印 HC_SCOPE の読みと控え。印は hc が端末ごとに付け、端末の中で起動したプロセスが引き継ぐ。andon issue finish は、端末の番号と
// 印の組が合うプロセスを、端末が残したものとして止める（internal/issue の reap.go）。
//
// 終わった端末の印は pid の環境から読めないので、端末を起動した所（andon issue start と resume・andon design start・dispatcher の
// レビュアーの起動）が、起動のあとにラベル scope に控える（RecordScope）。課題の端末を起動する道を足すときも、同じに控える。

// ScopeLabel は、端末の HC_SCOPE を控える端末のラベルの名前。控えは印を空白で区切って並べる。起動のあと（RecordScope）と、
// 端末を止める前（andon issue resume・andon issue finish・使用量の上限のレビュアーの付け替え）に書く。
const ScopeLabel = "scope"

// Scopes は、端末の印を読んだ結果。List は控え（ラベル scope）と、生きている端末なら pid の環境の印を合わせたもの。
// Labeled は今の控えの値（控え直すかを決める）。Unread は、生きている端末の今の印を pid の環境から読めなかったこと
// （控えだけが List に在る）。
type Scopes struct {
	List    []string
	Labeled string
	Unread  bool
}

// ScopeWait は、印の読みと控えの hc を 1 回ごとに待つ上限。hc が返らないとき、dispatcher の見回りや finish をそこで止めない。検査が差し替える。
var ScopeWait = 30 * time.Second

func scopeHC(args ...string) ([]byte, []byte, error) {
	ctx, cancel := context.WithTimeout(context.Background(), ScopeWait)
	defer cancel()
	c := exec.CommandContext(ctx, "hc", args...)
	c.WaitDelay = time.Second
	var errb bytes.Buffer
	c.Stderr = &errb
	out, err := c.Output()
	return out, errb.Bytes(), err
}

// Joined は、控えに書く値（印を空白で並べたもの）。
func (s Scopes) Joined() string { return strings.Join(s.List, " ") }

// ReadScopes は、端末 addr の HC_SCOPE を読む。控え（ラベル scope）の印に、生きている端末なら hc get の pid の環境の印
// （pid の環境の HC_TERMINAL_ID が addr のときだけ）を足す。端末が起き直して印が変わっても、起動のときの控えを捨てない。
// pid の環境が読めなければ控えだけを返す。
// hc get が「無い」と答えた端末は空を返す。hc get が落ちた・返事が読めないときは誤りを返す（読めないものを空と読まない）。
func ReadScopes(addr string, live bool) (Scopes, error) {
	out, errb, err := scopeHC("get", addr, "--json")
	if err != nil {
		var e struct {
			Error struct {
				Kind string `json:"kind"`
			} `json:"error"`
		}
		if json.Unmarshal(bytes.TrimSpace(errb), &e) == nil && e.Error.Kind == "not_found" {
			return Scopes{}, nil
		}
		return Scopes{}, fmt.Errorf("hc get %s に失敗", addr)
	}
	var t struct {
		State  string            `json:"state"`
		Pid    int               `json:"pid"`
		Labels map[string]string `json:"labels"`
	}
	if json.Unmarshal(out, &t) != nil || t.State == "" {
		return Scopes{}, fmt.Errorf("hc get %s の返事が読めない", addr)
	}
	r := Scopes{List: strings.Fields(t.Labels[ScopeLabel]), Labeled: t.Labels[ScopeLabel]}
	if !live || t.State != "live" {
		return r, nil
	}
	var env map[string]string
	if t.Pid > 1 {
		env, _ = procEnv(t.Pid)
	}
	s := env["HC_SCOPE"]
	if env["HC_TERMINAL_ID"] != addr || s == "" || strings.ContainsAny(s, " \t\n") {
		r.Unread = true
		return r, nil
	}
	if !slices.Contains(r.List, s) {
		r.List = append(r.List, s)
	}
	return r, nil
}

// Label は、読んだ印が今の控えと違えば、端末 addr に控え直す。
func (s Scopes) Label(addr string) error {
	if len(s.List) == 0 || s.Joined() == s.Labeled {
		return nil
	}
	if _, _, err := scopeHC("label", addr, ScopeLabel+"="+s.Joined()); err != nil {
		return fmt.Errorf("hc label %s に失敗", addr)
	}
	return nil
}

// RecordScope は、端末 addr の今の HC_SCOPE を pid の環境から読み、ラベル scope の控えに足す（端末を起動したあとと、付け替える
// 前の端末を止める前に呼ぶ）。もう控えてあれば何もしない。
// 端末が finish の前に終わっても（担当が落ちた・resume や付け替えで替わった）、finish は控えから印を読み、その端末が
// 残したプロセスを止める。読めない・控えられないときは理由を返す（呼び手は UnrecordedScope で知らせ、起動を止めない。生きている
// うちに finish すれば、finish が pid の環境から読む）。
func RecordScope(addr string) error {
	if !ScopeSupported {
		return nil
	}
	s, err := ReadScopes(addr, true)
	if err != nil {
		return err
	}
	if s.Unread || len(s.List) == 0 {
		return fmt.Errorf("端末 %s の印（HC_SCOPE）を読めない", addr)
	}
	return s.Label(addr)
}

// UnrecordedScope は、RecordScope が控えられなかったわけを知らせる1行。
func UnrecordedScope(err error) string {
	return fmt.Sprintf("端末の印を控えられない（起動は続ける。端末が finish の前に終わると、その端末が残したプロセスを finish で止めない）: %v", err)
}

// EnvOf は /proc/<pid>/environ の中身（NUL で区切った KEY=VALUE）を読む。
func EnvOf(b []byte) map[string]string {
	env := map[string]string{}
	for _, kv := range strings.Split(string(b), "\x00") {
		if k, v, ok := strings.Cut(kv, "="); ok {
			env[k] = v
		}
	}
	return env
}
