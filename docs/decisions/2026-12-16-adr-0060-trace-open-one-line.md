# 課題のトレースは andon issue trace <id> --open の 1 行で otel-tui に開き、otel-tui は一時の aqua の設定で取る

- 日付: 2026-12-16
- 出典: ADR-0060 決めたこと 22（閲覧器は常設しない）の手順の改め。メンテナーの 2026-12-16 の発言「もう少し私の作業減らしてから持ってきてもらいたい」。

`andon issue trace <id> --open` は、`--otlp` と同じトレースを一時のフォルダに書き、端末の閲覧器 otel-tui で開き、閉じたら一時のフォルダを消す。otel-tui が PATH に無ければ、一時のフォルダに aqua の設定（標準の登録簿の ref はセルの aqua の設定と同じ。checksum は必須）を書き、`aqua update-checksum` のあと `aqua exec` で取る。セルの `local/aqua.yaml` とイメージの aqua.yaml には書かない。OTLP の口は 127.0.0.1 の空いたポートに限り、受け口の 4318 とぶつけない。otel-tui の内部の metrics の口も開かない。otel-tui が読ませる Collector の otlp_json_file は 1 MiB を超える 1 行を読まない（大きい課題のトレースが画面に出なかった）ので、`--open` は span を 512 KiB ほどの行に分けて書く。

閲覧器をイメージに入れない・常駐させないことは変わらない（決めたこと 22）。前の手順は、セルの `local/aqua.yaml` に otel-tui を足して入れ、`--otlp` を書き出し、ポートを替えて開く 3 手を求めていた。セルの aqua の設定に書く案は、セルに残るものが増え、セルの設定への書き込みが許可の確認で止まることがあるので採らなかった。
