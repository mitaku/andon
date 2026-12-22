# 依頼書に足す行は行頭の印と字下げを落として同じ行か比べ、決定の記録の置き場を照らす git は全部の呼び出しで github.com の SSH の URL を HTTPS で読む

- 日付: 2026-12-17
- 出典: 決定の記録の行を依頼書に足す道（`internal/ledger/decisions.go`）の直し。足す道が箇条書きで写した行の横にもう1行足すことと、SSH の origin の clone で置き場の照らしが取り直しで落ちることが、前の担当の報告で見つかった。
- 覆された: [2026-12-22-clone-check-temp-names-ssh-origin.md](2026-12-22-clone-check-temp-names-ssh-origin.md)（一部。`ssh://git@github.com/` の形の origin を書き換えない所だけ）

`internal/ledger/decisions.go` の `SameBriefLine` は、依頼書の行と足す行を、行頭の字下げ（半角と全角の空白・NBSP・タブ）、引用の印（`>`・`＞`）、箇条の印（`-`・`*`・`+` と空白。後ろのチェックボックス `[ ]`・`[x]` も）、中黒の `・`、番号の印（`1.`・`1)` と空白）を重なりごと落とし、行末の空白（全角の空白・NBSP も）を落とした形で比べる。`WithBriefLine` は同じ行が在れば足さず、`internal/triage/apply.go` の `dropBriefLine` は束ねる依頼から同じ行を除く（束の依頼書の末尾に1つだけ置くため、2つの道は同じ比べ方を使う）。印のあとに空白の無い `-` は箇条の印と読まない。行の前後に別の文が付いた行は別の行と読む。4 つの空白で字下げしたコードのかたまりに写した行も、字下げで写した行と見分けられないので同じ行と読む。

同じファイルの `gitOut` は、どの git の呼び出しにも `-c url.https://github.com/.insteadOf=git@github.com:` を渡す（`internal/triage/collect.go` の `gitInCtx` と同じ）。セルに SSH 鍵は無いので、origin に届く呼び出しの一部（`ls-remote` だけ）を書き換えると、SSH の origin では残り（`fetch`）が落ち、置き場を「読めない」と返していた。手元の木を読む呼び出し（`ls-tree`・`show`・`diff`）にも渡すが、origin に届かなければ書き換えは効かない（部分 clone で足りない中身を origin から取るときは効き、HTTPS で取る）。`ssh://git@github.com/` の形や ssh の別名のホストの origin は書き換えない（`gitInCtx` と同じ）。

捨てた案: `fetchDefaultBranch` の `fetch` だけに書き換えを足す。この先 origin に届く呼び出しを足すたびに同じ漏れが起きる。

捨てた案: 依頼書の行を、足す行を含むかどうか（部分一致）で比べる。足す行を引いて説明する文（「次の行は写さない: …」など）があると足さなくなる。
