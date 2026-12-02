package ghpr

import "testing"

// TestContainsRef は、ref の後ろに数字が続く所（#12 に対する #123）を当たりに数えないことを見る。
func TestContainsRef(t *testing.T) {
	for _, c := range []struct {
		body, ref string
		want      bool
	}{
		{"Reverts o/r#12", "o/r#12", true},
		{"Reverts o/r#123", "o/r#12", false},
		{"o/r#123 と o/r#12。", "o/r#12", true},
		{"https://github.com/o/r/pull/12\n", "https://github.com/o/r/pull/12", true},
		{"https://github.com/o/r/pull/120", "https://github.com/o/r/pull/12", false},
		{"", "o/r#1", false},
	} {
		if got := ContainsRef(c.body, c.ref); got != c.want {
			t.Errorf("ContainsRef(%q, %q) = %v, want %v", c.body, c.ref, got, c.want)
		}
	}
}
