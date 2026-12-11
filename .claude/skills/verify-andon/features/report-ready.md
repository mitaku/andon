# 報告と ready

担当が走らせた記録を撮り（`andon issue record`）、報告を書き（`andon issue report`）、終わったと kanban に返す（`andon issue submit`）道。`submit` は報告・PR の head・問い・レビューを確かめてから課題を `review` に入れ、足りなければ理由1行で断って課題を `doing` のままにする。

## 細かい機能

- `rr-record` 走らせた記録 `runs/<n>.json` と出力 `runs/<n>.log` が残り、commit と commit していない変更の有無を持つ。見る道: 検証の担当だけ。
  - 見るファイル: `internal/issue/record.go`、`internal/contract/runs.go`、`schema/run.schema.json`
- `rr-norepo-record` repo の無い課題の kanban の `worktree` は、担当が旗を付けずに打った `kanban start` が書いたセルの repo の根で、課題の worktree でない。`andon issue record` は、repo の無い課題の command をその根でなく打った所（作業フォルダ `issues/<id>`）で走らせ、repo のある課題の command は kanban の `worktree` で走らせる。見る道: 検証の担当だけ。
  - 見るファイル: `internal/issue/record.go`、`internal/ledger/ledger.go`
  - 照らす条件 1: `internal/ledger/ledger.go` の `Worktree`。課題に repo が無ければ、kanban の `worktree` を返さない
  - 照らす条件 2: `internal/ledger/ledger.go` の `Worktree`。課題に repo があれば、kanban の `worktree` を返す
  - 照らす条件 3: `internal/issue/record.go` の `record`。`Worktree` が空なら、command を打った所で走らせる
- `rr-ready-refuse` 報告の無い `submit` は断り、課題は `doing` のまま。見る道: 検証の担当だけ。
  - 見るファイル: `internal/issue/transition.go`、`internal/process/process.go`、`process/states/issue.yaml`
- `rr-report` 報告が `report.json`（commit は HEAD・`pr`・`acceptance[].run`）と `report.md` になる。PR の branch が課題の `branch` と違えば（ほかの課題の PR）、`report --pr` は書かずに断り、前の報告から引き継ぐ pr なら外す。人が読む報告に見出し「## Report」の行が無ければ（本文が消えて PR の行だけが残ったもの）、`report` も、前の報告を引き継ぐ `review-request` も、書かずに断る。見る道: 検証の担当だけ。
  - 見るファイル: `internal/issue/issue.go`、`internal/contract/contract.go`、`internal/contract/schema.go`、`schema/report.schema.json`
- `rr-carry` `--pr` だけか一部のキーだけの `--data` で報告を打ち直しても、渡さなかったキー（`acceptance`・`next` など）は前の `report.json` から引き継ぎ、引き継いだキーの名前を1行で出す。空の配列で渡したキーは取り下げ、次の打ち直しでも戻らない。前の `report.json` が読めなければ、引き継ぐはずのキーを名指して書かずに断り、全部渡せば引き継がなかったことを1行で出して書く。`andon issue report --help` も、--data に無いキーはどれも前の report.json から引き継ぐと言う。見る道: 検証の担当だけ。
  - 見るファイル: `internal/issue/issue.go`、`internal/issue/leaves.go`、`package/skills/worker/`
  - 照らす条件 1: `internal/issue/issue.go` の `carryReport`。渡さなかったキーを前の `report.json` から写す
  - 照らす条件 2: `internal/issue/issue.go` の `report`。引き継いだキーの名前を1行で出す
  - 照らす条件 3: `internal/issue/issue.go` の `carryReport`。空の配列で渡したキーは引き継がない
  - 照らす条件 4: `internal/issue/issue.go` の `report`。前の `report.json` が読めず、渡していないキーがあれば、そのキーを名指して書かずに断る
  - 照らす条件 5: `internal/issue/issue.go` の `report`。前の `report.json` が読めなくても、キーを全部渡せば書き、引き継がなかったことを1行で出す
  - 照らす条件 6: 地図の「`andon issue report --help` も、--data に無いキーはどれも前の report.json から引き継ぐと言う」。help の文が全部のキーの引き継ぎを言う
- `rr-report-url` 報告がローカルの tray に届けば、`andon issue report` は報告の URL を出力の1行（`tray に送った: <URL>`）に出す。届かなければ、URL の行を出さずに理由を出し、報告は書く。見る道: 検証の担当だけ。
  - 見るファイル: `internal/issue/issue.go`
  - 照らす条件 1: `internal/issue/issue.go` の `sendTray`。届いた報告の URL を1行で出す
  - 照らす条件 2: `internal/issue/issue.go` の `sendTray`。届かなければ URL の行を出さない
  - 照らす条件 3: `internal/issue/issue.go` の `sendTray`。出す URL は送り先の答えの URL そのもので、宛先から組み立てない
- `rr-rebuttal` gate がレビューを求める課題（`review: off` でも差分がレベル B・C）の1回目の `review-request` は、報告の `## Report` の節（`###` からの小見出しを含む）に反論の段の行（`反論: …。疑い N 件`。件数は数字。コードフェンス・4字下げのコードブロック・HTML の注釈の中は数えない）が無ければ、`report.json` も報告も書かずに断り、行があれば頼む。2回目からは求めない。見る道: 検証の担当だけ。
  - 見るファイル: `internal/issue/issue.go`、`package/skills/worker/`
- `rr-request-help` `andon issue review-request --help` は、報告の `## Report` に求める行を言う。1回目は反論の段の行が無ければ断ると言う。行の形は `反論: …。疑い N 件 …` である。検証の地図を持つ repo の1回目は検証の道の行も求めると言う。Must fix 以上の critical・major が返った頼み直しは変種の行を求めると言う。見る道: 検証の担当だけ。
  - 見るファイル: `internal/issue/leaves.go`
  - 照らす条件 1: 地図の「1回目は反論の段の行が無ければ断ると言う」。help の文が1回目の反論の段の行を言う
  - 照らす条件 2: 地図の「検証の地図を持つ repo の1回目は検証の道の行も求めると言う」。help の文が地図を持つ repo の1回目の検証の道の行を言う
  - 照らす条件 3: 地図の「Must fix 以上の critical・major が返った頼み直しは変種の行を求めると言う」。help の文が頼み直しの変種の行を言う
- `rr-variants` 前の回のレビュー（レビュアーの課題の `findings.json`）に Must fix 以上の critical・major が返ったあとの `review-request` は、報告の `## Report` の節に、前の回のレビューの課題を名指す変種の行（`変種: <前の回のレビューの課題> の指摘のうち直した N 件。当てた変種 V 件 …`。件数は int に収まる数字で、V は N 以上。コードフェンス・4字下げのコードブロック・HTML の注釈の中は数えない）が無ければ、`report.json` も報告も書かずに断り、行があれば頼む。前の回が minor 以下だけなら求めず、Must fix が critical なら前の回の major だけでも求めない（前の回の指摘は Must fix 以上だけを数える）。報告の `当て直し:` の行は見ない。前の回は、gate がレビューに数えるレビュアーの課題（Chief of Staff か dispatcher が足し、実装と別ブランドの `*-review`）から、回の番号（`<id>-rN` の N）で選ぶ。`review_request.previous` に書く前回の commit も、レビュアーの課題から回の番号で選び、番号が同じ（番号の無い課題どうし）なら `updated` の新しいほうを選ぶ。古い回に `kanban set` を打って `updated` が新しくなっても、前回はずれない。在るのに読めないレビュアーの課題の `findings.json`（壊れた JSON・形が違う・フォルダ・行き先の無い symlink・読む権限が無い）は、どの回のものでも回の前回と前の回のレビューに数えず、黙って飛ばさずに課題と理由を stderr に名指し、報告の `## レビュー依頼` の行にも書いて頼む（dispatcher が結果を残さずに返ったと数えてレビュアーを起動し直すので、頼み直しは断らない）。無い `findings.json`（結果を残さずに返ったレビュアー）は今までどおり名指さずに飛ばして頼める。見る道: 検証の担当だけ。
  - 見るファイル: `internal/issue/issue.go`、`package/skills/worker/`
  - 照らす条件 1: `internal/issue/issue.go` の `variantLine`。前の回のレビューの課題を名指す変種の行が無ければ、頼み直しを断る
  - 照らす条件 2: `internal/issue/issue.go` の `variantLine`。当てた変種が直した指摘の数に届かない行は、足りる行と数えない
  - 照らす条件 3: `internal/issue/issue.go` の `mustFixFindings`。前の回の指摘が minor だけなら、変種の行を求めない
  - 照らす条件 4: `internal/issue/issue.go` の `rounds`。古い回に `kanban set` を打って `updated` が新しくなっても、前回の commit は回の番号の大きい回のものを選ぶ
  - 照らす条件 5: `internal/issue/issue.go` の `variantLine`。直した数か当てた変種の数が int に収まらなければ、桁があふれて小さい数に読まずに断る
  - 照らす条件 6: `internal/issue/issue.go` の `rounds`。在るのに読めない（`contract.ReadFindings` が誤りを返し、無いのでない）レビュアーの課題の `findings.json` は、どの回のものでも数えずに返し、`reviewRequest` が課題と理由を名指して頼む
  - 照らす条件 7: `internal/issue/issue.go` の `rounds`。無い `findings.json`（結果を残さずに返ったレビュアー）は名指さずに飛ばし、回と前回の commit を読めるレビュアーの課題から決めて頼み直せる
  - 照らす条件 8: `internal/issue/issue.go` の `mustFixFindings`。Must fix が critical なら、前の回の指摘が major だけでも変種の行を求めない
- `rr-paths` 検証の地図（`.claude/skills/verify-andon/features/README.md`）を commit に持つ repo の、gate がレビューを求める課題の1回目の `review-request` は、報告の `## Report` の節に、足した分岐の数の行（`検証の道: 足した分岐 N 件`。件数は数字）と、1 から N までの分岐ごとの行（`分岐 k: <何>。道: `<細かい機能>`` か `道: 打たない（<理由>）`）が無ければ、`report.json` も報告も書かずに断り、足りないもの（行の無い分岐の番号・数を超える分岐の番号・地図の「## 細かい機能」に無い名前・理由の無い「打たない」・道の無い行）を名指す。§7 の雛形の行を注釈ごと写しただけの行は数の行と読まない。地図の機能のファイルが読めなければ、地図が無いと取り違えずに断る。足した分岐の数と分岐の番号は 200 までで、超えれば断る。行が揃えば頼む。地図を持たない repo と2回目からは求めない。見る道: 検証の担当だけ。
  - 見るファイル: `internal/issue/issue.go`、`package/skills/worker/`
  - 照らす条件 1: `internal/issue/issue.go` の `pathsProblem`。足した分岐の数の行が無ければ、1回目を断る
  - 照らす条件 2: `internal/issue/issue.go` の `pathsProblem`。1 から数までの分岐の行が揃わなければ、行の無い分岐の番号を名指して断る
  - 照らす条件 3: `internal/issue/issue.go` の `pathsProblem`。分岐の道が地図の細かい機能に無い名前なら、その名前を名指して断る
  - 照らす条件 4: `internal/issue/issue.go` の `verifyMap`。地図を commit に持たない repo の1回目は、足した分岐の行を求めない
  - 照らす条件 5: `internal/issue/issue.go` の `pathsProblem`。「打たない」の理由が無いか雛形の `<…>` のままなら断る
  - 照らす条件 6: `internal/issue/issue.go` の `pathsProblem`。分岐の行の番号が足した分岐の数を超えれば、数を直すよう断る
  - 照らす条件 7: `internal/issue/issue.go` の `pathsProblem`。分岐の行に道の段が無いか、細かい機能の名前も「打たない」も無ければ断る
  - 照らす条件 8: `internal/issue/issue.go` の `verifyMap`。地図の機能のファイルが読めなければ、地図が無いと取り違えずに断る
  - 照らす条件 9: `internal/issue/issue.go` の `smallCount`。足した分岐の数と分岐の番号が上限（200）を超えれば、桁があふれて小さい数に読まずに断る
- `rr-ready-report` 報告の課題（Chief of Staff が `deliverable=report` を書いた課題）で `pr` の無い報告の `submit` は、`kanban review <id>` で返すと案内して断り（`--pr` を案内しない）、課題は `doing` のまま。手で打った `andon issue gate` も回さずに終了コード 3 で、gate の記録を書かない（ADR-0066 決めたこと 8）。見る道: 検証の担当だけ。
  - 見るファイル: `internal/issue/issue.go`、`internal/ledger/ledger.go`、`internal/gate/gate.go`
- `rr-acceptance` 課題の予約キー `acceptance` が名指す受け入れ条件の番号のうち、報告に行の無い番号だけを名指して `submit` が断る。番号は数字だけの形（`1`）と A を付けた形（`A1`）を同じ番号と読む。見る道: 検証の担当だけ。
  - 見るファイル: `internal/issue/issue.go`、`internal/contract/runs.go`
- `rr-stacked` Chief of Staff の端末が `stacked_on`・`stacked_base` を書いた課題（積んだ課題）は、`after` の前の課題が `review` のままでも `kanban start` で `doing` に入り、`after` は残る。担当の端末が自分で書いたキーは信じず、前の課題を待つ相手に数えて断る（ADR-0067 決めたこと 5）。見る道: 検証の担当だけ。
  - 見るファイル: `cmd/kanban/ledger.go`、`internal/ledger/stacked.go`、`internal/ledger/ledger.go`、`schema/issue-keys.schema.json`
- `rr-unreadable` `issue.yaml` が kanban の外を指す symlink の課題と、alias を開くと膨らむ `issue.yaml` の課題と、alias なしで 32 段より深く入れ子にした `issue.yaml` の課題を、`kanban list --json --all` と `kanban lint` が理由つきの読めない課題として並べ（空や 0 件と取り違えない）、ほかの課題は読む。`brief.md` か `report.md` が symlink の課題の `kanban show` は外の中身を出さずに断り、alias を開くと膨らむ `questions.yaml` と、alias なしで 32 段より深く入れ子にした `questions.yaml` は `kanban show --json` の `questionsBroken` に出る。`questions.yaml` に mapping でない要素があれば、`kanban show --json` は読めた問いを `questions` に出したまま、`questionsBroken` にその要素を名指し、文の出力の `kanban show` は問いの数の行に `; unreadable (…)` でその要素を名指す（問いがそれだけだと取り違えない）。見る道: 検証の担当だけ。
  - 見るファイル: `cmd/kanban/ledger.go`、`cmd/kanban/yamldoc.go`、`cmd/kanban/main.go`、`cmd/kanban/questions.go`
  - 照らす条件 1: `cmd/kanban/ledger.go` の `readTask`。`issue.yaml` が symlink なら、辿らずに読めない課題にする
  - 照らす条件 2: `cmd/kanban/yamldoc.go` の `checkAliases`。`issue.yaml` の alias を開いて増える大きさが上限を超えたら、読めない課題にする
  - 照らす条件 3: `cmd/kanban/main.go` の `cmdShow`。`report.md` が symlink なら、`show` は外の中身を出さずに断る
  - 照らす条件 4: `cmd/kanban/questions.go` の `readQuestions`。`questions.yaml` の alias を開いて増える大きさが上限を超えたら、`questionsBroken` に出す
  - 照らす条件 5: `cmd/kanban/main.go` の `cmdShow`。`brief.md` が symlink なら、`show` は外の中身を出さずに断る
  - 照らす条件 6: `cmd/kanban/main.go` の `cmdShow`。`questions.yaml` に mapping でない要素があれば、読めた問いを出したまま、`questionsBroken` にその要素を名指す
  - 照らす条件 7: `cmd/kanban/main.go` の `cmdShow`。`questions.yaml` に mapping でない要素があれば、文の出力の問いの数の行に、その要素を名指す unreadable を添える
  - 照らす条件 8: `cmd/kanban/yamldoc.go` の `checkAliases`。`issue.yaml` が alias なしで 32 段より深く入れ子なら、読めない課題にする
  - 照らす条件 9: `cmd/kanban/questions.go` の `readQuestions`。`questions.yaml` が alias なしで 32 段より深く入れ子なら、`questionsBroken` に出す
- `rr-root-unread` `KANBAN_ROOT` なしで repo の checkout から打つ kanban は、`projects/` の下で `repos` がその repo を持つプロジェクトに書く。隣のプロジェクトの `config.yaml` が読めない（32 段より深い・YAML でない・`kanban/` を探索できない）なら、隣を外して残りを唯一と取り違えず、読めない `config.yaml` を名指して断り、何も書かない。見る道: 検証の担当だけ。
  - 見るファイル: `cmd/kanban/ledger.go`、`internal/ledger/config.go`
  - 照らす条件 1: `cmd/kanban/ledger.go` の `projectsFor`。読めない `config.yaml` と探索できないプロジェクトを候補から外さず、名指して断る
  - 照らす条件 2: `internal/ledger/config.go` の `ReadConfig`。上限より深い `config.yaml` は読めないものにする
- `rr-restack` 積んだ課題の前の課題が `done` になると、`submit` は「先に andon issue restack で載せ替える」と断る。担当が `andon issue restack <id>` を打つと、自分の commit だけが既定の branch の先に載り、PR の向き先の付け替えが push より先に打たれ、draft が外れ、`stacked_on`・`stacked_base`・`restack_onto` が消える。前の課題がまだ `done` でなければ何も変えずに 0（ADR-0067 決めたこと 12・13）。見る道: Chief of Staff が試しの課題を起動し、検証の担当が画面を読む。
  - 見るファイル: `internal/issue/restack.go`、`internal/issue/issue.go`、`internal/issue/leaves.go`、`internal/cli/leaves.go`、`package/skills/worker/`
- `rr-start-worktree` `kanban start <id> --worktree <dir>` は、dir の外で打っても、dir の checkout から branch と worktree を書く。dir が git の checkout でなければ、終了コード 1 と理由1行（`--worktree <dir> is not a git checkout`）で断り、`issue.yaml` と `log.jsonl` を変えない。dispatcher がレビュアーの `kanban start` に detached worktree を渡す口。見る道: 検証の担当だけ。
  - 見るファイル: `cmd/kanban/main.go`
  - 照らす条件 1: `cmd/kanban/main.go` の `startWorktree`。git の checkout でない置き場を断る
  - 照らす条件 2: 地図の「`issue.yaml` と `log.jsonl` を変えない」。断ったときは何も書かない
  - 照らす条件 3: 地図の「dir の checkout から branch と worktree を書く」。打った所でなく dir の checkout を読む
- `rr-phase` `kanban phase add <id> "<title>"` は `config.yaml` の `phases` の末尾に1行足し、同じ id の add は id を名指す1行で断る。`kanban phase set` は title を直し、並びを変えない。`kanban add --phase` と `kanban set phase=` は、phases に無い id を断る。断る理由の1行は、phases に無いことを言う。`kanban phase rm` は、その id を持つ課題があると、片付いた課題でも、課題の数を言う1行で断る。課題の無い行の `phase rm` は行を消し、ほかの行の並びは残す。`--json` は id と title を出す。`kanban/issues` が読めないときの `phase rm` と、書くと `config.yaml` が読めなくなる書き込みは、理由1行で断って書かない。狙いの行を Chief of Staff が書く口（ADR-0075 決めたこと 14）。見る道: 検証の担当だけ。
  - 見るファイル: `cmd/kanban/phase.go`、`cmd/kanban/main.go`
  - 照らす条件 1: `cmd/kanban/phase.go` の `cmdPhase`。同じ id の add を断る
  - 照らす条件 2: 地図の「同じ id の add は id を名指す1行で断る」。理由の1行が id を名指す
  - 照らす条件 3: 地図の「`kanban phase set` は title を直し、並びを変えない」。行は元の所に残る
  - 照らす条件 4: `cmd/kanban/phase.go` の `checkPhase`。`kanban add --phase` の phases に無い id を断る
  - 照らす条件 5: 地図の「断る理由の1行は、phases に無いことを言う」。`kanban add --phase` の理由が phases に無いことを言う
  - 照らす条件 6: 地図の「`kanban add --phase` と `kanban set phase=` は、phases に無い id を断る」。`kanban set phase=` も断る
  - 照らす条件 7: `cmd/kanban/phase.go` の `cmdPhase`。phase rm は、その id を持つ課題が片付いていても断る
  - 照らす条件 8: 地図の「課題の数を言う1行で断る」。理由の1行が課題の数を言う
  - 照らす条件 9: `cmd/kanban/phase.go` の `cmdPhase`。phase set の phases に無い id を断る
  - 照らす条件 10: 地図の「課題の無い行の `phase rm` は行を消し、ほかの行の並びは残す」。行が消え、残りの並びは変わらない
  - 照らす条件 11: 地図の「`--json` は id と title を出す」。phase add の `--json` の出力が id と title を持つ
  - 照らす条件 12: `cmd/kanban/phase.go` の `cmdPhase`。`kanban/issues` が読めないと phase rm を断る
  - 照らす条件 13: 地図の「書くと `config.yaml` が読めなくなる書き込みは、理由1行で断って書かない」。alias が指す title の phase set を断る
- `rr-ready` 揃った報告の `submit` で課題が `review` に入り、kanban の履歴に担当の端末の行が残る。見る道: 検証の担当だけ。
  - 見るファイル: `internal/issue/issue.go`、`internal/issue/leaves.go`、`internal/issue/transition.go`、`internal/ledger/ledger.go`、`internal/ledger/id.go`、`internal/ledger/config.go`、`internal/ledger/review.go`、`internal/gate/review.go`、`internal/gate/gate.go`、`cmd/andon/main.go`、`internal/cli/cli.go`、`internal/cli/leaves.go`、`cmd/kanban/ledger.go`、`cmd/kanban/lock_unix.go`、`cmd/kanban/main.go`、`cmd/kanban/paths.go`、`cmd/kanban/rename_other.go`、`cmd/kanban/yamldoc.go`

## 辿り着き方（利用者から）

- 担当が自分の worktree で `andon issue record <id> -- <command>` を打つ。
- 担当が `andon issue report <id> --pr <url> --data '<json>'` に報告の Markdown を標準入力で渡す。
- 担当が `andon issue submit <id>` を打つ。

## 動かし方

前提:

- `scripts/doctor.sh` が終了コード 0。
- 自分の課題が `doing`（記録を撮るため）。

- **通しで動かす。** `andon issue record <自分の課題> -- bash .claude/skills/verify-andon/scripts/drive.sh report-ready <検証する commit>` を打つ。切り離した kanban に課題 `V-0001` を作り、担当の端末 `tw` として10の細かい機能を順に動かす。
- **記録を撮る。** `rr-record` の行に `andon issue record V-0001 -- git -C <worktree> log -1 --format=%H` が出る。`runs/1.json` の JSON（`exit_code` 0・`commit` が HEAD・`dirty` false）と `ok   rr-record` が見えれば動いた。
- **断られる。** `rr-ready-refuse` の行に `andon issue submit` の終了コード 1 と理由1行（`report.json が無い`）が出る。`ok   rr-ready-refuse` が見えれば動いた。
- **報告する。** 課題には `branch` を書いてある。偽の `gh` が初めにほかの branch（`other/branch`）を返すので、1回目の `rr-report` の行に `report --pr` の終了コード 1 と理由1行（`… この課題の PR でない …`）が出て、`report.json` は書かれない。続く `rr-report` の行で、ほかの課題の PR を入れた `report.json` を `--pr` を付けずに書き直し、「この課題の PR でないので引き継がない」の1行と、`pr` が空の `report.json` が出る。偽の `gh` を課題の branch に替えたあと、PR の行だけの報告を渡す `rr-report` の行に、終了コード 1 と理由1行（`… 見出し「## Report」の行が無い …`）が出て、`report.json` は変わらない。続けて `report.md` を PR の行だけに書き換えて `review-request` を stdin なしで打つ `rr-report` の行にも、同じ理由1行が出て、`report.json` は変わらない。最後の `rr-report` の行に、`report.json` の `commit`・`pr`・`acceptance` が出る。どちらも `ok   rr-report` が見えれば動いた。
- **報告の URL を出す（`rr-report-url`）。** `rr-carry` のあと、PUT に答えるだけの偽のローカルの tray（python の HTTP の口）を 127.0.0.1 の空いた番号に立て、切り離した HOME の tray の控え（`serve.json`）でそこを指す。偽の tray は宛先と違うオリジンの URL（`https://list.example.com/r/…`）で答える。送りを入れて（`ANDON_TRAY_OFF=0`）`andon issue report` を打つと、`rr-report-url` の行に、答えと同じ `tray に送った: https://list.example.com/r/…` が出る。偽の tray を止めて打ち直すと、終了コード 0 で、URL の行が無く、`ローカルの tray に送れない` の理由が出る。3つの `ok   rr-report-url` が見えれば動いた。そのあと控えを消す。
- **反論の段の行が無いと断られる。** 最後の `rr-report` の行（`report.json` に `pr` がある所）のあと、偽の `gh` の PR を `internal/issue/issue.go` の1行（レベル B）に替え、`## Report` に `反論:` の行の無い報告と、`反論:` の行を `## Remember` に置いた報告を stdin で渡して `review-request` を打つ。どちらの `rr-rebuttal` の行にも、終了コード 1 と理由1行（`1回目のレビューは反論の段（worker skill §4）を通してから頼む。…`）が出て、`report.json` は変わらない。続けて、`## Report` の小見出し `### 確認` の下に `反論: 自分で。疑いは major 以上 0 件。` を置いた報告で `review-request` を打つと、終了コード 0 で `report.json` の `review_request` の回が 1 になる。3つの `ok   rr-rebuttal` が見えれば動いた。
- **review-request の help を読む（`rr-request-help`）。** `rr-rebuttal` のあと `andon issue review-request --help` を打つ。`rr-request-help` の行に、1回目は反論の段の行が無ければ断る行・検証の地図を持つ repo の1回目の `検証の道:` の行・前の回に critical・major が返った頼み直しの `変種:` の行が出る。3つの `ok   rr-request-help` が見えれば動いた。
- **前の回に major が返ったあと、変種の行が無いと断られる。** 偽の PR はレベル B のまま、Chief of Staff の端末 `tc` が足したレビュアーの課題（`--round 1`）を端末 `tr` で返し、その `findings.json` に HEAD より前の commit（偽の sha）への major を1件置く。`反論:` の行だけの報告で `review-request` を打つと、`rr-variants` の行に終了コード 1 と理由1行（`前の回のレビュー <レビュアーの課題> に critical・major が返った。…`）が出て、`report.json` は変わらない。`直した 2 件。当てた変種 1 件。` の行で打つと、終了コード 1 と理由1行（`… 当てた変種（1 件）が、<レビュアーの課題> の指摘のうち直した数（2 件）より少ない。…`）が出て、`report.json` は変わらない。Chief of Staff の端末 `tc` が `must_fix=critical` を書き、`反論:` の行だけの報告で打つと、終了コード 0 で `report.json` の `review_request` の回が 2 になる。`must_fix=major` に戻し、続けて `変種: <レビュアーの課題> の指摘のうち直した 1 件。当てた変種 2 件 …` の行を置いた報告（`当て直し:` の行は置かない）で打つと、終了コード 0 で `report.json` の `review_request` の回が 2 になる。最後に 2 回目のレビュアーの課題を返し、minor だけを置き、1 回目のレビュアーの課題に `kanban set` を先の時刻（`DECK_NOW`）で打って `updated` を 2 回目より新しくする。`反論:` の行だけの報告で打つと、終了コード 0 で回が 3 になり、`review_request.previous` は 2 回目の `findings.json` の commit になる。続けて 3 回目のレビュアーの課題を返し、その `findings.json` を壊れた JSON・形が違う（commit が `abc`）・フォルダ・行き先の無い symlink・読む権限が無い（`chmod 000`。root で回すときは skip の行を出して打たない）にして1つずつ打つと、どれも終了コード 0 で、出力に `レビュアーの課題の library/findings.json が読めない: <3 回目のレビュアーの課題>（…）` が出て、報告の `## レビュー依頼` の行に `findings.json が読めない <3 回目のレビュアーの課題> は数えない` が入り、回は 4、`review_request.previous` は 2 回目の commit になる。形が違うときは理由に `commit が40桁・小文字でない` が出る。3 回目の `findings.json` を消し、1 回目の `findings.json` を壊して打つと、1 回目の課題を名指して頼め、前回は 2 回目の commit のまま。1 回目を戻して打つと、名指しの行が出ずに頼め、回は 4 になる。15 の `ok   rr-variants`（root で回すときは 14）が見えれば動いた。そのあと偽の PR を文書1行（レベル A）に戻す。
- **足した分岐の行が無いと断られる（`rr-paths`）。** `rr-variants` のあと、偽の PR はレベル B のまま、`.claude/skills/verify-andon/features/` に `README.md` と細かい機能 `vp-one`・`vp-two` を持つ機能のファイルを commit した別の worktree で課題を足し、偽の PR の head をその commit にする。`反論:` の行と、§7 の雛形の `検証の道:` の行を注釈ごと写しただけの報告で `review-request` を打つと、`rr-paths` の行に終了コード 1 と理由1行（`検証の地図を持つ repo の1回目のレビューは、足した分岐を数えて分岐ごとに検証の道を名指してから頼む（worker skill §4）。報告の ## Report に「検証の道: 足した分岐 N 件」の行 …`）が出て、`report.json` は変わらない。`足した分岐 2 件` で分岐 1 の行だけを置いた報告では理由に `分岐 2 の行が無い`、地図に無い名前 `vp-nope` を道に書いた報告では理由に `` `vp-nope` は、検証の地図 `` が出て、どちらも `report.json` は変わらない。理由が `<…>` のままの `打たない` では理由に `分岐 1 の行の「打たない」に理由が無い`、`足した分岐は 1 件` に分岐 2 の行も置いた報告では `分岐 2 の行があるが、「検証の道:」の行の足した分岐は 1 件`、道の無い分岐の行と名前も `打たない` も無い道（`道: あとで足す`）では道が無い旨の理由が出て、どれも `report.json` は変わらない。`足した分岐 18446744073709551616 件` では理由に `件は多すぎる` が出て、`report.json` は変わらない。`git show` だけ落ちる偽の `git` を `PATH` の先頭に置いて揃った報告で打つと、理由に `検証の地図（.claude/skills/verify-andon/features）が読めない` が出て、`report.json` は変わらない。続けて分岐 1 に `` `vp-one` ``、分岐 2 に `打たない（本物の端末が要る）` を書いた報告で打つと、終了コード 0 で `report.json` の `review_request` の回が 1 になる。最後に、地図を持たない worktree の別の課題で、`反論:` の行だけの報告で1回目を打つと、終了コード 0 で回が 1 になる。11 の `ok   rr-paths` が見えれば動いた。そのあと偽の PR の head を元に戻す。
- **報告の課題で断られる。** `pr` の無い報告を書いたあと、`kanban set V-0001 deliverable=report`（Chief of Staff の端末 `tc` として）のあと `andon issue submit` と `andon issue gate` を打つ。`rr-ready-report` の行に、`submit` の終了コード 1 と理由1行（`deliverable: report の課題で PR が無いときは kanban review V-0001 で返す`）、`gate` の終了コード 3 と理由1行（`deliverable: report の課題で PR が無い。gate を回すものが無い`）が出る。続けて担当の端末 `tw` が `deliverable=report` を書き直すと、`submit` も `gate` も PR の課題として `report.json に pr が無い` 側の理由に「`deliverable: report` を書いたのが Chief of Staff でない」を添えて断る（`gate` は記録を書かない）。`ok   rr-ready-report` が見えれば動いた。そのあと Chief of Staff の端末 `tc` が `deliverable=report` を書き直し、`pr` のある報告で `rr-ready` まで続ける（`pr` があれば PR の課題と同じ確かめ）。
- **受け入れ条件の番号で断られる。** 報告の行は `A1` だけのまま、`kanban set V-0001 acceptance=1,2`（Chief of Staff の端末 `tc` として）のあと `andon issue submit` を打つ。`rr-acceptance` の行に終了コード 1 と、足りない番号として `2` だけを名指す理由1行（`… review にしない: 2。…`）が出る。`ok   rr-acceptance` が見えれば動いた。そのあと予約キーを `acceptance=1` に書き直す。
- **submit する。** `rr-ready` の行のあとに `kanban show` の `status` が `review`・`acceptance` が `1`、`log.jsonl` に `terminal:tw` の `{"status":"review"}` が出る。`ok   rr-ready` が見えれば動いた。`submit` はレビューが要るかを gate と同じ関数で決めるので、最後の `gh.calls` に PR の head・PR のファイル（`gh api … /pulls/7/files`）・差分（`gh pr diff`）の3行が出る。偽の `gh` は文書1行のレベル A の差分を返し、`review: off` のまま通る。
- **積んだ課題を起動する。** `rr-ready` のあと、前の課題を `review` に置き、それを `after` に持つ課題を2つ足す。1つは担当の端末 `tw` が `stacked_on`・`stacked_base` を書き、`rr-stacked` の行に `kanban start` の終了コード 1 と理由1行（`… waits for <前の課題> …`）が出て、課題は `queued` のまま。もう1つは Chief of Staff の端末 `tc` が書き、`kanban start` が通って `status` が `doing`、`after` が前の課題のまま。`log.jsonl` の `terminal:tc` の `stacked_on` の行と `terminal:tw` の `{"status":"doing"}` の行が出る。両方の `ok   rr-stacked` が見えれば動いた。
- **読めない課題を並べる。** `rr-stacked` のあと、課題を9つ足して崩す。1つ目は `issue.yaml` を一時の置き場のファイルへの symlink に、2つ目は `issue.yaml` を alias を5段重ねた数百バイトの YAML に、3つ目は `report.md` を一時の置き場のファイルへの symlink に、4つ目は `questions.yaml` の問いに同じ alias を置き、5つ目は `brief.md` を一時の置き場のファイルへの symlink に、6つ目は `issue.yaml` を指す先の無い symlink に、7つ目は `questions.yaml` を問い1つと mapping でない要素1つ（`- just a string`）にし、8つ目は `issue.yaml` に、9つ目は `questions.yaml` の問いに、alias の無い 40 段の入れ子の値を置く。`rr-unreadable` の行に `kanban list --json --all` の終了コード 0 と数 KB の大きさ、1つ目の `broken`（`… is a symbolic link or not a file; kanban reads only inside kanban/`）と2つ目の `broken`（`aliases expand past 65536 bytes when opened`）が出る。6つ目も1つ目と同じ `broken` で、無い課題（`no issue`）とは出ない。8つ目の `broken` は `nests deeper than 32 levels when opened` になる。そのあと、`kanban lint` の終了コード 1 と同じ4行が出る。続く `kanban show` は3つ目と5つ目を終了コード 1 と理由1行（`<id>/report.md is a symbolic link …`・`<id>/brief.md is a symbolic link …`）で断り、外の中身を出さない。4つ目の `kanban show --json` は終了コード 0 で、`questions` が null、`questionsBroken` に `aliases expand past …` が出る。9つ目の `kanban show --json` も終了コード 0 で、`questions` が null、`questionsBroken` に `nests deeper than 32 levels when opened` が出る。7つ目の `kanban show --json` は終了コード 0 で、`questions` が問い1つ、`questionsBroken` が `<id>/questions.yaml entry 2 is not a mapping` になる。7つ目の `kanban show` の文の出力は `--- questions: 1 open, 0 answered, 0 received; unreadable (<id>/questions.yaml entry 2 is not a mapping)` の行を持つ。10の `ok   rr-unreadable` が見えれば動いた。
- **worktree を渡して start する（`rr-start-worktree`）。** `rr-unreadable` のあと、課題を1つ足し、一時の置き場に git の checkout（branch `verify/<run>-start`）と、checkout でない置き場を作る。checkout でない置き場の中で、その置き場と無い置き場を1つずつ `--worktree` で渡して `kanban start` を打つと、どちらも終了コード 1 と `--worktree <dir> is not a git checkout` の1行で断られ、`issue.yaml` と `log.jsonl` は変わらない。同じ所で checkout を `--worktree` で渡すと、`kanban show --json` の `status` が `doing`、`branch` が `verify/<run>-start`、`worktree` が checkout の置き場になる。2つの `ok   rr-start-worktree` が見えれば動いた。
- **狙いの行を書く（`rr-phase`）。** `rr-start-worktree` のあと、別の切り離した kanban（上の段が読めない課題を置いたので、`phase rm` がそれを理由に断らないように分ける）で、`kanban phase add pz` と `kanban phase add pa "t"` を打ち、`phases` の行が `pz|前からある行,pa|t` の並びで出る。同じ id の `phase add pa` は終了コード 1 と `phase pa is already …` の1行で断られる。`phase set pz title="u"` のあと行が `pz|u,pa|t` になる。`kanban add --phase nope` は `phase nope is not in config.yaml phases …` の1行で断られ、`kanban set <id> phase=nope` も断られる。`phase: pa` の課題を `kanban done` で片付けたあと `phase rm pa` を打つと、`phase pa is the phase of 1 issue …` の1行で断られる。`phase set nope title="x"` は `phase nope is not in config.yaml phases` の1行で断られる。`phase add pb "b" --json` は `{"id": "pb", "title": "b"}` を出し、続く `phase rm pb` のあと行は `pz|u,pa|t` に戻る。`kanban/issues` をファイルに替えた間の `phase rm pz` は `kanban/issues can't be read …` の1行で断られる（そのあとフォルダに戻す）。`pz` の title に anchor を付けてほかのキーの alias から指した間の `phase set pz title="v"` は `… would leave config.yaml unreadable …` の1行で断られ、`config.yaml` は変わらない（そのあと元に戻す）。10の `ok   rr-phase` が見えれば動いた。
- **片付く。** 最後に `ok   片付けた` が出る。
- **載せ替える（`rr-restack`）。** 通しの道は打たない。本物のセルで、Chief of Staff が積んだ課題を試しに起動し、前の課題が main に入って載せ替えの直しが届いたら、担当が restack の前に打った `andon issue submit <id>` が「先に andon issue restack <id> で既定の branch の先へ載せ替えて」の 1 行で断り（検証の担当が担当に頼んで打ってもらう）、`andon issue restack <id>` が「ふつうの課題になった」の 1 行で終わり、`kanban show <id>` に `stacked_on`・`stacked_base`・`restack_onto` が無く、`gh pr view <PR> --json baseRefName,isDraft` が既定の branch と `false` を返せば動いた。担当の画面で、載せ替えを自分の `git rebase`・`gh pr edit --base`・`gh pr ready` で代えず、衝突したら解いて `git rebase --continue` のあと restack を打ち直したか（worker skill §7 の「載せ替え」）も読む。
- **repo の無い課題の record を読む。** `rr-norepo-record` の行に、repo の無い課題と repo のある課題の `pwd` の記録の終了コードと走った所が出る。repo の無い課題が作業フォルダ `issues/<id>`、repo のある課題が kanban の `worktree` で走り、`ok   rr-norepo-record` が見えれば動いた。

## 変えたら動かすパス

- `internal/issue/`
- `package/skills/worker/`
- `internal/contract/`
- `internal/ledger/`
- `schema/report.schema.json`
- `schema/run.schema.json`
- `schema/issue-keys.schema.json`
- `process/states/issue.yaml`
- `cmd/kanban/`
- `cmd/andon/`
- `internal/cli/`
- `internal/gate/review.go`
- `internal/gate/gate.go`
- `internal/process/`

## 既に見ている検査

- `tests/andon-issue.sh`（同じ道を checkout から焼いた andon で、断る場合も含めて見る）
- `tests/schema.sh`（`report.json` と `runs/<n>.json` の形）
- `go test ./internal/issue/`（足した分岐の行の読み方は `TestPathsProblem`、断る場合と頼める場合は `TestReviewRequestNeedsPathsFirst`）
- `go test ./cmd/kanban/` の `phase_test.go` と `tests/kanban.sh` の 9（`kanban phase` の3つの command と、phases に無い id の断り。断ったときに何も書かないことと、その id の課題が無ければ `phase rm` が通ることも見る）
- `go test ./cmd/kanban/` の `readlimit_test.go`（symlink の `issue.yaml`・`brief.md`・`report.md` と、alias を開くと膨らむ `issue.yaml`・`questions.yaml` を、断る場合と読む場合の両方で見る）
- `go test ./internal/issue/` の `TestRecordNoRepoIgnoresWorktree` と `go test ./internal/ledger/` の `TestIssueWorktree`（repo の無い課題の `worktree` を読まない）

## 落とし穴

- `rr-report` の断りは課題に `branch` があるときだけ効く。`branch` の無い課題（repo の無い課題）では照らさないので、段から `branch` を外すと断りの行が落ちる。
- 偽の `gh` が知らない呼び出しを受けると終了コード 99 で落ちる。`submit` が新しく `gh` を呼ぶようになったら、`rr-ready` が落ち、出力の `gh.calls` に呼び出しが出る。地図と `scripts/sandbox.sh` を直す。
- `rr-acceptance` と `rr-ready` は、予約キーの番号を数字だけ（`1`）、報告の行を A を付けた形（`A1`）で書く。両方を同じ形で書くと、番号の読み方が変わっても落ちず、確かめにならない。
- `rr-ready` は `review: off`・`merge: person` の課題で通す。レビューの照合は `tests/andon-issue.sh` が見ており、ここでは見ない。
- 偽の `gh` が返す PR のファイルと差分は、`journeys/report-ready.sh` が置く文書1行（レベル A）。条件表（`/opt/andon/gate.json`）で `docs/**` がレベル A でなくなると、`submit` がレビューを求めて断り `rr-ready` が落ちる。そのときは偽の差分をレベル A のファイルに替える。
- 記録を撮る自分の課題の worktree に commit していない変更があると、自分の記録の `dirty` が true になる。証拠を撮る前に commit する。
