package trace

import (
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"unicode"
	"unicode/utf8"
)

// 知識の読み（ADR-0061 決めたこと 15・16）: 課題のセッションが読んだセルの wiki のページと、目録を読んだ回数。
// 数えるのは、ファイルを読むツール（Read）の span の file_path と、Bash の span の全文 full_command に、
// wiki の置き場の下のパスが出たものである。ページは wiki の層（entities/・topics/・sources/ の下の .md と overview.md）で、
// 目録（index.md）はページと分けて数える。log.md と元資料（raw/）は数えない。

// WikiDir はセルの wiki の置き場（セルの repo の wiki/。ANDON_WORKSPACE。既定 /workspace。ADR-0016）。
func WikiDir() string {
	ws := os.Getenv("ANDON_WORKSPACE")
	if ws == "" {
		ws = "/workspace"
	}
	return filepath.Join(ws, "wiki")
}

// Knowledge は outcome.json の breakdown.knowledge（schema/outcome.schema.json）。
type Knowledge struct {
	IndexReads int        `json:"index_reads"`
	Pages      []PageRead `json:"pages"`
}

// PageRead は wiki のページ 1 枚の読まれた数（パスは wiki の置き場からの相対パス）。
type PageRead struct {
	Path  string `json:"path"`
	Reads int    `json:"reads"`
}

// relWiki は wiki/ から始まる相対パスの始まり（パスの文字でない文字のあと。docs/wiki/ のような別の置き場の wiki/ は数えない）。
var relWiki = regexp.MustCompile(`(?:^|[^A-Za-z0-9_.@+/~-])wiki/`)

// WikiRefs は文 text に出る wiki のページ（相対パスの名前の順。重ならない）と、目録が出たか。
// wiki は置き場の絶対パス。text の中の、置き場の絶対パスの下のパスと、語の切れ目から始まる wiki/ の下のパスを数える。
func WikiRefs(text, wiki string) (pages []string, index bool) {
	seen := map[string]bool{}
	prefix := ""
	if wiki != "" {
		prefix = filepath.Clean(wiki) + "/"
	}
	// stop は text の j から新しいパスが始まるか（前の名前に入れない）。
	stop := func(j int) bool {
		if prefix != "" && strings.HasPrefix(text[j:], prefix) {
			return true
		}
		if !strings.HasPrefix(text[j:], "wiki/") {
			return false
		}
		r, _ := utf8.DecodeLastRuneInString(text[:j])
		return !asciiPathRune(r) && r != '/' && r != '~'
	}
	take := func(from int) int {
		rel, next := wikiName(text, from, stop)
		switch wikiKind(rel) {
		case "index":
			index = true
		case "page":
			seen[rel] = true
		}
		return next
	}
	if prefix != "" {
		for pos := 0; ; {
			i := strings.Index(text[pos:], prefix)
			if i < 0 {
				break
			}
			pos = take(pos + i + len(prefix))
		}
	}
	pos := 0
	for _, m := range relWiki.FindAllStringIndex(text, -1) {
		if m[1] >= pos {
			pos = take(m[1])
		}
	}
	for p := range seen {
		pages = append(pages, p)
	}
	sort.Strings(pages)
	return pages, index
}

// wikiName は text の from から読む、wiki の置き場からの相対パス（.md で終わる）と、次に探す位置。パスでなければ空。
// 名前の字は ASCII のパスの文字と、ASCII の外の文字・結合の印・数字と中黒（topics/日本語.md・topics/検査・手順.md）。
// ほかの句読点・括弧・空白は名前に入れない（「wiki/topics/a.md」の括弧は文の字）。
// .md の後ろが ASCII のパスの文字か / なら名前はまだ続き（www.mdpi.com.md）、続いた先が .md で終わらなければ別の名前
// 〈a.md.bak・a.mdx〉なので捨てる。.md の後ろが ASCII の外の文字なら、空白を置かない文の続き（wiki/topics/a.mdを読む）と
// してそこで切る。stop が新しいパスの始まりと言う所（設計とwiki/topics/a.md の wiki/）でも名前を切る。
func wikiName(text string, from int, stop func(int) bool) (string, int) {
	j := from
	for j < len(text) {
		if j > from && stop(j) {
			break
		}
		r, size := utf8.DecodeRuneInString(text[j:])
		if r != '/' && !nameRune(r) {
			break
		}
		j += size
		if !strings.HasSuffix(text[from:j], ".md") {
			continue
		}
		if nameEnd(text, j) {
			end := lastEnd(text, from, j, stop)
			return text[from:end], end
		}
	}
	return "", j
}

// nameEnd は text の j の手前の .md で名前を終えてよいか（後ろが文の終わり・ASCII の外の字・パスの字でない ASCII の字）。
func nameEnd(text string, j int) bool {
	n, _ := utf8.DecodeRuneInString(text[j:])
	return j == len(text) || n >= utf8.RuneSelf || (n != '/' && !asciiPathRune(n))
}

// lastEnd は j で終えてよい名前の、同じ名前の字（/ を除く）の並びの中で終えてよい一番後ろの位置
// （wiki/topics/日本語.md補足.md は 補足.md まで読む）。
func lastEnd(text string, from, j int, stop func(int) bool) int {
	end := j
	for k := j; k < len(text) && !stop(k); {
		r, size := utf8.DecodeRuneInString(text[k:])
		if !nameRune(r) {
			break
		}
		k += size
		if strings.HasSuffix(text[from:k], ".md") && nameEnd(text, k) {
			end = k
		}
	}
	return end
}

// asciiPathRune は ASCII のパスの文字（英数字と _.@+-）。
func asciiPathRune(r rune) bool {
	return r < utf8.RuneSelf && (r >= 'a' && r <= 'z' || r >= 'A' && r <= 'Z' || r >= '0' && r <= '9' || strings.ContainsRune("_.@+-", r))
}

// nameRune は wiki のページのパスの名前の字 1 つ。
func nameRune(r rune) bool {
	if r < utf8.RuneSelf {
		return asciiPathRune(r)
	}
	return unicode.IsLetter(r) || unicode.IsMark(r) || unicode.IsNumber(r) || r == '・'
}

// wikiKind は wiki の置き場からの相対パスの種類: index（目録）・page（wiki の層のページ）・空（数えない）。
func wikiKind(rel string) string {
	rel = filepath.ToSlash(rel)
	if rel != filepath.ToSlash(filepath.Clean(rel)) || strings.HasPrefix(rel, "../") || strings.HasPrefix(rel, "/") {
		return ""
	}
	switch rel {
	case "index.md":
		return "index"
	case "overview.md":
		return "page"
	}
	for _, seg := range strings.Split(rel, "/") {
		if seg == "" || strings.HasPrefix(seg, ".") {
			return "" // 隠しファイルと .. は数えない（schema の path の pattern と同じ線）
		}
	}
	for _, d := range []string{"entities/", "topics/", "sources/"} {
		if strings.HasPrefix(rel, d) && strings.HasSuffix(rel, ".md") {
			return "page"
		}
	}
	return ""
}

// knowledge は span のうち Read と Bash のツールの記録から、知識の読みを数える。1 つのツールの記録の中で同じページが
// 何度出ても 1 回に数える。wiki が空なら、wiki/ から始まる相対パスだけを数える。
func knowledge(spans []*span, wiki string) *Knowledge {
	k := &Knowledge{Pages: []PageRead{}}
	reads := map[string]int{}
	for _, sp := range spans {
		if sp.name != "claude_code.tool" {
			continue
		}
		name, _ := sp.attrs["tool_name"].(string)
		if name == "" {
			name, _ = sp.attrs["gen_ai.tool.name"].(string)
		}
		var pages []string
		var index bool
		switch name {
		case "Read":
			p, _ := sp.attrs["file_path"].(string)
			if p == "" || wiki == "" || !filepath.IsAbs(p) {
				continue
			}
			rel, err := filepath.Rel(filepath.Clean(wiki), filepath.Clean(p))
			if err != nil {
				continue
			}
			switch wikiKind(rel) {
			case "index":
				index = true
			case "page":
				pages = []string{filepath.ToSlash(rel)}
			}
		case "Bash":
			cmd, _ := sp.attrs["full_command"].(string)
			pages, index = WikiRefs(cmd, wiki)
		default:
			continue
		}
		if index {
			k.IndexReads++
		}
		for _, p := range pages {
			reads[p]++
		}
	}
	for p, n := range reads {
		k.Pages = append(k.Pages, PageRead{Path: p, Reads: n})
	}
	sort.Slice(k.Pages, func(i, j int) bool {
		if k.Pages[i].Reads != k.Pages[j].Reads {
			return k.Pages[i].Reads > k.Pages[j].Reads
		}
		return k.Pages[i].Path < k.Pages[j].Path
	})
	return k
}
