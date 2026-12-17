# 検証の地図の前提を手引きの文でなく当てた commit で読み、読めない入力を未確認と読み、resume のあとの課題の tab をオーナーが見る細かい機能を足す

- 日付: 2026-12-17
- 出典: 検証の地図の点検と直しの課題の報告に残った次の一手 4 件。`.claude/skills/verify-andon/features/boot.md` の `bt-brief-launch`・`bt-codex-analytics`、`.claude/skills/verify-andon/scripts/journeys/retro.sh`、[2026-12-17-resume-keeps-replaced-terminal-scope.md](2026-12-17-resume-keeps-replaced-terminal-scope.md) の「見た目の変わる所」

決めたこと:

1. 地図の手順が「当てたパッケージに、ある決まりが入っているか」を前提にするときは、手引きの文を `grep -c` で数えず、その決まりを足した commit が当てた commit（`/opt/andon/applied.json` の `commit`）の祖先かを `git merge-base --is-ancestor` で読む。終了コードが 0 でなければ未確認と読む。文で読むと、決まりの文が書き換わるか外れたとき、手順はいつも未確認に止まり、壊れを見つけられない。commit で読むと、文が変わっても試しへ進み、依頼書が決まりを守らなければ FAIL になる。そのとき細かい機能は消さず、今の決まりに合わせて書き換える（ADR-0080 決めたこと 7）。最初に当てたのは `bt-brief-launch`。
2. 地図の読む段は、読む先のファイルが無い・空・読めないとき、FAIL でなく未確認と読む。中身を読めて、確かめる値が無いときだけ FAIL と読む。最初に当てたのは `bt-codex-analytics` の template の読む段。
3. 道の `step` の出力（`step.out`）から JSON を jq で読む道は、`.claude/skills/verify-andon/scripts/common.sh` の `step_json` で最初の JSON の文書（`{` で始まり `}` で終わる 1 行か、`{` だけの行から次の行頭の `}` の行まで）を切り出してから読む。最後の `}` の行まで取ると、後ろの警告が `}` で終わるときに警告が混ざる。`tests/verify-andon.sh` の 7 が、警告の行が前後に混ざる形で切り出しを確かめる。伏せたかの確かめのように、警告の行も含めて見るべきものは、切り出す前の全文で見る。最初に当てたのは `journeys/retro.sh`。ほかの道はまだ切り出さずに読む所がある。
4. 検証の地図に、オーナーが見る細かい機能 `wl-resume-tab` を足す。`andon issue resume` で端末を替えた課題で、Herdr App の課題の tab に新しい端末が出れば動いたと読み、出なければ FAIL と読む。終わった前の端末が同じ tab に出るか出ないかは、決まりを持たない見え方として見たとおりに記録し、どちらでも FAIL と読まない。前の端末が hc に残っていない（片付けが先に走った・herdr-core が捨てた）とき、App の画面を読めないとき、見ている間に端末が変わったときは、未確認と読む。

捨てた案:

- `bt-brief-launch` の前提を消し、いつも試しを頼む。セルにまだ当たっていない回にも試しの課題を切らせ、当たっていない決まりを FAIL と読む。
- 終わった前の端末が tab に出ないことを動いたと決める。どちらが望ましいかを決めた記録が無く、見え方を決めるのは地図でなく製品の決定である。
