# 再レビューの範囲と detached worktree の引き継ぎも、確かめて開いた clone の置き場で git を打つ

- 日付: 2026-12-23
- 出典: `internal/dispatcher/loop.go` の `reviewSpan`・`detachedAt`、[2026-12-17-clone-git-named-by-git-dir.md](2026-12-17-clone-git-named-by-git-dir.md)、[2026-12-22-clone-check-temp-names-ssh-origin.md](2026-12-22-clone-check-temp-names-ssh-origin.md)

前の 2 つの決定の対象から漏れていた、dispatcher の 2 つの読みも、`spawn.OpenGitDir` で確かめて開いた置き場で打つ。再レビューの範囲を決める読み（`reviewSpan`。前の回の commit と PR の base の fetch を含む）と、レビュアーの detached worktree を引き継げるかの読み（`detachedAt`）である。

置き場を repo として読めないときは、外側の repo を読まず、fetch もしない。範囲は「確かめられない」とし、レビュアーの依頼書に確かめる手順を書く。worktree は引き継がない。どちらも、読めないわけを dispatcher のログに 1 行出す。

残ること: 置き場が別の repo の clone に入れ替わったことは見分けない（確かめるのは、置き場が repo の根であることだけ）。
