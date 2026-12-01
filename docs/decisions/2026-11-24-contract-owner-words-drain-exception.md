# Chief of Staff の最後の返事から言い直させる語を探すことを、「機械は Markdown を読まない」の5つ目の例外にする

- 日付: 2026-11-24
- 出典: オーナーの決定（2026-11-24）。Chief of Staff が返事に作業の中の呼び名（灯り・レベル C・地図など）を使い、オーナーが分かりにくい語だと言い直したことが別々のセッションで 2 回あった。文の決まり（`package/writing.md`）だけでは繰り返しを止められなかった。
- 覆す: 無し。contract.md §0 の原則 1 の例外を 4 つから 5 つにする（4 つ目は [2026-11-22-digest-reads-decision-lines.md](2026-11-22-digest-reads-decision-lines.md)）。

Chief of Staff のターンが終わるときの Stop フック（`andon dispatcher drain`）は、入力の最後の返事（`last_assistant_message`）から、オーナーへはふだんの言葉で言う語を探す。返事の文を読むことになるので、contract.md §0 の原則 1 の例外に 5 つ目として足す（`docs/contract.md` の §0 と §9 の `Stop` の行に書いてある）。

- 読むのは語を探すためだけで、判定には使わない。見つけたら言い換えを `<owner-words>` で渡して言い直させるだけで、控えや通知の判定には使わない。
- 語の一覧は `internal/dispatcher/drain.go` の表。用語集（`package/skills/glossary/SKILL.md`）の「オーナーへはふだんの言葉で言う語」の表の写しで、実行時に用語集の Markdown は読まない。表と写しの一致は `internal/dispatcher/drain_words_test.go` と `tests/package/08-writing.sh` が見る。
- コードの囲みの中は見ない。1 つの turn（`session_id`・`prompt_id`）に 1 回だけ止め、`prompt_id` の無い入力では続きの turn で探さない。控えの lock が取れないときも言い換えだけは渡し、turn を控えに書けないときは止めない。
- これ以上は広げない。例外は 5 つで止め、新しく足さない。

捨てた案:

- 語の一覧を用語集の Markdown から実行時に読む案。例外が「Markdown を読む」ことに広がるので捨てた。
- 文の決まりだけで続ける案。2 回とも効かなかったので捨てた。

引き受けたリスク:

- 返事を書く前に止める手段は無い。最初の返事は既にオーナーに見えていて、言い直しの返事が 1 つ増える。
- 識別子やオーナー自身の言葉の引用でも 1 回止める。一覧に無い新しい呼び名では止まらない（見つけたら表と写しに 1 行ずつ足す）。
