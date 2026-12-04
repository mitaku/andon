# セルの Codex は利用の統計をセルの外へ送らない。boot が `analytics.enabled = false` を書く

- 日付: 2026-12-05
- 出典: ADR-0060 の事実 16 と決めたこと 19 への追記。オーナーの決定（2026-12-05）

ADR-0060 の事実 16 は、Codex が `analytics.enabled` を書かないと metrics を `https://ab.chatgpt.com/otlp/v1/metrics` へ送る側になり、セルの `config.toml` がそれを指定していないことを見つけた。オーナーは、これを止めると決めた。boot が `~/.codex/config.toml` に `analytics = { enabled = false }` を足し、表があって `false` でなければ書き直す。信頼した repo の `.codex/config.toml` が戻せないよう、Codex のプロファイルも起動の行で `-c analytics.enabled=false` を渡す（記憶を止めるのと同じ扱い）。ADR-0060 の決めたこと 19 の「Codex の既定の利用統計には触らない」は、この決定で覆された。セルの中の受け口へ送るトレース（起動の行の `-c otel.…`）は変えない。
