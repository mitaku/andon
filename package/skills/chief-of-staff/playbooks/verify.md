---
読む時: マージした変更をセルへ当てたとき（`image/apply-main.sh apply`。当てた変更に、当てたあとの確かめを証拠にする受け入れ条件があるかを見る）と、点検の課題（ルーチン `check-verify` が足した課題。タイトルが「点検: 」）の報告が届いたときと、当てた変更の機能を名指して検証の課題を切るときと、その報告が届いたときと、検証の課題か点検の課題を起動するとき（`start.md` の 1 のぶつかりの確かめから）
消す条件: 「点検の報告から直す課題を切る手と、名指しの検証の課題を足す手を、command が持つようになったら」
---

# 点検と、機能を名指す検証

セルへ当てた変更が、セルの本物で利用者と同じ道で動くかを見る定期の口は、週 1 回の点検（ルーチン `check-verify`）だけにする（ADR-0080 決めたこと 2・3）。セルへ当てるたびに、差分から機能を引いて検証の課題を切ることはしない。機能を名指して頼む検証の課題だけを、要るときに切る。手順と機能の地図は、当てた repo の検証の skill（`.claude/skills/verify-andon/`）が持つ。自分は、届いた報告から直す課題を切り、要るときに名指しの検証の課題を切るだけ。機能を自分で動かさない。

効くのは、当てた commit に `.claude/skills/verify-andon/` があるとき（Andon の repo）だけ。無ければ何もしない。ほかの案件の repo には広げない。

検証の課題（タイトルが「検証: 」）と、点検のルーチン `check-verify` が足した課題（`routine: check-verify`。タイトルが「点検: 」）は、どちらも地図の機能をセルの本物で動かすので同時に動かさない。どちらかが `doing`・`review` の間は、もう一方を起動しない（`kanban list --json | jq -r '.[] | select(.status == "doing" or .status == "review") | select((.title | startswith("検証: ")) or .routine == "check-verify") | .id'` が出れば待つ）。

## 点検の報告が届いたら

点検の課題は、成果が報告なので `<id> report` で届く。点検の担当は直さず、機能ごとの結果（動いた・動かなかった・未確認）を報告に書いている。

1. 報告の機能ごとの結果を読み、`## Next` の `to: chief-of-staff` の行を1行ずつ扱う。動かなかった機能は、直す課題に切る（`cut.md`）。製品の壊れなら製品を直す課題、道（`.claude/skills/verify-andon/scripts/journeys/` の台本）が製品の意図した変更に追いついていない食い違いなら道を直す課題にする。未確認の機能は壊れとして切らず、何が起きれば確かめられるかを、オーナーに知らせるときに添える。
2. 読んで切ったら、オーナーの go 無しで `andon issue finish <id>`。
3. **オーナーへ**: 「点検 <id> は動かなかった機能が無い」か「点検 <id> で <機能> が動かなかったので、直す課題 <id> を切った」のどちらかを返す。

## 機能を名指して切る

セルへ当てたら、当てた範囲にマージした変更のうち、Chief Engineer の文書の受け入れ条件がセルへ当てたあとの確かめを証拠にするものが無いかを見る（文書の受け入れ条件の証拠の欄と、その文書から切った課題の依頼書の完了条件で見る）。切るのは次のどちらかのときだけ。セルへ当てただけでは切らない。

- Chief Engineer の文書の受け入れ条件が、セルへ当てたあとの確かめを証拠にしていて、その変更をセルへ当てたとき。
- オーナーか自分が、当てた変更をセルの本物で確かめる要があると見たとき。

1. **動いている検証の課題があれば、後ろに並べる。** 同時に動く検証の課題は1つ。`kanban list --json | jq -r '.[] | select(.title | startswith("検証: ")) | .id'`（done でない課題）が1件でも出れば、3 で切る課題に `--after <出た id>` を付けて並べる（`queued` になり、前が done で `todo` に戻る。`cut.md`）。頼みを覚えておいて後で切ることはしない（覚えた頼みは kanban に残らず、忘れる）。
2. **名指す機能を決める。** 受け入れ条件が名指す機能と細かい機能か、地図の目次（`.claude/skills/verify-andon/features/README.md`）から、確かめたい振る舞いを動かす機能を選ぶ。差分から機能を引かない。当てた commit は `image/apply-main.sh status` の当てた commit。
3. **切る。** タイトルは「検証: <当てた commit の先頭 12 桁> の <機能の名前>」。プロファイルは、雛形の見込みで `cut.md` のプロファイルの表から選ぶ。依頼書は次の雛形で、`brief.md` の「Settings の埋め方」のとおり `andon issue create` に予約キーを渡して足す（Settings の欄は command が予約キーから書く）:

   ```
   # <id> 検証: <当てた commit の先頭 12 桁> の <機能の名前>
   解決すべき問題: セルへ <当てた commit> を当てた。名指した機能（<機能の名前>）が、セルの本物で利用者と同じ道で動くかが確かめられていない。<なぜ確かめが要るか。受け入れ条件の番号か、要ると見た理由>
   なぜ: 機能を名指して頼む検証（ADR-0080 決めたこと 2）。<出どころの文書か、オーナーの言葉>
   読む skill: .claude/skills/verify-andon/SKILL.md（worktree の中のもの。Skill tool では呼べないので、ファイルを読んで従う）
   前の検証が見た commit: <当てた commit>
   当てた commit: <当てた commit>
   機能: <機能の名前>
   細かい機能: <受け入れ条件が名指す細かい機能の名前。無ければ行ごと省く>
   レビュー: 地図を直す PR は .claude/skills/ の中なのでレベル B になり、Review: off でも gate が独立レビューを求める。地図を直すときは worker skill の §4 を Review: on と同じに通し（PR を出す前に commit して andon issue report を打ち、差分が 500 行以上と出たら反論の段、出したら andon issue review-request、届いた指摘の振り分け）、今の head のレビューが返ってから andon issue submit を打つ。地図を直さなければ PR もレビューも無い。
   完了条件: 名指した機能ごとに andon issue record の記録がある。報告の ## Report の先頭に、見た commit と機能ごとの結果（動いた・動かなかった・未確認）がある。受け入れ条件の番号を名指したなら、その番号の acceptance の行がある。地図と手順の食い違いを直したなら、その PR と、今の head を見た独立レビューがある。
   守ること: 名指した機能だけを動かし、差分から機能を引かない。前の検証が見た commit と当てた commit が同じなので、検証の skill の 1 の 3 で機能が出なくても終えず、1 の 4・5 のとおり 機能: と 細かい機能: の行のものを動かす。製品のコードを直さない（直してよいのは .claude/skills/verify-andon/ の中だけ）。エージェントを起動しない。セルの本物の kanban に書かない。地図を直さなかったときは PR が無いので、andon issue report のあと kanban review <id> で返す（andon issue submit は打たない）。

   ## Settings
   - Review: off
   - Reviewer: codex-review
   - Must fix: major
   - Review rounds: 2
   - Merge: person
   - Deliverable: report
   - Estimate: 中
   ```

   - `前の検証が見た commit:` には当てた commit と同じものを書く。見る範囲が空になるので、検証の担当は差分から機能を引かず、`機能:` の行の機能だけを動かす。`細かい機能:` の行は、検証の skill の 1 の 5 が `drive.sh` の3つ目の引数に渡す名前で、受け入れ条件が細かい機能を名指すときに書く（`機能:` の行には機能の名前だけを書く。細かい機能の名前を書くと `drive.sh` が知らない機能として断る）。
   - `Deliverable` は `report`（成果は報告で、地図を直すときだけ PR がある）。`andon issue create` に `deliverable=report` を渡す（正は `issue.yaml`。写しだけでは待つ課題に「やめになった」が付く。ADR-0066 決めたこと 4・6）。
   - `Review` は `off` のまま書く（independent-review の §1 の条件に当たらない）。地図を直す PR はレベル B なので gate がレビューを求め、担当は依頼書の `レビュー:` の行のとおり頼む。`on` に書き直さない。`Reviewer`・`Must fix`・`Review rounds` は、そのレビューと gate が読むので省かない（`must_fix` が無いと gate はオーナーへ回す）。
   - `Merge` は、委譲がこのプロジェクトのマージを任せていれば `auto`（`brief.md` の表）。地図の直しは `.claude/skills/` の中だけなので、gate の条件表で自動でマージできる側に入る。
   - 起動は `start.md` のとおり（枠〈`andon waiting list` の `slots.free`〉とぶつかりの確かめは守る）。
4. **オーナーへ**: 「検証の課題 <id>（<機能>）を切った」と知らせる。

## 検証の課題の報告が届いたら

検証の課題は、地図を直したら PR つきの `<id> review`、直さなければ `<id> report` で届く。

1. 報告の機能ごとの結果を読み、`## Next` の `to: chief-of-staff` の行を1行ずつ扱う。動かなかった機能は、直す課題に切る（`cut.md`。製品の壊れは検証の担当が直さない）。未確認の機能は壊れとして切らず、何が起きれば確かめられるかを、オーナーに知らせるときに添える。
2. 片付ける。`<id> report`（PR が無い）は、読んで切ったらオーナーの go 無しで `andon issue finish <id>`。`<id> review`（地図の直しの PR）は、gate と dispatcher が回す（`gate.md`・`finish.md`）。
