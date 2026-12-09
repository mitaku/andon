# andon の main の ruleset から「base の最新」だけを外し、必須の検査と印 andon/gate は残す

- 日付: 2026-12-08
- 出典: オーナーの発言 2026-12-08「最新じゃなくてもいいような気がするんだよね（コンフリクトしてないなら」と、同じ日にオーナーが選んだ形（base の最新だけを外し、必須の `tests`・`go`・`andon/gate` は残す）。改める決定は [ADR-0068](../adr/0068-reserve-then-update.md) 決めたこと 2・7・17 と価値の仮説 6、[ADR-0073](../adr/0073-aims-for-v0-0-18-and-19.md) 決めたこと 3 の 1 と 3 の 2 と v0.0.18 の価値の仮説 6。
- 覆す: [2026-11-27-adr-0068-reserve-then-update.md](2026-11-27-adr-0068-reserve-then-update.md) のうち、andon の main の ruleset に base の最新を求める設定を入れておくこと（一部。仕組みのコードと、両方を求める repo で働くことは生きている）。[2026-12-08-adr-0073-aims-for-v0-0-18-and-19.md](2026-12-08-adr-0073-aims-for-v0-0-18-and-19.md) のうち、base の最新と印を入れるときも外すときも一緒にすることと、遅れた PR 2 本を続けて予約してマージまで見届ける確かめ（一部）

andon の main の ruleset は、2026-12-08 から base の最新（`strict_required_status_checks_policy`）を求めない。必須の check は `tests`・`go`・`andon/gate` の 3 つのままで、Bypass list は空のまま、repo の auto-merge も有効のままである。ruleset を外したのはオーナーで、Andon は GitHub の設定を書き換えない。

きっかけは、ADR-0068 の止める条件「予約からマージまでの中央値が 30 分を超える」に当たったことである。オーナーが 2026-12-08 の 12:45Z ごろに、main より遅れた PR 4 本（#917・#912・#916・#915）を続けて予約した。列は 1 本ずつ、取り込みと取り込んだ head の検査を待って流れた。予約からマージまでは、最初の 3 本で 32 分・55 分・76 分だった。#917 の 32 分のうち 29 分 25 秒は、取り込んだ head の `tests` の job だった。

ADR-0068 決めたこと 4 のとおり、仕組み（予約を合図に dispatcher が main を取り込ませ、gate が判定し直してからマージする形）が働くのは、ruleset が base の最新と印の両方を求める repo だけである。andon の repo はこの日から働かない repo になる。コードは変えないので、次のように動く。

- dispatcher は、予約した遅れた PR に取り込みを打たない（`internal/issue/reserve.go` の `updateFront` が、働かない repo では打たずに返る）。GitHub は、必須の 3 つが今の head で通っていれば、遅れたままの PR を予約のとおりにマージする。マージは列の順を待たない。
- gate は、古い base の守りに戻る。PR の分かれ目より後に main で検査の置き場が変わったとき、main の変更が多くて読み切れないとき、PR 自身が検査の置き場を変えていて main が 1 commit でも進んだときに、`fix` で担当へ返す（`internal/gate/decide.go` の `Decide`・`internal/gate/gate.go` の `CheckPlaces`）。差し戻しで印が赤になると、予約も外れる（`internal/gate/reserve.go` の `ReserveAlive`）。ADR-0068 の事実 7 では、マージの時に遅れていた PR の大半で検査の置き場が動いていたので、遅れたまま入る PR は少ない側になる見込みである。
- 働く repo として通した判定（gate の記録に `reserve_update` がある `review` の課題）は、dispatcher が次の巡で gate を回し直す（`internal/issue/merge.go` の `guardLost`）。

上の 2 つ目と 3 つ目（gate の守りと回し直し）は、コードを変えないことから来る今の動きで、オーナーが選んだものではない。オーナーの言葉（衝突していなければ最新でなくてよい）とは向きが逆である。衝突の無い遅れで gate が差し戻すことと、Chief of Staff が衝突の無い rebase を頼むことを、どうするかはまだ決めていない。

ADR-0073 決めたこと 3 の 1 は、2 つを一緒に外すとしていた。オーナーは印を残した。印の行だけを外すと base の最新だけが残る形で、ADR-0073 が避けたのはそちらである。base の最新だけを外す形は、ADR-0068 決めたこと 17 が戻す手として書いた形と同じである。
