# オーナーの手作業

Chief of Staff は、オーナーにしかできない手作業を `andon task create "<してほしいこと>" --only-owner "<理由>"` で作る。束でない手作業は、呼ぶか（`--now`）置いておくか（`--later "<理由>" --until <日付>`）を必ず言い切り、`who: person` と印 `only_owner` を持つ 1 本の課題になる。依頼書は、してほしいこと・オーナーにしかできない理由・出どころ・期限の目安・手順の正・済んだかの確かめ・済んだら Chief of Staff に言うこと、の順に command が書く。置いておく手作業は `--batch rebuild` で束（予約キー `batch` を持つ置いてある課題）に 1 行足し、行は束の課題の記録（`library/batch.jsonl`）に残る。セルを作り直したあと、Chief of Staff は `andon task call <束>` で束を呼び、まだ見られない行を `--carry` で新しい置いてある束へ持ち越す。オーナーが済ませた行は `andon task close <束> <番号>` で済みにする。

## 細かい機能

- `tk-create` 束でない手作業は、`who: person` と印 `only_owner` を持つ 1 本の課題になり、依頼書が決めたこと 12 の型の順で、`andon waiting list --json` の `kind` が `task` の行に出る。見る道: 検証の担当だけ。
  - 見るファイル: `internal/task/task.go`、`internal/task/cmd.go`、`internal/cli/leaves.go`
  - 照らす条件 1: `internal/task/task.go` の `addTask`。課題に `who: person` と `only_owner` を書く
  - 照らす条件 2: `internal/task/task.go` の `Brief`。依頼書は決めたこと 12 の型の順の行を全部持つ
  - 照らす条件 3: `internal/task/task.go` の `addTask`。`--now` の手作業は置いておく印を書かず、waiting の呼ぶ行になる
- `tk-refuse` 束でないのに `--now` も `--later` も無い・`--later` に `--until` が無い・Chief of Staff でない端末の `--batch` は、理由を 1 行出して断り、課題の数を変えない。見る道: 検証の担当だけ。
  - 見るファイル: `internal/task/cmd.go`、`internal/task/task.go`
  - 照らす条件 1: `internal/task/cmd.go` の `CreateMain`。束でないのに `--now` も `--later` も無ければ断る
  - 照らす条件 2: `internal/task/task.go` の `Validate`。束でない手作業の `--later` に `--until` が無ければ断る
  - 照らす条件 3: `internal/task/cmd.go` の `chiefOfStaff`。印を書く葉（`--batch`）は Chief of Staff の端末だけが打てる
- `tk-batch` `--batch rebuild` を違う出どころの鍵で 2 回打つと、`batch` が `rebuild` の課題は 1 本で、依頼書に番号の付いた行が 2 行あり、waiting の手作業の行は 1 つ増えるだけでその行は置いてある。同じ鍵でもう 1 回打っても行は増えない。見る道: 検証の担当だけ。
  - 見るファイル: `internal/task/task.go`、`internal/task/cmd.go`、`cmd/kanban/main.go`、`internal/contract/schema.go`
  - 照らす条件 1: `internal/task/task.go` の `placed`。同じ `batch` の置いてある束があれば、新しい束を作らずにそこへ足す
  - 照らす条件 2: `internal/task/task.go` の `render`。依頼書は開いている行を番号つきで並べる（`kanban brief` で書き直す）
  - 照らす条件 3: `internal/task/task.go` の `ensurePlaced`。束は置いておく印（`later`）を持ち、waiting の置いてある行になる
  - 照らす条件 4: `internal/task/task.go` の `findKey`。同じ出どころの鍵の行がどれかの束にあれば、行を足さない
- `tk-call` `andon task call <束> --carry 2` は、束の置いておく印を外して呼ぶ行にし、元の束は行 1 だけを持ち、新しい置いてある束が行 2 を元の足した日時と鍵のまま持つ。そのあとの `--batch rebuild` の行は新しい束に足される。見る道: 検証の担当だけ。
  - 見るファイル: `internal/task/task.go`、`internal/task/cmd.go`
  - 照らす条件 1: `internal/task/task.go` の `Call`。呼んだ束の `later` と `later_until` を消す
  - 照らす条件 2: `internal/task/task.go` の `Call`。持ち越した行は、元の行の足した日時と鍵のまま先の束に足す
  - 照らす条件 3: `internal/task/task.go` の `ensurePlaced`。持ち越す先は呼んだ束を除いた置いてある束で、そのあとの行もそこへ足す
- `tk-close` `andon task close <束> 1` は、残りの行の数を出し、束の依頼書から済んだ行を外し、記録に足した・持ち越した・済んだの 3 種の行を残す。見る道: 検証の担当だけ。
  - 見るファイル: `internal/task/task.go`、`internal/task/cmd.go`
  - 照らす条件 1: `internal/task/cmd.go` の `CloseMain`。済みにしたあと、残りの行の数を出す
  - 照らす条件 2: `internal/task/task.go` の `Close`。依頼書を記録から作り直し、済んだ行を開いている行から外す
  - 照らす条件 3: `internal/task/task.go` の `Close`。記録に済んだ行（`close`）を足す

## 辿り着き方（利用者から）

- Chief of Staff が、オーナーにしかできない手作業を `andon task create` で作る（ADR-0074 決めたこと 12。手引きの文は別の変更で書き換える）。
- トリアージの `andon triage apply` が、手作業の `person`（`batch` があれば束の行）を同じ関数で作る（`tr-batch`）。
- オーナーと役が `andon waiting list` で、手作業の行（束は 1 行）を読む。
- セルを作り直したあと、Chief of Staff が `andon task call` で束を呼び、オーナーの答えで `andon task close` を打つ。

## 動かし方

前提:

- `scripts/doctor.sh` が終了コード 0。

- **通しで動かす。** `andon issue record <自分の課題> -- bash .claude/skills/verify-andon/scripts/drive.sh task <検証する commit>` を打つ。切り離した kanban に、Chief of Staff の端末 `tc` で手作業を作る。
- **束でない手作業を作る。** `tk-create` の行に、`--now` で作った課題の `who`・`only_owner`、依頼書、`andon waiting list --json` の行が出る。`ok   tk-create` が3行見えれば動いた。
- **断る。** `tk-refuse` の行に、3 つの打ち方の理由の 1 行が出る。`ok   tk-refuse` が3行見えれば動いた。
- **束に足す。** `tk-batch` の行に、束の依頼書と記録、waiting の行が出る。`ok   tk-batch` が4行見えれば動いた。
- **呼んで持ち越す。** `tk-call` の行に、呼んだ束の印と、新しい束の記録が出る。`ok   tk-call` が3行見えれば動いた。
- **済みにする。** `tk-close` の行に、残りの行の数と、元の束の依頼書と記録が出る。`ok   tk-close` が3行見えれば動いた。

## 変えたら動かすパス

- `internal/task/`
- `cmd/kanban/main.go`
- `internal/cli/leaves.go`
- `internal/contract/schema.go`

## 既に見ている検査

- `tests/andon-issue.sh`（作る・断る・束に足す・呼んで持ち越す・済みにする。受け入れ条件 11〜13）
- `go test ./internal/task/`（止める所ごとに打ち直して揃うこと・記録の読めない行を断ること・形の確かめ）
- `tests/schema.sh`（束の記録の形 `schema/batch.schema.json` と、`tests/andon-issue.sh` が写した記録）

## 落とし穴

- 束を作る `create` と `call` は置いておく印を書くか外すので、Chief of Staff の端末（kanban の `config.yaml` の `chief_of_staff`）でだけ通る。道は `tc` で打つ。
- 束の依頼書は記録から作り直すので、依頼書を手で直しても次の書き込みで戻る。行の正は記録（`library/batch.jsonl`）。
- `andon waiting list` は束の予約キー `batch` を読まない。束は手作業の 1 行として出て、置いておく印で置いてある行になる。
