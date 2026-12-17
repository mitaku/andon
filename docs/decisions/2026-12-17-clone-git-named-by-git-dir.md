# clone の置き場で打つ git は、確かめた置き場を GIT_DIR で名指す

- 日付: 2026-12-17
- 出典: `internal/spawn/spawn.go` の `RepoGitDir`

案件の repo の clone（GHQ_ROOT の下の置き場）で git を打つ次の 5 か所について、2 つを決める。5 か所は、`internal/issue/start.go` と `internal/chiefengineer/chiefengineer.go` の clone の確かめ、`internal/gate/gate.go` の `runChecks` の fetch と一時の worktree、`internal/gate/stacked.go` の `StackedDiff`、`internal/digest/decided.go` の `remote get-url` である。

1. 置き場の git の置き場を `spawn.RepoGitDir` で確かめ、返った `GIT_DIR` をその後の git の呼び出しに全部渡す。`git -C <置き場>` だけでは、置き場が repo でないとき（作りかけの clone・repo でないフォルダを指す symlink・確かめたあとの差し替え）に git が上のフォルダを辿り、外側の repo（GHQ_ROOT を囲む repo）を読むか書く。置き場は絶対パスに直して名指す。git は `-C` で移ってから `GIT_DIR` を読むので、相対パスのままだと置き場を指さない。
2. `RepoGitDir` は、名指した置き場を git が repo として読めることに加えて、`GIT_DIR` を渡さずに git が置き場から見つける git の置き場が、名指したものと同じであることを確かめる。`GIT_DIR` を渡すと git は持ち主の確かめ（safe.directory）を飛ばすので、この突き合わせでその確かめを残す。

捨てた案:

- `GIT_CEILING_DIRECTORIES` で辿るのを止める。symlink の置き場では、git は辿った先の本当のパスで比べるので止まらない。確かめたあとの差し替えにも効かない。
- 置き場が repo の根かを先に確かめるだけにする。確かめたあとに置き場が差し替わると、後の git が外側の repo を辿る。
- `GIT_DIR` を渡すだけにする。持ち主の違う clone を、git が断らずに読み、fetch と worktree の作成でその clone の設定と hook を動かす。
