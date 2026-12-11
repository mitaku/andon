package ledger

import (
	"fmt"

	"go.yaml.in/yaml/v3"
)

// kanban のファイルを読む上限。kanban の CLI（cmd/kanban）と、issue.yaml・questions.yaml を直に読む読み手
// （waiting・digest・measure・trace・retro・board・dispatcher）と、ルーチンの定義を直に読む読み手（digest・dispatcher）と、
// config.yaml の読み手 ReadConfig が同じ上限で読み、同じ文書を読めないものとして扱う。

// MaxAliasGrowth caps what aliases add to a document when it is opened in full (kanban list --json and
// show --json write each alias out as the value it names, one line per node, indented by its depth). Nested
// aliases of a few hundred bytes open into megabytes, and an alias inside its own anchor never ends. A
// document whose aliases add more is unreadable, as one that doesn't parse.
const MaxAliasGrowth = 64 << 10

// MaxDepth caps how deep a document nests as written. --json indents each line by its depth, so a deep
// document grows as depth squared even without aliases; under the cap a node written in place grows by at most
// 2*MaxDepth bytes (what aliases open deeper counts in MaxAliasGrowth). issue.yaml and questions.yaml nest a few
// levels. A deeper document is unreadable.
const MaxDepth = 32

var (
	ErrAliasGrowth = fmt.Errorf("aliases expand past %d bytes when opened", MaxAliasGrowth)
	ErrTooDeep     = fmt.Errorf("nests deeper than %d levels when opened", MaxDepth)
)

// CheckYAML walks n as a decoder opens it and fails once a node written in place sits deeper than MaxDepth,
// or once the nodes reached through aliases pass MaxAliasGrowth. Each such node counts as the line --json writes for it: its
// text, plus two bytes of indent for each level it sits at once opened. The count bounds the walk, loops included.
func CheckYAML(n *yaml.Node) error {
	grown := 0
	var failed error
	var walk func(n *yaml.Node, depth int, viaAlias bool) bool
	walk = func(n *yaml.Node, depth int, viaAlias bool) bool {
		if n == nil {
			return true
		}
		if n.Kind == yaml.AliasNode {
			return walk(n.Alias, depth, true)
		}
		if !viaAlias && depth > MaxDepth {
			failed = ErrTooDeep
			return false
		}
		if viaAlias {
			if grown += 1 + len(n.Value) + 2*depth; grown > MaxAliasGrowth {
				failed = ErrAliasGrowth
				return false
			}
		}
		for _, c := range n.Content {
			if !walk(c, depth+1, viaAlias) {
				return false
			}
		}
		return true
	}
	walk(n, 0, false)
	return failed
}

// DecodeYAML は yaml.Unmarshal(b, v) と同じに読むが、CheckYAML の上限を超える文書は v に触れずに誤りを返す。
// issue.yaml・questions.yaml・ルーチンの定義を kanban の CLI を通さずに読む読み手は、これで読む。空の文書は yaml.Unmarshal と同じに v に触れない。
func DecodeYAML(b []byte, v any) error {
	var n yaml.Node
	if err := yaml.Unmarshal(b, &n); err != nil {
		return err
	}
	if err := CheckYAML(&n); err != nil {
		return err
	}
	if n.Kind == 0 {
		return nil
	}
	return n.Decode(v)
}
