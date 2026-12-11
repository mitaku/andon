# 流れの数え

オーナーか役が `andon metrics show` を打つと、kanban の記録から期間の流れ（待ち時間・流量・WIP）と効率（介在回数・自動マージ率・gate の差し戻し率）と対抗の指標と、通知の素通りの数と、課題ごとのトークン数と、知識（wiki）が依頼書に載り読まれたかと知識の欠けの申告の数を数えて出す。読むだけで、何も書かない。

## 細かい機能

- `ms-flow` `--json` の流れの数（期間に片付いた数・期間の終わりの WIP）が、kanban の履歴どおりになる。見る道: 検証の担当だけ。
  - 見るファイル: `internal/measure/measure.go`、`internal/ledger/issuefile.go`、`internal/measure/estimate.go`、`internal/ledger/worked.go`、`internal/ghpr/ghpr.go`、`schema/measure.schema.json`
- `ms-symlink` `issue.yaml` が kanban の外を指す symlink の課題は、`andon metrics show --json` が中身を読まず、飛ばした記録に「読めない（symbolic link）」と出す。外のファイルの profile は出力に出ない。同じ課題の `andon issue trace <id> --json` は、中身を出さずに読めない課題として終了コード 1 で終わる。見る道: 検証の担当だけ。
  - 見るファイル: `internal/measure/measure.go`、`internal/trace/trace.go`、`internal/ledger/issuefile.go`、`internal/ledger/issuefile_linux.go`
  - 照らす条件 1: `internal/measure/measure.go` の `readIssue`。`issue.yaml` を `ledger.ReadIssueFile` で読み、symlink なら飛ばした記録に読めない（symbolic link）と出す
  - 照らす条件 2: `internal/trace/trace.go` の `readIssue`。根の課題の `issue.yaml` が symlink なら、中身を読まずに読めない課題として終了コード 1 で終わる
- `ms-deep` kanban の CLI と同じく、alias なしで 32 段より深い `issue.yaml` の課題は、`andon metrics show --json` が数えず、飛ばした記録に「issue.yaml が YAML でない」と出し、32 段より深い `questions.yaml` は「questions.yaml を読めない」と出す。`andon issue trace --json` は、深い `issue.yaml` の課題を読めない課題として終了コード 1 で終わり、深い `issue.yaml` のレビュアーの課題をレビューの段として木に入れず、深い `questions.yaml` の問いを段にせず飛ばした記録に名指す。見る道: 検証の担当だけ。
  - 見るファイル: `internal/ledger/yamlcap.go`、`internal/measure/measure.go`、`internal/trace/trace.go`
  - 照らす条件 1: `internal/measure/measure.go` の `issues`。上限より深い `issue.yaml` の課題は、飛ばした記録に出して数えない
  - 照らす条件 2: `internal/measure/measure.go` の `questions`。上限より深い `questions.yaml` は、飛ばした記録に読めないと出し、その問いを問いが開いていた数（`flow.question_open.count`）に入れない
  - 照らす条件 3: `internal/trace/trace.go` の `issue`。根の課題の `issue.yaml` が上限より深ければ、読めない課題として終了コード 1 で終わる
  - 照らす条件 4: `internal/trace/trace.go` の `peek`。上限より深い `issue.yaml` のレビュアーの課題は、木に入れない
  - 照らす条件 5: `internal/trace/trace.go` の `questions`。上限より深い `questions.yaml` の問いは、段にせず飛ばした記録に出す
- `ms-question-later` 問いが開いていた時間の平均（`flow.question_open`）は、置いておける課題（Chief of Staff が印 `later` を書いたオーナーの課題）の問いを入れない。見る道: 検証の担当だけ。
  - 見るファイル: `internal/measure/measure.go`、`internal/waiting/waiting.go`
- `ms-tokens` 課題の担当のセッションの記録（Claude Code）から、トークンを入力・出力・キャッシュの読み書きに分けて数える。記録の無い課題は `null`。見る道: 検証の担当だけ。
  - 見るファイル: `internal/measure/tokens.go`、`internal/sessionlog/sessionlog.go`
- `ms-norepo-tokens` repo の無い Codex の課題のトークンは、kanban の `worktree`（担当が旗を付けずに打った `kanban start` が書いたセルの repo の根）を cwd に持つ rollout を数えず `null`。repo のある Codex の課題は `worktree` を cwd に持つ rollout を数える。見る道: 検証の担当だけ。
  - 見るファイル: `internal/measure/measure.go`、`internal/measure/tokens.go`、`internal/ledger/ledger.go`
  - 照らす条件 1: `internal/ledger/ledger.go` の `Worktree`。課題に repo が無ければ、kanban の `worktree` を返さない
  - 照らす条件 2: `internal/ledger/ledger.go` の `Worktree`。課題に repo があれば、kanban の `worktree` を返す
- `ms-breakdown` 内訳の節が、期間に片付いた課題の結果の記録（`library/outcome.json`）の `breakdown` を役ごとに合わせ、Chief of Staff のトークンをハーネスの役ごとの生の記録（`~/.local/state/andon/otel/<slug>/roles/chief-of-staff/<日付>.traces.jsonl`）から数えた日数と一緒に出す。プロファイルごとの節に、片付いた担当の課題がプロファイルごとに出る。見る道: 検証の担当だけ。
  - 見るファイル: `internal/measure/breakdown.go`、`internal/measure/measure.go`、`internal/trace/roletokens.go`、`internal/trace/check.go`、`schema/measure.schema.json`
- `ms-knowledge` 知識の節が、期間に片付いた担当の課題について、依頼書（`brief.md`）に wiki のページを載せた課題の数、結果の記録の内訳の読み（`breakdown.knowledge`）からページを読んだ課題の数と読まれた数の多いページ、wiki の置き場（`<ANDON_WORKSPACE>/wiki/`）の Topics と Entities のうち読まれなかったページ、報告の申告（`report.json` の `gaps[]`）の種類ごと・先ごとの数と繰り返しを出す。見る道: 検証の担当だけ。
  - 見るファイル: `internal/measure/knowledge.go`、`internal/measure/measure.go`、`schema/measure.schema.json`
  - 照らす条件 1: `internal/trace/knowledge.go` の `wikiName`。依頼書に空白なしで文に続けた日本語の名前のページ（`wiki/topics/日本語.mdを読む`）を、依頼書に載せたページに数える
- `ms-estimate` `--json` の `issues[]` で、Chief of Staff が見込み大を書いた課題の `estimate_minutes` が 90 になる。見る道: 検証の担当だけ。
  - 見るファイル: `internal/ledger/worked.go`、`internal/measure/estimate.go`、`schema/measure.schema.json`、`schema/issue-keys.schema.json`
  - 照らす条件 1: `internal/ledger/worked.go` の `EstimateMinutes`。見込みの段 large を 90 分と数える
- `ms-behind` 片付いた課題に gate の記録を置いて `--json` を打ち直すと、差し戻しの率（効率の節の `efficiency.gate` とプロファイルごとの節の `profiles[].gate`）は、前の PR 待ち（`behind`）の記録と、載せ替えを頼む直し（`restack: true` の `fix`）の記録と、取り込みの形の head で前の判定を引き継いだ記録（`carried_from`）を数えず、印の無い `fix` は記録と `fix` に数える（ADR-0067 受け入れ条件 15・ADR-0068 決めたこと 8）。見る道: 検証の担当だけ。
  - 見るファイル: `internal/measure/measure.go`、`internal/measure/breakdown.go`
  - 照らす条件 1: `internal/measure/measure.go` の `Measure`。効率の節の gate の数えに、前の PR 待ち（behind）の記録を数えない
  - 照らす条件 2: `internal/measure/measure.go` の `Measure`。効率の節の gate の数えに、載せ替えを頼む直し（restack の fix）の記録を数えない
  - 照らす条件 3: `internal/measure/measure.go` の `Measure`。効率の節の gate の数えに、印の無い fix を記録と fix に 1 件ずつ数える
  - 照らす条件 4: `internal/measure/measure.go` の `Measure`。効率の節の gate の数えに、前の判定を引き継いだ記録（carried_from）を数えない
  - 照らす条件 5: `internal/measure/breakdown.go` の `profiles`。プロファイルごとの節の gate の数えに、前の PR 待ち（behind）の記録を数えない
  - 照らす条件 6: `internal/measure/breakdown.go` の `profiles`。プロファイルごとの節の gate の数えに、載せ替えを頼む直し（restack の fix）の記録を数えない
  - 照らす条件 7: `internal/measure/breakdown.go` の `profiles`。プロファイルごとの節の gate の数えに、印の無い fix を記録と fix に 1 件ずつ数える
  - 照らす条件 8: `internal/measure/breakdown.go` の `profiles`。プロファイルごとの節の gate の数えに、前の判定を引き継いだ記録（carried_from）を数えない
- `ms-table` 人向けの表が「価値:」の行で始まる。見る道: 検証の担当だけ。
  - 見るファイル: `internal/measure/measure.go`
- `ms-readonly` 打つ前と後で、kanban とセッションの記録が変わらない。見る道: 検証の担当だけ。
  - 見るファイル: `internal/measure/measure.go`

## 辿り着き方（利用者から）

- オーナーか役が、プロジェクトの置き場（`projects/<slug>/`）か担当の worktree で `andon metrics show [--since YYYY-MM-DD] [--until YYYY-MM-DD] [--json]` を打つ。
- `andon digest collect` が、同じ数え方で直近 7 日とその前の 7 日を数える（`features/digest.md`）。

## 動かし方

前提:

- `scripts/doctor.sh` が終了コード 0。

- **通しで動かす。** `andon issue record <自分の課題> -- bash .claude/skills/verify-andon/scripts/drive.sh measure <検証する commit>` を打つ。切り離した kanban に、片付いた課題（todo → doing → review → done）と doing のまま残る課題を作り、片付いた課題の担当のセッションの記録を一時の HOME の `.claude/projects/` に置いてから打つ。
- **流れを読む。** `ms-flow` の行に `andon metrics show --json` の出力と、`closed`・`wip_end` の要約が出る。`closed.count` が 1、`wip_end` が 1 で、`ok   ms-flow` が見えれば動いた。
- **置いてある問いを外す。** 打つ前に、Chief of Staff の端末が呼ぶ判断（`andon issue ask --new --now`）と置いておく判断（`--later`）を 1 件ずつ足してある。どちらの問いも開いたまま。`ms-question-later` の行に `flow.question_open` が出る。`count` が 1 で、`ok   ms-question-later` が見えれば動いた。
- **トークンを読む。** `ms-tokens` の行に課題ごとの `tokens` が出る。片付いた課題が入力 11・出力 22・キャッシュの読み 33・書き 44、残った課題が `null` で、`ok   ms-tokens` が見えれば動いた。
- **内訳を読む。** 打つ前に、片付いた課題の結果の記録に内訳（担当。入力 1・出力 2・キャッシュの読み 3・書き 4。待ちとツール 2 つ）を置き、結果の記録の無いレビュアーの課題を片付け、一時の HOME の `.local/state/andon/otel/project/roles/chief-of-staff/` に今日の日付の Chief of Staff の記録（入力 5・出力 6・キャッシュの読み 7・書き 8）を置いてある。`ms-breakdown` の行に `breakdown` と `profiles` が出る。片付いた課題 2・内訳の無い課題 1、担当の行と待ちとツールが置いた数どおり、Chief of Staff が 1 日分で割合 0.72、プロファイル `claude` が 1 件で周回 1 で、`ok   ms-breakdown` が見えれば動いた。
- **知識を読む。** 打つ前に、片付いた課題の依頼書に日本語の名前のページを空白なしで文に続けて `wiki/topics/日本語.mdを読む` と書き、内訳に `topics/shell.md` を 2 回と目録を 1 回読んだ記録を足し、報告に `AGENTS.md` への申告を 2 件置き、wiki の置き場を一時のセルの repo（`ANDON_WORKSPACE`）に向けて Topics を 2 枚と Entities を 1 枚置いてある。`ms-knowledge` の行に `knowledge` が出る。依頼書に載せた課題 1・読んだ課題 1・ページ `topics/shell.md` が 2 回・読まれなかったページが `entities/owner.md` と `topics/ci.md`・申告 2 件で `AGENTS.md` が繰り返しで、`ok   ms-knowledge` が見えれば動いた。書かないことを確かめたあと、内訳の読みを目録だけに替えて打ち直し（読んだ課題 0・目録だけ 1）、内訳を `null` に替えて表を打ち直す（読みの記録なし 1・読まれなかったページが「記録なし」）。どちらも `ok   ms-knowledge` が見えれば動いた。
- **見込みの分を読む。** 打つ前に、片付いた課題に Chief of Staff の端末 `tc` が `estimate=large` を書いてある。`ms-estimate` の行に `issues[]` が出る。片付いた課題の `estimate_minutes` が 90 で、`ok   ms-estimate` が見えれば動いた。
- **表を読む。** `ms-table` の行に人向けの表が出る。先頭が「価値:」の行で、内訳の節とプロファイルの節と知識の節の行がある。`ok   ms-table` が見えれば動いた。
- **書かないことを確かめる。** `ok   ms-readonly` が見えれば、打つ前と後で kanban とセッションの記録の sha256 が同じ。
- **前の PR 待ちを数えない（`ms-behind`）。** 書かないことを確かめたあと、片付いた課題の `library/gate/` に今の時刻の gate の記録を、通した記録（`approve`）・前の PR 待ち（`behind`）・載せ替えを頼む直し（`restack: true` の `fix`）・印の無い `fix`・前の判定を引き継いだ `fix`（`carried_from`）の順に 1 つずつ置き、置くたびに `andon metrics show --json` を打つ。`ms-behind` の行に、5 回の効率の節とプロファイル `claude` の節の gate の数が出る。通した記録で両方が記録 1・`fix` 0、`behind` と `restack` の `fix` を足しても数が変わらず、印の無い `fix` で記録と `fix` が 1 ずつ増え、`carried_from` の `fix` で変わらず、`ok   ms-behind` が 9 行見えれば動いた。
- **深い文書を読まない（`ms-deep`）。** `ms-symlink` のあと、片付いた課題の `issue.yaml` と、別の課題の `questions.yaml` と、その課題を親に持つレビュアーの課題（`<id>-r1`。`profile: claude-review`）の `issue.yaml` に、40 段の括弧の値を持つ行 `deep:` を置く。`ms-deep` の行に `andon metrics show --json` の飛ばした記録のうち2つの課題のものと、2つの課題の `andon issue trace --json` の出力と終了コードが出る。`ok   ms-deep` が5行見えれば動いた。
- **片付く。** 最後に `ok   片付けた` が出る。
- **repo の無い Codex の課題のトークンを読む。** `ms-norepo-tokens` の行に、repo の無い課題と repo のある課題の `tokens` が出る。repo の無い課題が `null`、repo のある課題が出力 8 で、`ok   ms-norepo-tokens` が見えれば動いた。

## 変えたら動かすパス

- `internal/measure/`
- `internal/ledger/`
- `internal/sessionlog/`
- `internal/ghpr/`
- `internal/waiting/waiting.go`
- `schema/measure.schema.json`
- `schema/issue-keys.schema.json`
- `internal/trace/roletokens.go`
- `internal/trace/check.go`
- `internal/trace/trace.go`

## 既に見ている検査

- `go test ./internal/measure/` の `TestTooDeepIssueIsUnreadable`・`TestBrokenQuestionsAreNotCountedAsTask` と `go test ./internal/trace/` の `TestTraceTooDeepIsUnreadable`（深い `issue.yaml`・`questions.yaml` を読めないものにする）
- `tests/andon-measure.sh`（偽の gh で、バイナリの入口・表・終了コードを見る）
- `go test ./internal/measure/`（数え方の細部を、手で数えた値と突き合わせる）
- `go test ./internal/measure/` の `TestIssuesNoRepoWorktree`（repo の無い課題の `worktree` を cwds に足さない）

## 落とし穴

- 切り離した kanban の課題は PR を持たないので、`gh pr list` は呼ばれず、マージに関わる指標（リードタイム・自動マージ率・介在回数）は「記録なし」になる。これらの数え方は `go test ./internal/measure/` が見ている。`ms-flow` はリードタイムを見ない。
- 期間は UTC の日付で、既定は今日までの 7 日。日付が変わる前後に打つと、作った履歴が期間の外に落ちることがある。そのときは打ち直す。
- セッションの記録の置き場は `CLAUDE_CONFIG_DIR` が無ければ `~/.claude`。切り離した道は HOME を一時に向けるので、セルの本物のセッションの記録は読まない。
- 知識の節の wiki の置き場は `ANDON_WORKSPACE` が無ければ `/workspace` の `wiki/`。HOME を一時に向けても、セルの本物の wiki を読む。切り離した道は `ANDON_WORKSPACE` も一時に向ける。
