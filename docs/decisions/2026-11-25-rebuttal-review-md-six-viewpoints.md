# 反論役には差分と依頼書に加えて repo の REVIEW.md も渡し、観点は 6 つにする

- 日付: 2026-11-25
- 出典: 反論役に `REVIEW.md` を渡した変更 https://github.com/mitaku/andon/pull/639 と、6 つ目の観点を足した変更（2026-11-24） https://github.com/mitaku/andon/pull/579
- 覆す: [2026-11-22-worker-pre-review-rebuttal.md](2026-11-22-worker-pre-review-rebuttal.md) の「反論役に渡すのは、`origin/main` との差分と依頼書のパスだけ」の項と「見させる観点は5つ」の項、サブエージェントを起動できない担当が「依頼書と差分だけを読み直して」としたこと。ほかは変えない。
- 覆された: [2026-12-06-rebuttal-seventh-viewpoint-check-then-use.md](2026-12-06-rebuttal-seventh-viewpoint-check-then-use.md)

- 反論役に渡すのは、`origin/main` との差分と依頼書のパスと、repo に `REVIEW.md` があればそのパスだけ。報告・計画・日報・担当の見立ては渡さない。`REVIEW.md` はレビュアーの観点で、担当の見立てではない。
- 見させる観点は6つ。包む呼び出し元・並行の実行・無い・空・読めない入力・片方だけ欠ける入力・たどる循環・足した検査の素通り。
- `REVIEW.md` を渡したときは、その項目ごとにも差分を壊させる。報告の `反論:` の行には、項目から出た疑いの数も書く。
- サブエージェントを起動できない担当は、依頼書と差分と `REVIEW.md` だけを読み直して、同じ段を自分で通す。
