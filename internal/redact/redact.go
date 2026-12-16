// Package redact は、セルの外へ出るか担当が読む JSON から秘密の形を伏せる（振り返りの入力 ADR-0028 決めたこと 12 と、
// ダイジェスト ADR-0044 決めたこと 17 が共有する1つ）。
package redact

import (
	"bytes"
	"encoding/json"
	"reflect"
	"regexp"
)

// 伏せる秘密の形（ADR-0028 決めたこと 12 の「実装が決め」）。生の文字列（Strings）にも書き出した JSON（JSON）にも当てるので、
// どの形も JSON の文字列の外（"）とエスケープ（\）にまたがらない。伏せた所は [REDACTED:<名前>] に置き換える。
// 多めに伏せる（秘密でない文字列が伏せられても、振り返りの読みに要る所はほとんど無い）。
var secrets = []struct {
	name string
	re   *regexp.Regexp
	keep int // 残す前半の部分一致の番号（0 なら全部伏せる）
}{
	// 秘密鍵の塊（JSON の中では改行が \n になっている）
	{"private-key", regexp.MustCompile(`-----BEGIN [A-Z0-9 ]*PRIVATE KEY-----[^"]*?-----END [A-Z0-9 ]*PRIVATE KEY-----`), 0},
	{"anthropic", regexp.MustCompile(`\bsk-ant-[A-Za-z0-9_-]{20,}`), 0},
	{"openai", regexp.MustCompile(`\bsk-(?:proj-|svcacct-)?[A-Za-z0-9_-]{20,}`), 0},
	{"github", regexp.MustCompile(`\b(?:gh[pousr]_[A-Za-z0-9]{30,}|github_pat_[A-Za-z0-9_]{30,})`), 0},
	{"aws", regexp.MustCompile(`\b(?:AKIA|ASIA)[0-9A-Z]{16}\b`), 0},
	{"slack", regexp.MustCompile(`\bxox[abprs]-[A-Za-z0-9-]{10,}`), 0},
	{"google", regexp.MustCompile(`\bAIza[0-9A-Za-z_-]{35}`), 0},
	{"jwt", regexp.MustCompile(`\beyJ[A-Za-z0-9_-]{10,}\.[A-Za-z0-9_-]{10,}\.[A-Za-z0-9_-]{10,}`), 0},
	{"bearer", regexp.MustCompile(`(?i)(\bbearer\s+)[A-Za-z0-9._~+/=-]{20,}`), 1},
	// 鍵の名前に続く値（api_key=…・"password": "…" など。名前は残し、値だけ伏せる）
	{"assignment", regexp.MustCompile(`(?i)((?:\b|_)(?:api[_-]?key|access[_-]?key|secret[_-]?key|client[_-]?secret|secret|token|password|passwd|pwd)(?:\\?["'])?\s*[:=]\s*(?:\\?["'])?)[^\s"'\\,;\[\]]+`), 1}, // 値の長さは問わない（短いパスワードも伏せる）。[ ] は前の形が伏せた印を2度数えないため
}

// JSON は b（JSON）の中の秘密の形を伏せ、伏せたあとの JSON と伏せた数を返す。
func JSON(b []byte) ([]byte, int) {
	n := 0
	for _, s := range secrets {
		b = s.re.ReplaceAllFunc(b, func(m []byte) []byte {
			n++
			mark := []byte("[REDACTED:" + s.name + "]")
			if s.keep == 0 {
				return mark
			}
			sub := s.re.FindSubmatch(m)
			return append(append([]byte{}, sub[s.keep]...), mark...)
		})
	}
	return b, n
}

// Tree は v の写しを作り、写しの中の文字列を JSON に書き直す前の生の形のまま1つずつ伏せ（Strings）、
// 書き直したあとの JSON にも当てて（JSON。文字列をまたぐ形と鍵の名前に続く値のため）、伏せたあとの写しと伏せた数を返す。v は書き換えない。
// 書き直したあとの JSON だけに当てると、改行の直後のトークン（\n の n が \b を消す）と、
// 入れ子の JSON の引用符つきの値（\\\" で包まれる）に当たらない。
func Tree[T any](v *T) (*T, int, error) {
	var out T
	if err := decode(marshal(v), &out); err != nil {
		return nil, 0, err
	}
	n := Strings(&out)
	b, m := JSON(marshal(&out))
	var res T
	if err := decode(b, &res); err != nil {
		return nil, 0, err
	}
	return &res, n + m, nil
}

// Strings は v（ポインタ）が指す値の中の文字列を、生の形のまま1つずつ JSON の形で伏せ、伏せた数を返す。v を書き換える。
// 書き出さない欄（小文字で始まる欄）と map の鍵には当てない。
func Strings(v any) int {
	return walk(reflect.ValueOf(v))
}

func walk(v reflect.Value) int {
	switch v.Kind() {
	case reflect.String:
		b, n := JSON([]byte(v.String()))
		if n > 0 && v.CanSet() {
			v.SetString(string(b))
			return n
		}
		return 0
	case reflect.Pointer:
		if v.IsNil() {
			return 0
		}
		return walk(v.Elem())
	case reflect.Interface:
		if v.IsNil() || !v.CanSet() {
			return 0
		}
		// 中身は書き換えられないので、写しを伏せて入れ直す
		cp := reflect.New(v.Elem().Type()).Elem()
		cp.Set(v.Elem())
		n := walk(cp)
		if n > 0 {
			v.Set(cp)
		}
		return n
	case reflect.Struct:
		n := 0
		for i := 0; i < v.NumField(); i++ {
			if f := v.Field(i); f.CanSet() {
				n += walk(f)
			}
		}
		return n
	case reflect.Slice, reflect.Array:
		if v.Kind() == reflect.Slice && v.Type().Elem().Kind() == reflect.Uint8 {
			return 0 // []byte（json.RawMessage など）は書き直したあとの JSON で当てる
		}
		n := 0
		for i := 0; i < v.Len(); i++ {
			n += walk(v.Index(i))
		}
		return n
	case reflect.Map:
		n := 0
		it := v.MapRange()
		for it.Next() {
			cp := reflect.New(it.Value().Type()).Elem()
			cp.Set(it.Value())
			if m := walk(cp); m > 0 {
				v.SetMapIndex(it.Key(), cp)
				n += m
			}
		}
		return n
	}
	return 0
}

// marshal は contract.Marshal と同じ書き方（HTML の文字を書き換えない）で v を JSON にする。
func marshal(v any) []byte {
	var b bytes.Buffer
	enc := json.NewEncoder(&b)
	enc.SetEscapeHTML(false)
	_ = enc.Encode(v) //nolint:errcheck // 呼び手は集めた出力の struct と map だけを渡し、誤りになる型（chan・関数）は来ない
	return b.Bytes()
}

// decode は数を json.Number のまま読む（any の欄の大きな整数を float64 に丸めない）。
func decode(b []byte, v any) error {
	d := json.NewDecoder(bytes.NewReader(b))
	d.UseNumber()
	return d.Decode(v)
}
