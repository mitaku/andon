# clone の置き場で打つ git は、確かめた置き場を開いたまま持って打つ

- 日付: 2026-12-17
- 出典: `internal/spawn/gitdir.go` の `GitDir`・`internal/spawn/gitdir_linux.go` の `OpenGitDir`

案件の repo の clone（GHQ_ROOT の下の置き場）で git を打つ次の 5 か所について、3 つを決める。5 か所は、`internal/issue/start.go` と `internal/chiefengineer/chiefengineer.go` の clone の確かめ、`internal/gate/gate.go` の `runChecks` の fetch と一時の worktree、`internal/gate/stacked.go` の `StackedDiff`、`internal/digest/decided.go` の `remote get-url` である。

1. 置き場を `spawn.OpenGitDir` で確かめ、その後の git は返った `GitDir` の `Command` で打つ。`git -C <置き場>` だけでは、置き場が repo でないとき（作りかけの clone・repo でないフォルダを指す symlink・確かめたあとの差し替え）に git が上のフォルダを辿り、外側の repo（GHQ_ROOT を囲む repo）を読むか書く。
2. Linux では、確かめた置き場と git の置き場を開いたまま持ち、git には fd を渡す（`GIT_DIR=/proc/self/fd/3` と `-C /proc/self/fd/4`）。確かめたあとに置き場や `.git` を外側の repo への symlink に差し替えても、git は開いたフォルダで動く。置き場は親のフォルダから `O_NOFOLLOW` で開くので、置き場が symlink なら断る。Linux 以外では、確かめたパスを `GIT_DIR` で名指し、確かめたあとの差し替えは防がない（Andon のセルは Linux）。
3. 確かめるのは、`GIT_DIR` を渡さずに git が置き場から見つける git の置き場が、置き場そのもの（bare）か置き場の `.git` と同じフォルダであること（`.git` が `gitdir:` のファイルならそのファイルが指す先）。`GIT_DIR` を渡すと git は所有者の確かめ（safe.directory）を飛ばすので、見つける側の git でその確かめを残す。

捨てた案:

- `GIT_CEILING_DIRECTORIES` で辿るのを止める。symlink の置き場では、git は辿った先の本当のパスで比べるので止まらない。確かめたあとの差し替えにも効かない。
- 置き場が repo の根かを先に確かめるだけにする。確かめたあとに置き場が差し替わると、後の git が外側の repo を辿る。
- 確かめたパスを `GIT_DIR` で名指すだけにする。確かめたあとに `.git` を外側の repo の `.git` への symlink に差し替えると、同じパスが外側の repo を指す。
