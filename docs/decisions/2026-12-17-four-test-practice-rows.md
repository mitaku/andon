# boot の切り離し・dispatcher の入力の作り方・手引きの字面の検査・dispatcher の検査の節の前提の作法を、表に 1 行ずつ足す

- 日付: 2026-12-17
- 出典: 作業の振り返りで拾った学び 4 件。`tests/README.md` の「検査の書き方」の表

これまでの作業で回り道が起きた検査の作法を、`tests/README.md` の「検査の書き方」の表（「決まり｜守らせるもの」）に 1 件 1 行で足す。どれも守る検査は無く、守らせるものは「無し」と書く。

決めたこと:

1. `andon boot` を検査や検証の地図の台本から切り離して打つときは、`tests/andon-boot.sh` と同じく `env -i` と一時の `HOME`・パッケージ・`ANDON_WORKSPACE` を渡す。boot が呼ぶ偽の `hc` などの台本は、`env -i` の `PATH` に `cat` などが無いので、自分の `PATH` を持たせる。手本は `.claude/skills/verify-andon/scripts/journeys/dispatcher-terminal.sh` の偽の `hc`。
2. `andon dispatcher run --project <slug>` は葉がプロジェクトのフォルダの在るかを先に確かめるので、dispatcher の `Main` の分岐を打つ入力は `--project` の値でなく `ANDON_WORKSPACE` で作る。
3. Chief of Staff の手引きの決まりを字面で固定する検査は、決まりの節の外（雛形・ほかの節・末尾・frontmatter）に足した抜け道も照らす。手本は `tests/package/52-cos-after-and-brief-names.sh` の `brief52_out`。
4. `tests/andon-dispatcher.sh` の節は前の節が残した課題や記録を前提にするので、節を消したら全体を回して確かめる。

捨てた案:

- 決まりごとに検査を足す。どれも書き方の作法で、守っているかを機械で見分ける形が無い。
- 1 を、boot の実測の作法の行（`HOME` だけを変える手順は使わない）に書き足す。実測の手順と、検査や台本から打つときの偽の道具の作り方は別の場面なので、行を分けた。
