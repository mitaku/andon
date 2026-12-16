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
//   - Andon が配って動かすもの（テストでない Go・package/・image/・init/）が、agy の資格情報のファイルの名前を書かない。
//   - image と compose が、keyring と D-Bus の道具・D-Bus のセッションを入れない。
//
// 置き場ごと写す形（~/.gemini を丸ごと cp するなど）は名前に出ないので、ここでは見ない。
var agyCredentialNames = regexp.MustCompile(`antigravity-oauth-token|plugin-secrets\.json|credential-user-scope`)

// keyring と D-Bus の道具の名前。apt の署名の鍵の置き場（/etc/apt/keyrings）は keyring の道具でないので当てない。
// libdbus-1 のような D-Bus を話すだけのライブラリも当てない（\bdbus\b は lib の続きに当たらない）
var keyringTools = regexp.MustCompile(`(?i)gnome-keyring|libsecret|secret-tool|kwallet|\bdbus\b|DBUS_SESSION_BUS_ADDRESS|DBUS_SYSTEM_BUS_ADDRESS`)

func TestAgyCredentialsLeftToAgy(t *testing.T) {
	code, err := readTree(".", "cmd", "internal", "package", "image", "init")
	if err != nil {
		t.Fatal(err)
	}
	for _, f := range []string{"embed.go"} {
		code[f] = mustRead(t, f)
	}
	cell := map[string]string{}
	for p, s := range code {
		if strings.HasPrefix(p, "image/") || p == "package/compose.yaml" {
			cell[p] = s
		}
	}
	for _, want := range []string{"internal/agy/agy.go", "image/Dockerfile", "package/compose.yaml"} {
		if _, ok := code[want]; !ok {
			t.Fatalf("読んだ置き場に %s が無い（検査が何も見ていない）", want)
		}
	}
	if got := agyCredentialProblems(code, cell); len(got) > 0 {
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
	} {
		c2, cell2 := clone(code), clone(cell)
		c2[c.file] += c.add
		if strings.HasPrefix(c.file, "image/") || c.file == "package/compose.yaml" {
			cell2[c.file] += c.add
		}
		if len(agyCredentialProblems(c2, cell2)) == 0 {
			t.Errorf("%s: 写しを通した", name)
		}
	}
	// 当たらない場合: apt の鍵の置き場と、D-Bus を話すだけのライブラリと、注釈は通す
	ok := map[string]string{"image/Dockerfile": "# keyring は入れない（gnome-keyring も dbus も）\nRUN install -d /etc/apt/keyrings && apt-get install -y libdbus-1-3\n"}
	if got := agyCredentialProblems(ok, ok); len(got) > 0 {
		t.Errorf("keyring の道具でない行を断った: %v", got)
	}
}

func clone(m map[string]string) map[string]string {
	out := make(map[string]string, len(m))
	for k, v := range m {
		out[k] = v
	}
	return out
}

// agyCredentialProblems: code は Andon が配って動かすファイル（パスと中身）、cell は image と compose のファイル。
func agyCredentialProblems(code, cell map[string]string) []string {
	var out []string
	for p, s := range code {
		for i, l := range strings.Split(s, "\n") {
			if m := agyCredentialNames.FindString(l); m != "" {
				out = append(out, fmt.Sprintf("%s:%d が agy の資格情報のファイル %s を名指す（Andon は読まず、書かず、写さない）", p, i+1, m))
			}
		}
	}
	for p, s := range cell {
		for i, l := range strings.Split(s, "\n") {
			if strings.HasPrefix(strings.TrimSpace(l), "#") {
				continue
			}
			if m := keyringTools.FindString(l); m != "" {
				out = append(out, fmt.Sprintf("%s:%d がセルに keyring か D-Bus を用意する: %s", p, i+1, m))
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
