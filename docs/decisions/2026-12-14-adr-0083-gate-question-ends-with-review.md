# ADR-0083: 担当が作業中に戻した課題の gate の問いを dispatcher が閉じ、commit を変えなくてもレビュー待ちへ戻れるようにする

- 日付: 2026-12-14
- 出典: ADR-0083（[adr/0083-gate-question-ends-with-review.md](../adr/0083-gate-question-ends-with-review.md)。Chief Engineer のテーマ。元は ADR-0079（[adr/0079-measured-waste-before-raising-parallel.md](../adr/0079-measured-waste-before-raising-parallel.md)）決めたこと 8 の調べと、オーナーの 2026-12-11 と 2026-12-12 の入口の答えと、2026-12-14 の出口の答え）。2026-11-19 の決定（[2026-11-19-ready-refuses-unreceived-questions.md](2026-11-19-ready-refuses-unreceived-questions.md)）の範囲を狭める

gate がオーナーへ回した課題を担当が作業中に戻すと、gate のマージの問いだけが開いたまま残っていた。担当は PR の head を変えない限りレビュー待ちへ戻れず、問いを待っていると読まれて黙って止まれた。課題は枠をふさぎ、オーナー待ちの一覧には出ず、印が赤なのでオーナーもマージできなかった。

gate の判定と問いと印は、課題が今いる review の行のものとして扱う。dispatcher は、作業中に戻った課題に残る受け取られていない gate の問いを、印を赤に揃えるのと同じ読み（PR ごとに 1 分に 1 回）で閉じる。PR がマージ済みの課題の問いは閉じない。答えは「担当が作業中に戻した。レビュー待ちに戻ったら gate が今の head で決め直す」で、オーナーや Chief of Staff がもう書いた答えは上書きしない。gate は、新しい review の行で判定を決めたとき、前の行の gate の問いを全部閉じる。

`andon issue submit` は、gate の問い（`from: gate`）を head に依らず数えない。担当や Chief of Staff が出した問いは、今までどおり数えて断る。2026-11-19 の決定が守ろうとした、問いを残したままマージして片付けが断られる形は、gate が前の行の問いを閉じることで守る。

印の決まりと、オーナー待ちの一覧と、枠の数え方は変えない。作業中に戻した PR は、今までどおりマージの依頼に出さず、印は赤のままにする。作業中の課題をマージの依頼に数える形は採らない。
