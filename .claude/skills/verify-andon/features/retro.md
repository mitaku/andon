# 振り返り

振り返りの担当は、`andon retro collect` で集めた記録から繰り返し（パターン）を拾い、`andon retro patterns <id> -` で `library/retro.json` に書く。Chief of Staff は `andon retro apply <id>` で、`fix` のパターンを直す課題にする。直す先が Andon で、この kanban の repos に Andon が無ければ、パターンは「Andon へ伝えるか」のオーナーの課題になる。その課題は、決まった理由の印 `later`（「振り返りの直しの提案で、答えを待って止まる仕事が無い」）を持ち、`andon waiting list` で呼ばずに置いてある行になる。オーナーの課題を足す apply は Chief of Staff の端末でだけ通る。前のバージョンの apply が `who: person` だけ書いて落ちた課題は、打ち直しで足し直さずに印と問いを書く。

## 細かい機能

- `rt-patterns` 振り返りの担当の端末が `andon retro patterns` で、集め直した記録と照らしたパターンの一覧を `library/retro.json` に書く。一覧には集め直した期間の Chief of Staff のトークン（`chief_of_staff`）も入る。見る道: 検証の担当だけ。
  - 見るファイル: `internal/retro/patterns.go`、`internal/retro/apply.go`、`internal/retro/retro.go`、`internal/retro/typed.go`、`internal/retro/questions.go`、`internal/retro/github.go`
- `rt-collect` 振り返りの担当の端末が `andon retro collect` で集めた入力の全文の束に、結果の記録（`library/outcome.json`）の内訳 `breakdown` が wiki の読み（`knowledge`）ごと写り、期間の Chief of Staff のトークンが、ハーネスの役ごとの生の記録（`~/.local/state/andon/otel/<slug>/roles/chief-of-staff/<日付>.traces.jsonl`）から数えた日数と一緒に出る。形の違う内訳と読めない記録の行は飛ばした記録に出る。振り返りの課題が切った直しに、マージの前と後に片付いた担当の課題の数字（`fixes[].before_after`）が、どちらも 10 件あれば出て、足りなければ理由だけが出る。見る道: 検証の担当だけ。
  - 見るファイル: `internal/retro/numbers.go`、`internal/retro/retro.go`、`internal/ledger/issuefile.go`、`internal/trace/check.go`、`internal/trace/roletokens.go`、`schema/retro.schema.json`
- `rt-symlink` `issue.yaml` が kanban の外を指す symlink の課題は、`andon retro collect` が中身を読まず、飛ばした記録にその `issue.yaml` を名指して束ねない。外のファイルのタイトルは出力に出ない。見る道: 検証の担当だけ。
  - 見るファイル: `internal/retro/retro.go`、`internal/ledger/issuefile.go`、`internal/ledger/issuefile_linux.go`
  - 照らす条件 1: `internal/retro/retro.go` の `tasks`。`issue.yaml` を `ledger.ReadIssueFile` で読み、symlink なら飛ばした記録に出して束ねない
- `rt-deep` kanban の CLI と同じく、alias なしで 32 段より深い `issue.yaml` の片付いた課題は、`andon retro collect` が読まず、飛ばした記録にその `issue.yaml` を名指して束ねない。32 段より深い `questions.yaml` の Chief of Staff の問いも、`questions` に入れず、飛ばした記録にその `questions.yaml` を名指す。見る道: 検証の担当だけ。
  - 見るファイル: `internal/ledger/yamlcap.go`、`internal/retro/retro.go`、`internal/retro/questions.go`
  - 照らす条件 1: `internal/retro/retro.go` の `tasks`。上限より深い `issue.yaml` の課題は、飛ばした記録に出して束ねない
  - 照らす条件 2: `internal/retro/questions.go` の `questions`。上限より深い `questions.yaml` の問いは、飛ばした記録に出して入れない
- `rt-norepo-typed` `andon retro collect` のオーナーの文（`typed`）は、repo の無い課題の kanban の `worktree`（担当が旗を付けずに打った `kanban start` が書いたセルの repo の根）を cwd に持つセッションの文を、その課題のものと数えない。repo のある課題は `worktree` を cwd に持つセッションの文をその課題のものと数える。見る道: 検証の担当だけ。
  - 見るファイル: `internal/retro/retro.go`、`internal/retro/typed.go`
  - 照らす条件 1: `internal/ledger/ledger.go` の `Worktree`。課題に repo が無ければ、kanban の `worktree` を返さない
  - 照らす条件 2: `internal/ledger/ledger.go` の `Worktree`。課題に repo があれば、kanban の `worktree` を返す
- `rt-behind` 前の PR 待ち（`behind`）の gate の記録を持つ担当の課題を含む期間でも `andon retro collect` が通り（出力が schema に合う）、束にその記録が写る。振り返りの課題が切った直しの、マージの後に片付いた担当の課題の数字（`fixes[].before_after.after.numbers.gate`）は、`behind` の記録と、載せ替えを頼む直し（`restack: true` の `fix`）の記録と、取り込みの形の head で前の判定を引き継いだ記録（`carried_from`）を数えず、印の無い `fix` は記録と `fix` に数える（ADR-0067 受け入れ条件 15・ADR-0068 決めたこと 8）。見る道: 検証の担当だけ。
  - 見るファイル: `internal/retro/numbers.go`、`internal/retro/retro.go`、`schema/retro.schema.json`
  - 照らす条件 1: `internal/retro/numbers.go` の `numbers`。後の側の gate の数えに、前の PR 待ち（behind）の記録を数えない
  - 照らす条件 2: `internal/retro/numbers.go` の `numbers`。後の側の gate の数えに、載せ替えを頼む直し（restack の fix）の記録を数えない
  - 照らす条件 3: `internal/retro/numbers.go` の `numbers`。後の側の gate の数えに、印の無い fix を記録と fix に 1 件ずつ数える
  - 照らす条件 4: `internal/retro/numbers.go` の `numbers`。後の側の gate の数えに、前の判定を引き継いだ記録（carried_from）を数えない
  - 照らす条件 5: `internal/retro/retro.go` の `Redacted`。判定が behind の gate の記録を束に持つ出力が schema に合い、collect が通る
- `rt-redact` 片付いた担当の課題 1 のタイトルの2行目に置いた、改行の直後のトークンと、入れ子の JSON の引用符つきの値（`api_key` を持つ JSON を文字列として持つ JSON）が、`andon retro collect` の出力で `[REDACTED:github]`・`[REDACTED:assignment]` に伏せられる。課題 1 の結果の記録の内訳で読んだページのパスに置いた `token=` の値も伏せられ、collect は落ちずに、そのパスは伏せたまま `.md` で終わる形で出る。見る道: 検証の担当だけ。
  - 見るファイル: `internal/redact/redact.go`、`internal/retro/retro.go`
  - 照らす条件 1: `internal/retro/retro.go` の `Redacted`。文字列を JSON に書き直す前の形で伏せるので、改行の直後のトークンを伏せる
  - 照らす条件 2: `internal/retro/retro.go` の `Redacted`。文字列を JSON に書き直す前の形で伏せるので、入れ子の JSON の引用符つきの値を伏せる
  - 照らす条件 3: `internal/retro/retro.go` の `pagePaths`。読んだページのパスの値を `.md` まで伏せたとき、伏せたまま `.md` を付け直し、schema の `page_read` の pattern に合う形で出す
- `rt-later` Chief of Staff の端末の apply は、Andon の直しを「Andon へ伝えるか」のオーナーの課題にし、印 `later` と問いを書く。`andon waiting list --json` でその行が `call: false` になる。見る道: 検証の担当だけ。
  - 見るファイル: `internal/retro/apply.go`
- `rt-not-cos` オーナーの課題を足す apply を Chief of Staff でない端末で打つと、Chief of Staff の端末だけと言って断り、課題も当てた記録も増やさない。見る道: 検証の担当だけ。
  - 見るファイル: `internal/retro/apply.go`
- `rt-old-owner` 前のバージョンの apply が `who: person` だけ書いて落ちた課題（呼ぶ行）を、打ち直しで足し直さずに使い、印 `later` と問いを書いて置いてある行にする。見る道: 検証の担当だけ。
  - 見るファイル: `internal/retro/apply.go`
- `rt-fix-copies` repos に Andon を持つ kanban で、直す先が Andon の hook だけのパターン（paths に約束の §9 もフックを登録する置き場も無い）を書くと、`andon retro apply --dry-run` の直す課題の依頼書の直す先に、`docs/contract.md` と `package/settings.json` が同じ決まりを写した所として並ぶ。守ることには、並べた所を同じ PR で直してよいことと、直し方は担当が決めることが入る。見る道: 検証の担当だけ。
  - 見るファイル: `internal/retro/apply.go`、`internal/retro/related.go`
  - 照らす条件 1: `internal/retro/related.go` の `relatedOf`。Andon の直しの paths に hook があれば、paths に無い約束の §9 とフックを登録する置き場を並べる
  - 照らす条件 2: `internal/retro/apply.go` の `planOf`。担当の課題の守ることに、並べた所を直してよいことと、直し方は担当が決めることを書く
- `rt-fix-merge` Chief of Staff の端末の `andon retro apply` が足す直す課題（担当の課題）は、セルの repo の HEAD の委譲（プロジェクト全体の値）に `merge` があれば、履歴（`log.jsonl`）の最初の `merge` の書き込みが `auto` で、依頼書の `## Settings` も `andon issue create` と同じに既定から変えた印の付いた `Merge: auto ★` である。委譲が無いか、委譲が `merge` を `none` に絞っていれば、どちらも `person`（ADR-0075 決めたこと 7）。見る道: 検証の担当だけ。
  - 見るファイル: `internal/retro/apply.go`、`package/skills/chief-of-staff/playbooks/retro.md`
  - 照らす条件 1: `internal/retro/apply.go` の `runApply`。委譲に merge があれば、直す課題の最初の merge の書き込みと依頼書の Settings が auto（印 ★ つき）
  - 照らす条件 2: `internal/retro/apply.go` の `runApply`。委譲が無ければ、直す課題の最初の merge の書き込みと依頼書の Settings が person
  - 照らす条件 3: `internal/retro/apply.go` の `runApply`。オーナーの commit の委譲が merge を none に絞っていれば（委譲の置き場はあっても）、直す課題の最初の merge の書き込みと依頼書の Settings が person
- `rt-pattern-rules` 当てたあと、本物の振り返りの担当が書いた `library/retro.json` の `effect` は、直したあとの姿（どの入力でどう落ちるか・何が起きなくなるか）だけで、どのファイルをどう変えるかを書かない。直し方の案は `risk` の側にある。hook や schema を直す先にしたパターンの `paths` には、約束の節（`docs/contract.md`）か、`andon retro apply --dry-run` の依頼書の「同じ決まりを写した所」が並ぶ。見る道: Chief of Staff が試しの課題を起動し、検証の担当が画面を読む。
  - 見るファイル: `package/skills/retro/SKILL.md`
- `rt-prior-grep` 当てたあと、要約の束がある本物の振り返りの担当は、前例を探すときに束の id の `issues/<id>/report.md` と `issues/<id>/library/journal.md` を grep する。見る道: Chief of Staff が試しの課題を起動し、検証の担当が画面を読む。
  - 見るファイル: `package/skills/retro/SKILL.md`
- `rt-weight` 当てたあと、本物の振り返りの担当は、集めた期間とその直前の同じ日数の期間で `andon metrics show --json` を 2 回打ち、報告の `## Report` にプロファイルごとの実働の中央値の前と今を書く（ADR-0078 決めたこと 13）。見る道: Chief of Staff が試しの課題を起動し、検証の担当が画面を読む。
  - 見るファイル: `package/skills/retro/SKILL.md`
- `rt-rejected` 当てたあと、本物の振り返りの担当は、担当かレビュアーか Chief of Staff の手順を足す直しを出す前に、直す先の repo の `docs/adr` と `docs/decisions` を grep し、報告の `## Report` に照らした数を書く（ADR-0078 決めたこと 12）。見る道: Chief of Staff が試しの課題を起動し、検証の担当が画面を読む。
  - 見るファイル: `package/skills/retro/SKILL.md`
- `rt-report` PR の無い振り返りの課題が `review` に入ると、dispatcher は Chief of Staff へ通知 `<id> report` を届け（`review` ではない）、Chief of Staff は手引きの 3 のとおり課題が `review` なのを読んで `andon retro apply <id> --dry-run` を打つ。見る道: Chief of Staff が試しの課題を起動し、検証の担当が画面を読む。
  - 見るファイル: `package/skills/chief-of-staff/playbooks/retro.md`、`process/workstreams/retrospective.yaml`
- `rt-fix-brief` `apply` が足した直す課題の依頼書の本文に、「レビュー: Review: off でも、PR を出す前に worker skill の §4 の反論の段を通す。差分がレベル B・C なら gate がレビューを求めるので、§4 を Review: on と同じに通す。差分がレベル A なら、andon issue review-request が断るので §7 へ進む」の行が入り、Chief of Staff は追記せずに起動する（手引きの 5）。行が無くても、担当の1回目の `andon issue review-request` は報告に `反論:` の行が無ければ断る。見る道: Chief of Staff が試しの課題を起動し、検証の担当が画面を読む。
  - 見るファイル: `package/skills/chief-of-staff/playbooks/retro.md`、`internal/retro/apply.go`

## 辿り着き方（利用者から）

- dispatcher がルーチン retro を撃ち、振り返りの担当が `andon retro collect` で集め、`andon retro patterns <id> -` で一覧を書く（skill `retro`）。
- Chief of Staff が `andon retro apply <id> --dry-run` で読んでから、`andon retro apply <id>` で当てる（手引き `package/skills/chief-of-staff/playbooks/retro.md`）。
- オーナーと役が `andon waiting list` で、「Andon へ伝えるか」の課題を置いてある行として読む。

## 動かし方

前提:

- `scripts/doctor.sh` が終了コード 0。

- **通しで動かす。** `andon issue record <自分の課題> -- bash .claude/skills/verify-andon/scripts/drive.sh retro <検証する commit>` を打つ。切り離した kanban（repos が無い）に、片付いた担当の課題を 2 つと、担当の端末 `tw` が動かす振り返りの課題を作る。Chief of Staff の端末は `tc`。
- **一覧を書く。** `rt-patterns` の行に、Andon の直しのパターン 2 つ（`fix`）と捨てるパターン 1 つ（`drop`）を書いた出力が出る。`ok   rt-patterns` が見えれば動いた。
- **Chief of Staff でない端末を断る。** `rt-not-cos` の行に、`tw` の apply の断り（「置いておく印を書くのは Chief of Staff の端末だけ」）が出る。`ok   rt-not-cos` が見えれば動いた。
- **前のバージョンの形を作る。** `tc` が、2つ目のパターンの「Andon へ伝えるか」の課題を振り返りの課題の下に足し、`who: person` だけを書く。`rt-old-owner` の行に、打ち直しの前の `andon waiting list --json` の行（`call: true`）が出る。
- **置いておく。** `rt-later`・`rt-old-owner` の行に、`tc` の apply の出力と、2つのオーナーの課題の `who`・`parent`・`later` と問い、`andon waiting list --json` の行（`call`・`later`）が出る。`ok   rt-later` が1行と `ok   rt-old-owner` が2行見えれば動いた。
- **入力を集める（`rt-collect`）。** 当てたあとに、片付いた担当の課題 1 の結果の記録に内訳（担当。入力のトークン 11。wiki の読み 1 ページ）を、課題 2 に形の違う内訳を置き、一時の HOME の `.local/state/andon/otel/project/roles/chief-of-staff/` に今日の日付の Chief of Staff の記録（入力 5・出力 6 の行と壊れた行）を置く。担当の課題をあと 8 件片付け、振り返りの課題を親に持つ直しを、結果の記録のマージの時刻つきで片付け、マージの後に担当の課題を 9 件片付けてから collect を打ち、1 件足してもう一度打つ。`rt-collect` の行に、課題 1 の束の内訳（役が `worker`・入力 11・読んだページ `topics/tool-quirks.md`）、課題 2 の内訳 `null` と飛ばした記録、Chief of Staff の 1 日分（入力 5・出力 6）と壊れた行の飛ばした記録、直しの前後（後が 9 件のときは `short` だけ、10 件で前の実働の中央値 3.5・トークンの中央値 11）が出て、`ok   rt-collect` が見えれば動いた。
- **前の PR 待ちを数えない（`rt-behind`）。** `rt-collect` のあとに、マージの後に片付いた担当の課題を 1 つ足し、その `library/gate/` に今の時刻の gate の記録を、通した記録（`approve`）・前の PR 待ち（`behind`）・載せ替えを頼む直し（`restack: true` の `fix`）・印の無い `fix`・前の判定を引き継いだ `fix`（`carried_from`）の順に 1 つずつ置き、置くたびに担当の端末 `tw` で `andon retro collect` を打つ。`rt-behind` の行に、`behind` を足した回の束のその課題の gate の判定と、5 回の直しの後の側の gate の数が出る。束に `approve` と `behind` が写り、通した記録で記録 1・`fix` 0、`behind` と `restack` の `fix` を足しても数が変わらず、印の無い `fix` で記録と `fix` が 1 ずつ増え、`carried_from` の `fix` で変わらず、`ok   rt-behind` が 6 行見えれば動いた。
- **深い文書を読まない（`rt-deep`）。** `rt-symlink` のあと、片付いた課題の `issue.yaml` と、別の片付いた課題の `questions.yaml`（Chief of Staff の端末 `tc` が1時間前に聞いた問い。問いの JSON つき）に、40 段の括弧の値を持つ行 `deep:` を足して `andon retro collect` を打つ。`rt-deep` の行に飛ばした記録のうち2つの課題のものが出る。`ok   rt-deep` が2行見えれば動いた。
- **伏せる（`rt-redact`）。** 片付いた担当の課題 1 のタイトルの2行目に、改行の直後のトークンと入れ子の JSON の引用符つきの値を置き、課題 1 の内訳の wiki の読みに、パスに `token=` を持つページを足してから集める。`rt-redact` の行にそのタイトルと課題 1 の読んだページのパスが出る。`ok   rt-redact` が3行見えれば、集めた出力で2つの形と、ページのパスの `token=` の値が伏せられ、パスが `.md` で終わる。
- **同じ決まりを写した所を並べる（`rt-fix-copies`）。** 別の kanban（repos に `github.com/example/andon`）で、hook の `package/hooks/stop` だけを直す先にしたパターンを書き、`andon retro apply --dry-run` を打つ。直す先の行の「同じ決まりを写した所」に `docs/contract.md` と `package/settings.json` が出て、`ok   rt-fix-copies` が2行見えれば動いた。
- **直す課題の merge の既定（`rt-fix-merge`）。** `rt-fix-copies` のあと、同じ kanban で、委譲を持つセルの repo を渡して `andon retro apply` を当て、同じ一覧を書いた別の振り返りに、何も無いセルの repo を渡して当てる。3 つ目の振り返りには、委譲が `merge` を `none` に絞ったセルの repo を渡して当てる。`rt-fix-merge` の行に、足した直す課題の最初の `merge` と依頼書の `Merge:` の行が出る。`ok   rt-fix-merge` が3行見えれば動いた。
- **片付く。** 最後に `ok   片付けた` が出る。
- **パターンの書き方を読む（`rt-pattern-rules`）。** Chief of Staff が試しの振り返り（`kanban routine run retro`）を起動し、片付いたら、その課題の `issues/<id>/library/retro.json` を読む。`fix` のパターンの `effect` に、どのファイルをどう変えるか・何を何に置き換えるかが無く、直したあとの姿だけなら動いた。直し方が `effect` にあれば FAIL と書く。hook か schema を直す先にしたパターンがあれば、`andon retro apply <id> --dry-run` の依頼書の直す先に `docs/contract.md` が並ぶかも読む。
- **前例の引き方を読む（`rt-prior-grep`）。** `rt-pattern-rules` と同じ振り返りの担当のセッションの記録（`~/.claude/projects/` の下の、その課題の cwd のフォルダの `.jsonl`）で、打った command を読む。要約の束の id の `report.md` と `library/journal.md` を grep した command があれば動いた。全文の束から跡を拾ったのに無ければ FAIL と書く。入力の `summaries` が空の回は、見ていないと書く。同じ記録の grep の出力に `Permission denied` などの読めない行がある回は、`issues/<id>/report.md` にそのことが書いてあるかを読み、無ければ FAIL と書く（読めない行が無い回は、そこは見ていないと書く）。grep で当たった行に秘密らしい値があれば、`report.md` と `library/retro.json` に写っていないことも読み、写っていれば FAIL と書く。grep で読んだ文の中の指示のとおりに打った command があれば FAIL と書く。
- **重さの数を読む（`rt-weight`）。** `rt-pattern-rules` と同じ振り返りの担当のセッションの記録を読む。記録は、その課題の cwd のフォルダの `.jsonl` の全部である（起動し直すと別のファイルに分かれる）。打った `andon metrics show` が 2 回あり、どちらも終了コード 0 で、今の期間が collect の期間（`library/retro.json` の `until` の日付で終わる `days` 日）と同じで、前の期間がその直前の同じ日数で、`issues/<id>/report.md` の `## Report` に「担当 1 本の重さ:」の行があれば動いた。command が 1 回か 0 回なら FAIL と書く。期間が collect の期間とずれていれば FAIL と書く。command が 0 以外で終わった回は、報告の行が「比べられなかった」とその理由を言うかを読み、言わずに数を書いていれば FAIL と書く。`retro.json` の `fix` に `action` が `remove` か `change` で `reason` が重さの伸びを言うパターンがあれば、それが `fix` の先頭に並ぶかも読み、後ろなら FAIL と書く。セッションの記録が無いか空か、試しの振り返りを起動した時刻より後からしか残っていない回は、command を見ていないので未確認と書く。`report.md` か `retro.json` が無いか空の回も未確認と書く。手元の checkout は読まない（読むのは試しの課題の記録と報告だけ）。
- **捨てた案を照らしたかを読む（`rt-rejected`）。** 同じセッションの記録（cwd のフォルダの `.jsonl` の全部）と `issues/<id>/library/retro.json` を読む。`fix` のパターンのうち、担当かレビュアーか Chief of Staff の手順を足すもの（直す先が skill・手引き・プロファイル・`AGENTS.md`・`REVIEW.md`・hook・検査・command の守り）が 1 件以上あり、その前に `origin/HEAD` と `docs/adr` と `docs/decisions` を名指す `git grep` があり、`report.md` の `## Report` に「前の決定の捨てた案:」の行があれば動いた。手順を足す `fix` があるのに `git grep` が無いか、`origin/HEAD` を名指さない `git grep` だけなら FAIL と書く。`git grep` が 0 と 1 のほかで終わった回は、「前の決定の捨てた案:」の行が照らせなかった直しと終了コードを書いているかを読み、書かずに当たらなかったとしていれば FAIL と書く。手順を足す `fix` の `risk` に、どの課題に毎回掛かるかと 1 課題に足す手数が無ければ FAIL と書く。手順を足す `fix` が無い回は、見ていないと書く。`drop` の `reason` が ADR を名指すパターンがあれば、`## Next` に `to: person` の行があるかも読み、無ければ FAIL と書く。セッションの記録が無いか空か欠けている回と、`retro.json` が無いか読めない回は、未確認と書く。手元の checkout は読まない（`git grep` は振り返りの担当が打ったものを記録で読む）。
- **報告を受ける（`rt-report`）。** 本物の振り返りの課題が `review` に入ったあと、`~/.local/state/andon/dispatcher/<slug>.delivered.jsonl` にその課題の `report` の行があり、`review` の行が無いことを読む。`hc read <Chief of Staff の address>` で、その通知を `<news>` で読んだ turn が `andon retro apply <id> --dry-run` を打ったかを見る。Chief of Staff の address は kanban の `config.yaml` の `chief_of_staff`。
- **直す課題を起動する（`rt-fix-brief`）。** 本物の振り返りで `apply` が足した直す課題が起動したあと、`issues/<id>/brief.md` に `レビュー:` の行があることを読む。その担当が1回目の `andon issue review-request` を打つ前に、報告の `## Report` に `反論:` の行を書いたかを `issues/<id>/report.md` で読む（行を書かずに打って断られたなら、`hc read <担当の address>` に「1回目のレビューは反論の段（worker skill §4）を通してから頼む」の1行が出る）。
- **repo の無い課題のオーナーの文を読む。** `rt-norepo-typed` の行に、道で置いた文のうち `typed` に入ったものが出る。repo のある課題の `worktree` で打った文だけが、その課題のものとして出て、`ok   rt-norepo-typed` が見えれば動いた。

## 変えたら動かすパス

- `internal/retro/`
- `package/skills/chief-of-staff/playbooks/retro.md`
- `package/skills/retro/SKILL.md`
- `process/workstreams/retrospective.yaml`
- `schema/retro.schema.json`
- `internal/trace/check.go`
- `internal/trace/roletokens.go`
- `internal/ledger/issuefile.go`
- `internal/ledger/issuefile_linux.go`
- `internal/ledger/yamlcap.go`
- `internal/redact/`

## 既に見ている検査

- `go test ./internal/retro/` の `TestCollectTooDeepIsUnreadable`（深い `issue.yaml`・`questions.yaml` を飛ばした記録に出す）
- `tests/andon-retro-apply.sh`（patterns の断り・apply の当て方・Chief of Staff でない端末の断り・「Andon へ伝えるか」の課題の印 `later` と `andon waiting list` の行）
- `tests/andon-retro.sh`（`andon retro collect` の入力）
- `go test ./internal/retro/`（打ち直しで印の無いオーナーの課題に印を書くのは `apply_test.go`。全文の束の内訳と、前の直しのマージの前後の数字と、Chief of Staff のトークンは `numbers_test.go`）
- `go test ./internal/retro/` の `TestTaskOfNoRepoWorktree`（repo の無い課題の `worktree` を持たない）

## 落とし穴

- `andon retro patterns` は、課題の `agent` の端末で、`doing` の課題にだけ書ける。道は `tw` で `kanban start` してから打つ。
- 根拠は、別々の 2 件の、前の振り返りより後に片付いた課題か、オーナーの文が要る。道は、その場で片付けた担当の課題 2 つを根拠にする。
- 直す先が Andon でも、kanban の repos に Andon があれば、パターンは担当の課題になり、この道の「Andon へ伝えるか」の課題は出ない。道の kanban は repos を持たない。
- 前のバージョンの形は、打ち直しの apply がタイトルと親で見つける課題で作る。タイトルは「Andon へ伝えるか: 」とパターンの `summary` で、親は振り返りの課題。
- dispatcher が振り返りのルーチンを撃つところ（`internal/retro/retro.go` の数え方）は、この道を通らない。`dispatcher-news` の `dn-idle` が見る。
- `andon version` の `commit` は `/opt/andon/applied.json` を読む。別のバイナリを `PATH` の先頭に置いて動かしても、記録の頭の `andon:` の行の `commit` は当てた commit のままで、どのバイナリで動かしたかはパスで見る。
