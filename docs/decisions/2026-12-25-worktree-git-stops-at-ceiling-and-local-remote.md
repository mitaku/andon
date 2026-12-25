# 担当の worktree で打つ git も外側の repo へ辿らせず、remote の照らしは clone の設定の URL だけを読む

- 日付: 2026-12-25
- 出典: `internal/spawn/worktreegit.go` の `WorktreeCommand`、`internal/spawn/remote.go` の `CheckRemote`、`internal/dispatcher/loop.go` の `reviewSpan`、[2026-12-17-clone-git-named-by-git-dir.md](2026-12-17-clone-git-named-by-git-dir.md)
- 覆す: [2026-12-24-clone-git-rest-and-remote-check.md](2026-12-24-clone-git-rest-and-remote-check.md)（一部。「残ること」の、担当の worktree で打つ git は `git -C` のままであることだけ）

前の決定が残した所と、独立レビューが見つけた所について、次の 3 つを決める。

1. 担当の worktree で打つ git は、`spawn.WorktreeCommand` で打つ。worktree の本当のパスの親を `GIT_CEILING_DIRECTORIES` に足すので、worktree の `.git` が消えてフォルダだけが残っても、git は worktree を囲む repo（セルの repo）を辿らず、repo でないと言って落ちる。打つ所のフォルダは開いて持ち、確かめたあとに名前が差し替わっても、開いたフォルダで打つ（Linux）。使うのは、課題の HEAD と push の確かめ・片付けの状態の読み・載せ替え・マージの影響の commit していない変更・証拠の記録の commit していない変更（`internal/issue`）、起動の記録の commit（`internal/launch/launch.go`）、手元の差分（`internal/gate/stacked.go` の `LocalDiff`）、レビューの引き継ぎの比べ（`internal/ledger/review.go`）、詰まりの兆し（`internal/dispatcher/estimate.go`）、PR の Artifacts の受け取り（`internal/prartifact/attach.go`）。
2. `CheckRemote` は、clone の設定（`git config --local`）に在る remote の URL だけを読み、`git ls-remote --get-url` で書き換え（insteadOf）を通して比べる。照らす相手の URL も同じ形で読む。利用者の git の設定に、同じ名前の remote や URL を名前にした remote があっても、結果は変わらない。空の URL は断る。
3. 再レビューの範囲は、浅い clone で「祖先でない」と出たら、rebase をまたいだと言わず「確かめられない」にする。浅い clone は途中の親を持たず、祖先の commit でも同じ答えになるため。祖先と出たときは、浅い clone でも信じる。

捨てた案:

- worktree の git も、開いたフォルダの fd を `GIT_DIR` で名指す（`OpenGitDir` の形）。status と diff は clean filter を子に走らせ、継いだ fd を閉じる filter の中の git が `GIT_DIR` を開けずに落ちる。
- 確かめた git の置き場のパスを `GIT_DIR` で名指す。`GIT_DIR` は filter と hook の中の git にも継がれ、ほかの repo を読む filter や hook の動きを変える。
- 浅い clone なら、足りない親を取ってから確かめる（`git fetch --unshallow`）。範囲を決めるだけのために履歴の全部を取り、利用者が浅くした clone を書き換える。

残ること: 開いたあとに、`.git` の消えた worktree がほかの repo の中へ移されると、止める所がずれてその repo を読む。`GIT_CEILING_DIRECTORIES` は git の子（hook・filter）にも継がれるので、worktree の隣の、repo でないフォルダから上の repo を当てにする hook は、repo を見つけられない。worktree の親のパスにコロンがあると、`GIT_CEILING_DIRECTORIES` の区切りと紛れるので、打たずに断る。
