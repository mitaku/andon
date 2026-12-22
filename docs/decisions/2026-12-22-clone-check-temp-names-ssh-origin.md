# clone の置き場の確かめ・一時の名前・SSH の origin の扱いを、残っていた所にも広げる

- 日付: 2026-12-22
- 出典: `internal/spawn/origin.go` の `GitHubHTTPS`、`internal/spawn/gitdir.go` の `CheckClone`、`internal/spawn/spawn.go` の `newWorktree`、`internal/contract/schema.go` の `WriteFile`・`Stage`、`package/host/files-plus/main.js` の `openSh`・`openPs`、[2026-12-17-clone-git-named-by-git-dir.md](2026-12-17-clone-git-named-by-git-dir.md)、[2026-12-17-four-preexisting-fixes-tmp-brief-unread-signal.md](2026-12-17-four-preexisting-fixes-tmp-brief-unread-signal.md)
- 覆す: [2026-12-17-brief-line-key-and-ledger-git-https.md](2026-12-17-brief-line-key-and-ledger-git-https.md) のうち、`ssh://git@github.com/` の形の origin を HTTPS に書き換えないとした所（一部）

前の決定の対象から漏れていた所について、次の 5 つを決める。

1. github.com の SSH の URL を HTTPS に書き換える git の引数は `spawn.GitHubHTTPS` だけが組む。`git@github.com:` に加えて `ssh://git@github.com/` の形も書き換える。ほかの形（ポートつき・ユーザー名なし・ssh の別名のホスト）は、`ghq get` が作らないので書き換えない。
2. 課題と Chief Engineer の起動の前の確かめ（`spawn.CheckClone`）は、置き場が repo の根であることに加えて、HEAD の commit が読めることを見る。`git init` の直後で止まった作りかけの clone は、repo としては開ける。
3. worktree を切る git（`NewWorktree`・`NewWorktreeOn`）と戻す git（`Worktree.Remove`）、トリアージの読み（`internal/triage/collect.go`）、タグの読み（`internal/dispatcher/version.go`）も、`spawn.OpenGitDir` で確かめて開いた置き場で打つ。
4. 控えを書く口は `contract.WriteFile` を使い、いくつかを書き終えてからまとめて置き換える口は `contract.Stage` を使う。決まった一時の名前（`<path>.tmp`）は使わない。トークンの置き場（`internal/signal/cmd.go`）は、mode 600 で作る要があり、`O_EXCL` で symlink を辿らないので、そのままにする。パッケージのバージョンの控え（`internal/pkgversion/pkgversion.go` の `.new`）は、digest がその名前を数えない決まりと組なので、ここでは変えない。
5. files-plus の自前の読みは、symlink の確かめと読みを 1 つの呼び出しにまとめ、開いたファイルから読む。sh では、入ったフォルダと開いたファイルの device と inode を、直前に名前で見たものと比べる。同じ瞬間に上書き保存されたファイルも違うものになるので、理由は symlink と言わず「開く間に変わった」と出す。PowerShell では、開く前と、開いたまま持っている間の 2 回確かめる。

残ること: PowerShell では、開く瞬間だけ symlink に差し替えて戻す順が残る。手元のページをブラウザで開くときは、ブラウザがパスで開き直すので、確かめのあとの差し替えが残る。

捨てた案:

- 5 で、PowerShell から Windows の API を呼び、開いたファイルの本当のパスを読む。読むたびに C# の組み立てが要り、画像を 1 枚開くのが秒の単位で遅くなる見込みで、差し替えの幅はそこまでせずに十分狭い。
- 5 で、手元のページも cache に写して開く。ページの隣の画像や CSS が付いてこない。
- 4 で、検査のために決まった一時の名前を残す。書けない回を作る検査は、書く口を差し替えて作れる。
