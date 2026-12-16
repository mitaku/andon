package dispatcher

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
	"syscall"
	"time"

	"andon/internal/delegate"
	"andon/internal/flock"
	"andon/internal/fsglob"
	"andon/internal/otel"
	"andon/internal/spawn"
)

// dispatcher の端末の中身を戻す（dispatcher.md §5 の P3b「端末を起動する・中身を戻す」）。端末は --keep で起動するので、core が起き直すと（hc server restart・
// App の Add Machine や Update HC で serve が替わる）名前とラベルはそのままで中身がシェルに替わる。
// hc get dispatcher が通るだけでは「動いている」と言えないので、前に出ているもの（foreground.argv）で見る。
// 中身が引数の無いシェルなら、そのシェルには打ち込まず、端末を片付けて起動し直す。
// herdr-core 0.1.23 からは、dispatcher が起動のときに出した再開の合図（main.go の armResume。ADR-0082 決めたこと 4）で、
// herdr-core が同じ端末のまま andon dispatcher run を起動し直す（その場の再開）。その途中は、前に引数つきのシェルか
// 再開の helper が出る。それを片付けると、その場の再開を壊すので、始まって ResumeGrace を過ぎるまでは触らない
// （ADR-0082 決めたこと 5。2026-11-06 の決定を改めた）。
// 打つのは boot（毎起動）と、Chief of Staff のフック（andon dispatcher drain）と担当・レビュアーの Stop フック（andon issue stop-check）
// （どちらも毎ターン。EnsureFromHook）。core の起き直しは boot を通らない。dispatcher は Chief of Staff の留守にも回るので、
// 留守の間に動いている担当のフックからも戻す（ADR-0017 決めたこと 8 の (e)）。

var shells = spawn.Shells

// ErrBusy は、ほかが確かめている（boot と複数の Chief of Staff のフックが重なった）ので何もしなかった。
var ErrBusy = errors.New("ほかが dispatcher の端末を確かめている")

// ErrUnsure は、待っても前に出ているものが取れず、動いているかを確かめられなかった（作り直しで戻った直後など）。
// 「動いている」とはみなさない。
var ErrUnsure = errors.New("dispatcher の端末を確かめられなかった")

// ErrResuming は、前に出ているものが再開の途中（引数つきのシェルか herdr-core の再開の helper）で、始まって
// ResumeGrace を過ぎていないので触らなかった（フックからの回。boot は過ぎるまで読み直す）。「動いている」ではない。
var ErrResuming = errors.New("dispatcher の端末は再開の途中")

// ErrNotAndon は、起動する実行ファイルが andon のバイナリでない（ファイルの名前が andon でない。go test のバイナリ
// <package>.test など）ので、何もしなかった。go test のバイナリに dispatcher run を打たせると、引数を無視して検査を
// 走らせ直し、その検査がまた dispatcher を起動しうる。テストから EnsureFromHook や andon project create を通しても、
// テストのバイナリを hc run に渡さない（呼ぶ側は os.Executable を取るので、呼ぶ側のテストからは守れない）。
var ErrNotAndon = errors.New("andon のバイナリでないので dispatcher を起動しない")

var ensurePoll = 500 * time.Millisecond

// ResumeGrace は、再開の途中の端末を触らずに待つ長さ（boot の検査が縮める）。過ぎても進まない再開は止まったと見て片付ける（ADR-0082 決めたこと 5）。
var ResumeGrace = 30 * time.Second

// procAge は前に出ているプロセスが始まってからの時間。検査が差し替える。
var procAge = spawn.ProcAge

type dispatcherTerm struct {
	Address    string            `json:"address"`
	State      string            `json:"state"`
	Labels     map[string]string `json:"labels"`
	Foreground *struct {
		Argv []string `json:"argv"`
		Name string   `json:"name"`
		Pid  int      `json:"pid"`
	} `json:"foreground"`
}

// IsDispatcher は前に出ているものが常駐の dispatcher か。今の形 andon dispatcher run と、名前を変える前の形 andon dispatcher の
// 両方を dispatcher と読む（ADR-0053 決めたこと 9）。名前を変える前のバージョンが起動した dispatcher は、当てたあとも
// 起動し直すまで古い形のまま動くので、それを「動いていない」と読んで重ねて起動しない。--once は常駐でないので読まない。
func IsDispatcher(argv []string) bool {
	if len(argv) < 2 || filepath.Base(argv[0]) != "andon" || argv[1] != "dispatcher" {
		return false
	}
	return len(argv) == 2 || (len(argv) == 3 && argv[2] == "run")
}

// Ensure は dispatcher の端末を確かめ、無ければ起動し、中身がシェルに替わっていれば端末を片付けて起動し直す。
// andon dispatcher run が動いていても、置き場のラベル（herdr.space・herdr.tab）が今の Place と違えば（kanban の数が変わった）、
// 見回りの合間（PassLock が取れたとき）だけ同じ手で片付けて起動し直す。見回りの途中なら触らず、次に打たれたときに任せる。
// 何かしたらその1行を返す（動いていて何もしなければ空）。andon はパッケージの andon、cwd はセルの repo。
// 前に何も出ていない（作り直しで戻った直後・替わる途中）あいだは wait まで読み直す。取れないままなら ErrUnsure、
// ほかが確かめていれば ErrBusy を返す（どちらも「動いている」ではない）。
// シェルには打ち込まない（入力欄にオーナーの打ちかけがあれば、それに足して実行してしまう）。dispatcher 専用の端末なので、
// keep を外して kill・rm し、同じ名前・ラベルで hc run し直す。
// 前に再開の途中のもの（引数つきのシェル・再開の helper）が出ていれば、そのプロセスが始まって ResumeGrace を過ぎるまでは
// 触らず ErrResuming を返し、過ぎていれば止まった再開と見て片付けて起動し直す。始まった時刻が読めなければ ErrUnsure。
// シェルでも andon dispatcher run でも再開の途中でもないもの（オーナーが何か動かしている）が出ているときは触らない。
// フックの回はこれ（待たない。役のターンを止めない）。
func Ensure(andon, cwd string, wait time.Duration) (string, error) {
	return ensureTerm(andon, cwd, wait, nil, false)
}

// EnsureFromBoot は boot の回の Ensure。前に再開の途中のものが出ていれば、ResumeGrace を過ぎるまで読み直してから決める
// （その間に andon dispatcher run に替われば何もしない。替わらなければ片付けて起動し直す）。boot は dispatcher の端末を
// 1 回しか確かめないので、触らずに帰ると、再開が失敗したときに戻す者がいない（ADR-0082 決めたこと 5）。
func EnsureFromBoot(andon, cwd string, wait time.Duration) (string, error) {
	return ensureTerm(andon, cwd, wait, nil, true)
}

// EnsureAfterCreate は andon project create のあとの Ensure。置き直すときに見回りの途中なら、終わるまで待つ（期限は無い。
// kanban を足したあと、フックが来なくても置き場を合わせる）。待ち始めるときに waiting を1回呼ぶ。
func EnsureAfterCreate(andon, cwd string, wait time.Duration, waiting func()) (string, error) {
	return ensureTerm(andon, cwd, wait, waiting, false)
}

var ErrOldDispatcher = errors.New("動いている dispatcher は見回りの間 lock を持たない前のバージョンなので、置き直さない")

func ensureTerm(andon, cwd string, wait time.Duration, waiting func(), waitResume bool) (string, error) {
	if !otel.IsAndon(andon) {
		return "", fmt.Errorf("%w（%s）", ErrNotAndon, andon)
	}
	unlock, err := ensureLock()
	if err != nil {
		return "", err
	}
	defer unlock()
	start := time.Now()
	end, resumeEnd := start.Add(wait), time.Time{}
	stale := ""
	t, gone, err := getDispatcher()
	for err == nil && !gone {
		if t.Foreground == nil {
			// 前に何も出ていない（作り直しで戻った直後・替わる途中）。再開を待っている間も読み直す
			if now := time.Now(); now.Before(end) || now.Before(resumeEnd) {
				time.Sleep(ensurePoll)
				t, gone, err = getDispatcher()
				continue
			}
			// boot が再開の途中を見たあと、待ちの期限まで前に何も出ないままなら、止まった再開と見る。
			// 触らずに帰ると、フックも前に何も出ない端末を起動し直さないので、dispatcher が戻らない
			if !resumeEnd.IsZero() {
				stale = fmt.Sprintf("再開の途中のあと、始まって %s を過ぎても前に何も出ない", ResumeGrace)
			}
			break
		}
		if !spawn.Resuming(t.Foreground.Name, t.Foreground.Argv) {
			break
		}
		age, aerr := procAge(t.Foreground.Pid)
		if aerr != nil {
			return "", fmt.Errorf("%w（%s の前に再開の途中の %s が出ているが、始まった時刻が読めない: %v）", ErrUnsure, t.Address, t.Foreground.Name, aerr)
		}
		if age >= ResumeGrace {
			stale = fmt.Sprintf("始まって %s を過ぎても %s のまま進まない", ResumeGrace, strings.Join(t.Foreground.Argv, " "))
			break
		}
		// 読み直す長さの上限は、始めてから ResumeGrace と wait の和（再開のプロセスが替わっても延び続けない）
		if !waitResume || !time.Now().Before(start.Add(ResumeGrace+wait)) {
			return "", fmt.Errorf("%w（%s の前に %s が出ていて、始まって %s。%s を過ぎるまで触らない）", ErrResuming, t.Address, t.Foreground.Name, age.Truncate(time.Second), ResumeGrace)
		}
		resumeEnd = time.Now().Add(ResumeGrace - age)
		time.Sleep(ensurePoll)
		t, gone, err = getDispatcher()
	}
	switch {
	case err != nil:
		return "", err
	case gone:
		if err := runDispatcher(andon, cwd); err != nil {
			return "", err
		}
		return "dispatcher を起動した", nil
	case stale != "":
		if t.Address == "" {
			return "", fmt.Errorf("hc get %s に address が無い", Name)
		}
		if err := respawn(andon, cwd, t.Address); err != nil {
			return "", err
		}
		return fmt.Sprintf("dispatcher の端末（%s）のその場の再開が止まっていた（%s）ので、片付けて起動し直した", t.Address, stale), nil
	case t.Foreground == nil:
		return "", fmt.Errorf("%w（%s は %v 待っても前に出ているものが取れない）", ErrUnsure, t.Address, wait)
	case IsDispatcher(t.Foreground.Argv):
		space, tab, err := place(cwd)
		if err != nil || t.Labels["herdr.space"] == space && t.Labels["herdr.tab"] == tab {
			return "", nil // 一覧できない間は、合わないと決めずに今の置き場のままにする
		}
		if t.Address == "" {
			return "", fmt.Errorf("hc get %s に address が無い", Name)
		}
		if _, err := os.Stat(PassLock()); errors.Is(err, fs.ErrNotExist) {
			return "", fmt.Errorf("%w（%s の置き場は %s・%s、今の kanban の数では %s・%s）", ErrOldDispatcher, t.Address, t.Labels["herdr.space"], t.Labels["herdr.tab"], space, tab)
		}
		unpass, err := flock.TryLock(PassLock())
		if errors.Is(err, flock.ErrBusy) && waiting != nil {
			waiting()
			unpass, err = flock.Lock(PassLock())
		}
		if errors.Is(err, flock.ErrBusy) {
			return "", nil
		} else if err != nil {
			return "", err
		}
		defer unpass()
		if err := respawn(andon, cwd, t.Address); err != nil {
			return "", err
		}
		return fmt.Sprintf("dispatcher の端末（%s）の置き場が今の kanban の数に合っていなかったので、%s・%s に起動し直した", t.Address, space, tab), nil
	case !spawn.BareShell(t.Foreground.Argv) && (len(t.Foreground.Argv) != 0 || !shells[t.Foreground.Name]):
		return "", fmt.Errorf("dispatcher の端末の前に %s が出ている（andon dispatcher run でも、引数の無いシェルでも、再開の途中でもない。触らない）", strings.Join(append([]string{t.Foreground.Name}, t.Foreground.Argv...), " "))
	case t.Address == "":
		return "", fmt.Errorf("hc get %s に address が無い", Name)
	}
	if err := respawn(andon, cwd, t.Address); err != nil {
		return "", err
	}
	return fmt.Sprintf("dispatcher の端末（%s）の中身がシェルに替わっていたので、片付けて起動し直した", t.Address), nil
}

var hostName = os.Hostname

var nonSlug = regexp.MustCompile(`[^a-z0-9]+`)

// Place は dispatcher の置き場（herdr.space・herdr.tab のラベルの値）。ws はセルの repo。
// kanban（ws/projects/*/kanban/config.yaml）が1つなら、その指揮側の Space andon-<slug>。
// それ以外（2つ以上。無いときも）はセルの名前の Space andon-<セルの slug>-plant。tab は andon-<slug またはセルの slug>-dispatcher。
// 名前は Andon の App の mod が付ける（ADR-0002 決めたこと 21）。
// kanban の置き場を一覧できなければ、新しく起動する端末のためにセルの名前の置き場を返す。今の端末を動かすかは place の誤りで決める。
func Place(ws string) (space, tab string) {
	space, tab, _ = place(ws) //nolint:errcheck // 起動する端末には置き場が要るので、一覧できなくてもセルの名前の置き場で起動する
	return space, tab
}

// place は Place と同じ置き場と、kanban の置き場を一覧できなかった誤り（数が分からないので、1つと決めない）。
func place(ws string) (space, tab string, err error) {
	cfgs, err := fsglob.Glob(filepath.Join(ws, "projects", "*", "kanban", "config.yaml"))
	if err == nil && len(cfgs) == 1 {
		slug := filepath.Base(filepath.Dir(filepath.Dir(cfgs[0])))
		return "andon-" + slug, "andon-" + slug + "-dispatcher", nil
	}
	h, _ := hostName() //nolint:errcheck // 取れなければ空で、すぐ下で plant の名前にする
	plant := strings.Trim(nonSlug.ReplaceAllString(strings.ToLower(h), "-"), "-")
	if plant == "" {
		plant = "plant"
	}
	return "andon-" + plant + "-plant", "andon-" + plant + "-dispatcher", err
}

// respawn は dispatcher の端末 addr を片付けて（keep を外して kill・rm。hc kill は終わるまで待つ）、起動し直す。
// 名前で引くと片付けた端末（finished）に当たりうるので、address で打つ。
func respawn(andon, cwd, addr string) error {
	for _, args := range [][]string{{"keep", addr, "--off"}, {"kill", addr}, {"rm", addr}} {
		if out, err := hcRun(args...); err != nil {
			return fmt.Errorf("hc %s: %v: %s", strings.Join(args, " "), err, strings.TrimSpace(out))
		}
	}
	return runDispatcher(andon, cwd)
}

func runDispatcher(andon, cwd string) error {
	space, tab := Place(cwd)
	out, err := hcRun("run", "--bg", "--no-parent", "--no-notify", "--keep",
		"--name", Name, "--label", "role="+Name, "--label", "herdr.space="+space, "--label", "herdr.tab="+tab,
		"--cwd", cwd, "--", andon, "dispatcher", "run")
	if err != nil {
		return fmt.Errorf("hc run: %v: %s", err, strings.TrimSpace(out))
	}
	return nil
}

func getDispatcher() (*dispatcherTerm, bool, error) {
	cmd := exec.Command("hc", "get", Name, "--json")
	cmd.Env = withoutTerminal()
	var errb bytes.Buffer
	cmd.Stderr = &errb
	out, err := cmd.Output()
	if err != nil {
		var e struct {
			Error struct {
				Kind string `json:"kind"`
			} `json:"error"`
		}
		if json.Unmarshal(bytes.TrimSpace(errb.Bytes()), &e) == nil && e.Error.Kind == "not_found" {
			return nil, true, nil
		}
		return nil, false, fmt.Errorf("hc get %s: %v %s", Name, err, strings.TrimSpace(errb.String()))
	}
	var t dispatcherTerm
	if json.Unmarshal(out, &t) != nil || t.State == "" {
		return nil, false, fmt.Errorf("hc get %s の形が読めない", Name)
	}
	if t.State != "live" {
		return nil, true, nil
	}
	return &t, false, nil
}

func hcRun(args ...string) (string, error) {
	cmd := exec.Command("hc", args...)
	cmd.Env = withoutTerminal()
	out, err := cmd.CombinedOutput()
	return string(out), err
}

func ensureLock() (func(), error) {
	path := filepath.Join(filepath.Dir(StatePath("x")), ".terminal.lock")
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return nil, err
	}
	f, err := os.OpenFile(path, os.O_CREATE|os.O_RDWR, 0o644)
	if err != nil {
		return nil, err
	}
	if err := syscall.Flock(int(f.Fd()), syscall.LOCK_EX|syscall.LOCK_NB); err != nil {
		f.Close() //nolint:errcheck // 先の失敗を返すので、片付けの失敗は見ない
		if errors.Is(err, syscall.EWOULDBLOCK) {
			return nil, ErrBusy
		}
		return nil, fmt.Errorf("lock が取れない: %v", err)
	}
	return func() { syscall.Flock(int(f.Fd()), syscall.LOCK_UN); f.Close() }, nil //nolint:errcheck // lock は Close でも外れる
}

// 再開の合図の口。検査が差し替える。
var (
	armPid  = os.Getpid
	armHead = resumeHead
)

// armResume は、常駐の dispatcher が自分の pid で再開の合図を出す（ADR-0082 決めたこと 4）。Main が、セルに 1 本の鍵
// （SingletonLock）を取ったあとに呼ぶ。--once の回は呼ばない。自分の端末（HC_TERMINAL_ID）のラベルが role=dispatcher の
// ときだけ出す（オーナーがほかの端末で手で打った回は出さない）。再開の command は <andon> dispatcher run（--project を
// 付けて起動した回はそれも）、作業フォルダはセルの repo。dispatcher は端末の最初のプロセスなので、herdr-core が端末を
// 戻したときも同じ道でここを通り、合図を出し直す。出せなくても見回りは止めない（受け皿の Ensure が戻す。決めたこと 2）。
// 出したかを返す（検査が見る）。
func armResume(only string, stderr io.Writer) bool {
	addr := os.Getenv("HC_TERMINAL_ID")
	if addr == "" || os.Getenv(spawn.ResumeKeyEnv) == "" {
		return false
	}
	t, err := hcGet(addr)
	if err != nil || t.Labels["role"] != Name {
		return false
	}
	argv := []string{armHead(), "dispatcher", "run"}
	if only != "" {
		argv = append(argv, "--project", only)
	}
	if err := spawn.ArmResume(armPid(), argv, delegate.Workspace()); err != nil {
		fmt.Fprintf(stderr, "andon dispatcher: 再開の合図を出せなかった（端末を失ったら、今までどおり boot とフックが起動し直す）: %v\n", err)
		return false
	}
	return true
}

// ResumeHead は再開の command の頭（resumeHead）。andon terminal arm と andon terminal resume も同じ頭で合図を出す（ADR-0082 決めたこと 3）。
func ResumeHead() string { return resumeHead() }

// resumeHead は再開の command の頭。端末を起動したときの andon の絶対パス（runDispatcher が渡した argv[0]）を使う。
// os.Executable は symlink を辿ったパスか、パッケージを入れ替えたあとは消えたファイルを指しうるので、argv[0] が
// andon の絶対パスでないときだけ使う。
func resumeHead() string {
	if a := os.Args[0]; filepath.IsAbs(a) && otel.IsAndon(a) {
		return a
	}
	if self, err := os.Executable(); err == nil {
		return self
	}
	return os.Args[0]
}
