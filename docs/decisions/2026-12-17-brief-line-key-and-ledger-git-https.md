# 依頼書に足す行は行頭の印と字下げを落として同じ行か比べ、決定の記録の置き場を照らす git は全部の呼び出しで github.com の SSH の URL を HTTPS で読む

- 日付: 2026-12-17
- 出典: 決定の記録の行を依頼書に足す道（`internal/ledger/decisions.go`）の直し。足す道が箇条書きで写した行の横にもう1行足すことと、SSH の origin の clone で置き場の照らしが取り直しで落ちることが、前の担当の報告で見つかった。

`internal/ledger/decisions.go` の `WithBriefLine` は、依頼書の各行と足す行を、行頭の字下げ（空白とタブ）、引用の印（`>`）、箇条の印（`-`・`*`・`+` と空白）、番号の印（`1.`・`1)` と空白）を重なりごと落とし、行末の空白を落とした形で比べる。同じ形の行が在れば足さない。印のあとに空白の無い `-` は箇条の印と読まない。行の前後に別の文が付いた行は別の行と読む。

同じファイルの `gitOut` は、どの git の呼び出しにも `-c url.https://github.com/.insteadOf=git@github.com:` を渡す（`internal/triage/collect.go` の `gitInCtx` と同じ）。セルに SSH 鍵は無いので、origin に届く呼び出しの一部（`ls-remote` だけ）を書き換えると、SSH の origin では残り（`fetch`）が落ち、置き場を「読めない」と返していた。origin に届かない呼び出し（`ls-tree`・`show`・`diff`）では書き換えは効かない。

捨てた案: `fetchDefaultBranch` の `fetch` だけに書き換えを足す。この先 origin に届く呼び出しを足すたびに同じ漏れが起きる。

捨てた案: 依頼書の行を、足す行を含むかどうか（部分一致）で比べる。足す行を引いて説明する文（「次の行は写さない: …」など）があると足さなくなる。
