package contract

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// ADR-0085 受け入れ条件 1（決めたこと 6・7）: findings.json の findings[].text・checked[] と report.json の acceptance[].text は任意の欄で、
// 読む口（ReadFindings・ParseReport）と schema が同じ入力を通し、同じ入力を断る。無い JSON は今までどおり通る。
func TestArtifactFields(t *testing.T) {
	findings := func(f, extra string) []byte {
		return []byte(`{"commit": "` + sha + `", "findings": [{"severity": "major", "file": "a.go", "line": 3` + f + `}]` + extra + `}`)
	}
	read := func(b []byte) error {
		p := filepath.Join(t.TempDir(), "findings.json")
		if err := os.WriteFile(p, b, 0o644); err != nil {
			t.Fatal(err)
		}
		_, err := ReadFindings(p)
		return err
	}
	for name, b := range map[string][]byte{
		"欄が無い":          findings("", ""),
		"text がある":      findings(`, "text": "空の入力を渡すと、黙って先へ進む。"`, ""),
		"checked がある":   findings("", `, "checked": ["前の回の指摘を当て直した。"]`),
		"両方ある":          findings(`, "text": "x"`, `, "checked": ["a", "b"]`),
		"指摘が無く checked": []byte(`{"commit": "` + sha + `", "findings": [], "checked": ["読めない入力で止まることを確かめた。"]}`),
	} {
		if err := read(b); err != nil {
			t.Errorf("findings %s: 読む口が断る: %v", name, err)
		}
		if err := SchemaFindings.Check(b); err != nil {
			t.Errorf("findings %s: schema が断る: %v", name, err)
		}
	}
	for name, b := range map[string][]byte{
		"text が空":           findings(`, "text": ""`, ""),
		"text が null":       findings(`, "text": null`, ""),
		"text が文字列でない":      findings(`, "text": 1`, ""),
		"checked が空の並び":     findings("", `, "checked": []`),
		"checked に空の行":      findings("", `, "checked": ["a", ""]`),
		"checked が null":    findings("", `, "checked": null`),
		"checked が文字列":      findings("", `, "checked": "a"`),
		"checked の行が文字列でない": findings("", `, "checked": [1]`),
		"checked が指摘の中にある":  findings(`, "checked": ["a"]`, ""),
	} {
		if read(b) == nil {
			t.Errorf("findings %s: 読む口を通ってしまう", name)
		}
		if SchemaFindings.Check(b) == nil {
			t.Errorf("findings %s: schema を通ってしまう", name)
		}
	}

	report := func(a string) []byte {
		return []byte(`{"commit": "` + sha + `", "acceptance": [{"id": "1", "result": "pass", "evidence": "go test ./internal/gate/"` + a + `}]}`)
	}
	for name, a := range map[string]string{
		"欄が無い":       "",
		"text がある":   `, "text": "欄のある JSON と無い JSON で判定が同じ。"`,
		"run と text": `, "run": 2, "text": "x"`,
	} {
		if _, err := ParseReport(report(a)); err != nil {
			t.Errorf("acceptance %s: 読む口が断る: %v", name, err)
		}
		if err := SchemaReport.Check(report(a)); err != nil {
			t.Errorf("acceptance %s: schema が断る: %v", name, err)
		}
	}
	for name, a := range map[string]string{
		"text が空":      `, "text": ""`,
		"text が null":  `, "text": null`,
		"text が文字列でない": `, "text": ["x"]`,
	} {
		if _, err := ParseReport(report(a)); err == nil {
			t.Errorf("acceptance %s: 読む口を通ってしまう", name)
		}
		if SchemaReport.Check(report(a)) == nil {
			t.Errorf("acceptance %s: schema を通ってしまう", name)
		}
	}
	// 書き直しても欄が残る（andon issue report が前の report.json から acceptance を引き継ぐ）
	r, err := ParseReport(report(`, "text": "欄が残る。"`))
	if err != nil {
		t.Fatal(err)
	}
	if out := string(Marshal(r)); !strings.Contains(out, `"text": "欄が残る。"`) {
		t.Errorf("書き直すと acceptance[].text が落ちる: %s", out)
	}
}
