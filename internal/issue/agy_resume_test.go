package issue

import (
	"bytes"
	"encoding/json"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"andon/internal/agy"
	"andon/internal/ledger"
)

const (
	agyConv  = "0a1b2c3d-4e5f-4a6b-8c7d-9e0f1a2b3c4d"
	agyOther = "11111111-2222-4333-8444-555555555555"
)

// agyResumeScene は、agy のレビュアーの課題 S-0007（端末の無い doing）を、続きから起動し直す場面。template の置き場に
// agy-review と agy-review-resume の決めた形の行を置き、課題の起動の記録に start の行を置く（at は start）。
// Codex の記録にも、同じ作業フォルダの別の id を置く（agy の課題で Codex の記録を探しに行けば、その id を拾う）。
type agyResumeScene struct {
	*startFixture
	cwd, launches string
}

func newAgyResumeScene(t *testing.T, start time.Time) *agyResumeScene {
	t.Helper()
	f := newAgyResume(t, agyLine)
	b, _ := json.Marshal(map[string]any{"templates": []map[string]string{
		{"name": "agy-review", "command": agy.Command("gemini-4-neon", "high")},
		{"name": "agy-review-resume", "command": agy.Resume("gemini-4-neon", "high")},
	}})
	t.Setenv("FAKE_TPL", string(b))
	s := &agyResumeScene{startFixture: f, cwd: filepath.Join(f.root, "kanban", "issues", "S-0007")}
	s.launches = filepath.Join(s.cwd, "library", "launches.jsonl")
	os.MkdirAll(filepath.Dir(s.launches), 0o755)
	s.launch("start", start)
	codex := filepath.Join(f.home, ".codex")
	t.Setenv("CODEX_HOME", codex)
	rollout := filepath.Join(codex, "sessions", "2026", "12", "05", "rollout-1.jsonl")
	os.MkdirAll(filepath.Dir(rollout), 0o755)
	os.WriteFile(rollout, []byte(`{"type":"session_meta","payload":{"id":"`+agyOther+`","cwd":"`+s.cwd+`","timestamp":"2026-12-05T00:00:00Z"}}`+"\n"), 0o644)
	return s
}

// launch は起動の記録に、起動のしかた how・時刻 at の行を足す。
func (s *agyResumeScene) launch(how string, at time.Time) {
	s.t.Helper()
	b, _ := json.Marshal(map[string]any{"at": at.UTC().Format(time.RFC3339), "launch": how, "role": "reviewer", "profile": "agy-review"})
	f, err := os.OpenFile(s.launches, os.O_WRONLY|os.O_CREATE|os.O_APPEND, 0o644)
	if err != nil {
		s.t.Fatal(err)
	}
	f.Write(append(b, '\n'))
	f.Close()
}

// record は agy の記録（フォルダから会話の id への JSON）を body で置く。
func (s *agyResumeScene) record(body string) {
	s.t.Helper()
	p := agy.LastConversationsPath(s.home)
	os.MkdirAll(filepath.Dir(p), 0o700)
	if err := os.WriteFile(p, []byte(body), 0o600); err != nil {
		s.t.Fatal(err)
	}
}

// conversation は会話 id の本体のファイルを、最後に変わった時刻 at で置く。
func (s *agyResumeScene) conversation(id string, at time.Time) {
	s.t.Helper()
	p := agy.ConversationPath(s.home, id)
	os.MkdirAll(filepath.Dir(p), 0o700)
	os.WriteFile(p, []byte("SQLite format 3\x00"), 0o600)
	if err := os.Chtimes(p, at, at); err != nil {
		s.t.Fatal(err)
	}
}

// snapshot は agy の記録の置き場（~/.gemini/antigravity-cli の cache と conversations）の全ファイルの中身と時刻。
func (s *agyResumeScene) snapshot() map[string]string {
	s.t.Helper()
	out := map[string]string{}
	for _, d := range []string{filepath.Dir(agy.LastConversationsPath(s.home)), filepath.Dir(agy.ConversationPath(s.home, agyConv))} {
		filepath.WalkDir(d, func(path string, e os.DirEntry, err error) error {
			if err != nil || e.IsDir() {
				return nil
			}
			fi, _ := e.Info()
			b, _ := os.ReadFile(path)
			out[path] = fi.ModTime().UTC().Format(time.RFC3339Nano) + " " + string(b)
			return nil
		})
	}
	return out
}

func (s *agyResumeScene) resume(args ...string) (int, string, string) {
	var out, errb bytes.Buffer
	rc := Main(append([]string{"resume", "S-0007"}, args...), strings.NewReader(""), &out, &errb)
	return rc, out.String(), errb.String()
}

// ADR-0070 受け入れ条件 13（ADR-0070 決めたこと 17・29）: agy のレビュアーの課題を andon issue resume に渡すと、Codex の記録を探さず、agy の記録から
// 作業フォルダで会話の id を引いて、kanban の session に書き、続きから起動する template を打つ。続きから起動した行だけが
// 起動の記録の最後に在っても、その前の「続きからでない起動」の時刻で比べる。agy の記録の中身と時刻は変わらない。
func TestResumeAgyConversation(t *testing.T) {
	start := time.Now().Add(-2 * time.Hour).Truncate(time.Second)
	s := newAgyResumeScene(t, start)
	// 最初の起動のあとに会話が動き、そのあと一度続きから起動し直した（続きからの行の時刻は、会話の時刻より新しい）
	s.conversation(agyConv, start.Add(30*time.Minute))
	s.launch("resume", start.Add(time.Hour))
	other := s.cwd + "2" // 作業フォルダの名前の頭に当たるだけのキー（…/S-0007 と …/S-00072）
	s.conversation(agyOther, start.Add(40*time.Minute))
	s.record(`{"` + other + `": "` + agyOther + `", "` + s.cwd + `": "` + agyConv + `", "/elsewhere": "` + agyOther + `"}`)
	before := s.snapshot()

	rc, out, errb := s.resume()
	if rc != 0 {
		t.Fatalf("rc=%d out=%q err=%q calls=%q", rc, out, errb, s.calls())
	}
	args := s.runArgs()
	if !slices.Contains(args, "agy-review-resume") || !slices.Contains(args, "--cwd") || !slices.Contains(args, s.cwd) {
		t.Fatalf("続きから起動する template を打たない: %q", args)
	}
	if !slices.Contains(args, "session="+agyConv) {
		t.Fatalf("端末のラベルに agy の会話の id が無い（template の andon issue session が読む）: %q", args)
	}
	if !s.has("kanban set S-0007 agent=t42 session=" + agyConv) {
		t.Fatalf("kanban の session に agy の会話の id を書かない: %q", s.calls())
	}
	if strings.Contains(strings.Join(s.calls(), "\n"), agyOther) || !strings.Contains(out, "session "+agyConv) {
		t.Fatalf("別の会話か Codex の記録の id を使った: out=%q calls=%q", out, s.calls())
	}
	if after := s.snapshot(); len(after) != 3 || !maps.Equal(before, after) {
		t.Fatalf("agy の記録の中身か時刻が変わった:\n前 %q\n後 %q", before, after)
	}
}

// ADR-0070 受け入れ条件 13: 引けないときは、どれも理由の文を出して 0 でない終了コードで止まり、hc run を打たず、kanban を
// 変えない。agy の記録の中身と時刻は変わらない。理由の文は場合ごとに固有の部分まで照らし、ほかの場合の文に当たらないことも見る。
func TestResumeAgyRefuses(t *testing.T) {
	start := time.Now().Add(-2 * time.Hour).Truncate(time.Second)
	cases := []struct {
		name string
		put  func(s *agyResumeScene)
		why  func(s *agyResumeScene) string
	}{
		{"記録のファイルが無い", func(s *agyResumeScene) { s.conversation(agyConv, start.Add(time.Minute)) },
			func(s *agyResumeScene) string {
				return "agy の記録 " + agy.LastConversationsPath(s.home) + " が無い。"
			}},
		{"JSON として読めない", func(s *agyResumeScene) {
			s.conversation(agyConv, start.Add(time.Minute))
			s.record(`{"` + s.cwd + `": "` + agyConv)
		}, func(*agyResumeScene) string {
			return "が JSON として読めない（フォルダから会話の id への object でない）: unexpected end of JSON input"
		}},
		{"記録が空のファイル", func(s *agyResumeScene) {
			s.conversation(agyConv, start.Add(time.Minute))
			s.record("")
		}, func(*agyResumeScene) string {
			return "が JSON として読めない（フォルダから会話の id への object でない）: unexpected end of JSON input"
		}},
		{"記録がフォルダ", func(s *agyResumeScene) {
			s.conversation(agyConv, start.Add(time.Minute))
			os.MkdirAll(agy.LastConversationsPath(s.home), 0o700)
		}, func(s *agyResumeScene) string {
			return "agy の記録 " + agy.LastConversationsPath(s.home) + " を読めない: "
		}},
		{"JSON が object でない", func(s *agyResumeScene) {
			s.conversation(agyConv, start.Add(time.Minute))
			s.record(`["` + s.cwd + `", "` + agyConv + `"]`)
		}, func(*agyResumeScene) string {
			return "が JSON として読めない（フォルダから会話の id への object でない）: json: cannot unmarshal array"
		}},
		{"作業フォルダのキーが無い", func(s *agyResumeScene) {
			s.conversation(agyConv, start.Add(time.Minute))
			s.record(`{"/elsewhere": "` + agyConv + `"}`)
		}, func(s *agyResumeScene) string { return "に作業フォルダ " + s.cwd + " のキーが無い。" }},
		{"名前の頭に当たるだけのキー", func(s *agyResumeScene) {
			s.conversation(agyConv, start.Add(time.Minute))
			s.record(`{"` + s.cwd + `2": "` + agyConv + `", "` + filepath.Dir(s.cwd) + `": "` + agyConv + `"}`)
		}, func(s *agyResumeScene) string { return "に作業フォルダ " + s.cwd + " のキーが無い。" }},
		{"値が UUID の形でない", func(s *agyResumeScene) {
			s.conversation(agyConv, start.Add(time.Minute))
			s.record(`{"` + s.cwd + `": "../../settings"}`)
		}, func(s *agyResumeScene) string {
			return "のキー " + s.cwd + ` の値が UUID の形でない: "../../settings"`
		}},
		{"値が大文字の UUID", func(s *agyResumeScene) {
			s.conversation(agyConv, start.Add(time.Minute))
			s.record(`{"` + s.cwd + `": "` + strings.ToUpper(agyConv) + `"}`)
		}, func(s *agyResumeScene) string {
			return "のキー " + s.cwd + ` の値が UUID の形でない: "` + strings.ToUpper(agyConv) + `"`
		}},
		{"値が文字列でない", func(s *agyResumeScene) {
			s.conversation(agyConv, start.Add(time.Minute))
			s.record(`{"` + s.cwd + `": null}`)
		}, func(s *agyResumeScene) string { return "のキー " + s.cwd + " の値が UUID の形でない: null" }},
		{"会話の本体のファイルが無い", func(s *agyResumeScene) {
			s.conversation(agyOther, start.Add(time.Minute))
			s.record(`{"` + s.cwd + `": "` + agyConv + `"}`)
		}, func(s *agyResumeScene) string {
			return "の本体のファイル " + agy.ConversationPath(s.home, agyConv) + " が無い。"
		}},
		{"起動の記録が無い課題で本体のファイルが無い", func(s *agyResumeScene) {
			// 起動の記録が無いと時刻の確かめを飛ばすが、本体が在るかは確かめる（無い id を渡すと agy は黙って新しい会話で動く）
			os.Remove(s.launches)
			s.record(`{"` + s.cwd + `": "` + agyConv + `"}`)
		}, func(s *agyResumeScene) string {
			return "の本体のファイル " + agy.ConversationPath(s.home, agyConv) + " が無い。"
		}},
		{"本体のファイルが最後の続きからでない起動より古い", func(s *agyResumeScene) {
			s.conversation(agyConv, start.Add(-time.Minute))
			s.record(`{"` + s.cwd + `": "` + agyConv + `"}`)
		}, func(*agyResumeScene) string {
			return "最後に変わった時刻 " + start.Add(-time.Minute).UTC().Format(time.RFC3339) + " が、この課題の最後の続きからでない起動 " + start.UTC().Format(time.RFC3339) + " より新しくない（"
		}},
		{"本体のファイルが最後の続きからでない起動と同じ時刻", func(s *agyResumeScene) {
			s.conversation(agyConv, start)
			s.record(`{"` + s.cwd + `": "` + agyConv + `"}`)
		}, func(*agyResumeScene) string {
			return "最後に変わった時刻 " + start.UTC().Format(time.RFC3339) + " が、この課題の最後の続きからでない起動 " + start.UTC().Format(time.RFC3339) + " より新しくない（"
		}},
		{"続きからの行の前の --fresh より古い", func(s *agyResumeScene) {
			// start のあと会話が動き、--fresh で起動し直したが対がまだ書かれず、そのあと続きから起動した行が最後に在る
			s.conversation(agyConv, start.Add(time.Minute))
			s.launch("fresh", start.Add(10*time.Minute))
			s.launch("resume", start.Add(20*time.Minute))
			s.record(`{"` + s.cwd + `": "` + agyConv + `"}`)
		}, func(*agyResumeScene) string {
			return "の最後の続きからでない起動 " + start.Add(10*time.Minute).UTC().Format(time.RFC3339) + " より新しくない（"
		}},
		{"起動の記録が JSON でない", func(s *agyResumeScene) {
			s.conversation(agyConv, start.Add(time.Minute))
			s.record(`{"` + s.cwd + `": "` + agyConv + `"}`)
			os.WriteFile(s.launches, []byte("{\"at\":\n"), 0o644)
		}, func(*agyResumeScene) string { return "S-0007 の起動の記録を読めない: " }},
	}
	errs := make([]string, len(cases))
	whys := make([]string, len(cases))
	for i, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			s := newAgyResumeScene(t, start)
			c.put(s)
			whys[i] = c.why(s)
			before := s.snapshot()
			rc, out, errb := s.resume()
			errs[i] = errb
			if rc == 0 || s.has("hc run") {
				t.Fatalf("起動した: rc=%d out=%q calls=%q", rc, out, s.calls())
			}
			if !strings.Contains(errb, whys[i]) || !strings.Contains(errb, "続けられないので、オーナーの go で andon issue resume --fresh S-0007") {
				t.Fatalf("理由の文が違う（%q が無い）: %q", whys[i], errb)
			}
			if strings.Contains(errb, "Codex") || strings.Contains(errb, agyOther) {
				t.Fatalf("Codex の記録を探しに行った: %q", errb)
			}
			if s.has("kanban set") {
				t.Fatalf("kanban を変えた: %q", s.calls())
			}
			if after := s.snapshot(); !maps.Equal(before, after) {
				t.Fatalf("agy の記録の中身か時刻が変わった:\n前 %q\n後 %q", before, after)
			}
		})
	}
	// 照らす文が、理由の違うほかの場合の文に当たらない（照らしが何も見ていなくても通る形でない）
	for i := range cases {
		for j := range cases {
			if whys[i] != "" && whys[i] != whys[j] && strings.Contains(errs[j], whys[i]) {
				t.Errorf("%s の照らす文 %q が、%s の理由の文に当たる: %q", cases[i].name, whys[i], cases[j].name, errs[j])
			}
		}
	}
}

// ADR-0070 決めたこと 29: 起動の記録が無い課題では、本体の時刻の確かめを飛ばして続きから起動する。
func TestResumeAgyNoLaunchRecord(t *testing.T) {
	s := newAgyResumeScene(t, time.Now())
	os.Remove(s.launches)
	s.conversation(agyConv, time.Now().Add(-48*time.Hour))
	s.record(`{"` + s.cwd + `": "` + agyConv + `"}`)
	rc, out, errb := s.resume()
	if rc != 0 || !s.has("kanban set S-0007 agent=t42 session="+agyConv) {
		t.Fatalf("起動の記録の無い課題で続きから起動しない: rc=%d out=%q err=%q calls=%q", rc, out, errb, s.calls())
	}
}

// ADR-0070 受け入れ条件 13: --fresh なら、agy の記録が無くても最初から起動する（agy-review の template。session は書かない）。
func TestResumeAgyFresh(t *testing.T) {
	s := newAgyResumeScene(t, time.Now().Add(-time.Hour))
	rc, out, errb := s.resume("--fresh")
	if rc != 0 {
		t.Fatalf("rc=%d out=%q err=%q", rc, out, errb)
	}
	args := s.runArgs()
	if !slices.Contains(args, "agy-review") || slices.Contains(args, "agy-review-resume") || strings.Contains(strings.Join(args, " "), "session=") {
		t.Fatalf("--fresh で最初から起動しない: %q", args)
	}
	if strings.Contains(strings.Join(s.calls(), "\n"), "session=") {
		t.Fatalf("--fresh で kanban の session を書いた: %q", s.calls())
	}
}

// ADR-0070 受け入れ条件 13: 続きから起動する口の無いブランドは、ほかのハーネスの記録を探さず、理由を出して止まる。
func TestResumeUnknownBrandRefuses(t *testing.T) {
	s := newAgyResumeScene(t, time.Now().Add(-time.Hour))
	saved := slices.Clone(ledger.Harnesses)
	t.Cleanup(func() { ledger.Harnesses = saved })
	ledger.Harnesses = append([]ledger.Harness{{Brand: "zed", Prefix: "zed", Reviewer: "zed-review"}}, saved...)
	s.task["profile"] = "zed-review"
	os.WriteFile(filepath.Join(s.root, "show-S-0007.json"), []byte(js(map[string]any{"issue": s.task})), 0o644)
	rc, _, errb := s.resume()
	if rc == 0 || s.has("hc run") || s.has("kanban set") {
		t.Fatalf("口の無いブランドで起動した: rc=%d calls=%q", rc, s.calls())
	}
	if !strings.Contains(errb, "（ブランド zed）は続きから起動する口がまだ無い") {
		t.Fatalf("理由の文が違う: %q", errb)
	}
}
