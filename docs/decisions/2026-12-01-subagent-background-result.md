# 担当のサブエージェントは裏で起動され結果は通知で届くものとして、守る線を「届くまで PR を出さない・待つ間に書かない・結果を返したら終わる」に言い直す

- 日付: 2026-12-01
- 出典: 反論の段を通した担当の報告の「残す学び」。Claude Code の Agent の道具は、サブエージェントを裏で起動し、結果を通知で返す。worker skill に「その turn のうちに返る」「裏で走らせ続けない」と書いても、担当は守れない。
- 覆す: [2026-11-22-worker-pre-review-rebuttal.md](2026-11-22-worker-pre-review-rebuttal.md) の「反論役は、その turn のうちに返る読むだけのサブエージェント」の項と、decisions.md §6 の行（2026-11-02）のうち「その turn のうちに返る短い読み取り」の所。どちらもサブエージェントの返り方だけを覆し、ほかは変えない。
- 覆された（一部。`tests/package/29-pre-review-rebuttal.sh` が §4 の待つ間の決まりを見るとした所）: [2026-12-18-rebuttal-steps-in-own-file.md](2026-12-18-rebuttal-steps-in-own-file.md)

担当が起動してよいサブエージェントの線を、返る時機でなく、守らせたいことで書く。

- 起動してよいのは、見るだけで書き換えず、ほかの担当を起動せず、結果を返したら終わるサブエージェント。見るだけとは、ファイルも remote（push・PR・`hc send`）も書き換えないこと。
- サブエージェントは裏で起動され、結果は通知で届く。裏で起動されることは許す線の外ではない。
- 担当は結果が届くまで PR を出さない。PR を出したあとで反論の段を通すとき（`Review: off` で差分がレベル B・C と分かったとき）も、結果が届くまで push も `andon issue review-request` もしない。
- 待つ間は worktree のファイルを書き換えず、commit もしない。反論役は渡した差分と worktree を見ているので、待つ間の書き込みは反論を通らないまま PR に入る。
- 同じ言い方を、worker skill の冒頭の表と起動の文の段と §4 の反論の段、担当のプロファイル（claude・claude-medium・codex・sonnet・fable）の起動の文、用語集のサブエージェントの項に書く。Claude Code 系のプロファイルの本文には「読む」「読み」を書けないので、「見るだけで書き換えず」と書く。
- `tests/package/36-worker-start-text.sh` が、起動の文の本文と用語集の項を決めた文と丸ごと、worker skill の冒頭を控えのハッシュと比べる。`tests/package/29-pre-review-rebuttal.sh` が §4 の待つ間の決まりを見る。当てたあとの検証は、細かい機能 `wl-rebuttal-wait` が担当のセッションの記録で、反論役の呼び出しから結果が届くまでの間に PR・push・レビュー依頼・Edit・MultiEdit・Write・NotebookEdit が無いことを見る。

引き受けたリスク:

- 待つ間の書き込みを、当てたあとの検証は Edit・MultiEdit・Write・NotebookEdit の呼び出しでしか見ない。Bash の中の書き込み（`sed -i`・リダイレクト）は拾わない。
