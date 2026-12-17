# ADR-0037: Chief Engineer が自分で決める範囲を広げる

- 日付: 2026-11-20
- 出典: ADR-0037（[adr/0037-chief-engineer-autonomy.md](../adr/0037-chief-engineer-autonomy.md)。Chief Engineer の課題。オーナーが対話の中で決めた。元はオーナーの発言 2026-11-20「もう少しCE中心で模索してほしい」「もちろん不明点や相談はオーナーとすべきですが、プロダクトのためにCEの自律性を高めたい」）
- 覆された: [2026-12-09-adr-0077-decisions-name-their-guards.md](2026-12-09-adr-0077-decisions-name-their-guards.md)（一部。決めたこと 3 のうち、索引の列を増やさないとした所だけ）
- 覆された: [2026-12-17-ce-alternatives-only-when-structure-splits.md](2026-12-17-ce-alternatives-only-when-structure-splits.md)（一部。決めたこと 5 のうち、外向きの面・不可逆な設計でないテーマにも構造の違う案を 2 つ以上作るとした所だけ）

Chief Engineer は、案を作り込んでからオーナーへ持っていく。オーナーと話すのは入口と出口の 2 回にする。入口では言い直しと前提を 1 問で確かめ、続けて範囲を聞く。そのあと Chief Engineer は 1 人で案を広く探り、測り、反論を走らせ、文書を最後まで書く。出口では要点を見せ、残った決定を 1 問ずつ聞き、最後の確かめを取る。オーナーに聞くのは 7 種の決定だけにする。目的と範囲、利用者に見える挙動と好み、外への約束とお金、戻せないこと、オーナーの関わり方と安全の網、オーナーが前に決めたことの覆し、事実で決まらない不明点である。それ以外の作り方の決定と、どちらとも読める決定は、Chief Engineer が決める。文書の「決めたこと」の各行に、オーナーが決めたか Chief Engineer が決めたかを書く。印の無い過去の決定は、オーナーが決めたものとして扱う。Chief of Staff は文書を課題に切るとき、7 種に当たる決定が Chief Engineer の印で書かれていないかを見る。案件ごとに広さを変える設定、最後の確かめを省くこと、Chief Engineer がテーマを自分で立てることは入れない。

この決定は、[2026-11-20-ce-recommend-own-best.md](2026-11-20-ce-recommend-own-best.md) の「Chief Engineer が自分で決める範囲は変えない」を改める。推奨の立て方の 4 点は変えない。
