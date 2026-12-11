# ADR-0082: Chief of Staff と dispatcher の端末を、再起動のあと同じ端末のまま起き直させ、App の置いた herdr-core を作り直しで失わない

- 日付: 2026-12-11
- 出典: ADR-0082（[adr/0082-resume-in-place-and-kept-herdr-core.md](../adr/0082-resume-in-place-and-kept-herdr-core.md)。Chief Engineer のテーマ。元はオーナーの 2026-12-11 の依頼と、入口と出口の答え）。[decisions.md](../decisions.md) の 2026-11-06 の 2 つの決定（dispatcher の端末の戻し方と、戻った素のシェルの数え方）を改め、ADR-0012（[adr/0012-resume-and-worktree-home.md](../adr/0012-resume-and-worktree-home.md)）が範囲の外にした Chief of Staff と dispatcher の起き直しを決める

セルを作り直すか herdr-core が止まったあと、担当と Chief Engineer とレビュアーは dispatcher が自動で起動し直しているが、Chief of Staff だけはオーナーが `andon open` を打つまでシェルのままだった。App が Update HC で置いた herdr-core も、作り直しで image のバージョンに戻っていた。

herdr-core 0.1.23 の再開の合図を、Chief of Staff と dispatcher の 2 つの端末に使う。dispatcher は起動のときに自分で合図を出す。Chief of Staff は、template の起動行の頭で Andon の葉が合図を出し、戻るときは別の葉が今の template の行を読んで、前の会話の続きから同じ端末で起動する。戻った Chief of Staff は、オーナーを待たずに、起動したときの手順を始める。担当と Chief Engineer とレビュアーは、今の dispatcher の起動し直しのままにする。

今ある受け皿（dispatcher の端末を確かめて起動し直す仕組み、`andon open`、担当の起動し直し）は消さない。herdr-core が 0.1.23 より古いセルと、その場の再開が失敗した端末は、今までどおり受け皿が戻す。dispatcher の端末を確かめる側は、再開の途中の端末を片付けず、30 秒を過ぎても進まないものだけを片付ける。

2026-11-06 の 2 つの決定を改める。dispatcher の端末は、中身がシェルに替わっていれば片付けて起動し直すと決めていたが、再開の途中の端末は 30 秒まで片付けない。役の端末は、top-level の argv ごとシェルに替わっていれば動いていると数えないと決めていたが、その場で戻った Chief of Staff の端末は top-level の argv がシェルになるので、Andon の再開の葉が付けたラベルが端末の最初のプロセスと合い、エージェントの報告が Claude Code なら、動いていると読む。dispatcher は、Chief of Staff の端末が素のシェルに替わっていれば留守と読む。

App が置いた herdr-core は、boot と dispatcher が、作り直しで消えない置き場へ写す。作り直しのあとの boot は、写しと image の種のうち、バージョンの新しいほうへ繋ぐ。写しは消さない。最初のメッセージの送り直しは変えない。
