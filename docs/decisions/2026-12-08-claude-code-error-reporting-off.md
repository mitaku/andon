# セルの Claude Code はエラー報告をセルの外へ送らない。利用の統計は advisor のために送る既定のまま残す

- 日付: 2026-12-08
- 出典: オーナーの決定（2026-12-08）。Claude Code の文書 https://code.claude.com/docs/en/data-usage ・ https://code.claude.com/docs/en/env-vars ・ https://code.claude.com/docs/en/advisor

セルの Claude Code は、どの設定にも止める変数が無く、利用の統計（metrics）とエラー報告を外へ送る既定のまま動いていた。オーナーは、はじめ両方を止めると決めた。ところが利用の統計を止める `DISABLE_TELEMETRY` は、機能のフラグの取得も止める。そうなると、Chief of Staff に付ける advisor（[ADR-0022](../adr/0022-advisor-and-chief-engineer.md)）が、エラーを出さずに効かなくなる。そこでオーナーは、エラー報告だけを止め、利用の統計は送る既定のまま残すと決め直した。

- `package/settings.json`（boot が managed settings に写す）の env に `DISABLE_ERROR_REPORTING=1` を足す。managed settings の env は、Claude Code の起動のしかたによらず届く。
- 機能のフラグの取得を止める変数（`DISABLE_TELEMETRY`・`DO_NOT_TRACK`・`CLAUDE_CODE_DISABLE_NONESSENTIAL_TRAFFIC`・`CLAUDE_CODE_DISABLE_FEATURE_FLAGS`・旧名の `DISABLE_GROWTHBOOK`）は、managed settings にも、役の端末に env を渡すほかの置き場（image の ENV・sshd の SetEnv・compose の environment・プロファイルの起動の行）にも置かない。
- Codex の利用の統計を止めた決定（[2026-12-05-adr-0060-codex-analytics-off.md](2026-12-05-adr-0060-codex-analytics-off.md)）は変えない。
