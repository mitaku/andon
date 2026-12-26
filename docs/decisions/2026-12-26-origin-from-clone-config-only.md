# origin に届く git は、clone の設定の origin だけに届かせる

- 日付: 2026-12-26
- 出典: `internal/spawn/origin.go` の `OriginCommand`、`internal/spawn/remote.go` の `OriginURL`、[2026-12-25-worktree-git-stops-at-ceiling-and-local-remote.md](2026-12-25-worktree-git-stops-at-ceiling-and-local-remote.md)

git は同じ名前の remote の URL を設定の全部から集める。利用者の git の設定に `remote.origin.url` があると、`fetch origin` と `ls-remote origin` は利用者の URL に届き、`push origin` は利用者の repo と clone の origin の両方に push する。前の決定は remote の照らし（`CheckRemote`）だけを clone の設定に絞ったので、次のとおり広げる。

1. Go のコードが打つ `fetch`・`ls-remote`・`push` の `origin` は、`spawn.OriginCommand` で打つ。clone の origin の設定を写した仮の名前の remote に読み替える。`push` だけは、利用者の設定に origin の `url` も `pushurl` も無ければ `origin` のまま打つ（pre-push の hook に渡る remote の名前を変えない）。読み替えた名前が upstream に残るので、`push -u` は断る。
2. origin の URL を読むダイジェストは、`spawn.OriginURL` で clone の設定から読む。
3. clone に origin の URL が無いときと、git の設定を読めないときは、利用者の URL に届かせずに断る。
4. 載せ替え（`andon issue restack`）の push は、読んである commit を名指して送り、upstream は push のあとで付ける。
5. ダイジェストが作る一時の写しは、remote の名前を origin にしない。`git clone` も、利用者の設定の `remote.origin.url` へ取りに行くため。

捨てた案:

- 空の `remote.origin.url` を先に渡して、集めた URL を消す。効くのは git 2.46 からで、セルの git（2.43）では効かない。
- 利用者の git の設定を読ませない（`GIT_CONFIG_GLOBAL` を空に向ける）。GitHub の資格情報の渡し方（`gh auth setup-git`）も利用者の設定にあるので、origin に届かなくなる。
- URL を引数に直に渡す。URL の中の資格情報がほかの process から見え、追跡の ref が進まない。

残ること: 担当が手で打つ `git push origin` と、シェルの `image/apply-main.sh` の `git fetch origin` と、partial clone で git が足りない中身を後から取り寄せる先は、利用者の設定の origin の影響を受ける。利用者の設定に origin があるときの push では、pre-push の hook に渡る remote の名前が仮の名前になる。push が設定を読んでから届けるまでの間に利用者の設定へ origin が足されると、その push は利用者の URL にも届く。
