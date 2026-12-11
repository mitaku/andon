package ledger

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"go.yaml.in/yaml/v3"
)

// deepYAML は値 x を k 段の括弧に入れた d を持つ issue.yaml。d の値は深さ 2（文書 0・mapping 1）なので、x は 2+k 段にある。
func deepYAML(open, close string, k int) string {
	return "title: deep\nstatus: todo\nd: " + strings.Repeat(open, k) + "x" + strings.Repeat(close, k) + "\n"
}

// cmd/kanban と同じ文書を読めないものにする: 上限を 1 段超える書いたままの入れ子・anchor の中の深さ・開くと膨らむ alias・自分を指す alias。
func TestDecodeYAMLRefusesWhatKanbanRefuses(t *testing.T) {
	bomb := "title: bomb\nl0: &l0 [x, x, x, x, x, x, x, x, x]\n"
	for i := 1; i <= 6; i++ {
		p := fmt.Sprintf("*l%d", i-1)
		bomb += fmt.Sprintf("l%d: &l%d [%s]\n", i, i, strings.Repeat(p+", ", 8)+p)
	}
	for name, c := range map[string]struct {
		text string
		want error
	}{
		"one past":     {deepYAML("[", "]", MaxDepth-1), ErrTooDeep},
		"one past map": {deepYAML("{k: ", "}", MaxDepth-1), ErrTooDeep},
		"far":          {deepYAML("[", "]", 2000), ErrTooDeep},
		"block":        {"title: deep\nd:\n" + blockDeep(MaxDepth-1), ErrTooDeep},
		"anchor":       {"title: deep\nd: &a " + strings.Repeat("[", MaxDepth) + "x" + strings.Repeat("]", MaxDepth) + "\nr: *a\n", ErrTooDeep},
		"list top":     {"- n: 1\n  notes: " + strings.Repeat("[", MaxDepth-2) + "x" + strings.Repeat("]", MaxDepth-2) + "\n", ErrTooDeep},
		"bomb":         {bomb, ErrAliasGrowth},
		"selfloop":     {"title: loop\nnotes: &a [*a]\n", ErrAliasGrowth},
		"big alias":    {bigAlias, ErrAliasGrowth},
	} {
		t.Run(name, func(t *testing.T) {
			var n yaml.Node
			if err := yaml.Unmarshal([]byte(c.text), &n); err != nil {
				t.Fatalf("yaml.Unmarshal で読めない（検査の前提）: %v", err)
			}
			if err := CheckYAML(&n); !errors.Is(err, c.want) {
				t.Fatalf("CheckYAML = %v, want %v", err, c.want)
			}
			var v any = "untouched"
			if err := DecodeYAML([]byte(c.text), &v); !errors.Is(err, c.want) {
				t.Fatalf("DecodeYAML = %v, want %v", err, c.want)
			}
			if v != "untouched" {
				t.Fatalf("断った文書で v を書いた: %v", v)
			}
		})
	}
}

// bigAlias は 2 万字の文字列を alias で 4 回開く文書。yaml.v3 は多段に重ねた alias を自分で断るが、この文書は通すので、
// 開くと 64 KiB を超えるものを断るのは MaxAliasGrowth だけである。
var bigAlias = "title: big\ns: &s \"" + strings.Repeat("0", 20000) + "\"\nr: [*s, *s, *s, *s]\n"

func TestBigAliasPassesYAMLButNotTheCap(t *testing.T) {
	var v map[string]any
	if err := yaml.Unmarshal([]byte(bigAlias), &v); err != nil {
		t.Fatalf("yaml.Unmarshal が断った（上限の検査にならない）: %v", err)
	}
	if err := DecodeYAML([]byte(bigAlias), &v); !errors.Is(err, ErrAliasGrowth) {
		t.Fatalf("DecodeYAML = %v, want %v", err, ErrAliasGrowth)
	}
}

// blockDeep は字下げの block の入れ子で、k 段の mapping を書く（括弧で書かない深さ）。
func blockDeep(k int) string {
	var b strings.Builder
	for i := 1; i <= k; i++ {
		b.WriteString(strings.Repeat("  ", i) + "k:\n")
	}
	b.WriteString(strings.Repeat("  ", k+1) + "x\n")
	return b.String()
}

// 上限ちょうどの文書と、ふつうの issue.yaml・questions.yaml・空の文書は、yaml.Unmarshal と同じに読む。
func TestDecodeYAMLReadsAsUnmarshal(t *testing.T) {
	for name, text := range map[string]string{
		"at the cap":     deepYAML("[", "]", MaxDepth-2),
		"at the cap map": deepYAML("{k: ", "}", MaxDepth-2),
		"issue":          "title: First\nstatus: todo\nafter: [W-0001]\ncreated: \"2026-12-01T00:00:00Z\"\n",
		"few aliases":    "title: &t Second\nnotes: [*t, *t]\n",
		"questions":      "- n: 1\n  text: q\n  status: open\n",
		"null":           "~\n",
	} {
		t.Run(name, func(t *testing.T) {
			var got, want any
			if err := DecodeYAML([]byte(text), &got); err != nil {
				t.Fatalf("DecodeYAML: %v", err)
			}
			if err := yaml.Unmarshal([]byte(text), &want); err != nil {
				t.Fatal(err)
			}
			if !reflect.DeepEqual(got, want) {
				t.Fatalf("DecodeYAML = %#v, want %#v", got, want)
			}
		})
	}
	for _, text := range []string{"", "# only a comment\n"} {
		m := Issue{"keep": "me"}
		if err := DecodeYAML([]byte(text), &m); err != nil || m["keep"] != "me" {
			t.Fatalf("空の文書 %q: err %v, v %v; want yaml.Unmarshal と同じに v に触れない", text, err, m)
		}
	}
	var s struct{ N int }
	if err := DecodeYAML([]byte("n: [1]\n"), &s); err == nil {
		t.Fatal("型の合わない文書を誤りにしない")
	}
	if err := DecodeYAML([]byte("a: [\n"), &s); err == nil {
		t.Fatal("YAML でない文書を誤りにしない")
	}
}

// config.yaml も、kanban の CLI（kanban config set・phase の readDoc）と同じ上限で読む。上限より深い・alias が上限を超えて
// 膨らむ config.yaml は ReadConfig が読めないものにする（BOM の付いたものも）。上限ちょうどのものは今までどおり読む。
func TestReadConfigRefusesOverCap(t *testing.T) {
	head := "version: 3\nprefix: S\nchief_of_staff: t1\n"
	for name, c := range map[string]struct {
		text string
		want error
	}{
		"at the cap":   {head + "d: " + strings.Repeat("[", MaxDepth-2) + "x" + strings.Repeat("]", MaxDepth-2) + "\n", nil},
		"one past":     {head + "d: " + strings.Repeat("[", MaxDepth-1) + "x" + strings.Repeat("]", MaxDepth-1) + "\n", ErrTooDeep},
		"block":        {head + "d:\n" + blockDeep(MaxDepth-1), ErrTooDeep},
		"big alias":    {head + bigAlias[len("title: big\n"):], ErrAliasGrowth},
		"selfloop":     {head + "repos: &a [*a]\n", ErrAliasGrowth},
		"bom one past": {"\xef\xbb\xbf" + head + "d: " + strings.Repeat("[", MaxDepth-1) + "x" + strings.Repeat("]", MaxDepth-1) + "\n", ErrTooDeep},
	} {
		t.Run(name, func(t *testing.T) {
			dir := t.TempDir()
			if err := os.WriteFile(filepath.Join(dir, "config.yaml"), []byte(c.text), 0o644); err != nil {
				t.Fatal(err)
			}
			if c.want != nil {
				var n yaml.Node
				if err := yaml.Unmarshal([]byte(strings.TrimPrefix(c.text, "\xef\xbb\xbf")), &n); err != nil {
					t.Fatalf("yaml.Unmarshal で読めない（検査の前提）: %v", err)
				}
			}
			cfg, err := ReadConfig(dir)
			if !errors.Is(err, c.want) && !(c.want == nil && err == nil) {
				t.Fatalf("ReadConfig = %v, want %v", err, c.want)
			}
			if c.want == nil && (cfg.Prefix != "S" || cfg.ChiefOfStaff != "t1" || !cfg.VersionIs(3)) {
				t.Fatalf("上限ちょうどの config.yaml を読めない: %+v", cfg)
			}
			if c.want != nil && (cfg.Prefix != "" || cfg.ChiefOfStaff != "") {
				t.Fatalf("断った config.yaml の値を返した: %+v", cfg)
			}
		})
	}
}
