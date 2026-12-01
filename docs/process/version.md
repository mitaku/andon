# 前のタグからの変更の数

> このファイルは `andon process render` が [`process/states/version.yaml`](../../process/states/version.yaml) から作ったもの。直すときは YAML を直して作り直す（手で直さない）。

出所: dispatcher.md §2.15。kanban の config.yaml の repos ごと。origin の既定の branch の first-parent の上で一番近いタグからの commit の数（squash でマージする repo では PR の数）を 30 分ごとに数え、線（仮に 50 本）の倍に達した段を控える。タグの無い repo・checkout の無い repo は数えない

## 図

```mermaid
stateDiagram-v2
  state "線の中（前のタグからの数が線に達していない・タグが無い）" as s_within
  state "線の倍に達したと知らせた（タグと段の組ごとに 1 回。数えた結果は線の中でも控える）" as s_told
  [*] --> s_within: dispatcher が kanban を回り始めた
  s_within --> s_told: 前のタグからの数が線に達した。version を Chief of Staff に届ける（§7.2 #32）
  s_told --> s_told: 前のタグからの数が線の次の倍に達した。version を 1 回届ける（§7.2 #32）
  s_told --> s_within: 新しいタグが打たれた（前のタグの段を捨てて数え直す）
```

## 状態

| id | 状態 | 記録 |
|---|---|---|
| `within` | 線の中（前のタグからの数が線に達していない・タグが無い） |  |
| `told` | 線の倍に達したと知らせた（タグと段の組ごとに 1 回。数えた結果は線の中でも控える） | `dispatcher:Version` |

## 移り方

| から | へ | 何が起きたら | 誰が | コマンド | 2 回起きてはいけない |
|---|---|---|---|---|---|
| （始まり・終わり） | `within` | dispatcher が kanban を回り始めた | 機械 | `andon dispatcher run` |  |
| `within` | `told` | 前のタグからの数が線に達した。version を Chief of Staff に届ける（§7.2 #32） | 機械 |  | はい |
| `told` | `told` | 前のタグからの数が線の次の倍に達した。version を 1 回届ける（§7.2 #32） | 機械 |  | はい |
| `told` | `within` | 新しいタグが打たれた（前のタグの段を捨てて数え直す） | AI | `git push origin refs/tags/<tag>` |  |
