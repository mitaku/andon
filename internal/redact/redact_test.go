package redact

import (
	"encoding/json"
	"strings"
	"testing"
)

type leaf struct {
	Text string `json:"text"`
}

type tree struct {
	Title    string            `json:"title"`
	Password string            `json:"password"`
	Leaves   []leaf            `json:"leaves"`
	Ptr      *leaf             `json:"ptr"`
	Map      map[string]string `json:"map"`
	Any      any               `json:"any"`
	Raw      json.RawMessage   `json:"raw"`
	hidden   string
}

// token は GitHub のトークンの形（repo に鍵の形の文字列を置かないので組み立てる）。
func token() string { return "gh" + "p_" + strings.Repeat("Ab1", 12) }

// Tree は書き直す前の文字列ごとに伏せる: 改行の直後のトークンと、入れ子の JSON の引用符つきの値が、
// 構造体・スライス・ポインタ・map・any の中のどこにあっても残らない。書き直したあとの JSON にも当てるので、
// 欄の名前（password）に続く値も伏せる。v は書き換えない。
func TestTree(t *testing.T) {
	inner, _ := json.Marshal(map[string]string{"api_key": "hunter2xyz"})
	nested, _ := json.Marshal(map[string]string{"tool_parameters": string(inner)})
	line := "gh auth login <<EOF\n" + token() + "\nEOF"
	in := &tree{
		Title:    line,
		Password: "pw9",
		Leaves:   []leaf{{Text: string(nested)}},
		Ptr:      &leaf{Text: line},
		Map:      map[string]string{"k": string(nested)},
		Any:      map[string]any{"list": []any{line, json.Number("12345678901234567890")}},
		Raw:      json.RawMessage(`{"s": "` + token() + `"}`),
		hidden:   line,
	}
	out, n, err := Tree(in)
	if err != nil {
		t.Fatal(err)
	}
	b := string(marshal(out))
	for _, s := range []string{token(), "hunter2xyz", "pw9"} {
		if strings.Contains(b, s) {
			t.Errorf("%s が残っている: %s", s, b)
		}
	}
	// 改行の直後のトークン 3 つ（Title・Ptr・Any）、入れ子の値 2 つ（Leaves・Map）、Raw のトークン 1 つ、password の値 1 つ
	if n != 7 {
		t.Errorf("伏せた数 = %d、want 7: %s", n, b)
	}
	if !strings.Contains(b, "12345678901234567890") {
		t.Errorf("any の中の大きな整数が丸められた: %s", b)
	}
	if !strings.Contains(out.Title, "[REDACTED:github]") || !strings.Contains(out.Map["k"], "[REDACTED:assignment]") {
		t.Errorf("伏せた印が無い: %q %q", out.Title, out.Map["k"])
	}
	if in.Title != line || in.Ptr.Text != line || in.Map["k"] != string(nested) || in.Password != "pw9" {
		t.Error("Tree が渡した値を書き換えた")
	}
}
