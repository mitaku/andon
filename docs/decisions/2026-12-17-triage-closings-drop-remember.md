# トリアージの判断の閉じ one-off と first は、remember の項目に使えない

- 日付: 2026-12-17
- 出典: [ADR-0087](../adr/0087-triage-flow.md) 決めたこと 2（`## Remember` の行を項目にしない）を当てたあと、skill `triage` の閉じ方の表は `remember` を外したが、`docs/contract.md` と `internal/triage/decisions.go` は `one-off` と `first` に `remember` を残していた（https://github.com/mitaku/andon/pull/1120 のレビューの見送り）。

判断の閉じごとの使える項目は、`wont-happen` が `waived`、`one-off` が `memory`、`not-applicable` が `memory`、`read` が `unreadable`、`first` が `gap`・`memory`・`next` である。`remember` はどの判断の閉じにも使えない。skill `triage` の表・`docs/contract.md` の閉じ方の行・`internal/triage/decisions.go` の表を、この組で揃える。3 つが揃うことは `tests/package.sh` の節 7 が見る。

`remember` の判定は、依頼書が前の回に集めた `key` を名指して見直すときと、前のバージョンの `collect` が書いた `items.json` に項目が残っているときだけ来る。`andon triage apply` はその判定を今までどおり受ける（`key` を照らす一覧から除かない）。`close` は根拠の閉じ（`done`・`gone`・`wiki`・`delegated`）に限る。直す先の無い学びは `close`・`closing: done` とし、理由に、その行が出どころの課題の `report.json` の `remember` にあることを確かめた事実を書く。`remember` を閉じる判定は、根拠の閉じでも、課題を閉じる判定と同じく Chief of Staff の判定（`andon triage verdict`）が無ければ当てない。前は判断の閉じで 1 件ずつ読んでいたので、名指して見直す行を担当の判断だけで閉じないためである。判断の閉じで来た `remember` の判定は、`apply` が kanban に手を入れる前に、根拠の閉じで書き直すよう案内して断る（終了コード 1）。

捨てた案: `remember` に `one-off` と `first` を残し、skill の表に「前の回の key だけ」と書き足す。判断の閉じは Chief of Staff が 1 件ずつ読む閉じで、ADR-0087 が減らそうとした読む手間を、前の回の key の見直しのためだけに残す。学びは振り返りが `report.json` から読むので、閉じる根拠は確かめられる。
