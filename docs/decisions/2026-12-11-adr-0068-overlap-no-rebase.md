# ファイルが重なるだけの PR には、base の最新を求めない repo でも取り直しを頼まない

- 日付: 2026-12-11
- 出典: オーナーの答え 2026-12-11。問いは「main の ruleset から base の最新を外したあと、main より遅れた PR を取り直させるのを、検査の置き場が動いたときだけにしてよいか」で、オーナーは推奨案「検査の置き場が動いたときだけ取り直す。gate の守りは残し、ファイルが重なるだけの PR には取り直しを頼まない形に手引きを直す」を選んだ。改める決定は [ADR-0068](../adr/0068-reserve-then-update.md) 決めたこと 5 の「働かない repo では、gate の守りも手引きの表も今のままにする」のうち、手引きの表の `overlap` だけの行。
- 覆す: [2026-11-27-adr-0068-reserve-then-update.md](2026-11-27-adr-0068-reserve-then-update.md) のうち、仕組みが働かない repo で、Chief of Staff の手引きの影響の表を今のままにすること（一部。`overlap` だけの行だけ）
- 覆された（一部。gate の古い base の守りを変えないことと、検査の置き場が動いたときに取り直しを頼むこと）: [2026-12-16-adr-0086-lighter-sdlc.md](2026-12-16-adr-0086-lighter-sdlc.md)

Chief of Staff は、マージのあとの影響で、ファイルが重なるだけ（衝突しない）の `review` の課題に rebase を頼まない。仕組みが働く repo か（`reserve_update`）によらない。取り直しを頼むのは、ぶつかるときと、`review` の課題で検査の置き場が動いたとき（`checks_moved`）だけである。手引きは `package/skills/chief-of-staff/playbooks/finish.md` のマージのあとの影響の表。

gate の古い base の守り（`internal/gate/decide.go` の `Decide`・`internal/gate/gate.go` の `CheckPlaces`）は変えない。PR の分かれ目より後に main で検査の置き場が変わったとき、main の変更が多くて読み切れないとき、PR 自身が検査の置き場を変えていて main が進んだときは、今までどおり担当へ返す。

受け入れる危険: 検査の置き場でないファイル（同じ Go のファイルなど）を、2 本の PR が衝突なしに別々に変え、それぞれ古い base の checks のまま入ると、main の検査が落ちうる。前は、重なるだけの PR への取り直しの依頼がこれを拾っていた。落ちたら、main の検査を直す課題を切る。

[2026-12-08-adr-0068-main-ruleset-drops-strict.md](2026-12-08-adr-0068-main-ruleset-drops-strict.md) が「まだ決めていない」とした、Chief of Staff が衝突の無い rebase を頼むことは、この決定で答えが出た。gate が衝突の無い遅れで差し戻すことは、検査の置き場が動いたときだけなので、変えない。
