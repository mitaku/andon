package andon

import (
	"os"
	"testing"
)

// ADR-0070 決めたこと 23: agy の資格情報のファイルの名前を、字面の文字列の片をつないで組んでも、名指しに数える。
// 片は、+ でつなぐ（行を割る形も）・引用符を並べてつなぐ（シェル）・生の文字列（`）でつなぐ形を見る。
func TestAgyCredentialSplitNames(t *testing.T) {
	src, err := os.ReadFile("internal/agy/agy.go")
	if err != nil {
		t.Fatal(err)
	}
	for name, add := range map[string]string{
		"go_plus":        "\nvar p = \"plugin-\" + \"secrets.json\"\n",
		"go_plus_lines":  "\nvar p = \"plugin-\" +\n\t\"secrets.json\"\n",
		"go_raw":         "\nvar p = `credential-` + `user-scope`\n",
		"go_three":       "\nvar p = \"anti\" + \"gravity-oa\" + \"uth\"\n",
		"js_single":      "\nconst p = 'oauth-' + 'token';\n",
		"shell_adjacent": "\ncat ~/.config/antigravity/\"plugin-\"'secrets.json'\n",
	} {
		t.Run(name, func(t *testing.T) {
			if got := agyCredentialProblems(map[string]string{"internal/agy/agy.go": string(src) + add}); len(got) == 0 {
				t.Errorf("片をつないで資格情報の名前を組む写しを通した: %q", add)
			}
		})
	}
}
