# andon issue report は、--pr・--data で渡さなかったキーをどれも前の report.json から引き継ぐ

- 日付: 2026-12-03
- 出典: 振り返りで、`andon issue report` を `--pr` だけか一部のキーだけの `--data` で打ち直し、前に書いた `next`・`remember`・`acceptance` が黙って消えた課題が3件あった（別々の出来事。mitaku/andon#761・mitaku/andon#776・mitaku/andon#782 の作業）。決まりは worker skill §7 に「打つたびに全部を渡す」と文で在ったが、3件とも知っていて忘れた。
- 覆す: decisions.md §11 の行（2026-11-05）のうち「ほかのキーは毎回書き直す」

`andon issue report` は、`--pr`・`--data` で渡さなかったキーを、どれも前の `report.json` から引き継ぐ。前は `pr`・`estimate`・`plan`・`gaps` だけを引き継いでいた（[ADR-0014](../adr/0014-issue-estimate.md) 決めたこと 11 の 3・[ADR-0017](../adr/0017-process-definitions.md) 決めたこと 10・[ADR-0061](../adr/0061-knowledge-factory.md) 決めたこと 2）。

- 除くのは command が書く `commit` と、`HEAD` が同じ間だけ引き継ぐ `review_request`（[2026-11-20-report-carries-review-request.md](2026-11-20-report-carries-review-request.md)）。
- 引き継ぐキーは `report.json` の型から数える。キーを足しても、並べ直さずに引き継ぐ。
- 渡したキーは丸ごと置き換える。配列のキーは空の配列を渡すと取り下げになり、次の打ち直しでも空のまま（`gaps` と同じ形）。`risk` は `{"one_way": false}` で置き換える。
- 引き継いだキーは名前を1行で出す。担当が、消したつもりのキーが残っていることに気づけるようにする。
- 同じ課題の `andon issue report` と `andon issue review-request` は、前の報告を読んでから書くまでを課題ごとの flock で1つずつにする。引き継ぐキーが増えると、並べて打ったときに、後に書いた側が古い報告のキーで先に書いた側を上書きする。
- 前の `report.json` が読めなければ、引き継ぐはずのキー（`observation` を除く）を全部渡すまで断る（前の `pr`・`estimate`・`plan`・`gaps` を全部渡すまで断っていた形を、全部のキーに広げた）。`observation` は観察の課題のほかに書く形が無いので求めない。

捨てた案:

- **消えるキーがあれば断る**: PR の URL だけを足したい打ち直しのたびに、`--data` に全部を渡すよう求めることになる。忘れて消える出来事は止まるが、手間は今と同じに残る。
- **消えたキーを1行で知らせるだけ**: 担当は出力を読まずに進むことが多く、知らせても消えたまま `andon issue submit` へ進む。
