package gate

import (
	"encoding/json"
	"errors"
	"fmt"
	"net/url"
	"strings"

	"andon/internal/tools"
)

// 仕組みが働く repo（ADR-0068 決めたこと 4）: 既定の branch の ruleset が、base の最新（strict_required_status_checks_policy）と
// 印 andon/gate の両方を必須の check として求め、条件表のマージの方式が rebase でない repo。そこでは遅れた PR のマージを GitHub が断り、
// 取り込んだ head を gate が判定し直すまで GitHub がマージしないので、gate は古い base を差し戻しの理由にしない（決めたこと 5）。
// 条件表にキーは足さず、gate と dispatcher が GitHub から毎回読む。gate の判定は、読めないときを働かない repo として扱う。
// dispatcher の回し直し（internal/issue/merge.go の guardLost）は、読めない巡を働かない repo と読まず、次の巡で聞き直す。

// rulesPerPage は ruleset の規則を 1 ページで読む数。これだけ返れば、規則が切れているかもしれない（読めないとして扱う）。
const rulesPerPage = 100

// Rules は、既定の branch に効く ruleset の規則（`gh api repos/<owner>/<repo>/rules/branches/<branch>`）から読んだもの。
type Rules struct {
	Strict       bool     // どれかの required_status_checks の規則が base の最新を求める
	GateRequired bool     // どれかの required_status_checks の規則が印 andon/gate を必須にしている
	Required     []string // 必須の check の名前（列は、既定の branch の先頭でこれが落ちている間、取り込みを打たない。ADR-0068 決めたこと 7）
}

// ParseRules は rules/branches の応答を読む（純粋関数）。配列でない・規則の数が 1 ページの上限に届いた（切れているかもしれない）・
// required_status_checks の規則の parameters が読めないときは誤り（呼び手は読めないとして扱う。ReadReserve の Read が偽）。
func ParseRules(b []byte) (Rules, error) {
	var rules []struct {
		Type       string          `json:"type"`
		Parameters json.RawMessage `json:"parameters"`
	}
	if json.Unmarshal(b, &rules) != nil || rules == nil {
		return Rules{}, errors.New("ruleset の規則が読めない（配列でない）")
	}
	if len(rules) >= rulesPerPage {
		return Rules{}, fmt.Errorf("ruleset の規則が %d 件以上あり、読み切れない", rulesPerPage)
	}
	var r Rules
	for _, rule := range rules {
		if rule.Type != "required_status_checks" {
			continue
		}
		var p struct {
			Strict *bool `json:"strict_required_status_checks_policy"`
			Checks *[]struct {
				Context string `json:"context"`
			} `json:"required_status_checks"`
		}
		if json.Unmarshal(rule.Parameters, &p) != nil || p.Strict == nil || p.Checks == nil {
			return Rules{}, errors.New("ruleset の required_status_checks の規則が読めない")
		}
		r.Strict = r.Strict || *p.Strict
		for _, c := range *p.Checks {
			r.GateRequired = r.GateRequired || c.Context == GateContext
			r.Required = append(r.Required, c.Context)
		}
	}
	return r, nil
}

// ReserveUpdate は、読んだ規則と条件表のマージの方式から、仕組みが働く repo かを決める（純粋関数）。
// 働かないときは why に理由の 1 行を返す。
func ReserveUpdate(r Rules, merge string) (works bool, why string) {
	switch {
	case !r.Strict && !r.GateRequired:
		return false, "ruleset が base の最新も印 " + GateContext + " も求めていない"
	case !r.Strict:
		return false, "ruleset が base の最新を求めていない"
	case !r.GateRequired:
		return false, "ruleset が印 " + GateContext + " を必須にしていない"
	case merge == "rebase":
		return false, "条件表のマージの方式が rebase"
	}
	return true, ""
}

// Reserve は、仕組みが働く repo かを GitHub から読んだ結果。
type Reserve struct {
	Works    bool     // 仕組みが働く repo
	Read     bool     // 既定の branch と ruleset の規則を読めた。偽なら Works も偽で、Why は読めない理由
	Why      string   // 働かないときの理由の 1 行
	Required []string // 必須の check の名前（読めたときだけ）
}

// ReadReserve は、repo slug（owner/repo）の既定の branch の ruleset を GitHub から読み、仕組みが働く repo かを返す。
// 読めない（権限・404・形が違う・規則が 1 ページの上限に届いた）ときは Read が偽の結果を返す（誤りではない）。誤りを返すのは
// gh の上限（rate limit）だけで、呼び手は判定せずに次の巡で読み直す（上限の間に働かない repo と読んで担当へ差し戻さない）。
func ReadReserve(slug, branch, merge string) (Reserve, error) {
	b, err := gh("api", "repos/"+slug+"/rules/branches/"+url.PathEscape(branch)+fmt.Sprintf("?per_page=%d", rulesPerPage))
	if err != nil {
		if RateLimited(err) {
			return Reserve{}, err
		}
		return Reserve{Why: "ruleset が読めない: " + firstLine(err.Error())}, nil
	}
	r, err := ParseRules(b)
	if err != nil {
		return Reserve{Why: err.Error()}, nil
	}
	works, why := ReserveUpdate(r, merge)
	return Reserve{Works: works, Read: true, Why: why, Required: r.Required}, nil
}

// RepoReserve は、既定の branch の名前を GitHub から読んでから ReadReserve する（既定の branch をまだ読んでいない呼び手。
// dispatcher の回し直しと andon issue impact）。既定の branch が読めないときも Read が偽の結果を返す。
func RepoReserve(slug, merge string) (Reserve, error) {
	b, err := gh("api", "repos/"+slug, "--jq", ".default_branch")
	if err != nil {
		if RateLimited(err) {
			return Reserve{}, err
		}
		return Reserve{Why: "既定の branch が読めない: " + firstLine(err.Error())}, nil
	}
	branch := strings.TrimSpace(string(b))
	if branch == "" {
		return Reserve{Why: "既定の branch が読めない"}, nil
	}
	return ReadReserve(slug, branch, merge)
}

// ReadReserveUpdate は ReadReserve の、読めないときを働かない repo として false と理由で返す形（gate の判定。ADR-0068 決めたこと 4）。
func ReadReserveUpdate(slug, branch, merge string) (bool, string, error) {
	r, err := ReadReserve(slug, branch, merge)
	return r.Works, r.Why, err
}

// RepoReserveUpdate は RepoReserve の、読めないときを働かない repo として false と理由で返す形（andon issue impact の reserve_update）。
// 読めないことと働かないことを分けたい呼び手（dispatcher の回し直し）は RepoReserve を読む。
func RepoReserveUpdate(slug, merge string) (bool, string, error) {
	r, err := RepoReserve(slug, merge)
	return r.Works, r.Why, err
}

// ErrRateLimited は、gh が上限（rate limit）で落ちたことを表す誤り。gh の失敗の文を読んで上限かを決めるのは、gh を打った所で
// 誤りを作る GHFailed の 1 か所だけで、呼び手は errors.Is（RateLimited）で見分ける（ADR-0034 決めたこと 9 の gate の落ち方）。
var ErrRateLimited = errors.New("gh の上限（rate limit）")

// GHError は gh の失敗。Error の文は「gh <command>: <終了の誤り> <gh の出力>」で、前と同じ形。
type GHError struct {
	Cmd     string // 打った command の頭（pr view など）
	Err     error  // exec の誤り（終了コード）
	Out     string // gh が stderr に出した文（文に残す分）
	Limited bool   // gh の上限で落ちた
}

func (e *GHError) Error() string { return fmt.Sprintf("gh %s: %v %s", e.Cmd, e.Err, e.Out) }

func (e *GHError) Unwrap() error { return e.Err }

// Is は、上限で落ちた gh の失敗を ErrRateLimited と同じと答える。
func (e *GHError) Is(target error) bool { return target == ErrRateLimited && e.Limited }

// GHFailed は、gh の失敗の誤りを作る。上限で落ちたかは、gh が stderr に出した文の全体（stderr）で決める。gh は上限を終了コードで
// 分けず、文でしか言わないので、ここが文を読む唯一の所。文に残すのは out（呼び手が切った分）。
func GHFailed(cmd string, err error, stderr, out string) error {
	return &GHError{Cmd: cmd, Err: err, Out: out, Limited: strings.Contains(strings.ToLower(stderr), "rate limit")}
}

// RateLimited は誤りが上限（rate limit）によるものか（誤りの鎖に gh の ErrRateLimited か、検査の前の mise install の
// tools.ErrRateLimited があるか）。どちらも gate の待ちにする（一時の上限でオーナーへの問いにしない）。
func RateLimited(err error) bool {
	return errors.Is(err, ErrRateLimited) || errors.Is(err, tools.ErrRateLimited)
}

func firstLine(s string) string {
	s, _, _ = strings.Cut(strings.TrimSpace(s), "\n")
	return s
}
