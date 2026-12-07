package triage

import (
	"strings"
	"time"

	ledgercli "andon/internal/ledger"
)

// Routine は、トリアージの課題を足すルーチンの名前（dispatcher が空きのトリアージで撃つ）。
const Routine = "triage"

// IssueFields は、課題がトリアージの課題かを見分けるのに読む kanban の欄。
type IssueFields struct {
	Routine string // 課題を足したルーチンの名前
	Title   string
	Repo    string
	Who     string // オーナーの課題は person
}

// IsTriageIssue は、課題がトリアージの課題か（ADR-0071 決めたこと 3）。ルーチン triage が足した課題か、
// タイトルが「トリアージ」で始まり、repo を持たず、オーナーの課題でない課題（Chief of Staff が臨時に足したもの）。
// トリアージがオーナーへ回した判断は、問いの文をタイトルにしたオーナーの課題になるので、問いが「トリアージ」で
// 始まっても当てない。オーナーの課題は who が person の課題で、who を持たない古い課題はタイトルの末尾で見る
// （集めの person と同じ）。タイトルが「トリアージ」で始まる直す課題は repo を持つので当たらない。
func IsTriageIssue(f IssueFields) bool {
	if f.Routine == Routine {
		return true
	}
	return f.Repo == "" && strings.HasPrefix(f.Title, "トリアージ") && f.Who != "person" && !personTitle(f.Title)
}

// Unsorted は、仕分けていない項目の数（ADR-0047 決めたこと 7）。dispatcher が、空きのトリアージを撃つかをこの数で決める。
// 数えるのは andon triage collect が出す項目（上限で切らず、伏せる時間の中の keep も含めた全部）のうち、前までの記録で
// 次回に回した（keep）項目と、仕分けても何も変わらない行（collect も出さない。ADR-0071 決めたこと 10）を除いたもの。root はプロジェクトの根（kanban/ の親）。読むだけで、kanban にもリポジトリにも書かない。
func Unsorted(root string, now time.Time) (int, error) {
	l, err := ledgerAt(ledgercli.CLI, root, now)
	if err != nil {
		return 0, err
	}
	return l.unsorted()
}

func (l *ledger) unsorted() (int, error) {
	records, err := l.records()
	if err != nil {
		return 0, err
	}
	signals, err := l.loadSignals()
	if err != nil {
		return 0, err
	}
	items, err := l.collectFrom(records, signals)
	if err != nil {
		return 0, err
	}
	kept := map[string]bool{}
	for _, r := range records {
		for _, it := range r.items {
			if it.decision() == "keep" {
				kept[it.key()] = true
			}
		}
	}
	n := 0
	for _, it := range items {
		// 仕分けても何も変わらない行は数えない（ADR-0071 決めたこと 10）。
		if !kept[it.Key] && !it.quiet {
			n++
		}
	}
	return n, nil
}
