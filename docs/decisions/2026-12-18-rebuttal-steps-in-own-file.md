# 反論の段の手順を worker skill から rebuttal.md へ移し、1 回目の頼みの断りを 500 行以上に限る（ADR-0088 決めたこと 2〜9 の実装）

- 日付: 2026-12-18
- 出典: ADR-0088（[adr/0088-less-self-work.md](../adr/0088-less-self-work.md)）決めたこと 2〜9 と、その「依頼書に切る案」の 1
- 覆された: [2026-12-24-adr-0086-prune-refix-variants.md](2026-12-24-adr-0086-prune-refix-variants.md)（一部。反論の段を通す 2 つ目の場合）
- 覆された: [2026-12-22-adr-0086-prune-letter-sections.md](2026-12-22-adr-0086-prune-letter-sections.md)（一部。`tests/package/29-pre-review-rebuttal.sh` に残すとした 2 つの節）

ADR-0088 決めたこと 2〜9 を、次の形で実装した。決定の中身・理由・捨てた案は ADR-0088 が正で、ここには実装で決めた細部だけを残す。

- `andon issue review-request` は、1 回目で報告に `反論:` の行が無いとき、手元の差分（commit 済みの HEAD まで。積んだ課題は分かれ目から。`test_paths` を除く）を `gate.LocalLines` で数える。条件表の `size_review_lines`（無ければ 500）以上なら、行数と線を添えて断る。数えられなければ、数えられなかった理由を添えて断る。断りの文は、今までの「1回目のレビューは反論の段（worker skill §4）を通してから頼む」で始める。
- `andon issue report` は、PR がまだ無い課題で、手元の差分が線以上なら、`review` の値によらず、反論の段が要ることと `rebuttal.md` の置き場を 1 行出す。出さない課題は、変更の案内の見込みと同じく gate の回らない課題（レビュアー・Chief Engineer・候補の一覧・repo の無い課題）と、自分の commit が既定の branch に入っている課題である。`review: off` の課題に出す「gate はレビューを求める見込み」の行は、反論の段を言わない。
- worker skill §4 には、段の入口として、通す 2 つの場合・`rebuttal.md` の絶対パス・「起動してよい」の箇条（結果が届くまで PR を出さず、worktree に書かないこと）・「残し方」の箇条を残す。「起動してよい」を skill に残すのは、起動の文と skill の線を揃える検査（`tests/package/36-worker-start-text.sh`）が、サブエージェントの起動を言う行を skill の決めた場所に限っているからである。
- 足した検査の素通りの中身は §2 の項に置き、`rebuttal.md` の観点 6 は §2 の項を指す。
- `tests/package/29-pre-review-rebuttal.sh` は、2 回目からの当て直しと変種の節と、地図の目次の「手作業の手順の書き方」の節だけを残す。`tests/package/20-review-viewpoints.sh` は観点 6 を `rebuttal.md` で見る。`tests/package/36-worker-start-text.sh` は、skill から移った頼み方の箇条を崩す写しを消す。`tests/package/60-no-verify-map-rules.sh` は `rebuttal.md` も見る。
