# schema/

Andon の約束（`docs/contract.md`）の JSON の形。機械が読む JSON は、書く前にここの schema に照らす。形の検査は `tests/schema.sh`。

## schema の書き方

schema と `tests/schema.sh` を書くときの作法。`AGENTS.md` から移した（ADR-0078 決めたこと 16）。行は「決まり｜守らせるもの」の対で、`tests/agents-md.sh` が `AGENTS.md` と同じ形で見る。作法を足すときは、この表に行を足す。

| 決まり | 守らせるもの |
|---|---|
| `tests/schema.sh` に新しい schema を足すときは、`schema_of`・`expected`・`$id`・必須の表・`NESTED`・3b の値・`LOOSE`・`EMIT` の8か所を触る。 | `tests/schema.sh`。`schema/` の顔ぶれと `expected`、`$id` のバージョンを突き合わせるので、触り忘れの一部で落ちる。 |
| `\|` で割る表（`IFS='\|'` で読むもの）は、表ごとに `\|` を書ける欄が違うので、足す前に表の上の注釈と `read` の行で読み方を確かめる。`tests/schema.sh` の 3b の表は式を最後の `\|` の手前までとして読むので、jq の式の中の `\|` はそのまま書いてよい。`LOOSE`・`NESTED` などの前の欄から順に割る表は、jq の式に `\|` を書かず、`+=` や `del()` で書く。 | `tests/schema.sh`。式が割れて 3b や `LOOSE` の検査が落ちることがある。割れても落ちるとは限らず、書き方は見ない。 |
| `tests/schema.sh` を単独で `andon issue record` に撮らない。emitters を全部走らせ直して10分を超える。schema の証拠は `tests/run --changed` の中で撮る。 | 無し。撮り方の手順で、見るものが無い。 |
| `report.json` にキーを足すときは、`contract.Report` の Check と schema の両方が同じ入力を断るかを、空の文字列と null まで並べて確かめる。 | `go test ./...` の `internal/contract` と `tests/schema.sh`。片方だけが断る入力は、検査に並べた入力の外では見ない。 |
| triage の `apply` が自分の印を足すときは、記録（`library/triage/*.json`）の上の段に新しいキーを足さず、記録の外に置く（途中の印の置き場の手本は `internal/triage/apply.go` の `closingDir`）。`apply` は前のバージョンから `decisions.json` の上の段のキーを記録に写すので、記録の上の段に新しいキーを足すと、同じ名前のキーが写っただけの前の記録と区別できない。 | 無し。書き方の決まりで、見るものが無い。 |
