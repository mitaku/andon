# 止まった担当の知らせ

dispatcher の見回りは、担当が `idle`／`done` のまま 15 分たつと、Chief of Staff に通知 `stalled` を知らせる。ただしレビュー待ちの担当は止まって見えても待っているので、`parent` で結んだレビュアーの子の課題（`profile` が `-review` で終わる）が `todo`／`doing` の間は知らせない。担当の子の課題（`profile` が `-review` で終わらない）とオーナーの課題はレビュアーでないので、その間も知らせる。

## 細かい機能

- `st-worker-child` 担当の子の課題が `todo` の間に親の担当が `idle` のまま 20 分たつと、親の課題に通知 `stalled` が積まれる。見る道: 検証の担当だけ。
  - 見るファイル: `internal/dispatcher/pickup.go`、`internal/dispatcher/dispatcher.go`
- `st-worker-child-doing` 担当の子の課題が `doing` の間に親の担当が `idle` のまま 20 分たつと、親の課題に通知 `stalled` が積まれる。見る道: 検証の担当だけ。
  - 見るファイル: `internal/dispatcher/pickup.go`、`internal/dispatcher/dispatcher.go`
- `st-reviewer-child` レビュアーの子の課題が `doing` の間は、親の担当が `idle` のまま 20 分たっても通知 `stalled` を積まない。レビュアーの子の課題を返したあとの巡で積む。見る道: 検証の担当だけ。
  - 見るファイル: `internal/dispatcher/pickup.go`、`internal/dispatcher/dispatcher.go`
- `st-first-timeout` 最初のメッセージが届いていない担当（ラベル `first_message.sent=false`）へ dispatcher が送り直す `hc send` が 2 分で返らないと、dispatcher は hc を止め、届いたか分からないので送り直さない。次の巡で `hc send` を打たずにラベルだけ外す（二重に送らない。届いていなければ担当は `idle` のまま `stalled` で届く）。hc 0.1.20 からの `hc send` はオーナーの打ちかけの下書きを最大 60 秒待ち、待つ間に止められれば打たないが、打ち始めたあとは止められても打ち終える。見る道: 検証の担当だけ。
  - 見るファイル: `internal/dispatcher/pickup.go`
- `st-first-draft-wait` 最初のメッセージを送り直す `hc send` の待ちは、hc の設定（`$XDG_CONFIG_HOME` か `~/.config` の `herdr-core/config.toml`）の `draft_wait` に 1 分を足した長さ（10 分で頭を打つ。設定が無いか読めなければ draft_wait を 60 秒とみて 2 分）。`draft_wait = 30` を置くと、返らない `hc send` を 90 秒で止める。見る道: 検証の担当だけ。
  - 見るファイル: `internal/dispatcher/pickup.go`

## 辿り着き方（利用者から）

- Chief of Staff は、止まった担当を dispatcher の通知 `stalled` で受け取る。
- 担当が `andon issue review-request` でレビューを頼み、dispatcher がレビュアーの子の課題を起動している間は、担当が止まっていても通知は来ない。
- Chief of Staff が `andon issue create --parent <id>` で担当の子の課題を切った間も、親の担当が止まれば通知は来る。

## 動かし方

前提:

- `scripts/doctor.sh` が終了コード 0。

- **通しで動かす。** `andon issue record <自分の課題> -- bash .claude/skills/verify-andon/scripts/drive.sh stalled <検証する commit>` を打つ。偽のセルの repo（オーナーが委譲 preset work を commit したもの）に、場面ごとにプロジェクト `st1`・`st2`・`st3` を作り、本物の `andon dispatcher run --once --project <slug>` を2巡回す。担当 `tw` の端末は偽の `hc` が答え、最初の巡は `working`、2 巡目は `status_ms` が 20 分前の `idle` で見せる。積まれた通知は dispatcher の控え（`<slug>.json` の `pending`）で読む。
- **担当の子の課題が todo。** `st-worker-child` の行に、`pending` の `stalled` の行と子の課題の `status: todo`・`profile: claude-medium` が出る。`ok   st-worker-child` が見えれば動いた。
- **担当の子の課題が doing。** `st-worker-child-doing` の行に、`pending` の `stalled` の行と子の課題の `status: doing` が出る。`ok   st-worker-child-doing` が見えれば動いた。
- **レビュアーの子の課題が doing。** `st-reviewer-child` の行に「doing の間 0 件・返したあと 1 件」が出る。`ok   st-reviewer-child` が見えれば、レビュー待ちは知らせず、返したあとは知らせた。
- **最初のメッセージの hc send が返らない。** `st-first-timeout` の行に「返らない巡: hc send 1 回・<秒> 秒で戻った。次の巡: hc send 0 回・ラベルを外す 1 回」とログの1行（「届いたか分からないので送り直さない」）が出る。返らない巡は 2 分かかる。`ok   st-first-timeout` が見えれば、送り直さずにラベルだけ外した。
- **draft_wait の設定に合わせて待つ。** `st-first-draft-wait` の行に「返らない巡: hc send 1 回・<秒> 秒で戻った」（90 秒ほど）とログの1行（「1m30s で返らなかった」）が出る。`ok   st-first-draft-wait` が見えれば、hc の設定を読んで待つ長さを決めた。

## 変えたら動かすパス

- `internal/dispatcher/pickup.go`

## 既に見ている検査

- `go test ./internal/dispatcher/` の `TestFirstMessageSendTimesOut`（hc send と hc keys が返らないときに送り直さない）と `TestFirstSendWaitFollowsDraftWait`（draft_wait の設定から待つ長さを決める）
- `go test ./internal/dispatcher/` の `TestOwnerChildDoesNotHideStalled`（オーナーの課題・担当の子の課題・レビュアーの子の課題ごとの stalled）と `TestJudge`
- `tests/andon-dispatcher.sh`（18c: 問いの答えを待つ間の stalled）

## 落とし穴

- dispatcher は最初の巡で見た端末の状態を、知らせずに控えに書く。最初の巡から `idle` のまま 20 分で見せると、2 巡目も同じ状態なので知らせない。道は最初の巡を `working` で見せる。
- 当てたコードが直す前のもの（担当の子の課題の間も知らせない）なら、`st-worker-child` と `st-worker-child-doing` が FAIL になり、`st-reviewer-child` は ok のまま。検証する commit が当たっているか、`andon version` の commit で確かめる。
