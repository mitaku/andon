# ADR-0091: 狙いの列を v0.0.24 で止め、使う側の気づきと定期の点検の直しだけを流す。使う側の気づきはオーナーが運び、バージョンは直しを届ける単位にする。v0.1.0 の条件を改める

- 日付: 2026-12-23
- 出典: ADR-0091（[adr/0091-use-driven-line.md](../adr/0091-use-driven-line.md)。オーナーの 2026-12-22 の Chief of Staff への返事と、2026-12-22 の入口の答えと、2026-12-22 と 12-23 の出口の答え）。次の ADR への 2026-12-23 の追記も、この記録が持つ。ADR-0075（[adr/0075-aims-until-v0-1-0.md](../adr/0075-aims-until-v0-1-0.md)）決めたこと 3・9・10・11・12・13。ADR-0090（[adr/0090-three-days-away.md](../adr/0090-three-days-away.md)）決めたこと 10・11。ADR-0073（[adr/0073-aims-for-v0-0-18-and-19.md](../adr/0073-aims-for-v0-0-18-and-19.md)）決めたこと 5・6・7。ADR-0039（[adr/0039-retro-scale-with-flow.md](../adr/0039-retro-scale-with-flow.md)）決めたこと 6・7。ADR-0047（[adr/0047-idle-slots-run-upkeep.md](../adr/0047-idle-slots-run-upkeep.md)）決めたこと 18。ADR-0080（[adr/0080-verify-keeps-weekly-check-only.md](../adr/0080-verify-keeps-weekly-check-only.md)）決めたこと 3。ADR-0035（[adr/0035-pstack-correct-and-verification-skill.md](../adr/0035-pstack-correct-and-verification-skill.md)）決めたこと 1
- 覆す: [2026-12-09-adr-0075-aims-until-v0-1-0.md](2026-12-09-adr-0075-aims-until-v0-1-0.md) のうち、v0.1.0 を切る条件の 4 と、次の狙いを 1 つずつ具体にする手順と、テーマ「次の狙い」を渡す所（一部）。[2026-12-22-adr-0090-three-days-away.md](2026-12-22-adr-0090-three-days-away.md) のうち、v0.1.0 を切る条件の 3 の「3 日とも 1 日に 1 本以上」と、v0.1.0 の中身の 4 つ目（一部）。[2026-12-08-adr-0073-aims-for-v0-0-18-and-19.md](2026-12-08-adr-0073-aims-for-v0-0-18-and-19.md) のうち、切る時機と起動の順（一部）。[2026-11-20-adr-0039-retro-scale-with-flow.md](2026-11-20-adr-0039-retro-scale-with-flow.md) のうち、Andon を開発するセルの、毎朝の回と読む期間（一部）。[2026-11-22-adr-0047-idle-slots-run-upkeep.md](2026-11-22-adr-0047-idle-slots-run-upkeep.md) と [2026-12-11-adr-0080-verify-keeps-weekly-check-only.md](2026-12-11-adr-0080-verify-keeps-weekly-check-only.md) のうち、点検のルーチンを枠が空いたときに撃つ指定（一部）。[2026-11-20-adr-0035-pstack-correct-and-verification-skill.md](2026-11-20-adr-0035-pstack-correct-and-verification-skill.md) のうち、Andon を開発するセルで、オーナーの手直しを毎朝の振り返りに任せる所（一部）
- 覆された: [2026-12-31-adr-0096-digest-arrives-every-morning.md](2026-12-31-adr-0096-digest-arrives-every-morning.md)（一部）

オーナーは、Andon を作る側から、Andon を使って別の製品を作る側に移る。Andon を開発するセルの狙いの列は、v0.0.24「オーナーが 3 日離れても回る」で止める。そのあと流すのは、使う側の気づきの直しと、定期の点検の直しだけである（オーナーが決めた）。`docs/roadmap.md` は、v0.1.0 の意味と条件と、今の流し方と、済んだ狙いと、候補を持つ 1 枚として残し、「その先」の節は消す。

使う側の気づきは、オーナーが運ぶ。Andon を開発するセルの Chief of Staff に言うか、Andon の repo に自分で issue を立てる。セルの間の口も、エージェントが外へ書く道も足さない（オーナーが決めた）。Andon を使うセルの Chief of Staff は、Andon へ委譲と仕分けられた項目を、運べる文を添えた、置いてあるオーナーの手作業にする。Andon を開発するセルの Chief of Staff は、運ばれた気づきを、kanban の `phases` の `from-use` を持つ課題にして、ほかの直しより先に流す。外の信号の受け口は続ける（オーナーが決めた）。

バージョンは、使うセルへ直しを届ける単位にする。使う側の気づきの直しが main に入ったら、狙いが済む前でも、Chief of Staff がオーナーに聞かずに切る。続きの直しが動いている間は待ち、待つのは 24 時間までにする。前のタグから 24 時間たたないうちは切らない。PR が 150 本に達したら切る線と、v0.1.0 のタグをオーナーに聞いてから打つことは変えない（オーナーが決めた）。テーマ「次の狙い」は、もう渡さない。狙いが済んだら、テーマ「3 つの決まりの見直し」を渡す。

v0.1.0 を切る条件の 4 を、「次の狙いが置いてある」から、「使う側の気づきが、直しになって使うセルに戻った」に替える。条件の 3 のうち、「マージされた PR が 3 日とも 1 日に 1 本以上ある」を、「3 日の間に 1 本以上ある」と「3 日のどの日のダイジェストも Slack に届いた」に改める（どちらもオーナーが決めた）。v0.1.0 のあとにも、狙いは置かない。

Andon を開発するセルの振り返りは、毎朝の回を週 1 回にし、読む期間を 14 日にする。25 件たまったら回すきっかけは変えない（オーナーが決めた）。週 1 回の点検 2 つからは、枠が空いたときに撃つ指定を外す。トリアージと、減らす回と、ダイジェストの周期は変えない。

番号は ADR-0091 決めたこと 1 から 19。中身・理由・捨てた案は ADR が正である。
