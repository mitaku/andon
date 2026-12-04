package boot

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/BurntSushi/toml"
)

const codexMemory = "memories = { generate_memories = false, use_memories = false }\nfeatures = { memories = false }\nanalytics = { enabled = false }\n"

const codexHead = "# andon boot が足した（セルが信頼の境界。承認・sandbox の既存値は保ち、記憶と利用の統計は止める）\n"

func withoutCodexDefaults(s string) string {
	if !strings.HasPrefix(s, codexHead) {
		return s
	}
	rest := strings.TrimPrefix(s, codexHead)
	for strings.HasPrefix(rest, "features = ") || strings.HasPrefix(rest, "memories = ") || strings.HasPrefix(rest, "analytics = ") || strings.HasPrefix(rest, "approval_policy = ") || strings.HasPrefix(rest, "sandbox_mode = ") {
		rest = rest[strings.Index(rest, "\n")+1:]
	}
	return strings.TrimPrefix(rest, "\n")
}

func TestCodexConfigAndRulesFromNothing(t *testing.T) {
	f := newFixture(t)
	f.fullPackage(t)
	if err := Generate(f.env()); err != nil {
		t.Fatal(err)
	}
	cfg := filepath.Join(f.home, ".codex", "config.toml")
	want := codexHead + codexMemory + "approval_policy = \"never\"\nsandbox_mode = \"danger-full-access\"\n"
	if s := read(t, cfg); !strings.HasPrefix(s, want) {
		t.Errorf("config.toml = %q, want %q で始まる", s, want)
	}
	if st, err := os.Stat(cfg); err != nil || st.Mode().Perm() != 0o600 {
		t.Errorf("config.toml の権限: %v %v", st, err)
	}
	rules := filepath.Join(f.home, ".codex", "rules", "andon.rules")
	if s := read(t, rules); s != read(t, filepath.Join(f.pkg, "codex.rules")) {
		t.Errorf("andon.rules = %q", s)
	}

	f.log.Reset()
	before := snapshot(t, f.root)
	if err := Generate(f.env()); err != nil {
		t.Fatal(err)
	}
	if after := snapshot(t, f.root); after != before || f.log.Len() != 0 {
		t.Errorf("2回目に書いた: %s", f.log.String())
	}
}

func TestCodexConfigKeepsUserValues(t *testing.T) {
	f := newFixture(t)
	f.fullPackage(t)
	cfg := filepath.Join(f.home, ".codex", "config.toml")
	user := "model = \"gpt-x\"\r\napproval_policy = \"on-request\" # オーナーの値\r\n\r\n[profiles.ro]\r\nsandbox_mode = \"read-only\"\r\n\r\n[projects.\"/workspace\"]\r\ntrust_level = \"trusted\"\r\n"
	put(t, cfg, user)
	if err := os.Chmod(cfg, 0o640); err != nil {
		t.Fatal(err)
	}
	if err := genCodexConfig(f.env()); err != nil {
		t.Fatal(err)
	}
	got := read(t, cfg)
	want := codexHead + codexMemory + "sandbox_mode = \"danger-full-access\"\n\n" + strings.ReplaceAll(user, "\r\n", "\n")
	if got != want {
		t.Errorf("config.toml =\n%s\nwant\n%s", got, want)
	}
	if st, _ := os.Stat(cfg); st.Mode().Perm() != 0o640 {
		t.Errorf("権限を変えた: %v", st.Mode())
	}
	if !strings.Contains(f.log.String(), "Codex の既定を足した: memories features analytics sandbox_mode") {
		t.Errorf("ログ: %s", f.log.String())
	}

	both := codexMemory + "\"approval_policy\" = \"untrusted\"\nsandbox_mode='workspace-write'\n[sandbox_workspace_write]\nnetwork_access = true\n"
	put(t, cfg, both)
	f.log.Reset()
	if err := genCodexConfig(f.env()); err != nil {
		t.Fatal(err)
	}
	if s := read(t, cfg); s != both || strings.Contains(f.log.String(), "config.toml") {
		t.Errorf("今ある値を書き換えた: %q %s", s, f.log.String())
	}
}

func TestCodexRulesSkippedWithoutPackageFile(t *testing.T) {
	f := newFixture(t)
	if err := genCodexRules(f.env()); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Lstat(filepath.Join(f.home, ".codex", "rules")); err == nil {
		t.Error("パッケージに無いのに rules を作った")
	}
}

func TestCodexConfigKeepsBOMFirst(t *testing.T) {
	f := newFixture(t)
	cfg := filepath.Join(f.home, ".codex", "config.toml")
	put(t, cfg, "\ufeffapproval_policy = \"on-request\"\n")
	if err := genCodexConfig(f.env()); err != nil {
		t.Fatal(err)
	}
	want := "\ufeff" + codexHead + codexMemory + "sandbox_mode = \"danger-full-access\"\n\napproval_policy = \"on-request\"\n"
	if s := read(t, cfg); s != want {
		t.Errorf("config.toml = %q, want %q", s, want)
	}
}

func TestCodexConfigReadsMultilineStrings(t *testing.T) {
	f := newFixture(t)
	cfg := filepath.Join(f.home, ".codex", "config.toml")
	user := codexMemory + "developer_instructions = \"\"\"\n[example]\n\"\"\"\napproval_policy = \"on-request\"\nsandbox_mode = \"read-only\"\n"
	put(t, cfg, user)
	if err := genCodexConfig(f.env()); err != nil {
		t.Fatal(err)
	}
	if s := read(t, cfg); s != user {
		t.Errorf("今あるキーを重ねて足した: %q", s)
	}
}

func TestCodexConfigLeavesBrokenTOML(t *testing.T) {
	f := newFixture(t)
	cfg := filepath.Join(f.home, ".codex", "config.toml")
	put(t, cfg, "approval_policy = \n")
	if err := genCodexConfig(f.env()); err != nil {
		t.Fatal(err)
	}
	if s := read(t, cfg); s != "approval_policy = \n" || !strings.Contains(f.log.String(), "TOML として読めない") {
		t.Errorf("読めない設定に書いた: %q %s", s, f.log.String())
	}
}

func TestCodexMemoryDisabled(t *testing.T) {
	for name, user := range map[string]string{
		"empty":    "",
		"enabled":  "[features]\nmemories = true\napps = true\n[memories]\ngenerate_memories = true\nuse_memories = true\nmax_rollouts_per_startup = 8\n",
		"inline":   "memories = { use_memories = true }\n",
		"projects": "[memories]\nuse_memories = true\n[projects.\"/sample\"]\ntrust_level = \"trusted\"\n",
		"dotted":   "memories.generate_memories = true\n",
		"disabled": "[memories]\ngenerate_memories = false\nuse_memories = false\n",
	} {
		t.Run(name, func(t *testing.T) {
			f := newFixture(t)
			cfg := filepath.Join(f.home, ".codex", "config.toml")
			put(t, cfg, "model = \"gpt-x\"\napproval_policy = \"on-request\"\n"+user)
			if err := os.Chmod(cfg, 0o640); err != nil {
				t.Fatal(err)
			}
			if err := genCodexConfig(f.env()); err != nil {
				t.Fatal(err)
			}
			got := read(t, cfg)
			if st, err := os.Stat(cfg); err != nil || st.Mode().Perm() != 0o640 {
				t.Fatalf("権限を変えた: %v %v", st, err)
			}
			if _, err := codexTrusted(got); err != nil {
				t.Fatalf("信頼設定が読めない: %v", err)
			}
			var parsed map[string]any
			if _, err := toml.Decode(got, &parsed); err != nil {
				t.Fatal(err)
			}
			features, ok := parsed["features"].(map[string]any)
			if !ok || features["memories"] != false {
				t.Fatalf("記憶機能が止まっていない: %s", got)
			}
			if name == "enabled" && features["apps"] != true {
				t.Fatalf("ほかの機能を変えた: %s", got)
			}
			memory, ok := parsed["memories"].(map[string]any)
			if !ok || memory["generate_memories"] != false || memory["use_memories"] != false {
				t.Fatalf("記憶が止まっていない: %s", got)
			}
			if parsed["model"] != "gpt-x" || parsed["approval_policy"] != "on-request" {
				t.Fatalf("オーナーの値を変えた: %s", got)
			}
			if name == "enabled" && memory["max_rollouts_per_startup"] != int64(8) {
				t.Fatalf("ほかの記憶設定を変えた: %s", got)
			}
			if name == "enabled" || name == "inline" || name == "dotted" || name == "projects" {
				if backup := read(t, cfg+".bak"); backup != "model = \"gpt-x\"\napproval_policy = \"on-request\"\n"+user {
					t.Fatalf("元の設定を退避していない: %s", backup)
				}
			}
			f.log.Reset()
			if err := genCodexConfig(f.env()); err != nil {
				t.Fatal(err)
			}
			if read(t, cfg) != got || f.log.Len() != 0 {
				t.Fatalf("2回目に書いた: %s", f.log.String())
			}
		})
	}
}

// 利用の統計は analytics.enabled を書かないと送る側になる（ADR-0060 事実 16）。boot は表が無ければ足し、
// 表があって enabled が false でなければ書き直して止める。ほかのキーと、もう false の設定はそのまま。
func TestCodexAnalyticsDisabled(t *testing.T) {
	base := "model = \"gpt-x\"\napproval_policy = \"on-request\"\nmemories = { generate_memories = false, use_memories = false }\nfeatures = { memories = false }\n"
	for name, c := range map[string]struct {
		user    string
		rewrite bool
		other   map[string]any
	}{
		"missing":  {user: ""},
		"table":    {user: "[analytics]\nenabled = true\nextra = \"x\"\n", rewrite: true, other: map[string]any{"extra": "x"}},
		"inline":   {user: "analytics = { enabled = true }\n", rewrite: true},
		"dotted":   {user: "analytics.enabled = true\n", rewrite: true},
		"noflag":   {user: "[analytics]\nextra = 1\n", rewrite: true, other: map[string]any{"extra": int64(1)}},
		"string":   {user: "[analytics]\nenabled = \"false\"\n", rewrite: true},
		"disabled": {user: "[analytics]\nenabled = false\n"},
		"projects": {user: "[analytics]\nenabled = true\n[projects.\"/sample\"]\ntrust_level = \"trusted\"\n", rewrite: true},
	} {
		t.Run(name, func(t *testing.T) {
			f := newFixture(t)
			cfg := filepath.Join(f.home, ".codex", "config.toml")
			before := base + c.user
			put(t, cfg, before)
			if err := genCodexConfig(f.env()); err != nil {
				t.Fatal(err)
			}
			got := read(t, cfg)
			var parsed map[string]any
			if _, err := toml.Decode(got, &parsed); err != nil {
				t.Fatalf("書いた設定が TOML として読めない: %v\n%s", err, got)
			}
			analytics, ok := parsed["analytics"].(map[string]any)
			if !ok || analytics["enabled"] != false {
				t.Fatalf("利用の統計が止まっていない: %s", got)
			}
			for k, v := range c.other {
				if analytics[k] != v {
					t.Fatalf("analytics の %s を変えた: %s", k, got)
				}
			}
			if parsed["model"] != "gpt-x" || parsed["approval_policy"] != "on-request" {
				t.Fatalf("オーナーの値を変えた: %s", got)
			}
			if _, err := codexTrusted(got); err != nil {
				t.Fatalf("信頼設定が読めない: %v", err)
			}
			backup, err := os.ReadFile(cfg + ".bak")
			if c.rewrite != (err == nil) {
				t.Fatalf("退避の有無が違う（書き直すはず %v）: %v\n%s", c.rewrite, err, got)
			}
			if c.rewrite && string(backup) != before {
				t.Fatalf("元の設定を退避していない: %s", backup)
			}
			if c.rewrite && !strings.Contains(f.log.String(), "analytics を書き直して止めた") {
				t.Fatalf("ログ: %s", f.log.String())
			}
			switch name {
			case "missing":
				if want := codexHead + "analytics = { enabled = false }\nsandbox_mode = \"danger-full-access\"\n\n" + before; got != want {
					t.Fatalf("config.toml =\n%s\nwant\n%s", got, want)
				}
			case "disabled":
				// 当たる場合があること: sandbox_mode だけを足し、analytics の表は書き換えない
				if want := codexHead + "sandbox_mode = \"danger-full-access\"\n\n" + before; got != want {
					t.Fatalf("もう止めてある analytics を書き換えた:\n%s", got)
				}
			}
			f.log.Reset()
			if err := genCodexConfig(f.env()); err != nil {
				t.Fatal(err)
			}
			if read(t, cfg) != got || f.log.Len() != 0 {
				t.Fatalf("2回目に書いた: %s", f.log.String())
			}
		})
	}
}

func TestCodexAnalyticsNotTable(t *testing.T) {
	f := newFixture(t)
	cfg := filepath.Join(f.home, ".codex", "config.toml")
	put(t, cfg, "analytics = true\n")
	err := genCodexConfig(f.env())
	if err == nil || !strings.Contains(err.Error(), "analytics が表ではない") {
		t.Fatalf("表でない analytics を断らなかった: %v", err)
	}
	if s := read(t, cfg); s != "analytics = true\n" {
		t.Fatalf("断ったのに書いた: %q", s)
	}
}

// 記憶の表を直すために TOML を書き直すと、encoder は空の [projects] を出す。trustCodex はその形を読めず信頼を足さないので、
// genCodexConfig が書き直したあとも trustCodex が全部の根に信頼を足せることを、2つを続けて通して見る。
func TestCodexRewriteKeepsProjectsReadableForTrust(t *testing.T) {
	f := newFixture(t)
	e, roots := trustEnv(t, f)
	cfg := filepath.Join(f.home, ".codex", "config.toml")
	put(t, cfg, "[memories]\nuse_memories = true\n[projects."+quoteTOML(roots[0])+"]\ntrust_level = \"trusted\"\n")
	if err := genCodexConfig(e); err != nil {
		t.Fatal(err)
	}
	// 当たる場合があること: 書き直しを通った（退避がある）ので、encoder の出した表の並びを trustCodex が読む
	if _, err := os.Stat(cfg + ".bak"); err != nil {
		t.Fatalf("書き直しを通っていない: %v\n%s", err, read(t, cfg))
	}
	f.log.Reset()
	if err := trustCodex(e); err != nil {
		t.Fatal(err)
	}
	got := read(t, cfg)
	if strings.Contains(f.log.String(), "信頼を足さない") {
		t.Fatalf("書き直したあとの設定に信頼を足さなかった: %s\n%s", f.log.String(), got)
	}
	trusted, err := codexTrusted(got)
	if err != nil {
		t.Fatalf("信頼を足したあとが TOML として読めない: %v\n%s", err, got)
	}
	for _, r := range roots {
		if !trusted[r] {
			t.Errorf("%s を信頼していない:\n%s", r, got)
		}
	}
}
