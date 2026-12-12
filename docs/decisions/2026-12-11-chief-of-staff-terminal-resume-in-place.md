# その場の再開で戻った Chief of Staff の端末は、動いていると読み、前の会話の続きから同じ端末で起動する

- 日付: 2026-12-11
- 出典: [ADR-0082](../adr/0082-resume-in-place-and-kept-herdr-core.md) 決めたこと 6 から 13。オーナーの答え 2026-12-11（出口で、戻った Chief of Staff は前の会話を続けることと、2026-11-06 の役の端末の決定を改めることと、この案に決めた）。
- 覆す: decisions.md §16 の 2026-11-06 の行（作り直しで戻った役の端末の数え方）のうち、「top-level の argv ごと素のシェルに替わった端末は動いていると数えない」の、その場で戻った Chief of Staff の端末の場合と、「Chief of Staff は打ち直しが片付けて起動し直す」の、その場の再開が効いた場合だけ（一部）

Chief of Staff の template の起動行は、頭で `andon terminal arm` を打つ。この葉は、自分の端末のラベルが `role=chief-of-staff` のときだけ、親（端末の最初のプロセス）の pid で herdr-core 0.1.23 の再開の合図を出す。再開の command は `<andon> terminal resume` である。`andon open` は Chief of Staff を `--keep` で起動する（herdr-core が戻すのは `--keep` の端末だけ）。

herdr-core が端末を戻すと、`andon terminal resume` が同じ端末で起動する。葉は、ラベル `session` の id のセッションの記録があれば template `chief-of-staff-resume` の行で前の会話の続きから、無ければ新しい id をラベルに書いて template `chief-of-staff` の行で起動する。起動の前に、合図を出し直し、起動の記録に `resume` か `fresh` の行を同じ address で足し、ラベル `resumed` に自分の pid を書く。再開の文（`[resume]` で始まる）は起動の引数で渡し、dispatcher は Chief of Staff の入力欄に打たない。戻った Chief of Staff は、オーナーを待たずに、起動したときの手順を始める。Claude Code の SessionStart のフックは、Chief of Staff の端末でだけ、今のセッションの id をラベル `session` に書き直す（`/clear` で替わった id を続けるため）。

その場で戻った端末は top-level の argv がシェルになる。端末の見分けは、ラベル `resumed` の値が端末の最初のプロセスの pid（`hc get` の `pid`）と同じで、前に出ているものが引数の無いシェルでなく、エージェントの報告が Claude Code なら、動いていると読む。前に出ているものも引数の無いシェルの端末は、今までどおり片付けてよい端末と読む。dispatcher は、Chief of Staff の端末が `live` でも、top-level の argv も前に出ているものも引数の無いシェルなら、留守と読む。

受け皿の `andon open` は残す。herdr-core が 0.1.23 より古いセルと、その場の再開が効かなかった端末は、今までどおりオーナーの `andon open` が戻す。
