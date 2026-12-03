package spawn

import (
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
)

// TestIssueTerminals: 端末を課題で引く口は、hc ls を project と issue の2つのラベルで絞って1回だけ打ち、all で終わった端末も含め、
// HC_TERMINAL_ID を渡さない。hc ls が落ちる・返事が読めないときは、理由を言って端末を返さない。
func TestIssueTerminals(t *testing.T) {
	d := t.TempDir()
	hc := filepath.Join(d, "hc")
	put := func(body string) {
		t.Helper()
		if err := os.WriteFile(hc, []byte("#!/usr/bin/env bash\necho \"$* [${HC_TERMINAL_ID-unset}]\" >>\""+d+"/log\"\n"+body), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	t.Setenv("PATH", d+string(os.PathListSeparator)+os.Getenv("PATH"))
	t.Setenv("HC_TERMINAL_ID", "t1")
	put(`echo '{"terminals":[{"address":"t21","state":"live","turn":2,"name":"x"},{"address":"t22","state":"finished"}]}'` + "\n")

	got, err := IssueTerminals("sample-site", "D-0003", true)
	if err != nil {
		t.Fatal(err)
	}
	if want := []Listed{{"t21", "live", 2}, {"t22", "finished", 0}}; !reflect.DeepEqual(got, want) {
		t.Fatalf("IssueTerminals = %+v、want %+v", got, want)
	}
	if _, err := IssueTerminals("sample-site", "D-0003", false); err != nil {
		t.Fatal(err)
	}
	b, _ := os.ReadFile(filepath.Join(d, "log"))
	want := "ls --all --json --label project=sample-site --label issue=D-0003 [unset]\n" +
		"ls --json --label project=sample-site --label issue=D-0003 [unset]\n"
	if string(b) != want {
		t.Fatalf("hc の呼び出し:\n%s\nwant:\n%s", b, want)
	}

	for body, why := range map[string]string{"exit 1\n": "hc ls に失敗", "echo 'not json'\n": "hc ls の返事が読めない"} {
		put(body)
		got, err := IssueTerminals("sample-site", "D-0003", false)
		if err == nil || !strings.Contains(err.Error(), why) || got != nil {
			t.Errorf("hc が %q のとき: %+v %v、want 理由 %q", strings.TrimSpace(body), got, err, why)
		}
	}
}
