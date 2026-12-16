package prartifact

import (
	"html"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"sort"
	"strconv"
	"strings"
	"unicode"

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
	Allowed  []string // Found が通す課題番号（大文字。repo にもう出ている架空の番号。担当が書いた案内と見出しだけで使う）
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
	// 省かないのは、repo の owner か名前がセルの名前と同じときだけ（含むだけなら省く。web と website など）
	for _, part := range strings.Split(strings.ToLower(repo), "/") {
		if cell != "" && part == strings.ToLower(cell) {
			cell = ""
		}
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
	// 根の前は行の頭か、相対パスの段の文字でないもの（a/tmp/x の /tmp は根に数えない）。その後ろに / がいくつ続いてもよい
	// （file:///workspace や //workspace を素通りさせない）。_ や - の直後の根は省く側に倒す（x_/workspace/a）。
	// 根のあとは区切りの字までを全部パスと読む（/opt/andon-aqua・/workspace。を素通りさせない）
	return regexp.MustCompile(`(^|[^A-Za-z0-9.~/])/*(?:` + strings.Join(q, "|") + `)[^` + pathStop + `]*`)
}

// pathStop はパスの終わりと読む字（空白・引用符・括弧・区切り・日本語の句読点と括弧）。
const pathStop = `\s"'` + "`" + `<>|()\[\]{},;、。「」（）`

func (s *Scrubber) numberRe() *regexp.Regexp {
	if len(s.Prefixes) == 0 {
		return nil
	}
	q := make([]string, 0, len(s.Prefixes))
	for _, p := range s.Prefixes {
		q = append(q, regexp.QuoteMeta(p))
	}
	// 前後は英字と数字でない字（_ でつないだ形も省く）。大文字と小文字を区別しない
	return regexp.MustCompile(`(?i)(^|[^A-Za-z0-9])(?:` + strings.Join(q, "|") + `)-[0-9]+($|[^0-9])`)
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
	if re := s.worktreeRe(); re != nil {
		t = re.ReplaceAllStringFunc(t, func(m string) string {
			sub := re.FindStringSubmatch(m)
			if sub[1] == "/" {
				return ""
			}
			return "." + sub[1]
		})
	}
	redact.Strings(&t)
	t = redactedRe.ReplaceAllStringFunc(t, func(string) string { n++; return Omitted })
	var k int
	t, k = replaceKeep(s.pathRe(), t, true)
	n += k
	if re := s.numberRe(); re != nil {
		t, k = replaceKeep(re, t, false)
		n += k
	}
	if re := s.cellRe(); re != nil {
		t, k = replaceKeep(re, t, false)
		n += k
	}
	return t, n
}

// worktreeRe は課題の worktree のパス。後ろが / か、パスの段の字でないもの（兄弟の worktree の …-r1 を取り違えない）。
func (s *Scrubber) worktreeRe() *regexp.Regexp {
	if s.Worktree == "" || s.Worktree == "." || s.Worktree == "/" {
		return nil
	}
	return regexp.MustCompile(regexp.QuoteMeta(s.Worktree) + `(/|$|[^A-Za-z0-9._~/-])`)
}

// replaceKeep は re に当たる所を Omitted に替え、替えた数を返す。前の区切りの 1 字（1 つ目の組）は残す。tail が false なら
// 後ろの区切りの 1 字（2 つ目の組）も残す。区切りの字を取り合う隣どうしも拾うよう、当たらなくなるまで繰り返す。
func replaceKeep(re *regexp.Regexp, t string, tail bool) (string, int) {
	n := 0
	for {
		loc := re.FindStringSubmatchIndex(t)
		if loc == nil {
			return t, n
		}
		end := loc[1]
		if !tail && len(loc) >= 6 && loc[4] >= 0 {
			end = loc[4]
		}
		t = t[:loc[3]] + Omitted + t[end:]
		n++
	}
}

// fold は Found が探す前に、外で読むと同じに見える形へ戻す: 見えない字（書式の字・結合の字・異体字セレクタ・ハングルの
// 埋め字）を消し、全角の英数と記号を半角にし、ハイフンの替え字を - に、ラテン文字に似た形のキリル文字とギリシャ文字と
// 数学用の英数をラテン文字と数字にし、URL エンコード（%2F など）を戻す。
func fold(t string) string {
	var b strings.Builder
	for _, r := range t {
		switch {
		case unicode.In(r, unicode.Cf, unicode.Mn, unicode.Me), r == 0x115F, r == 0x1160, r == 0x3164, r == 0xFFA0:
		case r >= 0xFF01 && r <= 0xFF5E:
			b.WriteRune(r - 0xFEE0)
		case (r >= 0x2010 && r <= 0x2015) || r == 0x2212 || r == 0x2043 || r == 0xFE58 || r == 0xFE63 || r == 0x02D7:
			b.WriteByte('-')
		case r >= 0x1D400 && r <= 0x1D6A3: // 数学用のラテン文字（太字・斜体など 13 の書体。空きの番号は字が無い）
			i := (r - 0x1D400) % 52
			if i < 26 {
				b.WriteRune('A' + i)
			} else {
				b.WriteRune('a' + i - 26)
			}
		case r >= 0x1D7CE && r <= 0x1D7FF: // 数学用の数字
			b.WriteRune('0' + (r-0x1D7CE)%10)
		default:
			if l, ok := lookalike[r]; ok {
				b.WriteRune(l)
			} else {
				b.WriteRune(r)
			}
		}
	}
	return percentRe.ReplaceAllStringFunc(b.String(), func(m string) string {
		v, err := strconv.ParseUint(m[1:], 16, 8)
		if err != nil || v < 0x20 || v > 0x7e {
			return m
		}
		return string(rune(v))
	})
}

var percentRe = regexp.MustCompile(`%[0-9A-Fa-f]{2}`)

// lookalike はラテン文字に似た形のキリル文字とギリシャ文字（外で読むと課題番号の頭やセルの名前に見える字）。
var lookalike = map[rune]rune{
	'А': 'A', 'В': 'B', 'Е': 'E', 'К': 'K', 'М': 'M', 'Н': 'H', 'О': 'O', 'Р': 'P', 'С': 'C', 'Т': 'T', 'Х': 'X', 'Ѕ': 'S', 'І': 'I', 'Ј': 'J', 'У': 'Y',
	'а': 'a', 'е': 'e', 'о': 'o', 'р': 'p', 'с': 'c', 'х': 'x', 'ѕ': 's', 'і': 'i', 'ј': 'j', 'у': 'y', 'ԁ': 'd', 'һ': 'h',
	'Α': 'A', 'Β': 'B', 'Ε': 'E', 'Ζ': 'Z', 'Η': 'H', 'Ι': 'I', 'Κ': 'K', 'Μ': 'M', 'Ν': 'N', 'Ο': 'O', 'Ρ': 'P', 'Τ': 'T', 'Υ': 'Y', 'Χ': 'X',
	'ο': 'o', 'ν': 'v',
}

// htmlCommentRe は HTML の注釈（外では見えないので、語を割る書き方になる）。
var htmlCommentRe = regexp.MustCompile(`(?s)<!--.*?-->`)

// mermaidRefRe は Mermaid の文字参照（#45; は図の中で - に見える）。
var mermaidRefRe = regexp.MustCompile(`#([0-9]{1,7});`)

// probe は文 t を、Found が探す形にする: 省いた印を [] に（「token=」の後ろの印のあとの語を、秘密の値と読み違えない）、
// 効かない形にした記号を戻し（\_ や &lt; の形で素通りさせない）、HTML の注釈を消し、HTML と Mermaid の文字参照を戻し、
// Markdown の強調とコードの記号（* ` ~）を消して（語を割る書き方）、fold する。
func probe(t string) string {
	t = strings.NewReplacer(Omitted, "[]", `\`, "", zwsp, "").Replace(t)
	t = htmlCommentRe.ReplaceAllString(t, "")
	t = html.UnescapeString(t)
	t = mermaidRefRe.ReplaceAllStringFunc(t, func(m string) string {
		v, err := strconv.Atoi(m[1 : len(m)-1])
		if err != nil || v <= 0 || v > unicode.MaxRune {
			return m
		}
		return string(rune(v))
	})
	t = strings.NewReplacer("*", "", "`", "", "~", "").Replace(t)
	return fold(t)
}

// Found は、作り終えた本文 body にセルの中の語が残っているか（省いた印は数えない）。残っていれば、その 1 つを返す。
func (s *Scrubber) Found(body string) (string, bool) {
	probe := probe(body)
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
	for _, n := range s.numbers(probe) {
		if !slices.Contains(s.Allowed, n) {
			return "課題番号 " + n, true
		}
	}
	if re := s.cellRe(); re != nil && re.MatchString(probe) {
		return "セルの名前", true
	}
	return "", false
}

// Numbers は文 t の中の課題番号を、Found と同じ見方（見えない字を消し、全角を半角にし、効かない形の記号を戻す）で拾い、
// 大文字にして返す（同じ番号は 1 つ）。
func (s *Scrubber) Numbers(t string) []string {
	return s.numbers(probe(t))
}

func (s *Scrubber) numbers(probe string) []string {
	re := s.numberRe()
	if re == nil {
		return nil
	}
	var out []string
	for rest := probe; ; {
		loc := re.FindStringSubmatchIndex(rest)
		if loc == nil {
			break
		}
		n := strings.ToUpper(rest[loc[3]:loc[4]])
		if !slices.Contains(out, n) {
			out = append(out, n)
		}
		rest = rest[loc[4]:] // 後ろの区切りの字は次の番号の前の区切りにもなる
	}
	return out
}
