# AGENTS.md の検査の書き方の 2 行を tests/README.md へ移し、重なる 2 行を消すか合わせて、毎回読む文を 74,000 字以下に戻す

- 日付: 2026-12-17
- 出典: `docs/adr/0084-read-every-time-size-as-metric.md` 決めたこと 8・9（毎回読む 3 つの文の合計が線の 75,000 字を越えた）

毎回読む 3 つの文（`package/skills/worker/SKILL.md`・`AGENTS.md`・`REVIEW.md`）の合計が 75,248 字になり、線の 75,000 字を越えた。決まりの中身は変えずに、`AGENTS.md` を次のとおり縮め、合計を 73,838 字にする。

- 検査を書くときだけ要る 2 行（dispatcher の通知の待ちが置き換わるので検査で件数を見ないこと・`--json` の欄を字面で照らさない偽の `gh` の `pr view` の読みの種類の決め方）を、`tests/README.md` の「検査の書き方」の表へ、守らせるものの列ごとそのまま移す。`AGENTS.md` の表の「`tests/` の下のシェルか Go の検査を足すか変えるときは、先に `tests/README.md` の「検査の書き方」の表を読む」の行から辿れる。
- Go の regexp を jq に写すときの行は、`tests/README.md` の表に同じ決まりの行（字の組の書き方まで持つ）が在るので、`AGENTS.md` から消す。`tests/` の外で jq を書く担当にも届くよう、上の入口の行の読む時に「Go の regexp の判定を jq に写すとき」を足す。
- 裏で回している検査の台本を書き換えない行は、`tests/run --changed` を裏で回す行の「裏の回が終わるまで同じ worktree のファイルを書き換えない」と重なるので、その行に、理由（bash は台本を少しずつ読む）と、直しの有無を比べるときの写しの置き方を足して合わせ、消す。守らせるものは、合わせた先の行が同じフック（`.claude/hooks/tests-run-edit`）を名指している。
- テストの行の守らせるものの列にあった取り込みの働く条件のコードの置き場（`internal/gate/ruleset.go` の `ReserveUpdate`・`internal/issue/reserve.go`）は、`docs/operate.md` の「main の ruleset に base の最新と印 `andon/gate` を求めさせる」の節へ移し、行はその節を名指す。

捨てた案: tray の重なりの検査の行も `tests/README.md` へ移す（`tests/` の下のファイルは報告を集めて読む場所のアプリのフォルダの名前を書けず、root の `go test .` の `TestWorkflowTrayOnlyInTrayJob` が落とす。入口の行も `tests/` の下の検査に限るので辿れない）／worker skill の観察の課題の節を要るときだけ読む文書へ移す（約 1,000 字減る。`tests/package/11-value-loop.sh` と `tests/package/54-worker-next-no-finish.sh` が節の文を固定しており、直す検査が増えるので、`AGENTS.md` だけで線の下に戻せる今回は見送る）。
