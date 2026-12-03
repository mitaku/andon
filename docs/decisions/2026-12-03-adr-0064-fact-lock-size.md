# tray の依存を変える PR は、lock の行数でなく `package/gate.json` の名指しでオーナーに回る

- 日付: 2026-12-03
- 出典: ADR-0064 の決めたこと 28 と事実 8。tray の骨の実装 https://github.com/mitaku/andon/pull/667

ADR-0064 の決めたこと 28 は、lock のファイルが 1000 行を超えるので依存を変える PR はオーナーがマージする、と書いた。`tray/bun.lock` は 1000 行に届かないので、この理由は成り立たない。依存の 2 ファイル `tray/package.json` と `tray/bun.lock` は `package/gate.json` の `tier_c_paths` で名指していて、オーナーがマージするという決定は変わらない。ADR には追記で残す。

事実 8 の「miniflare を直に起動できていない」にも追記する。設定の形が `workers[].config` に変わったためで、新しい形では起動でき、止まっている間の RSS は 307 MB だった。
