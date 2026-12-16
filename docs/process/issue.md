# 課題

> このファイルは `andon process render` が [`process/states/issue.yaml`](../../process/states/issue.yaml) から作ったもの。直すときは YAML を直して作り直す（手で直さない）。

出所: ledger.md（Status rules・Questions）・worker skill §2〜§7・ADR-0017 決めたこと 4 の (1)・15。andon issue … は、ここに無い移り方（今の status から打てないサブコマンド）を断る（by が `kanban` の移り方は kanban の CLI を直に打つもので、断らない）。記録は kanban で、dispatcher の控えに項目を持たない

## 図

```mermaid
stateDiagram-v2
  state "待つ課題がある（queued）" as s_queued
  state "引き取れるのを待つ（todo）" as s_todo
  state "担当が働いている（doing）" as s_doing
  state "返した（review）" as s_review
  state "片付けた（done）" as s_done
  [*] --> s_todo: 課題を足した
  [*] --> s_queued: after つきで課題を足した
  s_queued --> s_todo: 待つ課題が全部 done になった
  s_queued --> s_todo: after を書き換えて待つ課題が無くなった
  s_todo --> s_doing: 担当を起動した（§7.2 #10）
  s_queued --> s_doing: 前の課題の PR の branch の上に積んで担当を起動した（§7.2 #10。ADR-0067 決めたこと 4・5。前の課題が gate を通って review にいる間）
  s_todo --> s_doing: Chief Engineer・レビュアーを起動した（andon design start・dispatcher がレビュアーの課題に打つ）
  s_todo --> s_todo: オーナーの課題（who： person）に問いを置いた（ask-one-by-one skill §3）
  s_queued --> s_queued: 前の課題を待つオーナーの課題（who： person）に問いを置いた（andon issue ask --new・ADR-0057 決めたこと 7。担当の課題は断る）
  s_doing --> s_doing: 報告・レビュー依頼・候補の一覧・走らせた記録・問いを書いた
  s_doing --> s_review: 確かめて返した（受け取られていない問いが無い。gate の問いは数えない。ADR-0083 決めたこと 7）
  s_doing --> s_review: Chief Engineer・トリアージが返した（受け取られていない問いが無い）
  s_review --> s_review: gate がオーナーの判断を問うた・片付けそこねた（from： gate）
  s_review --> s_doing: 直しが届いた（残った gate の問いは、dispatcher が 1 分以内に閉じる。ADR-0083 決めたこと 4）
  s_review --> s_done: マージのあと片付けた
  s_review --> s_done: 報告を返したレビュアーの課題を、返して 10 分たち端末がターンを終えたあとに片付けた（元の課題の片付けを待たない。dispatcher.md §2.18・§7.2 #35）
  s_review --> s_done: PR の無い課題（調べる課題・トリアージ・文書なしの返し）を読んで片付けた
  s_queued --> s_done: やめる（オーナーの go）
  s_todo --> s_done: やめる（オーナーの go）
  s_queued --> s_done: トリアージが未担当の課題を閉じた（andon triage apply の close）
  s_todo --> s_done: トリアージが未担当の課題を閉じた（andon triage apply の close）
  s_doing --> s_done: やめる（オーナーの go）・report.json に pr の無い課題をオーナーがマージした
  s_doing --> s_done: doing のうちにオーナーがマージした PR を andon issue settle が拾って片付けた（dispatcher.md §2.7）
  s_done --> [*]: 終わり
```

## 状態

| id | 状態 | 記録 |
|---|---|---|
| `queued` | 待つ課題がある（queued） |  |
| `todo` | 引き取れるのを待つ（todo） |  |
| `doing` | 担当が働いている（doing） |  |
| `review` | 返した（review） |  |
| `done` | 片付けた（done） |  |

## 移り方

| から | へ | 何が起きたら | 誰が | コマンド | 2 回起きてはいけない |
|---|---|---|---|---|---|
| （始まり・終わり） | `todo` | 課題を足した | kanban の CLI | `kanban add` |  |
| （始まり・終わり） | `queued` | after つきで課題を足した | kanban の CLI | `kanban add` |  |
| `queued` | `todo` | 待つ課題が全部 done になった | kanban の CLI | `kanban done` |  |
| `queued` | `todo` | after を書き換えて待つ課題が無くなった | kanban の CLI | `kanban set` |  |
| `todo` | `doing` | 担当を起動した（§7.2 #10） | AI | `andon issue start` | はい |
| `queued` | `doing` | 前の課題の PR の branch の上に積んで担当を起動した（§7.2 #10。ADR-0067 決めたこと 4・5。前の課題が gate を通って review にいる間） | AI | `andon issue start` | はい |
| `todo` | `doing` | Chief Engineer・レビュアーを起動した（andon design start・dispatcher がレビュアーの課題に打つ） | kanban の CLI | `kanban start` |  |
| `todo` | `todo` | オーナーの課題（who: person）に問いを置いた（ask-one-by-one skill §3） | AI | `andon issue ask` |  |
| `queued` | `queued` | 前の課題を待つオーナーの課題（who: person）に問いを置いた（andon issue ask --new・ADR-0057 決めたこと 7。担当の課題は断る） | AI | `andon issue ask` |  |
| `doing` | `doing` | 報告・レビュー依頼・候補の一覧・走らせた記録・問いを書いた | AI | `andon issue report・review-request・candidates・record・ask` |  |
| `doing` | `review` | 確かめて返した（受け取られていない問いが無い。gate の問いは数えない。ADR-0083 決めたこと 7） | AI | `andon issue submit` |  |
| `doing` | `review` | Chief Engineer・トリアージが返した（受け取られていない問いが無い） | kanban の CLI | `kanban review` |  |
| `review` | `review` | gate がオーナーの判断を問うた・片付けそこねた（from: gate） | 機械 | `andon issue ask` |  |
| `review` | `doing` | 直しが届いた（残った gate の問いは、dispatcher が 1 分以内に閉じる。ADR-0083 決めたこと 4） | kanban の CLI | `kanban start` |  |
| `review` | `done` | マージのあと片付けた | 機械 | `andon issue finish` |  |
| `review` | `done` | 報告を返したレビュアーの課題を、返して 10 分たち端末がターンを終えたあとに片付けた（元の課題の片付けを待たない。dispatcher.md §2.18・§7.2 #35） | 機械 | `andon issue finish` |  |
| `review` | `done` | PR の無い課題（調べる課題・トリアージ・文書なしの返し）を読んで片付けた | AI | `andon issue finish` |  |
| `queued` | `done` | やめる（オーナーの go） | AI | `andon issue finish` |  |
| `todo` | `done` | やめる（オーナーの go） | AI | `andon issue finish` |  |
| `queued` | `done` | トリアージが未担当の課題を閉じた（andon triage apply の close） | kanban の CLI | `kanban done` |  |
| `todo` | `done` | トリアージが未担当の課題を閉じた（andon triage apply の close） | kanban の CLI | `kanban done` |  |
| `doing` | `done` | やめる（オーナーの go）・report.json に pr の無い課題をオーナーがマージした | AI | `andon issue finish` |  |
| `doing` | `done` | doing のうちにオーナーがマージした PR を andon issue settle が拾って片付けた（dispatcher.md §2.7） | 機械 | `andon issue finish` |  |
| `done` | （始まり・終わり） | 終わり | kanban の CLI |  |  |
