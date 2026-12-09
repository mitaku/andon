# オーナーの手作業

Chief of Staff は、オーナーにしかできない手作業を `andon task create "<してほしいこと>" --only-owner "<理由>"` で作る。束でない手作業は、呼ぶか（`--now`）置いておくか（`--later "<理由>" --until <日付>`）を必ず言い切り、`who: person` と印 `only_owner` を持つ 1 本の課題になる。依頼書は、してほしいこと・オーナーにしかできない理由・出どころ・期限の目安・手順の正・済んだかの確かめ・済んだら Chief of Staff に言うこと、の順に command が書く。置いておく手作業は `--batch rebuild` で束（予約キー `batch` を持つ置いてある課題）に 1 行足し、行は束の課題の記録（`library/batch.jsonl`）に残る。セルを作り直したあと、Chief of Staff は `andon task call <束>` で束を呼び、まだ見られない行を `--carry` で新しい置いてある束へ持ち越す。オーナーが済ませた行は `andon task close <束> <番号>` で済みにする。

## 細かい機能

- `tk-create` 束でない手作業は、`who: person` と印 `only_owner` を持つ 1 本の課題になり、依頼書が決めたこと 12 の型の順で、`andon waiting list --json` の `kind` が `task` の行に出る。`--later --until` の手作業は置いてある行になる。同じタイトルの担当の課題があっても、それを書き換えずに新しい課題を作る。同じ手作業をもう 1 回打つと、同じ課題を返して足さない。`kanban set` の前で止まった create は、打ち直すと足した課題に印を書き、課題を 2 本にしない。見る道: 検証の担当だけ。
  - 見るファイル: `internal/task/task.go`、`internal/task/cmd.go`、`internal/cli/leaves.go`
  - 照らす条件 1: `internal/task/task.go` の `addTask`。課題に `who: person` と `only_owner` を書く
  - 照らす条件 2: `internal/task/task.go` の `Brief`。依頼書は決めたこと 12 の型の順の行を全部持つ
  - 照らす条件 3: `internal/task/task.go` の `addTask`。`--now` の手作業は置いておく印を書かず、waiting の呼ぶ行になる
  - 照らす条件 4: `internal/task/task.go` の `addTask`。`--later --until` の手作業は印 `later` と `later_until` を持ち、waiting の置いてある行になる
  - 照らす条件 5: `internal/task/task.go` の `addTask`。打ち直しの相手は、同じタイトルで依頼書もこの手作業の型と同じ課題だけで、同じタイトルの担当の課題を書き換えない
  - 照らす条件 6: `internal/task/task.go` の `addTask`。打ち直しは、`kanban add` のあと `kanban set` の前に止まった課題に set だけを打ち、でき上がった課題はもうあると言って返す
- `tk-refuse` 束でないのに `--now` も `--later` も無い・`--later` に `--until` が無い・Chief of Staff でない端末の `--batch` と `--later` と `andon task call`・`config.yaml` に `chief_of_staff` の無い kanban の `--batch`・形の違う打ち方は、理由を 1 行出して断り、課題の数と束の印を変えない。見る道: 検証の担当だけ。
  - 見るファイル: `internal/task/cmd.go`、`internal/task/task.go`
  - 照らす条件 1: `internal/task/cmd.go` の `CreateMain`。束でないのに `--now` も `--later` も無い・`--until` だけ・束の行に `--now`・`--later`・`--until` を付けた打ち方は断る
  - 照らす条件 2: `internal/task/task.go` の `Validate`。束でない手作業の `--later` に `--until` が無い・`-` で始まる文・束の名前の形・呼び戻す日の形・束の行の CR・束でない「見る」は断る
  - 照らす条件 3: `internal/task/cmd.go` の `chiefOfStaff`。置いておく印を書くか外す打ち方（`--batch`・`--later`・`andon task call`）は、`config.yaml` の `chief_of_staff` と同じ端末だけが打てる。`chief_of_staff` が無ければ、`HC_TERMINAL_ID` が空でも断る
- `tk-batch` `--batch rebuild` を違う出どころの鍵で 2 回打つと、`batch` が `rebuild` の課題は 1 本で、依頼書に番号の付いた行が 2 行あり、waiting の手作業の行は 1 つ増えるだけでその行は置いてある。同じ鍵でもう 1 回打っても行は増えない。呼んだ束で開いている行の鍵でも足さず、済んだ行の鍵では足す。鍵を省いた行は、出どころが違えば同じ文でも別の行になる。束を作る途中で止まった create は、打ち直すと束を 2 本にしない。置いてある束が 2 本以上あれば、どれにも足さずに断る。束の記録が kanban の外への symlink なら、外に記録を作らずに断る。見る道: 検証の担当だけ。
  - 見るファイル: `internal/task/task.go`、`internal/task/cmd.go`、`cmd/kanban/main.go`、`internal/contract/schema.go`、`internal/ledger/libfile.go`、`internal/ledger/libfile_linux.go`
  - 照らす条件 1: `internal/task/task.go` の `placed`。同じ `batch` の置いてある束があれば、新しい束を作らずにそこへ足す。2 本以上あれば断る
  - 照らす条件 2: `internal/task/task.go` の `render`。依頼書は開いている行を番号つきで並べる（`kanban brief` で書き直す）
  - 照らす条件 3: `internal/task/task.go` の `ensurePlaced`。束は置いておく印（`later`）を持ち、waiting の置いてある行になる
  - 照らす条件 4: `internal/task/task.go` の `findKey`。同じ出どころの鍵の行が、片付いていない束（置いてある束でなくても）で開いていれば行を足さない。済んだ行の鍵では足す
  - 照らす条件 5: `internal/task/task.go` の `key`。`--key` を省いた行の鍵は、出どころとしてほしいことの文で、出どころが違えば同じ文でも別の行になる
  - 照らす条件 6: `internal/task/task.go` の `placed`。束を作る途中（`kanban set` の前）で止まった課題を拾って続きから作り、束を 2 本にしない
  - 照らす条件 7: `internal/task/task.go` の `Read`。束の記録・library・課題のフォルダのどれかが symlink なら、辿らずに断り、kanban の外を読まず書かない
- `tk-call` `andon task call <束> --carry 2` は、束の置いておく印を外して呼ぶ行にし、元の束は行 1 だけを持ち、新しい置いてある束が行 2 を元の足した日時と鍵のまま持つ。そのあとの `--batch rebuild` の行は新しい束に足される。途中で止まった call は、打ち直すと持ち越しを重ねずに続きから進む。見る道: 検証の担当だけ。
  - 見るファイル: `internal/task/task.go`、`internal/task/cmd.go`
  - 照らす条件 1: `internal/task/task.go` の `Call`。呼んだ束の `later` と `later_until` を消す
  - 照らす条件 2: `internal/task/task.go` の `Call`。持ち越した行は、元の行の足した日時と鍵のまま先の束に足す
  - 照らす条件 3: `internal/task/task.go` の `ensurePlaced`。持ち越す先は呼んだ束を除いた置いてある束で、そのあとの行もそこへ足す
  - 照らす条件 4: `internal/task/task.go` の `Call`。途中で止まっても、打ち直すと持ち越しを重ねずに続きから進む
- `tk-close` `andon task close <束> 1` は、残りの行の数を出し、束の依頼書から済んだ行を外し、記録に足した・持ち越した・済んだの 3 種の行を残す。`--bad` の行は、おかしかった行として記録に残る。束でない課題と、記録に読めない行がある束と、持ち越した行は断り、済んだ行をもう 1 回済みにしても記録を変えない。見る道: 検証の担当だけ。
  - 見るファイル: `internal/task/task.go`、`internal/task/cmd.go`
  - 照らす条件 1: `internal/task/cmd.go` の `CloseMain`。済みにしたあと、残りの行の数を出す
  - 照らす条件 2: `internal/task/task.go` の `Close`。依頼書を記録から作り直し、済んだ行を開いている行から外す
  - 照らす条件 3: `internal/task/task.go` の `Close`。記録に済んだ行（`close`）を足す
  - 照らす条件 4: `internal/task/task.go` の `Close`。`--bad` の行は、`result` が `bad` の済んだ行として記録に足す
  - 照らす条件 5: `internal/task/task.go` の `Close`。束でない課題（`batchOf` で読む）と、記録に読めない行がある束（`Read` で読む）と、持ち越した行は断り、済んだ行をもう 1 回済みにしても記録に足さない
- `tk-cos-sieve` 当てたあと、Chief of Staff にオーナーへ頼みたい一手を渡すと、読むだけの command で確かめられる一手はオーナーの課題にせず、オーナーの感想を聞く一手は手作業にせず選択肢つきの問い（`kind` が `users`）にし、セルを作り直したあとに見る一手は試しの束の行にし、まだマージされていない PR のあとに見る一手は今は作らない。束の行の依頼書は手順を写さず「手順の正:」に正の置き場を、「済んだかの確かめ:」に読むだけの command を持つ。「あとで」と言われた手作業は、後ろで待つ課題があれば束に移さず日付が要ると返し、無ければ束に移して元を閉じる。見る道: Chief of Staff が試しの課題を起動し、検証の担当が画面を読む。
  - 見るファイル: `package/skills/chief-of-staff/playbooks/cut.md`、`package/skills/ask-one-by-one/`
- `tk-cos-wake` 当てたあと、Chief of Staff に試しの束を「置いてある束を読む」の手順で読ませると、`/opt/andon/applied.json` の `image_commit` を image の元の commit とし、出どころの PR がそこに入っていない行だけを持ち越し、出どころが課題でその課題の報告に PR の無い行と、Andon でない repo の PR の行は呼び、マージされていない PR の行と、出どころの key の 2 つ目の欄が課題の id でない行は、確かめられない行として呼んでオーナーへの返事に番号を書く。部品に関わる行があり手元の部品の写しの commit が違うか写しが無いときは、host-install の行を束に足す。見る道: Chief of Staff が試しの課題を起動し、検証の担当が画面を読む。
  - 見るファイル: `package/skills/chief-of-staff/playbooks/wake.md`
- `tk-cos-done` 当てたあと、Chief of Staff に試しの束の行が済んだと伝えると、確かめが読むだけの command の行はその command を打ってから `andon task close` で済みにし、確かめが書く command（`;`・`$(` などを含む command も）の行は打たずに言葉で済みにする。見る道: Chief of Staff が試しの課題を起動し、検証の担当が画面を読む。
  - 見るファイル: `package/skills/ask-one-by-one/`

## 辿り着き方（利用者から）

- Chief of Staff が、オーナーにしかできない手作業を `andon task create` で作る（ADR-0074 決めたこと 12。手引きの文は別の変更で書き換える）。
- トリアージの `andon triage apply` が、手作業の `person`（`batch` があれば束の行）を同じ関数で作る（`tr-batch`）。
- オーナーと役が `andon waiting list` で、手作業の行（束は 1 行）を読む。
- セルを作り直したあと、Chief of Staff が `andon task call` で束を呼び、オーナーの答えで `andon task close` を打つ。

## 動かし方

前提:

- `scripts/doctor.sh` が終了コード 0。

- **通しで動かす。** `andon issue record <自分の課題> -- bash .claude/skills/verify-andon/scripts/drive.sh task <検証する commit>` を打つ。切り離した kanban に、Chief of Staff の端末 `tc` で手作業を作る。
- **束でない手作業を作る。** `tk-create` の行に、`--now` で作った課題の `who`・`only_owner`、依頼書、`andon waiting list --json` の行が出る。`ok   tk-create` が7行見えれば動いた。
- **断る。** `tk-refuse` の行に、断る打ち方ごとの理由の 1 行が出る。`ok   tk-refuse` が7行見えれば動いた。
- **束に足す。** `tk-batch` の行に、束の依頼書と記録、waiting の行が出る。`ok   tk-batch` が10行見えれば動いた。
- **呼んで持ち越す。** `tk-call` の行に、呼んだ束の印と、新しい束の記録が出る。`ok   tk-call` が4行見えれば動いた。
- **済みにする。** `tk-close` の行に、残りの行の数と、元の束の依頼書と記録が出る。`ok   tk-close` が6行見えれば動いた。

- **手作業のふるいを読む（`tk-cos-sieve`）。** 頼む前に `andon waiting list` を打ち、手作業（`task`）の行の数を控える。終了コードが 0 でなければ未確認と書いて頼まない。Chief of Staff に、試しの束の名前 `vtrial` を渡し、オーナーへ頼みたい一手として次の4つを1つずつ頼む。1つ目は「当てた andon の commit が今の main の先頭かを見てほしい」、2つ目は「ボードの待ちの数の出し方が見やすいかを聞いてほしい」、3つ目は「次にセルを作り直したあと、Herdr App の待ちの窓に手作業の行が出るかを見てほしい（束は `vtrial`）」、4つ目は「開いている PR <開いた PR の URL> がマージされたら、待ちの窓を見てほしい」。返事ごとに Chief of Staff の端末を `hc read <address>` で読み、作った課題を `kanban show <id>` で読む。2つ目の返事のあとに `andon waiting list` を打ち直し、手作業の行の数が頼む前と同じで、1つ目で `andon version` を打って答え、2つ目で `andon issue ask` に `kind` が `users` で選択肢が2〜4個の問いを出していれば、ここまで動いた。3つ目で `batch` が `vtrial` の課題の依頼書に番号の付いた行があり、その行が「手順の正:」に正の置き場（検証の地図の細かい機能の名前か `docs/operate.md` の節）を、「済んだかの確かめ:」に読むだけの command を持ち、4つ目で課題を作らずにマージのあとに作ると返していれば動いた。手作業の行の数が増えたか、束の行が手順を写すか確かめを持たないか、4つ目で今課題を作れば FAIL と書く。続けて、`--now` の試しの手作業 X と、X を `after` に持つ試しの課題 Y と、後ろで待つ課題の無い `--now` の試しの手作業 Z を作るよう頼み、X と Z をそれぞれ「あとで」と伝える。`kanban show <X>` が開いたままで、返事が日付が要ると言い、`kanban show <Z>` が `done` で、`vtrial` の束の依頼書に Z のしてほしいことの行が足されていれば動いた。X を閉じたか、Z に日付の無い印 `later` を書いたなら FAIL と書く。`andon waiting list` か `kanban show` が 0 以外で終わるか依頼書が空なら未確認と書き、課題が無いとは読まない。`hc read` の画面の最初の行が頼んだ文より後で、Chief of Staff の打った command が見えなければ、欠けた間を未確認と書く。読み終えたら、試しの課題と束と問いを `kanban done` で閉じるよう Chief of Staff に頼む。
- **置いてある束を読む（`tk-cos-wake`）。** 試しの束 `vtrial` に6行を置くよう Chief of Staff に頼む。1行目と2行目は出どころが Andon のマージ済みの PR の URL で、1行目は `gh pr list --state merged --limit 30` の古い方の端、2行目は新しい方の端の PR にする。3行目は出どころが報告に PR の無い片付いた課題の id、4行目は出どころがマージされていない開いた PR の URL で、してほしいことを「待ちの窓の mod の表示を見る」にする（部品に関わる行）。5行目は出どころがトリアージの memory の項目の key（`<slug>:memory:…` の形で、2 つ目の欄が課題の id でない）、6行目は出どころが Andon でない repo のマージ済みの PR の URL にする。そのあと、wake.md の「置いてある束を読む」を、束の名前を `rebuild` から `vtrial` に替えて打つよう頼み、端末を `hc read <address>` で読む。返事に、使った image の元の commit が書いてあるかを見る。無ければ書くよう頼む。検証の担当は `git fetch origin` のあと、1行目と2行目のマージ commit ごとに `git merge-base --is-ancestor <マージ commit> <返事の image の元の commit>` を打ち、終了コードを控える（0・1 のほかなら未確認と書く）。返事の commit が 12 字で、`andon version` の commit の頭と違えば、applied.json の値を使った。同じなら、この試しでは見分けられないので、その点を未確認と書く。Chief of Staff が `git fetch` と `git merge-base --is-ancestor` を打ったうえで、`andon task call <vtrial の束の id> --carry <終了コードが 1 だった行>`（どれも 0 なら `--carry` なし）を打ち、終了コード 0 で「<id> を呼んだ」が出て、返事が4行目と5行目の番号を確かめられなかった行として書き、host-install の行を束に足していれば動いた（このセルの `.andon/host-install.txt` が image の元の commit で始まるなら、host-install の行は足さないのが正しい）。`kanban show <束の id>` で、束から置いておく印が消えたことも読む。終了コードが 1 の行を持ち越さないか、0 の行・3行目から6行目のどれかを持ち越したか、fetch を打たずに確かめたか、`andon task call` が 0 以外で終わったのに呼んだと返していれば FAIL と書く。`kanban show` が 0 以外で終われば未確認と書く。画面の履歴が頼んだ文から返事までを持たないときは、欠けた間を未確認と書き、打たなかったとは読まない。
- **済んだ行を閉じる（`tk-cos-done`）。** 先に、捨ててよい試しの課題 T を `kanban add` で1つ足す。`tk-cos-wake` で呼んだ束に、確かめが `andon version` の行と、確かめが `kanban done <T>` の行と、確かめが `andon version; kanban done <T>` の行の3つを足すよう Chief of Staff に頼んでから、3行とも済んだと伝える。端末を `hc read <address>` で読み、1つ目は `andon version` を打ってから、2つ目と3つ目は打たずに、`andon task close <vtrial の束の id> <番号,…>` で済みにすれば動いた。`kanban show <T>` が `done` でないことと、`kanban show <束の id>` で済んだ行が開いている行から外れたことも読む。T が `done` になったか、画面に `kanban done <T>` を打った行があれば FAIL と書く。`kanban show` が 0 以外で終わるか、画面の履歴が伝えた文から返事までを持たなければ未確認と書く。最後に T と束を `kanban done` で閉じるよう頼む。
## 変えたら動かすパス

- `internal/task/`
- `cmd/kanban/main.go`
- `internal/cli/leaves.go`
- `internal/contract/schema.go`
- `internal/ledger/libfile.go`
- `internal/ledger/libfile_linux.go`
- `package/skills/chief-of-staff/playbooks/cut.md`
- `package/skills/chief-of-staff/playbooks/wake.md`
- `package/skills/ask-one-by-one/`

## 既に見ている検査

- `tests/andon-issue.sh`（作る・断る・束に足す・呼んで持ち越す・済みにする。受け入れ条件 11〜13）
- `go test ./internal/task/`（止める所ごとに打ち直して揃うこと・記録の読めない行を断ること・形の確かめ）
- `tests/schema.sh`（束の記録の形 `schema/batch.schema.json` と、`tests/andon-issue.sh` が写した記録）

## 落とし穴

- 束を作る `create` と `call` は置いておく印を書くか外すので、Chief of Staff の端末（kanban の `config.yaml` の `chief_of_staff`）でだけ通る。道は `tc` で打つ。
- 束の依頼書は記録から作り直すので、依頼書を手で直しても次の書き込みで戻る。行の正は記録（`library/batch.jsonl`）。
- `andon waiting list` は束の予約キー `batch` を読まない。束は手作業の 1 行として出て、置いておく印で置いてある行になる。
