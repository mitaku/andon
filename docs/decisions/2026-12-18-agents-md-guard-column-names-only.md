# AGENTS.md の「守らせるもの」の列を、名前と短い理由だけにした

- 日付: 2026-12-18
- 出典: ADR-0088（[adr/0088-less-self-work.md](../adr/0088-less-self-work.md)）決めたこと 10 の実装

`AGENTS.md` の表の「守らせるもの」の列は、検査・command・hook・設定の名前と短い理由だけを書く。一部しか守らない行は頭に「一部だけ。」を付け、守るものが無い行は「無し。」と理由を書く。見る範囲と見ない範囲の説明は、検査を読めば分かるので書かない。

1. 列から外した説明のうち、読んだ担当の手を変える事実は、同じ行の左の「決まり」の列へ移した。移したのは次の行である: main の ruleset と gate が古い base を理由にしないこと（`tests/run` の行の隣の、検査を回す行）・`tests/run` が断る形・`ANDON_HOME` の向け忘れで `tests/isolation` が落ちないこと・フックが見ない形と Codex に効かないこと（`tests/run` の裏の回・`tests/package.sh`・`tests/adr-index.sh` の3行）・偽の `gh` が 99 を返さない2つの形・`internal/waiting` の読み手が kanban の CLI で書いた値を通さない欄・`ANDON_BIN` を通さない andon の名前・compose の volume の行で検査が拾う形と拾わない形・`tests/sshd-env.sh` が見ない `environment`・`TestPlanBriefReviewLine` が見ない言い切り・表の行を消すだけの差分を `checkRuleRecord` が見ないこと・`tests/adr-index.sh` が落ちない書き方。
2. 「守らせるものに、見る範囲と見ない範囲を分けて書く」と「`tests/isolation` を挙げる前に CI の runner の道具を確かめる」の2行は消し、代わりにこの書き方の1行を置いた。
3. 列の長さを見る検査は足さない。増えたことは、振り返りが毎回読む3つの文の字数で気づく（ADR-0084 決めたこと 5〜7）。
4. 場面の文書（`tests/README.md` など）の表の行は変えない。

捨てた案:

- 列ごと消す。振り返りが「無し」の行を、検査へ移す手がかりにしている。
- 場面の文書の表も同じ PR で直す。毎回読む文は減らず、変更だけが大きくなる。
- 列を1文までに限る検査を足す。文の数え方を決める決まりが要り、減らす向きと逆になる。
