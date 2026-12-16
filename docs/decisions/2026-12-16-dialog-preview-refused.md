# ダイアログが preview を断るときは、絵や比べる物を tray か返事の本文で見せてから聞き直す

- 日付: 2026-12-16
- 出典: Chief Engineer がダイアログの選択肢の preview に ASCII の図を入れたところ、ハーネスのダイアログが「label と description だけ」と断った回があった。[design.md](../design.md) §1.8 の骨格 2

Chief Engineer がダイアログで聞くとき、ダイアログが選択肢の preview を断る（label と description だけを受ける）ことがある。そのときは、入口の案の絵（ASCII の図）や比べたい具体物（設定の差・文面案）をファイルに書いて `andon file publish` で出し、出力の1行を問いの本文（question）に書いて聞き直すか、絵や具体物を返事の本文に書いてから聞き直す。preview を受けるダイアログでは今までどおり preview に入れる。[2026-11-30-ce-show-picture-at-entrance.md](2026-11-30-ce-show-picture-at-entrance.md) の決定は覆さず、断られたときの道を足す。骨格のほかの段と、問いの出し方のほかの決まりは変えない。
