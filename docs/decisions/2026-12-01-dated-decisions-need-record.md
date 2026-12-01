# 日付つきで足したオーナーの決定には、小さな改めでも、その日付の決定の記録を足す

- 日付: 2026-12-01
- 出典: ADR の「決めたこと」や設計書にオーナーの決定を日付つきで足した PR で、決定の記録を足すかが PR ごとに割れていた（足した https://github.com/mitaku/andon/pull/697 と足さなかった https://github.com/mitaku/andon/pull/696、レビューか反論で足りないと分かった https://github.com/mitaku/andon/pull/700 と https://github.com/mitaku/andon/pull/704）。[decisions.md](../decisions.md) の冒頭と AGENTS.md の表

ADR の「決めたこと」に後の日付で足す改めは、小さくても、その日付で ADR-NNNN を名指す記録を `docs/decisions/` に 1 ファイル足す。design.md に「YYYY-MM-DD のオーナーの決定」と書いて足す決まりも、その日付で design.md の節を名指す記録を 1 ファイル足す。`tests/adr-index.sh` が、2026-11-30 からの日付の改めと design.md のオーナーの決定ごとに、同じ日付の記録を見る。2026-11-30 の改めで記録の無かった ADR-0034 決めたこと 14 と ADR-0040 決めたこと 14 には記録を足した。日付の無い決定（skill だけに足した決まり）は今までどおりレビューが見る。
