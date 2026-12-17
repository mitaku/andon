# ADR-0086 決めたこと 3 を実装する: gate は古い base で差し戻さず、影響の事実から検査の置き場の動きを外し、ruleset を戻したときの回し直しは列で待つ approve だけにする

- 日付: 2026-12-17
- 出典: ADR-0086 決めたこと 3（[adr/0086-lighter-sdlc.md](../adr/0086-lighter-sdlc.md)）
- 覆す: [2026-12-04-adr-0068-guard-lost-scope.md](2026-12-04-adr-0068-guard-lost-scope.md) のうち、`needs_human` と merge: person の `approve` も回し直すこと（一部）

gate は、PR の分かれ目より後に既定ブランチで検査の置き場が変わった PR、既定ブランチの変更が多くて読み切れない PR、PR 自身が検査の置き場を変えて既定ブランチが進んだ PR を、差し戻しの理由にしない。base の最新を求める repo でも求めない repo でも同じに判定する。gate は既定ブランチとの比べ（GitHub の compare）を読まず、記録に `base_ahead` を書かない。衝突の差し戻し、必須の検査・レビュー・印、予約と取り込み、仕組みが働く repo かを判定のたびに読むことは変えない。

`andon issue impact` は、マージで検査の置き場が変わったことを事実に載せず、通知 `impact` にも `checks_moved` を書かない。Chief of Staff の手引き `package/skills/chief-of-staff/playbooks/finish.md` の影響の表から、検査の置き場が動いたときに rebase を頼む行を消した。Chief Engineer の文書の PR は、既定ブランチで検査の置き場が変わっても `review` の間は緑を保つ。

オーナーが ruleset を戻して仕組みが働かない repo に変わったとき、dispatcher が回し直すのは、仕組みが働く repo として決めた、dispatcher が自分でマージする `approve`（merge の記録に `approved`。遅れていれば列で取り込みを待つ）だけにする。働かない repo では取り込みが打たれないので、回し直さないと PR が動かない。オーナーのマージを待つ判定（`needs_human` と merge: person の `approve`）は、gate が古い base を見なくなったので回し直しても同じ判定を出し直すだけになり、回し直さない。前のバージョンがこの 2 つに残した、ruleset を続けて読めない数も知らせない。

前のバージョンが書いたものは読めるまま残す。gate の記録の `base_ahead` と通知の `checks_moved` は schema に残し、今は書かない。記録に残る「base が古い: …」の理由は、PR のコメントと印の文に今までどおり読む。
