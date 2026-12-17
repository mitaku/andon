# andon waiting list は、Chief Engineer の文書の PR が main に入る前の課題を積める課題に出さない

- 日付: 2026-12-17
- 出典: `andon issue start` が、main に入っていない Chief Engineer の文書から切った課題の起動を断るようにした変更（https://github.com/mitaku/andon/pull/1030）のレビューで残った食い違い。`docs/contract.md` の §25 の `stackable[]`、ADR-0067 決めたこと 6

`andon waiting list` の積める課題（`stackable`）は、`andon issue start` が断る課題を出さない。`andon issue start` が断る課題を積めると出すと、Chief of Staff と dispatcher の空きの知らせが、起動できない課題を起動できると数える。

決めたこと:

1. その文書から切った課題かは、`andon issue start` と同じ関数（`internal/ledger/design.go` の `DesignCut`）で決める。parent（たどった先も）か after にその Chief Engineer の課題を持つか、依頼書か links が文書の PR か branch を指す課題である。2 か所に写すと、片方だけを直したときにまた食い違うため。
2. `andon waiting list` は GitHub を読まない今の形を保つ。Chief Engineer の課題が `done` でないか、`done` でも結果の記録（`library/outcome.json`）の `result` が `merged` でなければ、待っていると読む。`andon issue start` は記録が `merged` でなければ GitHub で PR を読むので、片付けたあとにマージされた文書の課題を `andon waiting list` だけが積めると出さないことがある。起動できる課題を隠す側に倒す。
3. 決められないときも積めると出さない。読めない `issue.yaml` がある（`andon issue start` はどの起動も断る）とき、Chief Engineer の課題の `report.json` が読めないとき、課題の依頼書が読めないか読む上限を超えるとき。積める課題が無いのと見分けられるよう、隠した理由を warn に出す。
4. `andon issue start` が積む前に打つ `waiting.StackOf` には、この決まりを入れない。`andon issue start` はその前に文書の待ちを GitHub まで読んで確かめているので、入れると、片付けたあとにマージされた文書の課題を積む起動を新しく断ってしまう。

捨てた案:

- `andon waiting list` も GitHub で PR の状態を読む。一覧はオーナーのペインと dispatcher の見回りが短い間隔で読むもので、GitHub を読まない約束（§25）を崩す。
- `waiting.StackOf` に入れて start と一覧の両方で使う。決めたこと 4 のとおり start の断る条件が変わる。
