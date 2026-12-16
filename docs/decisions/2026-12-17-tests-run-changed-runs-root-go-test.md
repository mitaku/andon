# 手元の tests/run --changed は、tests/*.sh の前に root の go test . を、変えたものによらず毎回回す

- 日付: 2026-12-17
- 出典: 振り返りの直し。`tests/` の下の文書や判定の道具だけを変えた PR で、手元の `tests/run --changed` が通り、root の `workflow_test.go` の `TestWorkflowTrayOnlyInTrayJob` の落ちが、反論の段かレビューか CI の go の job で初めて見つかったことが 2 回あった（https://github.com/mitaku/andon/pull/1072 ・ https://github.com/mitaku/andon/pull/1024 ）。

`tests/run --changed` は、`tests/lib/scope.sh` が選んだ `tests/*.sh` を走らせる前に、root の package の Go のテスト（`go test .`）を打つ。root のテストは `tests/`・`.github/workflows/`・`tray/`・`image/`・`model/`・`mise.toml` などの Go でないファイルを読むので、Go を変えない差分でも落ちる。`go test .` が落ちても `tests/*.sh` は続けて走らせて表を出し、終わりに 1 で終わる。`go test ./...` は今までどおり別に打つ。

捨てた案: 変えたパスで root の `go test .` を回すかを `tests/lib/scope.sh` で選ぶ。root のテストが読む置き場は多く、選ぶ表を足すと表の漏れで手元をまた素通りする。Go の test の cache が読んだファイルの変化を見るので、毎回回しても変わらない回は数秒で済む。

捨てた案: root の `go test .` を回す `tests/*.sh` を足す。`tests/run`（引数なし）と CI の tests の job も全部の `tests/*.sh` を回すので、CI の go の job と同じテストを二度回す。
