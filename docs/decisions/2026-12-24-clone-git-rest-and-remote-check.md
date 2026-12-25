# 残りの clone の git も確かめて開いた置き場で打ち、URL を名指す fetch の前に clone の remote を照らす

- 日付: 2026-12-24
- 出典: `internal/spawn/remote.go` の `CheckRemote`、`internal/issue/finish.go` の `gitAt`・`gitIn`、`internal/ledger/decisions.go` の `gitOut`、[2026-12-17-clone-git-named-by-git-dir.md](2026-12-17-clone-git-named-by-git-dir.md)、[2026-12-23-review-span-reads-pinned-clone.md](2026-12-23-review-span-reads-pinned-clone.md)
- 覆された: [2026-12-25-worktree-git-stops-at-ceiling-and-local-remote.md](2026-12-25-worktree-git-stops-at-ceiling-and-local-remote.md)（一部。「残ること」の、担当の worktree で打つ git は `git -C` のままであることだけ）

前の決定の対象から漏れていた所と、前の決定が「残ること」に書いた別の repo の clone への入れ替わりについて、次の 3 つを決める。

1. 課題の片付け（`finish`）・マージの影響（`impact`）・worktree の戻し（`resume`）・トリアージの片付け残しの読み（`leftover`）・既定の branch の読みと決定の記録の置き場の読み（`internal/ledger/decisions.go`）・gate の取り込みの形の読み（`internal/gate/carry.go`。打つ先は担当の worktree）も、`spawn.OpenGitDir` で確かめて開いた置き場で打つ。
2. 片付けは、課題に worktree か branch の記録が在り、clone の置き場が在るのに repo として読めなければ、端末・worktree・kanban に触る前に止まる。どちらの記録も無い課題は、clone で片付けるものが無いので止めない。置き場そのものが無ければ、今までどおり、課題の worktree が残っていないときだけ片付け、branch を見ていないことを出力に書く。
3. PR の URL を名指して fetch する 4 か所（`internal/dispatcher/loop.go` の `reviewSpan`・`addReviewerWorktree` と、`internal/gate` の `runChecks`・`StackedDiff`）は、fetch の前に、clone の remote のどれかがその repo を指すことを `CheckRemote` で確かめる。指さなければ取らない。再レビューの範囲は、わけをログに出して、レビュアーの依頼書に確かめる手順を書く。ほかの 3 か所は誤りを返す。

照らしは `OpenGitDir` に入れず、別の関数にする。origin に届く呼び出し（`fetch origin` など）は、入れ替わった clone では目当ての commit が見つからずに止まる。URL を名指す fetch だけが、どの clone でも通る。

残ること: GitHub で名前を変えた repo の clone は、remote が古い名前のままだと 3 で断る。誤りの文に clone の remote を出すので、`git remote set-url` で直す。ssh の設定で付けた別名のホストの remote も断る（どこを指すかを git からは読めない）。担当の worktree で打つ git（状態と差分の読み・載せ替え・push）は `git -C` のままである。

捨てた案:

- origin だけを照らす。fork を origin に、元の repo を upstream に置く clone（`gh repo fork` が作る形）を断ってしまう。
- `OpenGitDir` がいつも照らす。remote の無い clone や、repo の名前を知らない呼び手でも照らす先が要り、読むだけの呼び出しまで断る。commit どうしの祖先の関係は、浅い clone を除いて、どの repo で読んでも同じである。
- 載せ替え（`restack`）の git も開いた置き場で打つ。打つ先は担当の worktree で、rebase は途中で止まって担当が続きを打つ。fd で名指した git の置き場を rebase に渡す形は、続きの側で同じにできない。
