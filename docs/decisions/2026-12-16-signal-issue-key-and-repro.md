# 信号から切る課題は andon issue create --signal で信号の key を links に書き、依頼書に「再現:」の行を求める

- 日付: 2026-12-16
- 出典: オーナーの答え 2026-12-16（繰り返す誤りを、文やレビューより上の段で止める候補のうち、最初にする 5 個を順に流す）。package/skills/chief-of-staff/playbooks/cut.md の「`signal` の通知を受けたら」の 2

main の CI が赤くなった信号から直す課題を切るとき、手引きは課題の `links` に信号の `key` を書けと言うだけで、command は何も求めなかった。信号から切った課題 3 件を数えると、`links` に `key` があったのは 0 件、直す前に失敗を期待して撮った記録（`andon issue record --expect fail`）があったのも 0 件だった。トリアージと振り返りは `links` の `url` か `key` で信号と課題を結ぶので、github-ci の `url` が run ごとに変わると結べない。

決めたこと:

1. `andon issue create` に `--signal <key>` と `--link <url>`（何度でも）を足す。`--signal` の `key` は信号の記録（contract.md §15）で引き、無ければ何も足さずに断る。あれば、課題の `links` に信号の `url`・`key`・`--link` の URL をこの順で書く。
2. `--signal` の課題は依頼書（`--brief`）が要り、依頼書に `--expect fail` を書いた「再現:」の行（失敗を再現する command と、直す前の木で撮る失敗を期待する記録）が無ければ断る。雛形の置き字のままの行は数えない。同じ `key` を `links` に持つ done でない課題があるとき（同じ通知が2度届いた）と、依頼書がほかの信号も指すときも断る。依頼書の型には `playbooks/brief.md` の「信号の課題の雛形」を足す。
3. `--signal` を渡さずに、依頼書が `active: true`・`weight: now` の信号の `url` か `key`（前後に英数字・`_`・`-` が続かないもの）を含んでいれば、何も足さずに断る（`key` の書き忘れ）。`later` の信号か `active` でない信号だけを指す依頼書、信号を指さない依頼書、依頼書の無い課題は今までどおり足す。信号の記録が無ければ何も見ず、読めなければ理由を1行出して今までどおり足す（信号でない課題の切り方を、記録の壊れで止めない）。
4. verify-andon に、直す前の commit で機能が動かないことを `--expect fail` で撮る形を足す。担当は直す前の木で `andon issue record <id> --expect fail -- <command>`、直したあとの木で `andon issue record <id> -- <command>` を撮る。

知っていて受け入れたこと: 信号の課題の依頼書に、記録の今の `url` より古い run の URL だけを書き、`key` を書かなければ、照合は当たらず課題が足される。同じ repo の run の URL で当てると、過去の run を証拠に書く信号でない課題（揺れを調べる課題など）まで断るため、当てない。

捨てた案:

- 信号の記録に、届けたのにどの課題の `links` にも無い `now` の信号があるとき、`--signal` の無い create を全部断る。信号と関係の無い課題まで止まり、信号でない課題の切り方を変える。
- `kanban add` に同じ確かめを入れる。`kanban add` は信号の記録を知らない低い段の command で、Chief of Staff が課題を足す入口は `andon issue create` である。
