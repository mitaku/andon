# 手元の tests/run --changed は、root の go test . を、変えたものによらず毎回 tests/*.sh と並べて回す

- 日付: 2026-12-17
- 出典: 振り返りの直し。`tests/` の下の文書や判定の道具だけを変えた PR で、手元の `tests/run --changed` が通り、root の `workflow_test.go` の `TestWorkflowTrayOnlyInTrayJob` の落ちが、反論の段かレビューか CI の go の job で初めて見つかったことが 2 回あった（https://github.com/mitaku/andon/pull/1072 ・ https://github.com/mitaku/andon/pull/1024 ）。

`tests/run --changed` は、`tests/lib/scope.sh` が選んだ `tests/*.sh` に、root の package の Go のテスト（`go test .`）を打つ一時の台本を1本足して、`tests/lib/run-tests.sh` に並べて走らせる。root のテストは `tests/`・`.github/workflows/`・`tray/`・`image/`・`model/`・`mise.toml` などの Go でないファイルを読むので、Go を変えない差分でも落ちる。一時の台本はほかの検査と同じ道を通るので、鍵を持ったまま、標準入力を閉じ、鍵の fd を渡さずに走り、表に1行出て、落ちれば終了コードが 1 になる。台本は、環境と go の設定ファイル（`go env -w`）の `GOFLAGS` を空白1つで上書きしてから打つ。`-run=^$`・`-skip`・`-count=0`・`-list` が残ると、テストを1本も走らせずに ok と出るためである（空の `GOFLAGS` は設定ファイルの値に負ける）。go が `PATH` に無ければ `mise exec -- go test .` で打ち、mise も無ければ理由を出して落ちる。`go test ./...` は今までどおり別に打つ。

捨てた案: 変えたパスで root の `go test .` を回すかを `tests/lib/scope.sh` で選ぶ。root のテストが読む置き場は多く、選ぶ表を足すと表の漏れで手元をまた素通りする。Go の test の cache が読んだファイルの変化を見るので、毎回回しても変わらない回は数秒で済む。

捨てた案: `tests/run` の中で `run-tests.sh` の前に `go test .` を直に打つ。落ちた回に `exec` を使えず、鍵の控えの pid と鍵を持つプロセスが分かれ、表にも落ちが出ない。

捨てた案: root の `go test .` を回す `tests/*.sh` を repo に足す。`tests/run`（引数なし）と CI の tests の job も全部の `tests/*.sh` を回すので、CI の go の job と同じテストを二度回す。
