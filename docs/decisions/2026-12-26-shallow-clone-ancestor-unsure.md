# 浅い clone の「祖先でない」は、手元の差分と積んだ課題の差分でも「確かめられない」と読む

- 日付: 2026-12-26
- 出典: `internal/spawn/ancestor.go` の `IsAncestor`、`internal/gate/stacked.go` の `LocalDiff`・`StackedDiff`、[2026-12-25-worktree-git-stops-at-ceiling-and-local-remote.md](2026-12-25-worktree-git-stops-at-ceiling-and-local-remote.md) の 3

再レビューの範囲で決めた読み方（浅い clone は途中の親を持たず、祖先の commit も「祖先でない」と答えるので、言い切らない。祖先と出たときは信じる）を `spawn.IsAncestor` にまとめ、手元の差分（`LocalDiff`）と積んだ課題の差分（`StackedDiff`）にも使う。どちらも差分は返さないが、わけを「分かれ目が食い違う」でなく「浅い clone で確かめられない」と言う。

取り込みの形（`internal/gate/carry.go` の `CarryChain`）は、2 つの親のどちらかでも main に在るかを言い切れなければ、形に合わないと読む。main との分かれ目までが手元に在れば、浅い clone でも言い切れる。

途中の親が壊れて読めないときも「確かめられない」と読み、`git replace` で差し替えた親でなく、commit に書いてある親をたどる。積んでいない課題の分かれ目（`git merge-base`）が浅い clone で引けないときも、浅いことを理由に言う。

ほかの `git merge-base --is-ancestor` は変えない。答えを誤っても、branch を残す（片付け）・レビューを頼み直す（引き継ぎ）・PR を求める（PR を出さない課題の見分け）・影響を多めに知らせる（マージの影響）側に倒れ、作業を失わないため。載せ替え（`internal/issue/restack.go`）が確かめる commit は、rebase の直後で途中の親が全部手元に在るので、浅い clone でも答えが合う。

捨てた案: 浅い clone なら、確かめずに差分を数える。分かれ目が本当に食い違うとき、ほかの変更を混ぜて数える。
