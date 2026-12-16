package dispatcher

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

const holdWT = "/workspace/.worktrees/andon/andon-A-0007"

// holdCell は pid 1 と herdr-core hold（258）と、hold の直の子の端末を置く。300 は担当が hc run で回した tests/run の端末、
// 400 は担当のエージェントの端末。
func holdCell(f *fakeProc) {
	f.set(1, 0, 1, 0, 0, "/", "/sbin/docker-init", "--", "bash")
	f.set(258, 1, 2, 10, 500, "/", "/opt/herdr-core", "hold", "--socket", "/tmp/x.sock")
	f.sys(258, 0, 200)
	f.set(300, 258, 30, 1, 58, holdWT, "bash", "tests/run") // 1+1+58+40 で 100、カーネルの時間 41
	f.sys(300, 1, 40)
	f.set(400, 258, 40, 50, 0, holdWT, "/usr/bin/claude", "--model", "opus")
}

// hold の直の子の端末（300）が記録の間に終わると、最後の記録から終わるまでの分（40 tick）は hold の cutime に入る。
// その分を hold でなく端末の頭（bash tests/run）と課題の印（A-0007）に付け、hold には hold 自身の分（1 tick）だけを残す。
// カーネルの時間も同じに付け直す。
func TestRecordCPUHoldTerminalTailToTerminal(t *testing.T) {
	f := newFakeProc(t)
	dir := t.TempDir()
	f.cg(0, 0, 0)
	holdCell(f)
	if _, err := RecordCPU(dir, t0); err != nil {
		t.Fatal(err)
	}
	f.cg(10_000_000, 0, 0)
	f.gone(300)
	// 300 は前の記録の 100（stime+cstime 41）から 140（同 61）まで使って終わり、hold が刈り取った（cutime +79・cstime +61）
	f.set(258, 1, 2, 11, 500+79, "/", "/opt/herdr-core", "hold", "--socket", "/tmp/x.sock")
	f.sys(258, 0, 200+61)
	f.set(400, 258, 40, 50, 0, holdWT, "/usr/bin/claude", "--model", "opus")
	if _, err := RecordCPU(dir, t0.Add(5*time.Minute)); err != nil {
		t.Fatal(err)
	}
	l := cpuLines(t, dir)[1]
	if got := l.Cmds["herdr-core hold"]; got != 1*cpuTick {
		t.Errorf("hold の頭に hold 自身の分のほかを付けた: %d: %v", got, l.Cmds)
	}
	if got := l.Cmds["bash tests/run"]; got != 40*cpuTick {
		t.Errorf("終わった端末の最後の分を端末の頭に付けない: %d: %v", got, l.Cmds)
	}
	if got := l.Issues["A-0007"]; got != 40*cpuTick {
		t.Errorf("終わった端末の最後の分を課題の印に付けない: %d: %v", got, l.Issues)
	}
	if got := l.Issues["-"]; got != 1*cpuTick {
		t.Errorf("課題の無い分が違う: %d: %v", got, l.Issues)
	}
	if got := l.CmdsSplit["bash tests/run"]; got.System != 20*cpuTick || got.User != 20*cpuTick {
		t.Errorf("終わった端末のカーネルの時間を付け直さない: %+v", got)
	}
	if got := l.CmdsSplit["herdr-core hold"]; got.System != 0 || got.User != 1*cpuTick {
		t.Errorf("hold の割れが違う: %+v", got)
	}
	p := topOf(l, 300)
	if p == nil || p.PPID != 258 || p.Cmd != "bash" || strings.Join(p.Args, " ") != "tests/run" || p.Issue != "A-0007" || p.Usec != 40*cpuTick || p.Start == "" {
		t.Errorf("終わった端末の top の行が違う: %+v", p)
	}
	if l.Unassigned == nil || *l.Unassigned != 10_000_000-41*cpuTick {
		t.Errorf("unassigned_usec が違う: %v", l.Unassigned)
	}
}

// 2 つの端末が同じ間に終わると、hold の子の時間の増えを前の記録の分で割る。割った端数は最後の端末に足し、和は増えと同じ。
func TestRecordCPUHoldTerminalTailSplitByLast(t *testing.T) {
	f := newFakeProc(t)
	dir := t.TempDir()
	f.cg(0, 0, 0)
	holdCell(f)                                                                                                   // 300 は前の記録で 100
	f.set(301, 258, 31, 50, 0, "/workspace/projects/andon/kanban/issues/A-0009", "bash", "tests/verify-andon.sh") // 50
	if _, err := RecordCPU(dir, t0); err != nil {
		t.Fatal(err)
	}
	f.cg(10_000_000, 0, 0)
	f.gone(300)
	f.gone(301)
	// 300 は 100→130、301 は 50→80 で終わった。hold の子の分の増えは 130+80=210 で、前の記録の分 150 を引いた 60 を 100:50 で割る
	f.set(258, 1, 2, 10, 500+210, "/", "/opt/herdr-core", "hold", "--socket", "/tmp/x.sock")
	f.sys(258, 0, 200)
	if _, err := RecordCPU(dir, t0.Add(5*time.Minute)); err != nil {
		t.Fatal(err)
	}
	l := cpuLines(t, dir)[1]
	if got := l.Issues["A-0007"]; got != 40*cpuTick {
		t.Errorf("前の記録の分で割らない（A-0007）: %v", l.Issues)
	}
	if got := l.Issues["A-0009"]; got != 20*cpuTick {
		t.Errorf("前の記録の分で割らない（A-0009）: %v", l.Issues)
	}
	if _, ok := l.Cmds["herdr-core hold"]; ok {
		t.Errorf("hold 自身は使っていないのに hold の頭がある: %v", l.Cmds)
	}
	if p := topOf(l, 301); p == nil || p.Usec != 20*cpuTick || strings.Join(p.Args, " ") != "tests/verify-andon.sh" {
		t.Errorf("2 つ目の端末の top の行が違う: %+v", p)
	}
}

// 消えた端末が無い巡では、hold の分の数え方は変わらない。間に生まれて間に終わった端末（前の記録に無い）の分と、
// 生きている端末の子が終わった分（端末が刈り取る）は、今までどおり hold と端末に付く。
func TestRecordCPUHoldWithoutGoneTerminalUnchanged(t *testing.T) {
	f := newFakeProc(t)
	dir := t.TempDir()
	f.cg(0, 0, 0)
	holdCell(f)
	f.set(500, 300, 50, 20, 0, holdWT, "go", "test") // 端末 300 の子
	if _, err := RecordCPU(dir, t0); err != nil {
		t.Fatal(err)
	}
	f.cg(10_000_000, 0, 0)
	f.gone(500)
	// 500 は 20→25 で終わって 300 が刈り取る。hold は、間に生まれて終わった端末の 7 と自分の 1 を持つ
	f.set(300, 258, 30, 1, 58+25, holdWT, "bash", "tests/run")
	f.sys(300, 1, 40)
	f.set(258, 1, 2, 11, 500+7, "/", "/opt/herdr-core", "hold", "--socket", "/tmp/x.sock")
	f.sys(258, 0, 200)
	if _, err := RecordCPU(dir, t0.Add(5*time.Minute)); err != nil {
		t.Fatal(err)
	}
	l := cpuLines(t, dir)[1]
	if got := l.Cmds["herdr-core hold"]; got != 8*cpuTick {
		t.Errorf("消えた端末が無い巡で hold の分が変わった: %d: %v", got, l.Cmds)
	}
	if got := l.Cmds["bash tests/run"]; got != 5*cpuTick {
		t.Errorf("端末が刈り取った子の分が違う: %d: %v", got, l.Cmds)
	}
	if p := topOf(l, 258); p == nil || p.Issue != "" || p.Usec != 8*cpuTick {
		t.Errorf("hold の top の行が違う: %+v", p)
	}
}

// 前の形の .last.json（hold が kids を、端末が term を持たない）からは付け直さず、今までどおり hold に付ける。
// 次の行からは付け直す。
func TestRecordCPUHoldOldLastKeepsHold(t *testing.T) {
	f := newFakeProc(t)
	dir := t.TempDir()
	f.cg(0, 0, 0)
	holdCell(f)
	if _, err := RecordCPU(dir, t0); err != nil {
		t.Fatal(err)
	}
	// 前の形に戻す: kids・kids_sys・term・cmd・args・issue を消す
	path := filepath.Join(dir, ".last.json")
	b, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	var raw map[string]any
	if err := json.Unmarshal(b, &raw); err != nil {
		t.Fatal(err)
	}
	for _, v := range raw["procs"].(map[string]any) {
		for _, k := range []string{"kids", "kids_sys", "term", "cmd", "args", "issue"} {
			delete(v.(map[string]any), k)
		}
	}
	b, _ = json.Marshal(raw)
	f.write(path, string(b))
	f.cg(10_000_000, 0, 0)
	f.gone(300)
	f.set(258, 1, 2, 11, 500+79, "/", "/opt/herdr-core", "hold", "--socket", "/tmp/x.sock")
	f.sys(258, 0, 200+61)
	if _, err := RecordCPU(dir, t0.Add(5*time.Minute)); err != nil {
		t.Fatal(err)
	}
	l := cpuLines(t, dir)[1]
	if got := l.Cmds["herdr-core hold"]; got != 41*cpuTick {
		t.Errorf("前の形の記録から付け直した: %d: %v", got, l.Cmds)
	}
	if _, ok := l.Cmds["bash tests/run"]; ok {
		t.Errorf("前の形の記録から端末の頭を書いた: %v", l.Cmds)
	}
	// 次の行からは付け直す
	f.cg(20_000_000, 0, 0)
	f.gone(400) // 50 で終わった
	f.set(258, 1, 2, 11, 500+79+60, "/", "/opt/herdr-core", "hold", "--socket", "/tmp/x.sock")
	f.sys(258, 0, 200+61)
	if _, err := RecordCPU(dir, t0.Add(10*time.Minute)); err != nil {
		t.Fatal(err)
	}
	l = cpuLines(t, dir)[2]
	if got := l.Cmds["claude"]; got != 10*cpuTick {
		t.Errorf("新しい形の記録から付け直さない: %v", l.Cmds)
	}
	if _, ok := l.Cmds["herdr-core hold"]; ok {
		t.Errorf("hold に付けた: %v", l.Cmds)
	}
}

// hold でない herdr-core（引数が hold でない）と、hold でない親（シェル）の子は付け直さない。
func TestRecordCPUNotHoldKeepsParent(t *testing.T) {
	f := newFakeProc(t)
	dir := t.TempDir()
	f.cg(0, 0, 0)
	f.set(1, 0, 1, 0, 0, "/", "init")
	f.set(258, 1, 2, 10, 0, "/", "/opt/herdr-core", "server")
	f.set(300, 258, 30, 100, 0, holdWT, "bash", "tests/run")
	if _, err := RecordCPU(dir, t0); err != nil {
		t.Fatal(err)
	}
	f.cg(10_000_000, 0, 0)
	f.gone(300)
	f.set(258, 1, 2, 10, 140, "/", "/opt/herdr-core", "server")
	if _, err := RecordCPU(dir, t0.Add(5*time.Minute)); err != nil {
		t.Fatal(err)
	}
	l := cpuLines(t, dir)[1]
	if got := l.Cmds["herdr-core server"]; got != 40*cpuTick {
		t.Errorf("hold でない親の分が変わった: %v", l.Cmds)
	}
}

// 割る重みは、前の間に端末の木（端末と子孫）が使った分。一生の分で割ると、長く生きたエージェントの端末が、同じ間に終わった
// 検査の端末の最後の分をほとんど取る。前の間の分が無い記録（baseline の次）からは、一生の分で割る。
func TestRecordCPUHoldTerminalTailSplitByRecent(t *testing.T) {
	f := newFakeProc(t)
	dir := t.TempDir()
	f.cg(0, 0, 0)
	f.set(1, 0, 1, 0, 0, "/", "init")
	f.set(258, 1, 2, 0, 0, "/", "/opt/herdr-core", "hold")
	f.set(300, 258, 30, 360000, 0, holdWT, "/usr/bin/claude") // 長く生きたエージェントの端末
	f.set(301, 258, 31, 0, 0, "/workspace/projects/andon/kanban/issues/A-0009", "bash", "tests/run")
	f.set(302, 301, 32, 500, 0, "/workspace/projects/andon/kanban/issues/A-0009", "go", "test")
	if _, err := RecordCPU(dir, t0); err != nil {
		t.Fatal(err)
	}
	// 前の間: claude は 0、検査の木（301 と子の 302）は 900
	f.cg(10_000_000, 0, 0)
	f.set(302, 301, 32, 1400, 0, "/workspace/projects/andon/kanban/issues/A-0009", "go", "test")
	if _, err := RecordCPU(dir, t0.Add(5*time.Minute)); err != nil {
		t.Fatal(err)
	}
	// 次の間に両方が終わる。302 は 1400→1700 で 301 が刈り取り、301 は 300 を cutime に持って終わる。300 は 360000→360010
	f.cg(20_000_000, 0, 0)
	f.gone(300)
	f.gone(301)
	f.gone(302)
	f.set(258, 1, 2, 0, 360010+1700, "/", "/opt/herdr-core", "hold")
	if _, err := RecordCPU(dir, t0.Add(10*time.Minute)); err != nil {
		t.Fatal(err)
	}
	l := cpuLines(t, dir)[2]
	// 付け直す分は 10+300=310。前の間の分 0:900 で割ると、全部が検査の端末に付く
	if got := l.Issues["A-0009"]; got != 310*cpuTick {
		t.Errorf("前の間の分で割らない: %v", l.Issues)
	}
	if got := l.Issues["A-0007"]; got != 0 {
		t.Errorf("前の間に使っていない端末に付けた: %v", l.Issues)
	}
}

// 割った端数は割り切れない分の大きい端末から 1 つずつ足し、カーネルの時間はどの端末でもその端末の分を超えない（切られて消えない）。
func TestRecordCPUHoldTerminalTailRemainder(t *testing.T) {
	f := newFakeProc(t)
	dir := t.TempDir()
	f.cg(0, 0, 0)
	f.set(1, 0, 1, 0, 0, "/", "init")
	f.set(258, 1, 2, 0, 0, "/", "/opt/herdr-core", "hold")
	for i, is := range []string{"A-0001", "A-0002", "A-0003"} {
		f.set(300+i, 258, int64(30+i), 10, 0, "/workspace/projects/andon/kanban/issues/"+is, "bash", "x.sh")
	}
	if _, err := RecordCPU(dir, t0); err != nil {
		t.Fatal(err)
	}
	f.cg(10_000_000, 0, 0)
	for i := 0; i < 3; i++ {
		f.gone(300 + i)
	}
	// 3 つの端末の最後の分は合わせて 3、うちカーネルの時間が 2
	f.set(258, 1, 2, 0, 30+1, "/", "/opt/herdr-core", "hold")
	f.sys(258, 0, 2)
	if _, err := RecordCPU(dir, t0.Add(5*time.Minute)); err != nil {
		t.Fatal(err)
	}
	l := cpuLines(t, dir)[1]
	for _, is := range []string{"A-0001", "A-0002", "A-0003"} {
		if l.Issues[is] != 1*cpuTick {
			t.Errorf("等しい重みで等しく割らない: %v", l.Issues)
		}
	}
	if got := l.CmdsSplit["bash x.sh"]; got.System != 2*cpuTick || got.User != 1*cpuTick {
		t.Errorf("カーネルの時間が切られて消えた: %+v", got)
	}
}

// 前の記録の hold の kids が壊れて小さい（hold 自身の増えが負に出る）ときも、付け直す分は hold の分を超えない。
func TestRecordCPUHoldBrokenKidsCapped(t *testing.T) {
	f := newFakeProc(t)
	dir := t.TempDir()
	f.cg(0, 0, 0)
	holdCell(f)
	if _, err := RecordCPU(dir, t0); err != nil {
		t.Fatal(err)
	}
	editLast(t, f, dir, func(procs map[string]any) {
		procs["258:2"].(map[string]any)["kids"] = 0
	})
	f.cg(10_000_000, 0, 0)
	f.gone(300)
	f.set(258, 1, 2, 11, 500+79, "/", "/opt/herdr-core", "hold", "--socket", "/tmp/x.sock")
	f.sys(258, 0, 200+61)
	if _, err := RecordCPU(dir, t0.Add(5*time.Minute)); err != nil {
		t.Fatal(err)
	}
	l := cpuLines(t, dir)[1]
	if got := l.Issues["A-0007"]; got != 41*cpuTick {
		t.Errorf("付け直す分が hold の分（41）を超えた: %v", l.Issues)
	}
	if l.Unassigned == nil || *l.Unassigned != 10_000_000-41*cpuTick {
		t.Errorf("unassigned_usec がずれた: %v", l.Unassigned)
	}
}

// 前の記録の鍵が「pid:起動の時刻」の形でない端末には付け直さない（pid 0 の行を作らない）。
func TestRecordCPUHoldBrokenKeySkipped(t *testing.T) {
	f := newFakeProc(t)
	dir := t.TempDir()
	f.cg(0, 0, 0)
	holdCell(f)
	if _, err := RecordCPU(dir, t0); err != nil {
		t.Fatal(err)
	}
	editLast(t, f, dir, func(procs map[string]any) {
		procs["abc:1"] = procs["300:30"]
		delete(procs, "300:30")
	})
	f.cg(10_000_000, 0, 0)
	f.gone(300)
	f.set(258, 1, 2, 11, 500+79, "/", "/opt/herdr-core", "hold", "--socket", "/tmp/x.sock")
	f.sys(258, 0, 200+61)
	if _, err := RecordCPU(dir, t0.Add(5*time.Minute)); err != nil {
		t.Fatal(err)
	}
	l := cpuLines(t, dir)[1]
	if p := topOf(l, 0); p != nil {
		t.Errorf("pid 0 の行を作った: %+v", p)
	}
}

func editLast(t *testing.T, f *fakeProc, dir string, edit func(map[string]any)) {
	t.Helper()
	path := filepath.Join(dir, ".last.json")
	b, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	var raw map[string]any
	if err := json.Unmarshal(b, &raw); err != nil {
		t.Fatal(err)
	}
	edit(raw["procs"].(map[string]any))
	b, _ = json.Marshal(raw)
	f.write(path, string(b))
}

// 変種: 前の記録の鍵の壊れ方を替えても（区切りが無い・時刻が数でない・pid が負）、pid 0 や負の行を作らず、付け直さない。
func TestRecordCPUHoldBrokenKeyVariants(t *testing.T) {
	for _, key := range []string{"300", "300:x", "-5:30", "0:30"} {
		f := newFakeProc(t)
		dir := t.TempDir()
		f.cg(0, 0, 0)
		holdCell(f)
		if _, err := RecordCPU(dir, t0); err != nil {
			t.Fatal(err)
		}
		editLast(t, f, dir, func(procs map[string]any) {
			procs[key] = procs["300:30"]
			delete(procs, "300:30")
		})
		f.cg(10_000_000, 0, 0)
		f.gone(300)
		f.set(258, 1, 2, 11, 500+79, "/", "/opt/herdr-core", "hold", "--socket", "/tmp/x.sock")
		f.sys(258, 0, 200+61)
		if _, err := RecordCPU(dir, t0.Add(5*time.Minute)); err != nil {
			t.Fatal(err)
		}
		l := cpuLines(t, dir)[1]
		for _, p := range l.Top {
			if p.PID <= 0 {
				t.Errorf("鍵 %q から pid %d の行を作った", key, p.PID)
			}
		}
	}
}

// 変種: 前の記録の hold の kids_sys が壊れて小さくても、付け直すカーネルの時間は hold のカーネルの時間を超えない。
func TestRecordCPUHoldBrokenKidsSysCapped(t *testing.T) {
	f := newFakeProc(t)
	dir := t.TempDir()
	f.cg(0, 0, 0)
	holdCell(f)
	if _, err := RecordCPU(dir, t0); err != nil {
		t.Fatal(err)
	}
	editLast(t, f, dir, func(procs map[string]any) {
		procs["258:2"].(map[string]any)["kids_sys"] = 0
	})
	f.cg(10_000_000, 0, 0)
	f.gone(300)
	f.set(258, 1, 2, 11, 500+79, "/", "/opt/herdr-core", "hold", "--socket", "/tmp/x.sock")
	f.sys(258, 0, 200+61)
	if _, err := RecordCPU(dir, t0.Add(5*time.Minute)); err != nil {
		t.Fatal(err)
	}
	l := cpuLines(t, dir)[1]
	var sys int64
	for _, sp := range l.CmdsSplit {
		sys += sp.System
	}
	if sys > 20*cpuTick {
		t.Errorf("カーネルの時間が hold の分（20）を超えた: %v", l.CmdsSplit)
	}
}

// 変種: 終わった端末の片方だけが前の間の分を持たない（片方は前の記録のあとに生まれた）ときは、一生の分で割る。
func TestRecordCPUHoldRecentMissingFallsBack(t *testing.T) {
	f := newFakeProc(t)
	dir := t.TempDir()
	f.cg(0, 0, 0)
	f.set(1, 0, 1, 0, 0, "/", "init")
	f.set(258, 1, 2, 0, 0, "/", "/opt/herdr-core", "hold")
	f.set(300, 258, 30, 100, 0, holdWT, "bash", "a.sh")
	if _, err := RecordCPU(dir, t0); err != nil {
		t.Fatal(err)
	}
	f.cg(10_000_000, 0, 0)
	f.set(301, 258, 31, 300, 0, "/workspace/projects/andon/kanban/issues/A-0009", "bash", "b.sh")
	if _, err := RecordCPU(dir, t0.Add(5*time.Minute)); err != nil {
		t.Fatal(err)
	}
	editLast(t, f, dir, func(procs map[string]any) {
		delete(procs["301:31"].(map[string]any), "recent")
	})
	f.cg(20_000_000, 0, 0)
	f.gone(300)
	f.gone(301)
	f.set(258, 1, 2, 0, 100+300+40, "/", "/opt/herdr-core", "hold")
	if _, err := RecordCPU(dir, t0.Add(10*time.Minute)); err != nil {
		t.Fatal(err)
	}
	l := cpuLines(t, dir)[2]
	if l.Issues["A-0007"] != 10*cpuTick || l.Issues["A-0009"] != 30*cpuTick {
		t.Errorf("前の間の分が欠けた端末があるのに一生の分で割らない: %v", l.Issues)
	}
}
