package dispatcher

import (
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"sort"
	"syscall"
	"time"

	"andon/internal/ledger"
	"andon/internal/prartifact"
)

// PublishSlot は、andon issue publish がセルで 1 つだけ動くための lock のパス（ADR-0085 決めたこと 5）。dispatcher が取り、
// 起動した andon issue publish に渡して手放す。lock は渡した子が終わるまで残る。
func PublishSlot() string {
	return filepath.Join(filepath.Dir(StatePath("x")), ".publish.lock")
}

// publishNext は、巡の lock（PassLock と控えの lock）を離したあとに、判定済みでまだ出していない head を持つ課題を 1 つ選び、
// 別のプロセスの andon issue publish に渡す（ADR-0085 決めたこと 5。dispatcher.md §2.19）。終わりを待たない。
// 前の andon issue publish がまだ動いていれば（PublishSlot が取れない）何もしない。次の巡が同じ見方で拾い直す。
// 子の標準エラー（失敗の 1 行）は dispatcher のログに出る。通知も問いも出さない。
func (c *Dispatcher) publishNext(only string) {
	f, err := os.OpenFile(PublishSlot(), os.O_CREATE|os.O_RDWR, 0o644)
	if errors.Is(err, os.ErrNotExist) {
		if os.MkdirAll(filepath.Dir(PublishSlot()), 0o755) == nil {
			f, err = os.OpenFile(PublishSlot(), os.O_CREATE|os.O_RDWR, 0o644)
		}
	}
	if err != nil {
		return
	}
	defer f.Close() //nolint:errcheck // 子に渡した写しが lock を持ち続ける
	if syscall.Flock(int(f.Fd()), syscall.LOCK_EX|syscall.LOCK_NB) != nil {
		return // 前の andon issue publish が動いている
	}
	now := time.Now()
	if c.Now != nil {
		now = c.Now()
	}
	cfgs, _ := filepath.Glob(filepath.Join(c.WS, "projects", "*", "kanban", "config.yaml"))
	sort.Strings(cfgs)
	for _, cfg := range cfgs {
		root := filepath.Dir(filepath.Dir(cfg))
		if only != "" && filepath.Base(root) != only {
			continue
		}
		l := ledger.At(root)
		if l.ChiefOfStaff() == "" {
			continue
		}
		tasks, err := l.List()
		if err != nil {
			continue
		}
		enabled := 0 // 0 は読む前、1 は出す、-1 は出さない（project.json は候補が在るときだけ読む）
		for _, t := range tasks {
			// done の課題は、片付けた時刻が 24 時間より前なら gate の記録も 24 時間より前（片付けは判定のあと）
			if t.Str("status") == "done" {
				if u, err := time.Parse(time.RFC3339, t.Str("updated")); err == nil && now.Sub(u) > 24*time.Hour {
					continue
				}
			}
			if !prartifact.Due(l, t, now) {
				continue
			}
			if enabled == 0 {
				enabled = -1
				if ok, _ := prartifact.Enabled(c.WS, l.Slug); ok {
					enabled = 1
				}
			}
			if enabled < 0 {
				break
			}
			c.spawnPublish(l, t.Str("id"), f)
			return
		}
	}
	syscall.Flock(int(f.Fd()), syscall.LOCK_UN) //nolint:errcheck // Close でも外れる
}

func (c *Dispatcher) spawnPublish(l *ledger.Ledger, id string, slot *os.File) {
	cmd := exec.Command(c.Andon, "issue", "publish", id)
	cmd.Dir = l.Root
	cmd.Env = append(os.Environ(), "KANBAN_ROOT="+l.Root, "HC_TERMINAL_ID="+Name)
	if f, ok := c.Log.(*os.File); ok {
		cmd.Stderr = f
	}
	cmd.ExtraFiles = []*os.File{slot}
	cmd.SysProcAttr = &syscall.SysProcAttr{Setsid: true} // dispatcher（--once）が先に終わっても続ける
	if err := cmd.Start(); err != nil {
		c.logf("%s: %s の andon issue publish を起動できない（次の巡で拾い直す）: %v", l.Slug, id, err)
		return
	}
	go cmd.Wait() //nolint:errcheck // 終わりは待たない。常駐の回で子を刈り取るだけ
}
