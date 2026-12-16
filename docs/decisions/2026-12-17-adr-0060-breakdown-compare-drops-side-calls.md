# ADR-0060 の受け入れ条件 16 で、内訳とセッションの記録を比べる前に裏の呼び出しのトークンを引く

- 日付: 2026-12-17
- 出典: ADR-0060 受け入れ条件 16 の追記（2026-12-17）・PR https://github.com/mitaku/andon/pull/933

内訳のトークンの合計を `sessions[].cost` のトークンの合計と比べる前に、会話の記録に残らない裏の呼び出し（`claude_code.llm_request` の span のうち、`query_source_safe` が `repl_main_thread` でも `agent.` で始まる名前でもないもの）のトークンを内訳から引く。`query_source_safe` の無い span は引かない。課題の `traces.jsonl` が無いか開けないときは比べない。上下 5% の線は変えない。検証の道の `breakdown.sh` の比べ方を、受け入れ条件の文に写したもの。
