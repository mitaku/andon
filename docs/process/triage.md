# 仕分け（Triage）

> このファイルは `andon process render` が [`process/workstreams/triage.yaml`](../../process/workstreams/triage.yaml) から作ったもの。直すときは YAML を直して作り直す（手で直さない）。

目的: kanban に溜まったものと外のお知らせを仕分けて、課題に切る・閉じる・オーナーへ回すを決める

## きっかけ

| きっかけ | 種類 | 中身 | 最初の手順 |
|---|---|---|---|
| routine | 通知 | 通知 `ready` | `start` |
| person | オーナーの依頼 |  | `add` |
| signal | 通知 | 通知 `signal` | `signal` |
| memory | 通知 | 通知 `memory` | `add` |
| report | 通知 | 通知 `report` | `check` |

## 流れ

```mermaid
flowchart LR
  classDef machine fill:#dbeafe,stroke:#1d4ed8,color:#0b1b3a
  classDef ai fill:#dcfce7,stroke:#15803d,color:#052e16
  classDef person fill:#fef3c7,stroke:#b45309,color:#3b1d02
  classDef event fill:#f3f4f6,stroke:#4b5563,color:#111827
  t_routine(("routine")):::event
  t_person(("person")):::event
  t_signal(("signal")):::event
  t_memory(("memory")):::event
  t_report(("report")):::event
  subgraph lane_machine["機械"]
    s_collect("溜まったものを拾う"):::machine
    s_apply("仕分けを kanban に当てる"):::machine
    s_finish("トリアージの課題を片付ける"):::machine
  end
  subgraph lane_ai["AI"]
    s_signal("外のお知らせを直す課題に切る"):::ai
    s_add("オーナーのゴールか memory の量でトリアージの課題を足す"):::ai
    s_start("仕分けの担当を、ダイジェストの次に、ほかの課題より先に起動する"):::ai
    s_sort("項目ごとに確かめて仕分ける"):::ai
    s_check("仕分けを確かめる"):::ai
    g_check{"分かれ道"}
    s_follow("足した課題を起動し、オーナーへ伝える"):::ai
  end
  t_routine --> s_start
  t_person --> s_add
  t_signal --> s_signal
  t_memory --> s_add
  t_report --> s_check
  s_signal -->|"kanban（直す課題。links に信号の url）"| fin
  s_add -->|"kanban（トリアージの課題）"| s_start
  s_start -->|"hc（担当の端末）・kanban（doing）"| s_collect
  s_collect -->|"library/items.json"| s_sort
  s_sort -->|"library/decisions.json・報告・kanban（review）"| fin
  s_check -->|"library/verdicts.json"| g_check
  g_check -->|"閉じる理由が読めない・覆した"| s_sort
  g_check -->|"全部を閉じてよいと読んだ"| s_apply
  s_apply -->|"kanban（閉じた・足した課題と、判断のオーナーの課題に置いた問い）・library/triage/<日付>-<id>.md・library/triage/<日付>-<id>.json"| s_finish
  s_finish -->|"kanban（done）"| s_follow
  s_follow -->|"hc（担当の端末）・herdr notification・オーナーへの 1 問"| fin
  fin(("終わり")):::event
```

## 手順

| id | 手順 | やる者 | 入るもの | 出るもの | 次 |
|---|---|---|---|---|---|
| `signal` | 外のお知らせを直す課題に切る | AI | `notification.signal` | `kanban（直す課題。links に信号の url）` | 終わり |
| `add` | オーナーのゴールか memory の量でトリアージの課題を足す | AI | `オーナーの言葉（ゴール）`・`notification.memory`・`kanban（動いているトリアージ）` | `kanban（トリアージの課題）` | `start` |
| `start` | 仕分けの担当を、ダイジェストの次に、ほかの課題より先に起動する | AI | `notification.ready`・`andon waiting list --json（slots）` | `hc（担当の端末）`・`kanban（doing）` | `collect` |
| `collect` | 溜まったものを拾う | 機械 | `kanban（報告の Next・For AGENTS.md・その節と問いの節の見送り・問い・申告・todo・片付けの残り）`・`repo の最新の main（origin）` | `library/items.json` | `sort` |
| `sort` | 項目ごとに確かめて仕分ける | AI | `library/items.json`・`PR と repo（項目の commit）と kanban の実物` | `library/decisions.json`・`報告`・`kanban（review）` | 終わり |
| `check` | 仕分けを確かめる | AI | `notification.report`・`報告`・`library/decisions.json`・`andon triage apply --dry-run の出力（review の表）` | `library/verdicts.json` | `sort`（閉じる理由が読めない・覆した）・`apply`（全部を閉じてよいと読んだ） |
| `apply` | 仕分けを kanban に当てる | 機械 | `library/decisions.json`・`library/items.json`・`library/verdicts.json` | `kanban（閉じた・足した課題と、判断のオーナーの課題に置いた問い）`・`library/triage/<日付>-<id>.md`・`library/triage/<日付>-<id>.json` | `finish` |
| `finish` | トリアージの課題を片付ける | 機械 | `kanban（review）` | `kanban（done）` | `follow` |
| `follow` | 足した課題を起動し、オーナーへ伝える | AI | `library/triage/<日付>-<id>.md`・`kanban（オーナーの課題）` | `hc（担当の端末）`・`herdr notification`・`オーナーへの 1 問` | 終わり |

## 機械がやる手順

| id | コマンド | 記録 | 2 回起きてはいけない |
|---|---|---|---|
| `collect` | `andon triage collect` | `library/items.json` |  |
| `apply` | `andon triage apply` | `library/triage/<日付>-<id>.json` |  |
| `finish` | `andon issue finish` |  |  |

## AI がやる手順

| id | どうやるか（SKILL の節・手引き） | 自分で決めてよいこと | オーナーに聞くこと |
|---|---|---|---|
| `signal` | `chief-of-staff/playbooks/cut.md` | 直す課題に切る・依頼書の要点 | レベル C の直しを進めてよいか（line） |
| `add` | `chief-of-staff/playbooks/triage.md` | 足すか（同時に 1 つ） |  |
| `start` | `chief-of-staff/playbooks/triage.md`・`chief-of-staff/playbooks/start.md` | オーナーに聞かずに起動する・枠が空くまで待つ |  |
| `sort` | `triage#3`・`triage#4`・`worker#7` | close・fix・bundle・person・keep |  |
| `check` | `chief-of-staff/playbooks/triage.md` | 判断の閉じと課題の閉じを 1 件ずつ閉じてよいか覆すか（andon triage verdict）・担当に戻す・適用する |  |
| `follow` | `chief-of-staff/playbooks/triage.md`・`ask-one-by-one` | fix と bundle の課題を起動する・片付け待ちを finish する | 何を作るか（person に仕分けた項目）（business）・使い勝手の好み（person に仕分けた項目）（users）・外との約束と公開（person に仕分けた項目）（promise）・消す・本番・権限（person に仕分けた項目）（irreversible）・ラインの変更（person に仕分けた項目）（line） |

見るもの（手順の入るものの和）: `notification.signal`・`オーナーの言葉（ゴール）`・`notification.memory`・`kanban（動いているトリアージ）`・`notification.ready`・`andon waiting list --json（slots）`・`kanban（報告の Next・For AGENTS.md・その節と問いの節の見送り・問い・申告・todo・片付けの残り）`・`repo の最新の main（origin）`・`library/items.json`・`PR と repo（項目の commit）と kanban の実物`・`notification.report`・`報告`・`library/decisions.json`・`andon triage apply --dry-run の出力（review の表）`・`library/verdicts.json`・`kanban（review）`・`library/triage/<日付>-<id>.md`・`kanban（オーナーの課題）`

残すもの（手順の出るものの和）: `kanban（直す課題。links に信号の url）`・`kanban（トリアージの課題）`・`hc（担当の端末）`・`kanban（doing）`・`library/items.json`・`library/decisions.json`・`報告`・`kanban（review）`・`library/verdicts.json`・`kanban（閉じた・足した課題と、判断のオーナーの課題に置いた問い）`・`library/triage/<日付>-<id>.md`・`library/triage/<日付>-<id>.json`・`kanban（done）`・`herdr notification`・`オーナーへの 1 問`

## 数えるもの

`flow.closed`・`flow.wip_end`・`flow.wait.todo`
