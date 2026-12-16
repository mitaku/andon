package delegate

import (
	"bytes"
	"encoding/json"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"andon/internal/contract"
)

const sample = `{"version": 1, "project": "sample-site", "preset": "hobby",
 "grants": [
   {"id": "d1", "scope": "publish", "value": "none", "by": "owner", "at": "2026-11-05", "until": null, "evidence": "x", "revoked": null},
   {"id": "d2", "scope": "deploy", "value": "none", "by": "owner", "at": "2026-11-05", "until": "2026-12-31", "evidence": "y",
    "revoked": {"at": "2026-11-20", "by": "owner", "reason": "z"}},
   {"id": "d3", "scope": "merge", "value": "B", "by": "owner", "at": "2026-11-06", "until": "2026-11-30", "evidence": "w"}]}`

func TestParseAndEffective(t *testing.T) {
	f, err := Parse([]byte(sample), "sample-site")
	if err != nil {
		t.Fatal(err)
	}
	e := f.Effective("2026-11-10")
	if e["publish"] != "none" || e["deploy"] != "production" || e["merge"] != "B" || e["line-change"] != "plant" {
		t.Errorf("型 hobby に grant を重ねた値: %v", e)
	}
	if f.Effective("2026-12-01")["merge"] != "C" {
		t.Error("期限の過ぎた grant が効いている")
	}
	if e := (&File{Version: 1, Project: "x"}).Effective("2026-11-10"); e["merge"] != "B" || e["publish"] != "none" {
		t.Errorf("型が無ければ work: %v", e)
	}
}

func TestParseRejects(t *testing.T) {
	for name, c := range map[string]struct{ json, slug string }{
		"置き場と違う project": {`{"version":1,"project":"a"}`, "b"},
		"知らない version":   {`{"version":2,"project":"a"}`, "a"},
		"知らないキー":         {`{"version":1,"project":"a","x":1}`, "a"},
		"id が重なる":        {`{"version":1,"project":"a","grants":[{"id":"d1","scope":"profile","value":true,"by":"owner","at":"2026-11-05","evidence":"x"},{"id":"d1","scope":"profile","value":false,"by":"owner","at":"2026-11-05","evidence":"x"}]}`, "a"},
		"delete-remote":  {`{"version":1,"project":"a","grants":[{"id":"d1","scope":"irreversible","value":["delete-remote"],"by":"owner","at":"2026-11-05","evidence":"x"}]}`, "a"},
		"暦に無い日":          {`{"version":1,"project":"a","grants":[{"id":"d1","scope":"profile","value":true,"by":"owner","at":"2026-02-30","evidence":"x"}]}`, "a"},
		"scope と値が合わない":  {`{"version":1,"project":"a","grants":[{"id":"d1","scope":"merge","value":"public","by":"owner","at":"2026-11-05","evidence":"x"}]}`, "a"},
		"evidence が無い":   {`{"version":1,"project":"a","grants":[{"id":"d1","scope":"profile","value":true,"by":"owner","at":"2026-11-05"}]}`, "a"},
	} {
		if _, err := Parse([]byte(c.json), c.slug); err == nil {
			t.Errorf("%s: 通ってしまう", name)
		}
	}
}

// ADR-0041 受け入れ条件 1: slug が andon のプロジェクトも、ほかのプロジェクトと同じ決まりで読み書きする
// （TestParseRejects から移した 2 つの場合。型は andon のほかも選べ、merge C と line-change plant を委譲できる）。
func TestNoCapForAndonSlug(t *testing.T) {
	for name, j := range map[string]string{
		"型 hobby":           `{"version":1,"project":"andon","preset":"hobby"}`,
		"型 work":            `{"version":1,"project":"andon","preset":"work"}`,
		"型 andon の merge C": `{"version":1,"project":"andon","preset":"andon","grants":[{"id":"d1","scope":"merge","value":"C","by":"owner","at":"2026-11-05","evidence":"x"},{"id":"d2","scope":"line-change","value":"plant","by":"owner","at":"2026-11-05","evidence":"x"}]}`,
	} {
		f, err := Parse([]byte(j), "andon")
		if err != nil {
			t.Errorf("%s: 断られた: %v", name, err)
			continue
		}
		if name == "型 andon の merge C" {
			if e := f.Effective("2026-11-10"); e["merge"] != "C" || e["line-change"] != "plant" {
				t.Errorf("%s: 実効の値に重ならない: %v", name, e)
			}
		}
	}
	f := &File{Version: 1, Project: "andon", Grants: []Grant{}}
	for _, c := range [][2]string{{"merge", "C"}, {"line-change", "plant"}} {
		if _, err := add(f, "grant", c[0], c[1], "x", "", "2026-11-10", nil, nil); err != nil {
			t.Errorf("grant %s %s が断られた: %v", c[0], c[1], err)
		}
	}
	if _, ok := Presets["andon"]; !ok {
		t.Error("型 andon が消えた（名前と値は残す）")
	}
}

func TestNarrower(t *testing.T) {
	if !Narrower("merge", "A", "B") || Narrower("merge", "C", "B") || !Narrower("profile", false, true) || Narrower("profile", true, false) {
		t.Error("順序")
	}
	if !Narrower("irreversible", []any{"force-push"}, []string{"delete-branch", "force-push"}) || Narrower("irreversible", []any{"rewrite-history"}, []string{}) {
		t.Error("irreversible は部分集合")
	}
}

func TestOwner(t *testing.T) {
	ws := t.TempDir()
	os.WriteFile(filepath.Join(ws, "andon.toml"), []byte("# セル\nowner = \"someone@example.com\" # オーナー\n[plugins]\nowner = \"other\"\n"), 0o644)
	if o := Owner(ws); o != "someone@example.com" {
		t.Errorf("owner: %q", o)
	}
}

func TestReadTrustsOnlyOwnerAtHead(t *testing.T) {
	if _, err := exec.LookPath("git"); err != nil {
		t.Skip("git が無い")
	}
	ws := t.TempDir()
	run := func(env []string, args ...string) {
		c := exec.Command("git", append([]string{"-C", ws}, args...)...)
		c.Env = append(os.Environ(), append([]string{"GIT_CONFIG_GLOBAL=/dev/null", "GIT_CONFIG_NOSYSTEM=1", "GIT_COMMITTER_NAME=c", "GIT_COMMITTER_EMAIL=c@example.com"}, env...)...)
		if out, err := c.CombinedOutput(); err != nil {
			t.Fatalf("git %v: %v %s", args, err, out)
		}
	}
	owner := []string{"GIT_AUTHOR_NAME=o", "GIT_AUTHOR_EMAIL=owner@example.com"}
	other := []string{"GIT_AUTHOR_NAME=x", "GIT_AUTHOR_EMAIL=agent@example.com"}
	run(nil, "init", "-q")
	os.WriteFile(filepath.Join(ws, "andon.toml"), []byte(`owner = "owner@example.com"`+"\n"), 0o644)
	os.MkdirAll(filepath.Join(ws, "projects", "sample-site"), 0o755)
	p := filepath.Join(ws, ProjectRel("sample-site"))
	os.WriteFile(p, []byte(projectOf(sample)), 0o644)
	run(owner, "add", "-A")
	run(owner, "commit", "-qm", "d")
	if r := Read(ws, "sample-site", "2026-11-10"); !r.Trusted || r.Merge() != "B" || len(r.Grants) != 2 {
		t.Errorf("owner の commit: %+v", r)
	}
	os.WriteFile(p, []byte(projectOf(strings.Replace(sample, `"hobby"`, `"work"`, 1))), 0o644)
	if r := Read(ws, "sample-site", "2026-11-10"); r.Preset != "hobby" {
		t.Errorf("作業ツリーを読んだ: %+v", r)
	}
	run(other, "commit", "-qam", "x")
	if r := Read(ws, "sample-site", "2026-11-10"); r.Trusted || r.Merge() != "none" || !strings.Contains(r.Reason, "owner でない") {
		t.Errorf("owner でない commit を信じた: %+v", r)
	}
	if r := Read(ws, "nothing", "2026-11-10"); r.Trusted || r.Merge() != "none" {
		t.Errorf("無いのに委譲がある: %+v", r)
	}
	os.MkdirAll(filepath.Join(ws, "projects", "legacy"), 0o755)
	os.WriteFile(filepath.Join(ws, LegacyRel("legacy")), []byte(strings.Replace(sample, "sample-site", "legacy", 1)), 0o644)
	run(owner, "add", "-A")
	run(owner, "commit", "-qm", "legacy")
	if r := Read(ws, "legacy", "2026-11-10"); r.Trusted || r.Merge() != "none" || !strings.Contains(r.Reason, "delegation.json は読まない") {
		t.Errorf("delegation.json を読んだ: %+v", r)
	}
	os.WriteFile(filepath.Join(ws, ProjectRel("legacy")), []byte(`{"version":1,"project":{"title":"L","prefix":"L"},"repos":[]}`), 0o644)
	run(owner, "add", "-A")
	run(owner, "commit", "-qm", "project")
	if r := Read(ws, "legacy", "2026-11-10"); r.Trusted || !strings.Contains(r.Reason, "delegation が無い") {
		t.Errorf("delegation の無い project.json: %+v", r)
	}
	if p, err := ReadProject(ws, "legacy"); err != nil || len(p.Repos) != 0 {
		t.Errorf("ReadProject: %+v %v", p, err)
	}
}

func projectOf(d string) string {
	return `{"version": 1, "project": {"title": "Sample site", "prefix": "S"}, "repos": ["github.com/example/sample-site"], "delegation": ` + d + `}`
}

func signalsOf(sig string) string {
	return `{"version": 1, "project": {"title": "Sample site", "prefix": "S"}, "repos": ["github.com/example/sample-site"],
 "references": ["github.com/example/design-notes", "https://example.com/spec"], "signals": [` + sig + `]}`
}

// ADR-0011 受け入れ条件 1（ADR-0011 決めたこと 11）: signals の正しい形は通り、書き直しても（andon delegation grant）そのまま残る。
func TestParseProjectSignals(t *testing.T) {
	j := `{"version": 1, "project": {"title": "Sample site", "prefix": "S"}, "repos": ["github.com/example/sample-site"],
 "references": ["github.com/example/design-notes"],
 "signals": [{"source": "github-ci", "repo": "github.com/example/sample-site", "weight": "now"},
  {"source": "github-issues", "repo": "github.com/example/design-notes", "weight": "later", "every": 30, "filter": "label:bug", "write_back": false},
  {"source": "sentry", "weight": "later", "org": "example", "project": "sample-site"}]}`
	p, err := ParseProject([]byte(j), "sample-site")
	if err != nil || len(p.Signals) != 3 || *p.Signals[1].Every != 30 || *p.Signals[1].Filter != "label:bug" || *p.Signals[2].Org != "example" {
		t.Fatalf("%+v %v", p, err)
	}
	var back, want any
	_ = json.Unmarshal(contract.Marshal(p), &back)
	_ = json.Unmarshal([]byte(j), &want)
	if !reflect.DeepEqual(back.(map[string]any)["signals"], want.(map[string]any)["signals"]) {
		t.Errorf("書き直すと signals が変わる: %s", contract.Marshal(p))
	}
	if p, err := ParseProject([]byte(signalsOf(`{"source":"github-ci","weight":"now"}`)), "sample-site"); err != nil || p.Signals[0].Repo != nil {
		t.Errorf("repo の無い出所: %+v %v", p, err)
	}
}

// ADR-0044 受け入れ条件 13: digest の正しい形は通り、書き直しても（andon delegation grant）そのまま残る。
func TestParseProjectDigest(t *testing.T) {
	with := func(digest string) []byte {
		return []byte(`{"version": 1, "project": {"title": "Sample site", "prefix": "S"}, "repos": [], "digest": ` + digest + `}`)
	}
	for _, d := range []string{`{"destinations":[{"kind":"slack","channel":"C0123456789"}]}`, `{"destinations":[]}`} {
		p, err := ParseProject(with(d), "sample-site")
		if err != nil {
			t.Fatalf("%s: %v", d, err)
		}
		out, err := contract.Encode(contract.SchemaProject, p)
		if err != nil {
			t.Fatalf("%s: %v", d, err)
		}
		var back, want map[string]any
		_ = json.Unmarshal(out, &back)
		_ = json.Unmarshal(with(d), &want)
		if !reflect.DeepEqual(back["digest"], want["digest"]) {
			t.Errorf("書き直すと digest が変わる: %s", out)
		}
	}
	for name, d := range map[string]string{
		"destinations が無い": `{}`,
		"知らない kind":        `{"destinations":[{"kind":"email","channel":"C0123456789"}]}`,
		"channel が無い":      `{"destinations":[{"kind":"slack"}]}`,
		"channel が名前":      `{"destinations":[{"kind":"slack","channel":"#digest"}]}`,
		"channel が利用者":     `{"destinations":[{"kind":"slack","channel":"U0123456789"}]}`,
		"channel の後ろに改行":   `{"destinations":[{"kind":"slack","channel":"C0123456789\n"}]}`,
		"channel の後ろに空白":   `{"destinations":[{"kind":"slack","channel":"C0123456789  "}]}`,
		"同じ kind が2つ":      `{"destinations":[{"kind":"slack","channel":"C0123456789"},{"kind":"slack","channel":"C0000000000"}]}`,
		"トークンを書く":          `{"destinations":[{"kind":"slack","channel":"C0123456789","token":"x"}]}`,
	} {
		if _, err := ParseProject(with(d), "sample-site"); err == nil {
			t.Errorf("%s: 通ってしまう", name)
		}
		if contract.SchemaProject.Check(with(d)) == nil {
			t.Errorf("%s: schema を通ってしまう", name)
		}
	}
}

// ADR-0060 決めたこと 11: otel の正しい形は通り、書き直してもそのまま残る。形の違うものは command も schema も断る。
func TestParseProjectOtel(t *testing.T) {
	with := func(o string) []byte {
		return []byte(`{"version": 1, "project": {"title": "Sample site", "prefix": "S"}, "repos": [], "otel": ` + o + `}`)
	}
	for _, o := range []string{`{}`, `{"enabled":false}`, `{"enabled":true,"days":7,"max_gb":1}`, `{"days":3650,"max_gb":1048576}`} {
		p, err := ParseProject(with(o), "sample-site")
		if err != nil {
			t.Fatalf("%s: %v", o, err)
		}
		out, err := contract.Encode(contract.SchemaProject, p)
		if err != nil {
			t.Fatalf("%s: %v", o, err)
		}
		var back, want map[string]any
		_ = json.Unmarshal(out, &back)
		_ = json.Unmarshal(with(o), &want)
		if !reflect.DeepEqual(back["otel"], want["otel"]) {
			t.Errorf("書き直すと otel が変わる: %s", out)
		}
	}
	for name, o := range map[string]string{
		"enabled が文字列":   `{"enabled":"false"}`,
		"enabled が null": `{"enabled":null}`,
		"otel が null":    `null`,
		"days が 0":       `{"days":0}`,
		"max_gb が 0":     `{"max_gb":0}`,
		"days が小数":       `{"days":1.5}`,
		"知らないキー":         `{"endpoint":"http://127.0.0.1:4318"}`,
	} {
		if _, err := ParseProject(with(o), "sample-site"); err == nil {
			t.Errorf("%s: 通ってしまう", name)
		}
		if contract.SchemaProject.Check(with(o)) == nil {
			t.Errorf("%s: schema を通ってしまう", name)
		}
	}
	// 上限は schema の検査器が maximum を知らないので command だけが断る
	for name, o := range map[string]string{"days が上限を超える": `{"days":3651}`, "max_gb が上限を超える": `{"max_gb":1048577}`} {
		if _, err := ParseProject(with(o), "sample-site"); err == nil {
			t.Errorf("%s: 通ってしまう", name)
		}
	}
}

// ADR-0064 決めたこと 5: tray はアップロードの口のオリジン（https とホスト名）だけを受け、書き直してもそのまま残る。
// 形の違うものは command も schema も断る（古い andon と同じく project.json ごと読めなくなる）。
func TestParseProjectTray(t *testing.T) {
	with := func(o string) []byte {
		return []byte(`{"version": 1, "project": {"title": "Sample site", "prefix": "S"}, "repos": [], "tray": ` + o + `}`)
	}
	for _, o := range []string{`{"upload":"https://tray-up.example.com"}`, `{"upload":"https://tray-up.example.com/"}`, `{"upload":"https://up.tray.example.co.jp"}`} {
		p, err := ParseProject(with(o), "sample-site")
		if err != nil || p.Tray == nil {
			t.Fatalf("%s: %+v %v", o, p, err)
		}
		if err := contract.SchemaProject.Check(with(o)); err != nil {
			t.Errorf("%s: schema が断る: %v", o, err)
		}
		out, err := contract.Encode(contract.SchemaProject, p)
		if err != nil {
			t.Fatalf("%s: %v", o, err)
		}
		var back, want map[string]any
		_ = json.Unmarshal(out, &back)
		_ = json.Unmarshal(with(o), &want)
		if !reflect.DeepEqual(back["tray"], want["tray"]) {
			t.Errorf("書き直すと tray が変わる: %s", out)
		}
	}
	for name, o := range map[string]string{
		"http":           `{"upload":"http://tray-up.example.com"}`,
		"パスがある":          `{"upload":"https://tray-up.example.com/v1"}`,
		"番号がある":          `{"upload":"https://tray-up.example.com:8443"}`,
		"利用者がある":         `{"upload":"https://a@tray-up.example.com"}`,
		"大文字":            `{"upload":"https://Tray-Up.example.com"}`,
		"ホスト名に点が無い":      `{"upload":"https://localhost"}`,
		"空":              `{"upload":""}`,
		"upload が無い":     `{}`,
		"tray が null":    `null`,
		"知らないキー":         `{"upload":"https://tray-up.example.com","key":"x"}`,
		"upload が文字列でない": `{"upload":1}`,
	} {
		if _, err := ParseProject(with(o), "sample-site"); err == nil {
			t.Errorf("%s: 通ってしまう", name)
		}
		if contract.SchemaProject.Check(with(o)) == nil {
			t.Errorf("%s: schema を通ってしまう", name)
		}
	}
}

func TestParseProject(t *testing.T) {
	full := `{"version": 1, "project": {"title": "Sample site", "prefix": "S"},
 "repos": ["github.com/example/sample-site"], "references": ["github.com/example/design-notes", "https://example.com/spec"],
 "delegation": ` + sample + `, "chief_of_staff": {"parallel": 2, "review_when": ["外向きの面"], "triage_max_issues": 3}}`
	p, err := ParseProject([]byte(full), "sample-site")
	if err != nil || p.Project.Prefix != "S" || len(p.Repos) != 1 || *p.ChiefOfStaff.Parallel != 2 {
		t.Fatalf("%+v %v", p, err)
	}
	for name, j := range map[string]string{
		"repos が無い":            `{"version":1,"project":{"title":"x","prefix":"S"}}`,
		"project が無い":          `{"version":1,"repos":[]}`,
		"prefix が無い":           `{"version":1,"project":{"title":"x"},"repos":[]}`,
		"prefix が小文字":          `{"version":1,"project":{"title":"x","prefix":"s"},"repos":[]}`,
		"title が空":             `{"version":1,"project":{"title":"","prefix":"S"},"repos":[]}`,
		"知らないキー":               `{"version":1,"project":{"title":"x","prefix":"S"},"repos":[],"x":1}`,
		"project に知らないキー":      `{"version":1,"project":{"title":"x","prefix":"S","slug":"a"},"repos":[]}`,
		"知らない version":         `{"version":2,"project":{"title":"x","prefix":"S"},"repos":[]}`,
		"repo の形":              `{"version":1,"project":{"title":"x","prefix":"S"},"repos":["example/app"]}`,
		"repo が重なる":            `{"version":1,"project":{"title":"x","prefix":"S"},"repos":["github.com/a/b","github.com/a/b"]}`,
		"references が URL でない": `{"version":1,"project":{"title":"x","prefix":"S"},"repos":[],"references":["ftp://x"]}`,
		"delegation が null":    `{"version":1,"project":{"title":"x","prefix":"S"},"repos":[],"delegation":null}`,
		"delegation の形":        `{"version":1,"project":{"title":"x","prefix":"S"},"repos":[],"delegation":{"version":1,"project":"other"}}`,
		"parallel が 0":         `{"version":1,"project":{"title":"x","prefix":"S"},"repos":[],"chief_of_staff":{"parallel":0}}`,
		"cos に知らないキー":          `{"version":1,"project":{"title":"x","prefix":"S"},"repos":[],"chief_of_staff":{"goal":"x"}}`,
		"signals の weight":     signalsOf(`{"source":"github-ci","repo":"github.com/example/sample-site","weight":"soon"}`),
		"signals の weight が無い": signalsOf(`{"source":"github-ci","repo":"github.com/example/sample-site"}`),
		"signals の source":     signalsOf(`{"source":"datadog","weight":"later"}`),
		"signals の source が無い": signalsOf(`{"weight":"later"}`),
		"signals の repo が外":    signalsOf(`{"source":"github-issues","repo":"github.com/example/other","weight":"later"}`),
		"signals の repo が URL": signalsOf(`{"source":"github-issues","repo":"https://example.com/spec","weight":"later"}`),
		"signals の repo が空":    signalsOf(`{"source":"github-issues","repo":"","weight":"later"}`),
		"signals の every が 0":  signalsOf(`{"source":"github-ci","weight":"now","every":0}`),
		"signals の filter が空":  signalsOf(`{"source":"github-issues","weight":"later","filter":""}`),
		"signals の write_back": signalsOf(`{"source":"linear","weight":"later","write_back":"yes"}`),
		"signals に知らないキー":      signalsOf(`{"source":"sentry","weight":"later","token":"x"}`),
		"signals の null":       signalsOf(`{"source":"sentry","weight":"later","org":null}`),
	} {
		if _, err := ParseProject([]byte(j), "sample-site"); err == nil {
			t.Errorf("%s: 通ってしまう", name)
		}
	}
}

func TestShowRefusesOtherCommandsOptions(t *testing.T) {
	ws := t.TempDir()
	t.Setenv("ANDON_WORKSPACE", ws)
	t.Setenv("KANBAN_ROOT", "") // KANBAN_ROOT は今いるフォルダより先に決める（ADR-0053 決めたこと 4（言及））
	dir := filepath.Join(ws, "projects", "sample-site")
	os.MkdirAll(dir, 0o755)
	t.Chdir(dir)
	var out, errb bytes.Buffer
	if rc := Main([]string{"show"}, nil, &out, &errb); rc != 0 || !strings.Contains(out.String(), "sample-site: 無委譲") {
		t.Fatalf("show: rc=%d out=%q err=%q", rc, out.String(), errb.String())
	}
	for _, o := range []string{"--reason", "--evidence", "--until"} {
		out.Reset()
		errb.Reset()
		if rc := Main([]string{"show", o, "x"}, nil, &out, &errb); rc != exitUsage || out.Len() != 0 || !strings.HasPrefix(errb.String(), "usage: andon delegation") {
			t.Errorf("show %s x: rc=%d out=%q err=%q", o, rc, out.String(), errb.String())
		}
	}
}

func TestGrantCommitsAsOwner(t *testing.T) {
	if _, err := exec.LookPath("git"); err != nil {
		t.Skip("git が無い")
	}
	ws := t.TempDir()
	t.Setenv("ANDON_WORKSPACE", ws)
	t.Setenv("HC_TERMINAL_ID", "")
	t.Setenv("GIT_CONFIG_GLOBAL", "/dev/null")
	t.Setenv("GIT_CONFIG_NOSYSTEM", "1")
	for _, k := range []string{"GIT_AUTHOR_NAME", "GIT_AUTHOR_EMAIL", "GIT_COMMITTER_NAME", "GIT_COMMITTER_EMAIL"} {
		t.Setenv(k, "")
		os.Unsetenv(k)
	}
	run := func(args ...string) string {
		out, err := exec.Command("git", append([]string{"-C", ws}, args...)...).CombinedOutput()
		if err != nil {
			t.Fatalf("git %v: %v %s", args, err, out)
		}
		return strings.TrimSpace(string(out))
	}
	run("init", "-q")
	run("config", "user.name", "Andon agent")
	run("config", "user.email", "agent@example.com")
	os.WriteFile(filepath.Join(ws, "andon.toml"), []byte(`owner = "owner@example.com"`+"\n"), 0o644)
	os.MkdirAll(filepath.Join(ws, "projects", "sample-site"), 0o755)
	os.WriteFile(filepath.Join(ws, ProjectRel("sample-site")), []byte(projectOf(sample)), 0o644)
	run("add", "-A")
	run("-c", "user.name=Owner", "-c", "user.email=owner@example.com", "commit", "-qm", "init")

	var out, errb strings.Builder
	if rc := Main([]string{"grant", "profile", "true", "--evidence", "x", "--project", "sample-site"}, nil, &out, &errb); rc != 0 {
		t.Fatalf("grant: %d %s", rc, errb.String())
	}
	if got := run("log", "-1", "--format=%an <%ae> / %cn <%ce>"); got != "Owner <owner@example.com> / Owner <owner@example.com>" {
		t.Errorf("author / committer: %s", got)
	}
	if r := Read(ws, "sample-site", "2026-11-10"); !r.Trusted || r.Effective["profile"] != true {
		t.Errorf("grant の commit を信じない: %+v", r)
	}

	os.WriteFile(filepath.Join(ws, "andon.toml"), []byte("# owner が無い\n"), 0o644)
	head := run("rev-parse", "HEAD")
	errb.Reset()
	if rc := Main([]string{"grant", "merge", "A", "--evidence", "x", "--project", "sample-site"}, nil, &out, &errb); rc != 1 || !strings.Contains(errb.String(), "owner が無い") {
		t.Errorf("owner が無いのに: %d %s", rc, errb.String())
	}
	if run("rev-parse", "HEAD") != head || run("status", "--porcelain", "--", ProjectRel("sample-site")) != "" {
		t.Error("owner が無いのに書いた")
	}
}

func TestDotenv(t *testing.T) {
	for body, want := range map[string]string{
		"":          "def",
		"OTHER=1\n": "def",
		"PORTLESS_PORT=2000\nPORTLESS_PORT=2001\n": "2001",
		"PORTLESS_PORT=\"2002\"\n":                 "2002",
		"PORTLESS_PORT=' 2003 '\n":                 "2003",
		" PORTLESS_PORT = 2004 \n":                 "2004",
		"PORTLESS_PORT=2005\nPORTLESS_PORT=\n":     "2005",
		"# PORTLESS_PORT=9\n":                      "def",
	} {
		ws := t.TempDir()
		os.WriteFile(filepath.Join(ws, ".env"), []byte(body), 0o644)
		if got := Dotenv(ws, "PORTLESS_PORT", "def"); got != want {
			t.Errorf("%q: %q, want %q", body, got, want)
		}
	}
	if got := Dotenv(t.TempDir(), "PORTLESS_PORT", "def"); got != "def" {
		t.Errorf("no .env: %q", got)
	}
}

// ADR-0041 受け入れ条件 9（ADR-0041 決めたこと 6）: --issues（名指し）は、kanban に無い id・done の id・merge のほかの範囲・narrow を断る。
func TestAddNamedRejects(t *testing.T) {
	status := func(id string) (string, error) {
		switch id {
		case "A-0001":
			return "doing", nil
		case "A-0002":
			return "done", nil
		}
		return "", errors.New("課題 " + id + " が読めない")
	}
	for _, c := range []struct {
		name, sub, scope, value string
		issues                  []string
		why                     string
	}{
		{"kanban に無い id", "grant", "merge", "C", []string{"A-0001", "A-0009"}, "A-0009 が kanban に無い"},
		{"done の id", "grant", "merge", "C", []string{"A-0002"}, "A-0002 はもう done"},
		{"merge のほかの範囲", "grant", "deploy", "production", []string{"A-0001"}, "scope が merge"},
		{"merge の none", "grant", "merge", "none", []string{"A-0001"}, "値が A・B・C"},
		{"narrow", "narrow", "merge", "A", []string{"A-0001"}, "narrow は --issues を取らない"},
		{"id が重なる", "grant", "merge", "C", []string{"A-0001", "A-0001"}, "重なる"},
	} {
		f := &File{Version: 1, Project: "andon", Grants: []Grant{}}
		_, err := add(f, c.sub, c.scope, c.value, "x", "", "2026-11-21", c.issues, status)
		if err == nil || !strings.Contains(err.Error(), c.why) {
			t.Errorf("%s: err = %v, want %q を含む", c.name, err, c.why)
		}
		if len(f.Grants) != 0 {
			t.Errorf("%s: 断ったのに grant を足した", c.name)
		}
	}
	f := &File{Version: 1, Project: "andon", Grants: []Grant{}}
	msg, err := add(f, "grant", "merge", "C", "x", "", "2026-11-21", []string{"A-0001"}, status)
	if err != nil || len(f.Grants) != 1 || !reflect.DeepEqual(f.Grants[0].Issues, []string{"A-0001"}) || !strings.Contains(msg, "issues: A-0001") {
		t.Errorf("名指しの grant: %v %q %+v", err, msg, f.Grants)
	}
	if _, err := Parse(contract.Marshal(f), "andon"); err != nil {
		t.Errorf("名指しの grant を書いた委譲が読めない: %v", err)
	}
}

// ADR-0041 受け入れ条件 9: issues のある grant は実効の値（プロジェクト全体）に重ならず、名指しした課題の値（MergeFor）にだけ効く。
// one_way の申告があれば名指しを読まない（ADR-0041 決めたこと 7）。取り消し・期限切れの名指しは効かない。
func TestNamedGrantIsNotEffective(t *testing.T) {
	const j = `{"version":1,"project":"andon","preset":"andon","grants":[
	  {"id":"d1","scope":"merge","value":"C","by":"owner","at":"2026-11-21","evidence":"x","issues":["A-0001","A-0003"]},
	  {"id":"d2","scope":"merge","value":"A","by":"owner","at":"2026-11-21","evidence":"x","issues":["A-0002"]},
	  {"id":"d3","scope":"merge","value":"C","by":"owner","at":"2026-11-21","evidence":"x","issues":["A-0004"],"revoked":{"at":"2026-11-21","by":"owner","reason":"やめる"}},
	  {"id":"d4","scope":"merge","value":"C","by":"owner","at":"2026-11-21","until":"2026-11-21","evidence":"x","issues":["A-0005"]}]}`
	f, err := Parse([]byte(j), "andon")
	if err != nil {
		t.Fatal(err)
	}
	if e := f.Effective("2026-11-21"); e["merge"] != "B" {
		t.Errorf("名指しの grant がプロジェクト全体に漏れた: merge=%v", e["merge"])
	}
	for _, c := range []struct {
		today, id    string
		oneWay       bool
		merge, grant string
	}{
		{"2026-11-21", "A-0001", false, "C", "d1"},
		{"2026-11-21", "A-0003", false, "C", "d1"},
		{"2026-11-21", "A-0009", false, "B", ""},   // 名指ししていない課題
		{"2026-11-21", "A-0002", false, "B", ""},   // 名指しは広げる向きにだけ効く（A は B を狭めない）
		{"2026-11-21", "A-0001", true, "B", ""},    // 担当が one_way を申告した
		{"2026-11-21", "A-0004", false, "B", ""},   // 取り消した名指し
		{"2026-11-21", "A-0005", false, "C", "d4"}, // 期限の日までは効く
		{"2026-11-22", "A-0005", false, "B", ""},   // 期限の過ぎた名指し
	} {
		r := FromFile(f, c.today)
		if r.Merge() != "B" {
			t.Errorf("%s: プロジェクト全体の merge が %s", c.today, r.Merge())
		}
		if m, g := r.MergeFor(c.id, c.oneWay); m != c.merge || g != c.grant {
			t.Errorf("%s %s one_way=%v: MergeFor = %s %q, want %s %q", c.today, c.id, c.oneWay, m, g, c.merge, c.grant)
		}
	}
	if m, g := (Result{Effective: maps(None)}).MergeFor("A-0001", false); m != "none" || g != "" {
		t.Errorf("無委譲の MergeFor = %s %q", m, g)
	}
}

func TestParseRejectsNamed(t *testing.T) {
	g := func(scope, value, issues string) string {
		return `{"version":1,"project":"a","grants":[{"id":"d1","scope":"` + scope + `","value":` + value + `,"by":"owner","at":"2026-11-05","evidence":"x","issues":` + issues + `}]}`
	}
	for name, j := range map[string]string{
		"merge のほかの範囲":  g("deploy", `"production"`, `["A-0001"]`),
		"merge の none":  g("merge", `"none"`, `["A-0001"]`),
		"空の issues":     g("merge", `"C"`, `[]`),
		"重なる id":        g("merge", `"C"`, `["A-0001","A-0001"]`),
		"課題の id でない":    g("merge", `"C"`, `["a/b"]`),
		"null の issues": g("merge", `"C"`, `null`),
	} {
		if _, err := Parse([]byte(j), "a"); err == nil {
			t.Errorf("%s: 通ってしまう", name)
		}
	}
}

// ADR-0070 受け入れ条件 4: chief_of_staff.reviewers の空の並び・知らない名前・claude-review・同じ名前の重なりは、読む口が理由の文を
// 出して断る。schema は重なりを除く 3 つを断る。正しい並びは通り、書き直しても（andon delegation grant）そのまま残る。
func TestParseProjectReviewers(t *testing.T) {
	with := func(r string) []byte {
		return []byte(`{"version": 1, "project": {"title": "Sample site", "prefix": "S"}, "repos": [], "chief_of_staff": {"parallel": 2, "reviewers": ` + r + `}}`)
	}
	for _, r := range []string{`["codex-review"]`, `["agy-review"]`, `["codex-review", "agy-review"]`, `["agy-review", "codex-review"]`} {
		p, err := ParseProject(with(r), "sample-site")
		if err != nil {
			t.Fatalf("%s: %v", r, err)
		}
		var want []string
		_ = json.Unmarshal([]byte(r), &want)
		if !reflect.DeepEqual(p.ChiefOfStaff.Reviewers, want) {
			t.Errorf("%s: 並びが %q", r, p.ChiefOfStaff.Reviewers)
		}
		out, err := contract.Encode(contract.SchemaProject, p)
		var back Project
		if err == nil {
			err = json.Unmarshal(out, &back)
		}
		if err != nil || back.ChiefOfStaff == nil || !reflect.DeepEqual(back.ChiefOfStaff.Reviewers, want) {
			t.Errorf("%s: 書き直すと並びが変わる: %s %v", r, out, err)
		}
	}
	for _, c := range []struct {
		name, r, why string
		schema       bool // schema も断るか
	}{
		{"空の並び", `[]`, "chief_of_staff.reviewers が空の並び", true},
		{"知らない名前", `["gemini-review"]`, `chief_of_staff.reviewers[0] の "gemini-review" がレビュアーのプロファイルでない（書けるのは codex-review・agy-review）`, true},
		{"claude-review", `["agy-review", "claude-review"]`, "chief_of_staff.reviewers[1] に claude-review は書けない", true},
		{"同じ名前の重なり", `["agy-review", "codex-review", "agy-review"]`, "chief_of_staff.reviewers に agy-review が 2 つある", false},
	} {
		_, err := ParseProject(with(c.r), "sample-site")
		if err == nil || !strings.Contains(err.Error(), c.why) {
			t.Errorf("%s: 理由の文が違う: %v（want %q）", c.name, err, c.why)
		}
		if got := contract.SchemaProject.Check(with(c.r)) != nil; got != c.schema {
			t.Errorf("%s: schema が断るか = %v、want %v", c.name, got, c.schema)
		}
	}
	// 理由の照合が効いていること: 正しい並びの誤りの文は空
	if _, err := ParseProject(with(`["agy-review"]`), "sample-site"); err != nil {
		t.Errorf("正しい並びを断った: %v", err)
	}
	// 文字列の並びでない形は schema が断る
	for _, r := range []string{`"agy-review"`, `null`, `[1]`} {
		if _, err := ParseProject(with(r), "sample-site"); err == nil {
			t.Errorf("%s: 通ってしまう", r)
		}
	}
}

// ADR-0070 受け入れ条件 4: Reviewers は、オーナーが commit した project.json の並びを返す。キーが無ければ ["codex-review"]。
// project.json が読めない（HEAD に無い・壊れている・オーナーの commit でない）ときも ["codex-review"] として読み、理由を誤りで返す。
func TestReviewers(t *testing.T) {
	if _, err := exec.LookPath("git"); err != nil {
		t.Skip("git が無い")
	}
	ws := t.TempDir()
	run := func(env []string, args ...string) {
		c := exec.Command("git", append([]string{"-C", ws}, args...)...)
		c.Env = append(os.Environ(), append([]string{"GIT_CONFIG_GLOBAL=/dev/null", "GIT_CONFIG_NOSYSTEM=1", "GIT_COMMITTER_NAME=c", "GIT_COMMITTER_EMAIL=c@example.com"}, env...)...)
		if out, err := c.CombinedOutput(); err != nil {
			t.Fatalf("git %v: %v %s", args, err, out)
		}
	}
	owner := []string{"GIT_AUTHOR_NAME=o", "GIT_AUTHOR_EMAIL=owner@example.com"}
	other := []string{"GIT_AUTHOR_NAME=x", "GIT_AUTHOR_EMAIL=agent@example.com"}
	run(nil, "init", "-q")
	os.WriteFile(filepath.Join(ws, "andon.toml"), []byte(`owner = "owner@example.com"`+"\n"), 0o644)
	os.MkdirAll(filepath.Join(ws, "projects", "sample-site"), 0o755)
	p := filepath.Join(ws, ProjectRel("sample-site"))
	commit := func(env []string, body string) {
		t.Helper()
		os.WriteFile(p, []byte(body), 0o644)
		run(env, "add", "-A")
		run(env, "commit", "-qm", "p")
	}
	want := func(name string, wantList []string, why string) {
		t.Helper()
		got, err := Reviewers(ws, "sample-site")
		if !reflect.DeepEqual(got, wantList) {
			t.Errorf("%s: 並び %q、want %q", name, got, wantList)
		}
		switch {
		case why == "" && err != nil:
			t.Errorf("%s: 理由を出した: %v", name, err)
		case why != "" && (err == nil || !strings.Contains(err.Error(), why)):
			t.Errorf("%s: 理由が違う: %v（want %q）", name, err, why)
		}
	}
	def := []string{"codex-review"}
	want("HEAD に無い", def, "レビュアーの並びは既定の codex-review として読む（projects/sample-site/project.json がセルの repo の HEAD に無い）")
	commit(owner, `{"version": 1, "project": {"title": "S", "prefix": "S"}, "repos": []}`)
	want("chief_of_staff が無い", def, "")
	commit(owner, `{"version": 1, "project": {"title": "S", "prefix": "S"}, "repos": [], "chief_of_staff": {"parallel": 2}}`)
	want("reviewers が無い", def, "")
	commit(owner, `{"version": 1, "project": {"title": "S", "prefix": "S"}, "repos": [], "chief_of_staff": {"reviewers": ["agy-review", "codex-review"]}}`)
	want("並びがある", []string{"agy-review", "codex-review"}, "")
	// 作業ツリーだけを書き換えても読まない（commit していない）
	os.WriteFile(p, []byte(`{"version": 1, "project": {"title": "S", "prefix": "S"}, "repos": [], "chief_of_staff": {"reviewers": ["codex-review"]}}`), 0o644)
	want("commit していない", []string{"agy-review", "codex-review"}, "")
	commit(owner, `{"version": 1, "project": {"title": "S", "prefix": "S"}, "repos": [], "chief_of_staff": {"reviewers": []}}`)
	want("壊れている（空の並び）", def, "chief_of_staff.reviewers が空の並び")
	commit(owner, `{"version": 1, "project": {"title": "S", "prefix": "S"}, "repos": [], "chief_of_staff": {"reviewers": ["agy-review"]}}`)
	want("オーナーが直した", []string{"agy-review"}, "")
	commit(other, `{"version": 1, "project": {"title": "S", "prefix": "S"}, "repos": [], "chief_of_staff": {"reviewers": ["codex-review"]}}`)
	want("オーナーの commit でない", def, "owner でない")
	// 返した既定の並びを書き換えても、次の読みの既定は変わらない
	got, _ := Reviewers(ws, "sample-site")
	got[0] = "agy-review"
	want("既定の並びを書き換えた後", def, "owner でない")
}

// ADR-0085 受け入れ条件 1（決めたこと 3）: pr_artifacts は任意の真偽値。読む口と schema が同じ入力を通して断り、
// andon delegation が書き直しても値が残る。無い project.json は今までどおり通る。
func TestParseProjectPRArtifacts(t *testing.T) {
	with := func(v string) []byte {
		return []byte(`{"version": 1, "project": {"title": "Sample site", "prefix": "S"}, "repos": []` + v + `}`)
	}
	for _, v := range []string{"", `, "pr_artifacts": false`, `, "pr_artifacts": true`} {
		p, err := ParseProject(with(v), "sample-site")
		if err != nil {
			t.Fatalf("%q: %v", v, err)
		}
		if err := contract.SchemaProject.Check(with(v)); err != nil {
			t.Errorf("%q: schema が断る: %v", v, err)
		}
		out, err := contract.Encode(contract.SchemaProject, p)
		if err != nil {
			t.Fatalf("%q: %v", v, err)
		}
		var back, want map[string]any
		_ = json.Unmarshal(out, &back)
		_ = json.Unmarshal(with(v), &want)
		if !reflect.DeepEqual(back["pr_artifacts"], want["pr_artifacts"]) {
			t.Errorf("%q: 書き直すと pr_artifacts が変わる: %s", v, out)
		}
	}
	for name, v := range map[string]string{
		"文字列":  `, "pr_artifacts": "false"`,
		"null": `, "pr_artifacts": null`,
		"数":    `, "pr_artifacts": 0`,
		"大文字":  `, "PR_ARTIFACTS": false`,
	} {
		if _, err := ParseProject(with(v), "sample-site"); err == nil {
			t.Errorf("%s: 通ってしまう", name)
		}
		if contract.SchemaProject.Check(with(v)) == nil {
			t.Errorf("%s: schema を通ってしまう", name)
		}
	}
}
