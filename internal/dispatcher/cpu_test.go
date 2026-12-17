package dispatcher

import (
	"bufio"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"andon/internal/otel"
)

// fakeProc は偽の /proc と cgroup の置き場を作り、cpu.go の読む先を差し替える。
type fakeProc struct {
	t      *testing.T
	proc   string
	cgroup string
}

func newFakeProc(t *testing.T) *fakeProc {
	t.Helper()
	d := t.TempDir()
	f := &fakeProc{t: t, proc: filepath.Join(d, "proc"), cgroup: filepath.Join(d, "cgroup")}
	for _, dir := range []string{f.proc, f.cgroup} {
		if err := os.MkdirAll(dir, 0o755); err != nil {
			t.Fatal(err)
		}
	}
	f.write(filepath.Join(f.proc, "stat"), "cpu  1 2 3\nbtime 1764547200\n") // 2025-12-01T00:00:00Z
	f.write(filepath.Join(f.cgroup, "cpu.max"), "800000 100000\n")
	oldProc, oldCg := cpuProcRoot, cpuCgroupDir
	cpuProcRoot, cpuCgroupDir = f.proc, f.cgroup
	t.Cleanup(func() { cpuProcRoot, cpuCgroupDir = oldProc, oldCg })
	return f
}

func (f *fakeProc) write(path, body string) {
	f.t.Helper()
	if err := os.WriteFile(path, []byte(body), 0o644); err != nil {
		f.t.Fatal(err)
	}
}

func (f *fakeProc) cg(usage, system, throttled int64) {
	f.write(filepath.Join(f.cgroup, "cpu.stat"), fmt.Sprintf("usage_usec %d\nuser_usec %d\nsystem_usec %d\nnr_periods 100\nnr_throttled %d\n", usage, usage-system, system, throttled))
}

// set はプロセスを置く。ticks は utime、child は cutime。cwd が空なら作業フォルダを置かない。
func (f *fakeProc) set(pid, ppid int, start, ticks, child int64, cwd string, argv ...string) {
	f.t.Helper()
	dir := filepath.Join(f.proc, fmt.Sprint(pid))
	if err := os.MkdirAll(dir, 0o755); err != nil {
		f.t.Fatal(err)
	}
	comm := "x"
	if len(argv) > 0 {
		comm = filepath.Base(argv[0])
	}
	f.write(filepath.Join(dir, "stat"), fmt.Sprintf("%d (%s) S %d 1 1 0 -1 0 0 0 0 0 %d 0 %d 0 20 0 1 0 %d 0 0\n", pid, comm, ppid, ticks, child, start))
	f.write(filepath.Join(dir, "comm"), comm+"\n")
	f.write(filepath.Join(dir, "cmdline"), strings.Join(argv, "\x00")+"\x00")
	_ = os.Remove(filepath.Join(dir, "cwd"))
	if cwd != "" {
		if err := os.Symlink(cwd, filepath.Join(dir, "cwd")); err != nil {
			f.t.Fatal(err)
		}
	}
}

// zombie はプロセスを、終わって親に待たれていない zombie（state Z）にする。tick は今のまま残る。
func (f *fakeProc) zombie(pid int) {
	f.t.Helper()
	path := filepath.Join(f.proc, fmt.Sprint(pid), "stat")
	b, err := os.ReadFile(path)
	if err != nil {
		f.t.Fatal(err)
	}
	f.write(path, strings.Replace(string(b), ") S ", ") Z ", 1))
}

func (f *fakeProc) gone(pid int) {
	if err := os.RemoveAll(filepath.Join(f.proc, fmt.Sprint(pid))); err != nil {
		f.t.Fatal(err)
	}
}

func cpuLines(t *testing.T, dir string) []CPULine {
	t.Helper()
	paths, _ := filepath.Glob(filepath.Join(dir, "*.jsonl"))
	var out []CPULine
	for _, p := range paths {
		fh, err := os.Open(p)
		if err != nil {
			t.Fatal(err)
		}
		sc := bufio.NewScanner(fh)
		sc.Buffer(nil, 1<<20)
		for sc.Scan() {
			var l CPULine
			if err := json.Unmarshal(sc.Bytes(), &l); err != nil {
				t.Fatalf("%s の行が読めない: %v: %s", p, err, sc.Text())
			}
			out = append(out, l)
		}
		_ = fh.Close()
	}
	return out
}

func topOf(l CPULine, pid int) *CPUProc {
	for i := range l.Top {
		if l.Top[i].PID == pid {
			return &l.Top[i]
		}
	}
	return nil
}

var t0 = time.Date(2026, 12, 8, 7, 0, 0, 0, time.UTC)

// 初めは差の元が無いので baseline の行だけ。5 分たつまでは書かず、5 分たてば cgroup の差と、プロセスごとの分と課題ごとの和を書く。
func TestRecordCPUBaselineThenDelta(t *testing.T) {
	f := newFakeProc(t)
	dir := t.TempDir()
	wt := "/workspace/.worktrees/andon/andon-A-0007"
	f.cg(1_000_000, 600_000, 10)
	f.set(1, 0, 1, 5, 0, "/", "/sbin/docker-init", "--", "bash")
	f.set(100, 1, 50, 100, 0, wt, "/usr/bin/claude", "--model", "opus")
	f.set(200, 100, 60, 10, 0, wt+"/internal", "bash", "tests/verify-andon.sh")
	f.set(300, 1, 70, 7, 0, "/workspace/projects/andon/kanban/issues/A-0008", "codex")
	f.set(500, 1, 90, 0, 0, wt+"-r2", "bash", "tests/run")
	if ok, err := RecordCPU(dir, t0); !ok || err != nil {
		t.Fatalf("初めの記録を書かない: %v %v", ok, err)
	}
	if ok, err := RecordCPU(dir, t0.Add(4*time.Minute)); ok || err != nil {
		t.Fatalf("5 分たつ前に書いた: %v %v", ok, err)
	}
	f.cg(1_000_000+3_000_000, 600_000+2_000_000, 25)
	f.set(100, 1, 50, 150, 0, wt, "/usr/bin/claude", "--model", "opus")          // +50
	f.set(200, 100, 60, 110, 0, wt+"/internal", "bash", "tests/verify-andon.sh") // +100
	f.set(400, 200, 80, 30, 0, "", "go", "test", "./...")                        // 新しい。課題は親から
	f.set(500, 1, 90, 20, 0, wt+"-r2/internal", "bash", "tests/run")             // レビュアーの見る worktree
	if ok, err := RecordCPU(dir, t0.Add(5*time.Minute)); !ok || err != nil {
		t.Fatalf("5 分たっても書かない: %v %v", ok, err)
	}
	ls := cpuLines(t, dir)
	if len(ls) != 2 {
		t.Fatalf("行が %d（2 のはず）", len(ls))
	}
	if !ls[0].Baseline || ls[0].Delta != nil || ls[0].Top != nil || ls[0].Cgroup["usage_usec"] != 1_000_000 {
		t.Errorf("初めの行が baseline でない: %+v", ls[0])
	}
	l := ls[1]
	if l.Baseline || l.Secs != 300 || l.LimitCPUs != 8 || l.At != "2026-12-08T07:05:00Z" {
		t.Errorf("2 行目の頭が違う: %+v", l)
	}
	if l.Delta["usage_usec"] != 3_000_000 || l.Delta["system_usec"] != 2_000_000 || l.Delta["nr_throttled"] != 15 {
		t.Errorf("cgroup の差が違う: %v", l.Delta)
	}
	if got := l.Issues["A-0007-r2"]; got != 20*cpuTick {
		t.Errorf("レビュアーの見る worktree を課題と回にしない: %v", l.Issues)
	}
	if l.Cmds["bash tests/verify-andon.sh"] != 100*cpuTick || l.Cmds["go test ./..."] != 30*cpuTick || l.Cmds["claude"] != 50*cpuTick {
		t.Errorf("コマンドの頭ごとの和が違う: %v", l.Cmds)
	}
	if got := l.Issues["A-0007"]; got != (50+100+30)*cpuTick {
		t.Errorf("課題 A-0007 の和が %d: %v", got, l.Issues)
	}
	if _, ok := l.Issues["A-0008"]; ok {
		t.Errorf("使っていない課題を書いた: %v", l.Issues)
	}
	if l.Unassigned == nil || *l.Unassigned != 3_000_000-200*cpuTick {
		t.Errorf("unassigned_usec が違う: %v", l.Unassigned)
	}
	p := topOf(l, 200)
	if p == nil || p.Cmd != "bash" || strings.Join(p.Args, " ") != "tests/verify-andon.sh" || p.Issue != "A-0007" || p.Usec != 100*cpuTick || p.PPID != 100 {
		t.Errorf("検査のプロセスの行が違う: %+v", p)
	}
	if p.Start != "2025-12-01T00:00:00Z" {
		t.Errorf("起動の時刻が違う: %q", p.Start)
	}
	if q := topOf(l, 400); q == nil || q.Issue != "A-0007" || strings.Join(q.Args, " ") != "test ./..." {
		t.Errorf("親の作業フォルダから課題を引かない: %+v", q)
	}
	if l.Top[0].PID != 200 {
		t.Errorf("上位が使った順でない: %+v", l.Top)
	}
}

// 消えた子の時間は親の cutime に移る。子の前の記録の分を親で引き、2 度数えない。親も消えていれば、生きている祖先で引く。
// 親のいない孤児は pid 1 が刈り取るので、pid 1 で引く。
func TestRecordCPUReapedChildrenNotTwice(t *testing.T) {
	f := newFakeProc(t)
	dir := t.TempDir()
	f.cg(0, 0, 0)
	f.set(1, 0, 1, 0, 0, "/", "init")
	f.set(10, 1, 2, 0, 0, "/", "bash", "a.sh")
	f.set(11, 10, 3, 0, 0, "/", "bash", "b.sh")
	f.set(12, 11, 4, 40, 0, "/", "go", "build")  // 11 が待ち、11 が消えて 10 が待つ
	f.set(20, 1, 5, 0, 0, "/", "bash", "c.sh")   // 消える。子の 21 は孤児になる
	f.set(21, 20, 6, 30, 0, "/", "node", "x.js") // 孤児として pid 1 に刈り取られる
	if _, err := RecordCPU(dir, t0); err != nil {
		t.Fatal(err)
	}
	f.cg(1_000_000, 0, 0)
	f.gone(11)
	f.gone(12)
	f.gone(20)
	f.gone(21)
	// 12 は 40→50 で消え、11 は自分 5 と 12 の 50 で消え、10 は 11 の 55 を cutime に持つ
	f.set(10, 1, 2, 0, 55, "/", "bash", "a.sh")
	// 20 は自分 3 で消え pid 1 が刈り取る。21 は 30→35 で消え pid 1 が刈り取る
	f.set(1, 0, 1, 0, 3+35, "/", "init")
	if _, err := RecordCPU(dir, t0.Add(5*time.Minute)); err != nil {
		t.Fatal(err)
	}
	l := cpuLines(t, dir)[1]
	// 10 が間に使ったのは 11 の 5 と 12 の 10（12 の 40 は前の記録で数えた）
	if p := topOf(l, 10); p == nil || p.Usec != 15*cpuTick {
		t.Errorf("消えた子と孫の前の分を引かない: %+v", p)
	}
	// pid 1 が間に使ったのは 20 の 3 と 21 の 5（21 の 30 は前の記録で数えた）
	if p := topOf(l, 1); p == nil || p.Usec != 8*cpuTick {
		t.Errorf("孤児の前の分を pid 1 で引かない: %+v", p)
	}
}

// 端末を閉じると、端末（60）が先に消え、子のシェル（61）と孫（62）は孤児になって pid 1 が刈り取る。前の記録の親をたどると
// 生きた祖先は 50 だが、50 の cutime に移るのは 60 の分だけ。50 で引き切れない引き残りを pid 1 で引き、pid 1 に一生分を残さない。
func TestRecordCPUOrphanedByDeadAncestorNotTwice(t *testing.T) {
	f := newFakeProc(t)
	dir := t.TempDir()
	f.cg(0, 0, 0)
	f.set(1, 0, 1, 0, 0, "/", "/sbin/docker-init")
	f.set(50, 1, 2, 100, 0, "/", "herdr-core", "serve")
	f.set(60, 50, 3, 10, 0, "/", "herdr-core", "hold")
	f.set(61, 60, 4, 5, 0, "/", "bash")
	f.set(62, 61, 5, 1000, 0, "/", "claude")
	if _, err := RecordCPU(dir, t0); err != nil {
		t.Fatal(err)
	}
	// 50 は自分で 3 使い、60 の 12（10→12）を刈り取る。pid 1 は 61 の 6（5→6）と 62 の 1020（1000→1020）を刈り取る
	f.gone(60)
	f.gone(61)
	f.gone(62)
	f.set(50, 1, 2, 103, 12, "/", "herdr-core", "serve")
	f.set(1, 0, 1, 0, 6+1020, "/", "/sbin/docker-init")
	// 間に使ったのは 50 の 3・60 の 2・61 の 1・62 の 20 の 26 tick
	f.cg(26*cpuTick, 0, 0)
	if _, err := RecordCPU(dir, t0.Add(5*time.Minute)); err != nil {
		t.Fatal(err)
	}
	l := cpuLines(t, dir)[1]
	// 50 の増え 15 から 60・61・62 の前の分 1015 を引くと −1000。50 は 0 と数え、−1000 を pid 1 の増え 1026 で引く
	if p := topOf(l, 1); p == nil || p.Usec != 26*cpuTick {
		t.Errorf("孤児の前の分を pid 1 で引かず、2 度数えた: %+v", p)
	}
	if p := topOf(l, 50); p != nil {
		t.Errorf("引き切れない祖先を数えた: %+v", p)
	}
	if l.Unassigned == nil || *l.Unassigned != 0 {
		t.Errorf("unassigned_usec が 0 でない（負なら 2 度数え）: %v", l.Unassigned)
	}
}

// 生きた親（50）が SIGCHLD を無視すると、消えた子（60）はカーネルが刈り取り、時間は誰の cutime にも移らない。
// 直の子の引き残りは孤児の分でないので、pid 1 へ回さない（pid 1 がほかの孤児で使った分を消さない）。
func TestRecordCPUAutoReapedChildNotFromInit(t *testing.T) {
	f := newFakeProc(t)
	dir := t.TempDir()
	f.cg(0, 0, 0)
	f.set(1, 0, 1, 0, 0, "/", "/sbin/docker-init")
	f.set(40, 1, 2, 0, 0, "/", "herdr-core", "serve")
	f.set(50, 40, 3, 0, 0, "/", "bash")
	f.set(60, 50, 4, 1000, 0, "/", "go", "test")
	f.set(70, 1, 5, 40, 0, "/", "node")
	if _, err := RecordCPU(dir, t0); err != nil {
		t.Fatal(err)
	}
	f.gone(60)
	f.gone(70)
	f.set(50, 40, 3, 3, 0, "/", "bash")             // 自分で 3。60 の 1020 は移らない
	f.set(1, 0, 1, 0, 50, "/", "/sbin/docker-init") // 孤児の 70（40→50）を刈り取った
	f.cg((3+50)*cpuTick, 0, 0)
	if _, err := RecordCPU(dir, t0.Add(5*time.Minute)); err != nil {
		t.Fatal(err)
	}
	l := cpuLines(t, dir)[1]
	if p := topOf(l, 1); p == nil || p.Usec != 10*cpuTick {
		t.Errorf("直の子の引き残りを pid 1 で引いた: %+v", p)
	}
	if p := topOf(l, 40); p != nil {
		t.Errorf("引き残りを祖先の親へ回した: %+v", p)
	}
}

// 直の子（60。カーネルが刈り取る）と、消えた親を通る孤児（61→62）が同じ祖先の下で消えた。pid 1 で引くのは孤児の分（62 の 100）までで、
// 直の子の 1000 は回さない。
func TestRecordCPUResidualOnlyOrphanPartToInit(t *testing.T) {
	f := newFakeProc(t)
	dir := t.TempDir()
	f.cg(0, 0, 0)
	f.set(1, 0, 1, 0, 0, "/", "/sbin/docker-init")
	f.set(50, 1, 3, 0, 0, "/", "bash")
	f.set(60, 50, 4, 1000, 0, "/", "go", "test")
	f.set(61, 50, 5, 0, 0, "/", "bash")
	f.set(62, 61, 6, 100, 0, "/", "node")
	f.set(70, 1, 7, 40, 0, "/", "node")
	if _, err := RecordCPU(dir, t0); err != nil {
		t.Fatal(err)
	}
	for _, pid := range []int{60, 61, 62, 70} {
		f.gone(pid)
	}
	// 50 は自分で 3。60 はカーネルが刈り取り、61 は 50 が刈り取る（0）。62 は孤児で pid 1 が 105、70 は 50
	f.set(50, 1, 3, 3, 0, "/", "bash")
	f.set(1, 0, 1, 0, 105+50, "/", "/sbin/docker-init")
	f.cg((3+5+10)*cpuTick, 0, 0)
	if _, err := RecordCPU(dir, t0.Add(5*time.Minute)); err != nil {
		t.Fatal(err)
	}
	l := cpuLines(t, dir)[1]
	if p := topOf(l, 1); p == nil || p.Usec != 15*cpuTick {
		t.Errorf("pid 1 で孤児の分だけを引かない: %+v", p)
	}
}

// 親（50）が zombie で残り、子（51）は孤児になって pid 1 が刈り取った。zombie の親は刈り取らないので、51 の前の分は pid 1 で引く。
func TestRecordCPUZombieParentOrphanAtInit(t *testing.T) {
	f := newFakeProc(t)
	dir := t.TempDir()
	f.cg(0, 0, 0)
	f.set(1, 0, 1, 0, 0, "/", "/sbin/docker-init")
	f.set(40, 1, 2, 0, 0, "/", "herdr-core", "serve")
	f.set(50, 40, 3, 0, 0, "/", "herdr-core", "hold")
	f.set(51, 50, 4, 300, 0, "/", "claude")
	if _, err := RecordCPU(dir, t0); err != nil {
		t.Fatal(err)
	}
	f.zombie(50)
	f.gone(51)
	f.set(1, 0, 1, 0, 310, "/", "/sbin/docker-init")
	f.cg(10*cpuTick, 0, 0)
	if _, err := RecordCPU(dir, t0.Add(5*time.Minute)); err != nil {
		t.Fatal(err)
	}
	l := cpuLines(t, dir)[1]
	if p := topOf(l, 1); p == nil || p.Usec != 10*cpuTick {
		t.Errorf("zombie の親の子の前の分を pid 1 で引かない: %+v", p)
	}
	if l.Unassigned == nil || *l.Unassigned != 0 {
		t.Errorf("unassigned_usec が 0 でない: %v", l.Unassigned)
	}
}

// zombie の親（50）の下で、子（51）と孫（52）が消え、どちらも pid 1 が刈り取った。2 つの前の分を pid 1 で引く。
func TestRecordCPUZombieParentGrandchildAtInit(t *testing.T) {
	f := newFakeProc(t)
	dir := t.TempDir()
	f.cg(0, 0, 0)
	f.set(1, 0, 1, 0, 0, "/", "/sbin/docker-init")
	f.set(40, 1, 2, 0, 0, "/", "herdr-core", "serve")
	f.set(50, 40, 3, 0, 0, "/", "herdr-core", "hold")
	f.set(51, 50, 4, 100, 0, "/", "bash")
	f.set(52, 51, 5, 200, 0, "/", "claude")
	if _, err := RecordCPU(dir, t0); err != nil {
		t.Fatal(err)
	}
	f.zombie(50)
	f.gone(51)
	f.gone(52)
	f.set(1, 0, 1, 0, 105+205, "/", "/sbin/docker-init")
	f.cg(10*cpuTick, 0, 0)
	if _, err := RecordCPU(dir, t0.Add(5*time.Minute)); err != nil {
		t.Fatal(err)
	}
	l := cpuLines(t, dir)[1]
	if p := topOf(l, 1); p == nil || p.Usec != 10*cpuTick {
		t.Errorf("zombie の親の下の子と孫の前の分を pid 1 で引かない: %+v", p)
	}
}

// zombie の親（50）が間に自分で 100 使ってから終わり、子（51）は pid 1 が刈り取った。51 の前の分を 50 の分から引かない。
func TestRecordCPUZombieParentKeepsOwn(t *testing.T) {
	f := newFakeProc(t)
	dir := t.TempDir()
	f.cg(0, 0, 0)
	f.set(1, 0, 1, 0, 0, "/", "/sbin/docker-init")
	f.set(40, 1, 2, 0, 0, "/", "herdr-core", "serve")
	f.set(50, 40, 3, 0, 0, "/", "bash")
	f.set(51, 50, 4, 300, 0, "/", "go", "test")
	if _, err := RecordCPU(dir, t0); err != nil {
		t.Fatal(err)
	}
	f.set(50, 40, 3, 100, 0, "/", "bash")
	f.zombie(50)
	f.gone(51)
	f.set(1, 0, 1, 0, 310, "/", "/sbin/docker-init")
	f.cg(110*cpuTick, 0, 0)
	if _, err := RecordCPU(dir, t0.Add(5*time.Minute)); err != nil {
		t.Fatal(err)
	}
	l := cpuLines(t, dir)[1]
	if p := topOf(l, 50); p == nil || p.Usec != 100*cpuTick {
		t.Errorf("zombie の親の自分の分から子の前の分を引いた: %+v", p)
	}
	if p := topOf(l, 1); p == nil || p.Usec != 10*cpuTick {
		t.Errorf("zombie の親の子の前の分を pid 1 で引かない: %+v", p)
	}
}

// 生きた祖先が 2 つ（50 と、親の 40 が生きている 80）あり、どちらの下でも端末が閉じた。引き残りの和を pid 1 で引く。
// 祖先の親（40）へは回さない。pid 1 で引き切れなければ 0 と数え、行に出さない。
func TestRecordCPUOrphanResidualsSumAtInit(t *testing.T) {
	f := newFakeProc(t)
	dir := t.TempDir()
	f.cg(0, 0, 0)
	f.set(1, 0, 1, 0, 0, "/", "/sbin/docker-init")
	f.set(40, 1, 2, 0, 0, "/", "herdr-core", "serve")
	f.set(50, 40, 3, 0, 0, "/", "herdr-core", "hold")
	f.set(51, 50, 4, 0, 0, "/", "bash")
	f.set(52, 51, 5, 300, 0, "/", "claude")
	f.set(80, 40, 6, 0, 0, "/", "herdr-core", "hold")
	f.set(81, 80, 7, 0, 0, "/", "bash")
	f.set(82, 81, 8, 200, 0, "/", "codex")
	if _, err := RecordCPU(dir, t0); err != nil {
		t.Fatal(err)
	}
	for _, pid := range []int{51, 52, 81, 82} {
		f.gone(pid)
	}
	// 51・52 と 81・82 は孤児になり pid 1 が刈り取る（52 は 300→310、82 は 200→205）
	f.set(1, 0, 1, 0, 310+205, "/", "/sbin/docker-init")
	f.cg(15*cpuTick, 0, 0)
	if _, err := RecordCPU(dir, t0.Add(5*time.Minute)); err != nil {
		t.Fatal(err)
	}
	l := cpuLines(t, dir)[1]
	if p := topOf(l, 1); p == nil || p.Usec != 15*cpuTick {
		t.Errorf("2 つの祖先の引き残りの和を pid 1 で引かない: %+v", p)
	}
	if p := topOf(l, 40); p != nil {
		t.Errorf("引き残りを祖先の親へ回した: %+v", p)
	}
	if l.Unassigned == nil || *l.Unassigned != 0 {
		t.Errorf("unassigned_usec が 0 でない: %v", l.Unassigned)
	}
}

// 孤児の引き残りが pid 1 の増えより大きい（pid 1 が刈り取る前に記録した）ときは、pid 1 を 0 と数え、行に出さない。
func TestRecordCPUOrphanResidualOverInit(t *testing.T) {
	f := newFakeProc(t)
	dir := t.TempDir()
	f.cg(0, 0, 0)
	f.set(1, 0, 1, 0, 0, "/", "/sbin/docker-init")
	f.set(40, 1, 2, 0, 0, "/", "herdr-core", "serve")
	f.set(50, 40, 3, 0, 0, "/", "herdr-core", "hold")
	f.set(51, 50, 4, 100, 0, "/", "bash")
	if _, err := RecordCPU(dir, t0); err != nil {
		t.Fatal(err)
	}
	f.gone(50)
	f.gone(51)
	f.set(40, 1, 2, 2, 0, "/", "herdr-core", "serve")
	f.cg(2*cpuTick, 0, 0)
	if _, err := RecordCPU(dir, t0.Add(5*time.Minute)); err != nil {
		t.Fatal(err)
	}
	l := cpuLines(t, dir)[1]
	if p := topOf(l, 1); p != nil {
		t.Errorf("引き切れない pid 1 を行に出した: %+v", p)
	}
	// 40 の増え 2 は、刈り取った 51 の分か自分の分か分からないので、引き切れない祖先として 0 と数える
	if p := topOf(l, 40); p != nil {
		t.Errorf("引き切れない祖先を数えた: %+v", p)
	}
}

// pid 1 が読めない（procs に無い）ときは、引き残りを回す先が無いので、祖先を 0 と数えるだけで止まらない。
func TestRecordCPUResidualWithoutInit(t *testing.T) {
	f := newFakeProc(t)
	dir := t.TempDir()
	f.cg(0, 0, 0)
	f.set(50, 0, 2, 0, 0, "/", "bash")
	f.set(60, 50, 3, 10, 0, "/", "bash")
	f.set(61, 60, 4, 100, 0, "/", "go")
	if ok, _ := RecordCPU(dir, t0); !ok { // pid 1 が読めないことはエラーで知らせるが、行と前の記録は書く
		t.Fatal("初めの記録を書かない")
	}
	f.gone(60)
	f.gone(61)
	f.set(50, 0, 2, 1, 11, "/", "bash")
	// pid 1 が読めない回の行は baseline になる（TestRecordCPUBaselineWithoutInit）ので、分け方は attribute を直に呼んで見る
	last, err := readCPULast(dir)
	if err != nil || last == nil {
		t.Fatalf("前の記録が読めない: %v", err)
	}
	procs, err := readProcs()
	if err != nil {
		t.Fatal(err)
	}
	for i, u := range attribute(last.Procs, procs, false) {
		if u > 0 {
			t.Errorf("引き切れない祖先を数えた: pid %d に %d", procs[i].pid, u)
		}
	}
}

// pid 1 の stat が読めない回は、コンテナが起き直したかを見分けられないので、前の記録も pid 1 を読めなかった回でも
// 差を出さず baseline にする。pid 1 が読めるようになった回も、前の記録と比べられないので baseline で、その次から差を出す。
func TestRecordCPUBaselineWithoutInit(t *testing.T) {
	f := newFakeProc(t)
	dir := t.TempDir()
	f.cg(1_000_000, 0, 0)
	f.set(100, 0, 50, 10, 0, "/", "bash")
	// 読めない回は行を書き、読めないことをエラーで知らせる（巡のログに 1 行。続けて読めなくても黙って baseline を重ねない）
	if ok, err := RecordCPU(dir, t0); !ok || err == nil || !strings.Contains(err.Error(), "pid 1") {
		t.Fatalf("pid 1 が読めない初めの回を書かないか、知らせない: %v %v", ok, err)
	}
	f.cg(2_000_000, 0, 0)
	f.set(100, 0, 50, 20, 0, "/", "bash")
	if ok, err := RecordCPU(dir, t0.Add(5*time.Minute)); !ok || err == nil || !strings.Contains(err.Error(), "pid 1") {
		t.Fatalf("pid 1 が続けて読めない回を書かないか、知らせない: %v %v", ok, err)
	}
	f.set(1, 0, 1, 0, 0, "/", "init")
	f.cg(3_000_000, 0, 0)
	if ok, err := RecordCPU(dir, t0.Add(10*time.Minute)); !ok || err != nil {
		t.Fatalf("pid 1 が読めるようになった回を書かない: %v %v", ok, err)
	}
	f.cg(4_000_000, 0, 0)
	if ok, err := RecordCPU(dir, t0.Add(15*time.Minute)); !ok || err != nil {
		t.Fatal(ok, err)
	}
	ls := cpuLines(t, dir)
	if len(ls) != 4 {
		t.Fatalf("行が %d（4 のはず）", len(ls))
	}
	for i, l := range ls[:3] {
		if !l.Baseline || l.Delta != nil || l.Top != nil {
			t.Errorf("%d 行目（pid 1 が読めない回か、その直後）が baseline でない: %+v", i, l)
		}
	}
	if ls[3].Baseline || ls[3].Delta["usage_usec"] != 1_000_000 {
		t.Errorf("pid 1 が続けて読めた回が差を出さない: %+v", ls[3])
	}
}

// 消えた子の pid が間に別のプロセスに使い直されても、使い直したプロセスで引かず、消えた方の親で引く。
func TestRecordCPUReusedPID(t *testing.T) {
	f := newFakeProc(t)
	dir := t.TempDir()
	f.cg(0, 0, 0)
	f.set(1, 0, 1, 0, 0, "/", "init")
	f.set(10, 1, 2, 0, 0, "/", "bash")
	f.set(11, 10, 3, 20, 0, "/", "go")
	if _, err := RecordCPU(dir, t0); err != nil {
		t.Fatal(err)
	}
	f.set(10, 1, 2, 0, 25, "/", "bash")
	f.set(11, 1, 99, 4, 0, "/", "sleep") // 同じ pid の別のプロセス（起動の時刻が違う）
	if _, err := RecordCPU(dir, t0.Add(5*time.Minute)); err != nil {
		t.Fatal(err)
	}
	l := cpuLines(t, dir)[1]
	if p := topOf(l, 10); p == nil || p.Usec != 5*cpuTick {
		t.Errorf("消えた子の前の分を親で引かない: %+v", p)
	}
	if p := topOf(l, 11); p == nil || p.Usec != 4*cpuTick || p.Cmd != "sleep" {
		t.Errorf("使い直した pid のプロセスを新しいものとして数えない: %+v", p)
	}
}

// 別の検査を渡した tests/run の 2 回は、cmds の 1 つの頭に足し合わさる（最初の検査の名前の頭を作らない）。
func TestRecordCPUFoldsTestsRun(t *testing.T) {
	f := newFakeProc(t)
	dir := t.TempDir()
	f.cg(1_000_000, 600_000, 10)
	f.set(1, 0, 1, 5, 0, "/", "/sbin/docker-init", "--", "bash")
	f.set(100, 1, 50, 0, 0, "/", "bash", "tests/lib/run-tests.sh", "tests/adr-index.sh", "tests/smoke.sh")
	f.set(200, 1, 60, 0, 0, "/", "bash", "tests/lib/run-tests.sh", "tests/andon-gate.sh")
	if ok, err := RecordCPU(dir, t0); !ok || err != nil {
		t.Fatalf("初めの記録を書かない: %v %v", ok, err)
	}
	f.cg(2_000_000, 1_200_000, 10)
	f.set(100, 1, 50, 40, 0, "/", "bash", "tests/lib/run-tests.sh", "tests/adr-index.sh", "tests/smoke.sh")
	f.set(200, 1, 60, 30, 0, "/", "bash", "tests/lib/run-tests.sh", "tests/andon-gate.sh")
	if ok, err := RecordCPU(dir, t0.Add(5*time.Minute)); !ok || err != nil {
		t.Fatalf("5 分たっても書かない: %v %v", ok, err)
	}
	l := cpuLines(t, dir)[1]
	if l.Cmds["bash tests/lib/run-tests.sh"] != 70*cpuTick || len(l.Cmds) != 1 {
		t.Errorf("tests/run の回を 1 つの頭にまとめない: %v", l.Cmds)
	}
}

// 引数は頭の形だけを書く。旗・値の組・長い語・パスの字でない語は書かず、パスの字でない語に当たればそこで止める。
func TestRecordCPUArgsHead(t *testing.T) {
	cases := []struct {
		argv []string
		cmd  string
		args string
	}{
		{[]string{"/usr/bin/bash", "tests/verify-andon.sh", "--only", "x"}, "bash", "tests/verify-andon.sh"},
		{[]string{"go", "test", "-count=1", "./internal/..."}, "go", "test"},
		{[]string{"gh", "auth", "login", "--with-token"}, "gh", "auth login"},
		{[]string{"sshpass", "-p", "hunter2", "ssh", "host"}, "sshpass", ""},
		// 真偽値の旗のあとに値を取る旗が続いても、値を書かない（旗が値を取るかは見分けられないので、旗で止める）
		{[]string{"tool", "--verbose", "--password", "secret123"}, "tool", ""},
		{[]string{"tool", "-v", "-p", "secret123"}, "tool", ""},
		{[]string{"tool", "run", "--verbose", "--password", "secret123"}, "tool", "run"},
		{[]string{"tool", "--", "secret123"}, "tool", ""},
		{[]string{"tool", "--level=2", "secret123"}, "tool", ""},
		{[]string{"tool", "A=1", "secret123"}, "tool", ""},
		{[]string{"redis-server", "--requirepass", "s3cret"}, "redis-server", ""},
		{[]string{"tool", "key", "wJalrXUtnFEMI/K7MDENG/" + "bPxRfiCYEXAMPLEKEY"}, "tool", "key"},
		{[]string{"python3", "/tmp/x/renamer.py"}, "python3", "/tmp/x/renamer.py"},
		{[]string{"bash", ".claude/skills/verify-andon/scripts/journeys/waiting.sh"}, "bash", ".claude/skills/verify-andon/scripts/journeys/waiting.sh"},
		{[]string{"curl", "-H", "Authorization: Bearer abc", "https://example.com"}, "curl", ""},
		{[]string{"echo", "gh" + "p_" + strings.Repeat("a1", 18)}, "echo", ""},
		{[]string{"env", "TOKEN=secret", "make"}, "env", ""},
		{[]string{"sh", "-c", "export A=1; run"}, "sh", ""},
		{[]string{"python3", "/tmp/" + strings.Repeat("a", 90) + ".py"}, "python3", ""},
		{[]string{"weird$name", "x"}, "weird_name", "x"},
		// tests/run の 1 回は、最初の検査の名前を付けず 1 つの頭にまとめる（tests/run は cd してから相対のパスで exec する）
		{[]string{"bash", "tests/lib/run-tests.sh", "tests/adr-index.sh", "tests/smoke.sh"}, "bash", "tests/lib/run-tests.sh"},
		{[]string{"bash", "tests/lib/run-tests.sh", "tests/andon-gate.sh"}, "bash", "tests/lib/run-tests.sh"},
		{[]string{"bash", "tests/lib/run-tests.sh"}, "bash", "tests/lib/run-tests.sh"},
		{[]string{"bash", "/work/x/tests/lib/run-tests.sh", "tests/adr-index.sh"}, "bash", "/work/x/tests/lib/run-tests.sh"},
		{[]string{"bash", "./tests/lib/run-tests.sh", "tests/adr-index.sh"}, "bash", "./tests/lib/run-tests.sh"},
		{[]string{"bash", "tests//lib/run-tests.sh", "tests/adr-index.sh"}, "bash", "tests//lib/run-tests.sh"},
		{[]string{"bash", "tests/lib/../lib/run-tests.sh", "tests/adr-index.sh"}, "bash", "tests/lib/../lib/run-tests.sh"},
		{[]string{"bash", "lib/run-tests.sh", "adr-index.sh"}, "bash", "lib/run-tests.sh"},
		{[]string{"sh", "tests/lib/run-tests.sh", "tests/adr-index.sh"}, "sh", "tests/lib/run-tests.sh"},
		{[]string{"bash", "tests/lib/run-tests.sh", "/tmp/x/a.sh"}, "bash", "tests/lib/run-tests.sh"},
		{[]string{"vim", "tests/lib/run-tests.sh", "notes.md"}, "vim", "tests/lib/run-tests.sh"},
		// 2 つまでの線と形の線は今までどおり先に効く（run-tests.sh まで届かなければ、検査の名前も書かない）
		{[]string{"timeout", "600", "bash", "tests/lib/run-tests.sh", "tests/adr-index.sh"}, "timeout", "600 bash"},
		{[]string{"bash", "/" + strings.Repeat("a", 80) + "/tests/lib/run-tests.sh", "tests/adr-index.sh"}, "bash", ""},
		// 名前が似ているだけのものは今までどおり
		{[]string{"bash", "tests/lib/run-tests.sh.bak", "tests/adr-index.sh"}, "bash", "tests/lib/run-tests.sh.bak tests/adr-index.sh"},
		{[]string{"bash", "other/run-tests.sh", "tests/adr-index.sh"}, "bash", "other/run-tests.sh tests/adr-index.sh"},
		{[]string{"bash", "tests/adr-index.sh", "x"}, "bash", "tests/adr-index.sh x"},
	}
	for _, c := range cases {
		f := newFakeProc(t)
		f.set(7, 1, 1, 0, 0, "", c.argv...)
		cmd, args := cmdOf(7, 1)
		if cmd != c.cmd || strings.Join(args, " ") != c.args {
			t.Errorf("%q: cmd=%q args=%q（%q %q のはず）", c.argv, cmd, args, c.cmd, c.args)
		}
	}
	// cmdline が空（カーネルのスレッドなど）なら comm
	f := newFakeProc(t)
	f.set(8, 1, 1, 0, 0, "")
	f.write(filepath.Join(f.proc, "8", "cmdline"), "")
	if cmd, args := cmdOf(8, 1); cmd != "x" || args != nil {
		t.Errorf("cmdline が空のとき comm を使わない: %q %q", cmd, args)
	}
}

// stat を読んだあと cmdline・cwd を読む前に pid が別のプロセスに使い直されたら、使い直したプロセスのコマンドと課題を書かない。
// 時間は stat を読んだプロセスの分として数え、課題は stat で読んだ親から引く。hold の直の子の記録（.last.json）も同じ。
func TestRecordCPUReusedPIDBetweenStatAndCmdline(t *testing.T) {
	f := newFakeProc(t)
	dir := t.TempDir()
	wt := "/workspace/.worktrees/andon/andon-A-0007"
	f.cg(0, 0, 0)
	f.set(1, 0, 1, 0, 0, "/", "init")
	f.set(10, 1, 2, 0, 0, "/", "/usr/bin/herdr-core", "hold")
	f.set(100, 1, 50, 0, 0, wt, "bash")
	f.set(200, 100, 60, 0, 0, wt, "go", "test")
	f.set(300, 10, 70, 0, 0, wt, "claude")
	if _, err := RecordCPU(dir, t0); err != nil {
		t.Fatal(err)
	}
	f.cg(100*cpuTick, 0, 0)
	f.set(200, 100, 60, 30, 0, wt, "go", "test")
	f.set(300, 10, 70, 40, 0, wt, "claude")
	other := "/workspace/.worktrees/andon/andon-B-0099"
	old := cpuAfterProcs
	t.Cleanup(func() { cpuAfterProcs = old })
	cpuAfterProcs = func() {
		// stat を読んだあとで、200 と 300 が終わり、同じ pid を別の課題のプロセスが使い直す（起動の時刻が違う）
		f.set(200, 1, 900, 0, 0, other, "secret-tool", "other")
		f.set(300, 1, 901, 0, 0, other, "secret-tool", "other")
	}
	if _, err := RecordCPU(dir, t0.Add(5*time.Minute)); err != nil {
		t.Fatal(err)
	}
	l := cpuLines(t, dir)[1]
	for _, pid := range []int{200, 300} {
		p := topOf(l, pid)
		if p == nil {
			t.Fatalf("stat を読んだプロセス %d の分を数えない: %+v", pid, l.Top)
		}
		if p.Cmd != "" || p.Args != nil || p.Issue == "B-0099" {
			t.Errorf("使い直したプロセスのコマンドか課題を書いた: %+v", p)
		}
	}
	if p := topOf(l, 200); p.Issue != "A-0007" {
		t.Errorf("stat で読んだ親から課題を引かない: %+v", p)
	}
	if _, ok := l.Issues["B-0099"]; ok {
		t.Errorf("使い直したプロセスの課題に数えた: %v", l.Issues)
	}
	for head := range l.Cmds {
		if strings.Contains(head, "secret-tool") {
			t.Errorf("使い直したプロセスのコマンドを書いた: %v", l.Cmds)
		}
	}
	last, err := readCPULast(dir)
	if err != nil {
		t.Fatal(err)
	}
	if s, ok := last.Procs["300:70"]; !ok || !s.Term || s.Cmd != "" || s.Issue == "B-0099" {
		t.Errorf("hold の直の子の記録に使い直したプロセスのコマンドか課題を書いた: %+v", s)
	}
}

// cmdline・cwd を読んだあと照らす前に pid が使い直されても、照らしで落とす。
func TestRecordCPUReusedPIDAfterRead(t *testing.T) {
	f := newFakeProc(t)
	dir := t.TempDir()
	other := "/workspace/.worktrees/andon/andon-B-0099"
	f.cg(0, 0, 0)
	f.set(1, 0, 1, 0, 0, "/", "init")
	f.set(10, 1, 2, 0, 0, "/", "/usr/bin/herdr-core", "hold")
	f.set(200, 1, 60, 0, 0, "/", "go", "test")
	f.set(300, 10, 70, 0, 0, "/", "claude")
	if _, err := RecordCPU(dir, t0); err != nil {
		t.Fatal(err)
	}
	f.cg(100*cpuTick, 0, 0)
	// 読んだ中身は使い直したあとのプロセスのもの（別の課題とコマンド）で、照らす前に起動の時刻が替わる
	f.set(200, 1, 60, 30, 0, other, "secret-tool", "other")
	f.set(300, 10, 70, 40, 0, other, "secret-tool", "other")
	old := cpuAfterRead
	t.Cleanup(func() { cpuAfterRead = old })
	swapped := map[int]bool{}
	cpuAfterRead = func(pid int) {
		if (pid == 200 || pid == 300) && !swapped[pid] {
			swapped[pid] = true
			f.set(pid, 1, int64(900+pid), 0, 0, other, "secret-tool", "other")
		}
	}
	if _, err := RecordCPU(dir, t0.Add(5*time.Minute)); err != nil {
		t.Fatal(err)
	}
	if !swapped[200] || !swapped[300] {
		t.Fatalf("読んだあとの継ぎ目を通らない: %v", swapped)
	}
	l := cpuLines(t, dir)[1]
	for _, pid := range []int{200, 300} {
		if p := topOf(l, pid); p == nil || p.Cmd != "" || p.Issue != "" {
			t.Errorf("照らす前に使い直されたのに読んだコマンドか課題を書いた: %+v", p)
		}
	}
	if _, ok := l.Issues["B-0099"]; ok {
		t.Errorf("照らす前に使い直されたのに課題に数えた: %v", l.Issues)
	}
}

// cmdline が空で comm に落ちる道（zombie など）でも、stat のあとで使い直したプロセスの comm を書かない。
func TestRecordCPUReusedPIDCommPath(t *testing.T) {
	f := newFakeProc(t)
	dir := t.TempDir()
	f.cg(0, 0, 0)
	f.set(1, 0, 1, 0, 0, "/", "init")
	f.set(200, 1, 60, 0, 0, "/", "go", "test")
	if _, err := RecordCPU(dir, t0); err != nil {
		t.Fatal(err)
	}
	f.cg(100*cpuTick, 0, 0)
	f.set(200, 1, 60, 30, 0, "/", "go", "test")
	old := cpuAfterProcs
	t.Cleanup(func() { cpuAfterProcs = old })
	cpuAfterProcs = func() {
		f.set(200, 1, 900, 0, 0, "/", "x")
		f.write(filepath.Join(f.proc, "200", "cmdline"), "")
		f.write(filepath.Join(f.proc, "200", "comm"), "secret-tool\n")
	}
	if _, err := RecordCPU(dir, t0.Add(5*time.Minute)); err != nil {
		t.Fatal(err)
	}
	l := cpuLines(t, dir)[1]
	if p := topOf(l, 200); p == nil || p.Cmd != "" {
		t.Errorf("使い直したプロセスの comm を書いた: %+v", p)
	}
}

// stat を読んだあと cmdline を読む前に、herdr-core の pid が herdr-core hold でないプロセスに使い直されたら、hold と見なさない。
// 逆に、herdr-core hold でない herdr-core の pid を hold が使い直しても、stat で読んだプロセスは hold ではない。
func TestHoldsOfReusedPID(t *testing.T) {
	f := newFakeProc(t)
	f.set(10, 1, 2, 0, 0, "/", "/usr/bin/herdr-core", "serve")
	f.set(11, 1, 3, 0, 0, "/", "/usr/bin/herdr-core", "hold")
	procs, err := readProcs()
	if err != nil {
		t.Fatal(err)
	}
	f.set(10, 1, 80, 0, 0, "/", "/usr/bin/herdr-core", "hold")
	f.set(11, 1, 81, 0, 0, "/", "/usr/bin/herdr-core", "hold")
	if got := holdsOf(procs); len(got) != 0 {
		t.Errorf("使い直したプロセスの cmdline で hold と見なした: %v", got)
	}
}

// cgroup の累計が戻った（コンテナが起き直した）・前の記録が壊れている、なら差を出さず baseline。壊れた記録はエラーで知らせる。
func TestRecordCPUBaselineWhenReset(t *testing.T) {
	f := newFakeProc(t)
	dir := t.TempDir()
	f.set(1, 0, 1, 0, 0, "/", "init")
	f.cg(5_000_000, 0, 0)
	if _, err := RecordCPU(dir, t0); err != nil {
		t.Fatal(err)
	}
	f.cg(1_000, 0, 0)
	if ok, err := RecordCPU(dir, t0.Add(5*time.Minute)); !ok || err != nil {
		t.Fatalf("累計が戻った回を書かない: %v %v", ok, err)
	}
	// 累計が前より大きくても、pid 1 が替われば（起動の時刻が違う）コンテナが起き直した
	f.set(1, 0, 2, 0, 0, "/", "init")
	f.cg(9_000_000, 0, 0)
	if ok, err := RecordCPU(dir, t0.Add(10*time.Minute)); !ok || err != nil {
		t.Fatalf("pid 1 が替わった回を書かない: %v %v", ok, err)
	}
	f.write(filepath.Join(dir, ".last.json"), "{")
	ok, err := RecordCPU(dir, t0.Add(15*time.Minute))
	if !ok || err == nil || !strings.Contains(err.Error(), "前の記録が読めない") {
		t.Fatalf("壊れた前の記録で、baseline を書いて知らせない: %v %v", ok, err)
	}
	ls := cpuLines(t, dir)
	if len(ls) != 4 || !ls[1].Baseline || !ls[2].Baseline || !ls[3].Baseline || ls[2].Delta != nil {
		t.Fatalf("累計が戻った回・pid 1 が替わった回・壊れた記録の回が baseline でない: %+v", ls)
	}
	if ok, err := RecordCPU(dir, t0.Add(20*time.Minute)); !ok || err != nil {
		t.Fatalf("壊れた記録を書き直したあとも差を出せない: %v %v", ok, err)
	}
	if ls := cpuLines(t, dir); ls[4].Baseline {
		t.Errorf("書き直したあとの回が baseline: %+v", ls[4])
	}
}

// 日ごとのファイルは 14 日より前を消す。日の名前でないファイルと前の記録は消さない。
func TestRecordCPUPrunesOldDays(t *testing.T) {
	f := newFakeProc(t)
	dir := t.TempDir()
	f.set(1, 0, 1, 0, 0, "/", "init")
	f.cg(0, 0, 0)
	for _, n := range []string{"2026-11-23.jsonl", "2026-11-24.jsonl", "notes.jsonl", "2026-11-01.txt"} {
		f.write(filepath.Join(dir, n), "{}\n")
	}
	if _, err := RecordCPU(dir, t0); err != nil {
		t.Fatal(err)
	}
	for n, want := range map[string]bool{"2026-11-23.jsonl": false, "2026-11-24.jsonl": true, "notes.jsonl": true, "2026-11-01.txt": true, "2026-12-08.jsonl": true, ".last.json": true} {
		_, err := os.Stat(filepath.Join(dir, n))
		if (err == nil) != want {
			t.Errorf("%s: 残っている=%v（%v のはず）", n, err == nil, want)
		}
	}
}

// 記録できなくても 1 巡は最後（控えの保存）まで進み、同じ理由はログに 1 行だけ。記録できたら、次の失敗はまたログに出す。
func TestPassCPUFailureKeepsGoing(t *testing.T) {
	c, logb, state := otelCell(t)
	c.OtelPrune = func(string, time.Time, func() otel.Limits) (bool, int, error) { return false, 0, nil }
	f := newFakeProc(t)
	f.set(1, 0, 1, 0, 0, "/", "init")
	at := t0
	c.Now = func() time.Time { return at }
	c.Pass("") // cpu.stat が無い
	at = at.Add(5 * time.Minute)
	c.Pass("")
	if _, first, err := LoadState("sample-site"); err != nil || first {
		t.Fatalf("記録の失敗のあと控えを保存しない（巡が最後まで進まない）: first=%v err=%v", first, err)
	}
	if n := strings.Count(logb.String(), "セルの CPU の使い方を記録できない"); n != 1 {
		t.Errorf("同じ失敗のログが %d 行（1 行のはず）:\n%s", n, logb.String())
	}
	f.cg(0, 0, 0)
	at = at.Add(5 * time.Minute)
	c.Pass("")
	dir := filepath.Join(state, "andon", "cpu")
	if ls := cpuLines(t, dir); len(ls) != 1 || !ls[0].Baseline {
		t.Fatalf("巡の終わりに記録しない（置き場 %s）: %+v", dir, ls)
	}
	if err := os.Remove(filepath.Join(f.cgroup, "cpu.stat")); err != nil {
		t.Fatal(err)
	}
	at = at.Add(5 * time.Minute)
	c.Pass("")
	if n := strings.Count(logb.String(), "セルの CPU の使い方を記録できない"); n != 2 {
		t.Errorf("記録できたあとの失敗をログに出さない: %d 行:\n%s", n, logb.String())
	}
}

// コマンドの頭は多い順に 30 個まで残し、ほかは "-" に足す（和は変わらない）。
func TestTopCmdsFoldsRest(t *testing.T) {
	cmds := map[string]int64{"-": 5}
	var all int64 = 5
	for i := 0; i < 40; i++ {
		cmds[fmt.Sprintf("bash tests/t%02d.sh", i)] = int64(100 + i)
		all += int64(100 + i)
	}
	got := topCmds(cmds)
	var sum int64
	for _, v := range got {
		sum += v
	}
	if len(got) != cpuCmds+1 || sum != all || got["bash tests/t39.sh"] != 139 || got["bash tests/t09.sh"] != 0 || got["-"] != 5+100+101+102+103+104+105+106+107+108+109 {
		t.Errorf("束ね方が違う（%d 個・和 %d）: %v", len(got), sum, got)
	}
}

// レビュアーの見る worktree とレビュアーの課題の置き場は、回が 2 桁でも、その下のフォルダでも、課題と回になる。課題の名前に似た別の名前は当てない。
func TestIssueOfCwd(t *testing.T) {
	for cwd, want := range map[string]string{
		"/workspace/.worktrees/andon/andon-A-0007":                   "A-0007",
		"/workspace/.worktrees/andon/andon-A-0007/internal/x":        "A-0007",
		"/workspace/.worktrees/andon/andon-A-0007-r12":               "A-0007-r12",
		"/workspace/.worktrees/andon/andon-A-0007-r3/tests":          "A-0007-r3",
		"/workspace/.worktrees/andon/andon-A-0007-old":               "",
		"/workspace/projects/andon/kanban/issues/A-0009":             "A-0009",
		"/workspace/projects/andon/kanban/issues/A-0009/library":     "A-0009",
		"/workspace/projects/andon/kanban/issues/A-0009-r1":          "A-0009-r1",
		"/workspace/projects/andon/kanban/issues/A-0009-r12/library": "A-0009-r12",
		"/workspace/projects/andon/kanban/issues/A-0009-r":           "",
		"/workspace/projects/andon/kanban/issues/A-0009-rx":          "",
		"/workspace/projects/andon/kanban/issues/A-0009-old":         "",
		"/workspace/projects/andon/kanban/issues/A-0009-r1-r1":       "",
		"/workspace/projects/andon/kanban/issues/A-0009-r1-r2":       "",
		"/workspace/projects/andon/kanban/issues/A-0009-x1":          "",
		"/workspace/projects/andon/kanban/issues/x-A-0009":           "",
		"/workspace/projects/andon":                                  "",
		// 接頭字は英大文字で始まる英大文字・数字（andon project create の prefixRe）
		"/workspace/.worktrees/andon/andon-A2-0001":              "A2-0001",
		"/workspace/.worktrees/andon/andon-A2-0001-r3/tests":     "A2-0001-r3",
		"/workspace/.worktrees/x/x-AB12C-7":                      "AB12C-7",
		"/workspace/projects/x/kanban/issues/A2-0001":            "A2-0001",
		"/workspace/projects/x/kanban/issues/A2-0001-r1/library": "A2-0001-r1",
		"/workspace/projects/x/kanban/issues/2A-0001":            "",
		"/workspace/.worktrees/x/x-2A-0001":                      "",
		"/workspace/projects/x/kanban/issues/A2-":                "",
	} {
		if got := issueOfCwd(cwd); got != want {
			t.Errorf("%s: %q（%q のはず）", cwd, got, want)
		}
	}
}

// sys はプロセスの stime と cstime（カーネルの時間）を置く。set のあとに呼ぶ。
func (f *fakeProc) sys(pid int, stime, cstime int64) {
	f.t.Helper()
	path := filepath.Join(f.proc, fmt.Sprint(pid), "stat")
	b, err := os.ReadFile(path)
	if err != nil {
		f.t.Fatal(err)
	}
	i := strings.LastIndexByte(string(b), ')')
	fs := strings.Fields(string(b[i+1:]))
	fs[12], fs[14] = fmt.Sprint(stime), fmt.Sprint(cstime)
	f.write(path, string(b[:i+1])+" "+strings.Join(fs, " ")+"\n")
}

// forks は /proc/stat の processes（ホストの起動から生まれたプロセスの数）を置く。
func (f *fakeProc) forks(n int64) {
	f.write(filepath.Join(f.proc, "stat"), fmt.Sprintf("cpu  1 2 3\nbtime 1764547200\nprocesses %d\n", n))
}

// cmds_split は頭ごとのユーザーの時間とカーネルの時間の割れで、和は cmds と同じ。消えた子のカーネルの時間も、全体と同じく
// 親で前の分を引く。processes は /proc/stat の processes の前の行からの差。
func TestRecordCPUUserSystemSplit(t *testing.T) {
	f := newFakeProc(t)
	dir := t.TempDir()
	f.cg(0, 0, 0)
	f.forks(1000)
	f.set(1, 0, 1, 0, 0, "/", "init")
	f.set(10, 1, 2, 10, 0, "/", "bash", "a.sh")
	f.sys(10, 4, 0)
	f.set(11, 10, 3, 20, 0, "/", "go", "build") // 消えて 10 が待つ
	f.sys(11, 8, 0)
	if _, err := RecordCPU(dir, t0); err != nil {
		t.Fatal(err)
	}
	if l := cpuLines(t, dir)[0]; l.Processes != nil || l.CmdsSplit != nil {
		t.Errorf("baseline の行に差を書いた: %+v", l)
	}
	f.cg(1_000_000, 500_000, 0)
	f.forks(1600)
	f.gone(11)
	// 10 は自分で utime 10→15・stime 4→6。11 は utime 20→25・stime 8→18 で消え、10 の cutime 25・cstime 18 に移る
	f.set(10, 1, 2, 15, 25, "/", "bash", "a.sh")
	f.sys(10, 6, 18)
	if _, err := RecordCPU(dir, t0.Add(5*time.Minute)); err != nil {
		t.Fatal(err)
	}
	l := cpuLines(t, dir)[1]
	// 10 の分: 自分 5+2 と 11 の間の分 5+10。ユーザー 10、カーネル 12
	if l.Cmds["bash a.sh"] != 22*cpuTick {
		t.Errorf("頭の和が違う: %v", l.Cmds)
	}
	if got := l.CmdsSplit["bash a.sh"]; got.User != 10*cpuTick || got.System != 12*cpuTick {
		t.Errorf("割れが違う: %+v", got)
	}
	if l.Processes == nil || *l.Processes != 600 {
		t.Errorf("processes の差が違う: %v", l.Processes)
	}
}

// 割れは cmds と同じ頭に揃え、cpuCmds を超えて "-" に足した頭は割れも "-" に足す。
func TestRecordCPUSplitFoldsRest(t *testing.T) {
	f := newFakeProc(t)
	dir := t.TempDir()
	f.cg(0, 0, 0)
	f.set(1, 0, 1, 0, 0, "/", "init")
	n := cpuCmds + 5
	for i := 0; i < n; i++ {
		f.set(100+i, 1, int64(10+i), 0, 0, "/", fmt.Sprintf("c%02d", i))
	}
	if _, err := RecordCPU(dir, t0); err != nil {
		t.Fatal(err)
	}
	f.cg(10_000_000, 0, 0)
	for i := 0; i < n; i++ {
		f.set(100+i, 1, int64(10+i), int64(i+1), 0, "/", fmt.Sprintf("c%02d", i))
		f.sys(100+i, 1, 0)
	}
	if _, err := RecordCPU(dir, t0.Add(5*time.Minute)); err != nil {
		t.Fatal(err)
	}
	l := cpuLines(t, dir)[1]
	if len(l.CmdsSplit) != len(l.Cmds) {
		t.Fatalf("割れの頭の数 %d が cmds の %d と違う", len(l.CmdsSplit), len(l.Cmds))
	}
	for k, v := range l.Cmds {
		sp, ok := l.CmdsSplit[k]
		if !ok || sp.User+sp.System != v {
			t.Errorf("頭 %q の割れ %+v の和が cmds の %d と違う", k, sp, v)
		}
	}
	if l.CmdsSplit["-"].System != 5*cpuTick {
		t.Errorf("\"-\" に足した頭のカーネルの時間が違う: %+v", l.CmdsSplit["-"])
	}
}

// 前の形の .last.json（プロセスごとのカーネルの時間と processes を持たない）からは、割れと processes を書かない。
// 書くと一生分のカーネルの時間と生まれたプロセスの数を、間の分として書いてしまう。その次の行からは書く。
func TestRecordCPUOldLastNoSplit(t *testing.T) {
	f := newFakeProc(t)
	dir := t.TempDir()
	f.cg(1_000_000, 0, 0)
	f.forks(5000)
	f.set(1, 0, 1, 0, 0, "/", "init")
	f.set(10, 1, 2, 100, 0, "/", "bash", "a.sh")
	f.sys(10, 90, 0)
	old := `{"at":"2026-12-08T07:00:00Z","init":"1:1","usage_usec":0,"cgroup":{"usage_usec":0},"procs":{"1:1":{"ppid":0,"ticks":0},"10:2":{"ppid":1,"ticks":150}}}`
	if err := os.WriteFile(filepath.Join(dir, ".last.json"), []byte(old), 0o644); err != nil {
		t.Fatal(err)
	}
	f.set(10, 1, 2, 110, 0, "/", "bash", "a.sh")
	f.sys(10, 90, 0) // ticks 200 は前の 150 から +50
	if _, err := RecordCPU(dir, t0.Add(5*time.Minute)); err != nil {
		t.Fatal(err)
	}
	l := cpuLines(t, dir)[0]
	if l.Baseline || l.Cmds["bash a.sh"] != 50*cpuTick {
		t.Fatalf("前の形の記録から差を出さない: %+v", l)
	}
	if l.CmdsSplit != nil || l.Processes != nil {
		t.Errorf("前の形の記録から割れか processes を書いた: %+v %v", l.CmdsSplit, l.Processes)
	}
	f.forks(5100)
	f.set(10, 1, 2, 115, 0, "/", "bash", "a.sh")
	f.sys(10, 93, 0)
	f.cg(2_000_000, 0, 0)
	if _, err := RecordCPU(dir, t0.Add(10*time.Minute)); err != nil {
		t.Fatal(err)
	}
	l = cpuLines(t, dir)[1]
	if got := l.CmdsSplit["bash a.sh"]; got.User != 5*cpuTick || got.System != 3*cpuTick {
		t.Errorf("次の行の割れが違う: %+v", got)
	}
	if l.Processes == nil || *l.Processes != 100 {
		t.Errorf("次の行の processes が違う: %v", l.Processes)
	}
}

// processes が前より小さい（ホストが起き直した）か読めないときは、processes を書かない。
func TestRecordCPUForksBackwardOrMissing(t *testing.T) {
	f := newFakeProc(t)
	dir := t.TempDir()
	f.cg(0, 0, 0)
	f.forks(1000)
	f.set(1, 0, 1, 0, 0, "/", "init")
	if _, err := RecordCPU(dir, t0); err != nil {
		t.Fatal(err)
	}
	f.cg(1_000_000, 0, 0)
	f.forks(10)
	if _, err := RecordCPU(dir, t0.Add(5*time.Minute)); err != nil {
		t.Fatal(err)
	}
	f.cg(2_000_000, 0, 0)
	f.write(filepath.Join(f.proc, "stat"), "cpu  1 2 3\nbtime 1764547200\nprocesses x\n")
	if _, err := RecordCPU(dir, t0.Add(10*time.Minute)); err != nil {
		t.Fatal(err)
	}
	f.cg(3_000_000, 0, 0)
	f.forks(50)
	if _, err := RecordCPU(dir, t0.Add(15*time.Minute)); err != nil {
		t.Fatal(err)
	}
	ls := cpuLines(t, dir)
	if ls[1].Processes != nil || ls[2].Processes != nil || ls[3].Processes != nil {
		t.Errorf("戻った・読めない processes から差を書いた: %v %v %v", ls[1].Processes, ls[2].Processes, ls[3].Processes)
	}
}

// setm は set に加えて、カーネルの時間をユーザーの時間と同じにする（stime=utime・cstime=cutime）。どのプロセスでも 2 つが
// 同じなら、分けたカーネルの時間はどの頭でも全体のちょうど半分になる。
func (f *fakeProc) setm(pid, ppid int, start, ticks, child int64, argv ...string) {
	f.t.Helper()
	f.set(pid, ppid, start, ticks, child, "/", argv...)
	f.sys(pid, ticks, child)
}

func wantHalf(t *testing.T, l CPULine, head string, total int64) {
	t.Helper()
	if l.Cmds[head] != total*cpuTick {
		t.Errorf("頭 %q の和が %d（%d のはず）: %v", head, l.Cmds[head], total*cpuTick, l.Cmds)
	}
	if got := l.CmdsSplit[head]; got.User != total/2*cpuTick || got.System != total/2*cpuTick {
		t.Errorf("頭 %q の割れが半分ずつでない: %+v", head, got)
	}
}

// 直の子（60。カーネルが刈り取る）と、消えた親を通る孤児（61→62）が同じ祖先の下で消えた。カーネルの時間も、pid 1 で引くのは
// 孤児の分までで、直の子の分は回さない。
func TestRecordCPUSplitResidualOnlyOrphanPartToInit(t *testing.T) {
	f := newFakeProc(t)
	dir := t.TempDir()
	f.cg(0, 0, 0)
	f.setm(1, 0, 1, 0, 0, "/sbin/docker-init")
	f.setm(50, 1, 3, 0, 0, "bash")
	f.setm(60, 50, 4, 1000, 0, "go", "test")
	f.setm(61, 50, 5, 0, 0, "bash")
	f.setm(62, 61, 6, 100, 0, "node")
	f.setm(70, 1, 7, 40, 0, "node")
	if _, err := RecordCPU(dir, t0); err != nil {
		t.Fatal(err)
	}
	for _, pid := range []int{60, 61, 62, 70} {
		f.gone(pid)
	}
	f.setm(50, 1, 3, 3, 0, "bash")
	f.setm(1, 0, 1, 0, 105+50, "/sbin/docker-init")
	f.cg(2*(3+5+10)*cpuTick, 0, 0)
	if _, err := RecordCPU(dir, t0.Add(5*time.Minute)); err != nil {
		t.Fatal(err)
	}
	l := cpuLines(t, dir)[1]
	wantHalf(t, l, "docker-init", 30)
	if _, ok := l.CmdsSplit["bash"]; ok {
		t.Errorf("引き切れない祖先の割れを書いた: %v", l.CmdsSplit)
	}
}

// 端末（60）が先に消え、子と孫が孤児になって pid 1 が刈り取った。祖先 50 で引き切れないカーネルの時間を pid 1 で引く。
func TestRecordCPUSplitOrphanedByDeadAncestor(t *testing.T) {
	f := newFakeProc(t)
	dir := t.TempDir()
	f.cg(0, 0, 0)
	f.setm(1, 0, 1, 0, 0, "/sbin/docker-init")
	f.setm(50, 1, 2, 100, 0, "herdr-core", "serve")
	f.setm(60, 50, 3, 10, 0, "herdr-core", "hold")
	f.setm(61, 60, 4, 5, 0, "bash")
	f.setm(62, 61, 5, 1000, 0, "claude")
	if _, err := RecordCPU(dir, t0); err != nil {
		t.Fatal(err)
	}
	f.gone(60)
	f.gone(61)
	f.gone(62)
	f.setm(50, 1, 2, 103, 12, "herdr-core", "serve")
	f.setm(1, 0, 1, 0, 6+1020, "/sbin/docker-init")
	f.cg(2*26*cpuTick, 0, 0)
	if _, err := RecordCPU(dir, t0.Add(5*time.Minute)); err != nil {
		t.Fatal(err)
	}
	l := cpuLines(t, dir)[1]
	wantHalf(t, l, "docker-init", 52)
	if _, ok := l.CmdsSplit["herdr-core serve"]; ok {
		t.Errorf("引き切れない祖先の割れを書いた: %v", l.CmdsSplit)
	}
}

// zombie の親（50）の下で、子（51）が孤児になって pid 1 が刈り取った。カーネルの時間も pid 1 で引く。
func TestRecordCPUSplitZombieParentOrphanAtInit(t *testing.T) {
	f := newFakeProc(t)
	dir := t.TempDir()
	f.cg(0, 0, 0)
	f.setm(1, 0, 1, 0, 0, "/sbin/docker-init")
	f.setm(40, 1, 2, 0, 0, "herdr-core", "serve")
	f.setm(55, 40, 3, 0, 0, "herdr-core", "hold")
	f.setm(51, 55, 4, 300, 0, "claude")
	f.setm(52, 51, 5, 200, 0, "node")
	if _, err := RecordCPU(dir, t0); err != nil {
		t.Fatal(err)
	}
	f.setm(55, 40, 3, 4, 0, "herdr-core", "hold") // 終わる前に自分で使った分は 55 に残す
	f.zombie(55)
	f.gone(51)
	f.gone(52)
	f.setm(1, 0, 1, 0, 310+204, "/sbin/docker-init")
	f.cg(2*(14+4)*cpuTick, 0, 0)
	if _, err := RecordCPU(dir, t0.Add(5*time.Minute)); err != nil {
		t.Fatal(err)
	}
	l := cpuLines(t, dir)[1]
	wantHalf(t, l, "docker-init", 28)
	wantHalf(t, l, "herdr-core hold", 8)
}

// 全体の分とカーネルの時間の分は別に引くので、カーネルの時間が負にも全体より大きくもなりうる。0 から全体の分までに収め、
// ユーザーの時間を負にしない。
func TestRecordCPUSplitClamped(t *testing.T) {
	f := newFakeProc(t)
	dir := t.TempDir()
	f.cg(0, 0, 0)
	f.set(1, 0, 1, 0, 0, "/", "init")
	f.set(50, 1, 2, 0, 0, "/", "bash", "low.sh")
	f.set(60, 50, 3, 0, 0, "/", "go", "a") // カーネルの時間だけ 50 使って、カーネルが刈り取る
	f.sys(60, 50, 0)
	f.set(70, 1, 4, 0, 0, "/", "bash", "high.sh")
	f.set(80, 70, 5, 80, 0, "/", "go", "b") // ユーザーの時間だけ 80 使って、カーネルが刈り取る
	f.set(90, 1, 6, 0, 0, "/", "go", "c")   // pid 1 の直の子。カーネルの時間だけ 30 使って、カーネルが刈り取る
	f.sys(90, 30, 0)
	if _, err := RecordCPU(dir, t0); err != nil {
		t.Fatal(err)
	}
	f.gone(60)
	f.gone(80)
	f.gone(90)
	f.set(1, 0, 1, 40, 0, "/", "init")             // 全体 40−30=10、カーネル 0−30=−30（pid 1 は引き残りを 0 にされない）
	f.set(50, 1, 2, 100, 0, "/", "bash", "low.sh") // 全体 100−50=50、カーネル 0−50=−50
	f.set(70, 1, 4, 0, 0, "/", "bash", "high.sh")  // 全体 100−80=20、カーネル 100−0=100
	f.sys(70, 100, 0)
	f.cg(200*cpuTick, 0, 0)
	if _, err := RecordCPU(dir, t0.Add(5*time.Minute)); err != nil {
		t.Fatal(err)
	}
	l := cpuLines(t, dir)[1]
	if got := l.CmdsSplit["bash low.sh"]; got.User != 50*cpuTick || got.System != 0 {
		t.Errorf("負のカーネルの時間を 0 にしない: %+v", got)
	}
	if got := l.CmdsSplit["bash high.sh"]; got.User != 0 || got.System != 20*cpuTick {
		t.Errorf("カーネルの時間を全体の分までにしない: %+v", got)
	}
	if got := l.CmdsSplit["init"]; got.User != 10*cpuTick || got.System != 0 {
		t.Errorf("pid 1 の負のカーネルの時間を 0 にしない: %+v", got)
	}
}

// コンテナが起き直した行（pid 1 が替わった baseline）は、前の記録の processes が読めても processes を書かない。次の行から書く。
func TestRecordCPUForksNotOnRestart(t *testing.T) {
	f := newFakeProc(t)
	dir := t.TempDir()
	f.cg(0, 0, 0)
	f.forks(1000)
	f.set(1, 0, 1, 0, 0, "/", "init")
	if _, err := RecordCPU(dir, t0); err != nil {
		t.Fatal(err)
	}
	f.set(1, 0, 2, 0, 0, "/", "init")
	f.cg(1_000_000, 0, 0)
	f.forks(1200)
	if _, err := RecordCPU(dir, t0.Add(5*time.Minute)); err != nil {
		t.Fatal(err)
	}
	f.cg(2_000_000, 0, 0)
	f.forks(1300)
	if _, err := RecordCPU(dir, t0.Add(10*time.Minute)); err != nil {
		t.Fatal(err)
	}
	ls := cpuLines(t, dir)
	if !ls[1].Baseline || ls[1].Processes != nil {
		t.Errorf("起き直した行に processes を書いた: %+v", ls[1])
	}
	if ls[2].Processes == nil || *ls[2].Processes != 100 {
		t.Errorf("起き直した次の行の processes が違う: %v", ls[2].Processes)
	}
}

// 前の記録の processes が負（壊れた記録）なら、差を書かない。差を出すと大きな数か、溢れた数になる。
func TestRecordCPUForksNegativeLast(t *testing.T) {
	for _, bad := range []string{"-5", "-1", "-9223372036854775808"} {
		t.Run(bad, func(t *testing.T) {
			f := newFakeProc(t)
			dir := t.TempDir()
			f.cg(1_000_000, 0, 0)
			f.forks(5000)
			f.set(1, 0, 1, 0, 0, "/", "init")
			last := `{"at":"2026-12-08T07:00:00Z","init":"1:1","usage_usec":0,"cgroup":{"usage_usec":0},"procs":{"1:1":{"ppid":0,"ticks":0}},"split":true,"processes":` + bad + `}`
			if err := os.WriteFile(filepath.Join(dir, ".last.json"), []byte(last), 0o644); err != nil {
				t.Fatal(err)
			}
			if _, err := RecordCPU(dir, t0.Add(5*time.Minute)); err != nil {
				t.Fatal(err)
			}
			if l := cpuLines(t, dir)[0]; l.Baseline || l.Processes != nil {
				t.Errorf("負の前の processes から差を書いた: %+v %v", l, l.Processes)
			}
		})
	}
}
