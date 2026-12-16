package andon

import (
	"encoding/json"
	"fmt"
	"os"
	"regexp"
	"slices"
	"sort"
	"strings"
	"testing"
)

// tray の決定のうち、repo の字面で確かめられるものを見る。tray のコードは走らせない（走らせるのは job tray だけ。
// TestWorkflowTrayOnlyInTrayJob）。

// ADR-0064 決めたこと 2: 名前は tray で、andon の repo の tray/ に置くサブシステムにする（別の repo にしない）。
// Workers の側（tray/ の package の名前）、セルの側（internal/tray の Go）、command（andon tray の葉）の 3 つが、この repo に揃う。
func TestTrayInThisRepo(t *testing.T) {
	in := trayPlace{
		pkgJSON: mustRead(t, "tray/package.json"),
		readme:  fileExists("tray/README.md"),
		goFiles: goFilesIn(t, "internal/tray"),
		leaves:  mustRead(t, "internal/cli/leaves.go"),
	}
	if got := trayPlaceProblems(in); len(got) > 0 {
		t.Errorf("tray が ADR-0064 決めたこと 2 の名前と置き場でない: %v", got)
	}
	// 検査が当たる場合があること: 名前を変えた・置き場を外した・command を外した写しは落ちる
	bad := map[string]func(*trayPlace){
		"package の名前を変えた":  func(p *trayPlace) { p.pkgJSON = strings.Replace(p.pkgJSON, `"name": "tray"`, `"name": "inbox"`, 1) },
		"README が無い":       func(p *trayPlace) { p.readme = false },
		"セルの側の Go が無い":     func(p *trayPlace) { p.goFiles = 0 },
		"andon tray の葉が無い": func(p *trayPlace) { p.leaves = strings.ReplaceAll(p.leaves, `name: "tray `, `name: "inbox `) },
	}
	for name, f := range bad {
		c := in
		f(&c)
		if c == in {
			t.Errorf("%s: 写しが元と同じ（自己確認が何も壊していない）", name)
			continue
		}
		if len(trayPlaceProblems(c)) == 0 {
			t.Errorf("%s: 写しを通した", name)
		}
	}
}

type trayPlace struct {
	pkgJSON string
	readme  bool
	goFiles int
	leaves  string
}

var trayLeaf = regexp.MustCompile(`name:\s*"tray [a-z]+"`)

func trayPlaceProblems(p trayPlace) []string {
	var out []string
	var pkg struct {
		Name string `json:"name"`
	}
	if err := json.Unmarshal([]byte(p.pkgJSON), &pkg); err != nil {
		out = append(out, "tray/package.json が読めない: "+err.Error())
	} else if pkg.Name != "tray" {
		out = append(out, fmt.Sprintf("tray/package.json の name が %q（tray のはず）", pkg.Name))
	}
	if !p.readme {
		out = append(out, "tray/README.md が無い")
	}
	if p.goFiles == 0 {
		out = append(out, "internal/tray に Go のファイルが無い（セルの側が別の repo にある）")
	}
	if !trayLeaf.MatchString(p.leaves) {
		out = append(out, "internal/cli/leaves.go に andon tray の葉が無い")
	}
	return out
}

func fileExists(p string) bool {
	fi, err := os.Stat(p)
	return err == nil && !fi.IsDir()
}

func goFilesIn(t *testing.T, dir string) int {
	t.Helper()
	ents, err := os.ReadDir(dir)
	if err != nil {
		t.Fatal(err)
	}
	n := 0
	for _, e := range ents {
		if !e.IsDir() && strings.HasSuffix(e.Name(), ".go") && !strings.HasSuffix(e.Name(), "_test.go") {
			n++
		}
	}
	return n
}

// ADR-0064 決めたこと 16: 3 つの面（一覧の面・報告の面・アップロードの口）は面ごとに別の Worker にし、要る束縛だけを持たせる。
// tray/scripts/deploy.mjs の workerConfigs が組む設定の字面を読み、面ごとのキーが決めた並びと同じで、署名の鍵（--secrets-file）を
// 渡す Worker が一覧の面と報告の面だけであることを見る。読めない形（計算したキー・知らない広げ方）は誤りにする。
var trayFaces = map[string][]string{ // 面 → 持つ束縛のキー（vars はただの値で束縛でない）
	"list":   {"assets", "d1_databases"},
	"view":   {"r2_buckets"},
	"upload": {"d1_databases", "r2_buckets"},
}

// 全部の面が持つ base のキー（束縛でない）
var trayBaseKeys = []string{"name", "main", "compatibility_date", "account_id", "no_bundle", "workers_dev", "preview_urls", "routes"}

func TestTrayFacesSeparateWorkers(t *testing.T) {
	src := mustRead(t, "tray/scripts/deploy.mjs")
	if got := trayFaceProblems(src); len(got) > 0 {
		t.Errorf("tray の Worker が ADR-0064 決めたこと 16 の分け方でない:\n%s", strings.Join(got, "\n"))
	}
	// 検査が当たる場合があること: 決定を破る写しはどれも落ちる
	for name, c := range map[string]struct{ old, new, want string }{
		"報告の面に D1": {"      r2_buckets: [r2],\n      vars: { LIST_ORIGIN: origin(c.hosts.list) },\n    },\n    // アップロード",
			"      r2_buckets: [r2],\n      d1_databases: [d1],\n      vars: { LIST_ORIGIN: origin(c.hosts.list) },\n    },\n    // アップロード", "view"},
		"同じ行に束縛を足す":            {"      d1_databases: [d1],\n      r2_buckets: [r2],\n", "      d1_databases: [d1], kv_namespaces: [{ binding: \"KV\", id: \"x\" }],\n      r2_buckets: [r2],\n", "kv_namespaces"},
		"短い書き方で足す":             {"      r2_buckets: [r2],\n      vars: { LIST_ORIGIN: origin(c.hosts.list) },\n    },\n    // アップロード", "      r2_buckets: [r2],\n      services,\n      vars: { LIST_ORIGIN: origin(c.hosts.list) },\n    },\n    // アップロード", "services"},
		"広げて足す":                {"      ...base(NAMES.upload, \"upload.js\", c.hosts.upload),\n", "      ...base(NAMES.upload, \"upload.js\", c.hosts.upload),\n      ...more,\n", "more"},
		"計算したキー":               {"      ...base(NAMES.view, \"view.js\", c.hosts.view),\n", "      ...base(NAMES.view, \"view.js\", c.hosts.view),\n      [\"d1_\" + \"databases\"]: [d1],\n", "読めない"},
		"base に束縛":             {"    routes: [{ pattern: host, custom_domain: true }],\n", "    routes: [{ pattern: host, custom_domain: true }],\n    kv_namespaces: [],\n", "base"},
		"一覧の面の画面を外す":           {"      assets: {", "      x_assets: {", "list"},
		"2 つの面を 1 つの Worker に": {"...base(NAMES.view, \"view.js\", c.hosts.view)", "...base(NAMES.list, \"list.js\", c.hosts.view)", "view"},
		"Worker の名前を重ねる":       {"  view: \"andon-tray-view\",", "  view: \"andon-tray-list\",", "NAMES"},
		"アップロードの口に署名の鍵":        {"wrangler([\"deploy\", \"-c\", file(\"upload\")]);", "wrangler([\"deploy\", \"-c\", file(\"upload\"), \"--secrets-file\", secrets]);", "upload"},
		"報告の面に署名の鍵を渡さない":       {"wrangler([\"deploy\", \"-c\", file(\"view\"), \"--secrets-file\", secrets]);", "wrangler([\"deploy\", \"-c\", file(\"view\")]);", "view"},
		"4 つ目の面":               {"    upload: {\n", "    extra: {\n      ...base(NAMES.list, \"list.js\", c.hosts.list),\n    },\n    upload: {\n", "extra"},
	} {
		if !strings.Contains(src, c.old) {
			t.Errorf("%s: 書き換える元 %q が deploy.mjs に無い（自己確認が何も見ていない）", name, c.old)
			continue
		}
		got := strings.Join(trayFaceProblems(strings.Replace(src, c.old, c.new, 1)), "\n")
		if !strings.Contains(got, c.want) {
			t.Errorf("%s: 理由に %q が出ない（素通りした）: %q", name, c.want, got)
		}
	}
}

func trayFaceProblems(src string) []string {
	var out []string
	bad := func(format string, a ...any) { out = append(out, fmt.Sprintf(format, a...)) }
	// NAMES: 面ごとの Worker の名前が別々
	names, err := objectAfter(src, "export const NAMES = ")
	if err != nil {
		return []string{"NAMES が読めない: " + err.Error()}
	}
	seen := map[string]string{}
	for _, e := range names {
		k, v, ok := strings.Cut(e, ":")
		k, v = strings.TrimSpace(k), strings.TrimSpace(v)
		if _, face := trayFaces[k]; !ok || !face {
			continue
		}
		if o, dup := seen[v]; dup {
			bad("NAMES の %s と %s が同じ Worker の名前 %s", o, k, v)
		}
		seen[v] = k
	}
	if len(seen) != len(trayFaces) && len(out) == 0 {
		bad("NAMES に面ごとの Worker の名前が揃わない: %v", names)
	}
	fn := strings.Index(src, "export function workerConfigs(")
	if fn < 0 {
		return append(out, "workerConfigs が読めない")
	}
	body := src[fn:]
	base, err := objectAfter(body, "const base = (name, file, host) => (")
	if err != nil {
		return append(out, "base が読めない: "+err.Error())
	}
	for _, e := range base {
		k, err := entryKey(e)
		if err != nil || !slices.Contains(trayBaseKeys, k) {
			bad("base（全部の面に付く）に知らないキー %q（束縛なら面ごとに要るものだけを持たせる）", e)
		}
	}
	faces, err := objectAfter(body, "return ")
	if err != nil {
		return append(out, "workerConfigs の返す設定が読めない: "+err.Error())
	}
	got := map[string]bool{}
	for _, e := range faces {
		k, v, ok := strings.Cut(e, ":")
		k = strings.TrimSpace(k)
		want, known := trayFaces[k]
		if !ok || !known {
			bad("知らない面 %q（面は list・view・upload の 3 つ）", strings.TrimSpace(e))
			continue
		}
		got[k] = true
		entries, err := objectAfter(v, "")
		if err != nil {
			bad("面 %s が読めない: %v", k, err)
			continue
		}
		var keys []string
		spread := false
		for _, fe := range entries {
			if strings.HasPrefix(fe, "...") {
				w := fmt.Sprintf(`...base(NAMES.%s, "%s.js", c.hosts.%s)`, k, k, k)
				if strings.Join(strings.Fields(fe), " ") != w {
					bad("面 %s の広げ方 %q は読めない（%s のはず）", k, fe, w)
				}
				spread = true
				continue
			}
			fk, err := entryKey(fe)
			if err != nil {
				bad("面 %s のキーが読めない: %q", k, fe)
				continue
			}
			if fk != "vars" {
				keys = append(keys, fk)
			}
		}
		if !spread {
			bad("面 %s が base を持たない（別の Worker の名前・入口・ホスト名が無い）", k)
		}
		sort.Strings(keys)
		if !slices.Equal(keys, want) {
			bad("面 %s の束縛が %v（%v のはず）", k, keys, want)
		}
	}
	for k := range trayFaces {
		if !got[k] {
			bad("面 %s の Worker が無い", k)
		}
	}
	// 署名の鍵は secret で、一覧の面と報告の面だけに渡す（アップロードの口は署名の鍵に届かない）
	deploy := regexp.MustCompile(`wrangler\(\["deploy", "-c", file\("([a-z]+)"\)([^\n]*)\);`)
	secret := map[string]bool{}
	for _, m := range deploy.FindAllStringSubmatch(src, -1) {
		secret[m[1]] = strings.Contains(m[2], "--secrets-file")
	}
	for k := range trayFaces {
		s, ok := secret[k]
		switch {
		case !ok:
			bad("面 %s を出す wrangler deploy の行が読めない", k)
		case s != (k != "upload"):
			bad("面 %s に署名の鍵（--secrets-file）を渡すかが違う: %v", k, s)
		}
	}
	sort.Strings(out)
	return out
}

var entryKeyRe = regexp.MustCompile(`^([A-Za-z_$][\w$]*)\s*(:|$)`)

// entryKey は object の 1 つの項（"key: 値" か短い書き方の "key"）のキー。計算したキー・引用符のキー・広げ方は読めない。
func entryKey(e string) (string, error) {
	m := entryKeyRe.FindStringSubmatch(strings.TrimSpace(e))
	if m == nil {
		return "", fmt.Errorf("読めない項 %q", e)
	}
	return m[1], nil
}

// objectAfter は src の中の after のすぐ後ろ（空白を除く）の { … } を、深さ 0 の , で区切った項に分けて返す。
// 文字列（"…"・'…'・`…`）と注釈（// …）の中の括弧と , は数えない。
func objectAfter(src, after string) ([]string, error) {
	i := 0
	if after != "" {
		i = strings.Index(src, after)
		if i < 0 {
			return nil, fmt.Errorf("%q が無い", after)
		}
		i += len(after)
	}
	for i < len(src) && strings.ContainsRune(" \t\n", rune(src[i])) {
		i++
	}
	if i >= len(src) || src[i] != '{' {
		return nil, fmt.Errorf("%q の後ろが { でない", after)
	}
	var items []string
	depth, start := 0, i+1
	for j := i; j < len(src); j++ {
		switch c := src[j]; c {
		case '"', '\'', '`':
			k := j + 1
			for k < len(src) && src[k] != c {
				if src[k] == '\\' {
					k++
				}
				k++
			}
			j = k
		case '/':
			if j+1 < len(src) && src[j+1] == '/' {
				for j < len(src) && src[j] != '\n' {
					j++
				}
				start = trimComment(src, start, j)
			}
		case '{', '[', '(':
			depth++
		case '}', ']', ')':
			depth--
			if depth == 0 {
				if s := strings.TrimSpace(src[start:j]); s != "" {
					items = append(items, s)
				}
				return items, nil
			}
		case ',':
			if depth == 1 {
				if s := strings.TrimSpace(src[start:j]); s != "" {
					items = append(items, s)
				}
				start = j + 1
			}
		}
	}
	return nil, fmt.Errorf("%q の { が閉じない", after)
}

// trimComment は項の頭に来た注釈の行を飛ばす（項が注釈だけで始まるとき、次の行から項にする）。
func trimComment(src string, start, end int) int {
	if strings.TrimSpace(src[start:end]) == "" || strings.HasPrefix(strings.TrimSpace(src[start:end]), "//") {
		return end + 1
	}
	return start
}

// ADR-0064 決めたこと 25: スタックは Solid 2.0・UI SDK・StyleX・Workers（wrangler 4）で、どの依存も範囲でなく 1 つのバージョンを書く。
// パッケージの管理は Bun（repo の mise.toml に 1 つのバージョンで置き、tray/bun.lock を持つ）。
var trayStack = map[string]string{ // 依存 → 求める major（空なら在るだけ）
	"solid-js":             "2",
	"@solidjs/web":         "2",
	"@solidjs/router":      "2",
	"@solidjs/vite-plugin": "",
	"@ui-sdk/solid":        "",
	"@stylexjs/stylex":     "",
	"vite":                 "",
	"wrangler":             "4",
}

func TestTrayStackPinned(t *testing.T) {
	in := trayStackIn{pkgJSON: mustRead(t, "tray/package.json"), mise: mustRead(t, "mise.toml"), lock: fileExists("tray/bun.lock")}
	if got := trayStackProblems(in); len(got) > 0 {
		t.Errorf("tray のスタックが ADR-0064 決めたこと 25 と違う:\n%s", strings.Join(got, "\n"))
	}
	// 検査が当たる場合があること
	for name, f := range map[string]func(*trayStackIn){
		"範囲で書く": func(p *trayStackIn) { p.pkgJSON = strings.Replace(p.pkgJSON, `"vite": "`, `"vite": "^`, 1) },
		"~ で書く": func(p *trayStackIn) { p.pkgJSON = strings.Replace(p.pkgJSON, `"marked": "`, `"marked": "~`, 1) },
		"タグで書く": func(p *trayStackIn) {
			p.pkgJSON = regexp.MustCompile(`"typescript": "[^"]+"`).ReplaceAllString(p.pkgJSON, `"typescript": "latest"`)
		},
		"Solid を 1 系に": func(p *trayStackIn) {
			p.pkgJSON = regexp.MustCompile(`"solid-js": "[^"]+"`).ReplaceAllString(p.pkgJSON, `"solid-js": "1.9.9"`)
		},
		"wrangler を外す": func(p *trayStackIn) {
			p.pkgJSON = regexp.MustCompile(`\s*"wrangler": "[^"]+",?`).ReplaceAllString(p.pkgJSON, "")
		},
		"StyleX を外す": func(p *trayStackIn) {
			p.pkgJSON = strings.Replace(p.pkgJSON, `"@stylexjs/stylex"`, `"@emotion/css"`, 1)
		},
		"overrides に範囲": func(p *trayStackIn) {
			p.pkgJSON = strings.Replace(p.pkgJSON, `"private": true,`, `"private": true, "overrides": {"vite": ">=8"},`, 1)
		},
		"Bun の lock が無い": func(p *trayStackIn) { p.lock = false },
		"Bun を範囲で置く": func(p *trayStackIn) {
			p.mise = regexp.MustCompile(`(?m)^bun = "[^"]+"`).ReplaceAllString(p.mise, `bun = "latest"`)
		},
	} {
		c := in
		f(&c)
		if c == in {
			t.Errorf("%s: 写しが元と同じ（自己確認が何も壊していない）", name)
			continue
		}
		if len(trayStackProblems(c)) == 0 {
			t.Errorf("%s: 写しを通した", name)
		}
	}
}

type trayStackIn struct {
	pkgJSON, mise string
	lock          bool
}

var exactVersion = regexp.MustCompile(`^[0-9]+\.[0-9]+\.[0-9]+(-[0-9A-Za-z.-]+)?$`)
var miseBunExact = regexp.MustCompile(`(?m)^bun = "[0-9]+\.[0-9]+\.[0-9]+"$`)

func trayStackProblems(in trayStackIn) []string {
	var out []string
	var pkg map[string]json.RawMessage
	if err := json.Unmarshal([]byte(in.pkgJSON), &pkg); err != nil {
		return []string{"tray/package.json が読めない: " + err.Error()}
	}
	all := map[string]string{}
	// 依存のバージョンを書く欄は全部 1 つのバージョン。overrides・resolutions の値も同じ
	for _, field := range []string{"dependencies", "devDependencies", "peerDependencies", "optionalDependencies", "overrides", "resolutions"} {
		raw, ok := pkg[field]
		if !ok {
			continue
		}
		var deps map[string]string
		if err := json.Unmarshal(raw, &deps); err != nil {
			out = append(out, fmt.Sprintf("tray/package.json の %s が名前とバージョンの組でない: %v", field, err))
			continue
		}
		for name, v := range deps {
			if !exactVersion.MatchString(v) {
				out = append(out, fmt.Sprintf("tray/package.json の %s の %s が 1 つのバージョンでない: %q", field, name, v))
			}
			all[name] = v
		}
	}
	for name, major := range trayStack {
		v, ok := all[name]
		switch {
		case !ok:
			out = append(out, "tray/package.json にスタックの "+name+" が無い")
		case major != "" && !strings.HasPrefix(v, major+"."):
			out = append(out, fmt.Sprintf("tray/package.json の %s が %s（%s 系のはず）", name, v, major))
		}
	}
	if !in.lock {
		out = append(out, "tray/bun.lock が無い（パッケージの管理は Bun）")
	}
	if !miseBunExact.MatchString(in.mise) {
		out = append(out, "mise.toml に Bun が 1 つのバージョンで無い")
	}
	sort.Strings(out)
	return out
}
