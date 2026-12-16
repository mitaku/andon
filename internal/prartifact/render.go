package prartifact

import (
	"fmt"
	"regexp"
	"strconv"
	"strings"

	"andon/internal/contract"
)

// 名前は固定する（同じ名前で送ると新しいバージョンになる。ADR-0085 決めたこと 4）。
const (
	NameVerification = "検証"
	NameReview       = "レビュー"
)

const zwsp = "\u200b"

// esc は、ほかの文から写した文字を、Markdown と HTML の記号と @ が効かない形にする（ADR-0085 決めたこと 10）。改行は空白にする（表の 1 つの欄に入れる）。
var escaper = strings.NewReplacer(
	"\r\n", " ", "\n", " ", "\r", " ",
	`\`, `\\`, "`", "\\`", "*", `\*`, "_", `\_`, "[", `\[`, "]", `\]`, "(", `\(`, ")", `\)`,
	"#", `\#`, "!", `\!`, "~", `\~`, "|", "&#124;", "<", "&lt;", ">", "&gt;", "&", "&amp;", "@", "@"+zwsp,
)

func esc(s string) string { return escaper.Replace(s) }

// runRefRe は証拠の文の中の記録のファイル（library/runs/2.log・runs/2.json）。同じ Artifact の中の「記録 2」に直す。
var runRefRe = regexp.MustCompile(`(?:(?:\S*/)?library/)?runs/([0-9]+)\.(?:log|json)`)

func short(sha string) string {
	if len(sha) > 12 {
		return sha[:12]
	}
	return sha
}

// text はセルの中の語を省いてから、記号を効かない形にする。
func (s *Scrubber) text(t string) string {
	t, _ = s.Text(t)
	return esc(t)
}

// Verification は「検証」の本文（Markdown）を作る（ADR-0085 決めたこと 6）。受け入れ条件も記録も無ければ ok は false（出さない）。
// 載せるのは、条件ごとの結果と証拠の文、記録ごとの command・終了コード・見込み・commit・時刻。検査の出力は載せない。
func Verification(m *Material, s *Scrubber) (string, bool) {
	if len(m.Acceptance) == 0 && len(m.Runs) == 0 {
		return "", false
	}
	var b strings.Builder
	fmt.Fprintf(&b, "# %s\n\n", NameVerification)
	fmt.Fprintf(&b, "判定した commit `%s` の検証の記録です。検査の出力は載せていません。\n", short(m.Head))
	if len(m.Acceptance) > 0 {
		b.WriteString("\n## 受け入れ条件\n\n| 番号 | 条件 | 結果 | 証拠 |\n|---|---|---|---|\n")
		for _, a := range m.Acceptance {
			cond := "—"
			if a.Text != nil {
				cond = s.text(*a.Text)
			}
			ev, _ := s.Text(runRefRe.ReplaceAllString(a.Evidence, "記録 $1"))
			ev = esc(ev)
			if a.Run != nil && !regexp.MustCompile(`記録 `+strconv.Itoa(*a.Run)+`($|[^0-9])`).MatchString(ev) {
				ev += fmt.Sprintf("（記録 %d）", *a.Run)
			}
			fmt.Fprintf(&b, "| %s | %s | %s | %s |\n", s.text(a.ID), cond, result(a.Result), ev)
		}
	}
	if len(m.Runs) > 0 {
		b.WriteString("\n## 検査の記録\n\n| 記録 | command | 終了コード | 見込み | commit | 打った時刻 | 注 |\n|---|---|---|---|---|---|---|\n")
		for _, r := range m.Runs {
			cmd, n := s.Text(shellJoin(r.Command))
			var notes []string
			if n > 0 {
				notes = append(notes, "セルの中のファイルを指すので、外では打ち直せない")
			}
			if r.Commit == "" {
				notes = append(notes, "commit が記録に無い")
			} else if r.Commit != m.Head {
				notes = append(notes, fmt.Sprintf("判定した commit（%s）と違う commit で撮った", short(m.Head)))
			}
			if r.Dirty != nil && *r.Dirty {
				notes = append(notes, "commit していない変更のある作業ツリーで撮った")
			}
			if !r.Met() {
				notes = append(notes, "終了コードが見込みと違う")
			}
			commit := "—"
			if r.Commit != "" {
				commit = "`" + short(r.Commit) + "`"
			}
			note := "—"
			if len(notes) > 0 {
				note = strings.Join(notes, "。")
			}
			fmt.Fprintf(&b, "| 記録 %d | <code>%s</code> | %d | %s | %s | %s | %s |\n", r.ID, esc(cmd), r.ExitCode, expect(r.Expect), commit, esc(r.StartedAt), note)
		}
	}
	return b.String(), true
}

func result(r string) string {
	switch r {
	case "pass":
		return "通した"
	case "fail":
		return "通せない"
	case "manual":
		return "メンテナーが見る"
	}
	return esc(r)
}

func expect(e string) string {
	if e == "fail" {
		return "落ちる見込み"
	}
	return "通る見込み"
}

// shellJoin は command の引数を、打ち直せる 1 行に並べる（空白や記号を含む引数は ' で包む）。
func shellJoin(args []string) string {
	out := make([]string, len(args))
	for i, a := range args {
		if a != "" && strings.IndexFunc(a, func(r rune) bool {
			return (r < 'a' || r > 'z') && (r < 'A' || r > 'Z') && (r < '0' || r > '9') && !strings.ContainsRune("-_./=:,+%@", r)
		}) < 0 {
			out[i] = a
			continue
		}
		out[i] = "'" + strings.ReplaceAll(a, "'", `'\''`) + "'"
	}
	return strings.Join(out, " ")
}

// Review は「レビュー」の本文（Markdown）を作る（ADR-0085 決めたこと 7）。読めるレビューの回が無ければ ok は false（出さない）。
// 指摘の扱いは記録から言えることだけを書く: waived[] に当たれば見送りと理由、あとの回があれば、その回に同じファイルの指摘が
// あるか無いか。「直した」とは書かない（直ったかの説明は、次の回の checked[] にレビュアーが書く）。
func Review(m *Material, s *Scrubber) (string, bool) {
	if len(m.Rounds) == 0 {
		return "", false
	}
	var b strings.Builder
	fmt.Fprintf(&b, "# %s\n\n", NameReview)
	fmt.Fprintf(&b, "判定した commit `%s` までの独立レビューの記録です（%d 回）。\n", short(m.Head), len(m.Rounds))
	for i, r := range m.Rounds {
		if r.Unreadable {
			fmt.Fprintf(&b, "\n## %d 回目\n\nこの回の指摘の記録は読めない。\n", i+1)
			continue
		}
		fmt.Fprintf(&b, "\n## %d 回目（commit `%s`）\n\n", i+1, short(r.Commit))
		if len(r.Checked) > 0 {
			b.WriteString("確かめたこと:\n\n")
			for _, c := range r.Checked {
				fmt.Fprintf(&b, "- %s\n", s.text(c))
			}
			b.WriteString("\n")
		}
		if len(r.Findings) == 0 {
			b.WriteString("指摘は無い。\n")
			continue
		}
		b.WriteString("| 重さ | 場所 | 中身 | 扱い |\n|---|---|---|---|\n")
		var next *Round
		if i+1 < len(m.Rounds) && !m.Rounds[i+1].Unreadable {
			next = &m.Rounds[i+1]
		}
		for _, f := range r.Findings {
			where := s.text(f.File)
			if f.Line != nil {
				where += fmt.Sprintf(":%d", *f.Line)
			}
			body := "—"
			if f.Text != nil {
				body = s.text(*f.Text)
			}
			if f.Preexisting {
				body += "（変更の前からある問題として指摘）"
			}
			fmt.Fprintf(&b, "| %s | %s | %s | %s |\n", esc(f.Severity), where, body, disposition(f, m.Waived, next, s))
		}
	}
	return b.String(), true
}

func disposition(f contract.Finding, waived []contract.Waived, next *Round, s *Scrubber) string {
	for _, w := range waived {
		if w.Severity == f.Severity && w.File == f.File && sameLine(w.Line, f.Line) {
			return "見送り: " + s.text(w.Reason)
		}
	}
	if next == nil {
		return "—" // 最後の回か、次の回の記録が読めない（言えることが無い）
	}
	for _, x := range next.Findings {
		if x.File == f.File {
			return fmt.Sprintf("次の回（`%s`）にも同じファイルの指摘がある", short(next.Commit))
		}
	}
	return fmt.Sprintf("次の回（`%s`）では指摘が無い", short(next.Commit))
}

func sameLine(a, b *int) bool {
	if a == nil || b == nil {
		return a == nil && b == nil
	}
	return *a == *b
}
