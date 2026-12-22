package contract

import (
	"fmt"
	"go/ast"
	"go/parser"
	"go/token"
	"io/fs"
	"path/filepath"
	"regexp"
	"slices"
	"sort"
	"strconv"
	"strings"
	"testing"
)

// unchecked は、照らさずに JSON を作る呼び出し（encoding/json の Marshal・MarshalIndent・NewEncoder と、
// この package の Marshal・WriteState）を、ファイルごとに数えた表。どれも約束の JSON（schema/ の直下の 16 本）を書かない。
// 約束の JSON は Write・Encode・EncodeLine で書く（書く前に schema と照らす。ADR-0034 決めたこと 6）。
// 呼び出しを足すとき: 約束の JSON なら照らす口で書く。約束でなければ、ここに数と理由を足す。
var unchecked = map[string]struct {
	calls map[string]int
	why   string
}{
	"internal/agy/agy.go":                      {map[string]int{"json.NewEncoder": 1}, "agy の設定（~/.gemini/antigravity-cli/settings.json。約束の外の、agy のファイル）"},
	"internal/dispatcher/publish.go":           {map[string]int{"json.MarshalIndent": 1}, "dispatcher の publish の控え（起動の回数とログに出した理由。約束の外の、dispatcher のファイル）"},
	"internal/prartifact/publish.go":           {map[string]int{"json.Marshal": 1}, "GitHub の PR の Artifact の PUT の本文（GitHub の API の形で、約束の外。ファイルに書かない）"},
	"internal/boot/boot.go":                    {map[string]int{"json.MarshalIndent": 2}, "boot の当て直しの控えと、Claude Code の settings.json（約束の外のファイル）"},
	"internal/boot/trust.go":                   {map[string]int{"json.NewEncoder": 1}, "Claude Code・Codex の信頼の設定（約束の外のファイル）"},
	"internal/delegate/cmd.go":                 {map[string]int{"contract.Marshal": 2}, "delegate show --json の出力（schema の無い見せる形）と、project.json の中の delegation（全体を Encode で照らす）"},
	"internal/delegate/delegate.go":            {map[string]int{"json.Marshal": 1}, "委譲の値を1つ読み直して確かめる途中の形（書かない）"},
	"internal/dispatcher/cpu.go":               {map[string]int{"json.Marshal": 2}, "セルの CPU の使い方の記録の行と前の記録（セルの中だけで読む、schema の無い測りの記録。dispatcher.md §2.16）"},
	"internal/dispatcher/drain.go":             {map[string]int{"json.Marshal": 1, "json.NewEncoder": 1}, "フックの出力（Claude Code への hookSpecificOutput）と、Stop の控え（schema の無い控え）"},
	"internal/dispatcher/memory.go":            {map[string]int{"json.Marshal": 1}, "memory の件数の控え（schema の無い控え）"},
	"internal/dispatcher/rewake.go":            {map[string]int{"json.Marshal": 1}, "切られたターンを起動した回数の控え（schema の無い控え）"},
	"internal/dispatcher/slots.go":             {map[string]int{"json.Marshal": 1}, "並行の枠の数の記録の行（セルの中だけで読む、schema の無い測りの記録。dispatcher.md §2.20）"},
	"internal/dispatcher/state.go":             {map[string]int{"json.MarshalIndent": 1}, "dispatcher の控え（schema の無い控え。中の通知は Save が書く前に照らす）"},
	"internal/dispatcher/wait.go":              {map[string]int{"json.Marshal": 1}, "待ち役の控え（schema の無い控え）"},
	"internal/gate/gate.go":                    {map[string]int{"json.Marshal": 2}, "条件表を重ねた途中の形（書かない。Decode で読み直す）と、信じられる PR が無いときの fix の出力（decision と reasons だけ。記録ではないので schema が無い）"},
	"internal/ledger/ledgertest/ledgertest.go": {map[string]int{"json.Marshal": 1}, "テストが偽の kanban の CLI の ready --json の返事を作る形（schema/ledger/ready.v3 と照らしてから返す。テストだけが使う）"},
	"internal/issue/create.go":                 {map[string]int{"contract.Marshal": 1}, "andon issue create --json の出力（足した課題と書いた予約キーを見せる形。予約キーは足す前に Encode で issue-keys と照らす）"},
	"internal/issue/editcheck.go":              {map[string]int{"json.NewEncoder": 1}, "PreToolUse フックの出力（Claude Code への hookSpecificOutput の deny）"},
	"internal/issue/impact.go":                 {map[string]int{"contract.Marshal": 1}, "andon issue impact の出力（schema の無い形。dispatcher が通知の detail にして照らす）"},
	"internal/issue/issue.go":                  {map[string]int{"contract.Marshal": 1}, "andon issue show の出力（読み直した report.json と kanban の項目を見せる形）"},
	"internal/issue/merge.go":                  {map[string]int{"contract.Marshal": 1, "contract.WriteState": 1, "json.Marshal": 1}, "andon issue merge の出力と merge の記録（schema の無い形）と、問いを ask に渡す形（書くのは ask で、そこで照らす）"},
	"internal/issue/resume.go":                 {map[string]int{"contract.Marshal": 1}, "andon issue resume --dry-run --json の起動の計画（schema の無い形）"},
	"internal/issue/settle.go":                 {map[string]int{"contract.Marshal": 1, "contract.WriteState": 1}, "andon issue settle の出力と settle の記録（schema の無い形）"},
	"internal/issue/reserve.go":                {map[string]int{"contract.WriteState": 1}, "予約の控え library/reserved.json（ADR-0068 決めたこと 13。読むのは andon の中の dispatcher と andon waiting list だけで、一覧は時刻と待っているものを読み直して確かめる。形は docs/contract.md §25）"},
	"internal/issue/start.go":                  {map[string]int{"contract.Marshal": 1}, "andon issue start --dry-run --json の起動の計画（schema の無い形）"},
	"internal/issue/stopcheck.go":              {map[string]int{"json.Marshal": 2}, "Stop フックの出力（Claude Code への decision）と、止めた回数の控え（schema の無い控え）"},
	"internal/otel/otel.go":                    {map[string]int{"json.NewEncoder": 1}, "ハーネスの OTLP の JSON の行（約束の外の、OpenTelemetry の形。contract.md §30）"},
	"internal/pkgversion/pkgversion.go":        {map[string]int{"json.MarshalIndent": 2}, "パッケージのバージョンの控えと andon version の出力（schema の無い形）"},
	"internal/digest/slack.go":                 {map[string]int{"json.Marshal": 1}, "Slack へ送る files の欄（約束の外の、Slack の API の形）"},
	"internal/process/process.go":              {map[string]int{"json.Marshal": 1}, "流れと状態の定義の YAML を読むための変換（書かない）"},
	"internal/retro/apply.go":                  {map[string]int{"contract.Marshal": 1, "contract.WriteState": 1}, "andon retro apply --dry-run の出力と retro-applied.json（schema の無い記録）"},
	"internal/retro/retro.go":                  {map[string]int{"contract.Marshal": 1}, "秘密を伏せたあとの出力（Redacted が照らす）"},
	"internal/redact/redact.go":                {map[string]int{"json.NewEncoder": 1}, "秘密を伏せる途中の写し（伏せたあとを呼び出し元の Write・Encode・Redacted が照らす）"},
	"internal/trace/output.go":                 {map[string]int{"json.NewEncoder": 1}, "andon issue trace の --json（schema の無い見せる形）と --otlp（約束の外の、OpenTelemetry の OTLP の JSON）"},
	"internal/trace/open.go":                   {map[string]int{"json.Marshal": 1}, "andon issue trace --open が span 1 つの大きさを測るだけ（書くのは output.go の write）"},
	"internal/tray/tray.go":                    {map[string]int{"json.Marshal": 1}, "andon tray serve の宛先の控え（セルの中だけで読む、schema の無い控え）"},
	"internal/triage/triage.go":                {map[string]int{"json.NewEncoder": 1}, "トリアージの出力（schema の無い形）"},
}

var skipped = map[string]string{
	"internal/contract": "照らす口そのもの",
	"cmd/kanban":        "kanban の CLI（別の binary）。書くのは kanban の YAML と log.jsonl で、schema/ の直下の約束ではない",
}

// TestNoUncheckedContractWrites は、照らさずに JSON を作る所が表のとおりかをソースを読んで確かめる
// （ADR-0034 受け入れ条件 6「照合を通らずに約束の JSON を書く所が無い」）。表に無い呼び出しが増えたら落ちる。
func TestNoUncheckedContractWrites(t *testing.T) {
	root := filepath.Join("..", "..")
	got := map[string]map[string]int{}
	fset := token.NewFileSet()
	err := filepath.WalkDir(root, func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		rel, _ := filepath.Rel(root, path)
		rel = filepath.ToSlash(rel)
		if d.IsDir() {
			if _, ok := skipped[rel]; ok {
				return filepath.SkipDir
			}
			if rel != "." && (strings.HasPrefix(d.Name(), ".") || d.Name() == "testdata" || d.Name() == "node_modules") {
				return filepath.SkipDir
			}
			return nil
		}
		if !strings.HasSuffix(rel, ".go") || strings.HasSuffix(rel, "_test.go") {
			return nil
		}
		f, err := parser.ParseFile(fset, path, nil, parser.SkipObjectResolution)
		if err != nil {
			return err
		}
		names := map[string]string{} // import の名前 → 数える呼び方の頭
		for _, im := range f.Imports {
			p, _ := strconv.Unquote(im.Path.Value)
			short := map[string]string{"encoding/json": "json", "andon/internal/contract": "contract"}[p]
			if short == "" {
				continue
			}
			name := short
			if im.Name != nil {
				name = im.Name.Name
			}
			names[name] = short
		}
		ast.Inspect(f, func(n ast.Node) bool {
			call, ok := n.(*ast.CallExpr)
			if !ok {
				return true
			}
			sel, ok := call.Fun.(*ast.SelectorExpr)
			if !ok {
				return true
			}
			x, ok := sel.X.(*ast.Ident)
			if !ok || names[x.Name] == "" {
				return true
			}
			key := names[x.Name] + "." + sel.Sel.Name
			switch key {
			case "json.Marshal", "json.MarshalIndent", "json.NewEncoder", "contract.Marshal", "contract.WriteState":
				if got[rel] == nil {
					got[rel] = map[string]int{}
				}
				got[rel][key]++
			}
			return true
		})
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	var bad []string
	for file, calls := range got {
		want := unchecked[file].calls
		for k, n := range calls {
			if want[k] != n {
				bad = append(bad, fmt.Sprintf("%s: %s が %d か所（表は %d）", file, k, n, want[k]))
			}
		}
	}
	for file, u := range unchecked {
		for k, n := range u.calls {
			if got[file][k] != n {
				bad = append(bad, fmt.Sprintf("%s: %s が %d か所（表は %d）", file, k, got[file][k], n))
			}
		}
		if u.why == "" {
			bad = append(bad, file+": 表に理由が無い")
		}
	}
	if len(bad) > 0 {
		sort.Strings(bad)
		bad = slices.Compact(bad)
		t.Fatalf("照らさずに JSON を作る所が表と合わない。約束の JSON なら contract.Write・Encode・EncodeLine で書き、"+
			"約束でなければ writers_test.go の表に数と理由を足す:\n  %s", strings.Join(bad, "\n  "))
	}
	n := 0
	for _, u := range unchecked {
		for _, c := range u.calls {
			n += c
		}
	}
	t.Logf("照らさずに JSON を作る所は %d ファイルの %d か所で、どれも表のとおり約束の外", len(unchecked), n)
}

// TestNoFixedTempNames は、決まった一時の名前（<path>.tmp）に書く所が無いかをソースを読んで見る。前もって置かれた symlink を辿って
// 置き場の外を書き換えるので、WriteFile・Stage で書く。見るのは「.tmp」「.temp」「_tmp」のあとに英字の続かない文字列で、毎回違う
// 名前を付ける os.CreateTemp に渡したものは除く。ほかの名前（「.new」「~」）と、2つの文字列に分けて組んだ名前は見ない。
// internal/signal/cmd.go のトークンは、前に残った写しを消してから O_EXCL と mode 600 で作り、symlink を辿らないので除く。
// internal/contract と cmd/kanban/ledger.go は、毎回違う乱数の名前を自分で組むので除く。
func TestNoFixedTempNames(t *testing.T) {
	for _, c := range []struct {
		src  string
		want int
	}{
		{`os.WriteFile(p+".tmp", b, 0o644)`, 1},
		{`os.WriteFile(p+".tmp."+pid, b, 0o644)`, 1},
		{`os.WriteFile(fmt.Sprintf("%s.tmp", p), b, 0o644)`, 1},
		{`os.WriteFile(p+".tmp-new", b, 0o644)`, 1},
		{`os.WriteFile(p+".tmp-"+pid, b, 0o644)`, 1},
		{`os.WriteFile(fmt.Sprintf("%s.tmp%d", p, 1), b, 0o644)`, 1},
		{`os.WriteFile(p+".temp", b, 0o644)`, 1},
		{`os.WriteFile(p+"_tmp", b, 0o644)`, 1},
		{`os.CreateTemp(d, n+".*.tmp")`, 0},
		{`strings.TrimSuffix(p, ".tmpl")`, 0},
	} {
		f, err := parser.ParseFile(token.NewFileSet(), "x.go", "package x\nfunc f() { "+c.src+" }", 0)
		if err != nil {
			t.Fatal(err)
		}
		if got := fixedTemps(f); len(got) != c.want {
			t.Errorf("検査が当たる場合があること: %s で %d 件, want %d", c.src, len(got), c.want)
		}
	}
	root := filepath.Join("..", "..")
	for _, top := range []string{"cmd", "internal"} {
		err := filepath.WalkDir(filepath.Join(root, top), func(path string, d fs.DirEntry, err error) error {
			if err != nil || d.IsDir() || !strings.HasSuffix(path, ".go") || strings.HasSuffix(path, "_test.go") {
				return err
			}
			fset := token.NewFileSet()
			f, err := parser.ParseFile(fset, path, nil, 0)
			if err != nil {
				return err
			}
			if rel, _ := filepath.Rel(root, path); filepath.ToSlash(rel) == "internal/signal/cmd.go" || strings.HasPrefix(filepath.ToSlash(rel), "internal/contract/") || filepath.ToSlash(rel) == "cmd/kanban/ledger.go" {
				return nil
			}
			for _, pos := range fixedTemps(f) {
				t.Errorf("%s: 決まった一時の名前を使う。contract.WriteFile か contract.Stage で書く", fset.Position(pos))
			}
			return nil
		})
		if err != nil {
			t.Fatal(err)
		}
	}
}

var fixedTempRe = regexp.MustCompile(`(\.tmp|\.temp|_tmp)([^A-Za-z]|$)`)

func fixedTemps(f *ast.File) []token.Pos {
	var out []token.Pos
	ast.Inspect(f, func(n ast.Node) bool {
		switch n := n.(type) {
		case *ast.CallExpr:
			if s, ok := n.Fun.(*ast.SelectorExpr); ok && s.Sel.Name == "CreateTemp" {
				return false
			}
		case *ast.BasicLit:
			if v, err := strconv.Unquote(n.Value); err == nil && n.Kind == token.STRING && fixedTempRe.MatchString(v) {
				out = append(out, n.Pos())
			}
		}
		return true
	})
	return out
}
