package task

import (
	"fmt"
	"io"
	"os"
	"strings"
	"time"

	"andon/internal/ledger"
)

const (
	exitFail  = 1
	exitUsage = 2
)

const (
	CreateUsage = "usage: andon task create \"<してほしいこと>\" --only-owner \"<理由>\" (--batch <名前> [--see] | --now | --later \"<理由>\" --until <YYYY-MM-DD>)\n" +
		"         [--from <出どころ>] [--key <出どころの鍵>] [--steps <手順の正>] [--check <確かめ>] [--due <期限の目安>]\n" +
		"オーナーの手作業（who: person と印 only_owner を持つ課題）を 1 本作る。依頼書は、してほしいこと・オーナーにしかできない理由・\n" +
		"出どころ・期限の目安・手順の正・済んだかの確かめ・済んだら Chief of Staff に言うこと、の順に command が書く。\n" +
		"--batch は、名前の置いてある束に 1 行足す（無ければ作る。rebuild はセルを作り直したあとに呼ぶ束）。--see は「見る」の行。\n" +
		"同じ出どころの鍵（--key。省くと「<出どころ>: <してほしいこと>」か、出どころも無ければしてほしいことの文）の行が、片付いていない束で開いていれば足さない。<束>#<行の番号> を出す。\n" +
		"束でないときは --now（呼ぶ）か --later と --until（置いておく理由と呼び戻す日）のどちらかを必ず付け、足した課題の id を出す。\n" +
		"--batch と --later は Chief of Staff の端末だけが打てる。どれかに当たれば理由を 1 行出し、何も足さない。\n"
	CallUsage = "usage: andon task call <束> [--carry <番号,…>]\n" +
		"束の置いておく印を外して呼ぶ行にする。--carry の行は、同じ名前の置いてある束（無ければ作る）へ持ち越す\n" +
		"（足した日時と出どころの鍵は変えない）。Chief of Staff の端末だけが打てる。打ち直すと続きから進む。\n"
	CloseUsage = "usage: andon task close <束> [<番号,…>] [--bad <番号,…>]\n" +
		"束の行を済みにする（--bad はおかしかった行）。開いている行の数を出す。課題を閉じるのは Chief of Staff の kanban done。\n"
)

// now は検査が差し替える。
var now = time.Now

func refuse(stderr io.Writer, leaf, why string) int {
	fmt.Fprintf(stderr, "andon task %s: %s\n", leaf, why)
	return exitUsage
}

func failed(stderr io.Writer, leaf string, err error) int {
	fmt.Fprintf(stderr, "andon task %s: %v\n", leaf, err)
	return exitFail
}

// chiefOfStaff は、打った端末が Chief of Staff の端末かを確かめる（置いておく印を書く葉。ADR-0062 決めたこと 10 の細部）。
func chiefOfStaff(l *ledger.Ledger, what string) error {
	if cos, me := l.ChiefOfStaff(), os.Getenv("HC_TERMINAL_ID"); cos == "" || me != cos {
		return fmt.Errorf("%sを打てるのは Chief of Staff の端末だけ（config.yaml の chief_of_staff: %q・HC_TERMINAL_ID: %q）", what, cos, me)
	}
	return nil
}

// valueFlags は値を取る旗。
var valueFlags = map[string]bool{"--only-owner": true, "--batch": true, "--later": true, "--until": true, "--from": true,
	"--key": true, "--steps": true, "--check": true, "--due": true, "--carry": true, "--bad": true}

// parse は旗と語に分ける。値を取る旗の値が旗の形なら、値の書き忘れとして断る。同じ旗が 2 つあれば断る。-- のあとは語。
func parse(args []string, bools map[string]bool) (map[string]string, []string, error) {
	flags := map[string]string{}
	var words []string
	for i := 0; i < len(args); i++ {
		a := args[i]
		switch {
		case a == "--":
			words = append(words, args[i+1:]...)
			return flags, words, nil
		case bools[a]:
			if _, dup := flags[a]; dup {
				return nil, nil, fmt.Errorf("%s が 2 つある", a)
			}
			flags[a] = ""
		case valueFlags[a]:
			if i+1 >= len(args) || strings.HasPrefix(args[i+1], "--") {
				return nil, nil, fmt.Errorf("%s の値が無い", a)
			}
			if _, dup := flags[a]; dup {
				return nil, nil, fmt.Errorf("%s が 2 つある", a)
			}
			flags[a] = args[i+1]
			i++
		case strings.HasPrefix(a, "--"):
			return nil, nil, fmt.Errorf("知らない旗 %s", a)
		default:
			words = append(words, a)
		}
	}
	return flags, words, nil
}

// CreateMain は andon task create。
func CreateMain(args []string, _ io.Reader, stdout, stderr io.Writer) int {
	flags, words, err := parse(args, map[string]bool{"--see": true, "--now": true})
	if err != nil {
		return refuse(stderr, "create", err.Error())
	}
	if len(words) != 1 {
		fmt.Fprint(stderr, CreateUsage)
		return exitUsage
	}
	_, now0 := flags["--now"]
	_, later := flags["--later"]
	_, see := flags["--see"]
	w := Work{Text: words[0], OnlyOwner: flags["--only-owner"], From: flags["--from"], Key: flags["--key"], Steps: flags["--steps"],
		Check: flags["--check"], Due: flags["--due"], See: see, Batch: flags["--batch"],
		Mark: ledger.Mark{Later: flags["--later"], Until: flags["--until"]}}
	_, batch := flags["--batch"]
	_, until := flags["--until"]
	switch {
	case batch && (now0 || later || until):
		return refuse(stderr, "create", "--batch の行に --now・--later・--until は付けない（束が置いておく）")
	case until && !later:
		return refuse(stderr, "create", "--until は --later と一緒のときだけ付ける")
	case !batch && now0 == later:
		return refuse(stderr, "create", "束でない手作業は、呼ぶか置いておくかを言い切る: --now か --later \"<理由>\" --until <YYYY-MM-DD> のどちらか 1 つを付ける")
	}
	if err := w.Validate(); err != nil {
		return refuse(stderr, "create", err.Error())
	}
	l, err := ledger.Open()
	if err != nil {
		return failed(stderr, "create", err)
	}
	if w.WritesMark() {
		what := "--later"
		if batch {
			what = "--batch"
		}
		if err := chiefOfStaff(l, what+" "); err != nil {
			return failed(stderr, "create", err)
		}
	}
	r, err := Create(l, w, now(), true)
	if err != nil {
		return failed(stderr, "create", err)
	}
	switch {
	case batch && !r.Added:
		fmt.Fprintf(stderr, "andon task create: 同じ出どころの鍵の行が %s#%d にもうある（足さなかった）\n", r.ID, r.N)
	case batch && r.Made:
		fmt.Fprintf(stderr, "andon task create: 置いてある束が無かったので %s を作った\n", r.ID)
	case !batch && !r.Added:
		fmt.Fprintf(stderr, "andon task create: 同じタイトルの手作業 %s がもうある（足さなかった）\n", r.ID)
	}
	if batch {
		fmt.Fprintf(stdout, "%s#%d\n", r.ID, r.N)
	} else {
		fmt.Fprintln(stdout, r.ID)
	}
	return 0
}

// CallMain は andon task call。
func CallMain(args []string, _ io.Reader, stdout, stderr io.Writer) int {
	flags, words, err := parse(args, nil)
	if err != nil {
		return refuse(stderr, "call", err.Error())
	}
	if len(words) != 1 || len(flags) > 1 || (len(flags) == 1 && !has(flags, "--carry")) {
		fmt.Fprint(stderr, CallUsage)
		return exitUsage
	}
	var carry []int
	if has(flags, "--carry") {
		if carry, err = Numbers(flags["--carry"]); err != nil {
			return refuse(stderr, "call", err.Error())
		}
	}
	id := ledger.CanonID(words[0])
	l, err := ledger.Open()
	if err != nil {
		return failed(stderr, "call", err)
	}
	if err := chiefOfStaff(l, "andon task call "); err != nil {
		return failed(stderr, "call", err)
	}
	to, err := Call(l, id, carry, now())
	if err != nil {
		return failed(stderr, "call", err)
	}
	if to != "" {
		fmt.Fprintf(stdout, "%s を呼んだ。持ち越した先: %s\n", id, to)
	} else {
		fmt.Fprintf(stdout, "%s を呼んだ\n", id)
	}
	return 0
}

func has(m map[string]string, k string) bool { _, ok := m[k]; return ok }

// CloseMain は andon task close。
func CloseMain(args []string, _ io.Reader, stdout, stderr io.Writer) int {
	flags, words, err := parse(args, nil)
	if err != nil {
		return refuse(stderr, "close", err.Error())
	}
	if len(words) < 1 || len(words) > 2 || len(flags) > 1 || (len(flags) == 1 && !has(flags, "--bad")) || (len(words) == 1 && len(flags) == 0) {
		fmt.Fprint(stderr, CloseUsage)
		return exitUsage
	}
	var ok, bad []int
	if len(words) == 2 {
		if ok, err = Numbers(words[1]); err != nil {
			return refuse(stderr, "close", err.Error())
		}
	}
	if has(flags, "--bad") {
		if bad, err = Numbers(flags["--bad"]); err != nil {
			return refuse(stderr, "close", err.Error())
		}
	}
	id := ledger.CanonID(words[0])
	l, err := ledger.Open()
	if err != nil {
		return failed(stderr, "close", err)
	}
	left, err := Close(l, id, ok, bad, now())
	if err != nil {
		return failed(stderr, "close", err)
	}
	fmt.Fprintf(stdout, "残りの行: %d\n", left)
	return 0
}
