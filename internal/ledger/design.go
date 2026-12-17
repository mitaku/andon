package ledger

import (
	"slices"
	"strings"

	"andon/internal/contract"
)

// DesignDoc は Chief Engineer の課題 1 件のうち、そこから切った課題を見分けるのに使う値: 課題の id と repo と branch と、
// 文書の PR（report.json の pr。無ければ空）。
type DesignDoc struct {
	ID     string
	Repo   string
	Branch string
	PR     string
}

// DesignCut は課題 id（issue.yaml の raw）が Chief Engineer の課題 d の文書から切った課題かを決め、切った課題なら理由の 1 行を、
// 切った課題でなければ空を返す。andon issue start（文書の PR が main に入る前の起動を断る）と andon waiting list（その課題を
// 積めると出さない）が同じ決まりで見分けるため、ここに置く。brief は依頼書の本文、parents は kanban の課題ごとの parent。
// 切った課題と見るのは、d を parent（親をたどった先も。輪は一度見た所で切る）か after に持つ課題と、依頼書か links が文書の PR
// （<owner>/<repo>/pull/<番号>・<owner>/<repo>#<番号>、同じ repo なら #<番号>・PR <番号>・pull/<番号>）か文書の branch を指す課題。
//
// id・parent・after と parents の値は、正規でない形（S-5）を kanban の形（S-0005。CanonID）に揃えて照らす（parents の鍵は
// kanban の形の id）。
func DesignCut(id string, raw Issue, brief string, parents map[string]string, d DesignDoc) string {
	id, d.ID = CanonID(id), CanonID(d.ID)
	if d.ID == "" || d.ID == id {
		return ""
	}
	text := brief + "\n" + strings.Join(strList(raw["links"]), "\n")
	repo, parent := raw.Str("repo"), CanonID(raw.Str("parent"))
	var up []string // parent をたどった先（parent の parent から）。parents の鍵は kanban の形の id で、値は揃えて読む
	for seen, q := map[string]bool{id: true, parent: true}, CanonID(parents[parent]); q != "" && !seen[q]; q = CanonID(parents[q]) {
		seen[q] = true
		up = append(up, q)
	}
	switch {
	case parent == d.ID:
		return "parent が " + d.ID
	case slices.Contains(up, d.ID):
		return "parent をたどると " + d.ID + " に着く"
	case slices.Contains(afterList(raw), d.ID):
		return "after に " + d.ID + " がある"
	case d.PR != "" && mentionsPR(text, d.PR, sameRepo(repo, d.Repo)):
		return "依頼書か links が文書の PR " + d.PR + " を指す"
	case d.Branch != "" && refers(text, d.Branch, branchByte, branchByte):
		return "依頼書か links が文書の branch " + d.Branch + " を指す"
	}
	return ""
}

// afterList は予約キー after の値（並びか 1 つの文字列）。ID は kanban の形（CanonID）に揃える。
func afterList(raw Issue) []string {
	var out []string
	switch v := raw["after"].(type) {
	case []any:
		for _, a := range v {
			if s, ok := a.(string); ok {
				out = append(out, CanonID(s))
			}
		}
	case string:
		out = append(out, CanonID(v))
	}
	return out
}

func strList(v any) []string {
	switch v := v.(type) {
	case string:
		return strings.Split(v, ",")
	case []any:
		var out []string
		for _, a := range v {
			if s, ok := a.(string); ok {
				out = append(out, s)
			}
		}
		return out
	}
	return nil
}

// sameRepo は 2 つの repo（host/owner/repo）が同じか。大文字と小文字は区別しない。片方でも空なら違う。
func sameRepo(a, b string) bool { return a != "" && strings.EqualFold(a, b) }

// mentionsPR は text が PR（https://<host>/<owner>/<repo>/pull/<n>）を指すか。大文字と小文字は区別しない。
// どの repo からも <owner>/<repo>/pull/<n>（URL の scheme や host の有無を問わない）と <owner>/<repo>#<n> で指せる。
// same（同じ repo の課題）なら #<n>・PR <n>・pull/<n> でも指せる。番号の後ろに英数字が続く所（#956abc）と、
// 前に英数字か & が付く #<n>（&#956;）は指していない。
func mentionsPR(text, url string, same bool) bool {
	owner, repo, n, ok := contract.ParsePR(url)
	if !ok {
		return false
	}
	text, or := strings.ToLower(text), strings.ToLower(owner+"/"+repo)
	if refers(text, or+"/pull/"+n, alnum, alnum) || refers(text, or+"#"+n, alnum, alnum) {
		return true
	}
	if !same {
		return false
	}
	hashPrev := func(b byte) bool { return alnum(b) || b == '&' }
	return refers(text, "#"+n, hashPrev, alnum) || refers(text, "pr "+n, alnum, alnum) || refers(text, "pr"+n, alnum, alnum) ||
		refers(text, "pull/"+n, alnum, alnum)
}

func alnum(b byte) bool { return b >= '0' && b <= '9' || b >= 'a' && b <= 'z' || b >= 'A' && b <= 'Z' }

// branchByte は branch の名前を続ける字（英数字・-・_・/）。前後にこの字が付く所は別の branch。
func branchByte(b byte) bool { return alnum(b) || b == '-' || b == '_' || b == '/' }

// refers は text に s が、前の字が prev に当たらず、後ろの字が next に当たらない所で現れるか。
func refers(text, s string, prev, next func(byte) bool) bool {
	for i := 0; ; {
		j := strings.Index(text[i:], s)
		if j < 0 {
			return false
		}
		at, end := i+j, i+j+len(s)
		if (at == 0 || !prev(text[at-1])) && (end == len(text) || !next(text[end])) {
			return true
		}
		i = at + 1
	}
}
