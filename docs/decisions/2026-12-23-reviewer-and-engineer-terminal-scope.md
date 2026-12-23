# レビュアーと Chief Engineer の最初の端末も印を控え、使用量の上限で付け替えた前のレビュアーの端末は消さずに残す

- 日付: 2026-12-23
- 出典: [2026-12-17-resume-keeps-replaced-terminal-scope.md](2026-12-17-resume-keeps-replaced-terminal-scope.md) の「届かない所」。`docs/dispatcher.md` §2.8
- 覆す: [2026-12-17-resume-keeps-replaced-terminal-scope.md](2026-12-17-resume-keeps-replaced-terminal-scope.md) の「届かない所」のうち、最初の端末が印を控えないことと、付け替えが前の端末を消すこと（一部。捨てた案は捨てたまま）と、[2026-11-09-reviewer-allowance-fallback.md](2026-11-09-reviewer-allowance-fallback.md) のうち、止まった端末を `hc rm` で消す所（一部）

dispatcher が起動するレビュアー（最初の起動と、使用量の上限の付け替え）と `andon design start` が起動する Chief Engineer も、起動のあとに端末の印 `HC_SCOPE` をラベル `scope` に控える。読み方と控え方は `andon issue start`・`andon issue resume` と同じで、4 つの起動が同じ部品（`internal/spawn/scope.go` の `RecordScope`）を使う。控えられなくても起動は続け、1 行出す（dispatcher はログに出す）。

使用量の上限でレビュアーを付け替える dispatcher は、前の端末の印を、起動のときの控えに今の印を足して控え直してから止め、`hc rm` で消さない。`andon issue finish` が課題のラベルで終わった端末として引き、その端末の番号と控えた印の組で、前の端末が残したプロセスを止める。finish が信じる組の番号は、今までどおり課題のラベルで引いた端末の番号だけである。

付け替えで起動した端末を kanban の `agent` に書けなかったときも、その端末を止めるだけで消さない。

前の端末の今の印を読めないか控えられないときは、ログに 1 行出して付け替えを続ける。起動のときの控えが在れば、finish はその印のプロセスを止める。`andon issue resume` は、控えも今の印も読めなければ止めずに断るが、付け替えは見回りの中で 1 回だけ起き、断るとレビューが止まったまま人の手を待つ。付け替えを続けて失うのは、控えに無い印のプロセスを finish が止めることだけで、課題のフォルダかレビュアーの worktree で動くものは finish が名前を出す。

印の読みと控えの `hc` は、1 回を 30 秒で切る。返らない `hc` で dispatcher の見回りや片付けを止めないためである。切れたら、読めない・控えられないときと同じに扱う。

前の端末が残るので、dispatcher は、控えの端末と違う端末がレビュアーの課題を受けていれば、残っている前の端末に最初のメッセージを送らない。

捨てた案: 付け替えの前の端末を今までどおり消す。finish が印を読む口が無くなり、レビュアーが裏で起動したサーバーがセルに残る。

見た目の変わる所: 付け替えた前のレビュアーの端末は、finish まで終わった端末として hc に残る（`hc ls --all` に出る）。Herdr App が終わった端末を課題の tab に出すかは確かめていない。

届かない所: 印を控える前に dispatcher か `andon design start` が落ち、そのあと端末も finish の前に終わった場合は、その端末が残したプロセスを止めない。herdr-core が終わった端末を捨てると、控えも無くなる。
