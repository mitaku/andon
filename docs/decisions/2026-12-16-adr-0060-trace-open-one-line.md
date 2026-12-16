# 課題のトレースは andon issue trace <id> --open の 1 行で otel-tui に開き、otel-tui は一時の aqua の設定で取る

- 日付: 2026-12-16
- 出典: ADR-0060 決めたこと 22（閲覧器は常設しない）の手順の改め。オーナーの 2026-12-16 の発言「もう少し私の作業減らしてから持ってきてもらいたい」。

`andon issue trace <id> --open` は、`--otlp` と同じトレースを一時のフォルダに書き、端末の閲覧器 otel-tui で開き、閉じたら一時のフォルダを消す。otel-tui は、aqua があれば andon が決めたバージョンを、andon のキャッシュの置き場に書いた aqua の設定（標準の登録簿の ref は aqua の policy に合わせ、範囲なら満たす ref を選び、無ければ止める。checksum は必須）で `aqua exec` して開く。`AQUA_POLICY_CONFIG` が空なら、打った所の Git の root の policy を `AQUA_POLICY_CONFIG` で aqua に渡す（aqua はキャッシュの設定のフォルダから root の policy を探すので、渡さないと効かない）。`AQUA_POLICY_CONFIG` があれば足さない（aqua は policy のどれか 1 つが許せば通すので、足すと緩くなる）。checksum を `aqua update-checksum` で取りに行くのは初回と設定が変わったときだけ。aqua が無いセルでだけ PATH の otel-tui を開く。セルの `local/aqua.yaml` とイメージの aqua.yaml には書かない。OTLP の口は 127.0.0.1 の空いたポートに限り、受け口の 4318 とぶつけない。otel-tui の内部の metrics の口も開かない。otel-tui が読ませる Collector の otlp_json_file は 1 MiB を超える 1 行を読まない（大きい課題のトレースが画面に出なかった）ので、`--open` は span を 512 KiB ほどの行に分けて書き、1 つで 1 MiB を超える span の数は 1 行出す。閲覧器が走る間、andon は Ctrl-C・端末を閉じた信号・SIGTERM を受け取って捨て、閲覧器が終わってから片付ける。

閲覧器をイメージに入れない・常駐させないことは変わらない（決めたこと 22）。前の手順は、セルの `local/aqua.yaml` に otel-tui を足して入れ、`--otlp` を書き出し、ポートを替えて開く 3 手を求めていた。セルの aqua の設定に書く案は、セルに残るものが増え、セルの設定への書き込みが許可の確認で止まることがあるので採らなかった。
