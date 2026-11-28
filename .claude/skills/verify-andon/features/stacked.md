# 積む起動の通し

前の課題がオーナーのマージを待つ間、Chief of Staff は `after` でそれを待つ後ろの課題を、前の課題の PR の上に積んで起動する（`andon issue start`）。積んだ担当は draft の PR を前の課題の branch へ向けて出し、gate は前の PR 待ち（`behind`）で置く。前の課題がマージされて `done` になると、gate が載せ替えの `fix` を返し、担当が `andon issue restack` で既定の branch の先へ載せ替え、PR は main へ向く draft でない PR としてオーナーに渡る。GitHub の側では、積んだ PR は Stacked PR の stack に入らない。この機能は、その一連を 1 本の課題で起動から main へ向く PR まで辿る（ADR-0067 受け入れ条件 14）。段ごとの細かい確かめは、担当の起動の `wl-stacked`、報告と ready の `rr-stacked`・`rr-restack`、gate の `gt-record`・`gt-restack`、オーナー待ちの `ow-stackable` にある。

## 細かい機能

- `sk-launch` 当てたあとに Chief of Staff の端末が `stacked_on` を書いた行（積んで起動した行）があり、`stacked_base` が 40 桁の commit で、そのとき前の課題が `review`（オーナーのマージ待ち）にいて、その行のあとで課題が `doing` に入った。前の課題の最後の gate の判定も並べる。見る道: 検証の担当だけ。
  - 見るファイル: `internal/issue/start.go`、`internal/waiting/stack.go`、`package/skills/chief-of-staff/playbooks/start.md`
- `sk-behind` 前の課題が `done` になる前に積んだ課題が受けた gate は `behind` か `fix` だけで、`behind` が 1 回以上あり、その理由の 1 行目が「前の課題 <前の id> の PR がまだ main に入っていない」で `merged` が false。見る道: 検証の担当だけ。
  - 見るファイル: `internal/gate/stacked.go`、`internal/gate/decide.go`
- `sk-restack` 前の課題が `done` になったあと、積んだ課題の gate が、理由の 1 行目「前の課題 <前の id> が main に入った。andon issue restack で載せ替える」の `fix` を `restack: true` で返した。前の課題がマージされずに終わった回と、gate の前に担当が自分で載せ替えた回は、この道を通らないので未確認。見る道: 検証の担当だけ。
  - 見るファイル: `internal/gate/decide.go`、`internal/issue/merge.go`
- `sk-handoff` 積んだ印（`stacked_on`）を消した行（`andon issue restack`）のあと、課題が `review` に入り、最後の gate が `approve` か `needs_human`（main へ向く PR としての判定）で、`behind` ではない。見る道: 検証の担当だけ。
  - 見るファイル: `internal/issue/restack.go`、`package/skills/worker/`
- `sk-github` 載せ替えたあとの PR を `gh api` で読むと、向き先が既定の branch で、draft でなく、`stack` の欄が空（登録なしで GitHub が stack にしていない）。PR の出来事（timeline）に stack に入った出来事（`added_to_stack`）が無く、draft を外した出来事（`ready_for_review`）がある。載せ替えより前の向き先の付け替え（`base_ref_changed`・`automatic_base_change_succeeded`）を並べ、GitHub が付け替えたかを見せる。見る道: 検証の担当だけ。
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
- `gh api` で repo を読める（`gh auth status`）。読めなければ `note sk-github` を出し、sk-github は未確認。

- **通しで動かす。** `andon issue record <自分の課題> -- bash .claude/skills/verify-andon/scripts/drive.sh stacked <検証する commit>` を打つ。積んだ行が検証する commit の当たっていた間にある課題を、その後の出来事は今まで辿る（オーナーのマージを挟むので、次の commit が当たっても追う）。積んだ課題ごとに `-- <id>: 前の課題 … の上に積んだ行` の段と gate の記録の行が出る。
- **段ごとに読む。** `ok   sk-launch`・`ok   sk-behind`・`ok   sk-restack`・`ok   sk-handoff`・`ok   sk-github` が課題ごとに見えれば、その段まで動いた。まだ起きていない段は `note sk-…` の行で、何が起きれば読めるかを書く。全部の段が ok になるまでは終了コード 3。オーナーが前の課題をマージする前は sk-launch・sk-behind までで、マージのあと担当が載せ替えて返すと残りが読める。
- **GitHub を読む（sk-github）。** 道が打つのは `gh api -H 'X-GitHub-Api-Version: 2026-03-10' repos/<owner>/<repo>/pulls/<n>` と `gh api -H 'X-GitHub-Api-Version: 2026-03-10' --paginate repos/<owner>/<repo>/issues/<n>/timeline` で、出力の要る欄が段の中に出る。stack の一覧は `gh api -H 'X-GitHub-Api-Version: 2026-03-10' 'repos/<owner>/<repo>/stacks?pull_request=<n>'` で、積んでいる間（draft のうち）にも手で打てる。空の並び `[]` なら stack に入っていない。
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

- 道は課題の今の記録を読む。同じ head の gate は記録を上書きするので、前の PR 待ちの回数は head の数で数える。
- 前の課題がマージされずに終わった回（理由「マージされずに終わった」の behind）は、載せ替えの道を通らないので sk-restack から先は未確認になる。壊れではない。
- 担当が `doing` のうちに前の課題が `done` になり、gate の前に自分で載せ替えた回も、gate が載せ替えを頼む道を通らない。sk-restack は未確認のまま、sk-handoff と sk-github は読める。
- GitHub の向き先の付け替えは、前の課題の branch がマージで消えたときだけ起きる（repo の自動削除の設定）。載せ替えの前の付け替えの出来事が無ければ「GitHub は付け替えていない」と出る。壊れではない。
- `gh api` の `stack` の欄は、API のバージョンの見出しを付けないと返らないことがある。見出しは道が付ける。手で打つときも付ける。
