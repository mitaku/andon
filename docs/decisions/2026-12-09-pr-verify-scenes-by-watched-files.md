# PR の CI では `tests/verify-andon.sh` の場面を見るファイルで絞り、import 先を通る場面の落ちは main の全部の回で見つける

- 日付: 2026-12-09
- 出典: オーナーの決定（2026-12-09）。この形を入れた PR https://github.com/mitaku/andon/pull/913 の本文の「トレードオフ」

PR の CI（tests の job が `ANDON_VERIFY_CHANGED=1` を渡す）では、`tests/verify-andon.sh` の偽のセルの場面を、検証の地図の細かい機能の見るファイルと、変えたものを直に照らして選ぶ。Go のファイルを変えたときも、package と import をたどって広げない。選び方の中身は [image.md](../image.md) の「`verify-andon.sh` の場面」にある。

認めたトレードオフ: 見るファイルに名指していない道の通り道を変えた PR では、その道を通る場面を PR で回さない。たとえば、変えた Go のファイルの import 先を通る場面や、同じ package の別のファイルを見る場面である。この場面の落ちは PR では見逃し、全部の場面を回す main の push の回で見つける。main の tests が `tests/verify-andon.sh` で赤くなったら、落ちた場面と、その前にマージされた PR の変えたものを照らす（`AGENTS.md` の表の行）。

1 回目のレビューは、この選び方では import 先を通る場面を PR で回さない、と major を返した。指摘の入力では、そのとおりに場面を回さない。それでも直さない。直すと PR の回が縮まないからである。オーナーはこれを承知で、直さない形を認めた。

採らなかった案と、採らなかった理由の数（PR https://github.com/mitaku/andon/pull/913 の作業の中で、その PR の木で数えた）:

- **`.claude/skills/verify-andon/scripts/features.sh` と同じ選び方にする。** Go のファイルを package と import で道に結ぶ選び方である。`internal/` の下のどのファイルを変えても、ほぼ全部の機能に当たる。`internal/contract/contract.go`・`internal/waiting/waiting.go`・`internal/dispatcher/idle.go`・`internal/triage/collect.go`・`schema/corrections.schema.json` を変えた commit では、どれも 14〜16 個の機能に当たった。レビューの指摘の入力の `internal/ledger/ask.go` では、見るファイルで選ぶと waiting の細かい機能 4 つを選び、`features.sh` は 15 個の機能を全部返した。Go を変える PR が全部の場面を回すことになり、PR の回が縮まない。
- **同じ package の見るファイルまで広げる中間の案。** 選ぶ細かい機能は、`internal/ledger` で 29 個、`internal/dispatcher` で 34 個、`internal/issue` で 59 個になる。細かい機能は全部で 209 個である。それだけ広げても、import 先を通る道は拾えない。`internal/ledger/ask.go` を変えたときの report-ready の場面がその例である。
- **PR で場面を絞る形をやめる。** PR の回が全部の場面を回したままになり、tests の job の時間が縮まない。
