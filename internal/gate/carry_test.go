package gate

import (
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"andon/internal/ledger"
)

// carryRepo は、取り込みの形を見る検査の土台: origin（bare）と、担当の worktree の clone と、main を進めて
// GitHub の側で取り込む別の clone。report は担当が PR に出した報告の commit。
type carryRepo struct {
	t                 *testing.T
	origin, wt, other string
	report            string
}

func (r *carryRepo) git(dir string, args ...string) string {
	r.t.Helper()
	c := exec.Command("git", append([]string{"-C", dir}, args...)...)
	out, err := c.CombinedOutput()
	if err != nil {
		r.t.Fatalf("git %v: %v\n%s", args, err, out)
	}
	return strings.TrimSpace(string(out))
}

// write は dir のファイルを書いて commit し、commit を返す。
func (r *carryRepo) write(dir, file, body, msg string) string {
	r.t.Helper()
	p := filepath.Join(dir, file)
	os.MkdirAll(filepath.Dir(p), 0o755)
	if err := os.WriteFile(p, []byte(body), 0o644); err != nil {
		r.t.Fatal(err)
	}
	r.git(dir, "add", "-A")
	r.git(dir, "commit", "-q", "-m", msg)
	return r.git(dir, "rev-parse", "HEAD")
}

func newCarryRepo(t *testing.T) *carryRepo {
	t.Helper()
	if _, err := exec.LookPath("git"); err != nil {
		t.Skip("git が無い")
	}
	dir := t.TempDir()
	cfg := filepath.Join(dir, "gitconfig")
	os.WriteFile(cfg, []byte("[user]\n\tname = t\n\temail = t@example.com\n[init]\n\tdefaultBranch = main\n"), 0o644)
	t.Setenv("GIT_CONFIG_GLOBAL", cfg)
	t.Setenv("GIT_CONFIG_NOSYSTEM", "1")
	r := &carryRepo{t: t, origin: filepath.Join(dir, "origin.git"), wt: filepath.Join(dir, "wt"), other: filepath.Join(dir, "other")}
	r.git(dir, "init", "-q", "--bare", "-b", "main", r.origin)
	r.git(dir, "clone", "-q", r.origin, r.wt)
	r.write(r.wt, "a.txt", "1\n2\n3\n4\n5\n", "base")
	r.git(r.wt, "push", "-q", "origin", "HEAD:main")
	// 空の origin の clone には origin/HEAD が無い（GitHub の clone と同じに、既定の branch を指させる。レビューの照合が読む）
	r.git(r.wt, "symbolic-ref", "refs/remotes/origin/HEAD", "refs/remotes/origin/main")
	r.git(r.wt, "checkout", "-q", "-b", "pr")
	r.report = r.write(r.wt, "a.txt", "1\n2\n3\n4\n5\np\n", "pr")
	r.git(r.wt, "push", "-q", "origin", "HEAD:pr")
	r.git(dir, "clone", "-q", r.origin, r.other)
	return r
}

// advanceMain は、別の PR が main に入ったことにする（other で main を進めて push する）。
func (r *carryRepo) advanceMain(file, body string) string {
	r.t.Helper()
	r.git(r.other, "checkout", "-q", "main")
	r.git(r.other, "pull", "-q", "origin", "main")
	c := r.write(r.other, file, body, "main "+file)
	r.git(r.other, "push", "-q", "origin", "HEAD:main")
	return c
}

// update は、GitHub の「Update branch」に当たる取り込み: other で PR の branch に main を merge して push する。
// edit が空でなければ、合わせたあと中身を書き足して同じ merge commit にする（手を入れた merge）。
func (r *carryRepo) update(edit func(dir string)) string {
	r.t.Helper()
	r.git(r.other, "fetch", "-q", "origin")
	r.git(r.other, "checkout", "-q", "-B", "pr", "origin/pr")
	if edit == nil {
		r.git(r.other, "merge", "-q", "--no-edit", "origin/main")
	} else {
		c := exec.Command("git", "-C", r.other, "merge", "--no-commit", "--no-ff", "origin/main")
		_, _ = c.CombinedOutput() // 衝突しても続けて手で解く
		edit(r.other)
		r.git(r.other, "add", "-A")
		r.git(r.other, "commit", "-q", "--no-edit")
	}
	r.git(r.other, "push", "-q", "origin", "HEAD:pr")
	return r.git(r.other, "rev-parse", "HEAD")
}

func TestCarryChain(t *testing.T) {
	r := newCarryRepo(t)
	fetch := func(head string) {
		t.Helper()
		if err := FetchCarry(r.wt, head, "main"); err != nil {
			t.Fatal(err)
		}
	}

	// 衝突の無い取り込み: GitHub の側で作られた merge commit は、fetch するまで手元に無い
	r.advanceMain("b.txt", "b\n")
	h1 := r.update(nil)
	if got := CarryChain(r.wt, h1, r.report, "main"); got != nil {
		t.Fatalf("取ってくる前の head を読めた: %v", got)
	}
	fetch(h1)
	if got := CarryChain(r.wt, h1, r.report, "main"); !slices.Equal(got, []string{h1}) {
		t.Fatalf("衝突の無い取り込みを取り込みの形と読まない: %v", got)
	}
	if CarryChain(r.wt, r.report, r.report, "main") != nil {
		t.Fatal("報告の commit そのものを取り込みと読んだ")
	}
	if CarryChain(r.wt, h1, strings.Repeat("0", 40), "main") != nil {
		t.Fatal("別の報告の commit からつながると読んだ")
	}

	// 2 度目の取り込み（予約のあと main がまた進んだ）: 鎖は head が先頭で 2 つ
	r.advanceMain("c.txt", "c\n")
	h2 := r.update(nil)
	fetch(h2)
	if got := CarryChain(r.wt, h2, r.report, "main"); !slices.Equal(got, []string{h2, h1}) {
		t.Fatalf("続けて取り込んだ head の鎖が違う: %v", got)
	}

	// 親の並びが逆の merge（main の側で PR の branch を merge した形）も同じに読む
	r.advanceMain("d.txt", "d\n")
	r.git(r.other, "checkout", "-q", "-B", "rev", "origin/main")
	r.git(r.other, "merge", "-q", "--no-edit", h2)
	h3 := r.git(r.other, "rev-parse", "HEAD")
	r.git(r.other, "push", "-q", "origin", "HEAD:pr", "--force")
	fetch(h3)
	if got := CarryChain(r.wt, h3, r.report, "main"); !slices.Equal(got, []string{h3, h2, h1}) {
		t.Fatalf("親の並びが逆の取り込みを読まない: %v", got)
	}
}

func TestCarryChainRejects(t *testing.T) {
	for _, c := range []struct {
		name string
		make func(r *carryRepo) string
	}{
		{"手を入れた merge（合わせたあと中身を書き足した）", func(r *carryRepo) string {
			r.advanceMain("b.txt", "b\n")
			return r.update(func(dir string) { os.WriteFile(filepath.Join(dir, "evil.txt"), []byte("x\n"), 0o644) })
		}},
		{"衝突を手で解いた merge（足した行と消した行は報告の commit と同じ）", func(r *carryRepo) string {
			// main が足す行は数字にする（英字の行は git が hunk の見出しの囲みの行に拾い、PR の差分が違って見える）
			r.advanceMain("a.txt", "1\n2\n3\n4\n5\n6\n")
			h := r.update(func(dir string) { os.WriteFile(filepath.Join(dir, "a.txt"), []byte("1\n2\n3\n4\n5\n6\np\n"), 0o644) })
			if err := FetchCarry(r.wt, h, "main"); err != nil {
				r.t.Fatal(err)
			}
			if !ledger.SamePatch(r.wt, r.report, h) {
				r.t.Fatal("前提: 手で解いた merge の PR の差分が報告の commit と同じでない（形の照らしが何も見ない）")
			}
			return h
		}},
		{"取り込みのあとに積んだ普通の commit", func(r *carryRepo) string {
			r.advanceMain("b.txt", "b\n")
			r.update(nil)
			c := r.write(r.other, "a.txt", "1\n2\n3 more\n4\n5\np\n", "more")
			r.git(r.other, "push", "-q", "origin", "HEAD:pr")
			return c
		}},
		{"普通の commit", func(r *carryRepo) string {
			r.git(r.wt, "checkout", "-q", "pr")
			c := r.write(r.wt, "a.txt", "1\n2\n3\n4 more\n5\np\n", "more")
			r.git(r.wt, "push", "-q", "origin", "HEAD:pr")
			return c
		}},
		{"親が両方とも main にある merge", func(r *carryRepo) string {
			a := r.advanceMain("b.txt", "b\n")
			r.git(r.other, "checkout", "-q", "-B", "side", a+"^")
			r.write(r.other, "c.txt", "c\n", "side")
			r.git(r.other, "merge", "-q", "--no-edit", a)
			m := r.git(r.other, "rev-parse", "HEAD")
			r.git(r.other, "push", "-q", "origin", m+":refs/heads/main", "--force")
			return m
		}},
		{"もう一方の親が既定の branch に無い merge（main に入っていない別の branch を合わせた）", func(r *carryRepo) string {
			r.git(r.other, "checkout", "-q", "-B", "side", "origin/main")
			r.write(r.other, "s.txt", "s\n", "side")
			r.git(r.other, "push", "-q", "origin", "HEAD:side")
			r.git(r.other, "checkout", "-q", "-B", "pr", "origin/pr")
			r.git(r.other, "merge", "-q", "--no-edit", "side")
			m := r.git(r.other, "rev-parse", "HEAD")
			r.git(r.other, "push", "-q", "origin", "HEAD:pr")
			// 中身は 2 つの親の自動の合わせと同じ（形の 4 つ目は満たす）。満たさないのは 3 つ目だけ
			if tree := r.git(r.other, "rev-parse", m+"^{tree}"); tree != r.git(r.other, "merge-tree", "--write-tree", r.report, "side") {
				r.t.Fatal("前提: 自動の合わせと同じ中身でない")
			}
			return m
		}},
		{"報告の commit とつながらない取り込み（別の PR の branch に main を合わせた）", func(r *carryRepo) string {
			r.advanceMain("b.txt", "b\n")
			r.git(r.other, "checkout", "-q", "-B", "elsewhere", "origin/main~1")
			r.write(r.other, "e.txt", "e\n", "elsewhere")
			r.git(r.other, "merge", "-q", "--no-edit", "origin/main")
			m := r.git(r.other, "rev-parse", "HEAD")
			r.git(r.other, "push", "-q", "origin", "HEAD:pr", "--force")
			return m
		}},
	} {
		t.Run(c.name, func(t *testing.T) {
			r := newCarryRepo(t)
			head := c.make(r)
			if err := FetchCarry(r.wt, head, "main"); err != nil {
				t.Fatal(err)
			}
			if got := CarryChain(r.wt, head, r.report, "main"); got != nil {
				t.Fatalf("取り込みの形と読んだ: %v", got)
			}
		})
	}
}

func TestFetchCarryRefuses(t *testing.T) {
	r := newCarryRepo(t)
	for _, c := range []struct{ head, branch string }{
		{"abc", "main"},
		{r.report, ""},
		{r.report, "-x"},
		{r.report, "a:b"},
	} {
		if FetchCarry(r.wt, c.head, c.branch) == nil {
			t.Errorf("FetchCarry(%q, %q) が断らない", c.head, c.branch)
		}
	}
	if err := FetchCarry(r.wt, strings.Repeat("e", 40), "main"); err == nil {
		t.Error("origin に無い head の fetch が誤りを返さない")
	}
	// origin に無い head でも既定の branch は取れる（gate は取り込みの形でないと読んで差し戻す）。origin に届かなければ取れない（判定しない）
	if err := FetchBase(r.wt, "main"); err != nil {
		t.Errorf("既定の branch だけの fetch が落ちた: %v", err)
	}
	// 利用者の git の設定に origin があっても、clone の origin から取る
	r.git(r.wt, "config", "--global", "remote.origin.url", filepath.Join(t.TempDir(), "user.git"))
	if err := FetchBase(r.wt, "main"); err != nil {
		t.Errorf("利用者の origin がある fetch: %v", err)
	}
	r.git(r.wt, "remote", "set-url", "origin", filepath.Join(t.TempDir(), "no-such-origin"))
	if FetchBase(r.wt, "main") == nil {
		t.Error("origin に届かないのに既定の branch の fetch が誤りを返さない")
	}
	r.git(r.wt, "config", "--local", "--unset", "remote.origin.url")
	if err := FetchBase(r.wt, "main"); err == nil || !strings.Contains(err.Error(), "clone の設定に origin の URL が無い") {
		t.Errorf("clone に origin が無い理由を言わない: %v", err)
	}
}

// 浅い clone でも、main に無いと言い切れる取り込みは通し、PR の側の親が main に在るかを言い切れない取り込みは形に合わないと読む。
func TestCarryChainShallow(t *testing.T) {
	r := newCarryRepo(t)
	r.git(r.other, "fetch", "-q")
	// PR の commit は m1 の手前で main に入っている。m1 から先が手元に無くても、分かれ目（base）は main のもう 1 つの親 x から見える。
	// main: base ← report ← m1 ← m2（親は m1 と x）、base ← x
	base := r.git(r.other, "rev-parse", "HEAD")
	r.git(r.other, "merge", "-q", "--ff-only", r.report)
	side := r.write(r.other, "b.txt", "b\n", "m1")
	x := r.git(r.other, "commit-tree", "-p", base, "-m", "x", base+"^{tree}")
	main := r.git(r.other, "commit-tree", "-p", side, "-p", x, "-m", "m2", side+"^{tree}")
	r.git(r.other, "push", "-q", "origin", main+":refs/heads/main")
	head := r.git(r.other, "commit-tree", "-p", r.report, "-p", main, "-m", "merge", main+"^{tree}")
	r.git(r.other, "push", "-q", "origin", head+":refs/heads/carried")
	r.git(r.wt, "fetch", "-q", "origin", "+refs/heads/*:refs/remotes/origin/*")
	if got := CarryChain(r.wt, head, r.report, "main"); got != nil {
		t.Fatalf("前提: 浅くない clone で、main に入った親の取り込みを通した: %v", got)
	}
	// m1 で切った浅い clone（report は PR の側から手元に在る）
	if err := os.WriteFile(filepath.Join(r.wt, ".git", "shallow"), []byte(side+"\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if got := CarryChain(r.wt, head, r.report, "main"); got != nil {
		t.Errorf("main に入ったかを言い切れない親の取り込みを通した: %v", got)
	}
}

// 浅くても、main と PR の分かれ目までが手元に在れば、取り込みの形を読める。
func TestCarryChainShallowKnown(t *testing.T) {
	r := newCarryRepo(t)
	root := r.git(r.wt, "rev-parse", "refs/remotes/origin/main")
	r.advanceMain("b.txt", "b\n")
	head := r.update(nil)
	r.git(r.wt, "fetch", "-q", "origin")
	if got := CarryChain(r.wt, head, r.report, "main"); len(got) != 1 {
		t.Fatalf("前提: 取り込みの形を読めない: %v", got)
	}
	if err := os.WriteFile(filepath.Join(r.wt, ".git", "shallow"), []byte(root+"\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if got := CarryChain(r.wt, head, r.report, "main"); len(got) != 1 {
		t.Errorf("分かれ目までが在る浅い clone の取り込み: %v", got)
	}
}

func TestCarries(t *testing.T) {
	deleg := []string{"委譲の外（merge: none < B）"}
	late := []string{"GitHub の checks が1つも無いまま 30 分過ぎた"}
	for _, c := range []struct {
		name     string
		decision string
		reasons  []string
		before   *Record
		want     bool
	}{
		{"approve を approve で", "approve", nil, &Record{Decision: "approve"}, true},
		{"needs_human を同じ理由で", "needs_human", deleg, &Record{Decision: "needs_human", Reasons: deleg}, true},
		{"needs_human の理由が変わった（新しい理由をオーナーに聞く）", "needs_human", late, &Record{Decision: "needs_human", Reasons: deleg}, false},
		{"needs_human に理由が足された", "needs_human", append(append([]string{}, deleg...), late...), &Record{Decision: "needs_human", Reasons: deleg}, false},
		{"approve から needs_human", "needs_human", deleg, &Record{Decision: "approve"}, false},
		{"needs_human から approve", "approve", nil, &Record{Decision: "needs_human", Reasons: deleg}, false},
		{"fix は引き継がない", "fix", nil, &Record{Decision: "fix"}, false},
		{"wait は引き継がない", "wait", nil, &Record{Decision: "wait"}, false},
		{"前の記録が無い", "approve", nil, nil, false},
	} {
		if got := Carries(c.decision, c.reasons, c.before); got != c.want {
			t.Errorf("%s: Carries = %v, want %v", c.name, got, c.want)
		}
	}
}

func TestCarriedDecision(t *testing.T) {
	lib := t.TempDir()
	put := func(head, decision, at string) {
		os.MkdirAll(filepath.Join(lib, "gate"), 0o755)
		b, _ := json.Marshal(Record{Head: head, Decision: decision, At: at})
		os.WriteFile(filepath.Join(lib, "gate", head+".json"), b, 0o644)
	}
	h := func(c string) string { return strings.Repeat(c, 40) }
	dec := func(r *Record) string {
		if r == nil {
			return ""
		}
		return r.Decision
	}
	if got, o := carriedDecision(lib, []string{h("c"), h("b")}, h("a")); got != nil || o != "" {
		t.Fatalf("記録が無いのに判定を返した: %v %q", got, o)
	}
	put(h("a"), "needs_human", "2026-11-01T00:00:00Z")
	put(h("b"), "approve", "2026-11-02T00:00:00Z")
	put(h("c"), "fix", "2026-11-03T00:00:00Z") // 鎖の先頭（今の head）の記録は数えない
	if got, o := carriedDecision(lib, []string{h("c"), h("b")}, h("a")); dec(got) != "approve" || o != h("b") {
		t.Fatalf("一番新しい前の判定と、その head を返さない: %q %q", dec(got), o)
	}
	// 鎖の途中の head の記録が前の判定を引き継いだものなら、元の head は引き継ぎの元（問いが指す head）
	b, _ := json.Marshal(Record{Head: h("b"), Decision: "approve", At: "2026-11-02T00:00:00Z", CarriedFrom: h("a")})
	os.WriteFile(filepath.Join(lib, "gate", h("b")+".json"), b, 0o644)
	if got, o := carriedDecision(lib, []string{h("c"), h("b")}, h("a")); dec(got) != "approve" || o != h("a") {
		t.Fatalf("引き継いだ記録の元の head を返さない: %q %q", dec(got), o)
	}
	// 中の head が別の head の記録（書き違い）なら数えない
	b, _ = json.Marshal(Record{Head: h("d"), Decision: "fix", At: "2026-11-05T00:00:00Z"})
	os.WriteFile(filepath.Join(lib, "gate", h("b")+".json"), b, 0o644)
	if got, o := carriedDecision(lib, []string{h("c"), h("b")}, h("a")); dec(got) != "needs_human" || o != h("a") {
		t.Fatalf("head の合わない記録を数えた: %q %q", dec(got), o)
	}
}

func TestChecksOverdueAt(t *testing.T) {
	lib := t.TempDir()
	head := strings.Repeat("a", 40)
	rows := []ledger.Row{{ID: "D-0001", At: "2026-11-01T00:00:00Z", Change: map[string]any{"status": "review"}}}
	now := time.Date(2026, 11, 1, 1, 0, 0, 0, time.UTC) // review に入ってから 60 分
	if !ChecksOverdueAt(rows, "D-0001", lib, head, now, 30) {
		t.Fatal("控えの無い head で、review に入った時刻から 30 分を過ぎたのに過ぎたと読まない")
	}
	FirstSeen(lib, head, now.Add(-10*time.Minute), true) // 取り込みの形の head を 10 分前に初めて見た
	if ChecksOverdueAt(rows, "D-0001", lib, head, now, 30) {
		t.Fatal("取り込みの形の head を初めて見てから 10 分なのに、review の時刻で過ぎたと読んだ（dispatcher が gate を回し続ける）")
	}
	if !ChecksOverdueAt(rows, "D-0001", lib, head, now.Add(25*time.Minute), 30) {
		t.Fatal("初めて見てから 35 分を過ぎても過ぎたと読まない")
	}
	if _, ok := SeenAt(lib, strings.Repeat("b", 40)); ok {
		t.Fatal("控えの無い head の時刻を読めた")
	}
}

func TestFirstSeen(t *testing.T) {
	lib := t.TempDir()
	head := strings.Repeat("a", 40)
	t0 := time.Date(2026, 11, 1, 0, 0, 0, 0, time.UTC)
	if got := FirstSeen(lib, head, t0, false); !got.Equal(t0) {
		t.Fatalf("--dry-run で now を返さない: %v", got)
	}
	if _, err := os.Stat(filepath.Join(lib, "gate", head+seenSuffix)); !os.IsNotExist(err) {
		t.Fatal("--dry-run で控えを置いた")
	}
	if got := FirstSeen(lib, head, t0, true); !got.Equal(t0) {
		t.Fatalf("初めて見た時刻が now でない: %v", got)
	}
	later := t0.Add(45 * time.Minute)
	if got := FirstSeen(lib, head, later, true); !got.Equal(t0) {
		t.Fatalf("2 度目に初めて見た時刻を書き直した: %v", got)
	}
	if overdueSince(FirstSeen(lib, head, t0.Add(10*time.Minute), true), t0.Add(10*time.Minute), 30) {
		t.Fatal("初めて見てから 10 分で上限の 30 分を過ぎたと読んだ")
	}
	if !overdueSince(FirstSeen(lib, head, later, true), later, 30) {
		t.Fatal("初めて見てから 45 分で上限の 30 分を過ぎたと読まない")
	}
	// 控えは .json でないので、gate の記録を読む口（*.json を拾う）に混ざらない
	m, _ := filepath.Glob(filepath.Join(lib, "gate", "*.json"))
	if len(m) != 0 {
		t.Fatalf("控えが記録の glob に当たる: %v", m)
	}
}

// origin が github.com の SSH の URL の clone でも、取り込みの形を見る前の fetch（FetchCarry・FetchBase）を HTTPS で打つ。
// 偽の git は、HTTPS への書き換えを渡された呼び出しだけを手元の origin へ向け、ほかは SSH で落とす。
func TestFetchCarrySSHOrigin(t *testing.T) {
	for _, from := range []string{"git@github.com:", "ssh://git@github.com/"} {
		t.Run(from, func(t *testing.T) {
			r := newCarryRepo(t)
			main := r.advanceMain("b.txt", "b\n")
			head := r.update(nil)
			r.git(r.wt, "remote", "set-url", "origin", from+"example/app")
			real, err := exec.LookPath("git")
			if err != nil {
				t.Fatal(err)
			}
			bin := t.TempDir()
			fake := "#!/bin/bash\nargs=()\nfor a in \"$@\"; do\n" +
				"  if [ \"$a\" = 'url.https://github.com/.insteadOf=" + from + "' ]; then a='url.file://" + r.origin + ".insteadOf=" + from + "example/app'; fi\n" +
				"  args+=(\"$a\")\ndone\nGIT_SSH_COMMAND=false exec " + real + " \"${args[@]}\"\n"
			if err := os.WriteFile(filepath.Join(bin, "git"), []byte(fake), 0o755); err != nil {
				t.Fatal(err)
			}
			t.Setenv("PATH", bin+string(os.PathListSeparator)+os.Getenv("PATH"))
			if exec.Command("git", "-C", r.wt, "ls-remote", "origin").Run() == nil {
				t.Fatal("前提: 書き換えを渡さない git が origin に届いた")
			}
			if err := FetchBase(r.wt, "main"); err != nil {
				t.Error(err)
			}
			if got := r.git(r.wt, "rev-parse", "refs/remotes/origin/main"); got != main {
				t.Errorf("origin/main %s, want %s", got, main)
			}
			if err := FetchCarry(r.wt, head, "main"); err != nil {
				t.Error(err)
			}
			r.git(r.wt, "cat-file", "-e", head)
		})
	}
}

// 担当の worktree の置き場が repo でない（外側の repo の中のフォルダ・それを指す symlink）とき、取り込みの形を見る fetch は外側の repo に
// 取らずに誤りを返し、形の読みは外側の repo の commit を読まない。
func TestCarryStaysInWorktree(t *testing.T) {
	r := newCarryRepo(t)
	r.advanceMain("b.txt", "b\n")
	head := r.update(nil)
	plain, link := filepath.Join(r.wt, "plain"), filepath.Join(r.wt, "link")
	if err := os.Mkdir(plain, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(plain, link); err != nil {
		t.Fatal(err)
	}
	main := r.git(r.wt, "rev-parse", "refs/remotes/origin/main")
	for _, dir := range []string{plain, link} {
		if FetchCarry(dir, head, "main") == nil || FetchBase(dir, "main") == nil {
			t.Errorf("%s: repo でない置き場で取った", dir)
		}
	}
	if exec.Command("git", "-C", r.wt, "cat-file", "-e", head).Run() == nil || r.git(r.wt, "rev-parse", "refs/remotes/origin/main") != main {
		t.Error("外側の repo に取った")
	}
	if err := FetchCarry(r.wt, head, "main"); err != nil {
		t.Fatal(err)
	}
	if got := CarryChain(r.wt, head, r.report, "main"); len(got) != 1 {
		t.Fatalf("前提: 外側の repo では形に合う入力でない: %v", got)
	}
	for _, dir := range []string{plain, link} {
		if got := CarryChain(dir, head, r.report, "main"); got != nil {
			t.Errorf("%s: 外側の repo の commit で形に合うと読んだ: %v", dir, got)
		}
	}
}
