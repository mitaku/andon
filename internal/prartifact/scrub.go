package prartifact

import (
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"

	"andon/internal/redact"
)

// Omitted は、セルの中の語を省いた所に置く印（ADR-0085 決めたこと 10）。
const Omitted = "［セルの中の記録のため省略］"

// Scrubber は、外へ出す文からセルの中の語を探して省く（ADR-0085 決めたこと 10）。見るのは 4 つ:
// 秘密の形（internal/redact の規則）・セルのパス・そのプロジェクトの課題番号・セルの名前。
// 自分の worktree のパスは、省かずに repo の中の相対パスに直す。
type Scrubber struct {
	Worktree string   // 課題の worktree（相対パスに直す）
	Roots    []string // セルのパスの根（これで始まる絶対パスを省く）
	Prefixes []string // 課題番号の頭（S なら S-0012 を省く）
	Cell     string   // セルの名前（空なら見ない）
}

var redactedRe = regexp.MustCompile(`\[REDACTED:[a-z-]+\]`)

// NewScrubber は、課題の worktree・課題番号の頭・セルの名前・repo（owner/name）から Scrubber を作る。
// セルのパスの根は、セルの置き場（/workspace・/opt/andon と andon-home・一時の置き場・HOME の下）と、環境変数が指す置き場。
// セルの名前が repo の owner/name に含まれるときは、もう外に出ている語として見ない（Andon を開発するセルの名前は repo と同じ）。
func NewScrubber(worktree string, prefixes []string, cell, repo string) *Scrubber {
	roots := []string{"/workspace", "/opt/andon-home", "/opt/andon", "/tmp", "/var/tmp", "/home", "/root", "/run/user"}
	for _, k := range []string{"HOME", "TMPDIR", "ANDON_WORKSPACE", "GHQ_ROOT", "KANBAN_ROOT", "XDG_STATE_HOME", "ANDON_HOME"} {
		if v := filepath.Clean(os.Getenv(k)); strings.HasPrefix(v, "/") && v != "/" {
			roots = append(roots, v)
		}
	}
	if cell != "" && strings.Contains(strings.ToLower(repo), strings.ToLower(cell)) {
		cell = ""
	}
	return &Scrubber{Worktree: filepath.Clean(worktree), Roots: roots, Prefixes: prefixes, Cell: cell}
}

func (s *Scrubber) pathRe() *regexp.Regexp {
	roots := append([]string{}, s.Roots...)
	sort.Slice(roots, func(i, j int) bool { return len(roots[i]) > len(roots[j]) })
	q := make([]string, 0, len(roots))
	for _, r := range roots {
		q = append(q, regexp.QuoteMeta(strings.TrimSuffix(r, "/")))
	}
	// 根のあとは / かパスの終わり。根の前は行の頭か、相対パスの段の文字でないもの（a/tmp/x の /tmp は根に数えない）。
	// _ や - の直後の根は省く側に倒す（x_/workspace/a を素通りさせない）
	return regexp.MustCompile(`(^|[^A-Za-z0-9.~/])(?:` + strings.Join(q, "|") + `)(?:/[^\s"'` + "`" + `<>|()\[\]{},;]*)?(?:$|[\s"'` + "`" + `<>|()\[\]{},;])`)
}

func (s *Scrubber) numberRe() *regexp.Regexp {
	if len(s.Prefixes) == 0 {
		return nil
	}
	q := make([]string, 0, len(s.Prefixes))
	for _, p := range s.Prefixes {
		q = append(q, regexp.QuoteMeta(p))
	}
	return regexp.MustCompile(`\b(?:` + strings.Join(q, "|") + `)-[0-9]+\b`)
}

func (s *Scrubber) cellRe() *regexp.Regexp {
	if s.Cell == "" {
		return nil
	}
	return regexp.MustCompile(`(?i)(^|[^A-Za-z0-9])` + regexp.QuoteMeta(s.Cell) + `($|[^A-Za-z0-9])`)
}

// Text は文 t からセルの中の語を省いた文と、省いた所の数を返す。worktree のパスは相対パスに直し、数に入れない。
func (s *Scrubber) Text(t string) (string, int) {
	n := 0
	if s.Worktree != "" && s.Worktree != "." && s.Worktree != "/" {
		t = strings.ReplaceAll(t, s.Worktree+"/", "")
		t = strings.ReplaceAll(t, s.Worktree, ".")
	}
	redact.Strings(&t)
	t = redactedRe.ReplaceAllStringFunc(t, func(string) string { n++; return Omitted })
	re := s.pathRe()
	for {
		loc := re.FindStringSubmatchIndex(t)
		if loc == nil {
			break
		}
		// 前の 1 字（loc[2]:loc[3]）と後ろの区切りの 1 字は残す
		start := loc[3]
		end := loc[1]
		if end > start {
			if r := t[end-1]; end-1 >= start && strings.ContainsRune(" \t\n\"'`<>|()[]{},;", rune(r)) {
				end--
			}
		}
		t = t[:start] + Omitted + t[end:]
		n++
	}
	if re := s.numberRe(); re != nil {
		t = re.ReplaceAllStringFunc(t, func(string) string { n++; return Omitted })
	}
	if re := s.cellRe(); re != nil {
		t = re.ReplaceAllStringFunc(t, func(m string) string {
			n++
			sub := re.FindStringSubmatch(m)
			return sub[1] + Omitted + sub[2]
		})
	}
	return t, n
}

// Found は、作り終えた本文 body にセルの中の語が残っているか（省いた印は数えない）。残っていれば、その 1 つを返す。
func (s *Scrubber) Found(body string) (string, bool) {
	// 効かない形にした記号を戻してから探す（\_ や &lt; の形で素通りさせない）
	// 印は [] に替える（「token=」の後ろの印のあとの語を、秘密の値と読み違えない）
	probe := strings.NewReplacer(Omitted, "[]", `\`, "", zwsp, "", "&lt;", "<", "&gt;", ">", "&amp;", "&", "&#124;", "|").Replace(body)
	if s.Worktree != "" && s.Worktree != "." && s.Worktree != "/" && strings.Contains(probe, s.Worktree) {
		return "worktree のパス", true
	}
	if b, n := redact.JSON([]byte(probe)); n > 0 {
		if m := redactedRe.FindString(string(b)); m != "" {
			return "秘密の形（" + strings.TrimSuffix(strings.TrimPrefix(m, "[REDACTED:"), "]") + "）", true
		}
		return "秘密の形", true
	}
	if m := s.pathRe().FindStringSubmatch(probe); m != nil {
		return "セルのパス", true
	}
	if re := s.numberRe(); re != nil && re.MatchString(probe) {
		return "課題番号", true
	}
	if re := s.cellRe(); re != nil && re.MatchString(probe) {
		return "セルの名前", true
	}
	return "", false
}
