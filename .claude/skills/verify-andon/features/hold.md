# PR を止める

Chief of Staff は、別の問い（理由の課題）の答えが出るまで課題の PR をマージさせたくないとき、`andon issue hold <id> <理由の課題>` で止める。止めると予約キー `hold` に理由の課題が入り、gate が今の commit を渡していれば PR の印 `andon/gate` が黄（「メンテナーの確認を待っています」）になる。止めている間は gate が回らず、dispatcher はマージしない（gate のあとに止めたら、その判定を捨てる）。担当が `hold` を消しても止めは外れず、外すのは Chief of Staff の `andon issue unhold <id>` だけ。

## 細かい機能

- `hd-refuse` 理由の課題が自分自身か片付いた課題なら、何も書かずに断る。見る道: 検証の担当だけ。
  - 見るファイル: `internal/issue/hold.go`
- `hd-hold` `hold` に理由の課題が Chief of Staff の端末の行で残り、渡している commit に黄の印を書いてから返る。見る道: 検証の担当だけ。
  - 見るファイル: `internal/issue/hold.go`、`internal/gate/mark.go`、`internal/ledger/ledger.go`
- `hd-gate-wait` 止めている課題の gate は GitHub を読まずに wait（終了コード 5）を返し、記録を書かない。見る道: 検証の担当だけ。
  - 見るファイル: `internal/gate/gate.go`
- `hd-worker` 担当（課題の `agent` の端末）が `hold` を消しても、止めたままと読む。見る道: 検証の担当だけ。
  - 見るファイル: `internal/ledger/ledger.go`
- `hd-unhold` Chief of Staff が外すと `hold` が消え、印は書かない。外したあとは「止めていない」と返す。見る道: 検証の担当だけ。
  - 見るファイル: `internal/issue/hold.go`
  - 照らす条件 1: `internal/issue/hold.go` の `unhold`。止めている課題の `hold` を消し、「止めを外した（理由の課題 <id>）」を出す
- `hd-dispatch-hold` `merge: auto` の課題を gate の前に止めると、dispatcher の巡は gate を回さず、マージもしない。見る道: 検証の担当だけ。
  - 見るファイル: `internal/dispatcher/hold.go`、`internal/issue/merge.go`
- `hd-dispatch-release` 止めを外すと、次の巡で gate が回り、approve で dispatcher がマージする（`hd-dispatch-hold` の対照）。見る道: 検証の担当だけ。
  - 見るファイル: `internal/issue/merge.go`
- `hd-dispatch-discard` gate が approve を決めたあとに止めると、次の巡で dispatcher が判定を捨て、`merge: auto` に変えてもマージしない。見る道: 検証の担当だけ。
  - 見るファイル: `internal/dispatcher/hold.go`、`internal/issue/settle.go`
- `hd-dispatch-behind` 積んだ課題を止めて外したあとの巡で、gate が判定できずに記録の無い `behind` を決めると、次の巡からは判定を捨てず、gate を回し直さず、`behind` を知らせ直さない。同じ head の gate の記録が読めなくても、止めより前の時刻で残っていても同じ。今より後の `polled` は読まない。見る道: 検証の担当だけ。
  - 見るファイル: `internal/issue/merge.go`
  - 照らす条件 1: `internal/issue/merge.go` の `heldAfterDecision`。同じ head の gate の記録が無ければ、判定の時刻を merge の記録の `polled` で読み、`polled` より前の止めでは判定を捨てない
  - 照らす条件 2: `internal/issue/merge.go` の `heldAfterDecision`。同じ head の gate の記録が読めなければ、判定の時刻を merge の記録の `polled` で読む
  - 照らす条件 3: `internal/issue/merge.go` の `heldAfterDecision`。同じ head の gate の記録の `at` が `polled` より前なら、判定の時刻を `polled` で読む（遅いほう）
  - 照らす条件 4: `internal/issue/merge.go` の `heldAfterDecision`。`polled` が今より後なら読まず、判定の時刻を gate の記録の `at` で読む
- `hd-dispatch-deep` 端末の外で書いた答え（オーナーのペイン）でも、問いの置き場が kanban の CLI と同じく alias なしで 32 段より深い `questions.yaml` なら、dispatcher は答えを知らせず（通知 `answered` を積まず）、2 巡目に「<課題> の questions.yaml が読めない（答え <n> を知らせない）」とログに出す。見る道: 検証の担当だけ。
  - 見るファイル: `internal/ledger/yamlcap.go`、`internal/dispatcher/pickup.go`
  - 照らす条件 1: `internal/dispatcher/pickup.go` の `answered`。上限より深い `questions.yaml` の答えは、知らせずに読めないとログに出す

## 辿り着き方（利用者から）

- Chief of Staff が、オーナーに待つよう頼む前に `andon issue hold <id> <理由の課題>` を打つ（Chief of Staff の手引き `package/skills/chief-of-staff/playbooks/gate.md` の「PR を止める」）。
- 答えが出て担当が直したあと、Chief of Staff が `andon issue unhold <id>` を打つ。
- 理由の課題が done になると、dispatcher が止めている課題ごとに通知 `hold` を Chief of Staff へ届ける（外し忘れの知らせ）。

## 動かし方

前提:

- `scripts/doctor.sh` が終了コード 0。

- **通しで動かす。** `andon issue record <自分の課題> -- bash .claude/skills/verify-andon/scripts/drive.sh hold <検証する commit>` を打つ。切り離した kanban に、担当の端末 `tw` が `kanban start` で受け持って `andon issue report --pr` で報告した課題と、理由の課題・片付いた課題を作り、Chief of Staff の端末 `tc` として止めて外す。偽の `gh` は、PR を読む `gh pr view`（印 `andon/gate` が緑の PR を返す）と、印を書く `gh api -X POST …/statuses/<sha>` だけを知る。
- **断られる。** `hd-refuse` の行が2つ出る。自分自身と片付いた課題を理由に渡した `andon issue hold` が終了コード 1 で理由1行を返し、`hold` が空のままで、`ok   hd-refuse` が2行見えれば動いた。
- **止める。** `hd-hold` の行に `andon issue hold` の出力（「PR の印を黄にした」）、`kanban show` の `hold`、偽の `gh` への2つの呼び出し（`state=pending` と説明文「メンテナーの確認を待っています」）が出る。`ok   hd-hold` が見えれば動いた。
- **gate が待つ。** `hd-gate-wait` の行に `andon issue gate` の終了コード 5 と、理由の課題を名指す `{"decision":"wait",…}` が出る。`ok   hd-gate-wait` が見えれば、GitHub を読まず記録も書いていない。
- **担当が消しても止まる。** `hd-worker` の行の前に、担当 `tw` が `kanban set <id> hold=` を打った終了コードと今の `hold` が出る。道は、担当が消せた（`hold` が空で、最後に変えた行が `terminal:tw`）ことを確かめてから `andon issue gate` を打つ。gate がまた wait を返し、`ok   hd-worker` が見えれば動いた。
- **外す。** `hd-unhold` の行に `andon issue unhold` の出力（「止めを外した（理由の課題 …）」）と、もう一度外したときの「止めていない」が出る。`ok   hd-unhold` が2行見え、最後の `log.jsonl` の行で `hold` を最後に変えたのが `terminal:tc` なら動いた。
- **dispatcher の巡で確かめる。** 続けて、偽のセルの repo（オーナーが条件表と委譲 preset work を commit したもの）のプロジェクト `hd` で、本物の `andon dispatcher run --once --project hd` を回す。課題は担当が文書1行の PR で `andon issue submit` まで進めたもの（レベル A）。偽の `gh` の `gh pr merge` は記録だけしてマージ済みにする。
  - `hd-dispatch-hold`: `merge: auto` の課題を止めてから回す。巡の出力と偽の `gh` への呼び出しが出る。gate の記録が無く、`gh pr merge` が呼ばれず、課題が review のままで、`ok   hd-dispatch-hold` が見えれば動いた。
  - `hd-dispatch-release`: 止めを外してまた回す。dispatcher の「PR … をマージした」の行・`gh pr merge … --match-head-commit <sha>`・gate の記録（`approve`・レベル A）が出て、`ok   hd-dispatch-release` が見えれば、止めがマージを止めていた。
  - `hd-dispatch-discard`: `merge: person` の課題で gate に approve を決めさせてから止め、`merge: auto` に書き換えて回す。dispatcher の「… は gate の判定（approve）のあとに止められた。判定を捨てて gate の問いを閉じる」の行が出て、`gh pr merge` が呼ばれず、`ok   hd-dispatch-discard` が見えれば動いた。
  - `hd-dispatch-behind`: Chief of Staff が課題を、branch の無い前の課題の上に積み（`stacked_on`・`stacked_base`）、巡より 1 分前の時刻（`DECK_NOW`）で止めて外してから 2 巡回す。1 巡目に「… の gate が判定できない」の行と、dispatcher の控えの記録の無い `behind` の通知 1 件が出る。2 巡目にその行も「… は gate の判定（behind）のあとに止められた」の行も出ず、通知が 0 件になる。続けて、報告の commit の gate の記録として、3 巡目の前に読めない記録を、4 巡目の前に止めより前の時刻の approve の記録を置いて回し、どちらの巡も同じに出る。5 巡目の前に merge の記録の `polled` を 2999 年に書き換えて回すと、「… は gate の判定（behind）のあとに止められた」と「… の gate が判定できない」の行と通知 1 件が出る（止めより前の記録の時刻で読んで捨てる）。`ok   hd-dispatch-behind` が4行見えれば動いた。
  - `hd-dispatch-deep`: Chief of Staff が課題に問いを出し、端末の外からオーナーとして答えたあと、問いの置き場に 40 段の括弧の値を持つ行 `deep:` を足して 2 巡回す。2 巡目の巡の出力に「<課題> の questions.yaml が読めない（答え 1 を知らせない）」の行が出て、どちらの巡のあとも控えにその課題の通知 `answered` が無く、`ok   hd-dispatch-deep` が見えれば動いた。
- **片付く。** 最後に `ok   片付けた` が出る。

## 変えたら動かすパス

- `internal/issue/hold.go`
- `internal/dispatcher/hold.go`
- `internal/gate/gate.go`
- `internal/gate/mark.go`
- `internal/ledger/ledger.go`
- `internal/issue/merge.go`
- `internal/issue/settle.go`
- `internal/dispatcher/pickup.go`
- `internal/ledger/yamlcap.go`

## 既に見ている検査

- `go test ./internal/dispatcher/` の `TestAnsweredTooDeepQuestions`（深い `questions.yaml` の答えを知らせない）
- `tests/andon-issue.sh`（偽の gh で、hold・unhold・印を書けないとき・渡していない commit・マージ済みの PR・鍵の取り方を見る）
- `tests/andon-gate.sh`（止めている課題の gate が GitHub を読まずに wait を返し、担当が消した止めでも待つこと）
- `tests/andon-dispatcher.sh`（止めている課題をマージせず、理由の課題が済んだら通知 `hold` を積むこと）
- `go test ./internal/ledger/`・`go test ./internal/waiting/`

## 落とし穴

- 止めの読み方は、`hold` を消した端末が課題の `agent` に書かれた端末かで決まる。担当の端末を `agent` にしないで消させると、止めが外れたと読まれ `hd-worker` が落ちる。道は担当に `kanban start` で受け持たせる。
- 担当が `hold` を消せていなければ `FAIL hd-worker: 担当が hold を消せていない` が出る。`hold` の欄が埋まったままだと gate はそれだけで wait を返し、担当が消した止めの読み方を通らないので、ok にしない。
- 担当が消した行と Chief of Staff が外した行は、どちらも `log.jsonl` に `"hold":null` で残る。外したかは値でなく、最後に変えた行の `by` で読む。
- 印を書くのは、gate が今の commit を渡しているとき（印が緑か、この回の gate の判定が approve・needs_human）だけ。偽の PR の印を緑にしないと、`andon issue hold` は「まだ渡していないので印は書かない」と返し、`hd-hold` が落ちる。
- 検証の担当は、セルの本物の課題に `andon issue hold`・`unhold`・`andon issue gate` を打たない。本物の PR の印と、Chief of Staff の止めを書き換える。
- dispatcher は、Chief of Staff の端末の形（`hc get <address> --json` の address と state）を読めなければ、その kanban を回さずに 0 で終わる。回さなかった巡では gate もマージも起きないので、`hd-dispatch-hold` は「この巡はこの kanban を回さない」の行が無いことも確かめる。`hd-dispatch-release` が落ちたら、まずこの行を探す。
- dispatcher がマージするのは、gate を回したその巡の中だけ。approve のまま残った判定は、`merge` を後から `auto` に書き換えても、head が動かなければマージに使われない。`hd-dispatch-discard` が見るのは、止めたあとに判定を捨てることと、マージしないこと。
- 担当の worktree の branch は、PR の branch（偽の `view.json` の `headRefName`）と同じ名前にする。違うと gate は fix を返し、`hd-dispatch-release` が落ちる。
- `andon dispatcher run --once` を打つのは、`ANDON_WORKSPACE`・HOME・状態の置き場を一時へ向けた切り離しの中だけ。セルの本物で打たない（本物の dispatcher の見回りと鍵に割り込む）。
- 止めている PR がオーナー待ちの一覧でマージの依頼に出ないこと、理由の課題が済んだときの通知 `hold` は、この道では見ない。前者は `go test ./internal/waiting/`、後者は `tests/andon-dispatcher.sh` が見ている。本物の通知は、`features/dispatcher-news.md` の `dn-delivered` の行に `<id> hold` が出るかで読む。
