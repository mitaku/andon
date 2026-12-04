// Package agy は agy（Google の Antigravity CLI）のレビュアーを起動するための用意（ADR-0070 決めたこと 4・13・14・27・28）。
//
//   - 起動の直前の照らし（CheckCommand・CheckResume・CheckTemplate）: agy-review の起動行と続きから起動する行を、決めた形と字で比べる。
//     違ってよいのは --model と --effort の値だけで、--model は Gemini のモデルに限る（Claude のモデルを渡すと、
//     gate が別ブランドと数えるレビューを Claude が読むことになる）。
//   - agy の設定（~/.gemini/antigravity-cli/settings.json）の書き換え（Trust・Untrust・Deny）: どれも同じ鍵を取り、
//     一時のファイルに書いてから名前を替える。ほかのキーと、ほかのフォルダは残し、変わらないときは書かない。
//
// dispatcher・andon issue・boot が呼ぶ。boot は dispatcher を import するので、この package は boot にも dispatcher にも依らない。
package agy

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"

	"andon/internal/flock"
)

// Brand は agy のブランドの名前（ledger.Harnesses の行）。
const Brand = "agy"

// 起動行の決めた形（ADR-0070 決めたこと 27）。<model> と <effort> のほかは字で同じでなければならない。
const (
	lineHead   = "env $(andon tools env) AGY_CLI_DISABLE_AUTO_UPDATE=true AGY_CLI_OSC7501=on agy --model "
	lineMid    = " --effort "
	lineTail   = " --dangerously-skip-permissions"
	resumeHead = "s=$(andon issue session); "
	resumeTail = ` --conversation "$s"`
)

// Command は model と effort の起動行（template の command: の値）。
func Command(model, effort string) string { return lineHead + model + lineMid + effort + lineTail }

// Resume は model と effort の続きから起動する行（template の resume: の値）。
func Resume(model, effort string) string { return resumeHead + Command(model, effort) + resumeTail }

// modelRe は --model に渡してよい値: gemini で始まり、英字の小文字・数字・-・. だけ。
var modelRe = regexp.MustCompile(`^gemini[a-z0-9.-]*$`)

// orchestrator はほかのエージェントを動かすモデルの頭。レビュアーはほかのエージェントを起動しないので断る。
const orchestrator = "gemini-pro-orchestrator"

// Efforts は --effort に渡してよい値（agy 1.5.21 が受ける 4 つ）。
var Efforts = []string{"low", "medium", "high", "xhigh"}

// CheckCommand は line が agy-review の起動行の形か。違えば理由を返す。
func CheckCommand(line string) error { return check(line, false) }

// CheckResume は line が agy-review の続きから起動する行の形か。違えば理由を返す。
func CheckResume(line string) error { return check(line, true) }

// CheckTemplate は hc の template name（agy-review か agy-review-resume）の行 line を照らす。名前が -resume で終われば
// 続きから起動する行として照らす。
func CheckTemplate(name, line string) error {
	if strings.HasSuffix(name, "-resume") {
		return CheckResume(line)
	}
	return CheckCommand(line)
}

func check(line string, resume bool) error {
	form := "起動行"
	want := Command("<model>", "<effort>")
	if resume {
		form, want = "続きから起動する行", Resume("<model>", "<effort>")
	}
	bad := func(why string) error {
		return fmt.Errorf("agy の%sが決めた形でない（%s）。形は %s で、<model> は gemini で始まる英小文字・数字・-・. の名前（%s で始まらない）、<effort> は %s のどれか: %q",
			form, why, want, orchestrator, strings.Join(Efforts, "・"), line)
	}
	rest := line
	if resume {
		var ok bool
		if rest, ok = strings.CutPrefix(rest, resumeHead); !ok {
			return bad("頭が s=$(andon issue session); でない")
		}
		if rest, ok = strings.CutSuffix(rest, resumeTail); !ok {
			return bad(`終わりが --conversation "$s" でない`)
		}
	}
	rest, ok := strings.CutPrefix(rest, lineHead)
	if !ok {
		return bad("--model の前が決めた env の並びと agy でない")
	}
	if rest, ok = strings.CutSuffix(rest, lineTail); !ok {
		return bad("終わりが --dangerously-skip-permissions でない")
	}
	model, effort, ok := strings.Cut(rest, lineMid)
	switch {
	case !ok:
		return bad("--effort が無い")
	case !modelRe.MatchString(model):
		return bad(fmt.Sprintf("--model の値 %q が Gemini のモデルの名前の形でない", model))
	case strings.HasPrefix(model, orchestrator):
		return bad(fmt.Sprintf("--model の値 %q はほかのエージェントを動かすモデル", model))
	case !slices.Contains(Efforts, effort):
		return bad(fmt.Sprintf("--effort の値 %q が受ける値でない", effort))
	}
	return nil
}

// SettingsPath は agy の設定のファイル。
func SettingsPath(home string) string {
	return filepath.Join(home, ".gemini", "antigravity-cli", "settings.json")
}

// AgentsPath は agy がユーザーの指示として読むファイル（ADR-0070 決めたこと 15・30）。
func AgentsPath(home string) string { return filepath.Join(home, ".gemini", "AGENTS.md") }

// AgentsLimit は agy が 1 つの指示のファイルから読むバイト数の上限。超えた分は、手前の行の区切りで切られる（事実 39）。
const AgentsLimit = 24000

// lockPath は agy の設定を書く所が取る鍵（boot の鍵と同じ置き場。設定の置き場は agy の物なので、鍵を置かない）。
func lockPath(home string) string {
	return filepath.Join(home, ".local", "state", "andon", "agy-settings.lock")
}

// Ready は agy のレビュアーを hc run で起動する直前の用意（ADR-0070 決めたこと 4・28）。hc の template の名前 template の
// 行 line を照らし、合えば作業フォルダ dir を信頼済みに足す。合わない・設定を読めない・書けないなら誤りを返し、呼び手は hc run を打たない。
func Ready(home, template, line, dir string) error {
	if err := CheckTemplate(template, line); err != nil {
		return fmt.Errorf("template %s: %v", template, err)
	}
	if _, err := Trust(home, Workspaces(dir)...); err != nil {
		return fmt.Errorf("agy の設定に作業フォルダ %s を信頼済みとして足せない: %v", dir, err)
	}
	return nil
}

// Workspaces は信頼の並びに書くフォルダ dir の形: そのままのパスと、symlink を解いたパス（違えば）。agy は起動した
// フォルダを、解いたパスで見ることがあるので、両方を書く。信頼は親から子に効かないので、親は書かない（事実 35）。
func Workspaces(dir string) []string {
	out := []string{dir}
	if real, err := filepath.EvalSymlinks(dir); err == nil && real != dir {
		out = append(out, real)
	}
	return out
}

// Trust は agy の設定の trustedWorkspaces に dirs を足す。足したフォルダを返す（もう在るものは足さず、何も足さなければ書かない）。
func Trust(home string, dirs ...string) ([]string, error) {
	return editList(home, []string{"trustedWorkspaces"}, dirs, true)
}

// Untrust は agy の設定の trustedWorkspaces から dirs を除く。除いたフォルダを返す（無ければ書かない）。
func Untrust(home string, dirs ...string) ([]string, error) {
	return editList(home, []string{"trustedWorkspaces"}, dirs, false)
}

// Deny は agy の設定の permissions.deny に rules を足す。足した規則を返す。
func Deny(home string, rules ...string) ([]string, error) {
	return editList(home, []string{"permissions", "deny"}, rules, true)
}

// editList は、鍵を取って設定を読み、path の文字列の並びに vals を足す（add）か除く。変わったときだけ書く。
func editList(home string, path, vals []string, add bool) ([]string, error) {
	if home == "" {
		return nil, errors.New("HOME が無い")
	}
	unlock, err := flock.Lock(lockPath(home))
	if err != nil {
		return nil, err
	}
	defer unlock()
	file := SettingsPath(home)
	settings, err := read(file)
	if err != nil {
		return nil, err
	}
	obj, key := settings, path[len(path)-1]
	for _, k := range path[:len(path)-1] {
		switch v := obj[k].(type) {
		case nil:
			if !add {
				return nil, nil
			}
			next := map[string]any{}
			obj[k] = next
			obj = next
		case map[string]any:
			obj = v
		default:
			return nil, fmt.Errorf("%s の %s が object でない（書かない）", file, k)
		}
	}
	var list []string
	switch v := obj[key].(type) {
	case nil:
	case []any:
		for _, x := range v {
			s, ok := x.(string)
			if !ok {
				return nil, fmt.Errorf("%s の %s が文字列の並びでない（書かない）", file, strings.Join(path, "."))
			}
			list = append(list, s)
		}
	default:
		return nil, fmt.Errorf("%s の %s が並びでない（書かない）", file, strings.Join(path, "."))
	}
	var changed []string
	for _, v := range vals {
		switch i := slices.Index(list, v); {
		case add && i < 0:
			list = append(list, v)
			changed = append(changed, v)
		case !add && i >= 0:
			list = slices.DeleteFunc(list, func(s string) bool { return s == v })
			changed = append(changed, v)
		}
	}
	if len(changed) == 0 {
		return nil, nil
	}
	out := make([]any, len(list))
	for i, s := range list {
		out[i] = s
	}
	obj[key] = out
	return changed, write(file, settings)
}

// read は設定を読む。無いか空なら空の object。JSON の object として読めなければ誤り（書き戻して壊さない）。
func read(file string) (map[string]any, error) {
	b, err := os.ReadFile(file)
	if errors.Is(err, fs.ErrNotExist) {
		return map[string]any{}, nil
	} else if err != nil {
		return nil, fmt.Errorf("%s を読めない: %v", file, err)
	}
	if len(bytes.TrimSpace(b)) == 0 {
		return map[string]any{}, nil
	}
	dec := json.NewDecoder(bytes.NewReader(b))
	dec.UseNumber() // ほかのキーの数を、桁を落とさずに書き戻す
	var v any
	if err := dec.Decode(&v); err != nil {
		return nil, fmt.Errorf("%s が JSON として読めない（書かない）: %v", file, err)
	}
	if dec.More() {
		return nil, fmt.Errorf("%s の JSON の後ろに余りがある（書かない）", file)
	}
	m, ok := v.(map[string]any)
	if !ok {
		return nil, fmt.Errorf("%s が JSON の object でない（書かない）", file)
	}
	return m, nil
}

// write は設定を一時のファイルに書いてから名前を替える。前の権限を残し、無ければ 0600。
func write(file string, settings map[string]any) error {
	var buf bytes.Buffer
	enc := json.NewEncoder(&buf)
	enc.SetEscapeHTML(false)
	enc.SetIndent("", "  ")
	if err := enc.Encode(settings); err != nil {
		return err
	}
	mode := fs.FileMode(0o600)
	if st, err := os.Stat(file); err == nil {
		mode = st.Mode().Perm()
	}
	dir := filepath.Dir(file)
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return fmt.Errorf("%s を作れない: %v", dir, err)
	}
	tmp, err := os.CreateTemp(dir, ".andon-settings-*")
	if err != nil {
		return fmt.Errorf("%s に書けない: %v", dir, err)
	}
	defer os.Remove(tmp.Name()) //nolint:errcheck // 名前を替えたあとは無い。失敗したときの片付けは試すだけ
	if _, err := tmp.Write(buf.Bytes()); err != nil {
		tmp.Close() //nolint:errcheck // 先の失敗を返すので、片付けの失敗は見ない
		return fmt.Errorf("%s に書けない: %v", file, err)
	}
	if err := tmp.Close(); err != nil {
		return fmt.Errorf("%s に書けない: %v", file, err)
	}
	if err := os.Chmod(tmp.Name(), mode); err != nil {
		return err
	}
	if err := os.Rename(tmp.Name(), file); err != nil {
		return fmt.Errorf("%s に書けない: %v", file, err)
	}
	return nil
}
