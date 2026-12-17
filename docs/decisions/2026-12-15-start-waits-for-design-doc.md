# andon issue start は、Chief Engineer の文書の PR が main に入るまで、その文書から切った課題を起動しない

- 日付: 2026-12-15
- 出典: Chief Engineer の文書の PR が main に入るまで、その文書から切った課題の起動を断る変更（https://github.com/mitaku/andon/pull/1030）。`docs/contract.md` の §8 の「Chief Engineer の文書を待つ」の行、`package/skills/chief-of-staff/playbooks/cut.md`

Chief Engineer の文書の PR が main に入る前に、その文書から切った課題が起動されると、担当は ADR を PR の branch から読み、完了条件にある決定の索引の行を直せずに残す。これが 3 本の文書から切った課題で 7 件あった。起動の口で断り、どの道から起動しても待つようにする。

決めたこと:

1. `andon issue start` は、Chief Engineer の課題の文書から切った課題を、その文書の PR が main に入るまで起動しない。積んで起動する道も同じ所で止まる。断る文に、どの Chief Engineer の課題のどの文書から切ったと読んだかの理由を書く。
2. 切った課題と読むのは、Chief Engineer の課題を parent（親をたどった先も）か after に持つ課題と、依頼書か links が文書の PR か文書の branch を指す課題である。PR の指し方は、URL（https の無いもの・大文字を含む）、`<owner>/<repo>#<番号>`、同じ repo なら `#<番号>`・`PR <番号>`・`pull/<番号>` を読む。色や文字の実体の `#<番号>` と、前の部分が同じ別の branch は指したと読まない。
3. Chief Engineer の課題が `done` でなければ、文書の PR は main に入っていないと読む。`done` は main に入った印にならない（PR をマージせずに片付けられる）。`done` の課題は、結果の記録（`library/outcome.json`）の `result` が `merged` なら入ったと読み、そうでなければ GitHub で PR の今の状態を読む。文書の PR が無い（文書を書かずに返した）`done` の課題は待たない。
4. 決められないときは起動を断る。読めない `issue.yaml` があるとき、Chief Engineer の課題の `report.json` が在るのに読めないとき（無いときは文書の PR がまだ無いと読む）、PR の状態を GitHub で読めないときである。空と取り違えて起動しない。
5. Chief Engineer の課題そのものと、parent のあるレビュアーの課題は、この決まりで見ない。
6. Chief Engineer の課題は、kanban の CLI の一覧でなく、kanban の `issue.yaml` を直に読んで探す（`internal/issue/start.go` の `designIssues`）。一覧は全部の課題を出して重いため。

捨てた案:

- Chief of Staff の手引きの文だけで、文書の PR がマージされるまで切った課題を起動しないよう待たせる。手引きを読まずに起動する道（積んで起動する道など）が残る。手引きには、起動の口が断ることを書き添える。
- Chief Engineer の課題の `done` を、文書が main に入った印と読む。マージせずに片付けた課題から切った課題を、PR の branch の ADR のまま起動する。
