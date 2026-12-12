# dispatcher のマージ

gate が approve を決め、`merge: auto` で委譲の範囲の中なら、dispatcher が `gh pr merge` を打ってマージし、`gh pr view` で PR を読み直して `MERGED` とマージの commit を確かめてから、gate の記録に `merged` を書いて片付ける。`gh pr merge` が失敗したときも PR を読み直し、オーナーが先に同じ head でマージしていれば、問いにせずオーナーのマージの道へ渡す。どちらの読み直しも、`gh pr view` が一時に落ちただけでは問いにせず、間をおいて3回まで読み直す。3回とも読めなければ、確かめずに片付けず、オーナーへの問いにする。

## 細かい機能

- `mg-reread` `gh pr merge` が通ったあとの読み直しが1回落ちても問いにせず、読み直して `MERGED` を確かめ、gate の記録に `merged` を書く。見る道: 検証の担当だけ。
  - 見るファイル: `internal/issue/merge.go`
- `mg-reread-exhausted` マージのあとの読み直しが3回とも落ちたら、gate の記録に `merged` を書かず、課題を片付けず、問いを1つ出す。見る道: 検証の担当だけ。
  - 見るファイル: `internal/issue/merge.go`
- `mg-reread-race` オーナーが先にマージしていて `gh pr merge` が失敗し、そのあとの読み直しが1回落ちても問いにせず、読み直して `MERGED` と同じ head を確かめ、オーナーのマージの道へ渡す。見る道: 検証の担当だけ。
  - 見るファイル: `internal/issue/merge.go`
- `mg-poll-limit` gate が判定を決めたあと、1 分たって PR の head を読み直す gh が上限で落ちたら（上限の語が stderr の 2 行目に出ても）、上限の待ちにし、前の判定のまま先へ進まない（マージしない・問いを出さない）。見る道: 検証の担当だけ。
  - 見るファイル: `internal/issue/merge.go`、`internal/gate/ruleset.go`
- `mg-gate-limit` gate の PR の読みが gh の上限で落ちたら（上限の語が stderr の 2 行目に出ても）、gate の誤りの型で上限と見分け、問いにも merge の記録の決めたことにもせず、dispatcher は回し直さない時刻をログに出す。見る道: 検証の担当だけ。
  - 見るファイル: `internal/gate/ruleset.go`、`internal/gate/gate.go`、`internal/issue/merge.go`
- `mg-norepo-estimate` dispatcher の巡が見込みを超えた課題に積む通知 `estimate` の詰まりの兆し（`sign`）は、repo の無い課題では kanban の `worktree`（担当が旗を付けずに打った `kanban start` が書いたセルの repo の根）の git で数えず、付かない。repo のある課題は `worktree` の git で数え、見込みより古い commit なら `no-commit` が付く。見る道: 検証の担当だけ。
  - 見るファイル: `internal/dispatcher/estimate.go`
  - 照らす条件 1: `internal/ledger/ledger.go` の `Worktree`。課題に repo が無ければ、kanban の `worktree` を返さない
  - 照らす条件 2: `internal/ledger/ledger.go` の `Worktree`。課題に repo があれば、kanban の `worktree` を返す
- `mg-norepo-outcome` dispatcher の巡が片付いた Codex の課題に書く結果の記録（`library/outcome.json`）のセッションは、repo の無い課題では kanban の `worktree`（セルの repo の根）を cwd に持つ rollout を数えない。repo のある課題は `worktree` を cwd に持つ rollout のセッションを数える。見る道: 検証の担当だけ。
  - 見るファイル: `internal/dispatcher/outcome.go`
  - 照らす条件 1: `internal/ledger/ledger.go` の `Worktree`。課題に repo が無ければ、kanban の `worktree` を返さない
  - 照らす条件 2: `internal/ledger/ledger.go` の `Worktree`。課題に repo があれば、kanban の `worktree` を返す

## 辿り着き方（利用者から）

- 担当が `andon issue submit <id>` で `review` に入れ、Chief of Staff が `merge: auto` を書いた課題を、dispatcher の見回りが gate からマージまで進める。
- オーナーは、マージできなかった課題の問い（`from: gate`）だけを受け取る。

## 動かし方

前提:

- `scripts/doctor.sh` が終了コード 0。

- **通しで動かす。** `andon issue record <自分の課題> -- bash .claude/skills/verify-andon/scripts/drive.sh merge <検証する commit>` を打つ。偽のセルの repo（オーナーが条件表と委譲 preset work を commit したもの）のプロジェクト `mg` で、本物の `andon dispatcher run --once --project mg` を回す。課題は担当が文書1行の PR で `andon issue submit` まで進めた `merge: auto` のもの（レベル A）。偽の `gh` の `gh pr merge` は記録してマージ済みにし、読み直しを決めた回数だけ 502 で落とす。
- **1回落ちる。** `mg-reread` の行に、巡の出力（「PR … をマージした」）、偽の `gh` への `gh pr view 7 … --json state,mergeCommit` が2行、`status`・gate の記録の `merged: true`・問い `[]` が出る。`ok   mg-reread` が見えれば動いた。
- **3回とも落ちる。** `mg-reread-exhausted` の行に、巡の出力（「… をマージしない: マージを打ったが PR を読み直せない（3 回）」）、読み直しが3行、`status: review`・`merged` が true でないこと・開いた問い1つが出る。`ok   mg-reread-exhausted` が見えれば、確かめずに片付けていない。
- **オーナーが先にマージしていた。** `mg-reread-race` の行に、巡の出力（「… は gh pr merge の前に同じ head でマージされていた」）、`gh pr view 7 … --json state,mergeCommit,headRefOid` が2行（読み直し）、問い `[]` が出る。`ok   mg-reread-race` が見えれば動いた。
- **判定のあとの読み直しが gh の上限で落ちる。** `mg-poll-limit` の行に、巡の出力（「… の PR の head が読めない（次に聞く巡で聞き直す）」と「… の gate は gh の上限（rate limit）で落ちた」）と、`status: review`・問い `[]` が出る。`ok   mg-poll-limit` が見えれば動いた。直す前の andon（stderr の 1 行目だけで上限を見る）では FAIL になる。
- **gate の読みが gh の上限で落ちる。** 最後の段の `mg-gate-limit` の行に、巡の出力（「… の gate は gh の上限（rate limit）で落ちた。<時刻> まで回し直さない」）と、`status: review`・問い `[]` が出る。`ok   mg-gate-limit` が見えれば動いた。巡のあとは gh の上限の待ちが控えに残るので、2 つの段はほかの段より後に置き、間で dispatcher の控えの待ちを消す。
- **片付く。** 最後に `ok   片付けた` が出る。
- **repo の無い課題の見積もりと結果の記録を読む。** 最後の巡のあと、`mg-norepo-estimate`・`mg-norepo-outcome` の行に、見積もりの兆しと結果の記録のセッションが出る。repo の無い課題の兆しが `null`、セッションが `[null]`、repo のある課題の兆しが `["no-commit"]`、セッションが `["s-wt-norepo-pair"]` で、2つの `ok` が見えれば動いた。

## 変えたら動かすパス

- `internal/issue/merge.go`
- `internal/dispatcher/estimate.go`
- `internal/dispatcher/outcome.go`

## 既に見ている検査

- `tests/andon-dispatcher.sh`（4d-3〜4d-4: マージの前後の読み直しが1回落ちたとき）
- `go test ./internal/issue/` の `TestGateOwnerMergedFirst`（オーナーが先にマージしたとき）
- `go test ./internal/issue/`（`MergedBefore`・`RetryMerge`）
- `go test ./internal/dispatcher/` の `TestEstimateSign` と `TestOutcomeCwdsNoRepoWorktree`（repo の無い課題の `worktree` で兆しを数えず、cwds に足さない）

## 落とし穴

- 偽の `gh` は、読み直しの種類（マージのあとの `state,mergeCommit` と、`gh pr merge` の失敗のあとの `state,mergeCommit,headRefOid`）ごとに落とす回数を持つ。2つの読み直しは欄では見分けられない（マージのあとの読みに `headRefOid` を足すと、失敗のあとの読みと同じ引数になる）ので、偽の `gh` は直前の `gh pr merge` が通ったか（`lastmerge`）で分ける。読み直しに欄を足しても回数はずれない。settle が打つ読み（`statusCheckRollup` を持つ）と結果の記録の読み（`mergedAt` を持つ）は落とさない。
- 3回とも落ちる回は、読み直しの間に2秒ずつ待つので、巡が4秒ほど長くなる。止まったと読まない。
- 切り離した場所の課題の worktree は、本物の clone の worktree でない。dispatcher がマージしたあとの finish は片付けに失敗し、「マージしたが片付けに失敗した」の問いが出る。道はこの問いを数えず、マージできなかった問い（「dispatcher がマージできなかった」）だけを数える。同じ巡の settle が、マージできなかった問いを「オーナーがマージした」と閉じることもあるので、問いの開閉でなく、出た問いの文で読む。
- 当てたコードが直す前のもの（読み直しを打ち直さない）なら、3つとも FAIL になる。検証する commit が当たっているか、`andon version` の commit で確かめる。
