# kanban report は空か空白だけの入力を断り、レビュアーの課題は報告が無いと review に入れない

- 日付: 2026-12-16
- 出典: レビュアーの課題の報告の本文が空のまま返り、指摘が `findings.json` にはあるのに読めなかったことが、5 つの PR のレビューで繰り返し起きた（https://github.com/mitaku/andon/pull/1037 ・ https://github.com/mitaku/andon/pull/1040 ・ https://github.com/mitaku/andon/pull/1044 ・ https://github.com/mitaku/andon/pull/1047 ・ https://github.com/mitaku/andon/pull/1050 のレビュー）。`cmd/kanban/main.go` の `cmdReport`。

`kanban report <id>` は、stdin を読み切って `strings.TrimSpace` で空になる入力（0 バイト・改行や空白やタブだけ）を、`report.md` と `log.jsonl` を書く前に終了コード 1 と理由の1行で断る。`--append` でも同じで、前の報告は変わらない。空でない入力は今までどおり書く。

レビュアーの課題（`parent` があり、`profile` が `-review` で終わる）は、`report.md` が無いか空白だけの間、`kanban review` と `kanban set <id> status=review` で review に入れない。終了コード 1 と理由の1行で断る。`--force` なら入れる。ほかの課題は今までどおり報告なしで review に入れる。

レビュアーが stdin をつながずに打つか、ヒアドキュメントの本文が抜けると、空の `report.md` と `{"report": "write"}` の記録が残り、課題は読める報告の無いまま進んでいた。報告を断るだけでは、断られたあとに `kanban review` を打つと報告の無いまま review に入るので、review への移りも守る。
