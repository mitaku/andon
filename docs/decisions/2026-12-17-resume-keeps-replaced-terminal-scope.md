# andon issue resume は替える前の端末を消さずに残し、起動した端末の印を控えて、finish が前の世代の端末の残したプロセスも止める

- 日付: 2026-12-17
- 出典: [2026-12-12-finish-stops-detached-processes.md](2026-12-12-finish-stops-detached-processes.md) の「届かない所」。`andon issue resume` で端末を替えると、前の端末の印 `HC_SCOPE` が残らず、`andon issue finish` は前の世代の端末が起動したプロセスを止められなかった（cwd が worktree の下なら名前が出るだけ）。
- 覆す: [2026-12-12-finish-stops-detached-processes.md](2026-12-12-finish-stops-detached-processes.md) のうち、届かない所の「`andon issue resume` で替わった」端末の分（一部）と、[ADR-0012](../adr/0012-resume-and-worktree-home.md) 決めたこと 3 の手順 2 のうち、素のシェルで残った端末を `hc rm` で消す所（一部）

`andon issue start` と `andon issue resume` は、起動した端末の印 `HC_SCOPE` を、端末の pid の環境から読んで端末のラベル `scope` に控える。pid の環境の `HC_TERMINAL_ID` が端末と違えば控えない。控えられなくても起動は続け、控えられないと1行出す。終わった端末の印は pid の環境から読めず、hc も印を返さないので、生きているうちに控える。

`andon issue resume` は、替える前の端末を消さずに残す。終わった端末は `hc rm` を打たない。素のシェルで残った端末は、シェルの pid の環境から印を読んでラベルに控えてから、keep を外して止め、消さない。止めないと hc の名前が live の端末の中でぶつかるのは今までどおりなので、止めるのは起動の前のままである。印を読めたのに控えられなければ、止めずに起動しない（止めると印を読む口が無くなる）。前の端末に印の控えが無い（控える前のバージョンで起動した・印を読めなかった）ときは、その端末が残したプロセスは finish で止めないと1行出す。

`andon issue finish` は変えない。課題の端末を終わったものも含めて引き、終わった端末の印は控えから読むので、前の世代の端末の印も読み、その端末の番号と印の組でプロセスを止める。印が同じでも `HC_TERMINAL_ID` が合わないプロセスは止めない。finish は全部の端末を `hc rm` で消す。

捨てた案: 前の端末を `hc rm` で消し、前の端末の番号と印の組を新しい端末のラベルか kanban のキーに写す。組の番号を控えの中身から取ることになり、担当が書ける場所に Chief of Staff の端末の番号と印を書けば、finish がその端末のプロセスを止める。finish が信じる組の番号は、課題のラベルで引いた端末の番号だけに保つ。

届かない所: dispatcher が起動するレビュアーと `andon design start` が起動する Chief Engineer の最初の端末は、印を控えない（どちらも `internal/issue` の外で起動する）。その端末が `andon issue resume` の前に終わると、その端末が残したプロセスは止めない。使用量の上限でレビュアーを付け替える dispatcher は、前の端末を `hc rm` で消す。
