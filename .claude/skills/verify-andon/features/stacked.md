# 積む起動の通し

前の課題がオーナーのマージを待つ間、Chief of Staff は `after` でそれを待つ後ろの課題を、前の課題の PR の上に積んで起動する（`andon issue start`）。積んだ担当は draft の PR を前の課題の branch へ向けて出し、gate は前の PR 待ち（`behind`）で置く。前の課題がマージされて `done` になると、gate が載せ替えの `fix` を返し、担当が `andon issue restack` で既定の branch の先へ載せ替え、PR は main へ向く draft でない PR としてオーナーに渡る。GitHub の側では、積んだ PR は Stacked PR の stack に入らない。この機能は、その一連を 1 本の課題で起動から main へ向く PR まで辿る（ADR-0067 受け入れ条件 14）。細かい機能は、辿る課題の全部がその段を通ったときだけ ok になる。段ごとの細かい確かめは、担当の起動の `wl-stacked`、報告と ready の `rr-stacked`・`rr-restack`、gate の `gt-record`・`gt-restack`、オーナー待ちの `ow-stackable` にある。

## 細かい機能

- `sk-launch` 当てたあとに、その行の時点の Chief of Staff の端末（kanban の履歴の config の行で辿る。Chief of Staff は起き直すと替わる）が `stacked_on` を書いた行（積んで起動した行）があり、`stacked_base` が 40 桁の commit で、そのとき前の課題が `review`（オーナーのマージ待ち）にいて、`stacked_base` が前の課題の報告（`report.json`）の commit と同じで（積んだあとに前の課題が `doing` に戻っていれば、報告は書き直されて積んだ時点が読めないので未確認）、前の課題の今の review の回の gate が通した head で（その head の gate の記録が前の課題が最後に `review` に入った行より後で、判定が `approve`・`needs_human`・`behind`、`merged` が false。`internal/waiting/stack.go` と同じ条件。その記録が積んだあとに書き直されていれば、積んだ時点の判定が読めないので未確認）、積んだ時点で、積んだ課題と前の課題がどちらも担当の課題で、積んだ課題に repo があって前の課題の repo と同じで、どちらも止められておらず（`hold`。`ledger.HoldOf` と同じ読み方）、前の課題の報告に PR があり、積んだ課題の `after` の相手のうち済んでいないもの（status が kanban の最後の列でないもの。ふつうは `done` でないもの）が前の課題 1 つだけで（積んだ時点の課題の欄は、積んだ行より前にその欄を書いた kanban の履歴の行か、無ければ `issue.yaml` で読む。`kanban add` は repo・profile・after を履歴に書かない。積んだあとにだけ書き換えた欄は積んだ時点が読めないので未確認）、その行のあとで課題が `doing` に入った。前の課題の最後の gate の判定も並べる。見る道: 検証の担当だけ。
  - 見るファイル: `internal/issue/start.go`、`internal/waiting/stack.go`、`package/skills/chief-of-staff/playbooks/start.md`
  - 照らす条件 1: 地図の「その行の時点の Chief of Staff の端末」。`stacked_on` を書いた行の書き手が、その行の時点の Chief of Staff の端末でなければ落ちる
  - 照らす条件 2: 地図の「`stacked_base` が 40 桁の commit」。`stacked_base` が 40 桁の commit でなければ落ちる
  - 照らす条件 3: 地図の「そのとき前の課題が `review`」。積んだとき前の課題が `review` にいなければ落ちる
  - 照らす条件 4: 地図の「`stacked_base` が前の課題の報告（`report.json`）の commit と同じ」。報告の commit と違うか、報告が無ければ落ちる
  - 照らす条件 5: 地図の「積んだあとに前の課題が `doing` に戻っていれば、報告は書き直されて積んだ時点が読めないので未確認」。積んだあとに前の課題が `doing` に戻っていれば、報告の commit と違っても落とさず未確認にする
  - 照らす条件 6: 地図の「前の課題の今の review の回の gate が通した head」。`stacked_base` の head に前の課題の gate の記録が無ければ落ちる
  - 照らす条件 7: 地図の「その head の gate の記録が前の課題が最後に `review` に入った行より後」。記録がそれより前なら落ちる
  - 照らす条件 8: 地図の「判定が `approve`・`needs_human`・`behind`」。記録の判定がこの 3 つのどれでもなければ落ちる
  - 照らす条件 9: 地図の「`merged` が false」。記録の `merged` が true なら落ちる
  - 照らす条件 10: 地図の「積んだ時点の判定が読めないので未確認」。その head の gate の記録が積んだあとに書き直されていれば、落とさず未確認にする
  - 照らす条件 11: 地図の「その行のあとで課題が `doing` に入った」。積んだ行の次の status が `doing` でなければ落ちる
  - 照らす条件 12: `internal/waiting/stack.go` の `of`。積んだ課題が、積んだ時点で担当の課題（レビュアーの課題・Chief Engineer の課題・オーナーの課題でない）でなければ落ちる
  - 照らす条件 13: `internal/waiting/stack.go` の `of`。前の課題が、積んだ時点で担当の課題でなければ落ちる
  - 照らす条件 14: `internal/waiting/stack.go` の `of`。積んだ課題に、積んだ時点で repo が無ければ落ちる
  - 照らす条件 15: `internal/waiting/stack.go` の `of`。前の課題の repo が、積んだ時点で積んだ課題の repo と違えば落ちる
  - 照らす条件 16: `internal/waiting/stack.go` の `of`。積んだ課題が、積んだ時点で止められていれば（`hold`。担当が自分で消した `hold` も止めたまま）落ちる
  - 照らす条件 17: `internal/waiting/stack.go` の `of`。前の課題が、積んだ時点で止められていれば落ちる
  - 照らす条件 18: `internal/waiting/stack.go` の `of`。前の課題の報告（`report.json`）に PR が無ければ落ちる
  - 照らす条件 19: `internal/waiting/stack.go` の `of`。積んだ時点で、積んだ課題の `after` の相手のうち、status が kanban の最後の列でないもの（kanban に無い相手を含む）が 1 つでなければ落ちる
  - 照らす条件 20: `internal/waiting/stack.go` の `of`。その残る 1 つが `stacked_on` の前の課題でなければ落ちる
  - 照らす条件 21: 地図の「積んだあとにだけ書き換えた欄は積んだ時点が読めないので未確認」。積んだ行より前に書いた行が無く、積んだあとにだけ書き換えた課題の欄があれば、落とさず未確認にする
- `sk-behind` 前の課題が `done` になる前に積んだ課題が受けた gate は `behind` か `fix` だけで、`behind` が 1 回以上ある。gate の記録（理由の 1 行目が「前の課題 <前の id> の PR がまだ main に入っていない」で `merged` が false）か、PR の head ごとの印 `andon/gate` の履歴（`gh api repos/<owner>/<repo>/commits/<head>/statuses` の黄 `pending` で説明文が「andon gate: 前の PR のマージを待っている」）で見る。前の PR 待ちの gate の記録は、同じ head の載せ替えの fix に上書きされ、通知も記録に残らない（dispatcher は届けるだけ）ので、載せ替えのあとは印の履歴だけが証拠になる。前の課題が入る前の緑 `success` の印も落とす。見る道: 検証の担当だけ。
  - 見るファイル: `internal/gate/stacked.go`、`internal/gate/decide.go`
- `sk-restack` 前の課題が `done` になったあと、積んだ課題の gate が、理由の 1 行目「前の課題 <前の id> が main に入った。andon issue restack で載せ替える」の `fix` を `restack: true` で返した。前の課題がマージされずに終わった回と、gate の前に担当が自分で載せ替えた回は、この道を通らないので未確認。見る道: 検証の担当だけ。
  - 見るファイル: `internal/gate/decide.go`、`internal/issue/merge.go`
- `sk-handoff` 積んだ印（`stacked_on`）を消した行（`andon issue restack`）のあと、課題が `review` に入り、最後の gate が `approve` か `needs_human`（main へ向く PR としての判定）で、`behind` ではない。見る道: 検証の担当だけ。
  - 見るファイル: `internal/issue/restack.go`、`package/skills/worker/`
- `sk-github` 載せ替えたあとの PR を `gh api` で読むと、向き先が既定の branch で、draft でなく、stack に入っていない（`gh api 'repos/<owner>/<repo>/stacks?pull_request=<n>'` が空の並びで、PR の `stack` の欄も空。登録なしで GitHub が stack にしていない）。PR の出来事（timeline）に stack に入った出来事（`added_to_stack`）が無く、draft を外した出来事（`ready_for_review`）がある。向き先の付け替えを、前の課題が `done` になる前のものと、あとのもの（`andon issue restack`。前の課題が done のあとにだけ載せ替え、向き先が既定の branch でないときだけ付け替える）に分ける。GitHub が自動で付け替えた証拠は、done の前の `automatic_base_change_succeeded` だけで、`向き先: GitHub が自動で付け替えた（…）` と出る。done の前の `base_ref_changed` は手でも出るので自動とは言わず、`向き先: 前の課題の done の前に向き先が変わったが、自動の付け替えの出来事は無い（…）` と出る。どちらも無ければ `向き先: GitHub は付け替えていない`。見る道: 検証の担当だけ。
  - 見るファイル: `internal/issue/restack.go`

## 辿り着き方（利用者から）

- Chief of Staff が `andon waiting list --json` の `stackable` に出た課題へ `andon issue start <id>` を打つ（playbooks/start.md）。
- 積んだ担当が `gh pr create --draft --base <前の課題の branch>` で PR を出し、`andon issue submit` で `review` に入れる。
- オーナーが前の課題の PR をマージする。dispatcher が片付け、積んだ課題の gate を回し直す。
- 担当が載せ替えの fix を受けて `andon issue restack <id>` を打ち、`andon issue submit` で返す。

## 動かし方

前提:

- `scripts/doctor.sh` が終了コード 0。
- 当てたあとに Chief of Staff が積んで起動した課題がある（検証の担当は起動しない。依頼書が観察の相手の 3 つの課題を名指す）。無ければ `note sk-launch` を出して終了コード 3（未確認）。
- `gh api` で repo を読める（`gh auth status`）。読めなければ `note sk-github`（と、記録が上書きされたあとは `note sk-behind`）を出し、未確認にする。

- **通しで動かす。** `andon issue record <自分の課題> -- bash .claude/skills/verify-andon/scripts/drive.sh stacked <検証する commit>` を打つ。積んだ行が検証する commit の当たっていた間にある課題を、その後の出来事は今まで辿る（オーナーのマージを挟むので、次の commit が当たっても追う）。積んだ課題ごとに `-- <id>: 前の課題 … の上に積んだ行` の段と gate の記録・印の行と、段を通ったときの `  | ok <細かい機能>: …` の行が出る。
- **段ごとに読む。** 最後に `ok   sk-launch: 積んだ課題 <n> 件とも通った` のように、細かい機能ごとに全部の課題が通ったかが出る。一部だけなら `note sk-…: 積んだ課題 <n> 件のうち <m> 件だけ通った`。まだ起きていない段は課題ごとの `note sk-…` の行で、何が起きれば読めるかを書く。全部の段が ok になるまでは終了コード 3。オーナーが前の課題をマージする前は sk-launch・sk-behind までで、マージのあと担当が載せ替えて返すと残りが読める。
- **GitHub を読む（sk-github）。** 道が打つのは `gh api -H 'X-GitHub-Api-Version: 2026-03-10' repos/<owner>/<repo>/pulls/<n>` と `gh api -H 'X-GitHub-Api-Version: 2026-03-10' 'repos/<owner>/<repo>/stacks?pull_request=<n>'` と `gh api -H 'X-GitHub-Api-Version: 2026-03-10' --paginate repos/<owner>/<repo>/issues/<n>/timeline` で、出力の要る欄が段の中に出る。stack の一覧は、積んでいる間（draft のうち）にも同じ command を手で打てる。空の並び `[]` なら stack に入っていない。PR の応答には `stack` の欄が出ないことがあるので、欄だけで判定しない。
- **draft と向き先を積んでいる間に読む。** 道は今の PR を読むので、積んでいる間の形は、そのとき `gh pr view <n> --json isDraft,baseRefName` を手で打って記録に撮る（`true` と前の課題の branch）。前の課題のマージの直後（担当が載せ替える前）に同じ command を打つと、GitHub が向き先を付け替えたかが見える。

## 変えたら動かすパス

- `internal/issue/start.go`
- `internal/waiting/stack.go`
- `internal/gate/stacked.go`
- `internal/gate/decide.go`
- `internal/issue/merge.go`
- `internal/issue/restack.go`
- `package/skills/chief-of-staff/playbooks/start.md`
- `package/skills/worker/`

## 既に見ている検査

- `tests/andon-issue.sh`（積んで起動する・載せ替えの口）
- `tests/andon-gate.sh`（behind と載せ替えの fix）
- `tests/andon-dispatcher.sh`（前の課題の done で gate を回し直す）
- `go test ./internal/gate/ ./internal/issue/`

## 落とし穴

- 道は課題の今の記録を読む。同じ head の gate は記録を上書きするので、前の PR 待ちの回数は head の数で数える。載せ替えの fix が behind と同じ head に付くと behind の記録は消え、証拠は PR の印の履歴だけになる。
- 前の課題がマージされずに終わった回（理由「マージされずに終わった」の behind）は、載せ替えの道を通らないので sk-restack から先は未確認になる。壊れではない。
- 担当が `doing` のうちに前の課題が `done` になり、gate の前に自分で載せ替えた回も、gate が載せ替えを頼む道を通らない。sk-restack は未確認のまま、sk-handoff と sk-github は読める。
- GitHub の向き先の付け替えは、前の課題の branch がマージで消えたときだけ起きる（repo の自動削除の設定）。前の課題の done の前の付け替えの出来事が無ければ「GitHub は付け替えていない」と出る。前の課題の branch が消えたときの付け替えが、`automatic_base_change_succeeded` か `base_ref_changed` のどちらで出るかは確かめていない。`base_ref_changed` だけなら、出た行の時刻を前の課題のマージの時刻と並べて読む。壊れではない。gh の token は同じアカウントなので、出来事の actor では見分けられない。
- `gh api` の `stack` の欄は、API のバージョンの見出しを付けないと返らないことがある。見出しは道が付ける。手で打つときも付ける。
