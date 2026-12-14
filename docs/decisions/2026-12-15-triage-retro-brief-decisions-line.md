# トリアージと振り返りの `apply` が足す担当の課題の依頼書にも、`andon issue create` と同じ「決定の記録:」の行を足す

- 日付: 2026-12-15
- 出典: 振り返りが拾った残りの道。[2026-12-12-brief-decisions-line.md](2026-12-12-brief-decisions-line.md) が「届かない所」に挙げた2つの道で、トリアージが足した課題の担当が、決定の記録を足すかで迷った。

担当の課題を足す3つの道（`andon issue create`・`andon triage apply` の fix と bundle・`andon retro apply` の直す課題）は、同じ1つの文（`internal/ledger` の `DecisionsLine`）と同じ照らし方（repo の checkout の origin の既定の branch が `docs/decisions/` のフォルダを持つか）で、依頼書に「決定の記録:」の行を足す。文と照らし方の正は `internal/ledger` の1か所で、3つの道はそれを呼ぶ。

置く所は Settings の写しの前である。トリアージは守ることと事実の行の下に置く。束ねた依頼が行を写していても、依頼の段落からは除き、末尾に1つだけ置く。振り返りは根拠の節（セルの中の記録で、PR に写さない）の前に置き、根拠と読ませない。同じ行を写した依頼書には2つ目を足さない。Chief of Staff の手引き（`package/skills/chief-of-staff/playbooks/brief.md`）もこの3つの道を書く。

足さない課題も3つの道で揃える。Chief Engineer とレビュアーのプロファイルの課題と、オーナーの課題（判断の person・手作業の person・「Andon へ伝えるか」の課題）には足さない。checkout が読めなければ、理由の1行を出し、足さずに課題を足す。トリアージと振り返りの1行は、足したあとに出し、足した課題の番号と写す所（トリアージは Settings の前、振り返りは根拠の節の前）を名指す。

照らす git は、origin が応答しなければ 60 秒で諦める。トリアージと振り返りの `apply` は鍵を持ったまま照らすので、鍵を持ったまま止まらないためである。資格情報を端末で聞かない。clone の置き場が git の repo でなければ、親の repo を照らさずに読めないとする。理由の1行には、clone の置き場の絶対パスでなく「<repo> の clone」と書く。

`andon retro apply --dry-run` が出す依頼書には、この行は載らない。行は課題を足す所で足す。

2026-12-12 の決定の「届かない所」のうち、この2つの道はこの決定で届く。検証の地図の行は今までどおり3つの道のどれも足さない。
