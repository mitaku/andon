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
		"葉を消して注釈に残す": func(p *trayPlace) {
			p.leaves = strings.ReplaceAll(p.leaves, `name: "tray `, `name: "inbox `) + "\n// {name: \"tray x\"}\n\tx := 1 // name: \"tray y\"\n"
		},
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
	if !trayLeaf.MatchString(stripGoLineComments(p.leaves)) {
		out = append(out, "internal/cli/leaves.go に andon tray の葉が無い")
	}
	return out
}

// stripGoLineComments は行の // から後ろを消す（文字列の中の // を気にしない粗い消し方。葉の名前の行より後ろの // しか消さない）。
func stripGoLineComments(s string) string {
	lines := strings.Split(s, "\n")
	for i, l := range lines {
		if j := strings.Index(l, "//"); j >= 0 {
			lines[i] = l[:j]
		}
	}
	return strings.Join(lines, "\n")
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
// tray/scripts/deploy.mjs の字面を読み（注釈は除く）、次を見る。読めない形（計算したキー・知らない広げ方・引数の組めない wrangler の呼び出し）は誤りにする。
//   - workerConfigs が組む面ごとのキーと束縛の値が決めた並びと同じで、全部の面に付く base は束縛を持たず、面ごとの入口とホスト名を使う。
//   - 組んだ設定は書き換えずにそのままファイルに書く（返したあとに束縛を足す道を塞ぐ）。
//   - 署名の鍵（--secrets-file）を渡すのは一覧の面と報告の面の deploy だけで、wrangler secret では渡さない。
var trayFaces = map[string][]string{ // 面 → 持つ束縛のキー（vars はただの値で束縛でない）
	"list":   {"assets", "d1_databases"},
	"view":   {"r2_buckets"},
	"upload": {"d1_databases", "r2_buckets"},
}

// 束縛のキーごとに決めた値の字面（空白を詰めたもの）。assets は値の中に画面のファイルの置き場を持つ
var trayBindingValues = map[string]string{"d1_databases": "[d1]", "r2_buckets": "[r2]"}

// 全部の面が持つ base のキー（束縛でない）と、値を決めたキー
var trayBaseKeys = []string{"name", "main", "compatibility_date", "account_id", "no_bundle", "workers_dev", "preview_urls", "routes"}
var trayBaseValues = map[string]string{"name": "name", "main": `join(dir, "dist/workers", file)`, "routes": "[{ pattern: host, custom_domain: true }]"}

func TestTrayFacesSeparateWorkers(t *testing.T) {
	src := mustRead(t, "tray/scripts/deploy.mjs")
	if got := trayFaceProblems(src); len(got) > 0 {
		t.Errorf("tray の Worker が ADR-0064 決めたこと 16 の分け方でない:\n%s", strings.Join(got, "\n"))
	}
	const upDeploy = `    wrangler(["deploy", "-c", file("upload")]);` + "\n"
	const cfgLine = "    const cfgs = workerConfigs(c, d1Id);\n"
	const writeLine = "    for (const [k, v] of Object.entries(cfgs)) writeFileSync(file(k), JSON.stringify(v, null, 2));\n"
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
		"Worker の名前を ' で重ねる":   {"  view: \"andon-tray-view\",", "  view: 'andon-tray-list',", "NAMES"},
		"Worker の名前を足して重ねる":    {"  view: \"andon-tray-view\",", "  view: \"andon-tray-\" + \"list\",", "NAMES"},
		"アップロードの口に署名の鍵":        {upDeploy, `    wrangler(["deploy", "-c", file("upload"), "--secrets-file", secrets]);` + "\n", "upload"},
		"報告の面に署名の鍵を渡さない":       {"wrangler([\"deploy\", \"-c\", file(\"view\"), \"--secrets-file\", secrets]);", "wrangler([\"deploy\", \"-c\", file(\"view\")]);", "view"},
		"4 つ目の面":               {"    upload: {\n", "    extra: {\n      ...base(NAMES.list, \"list.js\", c.hosts.list),\n    },\n    upload: {\n", "extra"},
		// 反論の段で見つけた素通りの形
		"前の行で鍵を渡して後の行で消す": {upDeploy, `    wrangler(["deploy", "-c", file("upload"), "--secrets-file", secrets]);` + "\n" + upDeploy, "upload"},
		"行を割って鍵を渡す":       {upDeploy, "    wrangler([\n      \"deploy\",\n      \"-c\",\n      file(\"upload\"),\n      \"--secrets-file\",\n      secrets,\n    ]);\n", "upload"},
		"' で書いて鍵を渡す":      {upDeploy, `    wrangler(['deploy', '-c', file('upload'), '--secrets-file', secrets]);` + "\n", "upload"},
		"= で鍵を渡す":         {upDeploy, "    wrangler([\"deploy\", \"-c\", file(\"upload\"), `--secrets-file=${secrets}`]);\n", "upload"},
		"secret で鍵を渡す":    {upDeploy, upDeploy + `    wrangler(["secret", "bulk", secrets, "--name", NAMES.upload]);` + "\n", "secret"},
		"引数を広げて打つ":        {upDeploy, `    wrangler([...upArgs]);` + "\n", "読めない"},
		"返したあとに束縛を足す":     {cfgLine, cfgLine + "    cfgs.view.d1_databases = cfgs.list.d1_databases;\n", "cfgs"},
		"書くときに束縛を足す":      {writeLine, "    for (const [k, v] of Object.entries(cfgs)) writeFileSync(file(k), JSON.stringify(k === \"upload\" ? { ...v, kv_namespaces: [] } : v, null, 2));\n", "書く"},
		"入口を 1 つにする":      {`    main: join(dir, "dist/workers", file),`, `    main: join(dir, "dist/workers", "local.js"),`, "main"},
		"R2 を D1 にする":     {"  const r2 = { binding: \"BUCKET\", bucket_name: NAMES.r2 };", "  const r2 = d1;", "r2"},
		"束縛の値を変える":        {"      ...base(NAMES.view, \"view.js\", c.hosts.view),\n      r2_buckets: [r2],", "      ...base(NAMES.view, \"view.js\", c.hosts.view),\n      r2_buckets: [r2, d1],", "view"},
		"wrangler を直に打つ":  {upDeploy, upDeploy + "    spawnSync(process.execPath, [wranglerJs, \"deploy\", \"-c\", file(\"upload\"), \"--secrets-file\", secrets]);\n", "wranglerJs"},
		"注釈に入れた鍵の行は数えない":  {upDeploy, "    // wrangler([\"deploy\", \"-c\", file(\"upload\")]);\n" + `    wrangler(["deploy", "-c", file("upload"), "--secrets-file", secrets]);` + "\n", "upload"},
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
	// 当たらない場合: 注釈の中の束縛の語と、dry-run の呼び出しの鍵は数えない
	if got := trayFaceProblems(strings.Replace(src, upDeploy, "    // view に kv_namespaces を足さない。cfgs は書き換えない\n"+upDeploy, 1)); len(got) > 0 {
		t.Errorf("注釈を足しただけの写しを断った: %v", got)
	}
}

func normJS(s string) string { return strings.Join(strings.Fields(s), " ") }

var jsString = regexp.MustCompile(`^(?:"([^"\\]*)"|'([^'\\]*)'|` + "`([^`$\\\\]*)`" + `)$`)

// jsLiteral は項が文字列の字面ならその中身を返す（式を含む template literal は字面でない）。
func jsLiteral(item string) (string, bool) {
	m := jsString.FindStringSubmatch(strings.TrimSpace(item))
	if m == nil {
		return "", false
	}
	return m[1] + m[2] + m[3], true
}

var workerFile = regexp.MustCompile(`^file\(\s*(?:"([a-z]+)"|'([a-z]+)')\s*\)$`)

func trayFaceProblems(src string) []string {
	var out []string
	bad := func(format string, a ...any) { out = append(out, fmt.Sprintf(format, a...)) }
	code := stripJSComments(src)
	// NAMES: 面ごとの Worker の名前が、字面の文字列で別々
	names, err := objectAfter(code, "export const NAMES = ")
	if err != nil {
		return []string{"NAMES が読めない: " + err.Error()}
	}
	seen := map[string]string{}
	for _, e := range names {
		k, v, _ := strings.Cut(e, ":")
		k = strings.TrimSpace(k)
		if _, face := trayFaces[k]; !face {
			continue
		}
		s, ok := jsLiteral(v)
		if !ok {
			bad("NAMES の %s が字面の名前でない: %q", k, strings.TrimSpace(v))
			continue
		}
		if o, dup := seen[s]; dup {
			bad("NAMES の %s と %s が同じ Worker の名前 %s", o, k, s)
		}
		seen[s] = k
	}
	if len(seen) != len(trayFaces) {
		bad("NAMES に面ごとの Worker の名前が揃わない: %v", names)
	}
	fn := strings.Index(code, "export function workerConfigs(")
	if fn < 0 {
		return append(out, "workerConfigs が読めない")
	}
	body := code[fn:]
	base, err := objectAfter(body, "const base = (name, file, host) => (")
	if err != nil {
		return append(out, "base が読めない: "+err.Error())
	}
	baseGot := map[string]string{}
	for _, e := range base {
		k, err := entryKey(e)
		if err != nil || !slices.Contains(trayBaseKeys, k) {
			bad("base（全部の面に付く）に知らないキー %q（束縛なら面ごとに要るものだけを持たせる）", e)
			continue
		}
		_, v, ok := strings.Cut(e, ":")
		if !ok {
			v = k // 短い書き方（name,）
		}
		baseGot[k] = normJS(v)
	}
	for k, want := range trayBaseValues {
		if baseGot[k] != want {
			bad("base の %s が %q（%q のはず。面ごとの名前・入口・ホスト名を使う）", k, baseGot[k], want)
		}
	}
	// d1・r2 は 1 つずつの束縛の定義
	for v, want := range map[string][]string{"d1": {`binding: "DB"`, "database_name: NAMES.d1"}, "r2": {`binding: "BUCKET"`, "bucket_name: NAMES.r2"}} {
		def, err := objectAfter(body, "const "+v+" = ")
		if err != nil || strings.Count(body, "const "+v+" ") != 1 {
			bad("束縛 %s の定義が読めない: %v", v, err)
			continue
		}
		for _, w := range want {
			if !slices.Contains(def, w) {
				bad("束縛 %s の定義に %s が無い: %v", v, w, def)
			}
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
				if normJS(fe) != w {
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
			_, fv, _ := strings.Cut(fe, ":")
			switch fk {
			case "vars":
				continue
			case "assets":
				if !strings.Contains(normJS(fv), `directory: join(dir, "dist/public")`) {
					bad("面 %s の assets が画面のファイルの置き場でない: %q", k, normJS(fv))
				}
			default:
				if w, ok := trayBindingValues[fk]; ok && normJS(fv) != w {
					bad("面 %s の %s が %q（%q のはず）", k, fk, normJS(fv), w)
				}
			}
			keys = append(keys, fk)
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
	// 組んだ設定は 1 回だけ組み、書き換えずにそのまま書く
	const cfgCall = "const cfgs = workerConfigs(c, d1Id);"
	const cfgWrite = "for (const [k, v] of Object.entries(cfgs)) writeFileSync(file(k), JSON.stringify(v, null, 2));"
	n := normJS(code)
	if strings.Count(n, cfgCall) != 1 || strings.Count(n, cfgWrite) != 1 || strings.Count(code, "cfgs") != 2 || strings.Count(code, "workerConfigs(") != 2 {
		bad("組んだ設定（cfgs）を、%s で 1 回組んで %s でそのまま書く形でない（書く前に束縛を足せる）", cfgCall, cfgWrite)
	}
	// wrangler は 1 つの口（wrangler(...)）だけで打つ
	if c := strings.Count(code, "wranglerJs"); c != 2 {
		bad("wranglerJs を %d か所で使う（wrangler の口の 1 か所のはず。口を通らない呼び出しは読めない）", c-1)
	}
	// wrangler の口は、受けた引数をそのまま wrangler に渡す（口の中で鍵を足すと、呼び出しの字面に鍵が無くても届く）。
	// 口の本体を、決めた形と空白を詰めて比べる
	if c := strings.Count(code, "wrangler ="); c != 1 {
		bad("wrangler の口を %d か所で決める（1 か所のはず）", c)
	} else if got, err := jsBlockAfter(code, "const wrangler = "); err != nil {
		bad("wrangler の口が読めない: %v", err)
	} else if normJS(got) != wranglerHelper {
		bad("wrangler の口が決めた形と違う（受けた引数を書き換えて打てる）: %s", normJS(got))
	}
	// 署名の鍵は secret で、一覧の面と報告の面だけに渡す（アップロードの口は署名の鍵に届かない）
	secret := map[string][]bool{}
	for i := 0; ; {
		j := strings.Index(code[i:], "wrangler(")
		if j < 0 {
			break
		}
		i += j + len("wrangler(")
		args, err := objectAfter(code[i:], "")
		if err != nil {
			bad("wrangler の呼び出しの引数が読めない: %q", normJS(code[i:min(len(code), i+60)]))
			continue
		}
		var vals []string
		readable := true
		for _, a := range args {
			s, ok := jsLiteral(a)
			if !ok {
				s = normJS(a)
				if strings.HasPrefix(s, "...") {
					readable = false
				}
			}
			vals = append(vals, s)
		}
		dry := slices.Contains(vals, "--dry-run")
		keys := slices.ContainsFunc(vals, func(s string) bool { return strings.Contains(s, "--secrets-file") || strings.Contains(s, "secrets") })
		switch {
		case len(vals) == 0:
			bad("wrangler の呼び出しの引数が空")
		case vals[0] == "secret":
			bad("wrangler secret で鍵を渡す: %v（署名の鍵は一覧の面と報告の面の deploy の --secrets-file で渡す）", vals)
		case vals[0] == "deploy" && dry:
		case !readable:
			bad("wrangler の呼び出しの引数が読めない（広げた引数）: %v", vals)
		case vals[0] == "deploy":
			face := ""
			for _, v := range vals {
				if m := workerFile.FindStringSubmatch(v); m != nil {
					face = m[1] + m[2]
				}
			}
			if _, ok := trayFaces[face]; !ok {
				bad("wrangler deploy の面が読めない: %v", vals)
				continue
			}
			secret[face] = append(secret[face], keys)
		case keys:
			bad("deploy でない wrangler の呼び出しが署名の鍵を渡す: %v", vals)
		}
	}
	for k := range trayFaces {
		ss, ok := secret[k]
		if !ok {
			bad("面 %s を出す wrangler deploy の行が読めない", k)
		}
		for _, s := range ss {
			if s != (k != "upload") {
				bad("面 %s に署名の鍵（--secrets-file）を渡すかが違う: %v", k, s)
			}
		}
	}
	sort.Strings(out)
	return slices.Compact(out)
}

// wranglerHelper は deploy.mjs の wrangler の口の決めた形（空白を詰めたもの）。受けた args を書き換えずに wranglerJs のあとへ広げて打つ
const wranglerHelper = "(args, { capture = false, probe = false } = {}) => { " +
	"console.error(`deploy: wrangler ${args.join(\" \")}`); " +
	"const r = spawnSync(process.execPath, [wranglerJs, ...args], { cwd: tmp, env, encoding: \"utf8\", " +
	"stdio: [\"ignore\", capture || probe ? \"pipe\" : \"inherit\", probe ? \"pipe\" : \"inherit\"], }); " +
	"if (probe) return r.status === 0 ? r.stdout : null; " +
	"if (r.status !== 0) { rmSync(tmp, { recursive: true, force: true }); " +
	"console.error(`deploy: wrangler ${args[0]} ${args[1] ?? \"\"} が落ちた（終了コード ${r.status}）。上の出力を見る。何度打ち直してもよい`); " +
	"process.exit(1); } return r.stdout ?? \"\"; }"

// jsBlockAfter は、after の直後から始まる式を、最初の { から対の } までで返す（注釈は先に除いてある前提）。
// 対が閉じなければ誤りにする（読めないものを空と取り違えない）。
func jsBlockAfter(src, after string) (string, error) {
	i := strings.Index(src, after)
	if i < 0 {
		return "", fmt.Errorf("%q が無い", after)
	}
	i += len(after)
	open := strings.Index(src[i:], "{")
	if open < 0 {
		return "", fmt.Errorf("%q のあとに { が無い", after)
	}
	// 引数の { capture … } = {} を越えて、=> のあとの本体の { を探す
	arrow := strings.Index(src[i:], "=>")
	if arrow < 0 {
		return "", fmt.Errorf("%q のあとに => が無い", after)
	}
	body := strings.Index(src[i+arrow:], "{")
	if body < 0 {
		return "", fmt.Errorf("%q の本体が無い", after)
	}
	depth := 0
	for j := i + arrow + body; j < len(src); j++ {
		switch src[j] {
		case '{':
			depth++
		case '}':
			depth--
			if depth == 0 {
				return src[i : j+1], nil
			}
		}
	}
	return "", fmt.Errorf("%q の本体の { が閉じない", after)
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

// stripJSComments は文字列（"…"・'…'・`…`）の外の // と /* */ の注釈を消す。
func stripJSComments(src string) string {
	var b strings.Builder
	for j := 0; j < len(src); j++ {
		switch c := src[j]; {
		case c == '"' || c == '\'' || c == '`':
			k := j + 1
			for k < len(src) && src[k] != c {
				if src[k] == '\\' {
					k++
				}
				k++
			}
			b.WriteString(src[j:min(len(src), k+1)])
			j = k
		case c == '/' && j+1 < len(src) && src[j+1] == '/':
			for j < len(src) && src[j] != '\n' {
				j++
			}
			if j < len(src) {
				b.WriteByte('\n')
			}
		case c == '/' && j+1 < len(src) && src[j+1] == '*':
			k := strings.Index(src[j+2:], "*/")
			if k < 0 {
				return b.String()
			}
			j += k + 3
		default:
			b.WriteByte(c)
		}
	}
	return b.String()
}

// objectAfter は src の中の after のすぐ後ろ（空白を除く）の { … } か [ … ] を、深さ 0 の , で区切った項に分けて返す。
// 注釈は先に stripJSComments で消しておく。文字列（"…"・'…'・`…`）の中の括弧と , は数えない。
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
	if i >= len(src) || (src[i] != '{' && src[i] != '[') {
		return nil, fmt.Errorf("%q の後ろが { か [ でない", after)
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
	return nil, fmt.Errorf("%q の括弧が閉じない", after)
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
		"2 つの欄で Solid を 1 系に": func(p *trayStackIn) {
			p.pkgJSON = strings.Replace(p.pkgJSON, `"dependencies": {`, `"dependencies": {"solid-js": "1.9.9",`, 1)
		},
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
	all := map[string][]string{} // 同じ依存を 2 つの欄に書いたら、どちらも見る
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
			all[name] = append(all[name], v)
		}
	}
	for name, major := range trayStack {
		vs, ok := all[name]
		if !ok {
			out = append(out, "tray/package.json にスタックの "+name+" が無い")
			continue
		}
		for _, v := range vs {
			if major != "" && !strings.HasPrefix(v, major+".") {
				out = append(out, fmt.Sprintf("tray/package.json の %s が %s（%s 系のはず）", name, v, major))
			}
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
