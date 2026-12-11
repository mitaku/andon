# dispatcher の通知

dispatcher は kanban と端末を見回り、報告・問い・gate・マージなどを通知にして Chief of Staff へ届ける。届けるのは Chief of Staff のフック（drain）で、届けた通知は `~/.local/state/andon/dispatcher/<slug>.delivered.jsonl` に、記録だけと決めた通知は `<slug>.recorded.jsonl` に1行ずつ残る。

## 細かい機能

- `dn-live` dispatcher が当てた andon（`/opt/andon/bin/andon dispatcher run`）で、当てたあとに起動して live。見る道: 検証の担当だけ。
  - 見るファイル: `internal/dispatcher/dispatcher.go`、`internal/dispatcher/state.go`、`internal/dispatcher/terminal.go`、`internal/flock/flock.go`、`internal/dispatcher/otel.go`、`internal/otel/prune.go`、`internal/otel/otel.go`
  - 照らす条件 1: 地図の「dispatcher」。`hc get dispatcher` で端末を読めなければ落ちる
  - 照らす条件 2: 地図の「live」。端末の state が live でなければ落ちる
  - 照らす条件 3: 地図の「当てた andon」。端末の argv の先頭が当てたパッケージの `bin/andon` でなければ落ちる
  - 照らす条件 4: 地図の「`/opt/andon/bin/andon dispatcher run`」。argv の残りが `dispatcher run` でなければ落ちる。名前を変える前の `andon dispatcher` も落ちる
  - 照らす条件 5: 地図の「当てたあとに起動して」。端末を起動した時刻（`created_ms`）が最後に当てた時刻より前なら落ちる
- `dn-delivered` 当てたあとに Chief of Staff へ通知を届けた記録がある。届けた記録が無ければ、`dn-live` が落ちた回も `note` に落ちたと書いて未確認にする。見る道: 検証の担当だけ。
  - 見るファイル: `internal/dispatcher/pickup.go`、`internal/dispatcher/deliver.go`、`internal/dispatcher/delivered.go`、`internal/dispatcher/route.go`、`internal/dispatcher/abandoned.go`、`internal/dispatcher/estimate.go`、`internal/dispatcher/impact.go`、`internal/dispatcher/memory.go`、`internal/issue/impact.go`、`internal/contract/impact.go`、`internal/contract/detail.go`、`schema/notification.schema.json`、`schema/delivered.schema.json`、`process/states/delivery.yaml`、`process/states/estimate.yaml`、`process/states/memory.yaml`
  - 照らす条件 1: 地図の「当てたあとに」。当てる前に届けた通知の記録しか無ければ、ok にせず未確認にする
  - 照らす条件 2: 地図の「Chief of Staff へ通知を届けた記録」。記録だけの通知（`<slug>.recorded.jsonl`）しか無ければ、ok にせず未確認にする
  - 照らす条件 3: 地図の「`dn-live` が落ちた回も `note` に落ちたと書いて未確認にする」。`dn-live` が落ちた回も、届けた通知が無ければ ok にせず、`note dn-delivered` に `dn-live` が落ちたと書く
- `dn-idle` 当てたあとに dispatcher が枠の空きを見て、控え（`<slug>.json` の `idle`）に結果を残した。2回続けて枠が空いていれば、トリアージと振り返りのルーチンを線の上で、`idle_hours` を持つルーチンを時間の上で撃ち、通知 `idle` を届ける。見る道: 検証の担当だけ。
  - 見るファイル: `internal/dispatcher/idle.go`、`internal/dispatcher/retro.go`、`cmd/kanban/routines.go`、`process/states/idle.yaml`
  - 照らす条件 1: 地図の「当てたあとに dispatcher が枠の空きを見て」。控えの見た時刻（`idle.at`）が当てたあとでなければ ok にしない
- `dn-owner-triage` 当てたあとに dispatcher が、タイトルが「トリアージ」で始まり repo を持たない片付いていないオーナーの課題があるあいだに、空きでトリアージのルーチンを撃った（オーナーの課題を片付いていないトリアージに数えない。ADR-0071 決めたこと 3）。kanban の履歴の fired は空き・schedule・手で打った `kanban routine run` の別を持たないので、dispatcher の画面に空きの段がその課題を足した行がある回だけを数える。見る道: 検証の担当だけ。
  - 見るファイル: `internal/dispatcher/idle.go`
  - 照らす条件 1: `internal/triage/unsorted.go` の `IsTriageIssue`。who が person でなく、タイトルの末尾が「（オーナーの判断待ち）」でもない課題は、オーナーの課題に数えない
  - 照らす条件 2: `internal/triage/unsorted.go` の `IsTriageIssue`。repo を持つ課題は数えない
  - 照らす条件 3: `internal/triage/unsorted.go` の `IsTriageIssue`。タイトルが「トリアージ」で始まらない課題は数えない
  - 照らす条件 4: 地図の「片付いていないオーナーの課題があるあいだに」。撃つ前に片付いた課題は数えない
  - 照らす条件 5: 地図の「当てたあとに」。当てる前に撃った回は数えない
  - 照らす条件 6: 地図の「dispatcher の画面に空きの段がその課題を足した行がある回だけ」。画面に空きの段の行が無い回（手で打った回・schedule で撃った回）は数えない
  - 照らす条件 7: 地図の「その課題を足した行」。画面の空きの段の行が別の課題を足した行なら、その回は数えない
- `dn-version` 当てたあとに dispatcher が kanban の `repos` のうちタグを持つ repo を数え、控え（`<slug>.json` の `version`）に repo ごとの数えた時刻・タグ・数・知らせた段を残した。前のタグからの数が線の倍に達した repo には、通知 `version` を届ける。見る道: 検証の担当だけ。
  - 見るファイル: `internal/dispatcher/version.go`、`internal/dispatcher/state.go`、`process/states/version.yaml`
  - 照らす条件 1: 地図の「当てたあとに dispatcher が kanban の `repos` のうちタグを持つ repo を数え」。控えの数えた時刻が当てたあとでなければ ok にしない
- `dn-cpu` 当てたあとに dispatcher が巡の終わりにセルの CPU の使い方を測り、記録（`~/.local/state/andon/cpu/<日>.jsonl`）に前の行からの差を持つ行を足した。その行は課題ごとの和・コマンドの頭ごとの和・上位のプロセスを持つ。見る道: 検証の担当だけ。
  - 見るファイル: `internal/dispatcher/cpu.go`
  - 照らす条件 1: 地図の「当てたあとに」。当てる前に書いた行しか無ければ ok にしない
  - 照らす条件 2: 地図の「前の行からの差を持つ行」。差を出す元の無い行（`baseline`）しか無ければ ok にしない
  - 照らす条件 3: 地図の「課題ごとの和・コマンドの頭ごとの和・上位のプロセスを持つ」。差を持つ行でも、`issues`・`cmds`・`top` のどれかが空なら ok にしない
- `dn-impact-stacked` 当てたあとに課題がマージされたとき、`andon issue impact` の出力で積んだ課題の行に `stacked_on` が出て、通知 `impact` は積んだ課題をぶつかり・重なり・検査の置き場の動きでは載せず、積んだ相手でない課題のマージが依頼書の指すファイルを変えたときだけ載せる（ADR-0067 決めたこと 11）。見る道: 検証の担当だけ。
  - 見るファイル: `internal/issue/impact.go`、`internal/contract/impact.go`、`internal/dispatcher/impact.go`、`package/skills/chief-of-staff/playbooks/finish.md`
  - 手で読む: マージの時点で積んだ課題があったかと、Chief of Staff の画面を読む。手順は動かし方の「積んだ課題の影響を読む」。
- `dn-impact-reserve` 当てたあとに課題がマージされたとき、`andon issue impact` の出力と通知 `impact` の `detail` に `reserve_update`（repo が仕組みの働く repo か。既定の branch の ruleset が base の最新と印 `andon/gate` の両方を求めるときだけ `true`）が出る。ruleset が今のまま（どちらかを求めない）の repo では `false` で、どの行を通知に載せるかは変わらない。`true` の repo では、Chief of Staff が `checks_moved`・`overlap` だけの行で rebase を頼まない（ADR-0068 決めたこと 5）。見る道: 検証の担当だけ。
  - 見るファイル: `internal/issue/impact.go`、`internal/contract/impact.go`、`internal/dispatcher/impact.go`、`schema/notification.schema.json`、`package/skills/chief-of-staff/playbooks/finish.md`
  - 手で読む: GitHub の ruleset と `andon issue impact` の出力を突き合わせる。道は GitHub を読まない。手順は動かし方の「仕組みが働く repo かの事実を読む」。
- `dn-impact-overlap` 当てたあとに、仕組みが働かない repo（`reserve_update` が false か無い）で課題がマージされ、マージの時に `review` だった課題が通知 `impact` にファイルの重なりだけ（`conflict` が false で、`checks_moved` と `brief_refs` が空で、`overlap` が空でない）で載ったとき、Chief of Staff がその課題の担当に rebase を頼まない。見る道: 検証の担当だけ。
  - 見るファイル: `package/skills/chief-of-staff/playbooks/finish.md`
  - 手で読む: `andon issue impact` の出力と Chief of Staff の画面を突き合わせる。手順は動かし方の「重なるだけの課題の扱いを読む」。
- `dn-impact-files` 当てたあとに課題がマージされたとき、`andon issue impact` の出力の `files[]` が、PR の REST の一覧（`gh api --paginate repos/<owner>/<repo>/pulls/<n>/files`）の `filename` と `previous_filename` の和と同じ（100 件で切らず、rename の元も入る）。見る道: 検証の担当だけ。
  - 見るファイル: `internal/issue/impact.go`、`internal/contract/impact.go`
  - 手で読む: GitHub の PR のファイルの一覧と `andon issue impact` の出力を突き合わせる。道は GitHub を読まない。手順は動かし方の「マージした PR のファイルの一覧を読む」。
- `dn-corrections` 当てたあとに片付いた課題の手直しの記録（`library/corrections.json`）を、当てた dispatcher が書いた。見る道: 検証の担当だけ。
  - 見るファイル: `internal/dispatcher/corrections.go`、`internal/dispatcher/outcome.go`、`process/states/aftermath.yaml`
  - 照らす条件 1: `internal/dispatcher/corrections.go` の `machineDecided`。問いの印 `decidedBy` が `machine` の答えは、手直しの記録に載らない
  - 照らす条件 2: `internal/dispatcher/corrections.go` の `Corrections`。印が `owner` の gate の問いの答えは、文の形に依らず `override` に載る
- `dn-signal` 当てたあとの通知 signal に、記録にあるときだけ失敗が始まった commit（`release`、40 桁）が載った。見る道: 検証の担当だけ。
  - 見るファイル: `internal/dispatcher/signals.go`、`internal/signal/signal.go`、`internal/signal/cmd.go`、`internal/signal/echo_linux.go`、`process/states/signal.yaml`
- `dn-turn` 届いた通知を Chief of Staff が `<news>` として読み、オーナーへ返すか ack した。見る道: Chief of Staff が試しの課題を起動し、検証の担当が画面を読む。
  - 見るファイル: `internal/dispatcher/news.go`、`internal/dispatcher/ack.go`、`package/hooks/stop`、`package/skills/chief-of-staff/playbooks/watch.md`、`package/skills/chief-of-staff/playbooks/finish.md`、`package/skills/chief-of-staff/SKILL.md`
- `dn-ready-report` Chief of Staff が `kanban set <id> deliverable=report` を書いて起動した課題（当てたあとの検証・点検の課題）の依頼書の `## Settings` の写しが `Deliverable: report` のままで、その課題を待つ課題が引き取れるようになったとき、Chief of Staff に届く `<id> ready` の行に「待つ相手 … がやめになった」が付かない（ADR-0066 受け入れ条件 10）。見る道: オーナーが見る。
  - 見るファイル: `internal/dispatcher/abandoned.go`、`internal/dispatcher/dispatcher.go`、`internal/ledger/ledger.go`、`schema/issue-keys.schema.json`
- `dn-queue-stalled` 当てたあと、仕組みが働く repo で予約した PR の列が止まったとき、Chief of Staff が手引きのとおり動いた。通知 `gate: approve` の理由に、既定の branch の先頭で必須の checks が落ちていて列が止まっている旨があれば、マージを頼み直さず、落ちた run の回し直しをオーナーに頼むか、直す課題を切る。dispatcher が止まっている間は、予約した PR を 1 本ずつ、オーナーに「Update branch」を頼んでから `andon issue gate <id>` を手で打つ（`package/skills/chief-of-staff/playbooks/gate.md` の「予約した PR が進まないとき」。ADR-0068 決めたこと 14）。見る道: Chief of Staff が試しの課題を起動し、検証の担当が画面を読む。
  - 見るファイル: `package/skills/chief-of-staff/playbooks/gate.md`、`package/skills/chief-of-staff/playbooks/watch.md`、`package/skills/chief-of-staff/SKILL.md`
- `dn-reserve-ask` 当てたあと、Chief of Staff がオーナーにマージを頼む返事で、gate の記録に `reserve_update: true` がある課題には、PR が main より遅れていれば予約のボタン（Enable auto-merge）を押せば足りると書き添え、担当に rebase を頼まない。`reserve_update` の無い課題には予約を勧めない（`package/skills/chief-of-staff/playbooks/gate.md` の「`needs_human` のとき」の 3。ADR-0068 決めたこと 2・5）。見る道: Chief of Staff が試しの課題を起動し、検証の担当が画面を読む。
  - 見るファイル: `package/skills/chief-of-staff/playbooks/gate.md`

## 辿り着き方（利用者から）

- 担当が `andon issue report`・`ask`・`submit` を打つと、次の見回りで通知になる。
- Chief of Staff の turn の終わり（Stop）とオーナーの送信（UserPromptSubmit）で、待ちの通知が届く。
- 担当の課題が片付く（`andon issue finish`・Chief of Staff の `kanban done`）と、次の見回りで dispatcher がその課題の手直しの記録を1回だけ書く。
- 枠が空いたまま、最初の見回りで数え、`idle_minutes`（既定 15 分）あとの2回目の見回りでも空いていると、dispatcher がルーチンを撃ち、通知 `idle` を積む。誰も打たない。

## 動かし方

前提:

- `scripts/doctor.sh` が終了コード 0。
- 当てた時刻より後に、Chief of Staff へ届けた通知が1件以上ある。無ければ `dn-live` だけを確かめて終了コード 3（`dn-delivered` は未確認）。記録だけの通知は届けた証拠にしない。

- **通しで動かす。** `andon issue record <自分の課題> -- bash .claude/skills/verify-andon/scripts/drive.sh dispatcher-news <検証する commit>` を打つ。`hc get dispatcher --json` と控えの置き場を読むだけ。
- **常駐を読む。** `dn-live` の行に dispatcher の `state`・`argv`・`created_ms` が出る。`argv` が当てた andon の `dispatcher run` で、`ok   dn-live` が見えれば動いた。`argv` が名前を変える前の `dispatcher` なら、当てる前のバージョンが起動した dispatcher が残っている。
- **届けたものを読む。** `dn-delivered` の行に、当てたあとに届けた通知（課題と種類）と記録だけの通知が出る。`ok   dn-delivered` が見えれば動いた。
- **枠の空きを見たかを読む。** `dn-idle` の行に、控えの `idle`（見た時刻・枠が空いていたか・起動できる課題の数・知らせた id）と、当てたあとに届けた通知 `idle` の `detail` が出る。`ok   dn-idle` が見えれば、当てたあとに枠の空きを見た。撃ったルーチンは `kanban routine list` の `last` でも読める。控えが無ければ `note dn-idle` が出て、dn-idle は未確認になる（終了コードは変えない）。続く行に、空きで撃てるルーチン（トリアージ・振り返りと `idle_hours` を持つもの）ごとに `idle_hours`・`paused`・片付いていない課題・検証する間に足した課題が出る。片付いていない課題は dispatcher と同じに数える。トリアージは、ルーチンが足した課題に加え、タイトルが「トリアージ」で始まり repo を持たないオーナーの課題でない課題（Chief of Staff が臨時に足したもの）も数える（`internal/triage/unsorted.go` の `IsTriageIssue`）。ほかのルーチンは、課題の `routine` の欄で数える。課題は dispatcher と同じく `kanban list --all --json` で読み、読めない kanban のルーチンは `open=[?]` と出して撃てるに数えない。足した課題のほかは今の状態で、前の commit を検証するときも今を読む。`idle_hours`（1 以上の整数）を持つルーチンが無いか、撃てるルーチンがどれも `paused` か片付いていない課題を持てば、`note dn-idle` が出て、空きで撃つところは未確認になる（終了コードは変えない）。
- **手直しの記録を読む。** `dn-corrections` の行に、当てたあとに書いた `corrections.json` ごとの課題・時刻・種類ごとの数・`human_commits` の数が出る。続く行に、記録と照らした問いの数（印が `machine` の答えと、印が `owner` の gate の問いの答え）が出る。記録ごとに `kanban show <id> --json` の問いの `decidedBy` を読み、印が `machine` の答えが記録に載っているか、印が `owner` の gate の問い（問いの JSON が選択肢を持つもの）の答えが記録の `override` に載っていなければ `FAIL dn-corrections` が出る。`ok   dn-corrections` が見えれば、当てた dispatcher が手直しの記録を書き、印で見分けた。当てたあとに片付いた課題が無ければ `note dn-corrections` が出て、dn-corrections は未確認になる（終了コードは変えない）。拾う規則（merge commit を外すなど）が効いたかは、記録の `human_commits` と PR の commit を見比べて読む。
- **通知 signal を読む。** `dn-signal` の行に、当てたあとの通知 signal の数（届けたものと記録だけのもの）と、記録だけの通知 signal の key・URL・`release` が出る。`ok   dn-signal` が見えれば、検証する間の通知 signal の detail に、40 桁の commit の `release` が載った。届けた記録（`delivered.jsonl`）は課題と kind だけで detail を持たないので、届けた通知 signal に `release` が載ったかはこの行では言えない。detail を読める通知に `release` が無いか、通知 signal が無ければ `note dn-signal` が出て、dn-signal は未確認になる（終了コードは変えない）。`release` の commit から PR を引く手（Chief of Staff の手引き）は、この行では見ない。
- **報告の課題を待つ課題の ready を見る（`dn-ready-report`）。** 検証の担当は動かせない。報告の `acceptance[]` に `manual` と書き、オーナーが見る次の証拠を `evidence` に書く: 当てたあとに起動した検証の課題の `issues/<id>/brief.md` の `## Settings` に `- Deliverable: report` があり、`kanban show <id> --json` の `.issue.deliverable` が `report`。その課題を `after` に持つ課題があれば、その課題の `<id> ready` の行に「がやめになった」が無い。待つ課題が無ければ、付かなかったことは見られないので未確認と書く。
- **読んだ turn を見る（`dn-turn`）。** `hc read <Chief of Staff の address>` で、`dn-delivered` に出た通知の時刻のあとに `<news>` を読んだ turn があるかを見る。Chief of Staff の address は kanban の `config.yaml` の `chief_of_staff`。積んだ課題の通知があれば、その turn の扱いも読む。`gate` の `behind`（前の課題の PR がまだ main に入っていない）は、オーナーに何も言わずに枠を数え直したか（`watch.md`）。`behind` の「前の課題 <id> がマージされずに終わった」と、`merged` の `held` が「PR が既定の branch でない base」で始まる通知は、オーナーに1問出したか（`watch.md`・`finish.md`）。`behind` の「main に入ったかを gate が判定できない」は、続く理由を読んで直すかオーナーへ知らせたか（`watch.md`）。積んだ課題を上に持つ課題をやめる go を取った返事に積んだ課題のことがあり、積んだ課題が `doing` なら finish の前に担当へ待てと送り、finish のあとに問いを出したか（`finish.md` のやめる課題）。
- **積んだ課題の影響を読む（`dn-impact-stacked`）。** 当てたあとに、積んだ課題（`stacked_on` のある `doing`・`review` の課題）があるうちに同じ repo の別の課題がマージされたときだけ確かめられる。そのマージした課題に `andon issue impact <id>` を打ち、積んだ課題の行に `stacked_on` が出ることを読む。同じ時刻のあとに届けた通知 `impact` の `detail` に、積んだ課題がぶつかり・重なり・検査の置き場の動きだけでは載っていないことを読む（依頼書の指すファイルを変えたときは載る）。Chief of Staff の画面で、積んだ課題の担当に rebase を頼んでいないことも読む（`finish.md` の影響の表の積んだ課題の 2 行）。積んだ課題が無ければ未確認と書く。
- **仕組みが働く repo かの事実を読む（`dn-impact-reserve`）。** 当てたあとに課題がマージされたときだけ確かめられる。そのマージした課題に `andon issue impact <id>` を打ち、出力の頭に `reserve_update` があることを読む。値を `gh api repos/<owner>/<repo>/rules/branches/<既定の branch>` の `required_status_checks` の規則（`strict_required_status_checks_policy` と、必須の check に `andon/gate` が在るか）と照らし、両方が揃うときだけ `true` なら動いた。同じ時刻のあとに届けた通知 `impact` の `detail` にも同じ値が出ることを読む。`true` の repo なら、Chief of Staff の画面で `checks_moved`・`overlap` だけの課題に rebase を頼んでいないことも読む（`finish.md` の影響の表）。当てたあとにマージが無ければ未確認と書く。
- **重なるだけの課題の扱いを読む（`dn-impact-overlap`）。** 当てたあとに、`review` の課題があるうちに同じ repo の別の課題がマージされたときだけ確かめられる。そのマージした課題に `andon issue impact <id>` を打つ。終了コードが 0 でないか出力が空なら、読めなかったので未確認と書く（0 件とは読まない）。出力の頭の `reserve_update` が true なら、変えた行でなく取り込みに任せる行が当たるので、この細かい機能は未確認と書く。`reserve_update` が false か無いとき、出力の `issues[]` から、`conflict` が false で、`checks_moved` と `brief_refs` が空で、`overlap` が空でなく、`stacked_on` と `error` を持たない課題を選ぶ。選んだ課題ごとに、マージの時に `review` だったことを、kanban の置き場の直下の `log.jsonl` で確かめる。マージした課題の `status` が `done` になった行より前で、選んだ課題の `status` を最後に変えた行が `review` なら当たる。`log.jsonl` を読めないか、どちらかの行が無ければ、その課題は未確認と書く。今の `status` だけで選ばない（マージのあとに `review` へ入った課題は、`doing` の行が当たっていた）。当たる課題が無ければ未確認と書く。`hc read <Chief of Staff の address>` で、そのマージの通知 `impact` を読んだ turn を探す。turn は、画面の `<news>` の行にマージした課題の id と `impact` があることで見分ける。`hc read` が 0 でない終了コードで終わったときと、その turn が画面に見つからないとき（端末が起動し直した・履歴から消えた・まだ届いていない）は未確認と書き、頼まなかったとは読まない。見つけた turn に、当たる課題の担当（出力の `agent`）へ rebase を頼む `hc send` が無ければ動いた。頼んでいれば壊れと書く。この手順は repo の checkout を読まないので、手元の checkout の古さには左右されない。
- **マージした PR のファイルの一覧を読む（`dn-impact-files`）。** 当てたあとに課題がマージされたときだけ確かめられる。そのマージした課題に `andon issue impact <id>` を打ち、出力の `files[]` を、`gh api --paginate --slurp repos/<owner>/<repo>/pulls/<n>/files` の `filename` と `previous_filename`（空を除く）を並べて重ねずにしたものと照らす。同じなら動いた。rename を含む PR か 100 件を超える PR なら、その元の path か 101 件目が `files[]` に在ることも読む。当てたあとにマージが無ければ未確認と書く。
- **オーナーの課題をトリアージに数えないことを読む（`dn-owner-triage`）。** `dn-owner-triage` の行に、当てたあとにトリアージを撃った kanban の履歴の fired の行ごとに、タイトルが「トリアージ」で始まり撃つ前に作った課題の数（repo を持つ・撃つ前に片付いた・オーナーの課題でない）と、片付いていないオーナーの課題の id が出る。片付いていないオーナーの課題があるあいだに空きで撃った回があれば `ok   dn-owner-triage` が出る。空きで撃った回は、dispatcher の画面（`hc read dispatcher`）に「<slug>: 枠が N つ空いたままなので、triage のルーチンを撃った（…）: triage: added <id>」の行がある回で、手で打った回と schedule で撃った回はこの行を出さないので数えない。画面は当てたあとに起動し直した dispatcher のものなので、前の commit を検証するときと、履歴から消えた回・画面の幅で折り返した回は数えない。当てたあとにトリアージがオーナーへ回した判断が無いなど、片付いていないオーナーの課題があるあいだに空きで撃った回が無ければ、`note dn-owner-triage` が出て、dn-owner-triage は未確認になる（終了コードは変えない）。
- **積める課題を知らせたかを読む（`dn-idle` の積める課題）。** 控えの `idle` の `ready` に、そのときの `andon waiting list --json` の `stackable` の id が入っていて、2回続けて起動されずに残った積める課題が通知 `idle` の `unstarted` に出ることを読む。当てたあとに積める課題が無ければ、この段は未確認と書く。

- **列が止まったときの手を読む（`dn-queue-stalled`）。** 当てたあとに、予約した PR の列が止まった回があったときだけ確かめられる。main の検査が落ちた回は、settle の記録を `jq -c 'to_entries[] | select(.value.queue.main == true or .value.queue.waiting == "main") | {issue: .key, queue: .value.queue}' ~/.local/state/andon/dispatcher/<slug>.settle.json` で読み、予約の控え（`projects/*/kanban/issues/*/library/reserved.json`）の `waiting` が `main` の課題も探す（どちらも最後の読みの事実なので、回が終わると消える。`hc read dispatcher` のログに「必須の checks が落ちている」の行があれば、その時刻も手がかりにする）。dispatcher が止まっていた回は、Chief of Staff の画面でオーナーに「`andon boot` を打ち直すか」を聞いた turn を探す。`hc read <Chief of Staff の address>` で、その回の後の turn を読む。main の検査が落ちた回では、オーナーにマージを頼み直さず、落ちた run の URL を書いて「Re-run failed jobs」を頼むか、直す課題の `andon issue create` を打っていれば動いた。dispatcher が止まっていた回では、予約の控えのある課題について、オーナーに「Update branch」を 1 本ずつ頼み、取り込まれた PR に `andon issue gate <id>` を打っていれば動いた。2 本を同時に頼んでいれば壊れと書く。どちらの回も無ければ未確認と書く。仕組みが働く repo への切り替え（ADR-0068 決めたこと 17）の前は列が無いので、未確認と書く。
- **遅れた PR のマージの頼み方を読む（`dn-reserve-ask`）。** 当てたあとに Chief of Staff がオーナーにマージを頼んだ返事（`hc read <Chief of Staff の address>`）ごとに、その課題の今の head の gate の記録 `library/gate/<head>.json` の `reserve_update` を読む。`true` の課題の返事に予約のボタン（Enable auto-merge）を押せば足りるという文があり、担当に rebase を頼んでいなければ動いた。`reserve_update` の無い課題の返事に予約を勧める文があれば壊れと書く。当てたあとにマージを頼んだ返事が無ければ未確認と書く。

## 変えたら動かすパス

- `internal/dispatcher/`
- `schema/notification.schema.json`
- `schema/delivered.schema.json`
- `process/states/`
- `package/hooks/`
- `internal/flock/`
- `internal/signal/`
- `internal/otel/otel.go`
- `internal/otel/prune.go`
- `internal/contract/impact.go`
- `internal/contract/detail.go`
- `internal/issue/impact.go`
- `cmd/kanban/routines.go`
- `package/skills/chief-of-staff/playbooks/watch.md`
- `package/skills/chief-of-staff/playbooks/finish.md`
- `package/skills/chief-of-staff/playbooks/gate.md`
- `package/skills/chief-of-staff/SKILL.md`
- `internal/ledger/ledger.go`
- `schema/issue-keys.schema.json`

## 既に見ている検査

- `tests/andon-dispatcher.sh`（偽の端末と kanban で、見回り・通知・届け・ack を見る）
- `tests/andon-dispatcher-signal.sh`
- `go test ./internal/dispatcher/`
- `go test ./internal/otel/`（ハーネスの生の記録の片付け）

## 落とし穴

- dispatcher に `hc send` や `andon dispatcher drain` を手で打たない。待ちの通知を本物の Chief of Staff から抜き取ってしまう。
- `acked` が false の行は、Chief of Staff がオーナーへ何かを言ったことを示し、届かなかったことではない。
- 控えの置き場は `XDG_STATE_HOME` があればその下。`drive.sh` は呼んだ端末の環境で読む。
- dispatcher は起動して最初の回では枠を数えて控えるだけで、撃たない。撃つのは `idle_minutes` あとの2回目から。待つ目安は、当てたあと最初の回を待ち、そこから `idle_minutes` あとと見回り1回分を足した長さ。2つの回の間が `idle_minutes` の2倍を超えると、2回目も数えるだけに戻る。枠が埋まっていれば撃たないので、通知 `idle` が無いことは壊れではない。
- 手直しの記録は、当てたあとに片付いた課題にだけ書かれる。当ててすぐ検証すると、片付いた課題がまだ無く dn-corrections は未確認になる。当てる前の見回りで書いた記録（時刻が切り替わった時刻より前）は、前のパッケージのコードが書いたので証拠にしない。
- 通知 signal は、信号の出所（`andon signal auth` で入れる）が無いセルでは出ない。出ないことは壊れではない。`release` は出所が github-ci で、記録が失敗の始まった run の commit を持つときだけ載る。
- 通知 signal の `title` は外の人の文。`dn-signal` の行には出さない。
- `dn-signal` に偽の信号の出所を置く道は持たない。偽の出所で dispatcher を切り離して回しても、セルの本物の dispatcher が当てたあとに通知を作った証拠にならない。届けた記録は detail を持たないので、`release` が載ったかは、信号の出所（`project.json` の `signals`）を持つプロジェクトのあるセルで、記録だけの通知の detail を読んで見る。
- 信号の記録（`<slug>.signals.json`）の `release` を、通知に載った証拠にしない。信号の記録は今の状態で、通知の中身でも、検証する commit が当たっていた間の状態でもない。届けた通知 signal に `release` が載ることは `tests/andon-dispatcher-signal.sh` と `go test ./internal/dispatcher/` が見ている。
- 空きで撃つのは、`paused` でなく、片付いていない課題を持たないルーチンだけ。dispatcher は `paused` が無いか真偽値の false のときだけ撃ち、`true`・引用符の文字列・空の値では撃たない。道も YAML と同じく注釈（前に空白のある `#` から後）を外して読む。`idle_hours` はルーチンのファイルに Andon が読む欄で、1 以上の整数でない値は欄が無いものとして扱う。書いたルーチンが kanban に無ければ、`idle_hours` で撃つところは見られない。履歴の `fired` の行は、空きで撃ったか `schedule` で撃ったかを区別しない。どちらで撃ったかは dispatcher の端末のログ（`hc read dispatcher`）の行で読む。
- dispatcher は巡ごとにハーネスの生の記録の片付け（`internal/dispatcher/otel.go`・`internal/otel/prune.go`）を呼ぶ。片付けは置き場（`~/.local/state/andon/otel/<slug>/`）が無ければ何もせず、失敗してもログに1行書くだけで巡を止めない。`dn-live` が見るのは、当てた dispatcher が片付けを含む巡を回し続けていることだけで、記録を消したことは見ない。消したかは dispatcher の端末のログ（`hc read dispatcher`）の「ハーネスの生の記録を N 本消した」の行と、置き場の `.pruned` の時刻で読む。受け口（`andon otel serve`。boot と役の起動が起動する。機能の地図の `otel`）がまだ何も書いていないセルでは置き場ができず、その行も `.pruned` も現れない。そのときは片付けを未確認と書く。寿命と上限は `project.json` の `otel` から読むので、消えた本数は既定の 30 日と 10 GB と違うことがある。`internal/otel/otel.go` の受け口の本体（属性を落とす・秘密を伏せる・書く）も `dn-live` では動かないので、その部分を変えた差分で `dn-live` が ok でも、受け口を確かめたとは書かない。消し方と受け口は `go test ./internal/otel/` が見ている。
- セルの CPU の使い方の記録は、dispatcher が前の記録から 5 分たった巡の終わりに 1 行足す。当てたあと dispatcher が起き直すと、最初の行は前のパッケージの記録を元に差を出すか、元が無ければ `baseline` になる。`dn-cpu` は当てたあと 5 分と見回り 1 回分を待ってから読む。`/sys/fs/cgroup/cpu.stat` が無いセル（cgroup v2 でないもの）では行が書かれず、dispatcher の端末のログ（`hc read dispatcher`）に「セルの CPU の使い方を記録できない」の行が出るので、`dn-cpu` は未確認と書く。プロセスの分け方・引数の頭の形・古いファイルの片付けは `go test ./internal/dispatcher/` の `TestRecordCPU` で始まる検査が見ている。`dn-cpu` が見るのは、当てた dispatcher が差を持つ行を書いたことだけである。
- 通知 `idle` は課題を持たない。`dn-delivered` の行では課題が `-` になる。
- 通知 `answered`・`hold` を渡したターンも届けた記録に1行残り、`dn-delivered` の行に `<課題> answered`・`<課題> hold` と出る。記録が持てる種類は `schema/delivered.schema.json` の一覧で、通知の一覧とのずれは `go test ./internal/contract/` が見ている。当てたあとにこの2つを渡したターンが無ければ、行に出ないことは壊れではない。
- 次の commit が当たると dispatcher は起動し直し、枠の空きの見回りは最初の回からやり直しになる。次を当てる前に、撃つところ（通知 `idle`・ルーチンの履歴）を撮っておく。起動し直しから `idle_minutes` が過ぎる前に次が当たると、撃つところは見られず、dn-idle の撃つところは未確認と書く。
- 通知 `version` は、前のタグのあと main にマージされた PR の数が線（50 本）の倍に達したときだけ出る。当ててすぐの検証では、線に達していない repo では出ず、出ないことは壊れではない。`dn-version` は、通知でなく控えの数えた時刻で、当てた dispatcher が数えたことを見る。dispatcher は kanban ごとに 30 分に 1 回数えるので、当ててから 30 分と見回り 1 回分を待つ。タグを持つ repo が kanban の `repos` に無いセルでは控えに何も残らず、`dn-version` は未確認になる。数えられない repo（checkout が無い・origin や GitHub の検索が返らない・タグが既定の branch の first-parent の上に無い）は、dispatcher の端末のログ（`hc read dispatcher`）に「前のタグからの変更を数えられない」の行が出る。段ごとに 1 回・新しいタグで数え直す・PR の中の commit に打ったタグを選ばない・commit でなく PR を数える・タグの名前を外の文として囲むことは `go test ./internal/dispatcher/` の `TestVersion` で始まる検査が見ている。
