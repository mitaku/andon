# オーナー待ち

Chief of Staff がオーナーの判断を要る問いを `andon issue ask --new --now`（呼ぶ）か `--later "<理由>"`（置いておく）で出すと、オーナーの課題（`who: person`）が足され、問いが置かれる。同じタイトルの片付いていない課題でも、親が違えば取り違えない。オーナーと役は `andon waiting list` で、マージの依頼・判断・手作業のオーナー待ちと並行の枠を読む。Chief of Staff が予約キー `later`（急がない理由）を書いたオーナー待ちは、呼ばずに置いてある行として後ろに分かれ、`later_until` の日が来るとまた呼ぶ。

## 細かい機能

- `ow-ask-new` `andon issue ask --new --now --parent <id>` で、オーナーの課題が `who: person`・その親・「（オーナーの判断待ち）」のタイトルで足され、問いが `library/questions/1.json` に置かれる。見る道: 検証の担当だけ。
  - 見るファイル: `internal/ledger/ask.go`、`internal/issue/leaves.go`、`cmd/kanban/questions.go`、`schema/question.schema.json`
- `ow-same-title` 同じ問いでも親が違えば別のオーナーの課題になる。同じ親で打ち直すと、同じ問いの課題があると言って断り、課題を増やさない。見る道: 検証の担当だけ。
  - 見るファイル: `internal/ledger/ask.go`
- `ow-broken-same` 同じ親の同じ問いのオーナーの課題の問いの置き場（`questions.yaml`）が読めないと、`andon issue ask --new` は問いを 0 件と読まず、その課題を名指して問いを読めないと言って断り、課題を増やさず、その課題にも印や問いを書かない。見る道: 検証の担当だけ。
  - 見るファイル: `internal/ledger/ask.go`
  - 照らす条件 1: `internal/ledger/ask.go` の `Questions`。問いの置き場を読めない課題（`kanban show --json` の `questionsBroken`）は、数えずにその課題を名指して断る
  - 照らす条件 2: `internal/ledger/ask.go` の `NewOwnerIssue`。同じ問いの課題の問いを読めずに断るとき、kanban に何も書かない
- `ow-waiting` `andon waiting list --json` と人が読む出力に、足したオーナーの課題が答えられる判断の行として出る。見る道: 検証の担当だけ。
  - 見るファイル: `internal/waiting/waiting.go`、`internal/ledger/issuefile.go`、`internal/waiting/cmd.go`、`internal/waiting/open_unix.go`、`internal/waiting/open_other.go`、`schema/waiting.schema.json`
- `ow-symlink` `issue.yaml` が kanban の外を指す symlink の課題は、`andon waiting list --json` が中身を読まず、その課題を名指して `issue.yaml` が読めない（数えない）と警告し、ほかのオーナーの課題は今までどおり出る。外のファイルをオーナーの課題の形にしても、オーナー待ちの行に出ない。見る道: 検証の担当だけ。
  - 見るファイル: `internal/ledger/issuefile.go`、`internal/ledger/issuefile_linux.go`、`internal/waiting/waiting.go`
  - 照らす条件 1: `internal/ledger/issuefile.go` の `ReadIssueFile`。`issue.yaml` が symlink なら、辿らずに誤りを返し、`andon waiting list` はその課題を読めない課題として警告して数えない
- `ow-deep` kanban の CLI と同じく、alias なしで 32 段より深い `issue.yaml` の課題は、`andon waiting list --json` がその課題を名指して `issue.yaml` が読めない（数えない）と警告して数えず、32 段より深い `questions.yaml` の課題は、問いを読めない（問いを数えない）と警告する。`andon waiting answer` はその問いに答えを書かずに読めないと言って断り、`andon issue board --json` は深い `issue.yaml` の課題を深さの理由（`nests deeper than 32 levels when opened`）の読めない課題にして中身を出さない。alias を開くと 64 KiB より膨らむ `issue.yaml` の課題も、`andon waiting list` は読めない課題として警告する。見る道: 検証の担当だけ。
  - 見るファイル: `internal/ledger/yamlcap.go`、`internal/waiting/waiting.go`、`internal/waiting/answer.go`、`internal/board/board.go`
  - 照らす条件 1: `internal/waiting/waiting.go` の `readIssues`。上限より深い `issue.yaml` の課題は、読めない課題として警告して数えない
  - 照らす条件 2: `internal/waiting/waiting.go` の `readIssues`。上限より深い `questions.yaml` の課題は、問いを読めないと警告し、その課題の行に問い（`question`・`ask`）を出さない
  - 照らす条件 3: `internal/waiting/answer.go` の `choose`。上限より深い `questions.yaml` の問いには、答えを書かずに読めないと言って断る
  - 照らす条件 4: `internal/board/board.go` の `parse`。上限より深い `issue.yaml` の課題は、深さの理由の読めない課題にする
  - 照らす条件 5: `internal/ledger/yamlcap.go` の `CheckYAML`。alias を開くと 64 KiB より膨らむ文書は読めない
- `ow-old-name` 名前を変える前の andon waiting --json（古いホストの部品が打つ形）は、`andon waiting list` に名前が変わったと1行で言って終了コード 2 で終わり、オーナー待ちを出さない。2語の古い名前（andon delegate show --json）・消えた名詞だけ（andon delegate）・子の無い1語の古い名前（andon measure --json）・名詞が生きている名詞だけの古い名前のフラグだけの形（andon dispatcher --once）・2語の古い名前で1語目が1語の葉のまま残るもの（andon version stamp unknown）と、機械が打つ2語の古い名前（andon signal delivered fp 1）と、役が打つ古い名前（andon gate S-0001・andon issue ready S-0001・andon publish x.md）も、新しい名前の1行で断る。見る道: 検証の担当だけ。
  - 見るファイル: `internal/cli/cli.go`、`internal/cli/leaves.go`
- `ow-slots` オーナー待ちの担当の課題が上限以上でも、動いている課題が上限より少なければ、`andon waiting list --json` の `slots.free` は上限から動いている課題の数を引いた正の数で、`slots` に `waiting_full` は無い。人が読む出力の枠の行にも、新しい課題を起動しないの文が無い。前の PR 待ちの課題の数え方は `ow-behind` が見る。見る道: 検証の担当だけ。
  - 見るファイル: `internal/waiting/waiting.go`、`internal/waiting/cmd.go`、`schema/waiting.schema.json`
- `ow-behind` 今の回の gate の記録が `behind` の `review` の課題と、今の回の gate の記録がまだ無い信じられる積んだ `review` の課題は、`andon waiting list --json` で `slots.working` にも `slots.waiting` にも数えず `slots.behind` に数え、`items` に行を足さない。`review` にいない課題、前の回の記録、報告の commit と違う head の記録、報告の無い課題、今の回の記録がある積んだ課題の `fix`、形の違う積む印と Chief of Staff でない端末が書いた積む印では数えない（ADR-0067 決めたこと 10）。見る道: 検証の担当だけ。
  - 見るファイル: `internal/waiting/waiting.go`、`internal/ledger/stacked.go`
  - 照らす条件 1: `internal/waiting/waiting.go` の `behind`。今の回の gate の記録の判定が behind の課題を、`slots.working` から外して `slots.behind` に数える
  - 照らす条件 2: `internal/waiting/waiting.go` の `mergeItem`。前の PR 待ちの課題に、`items` の行（マージの依頼）を足さない
  - 照らす条件 3: `internal/waiting/waiting.go` の `behind`。`review` にいない課題は、今の回の behind の記録があっても `slots.behind` に数えない
  - 照らす条件 4: `internal/waiting/waiting.go` の `behind`。gate の記録が、課題が最後に `review` に入るより前なら、判定が behind でも `slots.behind` に数えない
  - 照らす条件 5: `internal/waiting/waiting.go` の `gateRecord`。報告の commit の head の記録だけを読み、違う head の behind の記録では数えない
  - 照らす条件 6: `internal/waiting/waiting.go` の `behind`。報告（`report.json`）の無い課題は、behind の記録があっても `slots.behind` に数えない
  - 照らす条件 7: `internal/waiting/waiting.go` の `behind`。今の回の gate の記録がまだ無い、信じられる積んだ `review` の課題を `slots.behind` に数える
  - 照らす条件 8: `internal/waiting/waiting.go` の `behind`。積んだ課題でも、今の回の gate の記録があればその判定で決め、`fix` なら `slots.behind` に数えない
  - 照らす条件 9: `internal/ledger/stacked.go` の `Stacked`。`stacked_base` が 40 桁の commit でない積む印は信じない
  - 照らす条件 10: `internal/ledger/stacked.go` の `Stacked`。`stacked_on` が課題自身の積む印は信じない
  - 照らす条件 11: `internal/ledger/stacked.go` の `Stacked`。`stacked_base` を最後に書いたのが Chief of Staff でない端末なら信じない
  - 照らす条件 12: `internal/ledger/stacked.go` の `Stacked`。`stacked_on` を最後に書いたのが Chief of Staff でない端末なら信じない
- `ow-doing-gate` `doing` の担当の課題でも、今の head（報告の commit）について gate が出した問いが開いていて、gate の外の問いがどれも受け取られていれば、`andon waiting list --json` でその問いのマージの依頼の行（`call: true`）に出て、`slots.working` から `slots.waiting` に移り、人が読む出力にも行が出る。担当の判断の問いが開いている間は判断の行だけ、答えが出て担当が受け取る前と、報告の head が動いて前の head の問いになったあとは、行を出さず `slots.working` に数える（ADR-0042 決めたこと 8 の 2026-12-11 の改め）。見る道: 検証の担当だけ。
  - 見るファイル: `internal/waiting/waiting.go`
  - 照らす条件 1: `internal/waiting/waiting.go` の `mergeItem`。今の head の gate の問いが開いた `doing` の担当の課題を、マージの依頼の行に出し、枠でオーナー待ちに数える
  - 照らす条件 2: `internal/waiting/waiting.go` の `othersReceived`。gate の外の問いが開いている `doing` の課題は、マージの依頼の行を出さない（判断の行は出る）
  - 照らす条件 3: `internal/waiting/waiting.go` の `othersReceived`。gate の外の問いに答えが出て、担当がまだ受け取っていない `doing` の課題は、行を出さず `slots.working` に数える
  - 照らす条件 4: `internal/waiting/waiting.go` の `mergeItem`。報告の head と違う head の gate の問いしか無い `doing` の課題は、行を出さず `slots.working` に数える
- `ow-stackable` 前の課題が今の回の gate を通って `review` にいて、`after` の済んでいない相手がその1つだけの `queued` の担当の課題は、`andon waiting list --json` の `stackable` に `{id, on}` で出て、人が読む出力に「積める課題 N 件」の行が出る。待つ相手が2つ残る・前の課題が `doing`・止められている・今の回の gate の記録が無い・repo が違う課題は出ない（ADR-0067 決めたこと 4・6）。見る道: 検証の担当だけ。
  - 見るファイル: `internal/waiting/stack.go`、`internal/waiting/waiting.go`、`internal/waiting/cmd.go`、`schema/waiting.schema.json`
- `ow-reserved` dispatcher が予約の控え（`library/reserved.json`）を置いた `review` の課題は、`andon waiting list --json` でマージの依頼の行が残って `reserved`（予約の時刻と列で待っているもの）を持ち、`slots.waiting` から `slots.reserved` に移り、`slots.working` は変わらない。人が読む出力は、枠の行に「予約済み N」、行に予約の時刻と待っているものを出し、予約済みの行を「予約済み N 件」の見出しの下に分ける。予約済みの行はオーナーを呼ばず（`call: false`）、控えが無くなると呼ぶ行に戻る（ADR-0068 決めたこと 13 と 2026-12-05 の追記）。見る道: 検証の担当だけ。
  - 見るファイル: `internal/waiting/waiting.go`、`internal/waiting/cmd.go`、`schema/waiting.schema.json`
  - 照らす条件 1: `internal/waiting/waiting.go` の `readReserved`。予約の控えの時刻と待っているものを、マージの依頼の行の `reserved` に出す
  - 照らす条件 2: `internal/waiting/waiting.go` の `count`。控えのある課題を `slots.waiting` から外して `slots.reserved` に数え、`slots.working` は変えない
  - 照らす条件 3: `internal/waiting/cmd.go` の `Text`。人が読む出力の枠の行に「予約済み N」、行に予約の時刻と待っているものを出す
  - 照らす条件 4: `internal/waiting/waiting.go` の `call`。予約済みのマージの依頼の行は `call` を偽にし、控えを消すと呼ぶ行に戻す
  - 照らす条件 5: `internal/waiting/cmd.go` の `Text`。人が読む出力は、予約済みの行を置いてあるものと分けて「予約済み N 件」の見出しの下に出す
- `ow-tray-deploy` Cloudflare へ出す葉 `andon tray deploy` が `andon help --all` に載り、`--help` がセルの外の `bin/bootstrap tray-deploy` から打つと言う。`CLOUDFLARE_API_TOKEN` の無い本番の打ち方は、設定のファイルを読む前に終了コード 2 で断る。見る道: 検証の担当だけ。
  - 見るファイル: `internal/cli/leaves.go`
- `ow-history-match` `andon issue history --json --match -h`・`--match --help` は、使い方でなく検索の結果（`issues[]` の JSON）を出し、`--match=-h` の形も検索になる。見る道: 検証の担当だけ。
  - 見るファイル: `internal/cli/cli.go`、`internal/board/cmd.go`
  - 照らす条件 1: `internal/cli/cli.go` の `leafWantsHelp`。`--match` の次の語は、-h や --help でも help の旗と読まない
  - 照らす条件 2: `internal/board/cmd.go` の `HistoryMain`。`--match=<値>` の形を、- で始まる値でも検索の値として読む
- `ow-board-rename` kanban の CLI と同じく rename で `issue.yaml` を書き換え続ける間も、`andon issue board --json` はその課題を読めない課題（`broken`）にせず、rename した中身を読む。`issue.yaml` が kanban の外を指す symlink の課題は `symbolic link` の読めない課題になり、外のファイルの中身は出力に出ない。見る道: 検証の担当だけ。
  - 見るファイル: `internal/board/board.go`、`internal/board/cmd.go`、`internal/ledger/issuefile.go`、`internal/ledger/issuefile_linux.go`
  - 照らす条件 1: `internal/board/board.go` の `readLimited`。確かめたあと開くまでに rename で替わった `issue.yaml` を、開いたときの中身で読み、読めない課題にしない
  - 照らす条件 2: `internal/board/board.go` の `readIssue`。`issue.yaml` が symlink の課題は `symbolic link` の読めない課題にする
  - 照らす条件 3: 地図の「外のファイルの中身は出力に出ない」。symlink の先の中身を出力に出さない
- `ow-later` Chief of Staff が `kanban set <id> later=<理由>` を書いたオーナーの課題は、`andon waiting list --json` で `call: false` と理由を持ち、呼んでいる行の後に並ぶ。人が読む出力は「置いてあるもの N 件」の見出しの下に置いた理由つきで出す。`later_until` の日が先なら置いたまま、来たらまた呼ぶ。担当の端末が書き直した印は信じない。見る道: 検証の担当だけ。
  - 見るファイル: `internal/waiting/waiting.go`、`internal/waiting/cmd.go`、`internal/ledger/ledger.go`、`schema/issue-keys.schema.json`
- `ow-ask-later` `andon issue ask --new` は、`--now` か `--later "<理由>"` のどちらも無ければ理由を言って断る。Chief of Staff の端末の `--later --until <日>` は課題に `later` と `later_until` を書き、`andon waiting list --json` でその行が `call: false` になる。担当の端末の `--later` は断る。どの断りでも課題は増えない。見る道: 検証の担当だけ。
  - 見るファイル: `internal/issue/leaves.go`、`internal/ledger/ask.go`
- `ow-anywhere` セルの根で `andon waiting list --project <slug>` を打つと、そのプロジェクトのオーナー待ちを出す。プロジェクトが1つのセルでは、根でもその下のフォルダでも `--project` を省いて出し、`kanban list` も根で同じ kanban を読む。プロジェクトが2つのセルの根で省くと、終了コード 2 で2つの slug と `--project <slug>` を付ける1行を出し、`--project` に無いプロジェクトを渡しても終了コード 2 で断る。`--project` を自分で読む `andon delegation show` も同じに決まり、kanban の無い `projects/<slug>/` の下でも今いるフォルダで決まる。`andon signal mark-delivered` は後ろに置いた `--project` も受ける。プロジェクトを読む葉の `--help` は `--project` の行を持ち、どこで打つかを言わない。`kanban --help` は根の探し方の最後の段を言う。見る道: 検証の担当だけ。
  - 見るファイル: `internal/cli/project.go`、`internal/cli/cli.go`、`internal/cli/leaves.go`、`internal/waiting/cmd.go`、`internal/ledger/ledger.go`、`cmd/kanban/ledger.go`、`cmd/kanban/main.go`、`internal/retro/retro.go`、`internal/signal/signal.go`、`internal/signal/cmd.go`、`internal/chiefengineer/chiefengineer.go`
- `ow-json` JSON を出せる葉に `--json` を付けると、標準出力が JSON として読める。いつも JSON を出す葉（`andon issue show`・`andon version`・`andon issue gate`）も `--json` を受ける。`--help` は JSON の出し方の行（`JSON: `）を持ち、JSON を出せない葉は持たない。見る道: 検証の担当だけ。
  - 見るファイル: `internal/cli/cli.go`、`internal/cli/leaves.go`
- `ow-pane` Herdr App のオーナー待ちのパネル（`package/host/waiting/`）に、オーナーの課題が判断の行として出て、選択肢で答えられる。枠の行は、オーナー待ちが上限の数以上でも「Slots <working>/<limit> working · <waiting> waiting on you」の形のままで、「full」を出さず、色を変えない。オーナーが予約した PR のマージの行（`reserved`）は、2行目に「· Reserved」を出し、開くと「Reserved」の下に予約の時刻と待っているものを出す。その行は呼ばない（`call: false`）ので、「Later」の見出しでなく、その下の「Reserved」の見出しの下に並ぶ（ADR-0068 決めたこと 13）。見る道: オーナーが見る。
  - 見るファイル: `internal/waiting/answer.go`
- `ow-board-keys` Herdr App のボード（`package/host/kanban-board/`）で List・Flow・History を出している間は、j・k・h・l・矢印キー・Enter・g が見えない Board の選択を動かさず、課題を開かず、担当の端末に移らない。Board に戻ると、選択は替える前のカードのままで、同じキーが今までどおり効く。v はどの表示でも表示を回す。画面の下のキーの案内は、Board では h/l・j/k・Enter・g を出し、List・Flow・History では出さず、v・/・Esc はどの表示でも出す。見る道: オーナーが見る。
  - 見るファイル: `internal/board/cmd.go`
- `ow-reserved-quiet` オーナーが予約した PR（dispatcher が予約の控えを置いた課題）は、Herdr App の行燈（inbox の灯りと件数の行）を灯さず、ボード（`package/host/kanban-board/`）の Flow では琥珀の「Merge」でなく、灯らない色の「Reserved」の印を出す（ADR-0068 決めたこと 13 の 2026-12-05 の追記）。見る道: オーナーが見る。
  - 見るファイル: `internal/waiting/waiting.go`
- `ow-flow-phase` Herdr App のボード（`package/host/kanban-board/`）の Flow は、`phases` のあるプロジェクトで、課題を自分の `phase` のマイルストンの段に出し、`phase` の無い課題をいちばん近い親の `phase` の段に出す。親の見出しは、子の出る段ごとに子の上に出る。どの親にも `phase` が無い課題は「No milestone」に出る。`phases` の無いプロジェクトにはマイルストンの段が出ない（ADR-0075 決めたこと 15）。見る道: オーナーが見る。
  - 見るファイル: `internal/board/cmd.go`

## 辿り着き方（利用者から）

- Chief of Staff が `andon issue ask --new (--now | --later "<理由>" [--until <YYYY-MM-DD>]) [--parent <id>] [--after <id>,…] -` に問いの JSON を渡す。振り返りとトリアージの apply は同じ関数でオーナーの課題を足す。
- Chief of Staff が `kanban set <id> later=<理由>`（と `later_until=<YYYY-MM-DD>`）で、急がないオーナー待ちを置いておく。
- オーナーか役が `andon waiting list [--json] [--project <slug>]` を打つ。セルの中のどこで打ってもよい。Herdr App のオーナー待ちのパネルは同じ出力を描く。

## 動かし方

前提:

- `scripts/doctor.sh` が終了コード 0。

- **通しで動かす。** `andon issue record <自分の課題> -- bash .claude/skills/verify-andon/scripts/drive.sh waiting <検証する commit>` を打つ。切り離した kanban に親の課題を2つ作り、Chief of Staff の端末 `tc` として、同じ問いを親を変えて出す。
- **オーナーの課題を足す。** `ow-ask-new` の行に `<id>#1` と、足した課題の `who`・`parent`・タイトルが出る。`ok   ow-ask-new` が見えれば動いた。
- **取り違えない。** `ow-same-title` の行に、親の違う2つ目の課題の id と、同じ親で打ち直したときの「同じ問いのオーナーの課題 … がもうある」が出る。`ok   ow-same-title` が2行見えれば動いた。
- **読めない問いの課題で断る。** `ow-broken-same` の行に、問いの置き場を壊した同じ問いの課題の id と、`andon issue ask --new` の断り（「課題 … の問いを読めない」）と、断る前後の kanban の課題の数と `log.jsonl` の行の数が出る。`ok   ow-broken-same` が2行見えれば動いた。
- **呼ぶか置いておくかを言い切らせる。** `ow-ask-later` の行に、旗なしの断り（「呼ぶか置いておくかを言い切る」）、担当の端末 `tw` の `--later` の断り（「Chief of Staff の端末だけ」）、`--later --until` で足した課題の `andon waiting list --json` の行が出る。`ok   ow-ask-later` が3行見えれば動いた。
- **オーナー待ちを読む。** `ow-waiting` の行に、`andon waiting list --json` の枠と判断の行、人が読む出力が出る。`ok   ow-waiting` が2行見えれば動いた。
- **古い名前を断る。** `ow-old-name` の行に、andon waiting --json の終了コード 2 と「`andon waiting list` に名前が変わった」の1行が出る。`ok   ow-old-name` が10行見えれば動いた。
- **JSON を読む。** `ow-json` の行に、`andon issue show <id> --json`・`andon version --json`・`andon issue gate <id> --dry-run --json` の出力と終了コードと、`andon issue show --help`・`andon issue finish --help` の出力が出る。`ok   ow-json` が3行見えれば動いた。
- **Cloudflare へ出す葉を読む。** `ow-tray-deploy` の行に、`andon help --all` と `andon tray deploy --help` の出力と、トークンなしで打った `andon tray deploy --config` の終了コードと出力が出る。`ok   ow-tray-deploy` が2行見えれば動いた。
- **枠の空きを読む。** `ow-slots` の行に、担当の課題 2 つを担当の端末 `tw1`・`tw2` で `doing` にして判断の問いを出したあとの `andon waiting list --json` の `slots` が出る。オーナー待ちが上限（既定の 2）以上で、`free` が上限から動いている数を引いた正の数で、続く `andon waiting list` の枠の行に新しい課題を起動しないの文が無ければ、`ok   ow-slots` が 2 行見えれば動いた。
- **積める課題を読む。** `ow-stackable` の行に、前の課題を review にして今の回の gate の記録（approve）を置いたあとの `andon waiting list --json` の `stackable` が出る。積める課題が前の課題の上に出て、待つ相手が2つの課題が出なければ `ok   ow-stackable` が1行、人が読む出力に「積める課題 N 件」の行があればもう1行見える。
- **予約済みを読む。** `ow-reserved` の行に、`ow-stackable` の積む先の課題（`review`・gate の approve）に予約の控えを置く前と後の `slots` と、その課題の行（`kind`・`reserved`）が出る。行が予約済み（`2026-11-21T05:00:00Z`・`order`）を持てば `ok   ow-reserved` が1行、`reserved` が 1 増えて `waiting` が 1 減り、`working` が変わらなければもう1行、人が読む出力の枠の行に「予約済み 1」と行に予約の時刻があればもう1行、「予約済み 1 件」の見出しのすぐ下にその課題の行があればもう1行見える。続けて控えを消して打ち、その課題の行の `call` が控えの後に偽で、消した後に真に戻れば、もう1行見える。
- **前の PR 待ちを数える（`ow-behind`）。** `ow-reserved` のあとに、担当の端末 `tw5`・`tw8`・`tw6`・`tw7` で担当の課題を 1 つずつ `review` に入れて報告（`report.json`）を置き、動かすたびに `andon waiting list --json` を打つ。課題は決まった過去の時刻に `review` に入れ（kanban の `DECK_NOW`）、gate の記録はその 1 秒後か 2 秒後の時刻で置く（待たずに順を作る）。1 つ目は `review` に入った 1 秒後の `behind` の記録を置き、`doing` に戻し、記録の 1 秒後に `review` に入れ直して記録を前の回にする。2 つ目は報告の commit と違う head の `behind` の記録を置き、報告を消して報告の commit の `behind` の記録を置く。3 つ目は Chief of Staff（`tc`）が積む印（`stacked_on`・`stacked_base`）を書き、`stacked_base` を commit でない値に、`stacked_on` を課題自身にし、戻してから今の回の `fix` の記録を置く。4 つ目は Chief of Staff が積む印を書き、担当の端末 `tw7` が `stacked_base` を書き直し、Chief of Staff が戻し、`tw7` が `stacked_on` を書き直す。`ow-behind` の行に、18 回の枠（`working`・`waiting`・`behind`）と行の課題が出る。前の PR 待ちに数える所で `working` が 1 減って `behind` が 1 増え、数えない所で戻るか変わらず、`waiting` がどこでも変わらず、`ok   ow-behind` が 12 行見えれば動いた。
- **作業中の課題の gate の問いを数える（`ow-doing-gate`）。** `ow-behind` のあとに、担当の端末 `tw9` で担当の課題を `doing` にして報告（`report.json`）を置き、dispatcher の端末で今の head の gate の問い（問いの JSON の `from: gate` と、事実の gate の記録の行）を出す。担当の端末で判断の問いを出し、答えを書き、担当が受け取り、最後に報告の head を動かす。動かすたびに `andon waiting list --json` を打つ。`ow-doing-gate` の行に、6 回の枠（`working`・`waiting`）とその課題の行（`kind`・`question`・`call`）が出る。gate の問いを出したあとと受け取ったあとにマージの依頼の行が出てオーナー待ちが 1 増え、判断の問いが開いている間は判断の行だけ、答えが出て受け取る前と head を動かしたあとは行が無く動いている課題に戻り、人が読む出力にもマージの依頼の行があれば、`ok   ow-doing-gate` が 6 行見えれば動いた。
- **検索の値が - で始まる。** `ow-history-match` の行に、`andon issue history --json --match -h`・`--match --help`・`--match=-h` の出力と終了コードが出る。どれも `issues[]` を持つ JSON で、使い方の文でなければ、`ok   ow-history-match` が2行見えれば動いた。
- **深い文書を読まない（`ow-deep`）。** `ow-symlink` のあと、Chief of Staff の端末 `tc` がオーナーの課題を2つ足し、1つの `issue.yaml` と、もう1つの `questions.yaml` の問いに、40 段の括弧の値を持つ行 `deep:` を足す。`ow-deep` の行に、`andon waiting list --json` の警告と出力、端末の外で打った `andon waiting answer <id>#1 --option 1` の終了コード 1 と断り、`andon issue board --json` の出力が出る。続けて、2 万字の文字列を alias で 4 回開く行 `bomb<n>:` を足したオーナーの課題で `andon waiting list --json` を打つ（yaml.v3 は通すが、開くと 64 KiB を超える文書。alias を多段に重ねた小さな文書は yaml.v3 自身が断るので、上限を打たない）。`ok   ow-deep` が5行見えれば動いた。
- **rename の間もボードが読む（`ow-board-rename`）。** `ow-board-rename` の行に、rename した回数と、その間に打った `andon issue board --json` の回数と、rename される課題が読めない課題になった回数・symlink の課題が `symbolic link` でなかった回数・外の中身が出た回数が出る。rename を止めたあとの出力も出る。`ok   ow-board-rename` が3行見えれば動いた。
- **置いておく。** `ow-later` の行に、印を書いたあとの `andon waiting list --json` の行（`call`・`later`・`later_until`）が出る。印を書いた課題が置いてある行になり、先の日では置いたまま、来た日ではまた呼び、担当の端末 `tw` が書き直した印では呼ぶ。`ok   ow-later` が5行見えれば動いた。
- **どこで打っても読む。** `ow-anywhere` の行に、一時のセル（プロジェクト2つと1つ）で打った `andon waiting list` と `kanban list` の出力と終了コードが出る。2つのセルの根の `--project` で枠の行の頭がそのプロジェクトの slug になり、1つのセルの根と下のフォルダで省いても同じになり、2つのセルの根で省くと終了コード 2 と2つの slug が出れば、`ok   ow-anywhere` が6行見えれば動いた。続く `ow-anywhere` の行に、`andon delegation show` を2つのセルの根の `--project x`・1つのセルの notes・kanban の無い `projects/z/notes` で打った出力が出て、それぞれ x・solo・z の行なら `ok   ow-anywhere` が1行見える。続く行に、後ろに `--project x` を置いた `andon signal mark-delivered` の終了コード 1 と「記録に無い信号」が出て、`ok   ow-anywhere` が1行見える。続く `ow-anywhere` の行に、`andon retro collect`・`signal collect`・`design start` の `--help` の `プロジェクト:` の行と、`kanban --help` の根の探し方の最後の段が出る。`ok   ow-anywhere` があと2行見えれば動いた。
- **パネルを見る（`ow-pane`）。** 本物のオーナーの課題がオーナー待ちにある間に、オーナーが Herdr App のパネルで見る。`package/host/waiting/` を変えたときは、mod を置き直したあと、オーナー待ちの数が `andon waiting list --json` の `slots.limit` 以上ある project でパネルを開き、枠の行に「full」が無く、待ちが上限より少ない project と同じ色であることも見る。オーナーが予約した PR（dispatcher が予約の控えを置いた課題）があれば、その行が「Later」でなく「Reserved」の見出しの下にあり、2行目に「· Reserved」があり、開くと「Reserved」の下に「Since <時刻>: <待っているもの>」が出ることも見る。報告の `acceptance[]` に `manual` と書き、見る場所（Herdr App のオーナー待ちのパネル）と、見た枠の行の文と予約済みの行の文を `evidence` に書く。
- **予約済みで灯らないことを見る（`ow-reserved-quiet`）。** `package/host/inbox/` か `package/host/kanban-board/` を変えたときは、mod を置き直したあと、オーナーが PR のマージを予約した（GitHub の自動マージ）課題が `review` にいて、`andon waiting list --json` でその行が `reserved` を持ち `call` が偽の間に見る。inbox の件数の行と行燈がその PR を数えず、ほかに呼ぶものが無ければ灯らないこと、ボードの Flow でその課題の印が琥珀の「Merge」でなく灯らない色の「Reserved」であることを見る。報告の `acceptance[]` に `manual` と書き、見る場所（Herdr App の inbox とボードの Flow）と、見た印の文を `evidence` に書く。
- **ボードのキーを見る（`ow-board-keys`）。** `package/host/kanban-board/` を変えたときは、mod を置き直したあと、課題のあるプロジェクトでボードを開き、Board で j と l でカードを選ぶ。v で List・Flow・History に替えるたびに j・k・h・l・Enter・g を打ち、課題の詳細が開かず、担当の端末に移らないことを見る。v で替えるたびに、画面の下のキーの案内も見る。Board の案内は「h/l columns · j/k cards · Enter open · g go to agent」で始まり、List・Flow・History の案内は「v board/list/flow/history」で始まって h/l・j/k・Enter・g を出さず、どの表示でも「/ filter · Esc close」で終わる。案内はボードがキーボードを持つ間だけ出るので、出ていなければ、ボードの中のカードや行やボタンの無い所を1度クリックしてから見る（カードや行を押すと詳細が開く）。それでも出なければ、案内は未確認と書く。v で Board に戻り、選択が替える前のカードのままであることと、j と Enter が今までどおり効くことを見る。ボードは選択を列と行の番号で持つので、見ている間に kanban の課題が動くと、別のカードを指すことがある。課題の動かない間に見る。報告の `acceptance[]` に `manual` と書き、見る場所（Herdr App のボード）と、Board に戻ったときに選ばれていた課題と、Board・List・Flow・History で見た案内の文を `evidence` に書く。
- **マイルストンの段を見る（`ow-flow-phase`）。** `package/host/kanban-board/` を変えたときは、mod を置き直したあと、`phases` に行があり、親と違う `phase` を持つ子の課題と、`phase` の無い子の課題が開いているプロジェクトでボードを開き、v で Flow に替えて見る。課題の `phase` は、行を押して開く詳細の Phase の欄で読む。親と違う `phase` を持つ子が、自分の `phase` の段に親の見出しの下で出て、同じ親が親の `phase` の段にも出ること、`phase` の無い子が親の段に出ることを見る。Flow に「Nothing open.」が出るか、ボードが読めない旨を出したときは、読めなかったと書いて未確認にし、段が無いとは読まない。見るのは今の画面だけで、過去の記録は読まない。子が親の段にしか出ず、置き直しが済んだかを確かめられないときは、古い mod を見ている恐れがあるので未確認と書く。そのような課題が無いときも、未確認と書く。`phases` の無いプロジェクトがあれば、そこにマイルストンの段が出ないことも見る。報告の `acceptance[]` に `manual` と書き、見る場所（Herdr App のボードの Flow）と、見た段の名前と、その下に出た課題の番号を `evidence` に書く。
- **片付く。** 最後に `ok   片付けた` が出る。

## 変えたら動かすパス

- `internal/waiting/`
- `internal/board/cmd.go`
- `internal/board/board.go`
- `internal/ledger/ask.go`
- `internal/issue/leaves.go`
- `cmd/kanban/questions.go`
- `schema/waiting.schema.json`
- `schema/question.schema.json`
- `schema/issue-keys.schema.json`
- `internal/ledger/ledger.go`
- `internal/ledger/stacked.go`
- `internal/ledger/issuefile.go`
- `internal/ledger/issuefile_linux.go`
- `internal/ledger/yamlcap.go`
- `internal/cli/cli.go`
- `internal/cli/leaves.go`
- `internal/cli/project.go`
- `cmd/kanban/ledger.go`
- `cmd/kanban/main.go`
- `internal/retro/retro.go`
- `internal/signal/signal.go`
- `internal/signal/cmd.go`
- `internal/chiefengineer/chiefengineer.go`

## 既に見ている検査

- `go test ./internal/waiting/` の `TestTooDeepIsUnreadable`・`TestAnswerTooDeepQuestions` と `go test ./internal/board/` の `TestGuardTooDeep`（深い `issue.yaml`・`questions.yaml` を読めないものにする）
- `tests/andon-waiting.sh`（バイナリの入口・人が読む行・何も書かないことを見る）
- `tests/andon-waiting.sh` の予約済みの段と `go test ./internal/waiting/` の `TestReserved`（控えの読み方・数え方・読めない控え）
- `tests/andon-issue.sh`（`ask --new` の出力・`who: person`・打ち直し・`--now`・`--later`・`--until` と断る打ち方）
- `tests/andon-waiting.sh` の置いてあるものの段（印 later を Chief of Staff が書いた行と担当が書き直した行）
- `go test ./internal/cli/` の `TestRetiredNames`（古い名前ごとに、終了コード 2・新しい名前の1行・葉を実行しないこと）
- `bash tests/commands.sh` のどこで打っても動くの段（プロジェクトを読む葉の全部の `--project` と、決まらないときの終了コード 2）と `go test ./internal/cli/` の `TestProjectUndecided`・`TestProjectFlag`・`TestProjectOmitted`
- `bash tests/commands.sh` の A6 の段（JSON を出せる葉の全部を `--json` で打ち、`jq -e .` で読む）と、`go test ./internal/cli/` の `TestJSONLeaves`・`TestExitsInHelp`・`TestExitsMatchCode`
- `go test ./internal/board/`（ボードの読み口。確かめたあと開く前に rename・symlink への差し替え・フォルダの差し替え・大きいファイルへの rename・消すを打つ `TestRead` で始まる検査）
- `go test ./internal/waiting/`（マージの依頼・判断・手作業の数え方と枠。置いておく印と呼ぶ日は `later_test.go`）と `go test ./internal/ledger/`

## 落とし穴

- 判断の行に出るのは灯りの種類（`business`・`users`・`promise`・`irreversible`・`line`）の問いだけ。`scope` の問いは `ask --new` が断る。
- `ask --new --later` を打てるのは Chief of Staff の端末だけ。道は `HC_TERMINAL_ID=tc` で打つ。`--now` はだれが打っても通る。
- 予約の控えを書くのは dispatcher（`andon issue settle`）だけ。道は切り離した kanban に控えを手で置く。予約済みの行は `call` が偽（行燈は灯らない）。控えを消すと呼ぶ行に戻る。
- オーナー待ちの数では起動を止めない。`slots.free` はオーナー待ちがいくつあっても減らない。`slots.waiting_full` のキーはもう無い。
- `andon waiting list` の枠の「オーナー待ち」（`slots.waiting`）は、`doing` か `review` の担当の課題のうちオーナー待ちの行を持つものの数で、オーナーの課題は数えない。判断の行が2つあっても 0 のことがある。
- 置いておけるのは、オーナーの課題か、状態が `todo` か `queued` の課題だけ。マージの依頼と、`doing`・`review` の担当の課題の行は、印があっても呼ぶ。
- 印 `later` は、その行の時点の Chief of Staff の端末が最後に書いたときだけ信じる。道は `HC_TERMINAL_ID=tc` で書き、担当は `tw` で書く。
- トリアージと振り返りの apply が足すオーナーの課題は、この道を通らない。`triage` の `tr-later` と `retro` の `rt-later` が見る。
- `ow-board-rename` の rename の競合は確かめてから開くまでの短い間にだけ起きるので、確かめてから開き直して照らす読み方でも、60 回の読みで1回も取り違えないことがある（セルでは 60 回のうち 10 回ほど取り違えた）。ok は、取り違えなかった証拠であって、競合を必ず打った証拠ではない。rename の回数が 1000 回に届かなければ、道は打てなかったとして落とす。
