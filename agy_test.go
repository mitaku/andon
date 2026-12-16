package andon

import (
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"testing"
)

// ADR-0070 決めたこと 23: agy の資格情報は agy がセルで自分の置き場のファイルに置き、Andon はそのファイルを読まず、書かず、写さない。
// セルに keyring を用意しない（決めたこと 25 の「D-Bus と keyring の道具は image に入れない」も同じ）。
// Andon が配って動かすもの（テストでない Go・package/・image/・init/）について、次を見る。
//   - agy の資格情報のファイルの名前を書かない。字面の文字列の片をつないで組む形（+ でつなぐ・引用符を並べる。行を割っても）も、つないでから見る。
//   - keyring と D-Bus の道具・D-Bus のセッションを入れない・起動しない・渡さない。行の継続（\ の改行）は 1 行につないで見る。
//
// 置き場ごと写す形（~/.gemini を丸ごと cp するなど）と、変数や書式で名前を組む形は字面に出ないので、ここでは見ない。
var agyCredentialNames = regexp.MustCompile(`antigravity-oauth|oauth-token|plugin-secrets|credential-user-scope`)

// keyring と D-Bus の道具とセッションの字面。apt の署名の鍵（/etc/apt/keyrings・*-archive-keyring・*-keyring.gpg・--keyring）は
// keyring の道具でないので、先に除いてから見る。libdbus-1 のような D-Bus を話すだけのライブラリも当てない（\bdbus\b は lib の続きに当たらない）
// literalJoin は、字面の文字列の片の継ぎ目（閉じる引用符・空白と改行・+・開く引用符）。消すと片がつながる
var literalJoin = regexp.MustCompile("[\"'`]\\s*(?:\\+\\s*)?[\"'`]")

var keyringTools = regexp.MustCompile(`(?i)keyring|libsecret|secret-tool|kwallet|\bdbus\b|DBUS_[A-Z_]*ADDRESS|/run/(?:user/[^/\s"']+/bus|dbus)\b`)
var aptKeyrings = regexp.MustCompile(`(?i)/etc/apt/keyrings|/usr/share/keyrings|[\w.+-]*archive-keyring[\w.+-]*|[\w.+-]+-keyring\.gpg|--keyring\b`)

func TestAgyCredentialsLeftToAgy(t *testing.T) {
	code, err := readTree(".", "cmd", "internal", "package", "image", "init")
	if err != nil {
		t.Fatal(err)
	}
	for _, f := range []string{"embed.go"} {
		code[f] = mustRead(t, f)
	}
	for _, want := range []string{"internal/agy/agy.go", "image/Dockerfile", "package/compose.yaml"} {
		if _, ok := code[want]; !ok {
			t.Fatalf("読んだ置き場に %s が無い（検査が何も見ていない）", want)
		}
	}
	if got := agyCredentialProblems(code); len(got) > 0 {
		t.Errorf("agy の資格情報の扱いが ADR-0070 決めたこと 23 と違う:\n%s", strings.Join(got, "\n"))
	}

	// 検査が当たる場合があること: 決定を破る写しはどれも落ちる
	for name, c := range map[string]struct{ file, add string }{
		"Go がトークンを読む":            {"internal/agy/agy.go", "\nvar tok = \".gemini/antigravity-cli/antigravity-oauth-token\"\n"},
		"boot が秘密の置き場を写す":        {"internal/boot/agy.go", "\n// cp ~/.config/antigravity/plugin-secrets.json\nvar p = \"plugin-secrets.json\"\n"},
		"skill が担当に読ませる":         {"package/skills/worker/SKILL.md", "\n`cat ~/.config/antigravity/credential-user-scope` を読む。\n"},
		"image に keyring を入れる":   {"image/Dockerfile", "\nRUN apt-get install -y gnome-keyring libsecret-1-0\n"},
		"image に D-Bus を入れる":     {"image/Dockerfile", "\nRUN apt-get install -y dbus\n"},
		"compose で D-Bus を渡す":    {"package/compose.yaml", "\n      DBUS_SESSION_BUS_ADDRESS: unix:path=/run/user/1000/bus\n"},
		"image の台本で keyring を起動": {"image/profile.d/x.sh", "\neval \"$(GNOME-KEYRING-daemon --start)\"\n"},
		// 反論の段で見つけた素通りの形
		"行を継いで名前を割る":              {"image/Dockerfile", "\nRUN apt-get install -y gnome-\\\nkeyring\n"},
		"変数で名前を組む":                {"image/Dockerfile", "\nARG K=gnome\nRUN apt-get install -y ${K}-keyring\n"},
		"Go が D-Bus を起動する":        {"internal/boot/agy.go", "\nvar _ = exec.Command(\"dbus-daemon\", \"--session\")\n"},
		"Go が D-Bus の変数を置く":       {"internal/boot/agy.go", "\nvar _ = os.Setenv(\"DBUS_SESSION_BUS_ADDRESS\", \"unix:path=/tmp/bus\")\n"},
		"template が D-Bus の変数を渡す": {"package/templates/agy-review.md", "\ncommand: env DBUS_SESSION_BUS_ADDRESS=unix:path=/tmp/bus agy\n"},
		"compose でホストの bus を載せる":  {"package/compose.yaml", "\n      - /run/user/1000/bus:/run/user/1000/bus\n"},
		"名前を 2 つに割る":              {"internal/agy/agy.go", "\nvar tok = \"antigravity-\" + \"oauth-token\"\n"},
		"名前を後ろで割る":                {"internal/agy/agy.go", "\nvar tok = \"antigravity-oauth\" + \"-token\"\n"},
	} {
		// 足した行だけが当たりうる（ほかのファイルは上で通った）ので、書き換えたファイルだけを見る
		if len(agyCredentialProblems(map[string]string{c.file: code[c.file] + c.add})) == 0 {
			t.Errorf("%s: 写しを通した", name)
		}
	}
	// 当たらない場合: apt の鍵の置き場と、D-Bus を話すだけのライブラリと、注釈は通す
	ok := map[string]string{"image/Dockerfile": "# keyring は入れない（gnome-keyring も dbus も）\n" +
		"RUN install -d /etc/apt/keyrings && curl -o /usr/share/keyrings/x-archive-keyring.gpg https://example.com/k \\\n" +
		"  && apt-get install -y debian-archive-keyring libdbus-1-3 && gpg --keyring /tmp/k.gpg --list-keys\n",
		"internal/x/x.go": "// D-Bus の keyring は使わない\npackage x\n"}
	if got := agyCredentialProblems(ok); len(got) > 0 {
		t.Errorf("keyring の道具でない行を断った: %v", got)
	}
}

// agyCredentialProblems: code は Andon が配って動かすファイル（パスと中身）。
func agyCredentialProblems(code map[string]string) []string {
	var out []string
	for p, s := range code {
		for i, l := range strings.Split(s, "\n") {
			if m := agyCredentialNames.FindString(l); m != "" {
				out = append(out, fmt.Sprintf("%s:%d が agy の資格情報のファイル %s を名指す（Andon は読まず、書かず、写さない）", p, i+1, m))
			}
		}
		// 字面の文字列の片をつないで組んだ名前（行の数えは、つないだあとのもの）
		for i, l := range strings.Split(literalJoin.ReplaceAllString(s, ""), "\n") {
			if m := agyCredentialNames.FindString(l); m != "" {
				out = append(out, fmt.Sprintf("%s の %d 行目（文字列の片をつないだ数え方）が agy の資格情報のファイル %s を片をつないで組む（Andon は読まず、書かず、写さない）", p, i+1, m))
			}
		}
		// 行の継続をつないでから、注釈の行を除いて見る
		for i, l := range strings.Split(strings.ReplaceAll(s, "\\\n", ""), "\n") {
			if t := strings.TrimSpace(l); strings.HasPrefix(t, "#") || strings.HasPrefix(t, "//") {
				continue
			}
			if !keyringTools.MatchString(l) { // 先に当たる行だけ apt の鍵を除く（長い行を何度もなめない）
				continue
			}
			if m := keyringTools.FindString(aptKeyrings.ReplaceAllString(l, "")); m != "" {
				out = append(out, fmt.Sprintf("%s の %d 行目（継続をつないだ数え方）がセルに keyring か D-Bus を用意する: %s", p, i+1, m))
			}
		}
	}
	sort.Strings(out)
	return out
}

// readTree は root の下の dirs のファイルを、root からのパスと中身で返す。テストのファイル（*_test.go・testdata）と、
// . で始まるフォルダと node_modules は読まない。symlink は辿って読み、読めないファイルとフォルダは誤りにする（無いと取り違えない）。
func readTree(root string, dirs ...string) (map[string]string, error) {
	out := map[string]string{}
	for _, d := range dirs {
		err := filepath.WalkDir(filepath.Join(root, d), func(p string, e os.DirEntry, err error) error {
			if err != nil {
				return err
			}
			n := e.Name()
			if e.IsDir() {
				if strings.HasPrefix(n, ".") || n == "node_modules" || n == "testdata" {
					return filepath.SkipDir
				}
				return nil
			}
			if strings.HasSuffix(n, "_test.go") {
				return nil
			}
			b, err := os.ReadFile(p)
			if err != nil {
				return err
			}
			rel, err := filepath.Rel(root, p)
			if err != nil {
				return err
			}
			out[filepath.ToSlash(rel)] = string(b)
			return nil
		})
		if err != nil {
			return nil, err
		}
	}
	return out, nil
}
