# 検査の書き方に、印の重なりを組で当てる行と GHQ_ROOT を一時に向ける行を足し、kanban を直に読む行に designIssues を足す

- 日付: 2026-12-17
- 出典: 作業の中で拾った学び。Chief Engineer の文書の PR の緑の印を、main で検査の置き場が動いたら赤にする変更（https://github.com/mitaku/andon/pull/1029）と、トリアージと振り返りの apply が書く依頼書に決定の記録の行を足す変更（https://github.com/mitaku/andon/pull/1033）の報告。文書の PR から切った課題の起動を断る変更（https://github.com/mitaku/andon/pull/1030）の報告。`tests/README.md` の「検査の書き方」の表、`AGENTS.md` の「検査を回す」の表

決めたこと:

1. 印の決まりで、赤にする条件と黄にする条件が重なるときは、今ある印（緑・黄・無し）ごとに組で当てる検査を書く。1 つの印だけで当てる検査は、条件を見る順の誤りを拾えなかった（止めた古い base の文書の PR が、緑のときだけ黄になる誤りが 1 回目のレビューで返った）。
2. `internal/triage` と `internal/retro` の Go の検査は `TestMain` で `GHQ_ROOT` を一時のフォルダに向ける。apply（と `andon issue create`）が依頼書を書くときに `GHQ_ROOT` の下の repo の checkout を照らすので、向けないと、検査の repo と同じ名前の clone がセルにあるとき、セルの本物の checkout に fetch する。この 2 つの package に repo を照らす道を足すときと、ほかの package から apply か create を呼ぶ検査を足すときは向け忘れない。
3. `AGENTS.md` の「`andon waiting` は kanban のファイルを直に読む」の行に、`andon issue start` の `designIssues`（`internal/issue/start.go`）も `issue.yaml` を直に読むことを足す。kanban の `issue.yaml` の形式を変える PR が直す読み手に、この関数も入る。ほかにも直に読む口があるので、`ledger.ReadIssueFile` の呼び手から探すことも書き添える。

どれも検査で守らない作法の行で、守らせるものは「無し」か、今ある検査の見る範囲を書く。
