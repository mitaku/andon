package issue

import (
	"fmt"
	"io"
	"regexp"
	"slices"
	"strings"

	"andon/internal/ledger"
	"andon/internal/signal"
)

// 信号から切る課題（playbooks/cut.md の「signal の通知を受けたら」の 2）。andon issue create --signal <key> は、
// 信号の記録（contract.md §15）にある key だけを受け、課題の links に信号の url と key（と --link の URL）を書く。
// トリアージは links の url か key で「課題に切られた」を照らし、github-ci の url は run ごとに変わるので key が要る。
// --signal の課題の依頼書には「再現:」の行（失敗を再現する command と、失敗を期待する記録）を求める。
// --signal を渡さずに、依頼書が active な now の信号を指していれば断る（key を書き忘れた信号の課題）。
// 依頼書がどの信号も指さない課題（信号でない課題）は、今までどおり足す。

var (
	// reproRe は依頼書の「再現:」の行。失敗を期待する記録（--expect fail）を書いた行だけを数える
	reproRe = regexp.MustCompile(`(?m)^再現[:：].*--expect fail.*$`)
	// reproTemplate は雛形の書きかけ（playbooks/brief.md の「信号の課題の雛形」の置き字）
	reproTemplate = "<失敗を再現する command>"
	// wordChar は、指した値の前後に続くと別の値になる字（URL の最後の段や key の名前の続き）
	wordChar = regexp.MustCompile(`[A-Za-z0-9_-]`)
	// runRe は github-ci の run の URL の数字の部分
	runRe = regexp.MustCompile(`^[0-9]+`)
)

// hasRepro は依頼書に、中身を書いた「再現:」の行があるか。
func hasRepro(text string) bool {
	for _, l := range reproRe.FindAllString(text, -1) {
		if !strings.Contains(l, reproTemplate) {
			return true
		}
	}
	return false
}

// mentions は text が v を、前後を名前の字（英数字・_・-）で続けずに含むか（…/issues/12 が …/issues/123 に当たらないように）。
// 後ろに / ? # . : が続くもの（run の URL の /job/9・句点・クエリ）は同じ値を指すとみなす。
func mentions(text, v string) bool {
	if v == "" {
		return false
	}
	for i := 0; ; {
		j := strings.Index(text[i:], v)
		if j < 0 {
			return false
		}
		at := i + j
		end := at + len(v)
		before := at == 0 || !wordChar.MatchString(text[at-1:at])
		after := end == len(text) || !wordChar.MatchString(text[end:end+1])
		if before && after {
			return true
		}
		i = at + 1
	}
}

// runsPrefix は github-ci の信号の repo の run の URL の頭（https://<host>/<owner>/<repo>/actions/runs/）。ほかの出所は空。
func runsPrefix(r signal.Record) string {
	if r.Source != "github-ci" {
		return ""
	}
	p := strings.SplitN(r.Key, "/", 4)
	if len(p) < 4 {
		return ""
	}
	return "https://" + p[0] + "/" + p[1] + "/" + p[2] + "/actions/runs/"
}

// mentionsRun は text が prefix に続く run の番号の URL（古い run も）を含むか。
func mentionsRun(text, prefix string) bool {
	if prefix == "" {
		return false
	}
	for i := 0; ; {
		j := strings.Index(text[i:], prefix)
		if j < 0 {
			return false
		}
		at := i + j + len(prefix)
		if n := runRe.FindString(text[at:]); n != "" && mentions(text[i+j:], prefix+n) {
			return true
		}
		i = at
	}
}

// signalLinks は --signal の key を信号の記録で引き、課題の links に書く値（url・key・--link の順）を返す。
// 同じ key を links に持つ done でない課題があれば断る（同じ信号の通知が2度届いても、課題を2件にしない）。
func signalLinks(l *ledger.Ledger, key string, extra []string) ([]string, error) {
	path := signal.Path(l.Slug)
	f, err := signal.Load(path)
	if err != nil {
		return nil, fmt.Errorf("--signal %s を確かめられない: %v。何も足していない", key, err)
	}
	i := slices.IndexFunc(f.Signals, func(r signal.Record) bool { return r.Project == l.Slug && r.Key == key })
	if i < 0 {
		return nil, fmt.Errorf("--signal %s は信号の記録（%s）に無い。signal の通知の detail の key を渡す。何も足していない", key, path)
	}
	issues, err := l.List()
	if err != nil {
		return nil, fmt.Errorf("--signal %s を切った課題があるかを確かめられない: %v。何も足していない", key, err)
	}
	for _, t := range issues {
		if t.Str("status") != "done" && slices.Contains(issueLinks(t), key) {
			return nil, fmt.Errorf("--signal %s は %s（%s）の links にもう在る。同じ信号の課題を2件にしない。何も足していない", key, t.Str("id"), t.Str("title"))
		}
	}
	return append([]string{f.Signals[i].URL, key}, extra...), nil
}

// issueLinks は課題の links（kanban の一覧では文字列の並び）。
func issueLinks(t ledger.Issue) []string {
	var out []string
	if v, ok := t["links"].([]any); ok {
		for _, s := range v {
			if s, ok := s.(string); ok {
				out = append(out, s)
			}
		}
	}
	return out
}

// signalsNamed は依頼書が指す active な now の信号の key。runs が真なら、github-ci の repo の run の URL（古い run）でも当てる。
// 記録が読めなければ理由を1行出して空を返す（信号でない課題の切り方を、記録の壊れで止めない）。
func signalsNamed(slug, text string, runs bool, stderr io.Writer) []string {
	f, err := signal.Load(signal.Path(slug))
	if err != nil {
		fmt.Fprintf(stderr, "andon issue create: 依頼書が信号を指すかを確かめられない（続ける）: %v\n", err)
		return nil
	}
	// 今の url か key で当たる信号を先に返す。当たらなければ、同じ repo の古い run の url で当たる github-ci の信号を返す
	var got, byRun []string
	for _, r := range f.Signals {
		switch {
		case r.Project != slug || r.Weight != "now" || !r.Active:
		case mentions(text, r.Key) || mentions(text, r.URL):
			got = append(got, r.Key)
		case runs && mentionsRun(text, runsPrefix(r)):
			byRun = append(byRun, r.Key)
		}
	}
	if len(got) > 0 {
		return got
	}
	return byRun
}

// checkSignalBrief は依頼書を信号の決まりで確かめる（断る理由。通れば空）。
func checkSignalBrief(slug, key, text string, stderr io.Writer) string {
	if key == "" {
		if ks := signalsNamed(slug, text, true, stderr); len(ks) > 0 {
			return fmt.Sprintf("依頼書が信号 %s を指している。信号から切る課題は --signal <key> を渡す（links に key を書き、依頼書に「再現:」の行を求める）。何も足していない", strings.Join(ks, "・"))
		}
		return ""
	}
	if !hasRepro(text) {
		return fmt.Sprintf("--signal %s の課題の依頼書に「再現:」の行が無い。失敗を再現する command と、直す前の木で撮る失敗を期待する記録（andon issue record <id> --expect fail -- <command>）を書く。何も足していない", key)
	}
	for _, k := range signalsNamed(slug, text, false, stderr) {
		if k != key {
			return fmt.Sprintf("依頼書が --signal %s のほかに信号 %s も指している。信号ごとに課題を切る。何も足していない", key, k)
		}
	}
	return ""
}
