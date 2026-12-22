# fail を期待した記録が go test のビルドかセットアップの失敗で落ちたら、期待どおりと数えない

- 日付: 2026-12-23
- 出典: [docs/contract.md](../contract.md) §24。ADR-0035 決めたこと 2・8（言及）

`andon issue record --expect fail` の記録が終了コード 1〜125 で終わっても、出力に go test のビルドかセットアップの失敗の行（行の頭の `FAIL	<package> [build failed]` か `[setup failed]`）があれば、狙った検査で落ちていないので期待どおりと数えない。`andon issue record` は記録を書いたうえで終了コード 1 と理由1行を返し、`andon issue submit` と gate は受け入れ条件の証拠に数えない（`internal/contract/runs.go` の `CheckRuns`）。狙った検査が落ちた記録は今までどおり期待どおりと数える。

見分けは `internal/contract/runs.go` の `BuildFailed` の1つだけで、変種の行の数え（`internal/issue/issue.go` の `variantRuns`）も同じものを使う。2つの見分けが食い違わないようにするため。

受け入れること: 1 回に複数のパッケージを走らせ、1 つがビルドで、別の 1 つが狙った検査で落ちた記録も期待どおりと数えない（どのパッケージが狙いかは出力から分からない。狙いのパッケージだけを走らせて撮り直す）。Go 以外の道具のビルドの失敗は見分けない。
