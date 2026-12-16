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
