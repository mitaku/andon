package andon

import (
	"os"
	"strings"
	"testing"
)

// ADR-0064 決めたこと 16: wrangler の口（helper）が、渡された引数に署名の鍵を足して打つ写しは、
// 呼び出しの字面に鍵が無くても断る（アップロードの面に署名の鍵が届く）。
func TestTrayWranglerHelperUnchanged(t *testing.T) {
	b, err := os.ReadFile("tray/scripts/deploy.mjs")
	if err != nil {
		t.Fatal(err)
	}
	src := string(b)
	const head = "  const wrangler = (args, { capture = false, probe = false } = {}) => {\n"
	const spawn = "    const r = spawnSync(process.execPath, [wranglerJs, ...args], {\n"
	for name, c := range map[string][2]string{
		"push":     {head, head + "    args.push(\"--secrets-file\", secrets);\n"},
		"spread":   {spawn, "    const r = spawnSync(process.execPath, [wranglerJs, ...args, \"--secrets-file\", secrets], {\n"},
		"splice":   {head, head + "    args.splice(args.length, 0, \"--secrets-file\", secrets);\n"},
		"reassign": {head, head + "    if (args[0] === \"deploy\") args = [...args, \"--secrets-file\", secrets];\n"},
	} {
		t.Run(name, func(t *testing.T) {
			if !strings.Contains(src, c[0]) {
				t.Fatalf("deploy.mjs に %q が無い（写しが作れない）", c[0])
			}
			if got := trayFaceProblems(strings.Replace(src, c[0], c[1], 1)); len(got) == 0 {
				t.Errorf("wrangler の口が引数に署名の鍵を足す写しを通した: %q", c[1])
			}
		})
	}
}
