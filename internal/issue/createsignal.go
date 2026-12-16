package issue

import (
	"fmt"
	"io"
	"regexp"
	"strings"

	"andon/internal/signal"
)

// 信号から切る課題（playbooks/cut.md の「signal の通知を受けたら」の 2）。andon issue create --signal <key> は、
// 信号の記録（contract.md §15）にある key だけを受け、課題の links に信号の url と key（と --link の URL）を書く。
// トリアージは links の url か key で「課題に切られた」を照らし、github-ci の url は run ごとに変わるので key が要る。
// --signal の課題の依頼書には「再現:」の行（失敗を再現する command と、失敗を期待する記録）を求める。
// --signal を渡さずに、依頼書が now の信号の url か key を指していれば断る（key を書き忘れた信号の課題）。
// 依頼書がどの信号も指さない課題（信号でない課題）は、今までどおり足す。

// reproRe は依頼書の「再現:」の行（中身のあるもの）。
var reproRe = regexp.MustCompile(`(?m)^再現[:：][ \t]*\S`)

// urlChar は URL や key に続きうる字（指した値が、より長い URL の頭でないかを見る）。
const urlChar = "abcdefghijklmnopqrstuvwxyzABCDEFGHIJKLMNOPQRSTUVWXYZ0123456789-._~/#@?=&%+:"

// mentions は text が v を、前後を URL の字で続けずに含むか（…/issues/12 が …/issues/123 に当たらないように）。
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
		before := at == 0 || !strings.ContainsRune(urlChar, rune(text[at-1]))
		after := end == len(text) || !strings.ContainsRune(urlChar, rune(text[end]))
		if before && after {
			return true
		}
		i = at + 1
	}
}

// signalLinks は --signal の key を信号の記録で引き、課題の links に書く値（url・key・--link の順）を返す。
func signalLinks(slug, key string, extra []string) ([]string, error) {
	path := signal.Path(slug)
	f, err := signal.Load(path)
	if err != nil {
		return nil, fmt.Errorf("--signal %s を確かめられない: %v。何も足していない", key, err)
	}
	for _, r := range f.Signals {
		if r.Project == slug && r.Key == key {
			return append([]string{r.URL, r.Key}, extra...), nil
		}
	}
	return nil, fmt.Errorf("--signal %s は信号の記録（%s）に無い。signal の通知の detail の key を渡す。何も足していない", key, path)
}

// signalNamed は、--signal を渡さない課題の依頼書が指す now の信号の key（無ければ空）。
// 記録が読めなければ理由を1行出して空を返す（信号でない課題の切り方を、記録の壊れで止めない）。
func signalNamed(slug, text string, stderr io.Writer) string {
	f, err := signal.Load(signal.Path(slug))
	if err != nil {
		fmt.Fprintf(stderr, "andon issue create: 依頼書が信号を指すかを確かめられない（続ける）: %v\n", err)
		return ""
	}
	for _, r := range f.Signals {
		if r.Project != slug || r.Weight != "now" {
			continue
		}
		if mentions(text, r.Key) || mentions(text, r.URL) {
			return r.Key
		}
	}
	return ""
}
