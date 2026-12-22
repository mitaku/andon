# オーナーが担当の課題の PR をマージした知らせ（`merged`・`by: person`）を Chief of Staff に届ける（ADR-0010 決めたこと 9）

- 日付: 2026-12-22
- 出典: [ADR-0010](../adr/0010-news-ack.md) 決めたこと 9。オーナーの指摘（2026-12-22）「マージ済みだよ」。Chief of Staff が、もうマージされた PR のマージをオーナーに頼むことが 2 度あった（PR #1151 と PR #1168）
- 覆す: [2026-11-19-settle-chief-engineer-pr.md](2026-11-19-settle-chief-engineer-pr.md)（一部。担当の課題の `merged`〈`by: person`〉を記録だけにする所だけ）

- `internal/dispatcher/route.go` の `RouteOf` は、`by: person` の `merged` を、担当の課題でも届ける。これまでは記録だけで、2026-12-22 は担当の課題の 6 件がどれも届かなかった。
- 記録だけにした理由は「片付いたことは影響（`impact`）が届ける」だったが、`impact` は動いている課題に影響があるときだけ届く。影響が無ければ、Chief of Staff はマージを知る道が無い。
- dispatcher が自分でマージした `merged`（`by` が無い）は記録だけのまま。Chief of Staff はそのマージをオーナーに頼んでいない。
- `held` のある `merged` と Chief Engineer の課題の扱いは変えない。通知の `kind` は増やさない。
- 片付けられずに `held` で届いたあと、片付いたときにもう 1 回届く。まだ渡していなければ、待ちの中で新しい 1 件に置き換わる。

捨てた案: 影響が無くても `impact` を届ける（dispatcher がマージした課題でも毎回届き、Chief of Staff がすることの無いターンが増える）。
