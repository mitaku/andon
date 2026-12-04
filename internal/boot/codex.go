package boot

import (
	"bytes"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strings"

	"github.com/BurntSushi/toml"
)

// セルの Codex を権限の確認で止めない（セル＝コンテナが信頼の境界。docs/image.md の「Codex の承認と sandbox」）。
// Claude Code の managed settings の deny のうち頭で引く線を、Codex の execpolicy の rules で引く（forbidden は承認の方針に
// かかわらず先に効く。拒めるのは直接の形とよくある wrapper だけ）。

var codexDefaults = []struct{ key, line string }{
	{"approval_policy", `approval_policy = "never"`},
	{"sandbox_mode", `sandbox_mode = "danger-full-access"`},
}

// genCodexConfig は ~/.codex/config.toml の top-level に approval_policy・sandbox_mode が無ければ足す。
// 承認・sandbox の今ある値はそのまま。記憶の生成と利用は常に止める（ADR-0007 C5）。利用の統計（analytics.enabled。
// 既定では metrics をセルの外へ送る側になる）も常に止める（ADR-0060 事実 16 のあとのオーナーの決定）。キーの有無は TOML のパーサで読み、足すのはファイルの先頭
// （BOM があればその後ろ。最初の表の見出しより前＝top-level）。TOML として読めなければ書かない（オーナーの設定を壊さない）。
func genCodexConfig(e Env) error {
	path := filepath.Join(e.Home, ".codex", "config.toml")
	b, err := os.ReadFile(path)
	if err != nil && !errors.Is(err, fs.ErrNotExist) {
		return err
	}
	const bom = "\ufeff"
	text := strings.ReplaceAll(string(b), "\r\n", "\n")
	lead := ""
	if strings.HasPrefix(text, bom) {
		lead, text = bom, strings.TrimPrefix(text, bom)
	}
	have := map[string]any{}
	if _, err := toml.Decode(text, &have); err != nil {
		e.logf("Codex の既定を足さない: %s が TOML として読めない（書かない）: %v", path, err)
		return nil
	}
	var add, keys []string
	var forced []string
	for _, policy := range []struct {
		table, line string
		fields      []string
	}{
		{"memories", "memories = { generate_memories = false, use_memories = false }", []string{"generate_memories", "use_memories"}},
		{"features", "features = { memories = false }", []string{"memories"}},
		{"analytics", "analytics = { enabled = false }", []string{"enabled"}},
	} {
		if value, exists := have[policy.table]; !exists {
			add = append(add, policy.line)
			keys = append(keys, policy.table)
		} else {
			table, ok := value.(map[string]any)
			if !ok {
				return fmt.Errorf("%s の %s が表ではない", path, policy.table)
			}
			changed := false
			for _, field := range policy.fields {
				if table[field] != false {
					table[field] = false
					changed = true
				}
			}
			if changed {
				forced = append(forced, policy.table)
			}
		}
	}
	rewrite := len(forced) > 0
	if rewrite {
		var out bytes.Buffer
		encoder := toml.NewEncoder(&out)
		encoder.Indent = ""
		if err := encoder.Encode(have); err != nil {
			return err
		}
		// trustCodex が読む形は [projects."<path>"]。encoder が出す空の親見出しは省く。
		text = strings.Replace(out.String(), "[projects]\n", "", 1)
		keys = append(keys, strings.Join(forced, "・")+" を書き直して止めた")
	}
	for _, d := range codexDefaults {
		if _, ok := have[d.key]; !ok {
			add = append(add, d.line)
			keys = append(keys, d.key)
		}
	}
	if len(add) == 0 && !rewrite {
		return nil
	}
	head := lead + "# andon boot が足した（セルが信頼の境界。承認・sandbox の既存値は保ち、記憶と利用の統計は止める）\n" + strings.Join(add, "\n") + "\n"
	if strings.TrimSpace(text) != "" {
		head += "\n" + text
	}
	mode := fs.FileMode(0o600)
	if st, err := os.Stat(path); err == nil {
		mode = st.Mode().Perm()
	}
	write := e.writeFile
	if rewrite {
		write = e.generate
	}
	if err := write(path, []byte(head), mode); err != nil {
		return err
	}
	e.logf("Codex の既定を足した: %s", strings.Join(keys, " "))
	return nil
}

func genCodexRules(e Env) error {
	b, err := os.ReadFile(filepath.Join(e.Package, "codex.rules"))
	if errors.Is(err, fs.ErrNotExist) {
		return nil
	} else if err != nil {
		return err
	}
	return e.generate(filepath.Join(e.Home, ".codex", "rules", "andon.rules"), b, 0o644)
}
