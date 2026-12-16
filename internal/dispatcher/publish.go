package dispatcher

import (
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"sort"
	"syscall"
	"time"

	"andon/internal/fsglob"
	"andon/internal/ledger"
	"andon/internal/otel"
	"andon/internal/prartifact"
)

// PublishSlot は、andon issue publish がセルで 1 つだけ動くための lock のパス（ADR-0085 決めたこと 5）。dispatcher が取り、
// 起動した andon issue publish に渡して手放す。lock は渡した子が終わるまで残る。手で打った publish は自分で取る。
func PublishSlot() string { return prartifact.SlotPath() }

// publishState は dispatcher の publish の控え（セルに 1 つ。kanban の外）。tries は「<slug>/<id>@<head>」ごとに起動した回数で、
// 子が published.json を書けずに終わっても同じ head を際限なく起動しない。said は課題かプロジェクトごとに、ログに出した
// 「出せない」の理由（同じ理由を巡ごとに繰り返さない）。どちらも、今の巡で見たものだけを残す。
type publishState struct {
	Tries map[string]int    `json:"tries"`
	Said  map[string]string `json:"said"`
}

func publishStatePath() string { return filepath.Join(filepath.Dir(PublishSlot()), ".publish.json") }

// publishNext は、巡の lock（PassLock と控えの lock）を離したあとに、判定済みでまだ出していない head を持つ課題を 1 つ選び、
// 別のプロセスの andon issue publish に渡す（ADR-0085 決めたこと 5。dispatcher.md §2.19）。終わりを待たない。
// 前の andon issue publish がまだ動いていれば（PublishSlot が取れない）何もしない。次の巡が同じ見方で拾い直す。
// 子の標準エラー（失敗の 1 行）は dispatcher のログに出る。記録が読めずに出さない課題も、理由が変わったときだけ 1 行出す。
// 通知も問いも出さない。
func (c *Dispatcher) publishNext(only string) {
	if err := os.MkdirAll(filepath.Dir(PublishSlot()), 0o755); err != nil {
		return
	}
	f, err := os.OpenFile(PublishSlot(), os.O_CREATE|os.O_RDWR, 0o644)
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
	var st publishState
	if b, err := os.ReadFile(publishStatePath()); err == nil {
		_ = json.Unmarshal(b, &st) //nolint:errcheck // 読めない控えは空から数え直す（数え直しても、子が published.json で 3 回を守る）
	}
	next := publishState{Tries: map[string]int{}, Said: map[string]string{}}
	say := func(key, why, format string, a ...any) {
		next.Said[key] = why
		if st.Said[key] != why {
			c.logf(format, a...)
		}
	}
	type pick struct {
		l   *ledger.Ledger
		id  string
		key string
	}
	var chosen *pick
	cfgs, err := fsglob.Glob(filepath.Join(c.WS, "projects", "*", "kanban", "config.yaml"))
	if err != nil {
		// 控えを残して同じ 1 行を巡ごとに出さないよう、返らずに当たりなしで進む
		say("glob", err.Error(), "kanban の置き場を一覧できないので、PR の Artifacts を出さない: %v", err)
		cfgs = nil
	}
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
			id := t.Str("id")
			due, head, problem := prartifact.Check(l, t, now)
			if problem != "" {
				say(l.Slug+"/"+id, problem, "%s: %s の PR の Artifact を出さない（記録が読めない。直れば次の巡で拾う）: %s", l.Slug, id, problem)
				continue
			}
			if !due {
				continue
			}
			if enabled == 0 {
				enabled = -1
				if ok, why := prartifact.Enabled(c.WS, l.Slug); ok {
					enabled = 1
				} else if why != "project.json の pr_artifacts が false" {
					say(l.Slug, why, "%s: PR の Artifact を出さない: %s", l.Slug, why)
				}
			}
			if enabled < 0 {
				break
			}
			key := l.Slug + "/" + id + "@" + head
			next.Tries[key] = st.Tries[key]
			if chosen == nil && st.Tries[key] < prartifact.Attempts {
				chosen = &pick{l, id, key}
			}
		}
	}
	spawned := false
	if chosen != nil {
		if err := c.spawnPublish(chosen.l, chosen.id, f); err == nil {
			next.Tries[chosen.key]++
			spawned = true
		}
	}
	if b, err := json.MarshalIndent(next, "", "  "); err == nil {
		tmp := publishStatePath() + ".tmp"
		if os.WriteFile(tmp, append(b, '\n'), 0o644) == nil {
			_ = os.Rename(tmp, publishStatePath()) //nolint:errcheck // 移せなければ控えは前のままで、次の巡が同じ見方で数え直す
		}
	}
	if !spawned {
		syscall.Flock(int(f.Fd()), syscall.LOCK_UN) //nolint:errcheck // Close でも外れる
	}
}

// spawnPublish は andon issue publish <id> --due を別のセッションで起動し、セルで 1 つの lock（slot）を fd 3 で渡す。
// 起動するのは andon のバイナリだけ（go test のバイナリを子に起動すると、検査を走らせ直してプロセスが増え続ける）。
func (c *Dispatcher) spawnPublish(l *ledger.Ledger, id string, slot *os.File) error {
	if !otel.IsAndon(c.Andon) {
		return ErrNotAndon
	}
	cmd := exec.Command(c.Andon, "issue", "publish", id, "--due")
	cmd.Dir = l.Root
	cmd.Env = append(os.Environ(), "KANBAN_ROOT="+l.Root, "HC_TERMINAL_ID="+Name, prartifact.SlotEnv+"=3")
	cmd.Stderr = childLog(c.Log)
	cmd.ExtraFiles = []*os.File{slot}
	cmd.SysProcAttr = &syscall.SysProcAttr{Setsid: true} // dispatcher（--once）が先に終わっても続ける
	if err := cmd.Start(); err != nil {
		c.logf("%s: %s の andon issue publish を起動できない（次の巡で拾い直す）: %v", l.Slug, id, err)
		return err
	}
	go cmd.Wait() //nolint:errcheck // 終わりは待たない。常駐の回で子を刈り取るだけ
	return nil
}

// childLog は、切り離した子に渡す標準エラー。dispatcher のログがファイルか端末ならそれ、管（パイプ・ソケット）なら渡さない。
// 管を渡すと、子が終わるまで管の書き口が残り、dispatcher の出力を読み切る呼び手（$(andon dispatcher run --once 2>&1)）が
// 子を待ってしまう。渡さないときも、失敗の理由は published.json に残る。
func childLog(w any) *os.File {
	f, ok := w.(*os.File)
	if !ok {
		return nil
	}
	fi, err := f.Stat()
	if err != nil || fi.Mode()&(os.ModeNamedPipe|os.ModeSocket) != 0 {
		return nil
	}
	return f
}
