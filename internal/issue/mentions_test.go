package issue

import "testing"

// mentions は、指した値の前後が URL の字で続く（より長い URL の頭か尻）ときは当てない。
func TestMentions(t *testing.T) {
	for _, c := range []struct {
		text, v string
		want    bool
	}{
		{"a " + bugURL + " b", bugURL, true},
		{bugURL, bugURL, true},
		{bugURL + "3", bugURL, false},
		{"x" + bugURL, bugURL, false},
		{"（" + bugURL + "）", bugURL, true},
		{bugURL + "3 と " + bugURL + "。", bugURL, true},
		{"abc", "", false},
	} {
		if got := mentions(c.text, c.v); got != c.want {
			t.Errorf("mentions(%q, %q) = %v", c.text, c.v, got)
		}
	}
}
