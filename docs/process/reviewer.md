# レビュアーの起動

> このファイルは `andon process render` が [`process/states/reviewer.yaml`](../../process/states/reviewer.yaml) から作ったもの。直すときは YAML を直して作り直す（手で直さない）。

出所: dispatcher.md §5（P6a）・§2.8・decisions/2026-11-09-reviewer-allowance-fallback.md・ADR-0017 決めたこと 4 の (4)・ADR-0070 決めたこと 8。控えの Reviewers の 1 件（課題と commit ごと）が Started・Skipped・Failed・Attempts・OverLimit・Untrusted で状態を持つ

## 図

```mermaid
stateDiagram-v2
  state "起動中（worktree → 子課題 → 端末 → 最初のメッセージ。起動しそこねた段と回数を控え、続きから）" as s_starting
  state "起動した（もう起動しない）" as s_started
  state "見送った（設定・予約キーの照合・上限を超えた回・head 違い。理由つき）" as s_skipped
  state "使用量の上限で止まり、候補の順の次のレビューのプロファイル（担当と別ブランド）で起動し直した" as s_fallback
  [*] --> s_starting: review_request を拾った（review on・回が上限の中・commit が PR の head）
  [*] --> s_skipped: 起動しない（設定・予約キーの照合・上限を超えた回・head 違い）
  s_skipped --> s_starting: 頼み直した（報告の行が増えた）・review_rounds が上がった・照合で見送った回で予約キーの照合が戻った（Chief of Staff が起き直して書き直した）
  s_starting --> s_starting: 起動しそこねた（fetch・hc run・信頼の画面・agy の起動行が決めた形でない・agy の設定に作業フォルダを足せない。次の見回りで続きから）
  s_starting --> s_started: レビュアーを起動する（§7.2 #3）
  s_started --> s_fallback: 使用量の上限で止まった（候補の順に止まったもののほかが残るときだけ。キー fallback が無いときの 1 回だけ）
  s_started --> [*]: レビュアーが報告を返した
  s_fallback --> [*]: レビュアーが報告を返した
```

## 状態

| id | 状態 | 記録 |
|---|---|---|
| `starting` | 起動中（worktree → 子課題 → 端末 → 最初のメッセージ。起動しそこねた段と回数を控え、続きから） | `dispatcher:Reviewers` |
| `started` | 起動した（もう起動しない） |  |
| `skipped` | 見送った（設定・予約キーの照合・上限を超えた回・head 違い。理由つき） |  |
| `fallback` | 使用量の上限で止まり、候補の順の次のレビューのプロファイル（担当と別ブランド）で起動し直した |  |

## 移り方

| から | へ | 何が起きたら | 誰が | コマンド | 2 回起きてはいけない |
|---|---|---|---|---|---|
| （始まり・終わり） | `starting` | review_request を拾った（review on・回が上限の中・commit が PR の head） | 機械 |  |  |
| （始まり・終わり） | `skipped` | 起動しない（設定・予約キーの照合・上限を超えた回・head 違い） | 機械 |  |  |
| `skipped` | `starting` | 頼み直した（報告の行が増えた）・review_rounds が上がった・照合で見送った回で予約キーの照合が戻った（Chief of Staff が起き直して書き直した） | 機械 |  |  |
| `starting` | `starting` | 起動しそこねた（fetch・hc run・信頼の画面・agy の起動行が決めた形でない・agy の設定に作業フォルダを足せない。次の見回りで続きから） | 機械 |  |  |
| `starting` | `started` | レビュアーを起動する（§7.2 #3） | 機械 | `hc run` | はい |
| `started` | `fallback` | 使用量の上限で止まった（候補の順に止まったもののほかが残るときだけ。キー fallback が無いときの 1 回だけ） | 機械 | `hc run` |  |
| `started` | （始まり・終わり） | レビュアーが報告を返した | kanban の CLI | `kanban review` |  |
| `fallback` | （始まり・終わり） | レビュアーが報告を返した | kanban の CLI | `kanban review` |  |
