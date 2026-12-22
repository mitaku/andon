# レビュアーの worktree・origin に届く git・version.json の一時の名前も、前の決定にそろえる

- 日付: 2026-12-22
- 出典: `internal/dispatcher/loop.go` の `addReviewerWorktree`、`internal/issue/finish.go` の `git`、`internal/gate/carry.go` の `fetchOrigin`、`internal/pkgversion/pkgversion.go` の `writeStamp`、[2026-12-22-clone-check-temp-names-ssh-origin.md](2026-12-22-clone-check-temp-names-ssh-origin.md)、[2026-12-17-clone-git-named-by-git-dir.md](2026-12-17-clone-git-named-by-git-dir.md)

前の決定が残した所について、次の 3 つを決める。

1. dispatcher がレビュアーの worktree を作る git（PR の head の fetch と `worktree add`）は、`spawn.OpenGitDir` で確かめて開いた置き場で打つ。
2. `internal/issue` の `git` は、どの呼び出しにも `spawn.GitHubHTTPS` の書き換えを渡す。origin に届かない呼び出しでは何も変わらず、後から足す fetch や push で渡し忘れない。gate の取り込みの前の fetch（`fetchOrigin`）にも渡す。
3. `version.json` は、決まった一時の名前 `version.json.new` のまま、前もって置かれたものを消してから `O_EXCL` で作って書く。digest が数えない名前は変わらない。

捨てた案:

- 3 で、`contract.WriteFile` の毎回違う名前で書き、digest がその形の名前を数えないようにする。digest が見逃す名前が 1 つから形の全部に広がり、手で足したファイルを食い違いと読めない所が増える。
- 2 で、origin に届く呼び出しだけに渡す。呼び出しを足すたびに渡し忘れうる。
