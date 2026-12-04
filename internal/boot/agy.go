package boot

import (
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strings"

	"andon/internal/agy"
)

// agy（Antigravity CLI）のレビュアーの用意（ADR-0070 決めたこと 13・14・15・28・30）。agy を使わないセルでも書く
// （サインインしなければ使われない。前提 4 の「必須にしない」は、サインインと設定を求めないこと）。

// genAgyAgents は agy のユーザーの指示（~/.gemini/AGENTS.md）を、Codex の AGENTS.md と同じ連結で生成する（決めたこと 15）。
// agy が 1 ファイルから読む上限を超えても止めずに書き、後ろが切られることを 1 行出す（決めたこと 30）。
func genAgyAgents(e Env) error {
	b, err := e.agentsText()
	if err != nil {
		return err
	}
	if len(b) > agy.AgentsLimit {
		e.logf("%s は %d バイトで、agy が 1 ファイルから読む上限 %d バイトを超える（agy は上限の手前の行の区切りで後ろを切って読む）",
			agy.AgentsPath(e.Home), len(b), agy.AgentsLimit)
	}
	return e.generate(agy.AgentsPath(e.Home), b, 0o644)
}

// genAgyDeny は <pkg>/agy-settings.json の permissions.deny（Claude Code の deny と Codex の rules が断るものと同じ組。
// tests/package.sh が 3 か所を突き合わせる）を、agy の設定の permissions.deny に足す（決めたこと 13）。
// オーナーが書いたほかのキーと規則は残す。パッケージに一覧が無ければ何もしない。
func genAgyDeny(e Env) error {
	src := filepath.Join(e.Package, "agy-settings.json")
	b, err := os.ReadFile(src)
	if errors.Is(err, fs.ErrNotExist) {
		return nil
	} else if err != nil {
		return err
	}
	var pkg struct {
		Permissions struct {
			Deny []string `json:"deny"`
		} `json:"permissions"`
	}
	if err := json.Unmarshal(b, &pkg); err != nil {
		return fmt.Errorf("%s が読めない: %v", src, err)
	}
	added, err := agy.Deny(e.Home, pkg.Permissions.Deny...)
	if err != nil {
		return err
	}
	if len(added) > 0 {
		e.logf("agy の deny を足した: %s", strings.Join(added, " "))
	}
	return nil
}

// trustAgy は根（セルの repo と kanban に載った repo の根）を agy の設定の trustedWorkspaces に足す（決めたこと 14・28）。
// agy の信頼は親から子に効かないので、レビュアーの作業フォルダは、起動の直前に dispatcher と andon issue resume が足す。
func trustAgy(e Env) error {
	added, err := agy.Trust(e.Home, e.trustRoots()...)
	if err != nil {
		return err
	}
	if len(added) > 0 {
		e.logf("信頼を足した（agy）: %s", strings.Join(added, " "))
	}
	return nil
}

// checkAgyTemplate は、boot が hc の置き場に書く agy-review の template（パッケージかセルの templates.local）の起動行と
// 続きから起動する行を、起動の直前と同じ関数で照らし、合わなければ 1 行出す（決めたこと 4。止めはしない。合わない行では、
// dispatcher と andon issue resume が起動しない）。
func checkAgyTemplate(e Env) error {
	files, err := e.templateFiles()
	if err != nil {
		return err
	}
	src := files["agy-review.md"]
	if src == "" {
		return nil
	}
	b, err := os.ReadFile(src)
	if err == nil {
		b, err = Template(b, e.Package)
	}
	if err != nil {
		return err
	}
	for _, ln := range frontmatter(b) {
		if cmd, ok := strings.CutPrefix(ln, "command: "); ok {
			if err := agy.CheckCommand(cmd); err != nil {
				e.logf("%s の command: %v（dispatcher と andon issue resume はこの行で agy のレビュアーを起動しない）", src, err)
			}
		} else if cmd, ok := strings.CutPrefix(ln, "resume: "); ok {
			if err := agy.CheckResume(cmd); err != nil {
				e.logf("%s の resume: %v（dispatcher と andon issue resume はこの行で agy のレビュアーを起動しない）", src, err)
			}
		}
	}
	return nil
}
