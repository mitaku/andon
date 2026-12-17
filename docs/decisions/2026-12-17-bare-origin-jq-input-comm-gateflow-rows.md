# 偽のセルの origin・jq の input・comm の照合順・gateflow の検査の kanban start と hook の作法を、表に 1 行ずつ足す

- 日付: 2026-12-17
- 出典: 作業の振り返りで拾った学び 5 件。`tests/README.md` の「検査の書き方」の表

これまでの作業で回り道が起きた検査の作法を、`tests/README.md` の「検査の書き方」の表（「決まり｜守らせるもの」）に 1 件 1 行で足す。どれも守る検査は無く、守らせるものは「無し」と書く。

決めたこと:

1. 偽のセルの origin（bare の repo）から既定の branch を読む道を通すときは、origin に commit を 1 つ入れておく。commit の無い bare の repo では `git ls-remote --symref` が HEAD の行を出さない。
2. `jq -n 'input'` は入力が空だと終了コード 5 で落ちるので、落ちたあとの空の出力を 0 件と読まない。0 件がありうるなら `[inputs]` で受ける。
3. jq の `sort` の出力を `comm` で比べるときは `LC_ALL=C` で回す。`comm` は locale の照合順を求め、jq の `sort` は字の符号の順で並べる。
4. `internal/issue/gateflow_test.go` で `kanban start` を打つときは、dir を課題の worktree にする。`kanban start` は打った所の git から課題の `branch` と `worktree` を書く。
5. gate の判定と問いの間の競り合いは、`internal/issue/gateflow_test.go` の偽の `gh` の `hook` で作る。`hook` は gate が判定の記録を書いたあとの `gh pr comment` で走り、問いはそのあとに置かれる。

捨てた案:

- 決まりごとに検査を足す。どれも書き方の作法で、守っているかを機械で見分ける形が無い。
