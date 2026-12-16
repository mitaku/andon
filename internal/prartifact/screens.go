package prartifact

import (
	"encoding/base64"
	"fmt"
	"html"
	"strings"
)

// ScreenPair は「画面の前後」の 1 組。画像は PNG に書き直した中身。Before が nil なら前の無い新しい画面。
type ScreenPair struct {
	Title, Note   string // Note は画面の所に書く注記（撮った commit が判定した head と違う）。空なら書かない
	Before, After []byte
}

// screensCSS は見比べ方を切り替える CSS。script を使わず、ラジオボタンの選びで切り替える（ADR-0085 決めたこと 9。
// 見本も script を使っていない）。前と後の画像は 1 枚ずつだけ埋め込み、並べる形と重ねる形は同じ画像の置き方を変えて作る。
const screensCSS = `body{font-family:system-ui,sans-serif;margin:16px;color:#1f2328;background:#fff}
h1{font-size:20px}h2{font-size:16px;margin:24px 0 8px}p.note{color:#59636e}
section{border-top:1px solid #d1d9e0;padding-top:4px}
input{position:absolute;opacity:0;pointer-events:none}
.modes{display:flex;gap:4px;margin:8px 0}
.modes label{border:1px solid #d1d9e0;border-radius:6px;padding:2px 10px;cursor:pointer;font-size:13px}
.view{display:grid;grid-template-columns:1fr 1fr;gap:8px;align-items:start}
.view figure{margin:0;grid-row:1}
.view .before{grid-column:1}.view .after{grid-column:2}
.view.one{grid-template-columns:1fr}.view.one .after{grid-column:1}
.view img{max-width:100%;height:auto;display:block;border:1px solid #d1d9e0}
.view figcaption{font-size:13px;color:#59636e}
.m-side:checked~.modes .l-side,.m-after:checked~.modes .l-after,.m-before:checked~.modes .l-before,.m-half:checked~.modes .l-half,.m-diff:checked~.modes .l-diff{background:#ddf4ff;border-color:#54aeff}
.m-after:checked~.view,.m-before:checked~.view,.m-half:checked~.view,.m-diff:checked~.view{grid-template-columns:1fr}
.m-after:checked~.view figure,.m-before:checked~.view figure,.m-half:checked~.view figure,.m-diff:checked~.view figure{grid-column:1;grid-row:1}
.m-after:checked~.view figcaption,.m-before:checked~.view figcaption,.m-half:checked~.view figcaption,.m-diff:checked~.view figcaption{visibility:hidden}
.m-after:checked~.view .before{visibility:hidden}
.m-before:checked~.view .after{visibility:hidden}
.m-half:checked~.view .after{opacity:.5}
.m-diff:checked~.view .after img{mix-blend-mode:difference}
`

// ScreensHTML は画面の前後の組を 1 枚の HTML に組む（ADR-0085 決めたこと 9）。画像は data: の URL で埋め込み、script も外の URL も
// 使わない。note が空でなければ先頭の段落に書く（作った時の commit が判定した head と違うとき。決めたこと 11）。
func ScreensHTML(pairs []ScreenPair, note string) string {
	var b strings.Builder
	b.WriteString("<!doctype html>\n<html lang=\"ja\">\n<head>\n<meta charset=\"utf-8\">\n<title>" + NameScreens + "</title>\n<style>\n" + screensCSS + "</style>\n</head>\n<body>\n")
	b.WriteString("<h1>" + NameScreens + "</h1>\n")
	if note != "" {
		fmt.Fprintf(&b, "<p class=\"note\">%s</p>\n", html.EscapeString(note))
	}
	b.WriteString("<p class=\"note\">画面ごとに、並べる・後・前・半分ずつ重ねる・違う所（重ねて色の差を出す）を選んで見比べられます。</p>\n")
	for i, p := range pairs {
		n := fmt.Sprintf("s%d", i+1)
		fmt.Fprintf(&b, "<section>\n<h2>%s</h2>\n", html.EscapeString(p.Title))
		if p.Note != "" {
			fmt.Fprintf(&b, "<p class=\"note\">%s</p>\n", html.EscapeString(p.Note))
		}
		if p.Before == nil {
			b.WriteString("<p class=\"note\">新しい画面なので、前の画像は無い。</p>\n<div class=\"view one\">\n")
			fmt.Fprintf(&b, "<figure class=\"after\"><figcaption>後</figcaption><img alt=\"後\" src=\"%s\"></figure>\n</div>\n</section>\n", dataURL(p.After))
			continue
		}
		modes := []struct{ key, label string }{{"side", "並べる"}, {"after", "後"}, {"before", "前"}, {"half", "半分ずつ重ねる"}, {"diff", "違う所"}}
		for j, m := range modes {
			checked := ""
			if j == 0 {
				checked = " checked"
			}
			fmt.Fprintf(&b, "<input type=\"radio\" class=\"m-%s\" name=\"%s\" id=\"%s-%s\"%s>\n", m.key, n, n, m.key, checked)
		}
		b.WriteString("<div class=\"modes\">")
		for _, m := range modes {
			fmt.Fprintf(&b, "<label class=\"l-%s\" for=\"%s-%s\">%s</label>", m.key, n, m.key, m.label)
		}
		b.WriteString("</div>\n<div class=\"view\">\n")
		fmt.Fprintf(&b, "<figure class=\"before\"><figcaption>前</figcaption><img alt=\"前\" src=\"%s\"></figure>\n", dataURL(p.Before))
		fmt.Fprintf(&b, "<figure class=\"after\"><figcaption>後</figcaption><img alt=\"後\" src=\"%s\"></figure>\n", dataURL(p.After))
		b.WriteString("</div>\n</section>\n")
	}
	b.WriteString("</body>\n</html>\n")
	return b.String()
}

func dataURL(png []byte) string {
	return "data:image/png;base64," + base64.StdEncoding.EncodeToString(png)
}
