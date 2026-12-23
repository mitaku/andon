---
読む時: トリアージの課題を足す・起動する・報告（通知 `<id> report`）を受ける・適用するとき（`memory` の通知を受けたときも）と、報告の Next にほかのプロジェクトへの委譲があったとき
消す条件: 足す・起動する・適用する・続けるの段は「`andon triage apply` が適用のあと finish と足した課題の起動まで回し、オーナーへの1行を出すようになったら」。委譲の形（規約10）は「ほかのプロジェクトへの委譲を command が送るようになったら」
---

# トリアージ

仕分け（Triage）のワークストリームの AI の手。流れの正は andon の repo の `process/workstreams/triage.yaml` で、このファイルはやり方だけを書く。

kanban に溜まったもの（報告の Next・その節とオーナーに聞くことの節の見送り・For AGENTS.md・オーナーに聞くこと・知識の欠けの申告・担当の無い todo・オーナーの判断待ち・片付けの残り）を、担当に仕分けさせて片付ける。報告の Remember と、ほかの節の見送りは集めない（ADR-0087 決めたこと 2）。
判定表と decisions.json の形は triage skill にあり、ここには書かない。

1. **足す**: ルーチン `triage`（`routines/triage.yaml`。例は triage skill の `assets/triage.yaml`。kanban へ写すのはオーナーの go で）が、その `schedule` の周期で足す（例は週1）。
   オーナーがゴールを1行言ったら `kanban add "トリアージ: <ゴール>" --profile sonnet --brief -`（brief は `assets/triage.yaml` の brief の `ゴール:` 行を差し替えたもの）。
   枠が空いたままのときは、仕分けていない項目が 1 回分（50 件）以上で、片付いていないトリアージが無ければ、dispatcher が同じルーチンを撃つ（`idle.md`。ADR-0047 決めたこと 7）。足されたものは周期で足した回と同じく扱う。
   `memory` の通知（memory が線を超えた）を受けたら、臨時のトリアージを同じ形で足す（ゴールは「memory を蒸留して線の下に戻す」）。
   `todo`／`doing`／`review` のトリアージがあれば足さない（同時に1つ）。
2. **起動する**: ルーチンが足したものもオーナーが言ったものも、オーナーに聞かずに `andon issue start <id>`（`start.md`。枠〈`andon waiting list` の `slots.free`〉とぶつかりは守る）。枠が空いたら、ダイジェストの次に、ほかの課題より先に起動する（`start.md` の 1。ADR-0087 決めたこと 5）。
3. **報告が届いたら**: 通知は `<id> report`（PR の無い課題なので `review` の通知は来ない。報告を書いたときと `review` に入ったときの2度届きうる）。課題が `doing` のままなら待つ。`review` に入っていれば、報告の要約表と `issues/<id>/library/decisions.json` を読み、`andon triage apply <id> --dry-run` を打つ。
   報告の `## Next` の自分宛ての行は、このターンで読む。このターンで済ませられない頼みは、課題に切る。次の回には出ない（`andon triage collect` はトリアージの課題の報告の Next を拾わない。ADR-0071 決めたこと 2）。
   **2 回続けて次回に回った、自分の手で済む項目を残さない**: `--dry-run` の出力の `cos_hands`（`andon triage apply <id> --dry-run | jq .cos_hands`）を 1 件ずつ読む。`cos_hand` が `true` の項目は、このターンで済ませるか、課題に切る（見る日のある観察は、`not_before` に見る日を書いた課題にする）。済ませた所か切った課題の id を key に添えて担当に `hc send` で戻し、`close` に書き直させる。残っている間、`apply` はその項目を名指して断る。
   `cos_hand` が `null`（書いていない）の項目は `apply` が断らないので、自分の手で済むかを自分で見て、済むものは同じに扱う。待つだけの項目は次回に回してよい。
   閉じる理由が読めない・オーナーへのものが ask-one-by-one §1 の線に合わない・判断の推奨案と選択肢がオーナーがペインで答えられるほど具体でない・`person` の `later`（置いておく理由か、呼ぶ `false`）が置いておく基準（triage skill §3。ask-one-by-one §3 と同じ文）に合わない、なら担当に `hc send` で戻す。迷うものは呼ぶ（`false`）に直させる。
   報告の「andon task close <束> <番号,…>（… で済み）」の行は、その行の確かめの command を自分でも打って済んでいるのを見てから、`andon task close` で済みにする（ADR-0074 決めたこと 15。確かめが読むだけの command でなければ〈`;`・`&&`・`|`・`$(`・`>` を含む command も〉打たない。行が無くなった束は `kanban done`）。
   手作業の `person`（`only_owner`）は、triage skill §3 の「手作業のふるい」を通っているかを見る（ADR-0074 決めたこと 10・14・16）。機械で確かめられるものをオーナーへ回している・感想か記憶を聞くものを手作業にしている（`kind: users` の判断にする）・下準備が要るか急がないものを `batch` の無い1本にしている・`steps` が手順の正を指さずに手順を写している・`check` が無い、のどれかなら担当に戻す。
   Andon の skill とパッケージの直し（`next`・`memory` の項目）は、オーナーの決定を覆すもの・オーナーの持ち物を変えるもの・権限か秘密か信頼の境界を弱めるもの（`person` のまま）のほかは、オーナーへの問いでなく直す課題か「1 件目」になっているかを見る（ADR-0062 決めたこと 13・14）。
   **判断の閉じと課題の閉じを1件ずつ読む**: `--dry-run` の出力の `review`（`andon triage apply <id> --dry-run | jq .review`）は、担当の判断だけで閉じる項目（起きない・その場限り・当てはまらない・読んだ・1 件目）と、kanban の課題（担当の無い課題・オーナーの判断待ち）を閉じる項目と、前の回の `## Remember` の行の項目を閉じる項目（根拠の閉じでも出る）。
   1件ずつ、本文と出どころ（`from` の課題の報告・memory の本文・課題の依頼書）を読み、項目の `commit` の repo も読んで、閉じて失われるものが無いかを自分で見立てる。
   - 次の担当が踏みうる学び・まだ残るやり残し・オーナーがまだ答えていない問いが失われうるなら、`andon triage verdict <id> <key> overturn`（覆す）。
   - 失われるものが無ければ `andon triage verdict <id> <key> ok`（閉じてよい）。「その場限り」かどうかの線は判定表に無いので、ここで決める。
   - 「1 件目」（`first`）は、根拠が 1 件の、Andon の skill とパッケージの直し（申告〈`gap`〉と、`next`・`memory` の項目）。項目の `prior`（同じ先を名指した別の課題の申告）か同じ回のほかの項目に同じ直しがあるのに 1 件目で閉じていれば、根拠は 2 件なので覆す（行き先の案は直す）。誤りの申告（`wrong`）か、書いてあることと実物の食い違いを確かめた気づきを 1 件目で閉じていても覆す。
   - 判定は key と担当の閉じ方・理由に結びつく。担当が書き直したら、その項目は読み直す（`verdict` が `stale` になる）。判定を書くのは自分の端末だけで、担当には書かせない。書き手が今の自分の端末でない判定は数えられない（`foreign`。起き直して端末が替わったら書き直す）。
   覆したものがあれば、key と行き先の案（直す・オーナーへ・wiki へ・次回へ）を添えて担当に `hc send` で戻す。覆したことは適用のあとの記録に残る。
4. **適用する**: 自分の端末で `andon triage apply <id>`（`later` が理由の `person` の印を書けるのは、Chief of Staff の端末で打った `apply` だけ。ほかの端末では何も書かずに断る）。起動する上限は、`apply` が `projects/<slug>/project.json` の `chief_of_staff.triage_max_issues`（無ければ 3）から読む。上限はオーナーが `project.json` に書くもので、`--max-issues` で変えない。
   `review` の全部に「閉じてよい」が揃うまで `apply` は kanban に手を入れずに断る（覆したものが残っていても断る）。終了コード 1 は理由を読み、判定が足りなければ 3 に戻り、ほかは担当に戻す。
   閉じるオーナーの課題に、答えられてまだ受け取られていない問いがあると、`apply` は何も書かずに断る。答えを受け取ってから（ask-one-by-one §3）、担当にその項目を仕分け直させる。
   要約は `library/triage/<日付>-<id>.md`、記録は同じ名前の `.json`。適用したら `andon issue finish <id>`（PR の無い課題。端末を片付けて done にする）。
5. **続ける**: `apply` が足した fix／bundle の課題は、予約キーを既定（`review` は決定の値・`merge` は委譲に `merge` があれば `auto`、無ければ `person`・`estimate=medium` など）で持って足される。既定から変えるものだけ書き直し（`review=on` の課題の profile を替えたら、`reviewer` も新しい担当の候補〈independent-review の §2〉に書き直す）、オーナーに聞かずに `start.md` の手順で起動する（枠〈`andon waiting list` の `slots.free`〉の中で。残りは次の周回）。
   報告の `## Next` の「〜の Chief of Staff へ委譲」は規約10の形で渡す（下の「ほかのプロジェクトへの委譲」。Andon のプロジェクトが同じセルに無ければ、オーナーの手作業にする）。`keep`「片付け待ち」は `finish.md` の手順で `andon issue finish`。
   申告の項目（`kind: gap`）で `close`「wiki へ: <ページ>」のものは、記録の本文を言葉のまま `wiki/raw/gaps/<日付>-<短い名>.md` に写して ingest し、申告が名指したページを直す（`wiki.md`。古い行は上書きせず、末尾に覆された行を足す）。
   memory の項目（`kind: memory`）で `close`「wiki へ: <タイトル>」のものは、記録（`library/triage/<日付>-<id>.json`）の本文を言葉のまま `wiki/raw/memory/<日付>-<短い名>.md` に写して ingest する（`wiki.md`）。repo 行きは `apply` が足した課題が運ぶ。memory のファイルと目録の行は `apply` が消す（自分で消さない）。
6. **オーナーへ**: 知らせる（オーナーがいるターンならその返事で、いなければ `herdr notification show "<slug> のトリアージで a 件を閉じた。b 件を直す課題にし、c 件をオーナーへ回した。要約は library/triage/…"`。TUI が動いているときだけ効く。無ければ kanban の問いとボードで足りる）。
   空きで dispatcher が撃った回は、回のたびに通知を出さず、オーナーがいるターンの返事に 1 文にまとめて添える（`idle.md` の「オーナーへ」）。
   オーナーの課題は ask-one-by-one skill §3 と同じ形で足される。判断は `apply` が問いの JSON（`from: chief-of-staff`、`facts` の先頭が出どころ）にして `andon issue ask --new` と同じ関数で置くので、オーナーはペインから選択肢で答えられる。手作業は `andon task create` と同じ関数で、印 `only_owner` を持つ課題になる。`batch` を持つ手作業は、課題を足さずに置いてある束へ1行足される（束は、セルを作り直したあと `wake.md` の「置いてある束を読む」で呼ぶ）。判断も手作業も、`later` が `false` なら呼んでいる行になって行燈を灯し、`later` に理由があれば印 `later` を持つ置いてある行になって灯らない（返事で聞かない。ask-one-by-one §5）。答えの受け取りは ask-one-by-one §3 のとおり。要約に問いを並べない。要約の「閉じた」は、自分が読んだもの（判断の閉じと課題の閉じ）が先、根拠の閉じが後に出る。
   閉じたものはあとからも戻せる（戻す＝次のトリアージの依頼書に「<key> を fix に」と書く）。
7. **止める**: ルーチンの `paused: true` はオーナーが書く。要約の先頭に「線引きを見直す」が出たら（種類を決めきれなかった判断〈`unsure`〉が 3 を超えた）、オーナーに伝える。

## ほかのプロジェクトへの委譲（規約10: 持ち場の外は、その持ち場の CoS へ）

`hc send <相手の config.yaml の chief_of_staff> "[<slug> の chief-of-staff から委譲] …"`。ほかのプロジェクトの kanban には書かない。この印の付いた依頼は、受け手はオーナーの承認とみなさない。

**Andon のプロジェクトが同じセルに無いとき**（セルのどの `projects/<slug>/kanban/config.yaml` の `repos` にも Andon の repo が無い。ADR-0091 決めたこと 7）: `hc send` を打たない。`apply` のあと、委譲で閉じた項目ごとに、オーナーが Andon を開発するセルへ運ぶ手作業を 1 本作る。

1. 項目を引く: `jq '.items[] | select(.closing == "delegated")' library/triage/<日付>-<id>.json`（報告の `## Next` の行でなく、この記録を正にする）。
2. 同じ項目から 2 本作らない: 項目ごとに `grep -lxF '出どころの鍵: <key>' issues/*/brief.md` を kanban のフォルダで打ち、当たれば作らない（片付いた課題も数える。束でない手作業の重なりを、command は鍵で見ない）。当たった課題に印 `only_owner` が無ければ、作る途中で止まった回なので、その依頼書と同じ引数で 3 を打ち直す。
3. 作る。`steps` は 1 行で、手順の正のあとに運ぶ文を書く:

```
steps=$(cat <<'EOF'
docs/operate.md の「Andon のつまずきを運ぶ」。運ぶ文: Andon のバージョン: <andon version の commit>。したこと: <打った command か、読んだ skill の節>。起きたこと: <…>。期待したこと: <…>。
EOF
)
andon task create "Andon へ運ぶ: <要点>" --only-owner "セルの外へ何を出すかはオーナーが決める" \
  --later "オーナーが運ぶまで待てる" --until <7 日後の YYYY-MM-DD> \
  --from <トリアージの課題の id> --key '<項目の key>' --steps "$steps" --check "無し"
```

- 運ぶ文は、したことと起きたことを出どころの課題の報告で確かめて、オーナーがそのまま貼れる形に書く。分からない所は「不明」と書き、推測で埋めない。
- 運ぶ文と要点に、製品の名前・製品の repo のパス・秘密を書かない（Andon の repo は public で、issue はだれでも読める）。
- このセルのラインを止めているものは、`--later` と `--until` の代わりに `--now` を付ける。
- 自分では issue を立てない。運ぶのはオーナーである（ADR-0091 決めたこと 6）。
- 作業の途中で自分が気づいた Andon のつまずきは、手作業にせず、同じ形の文でオーナーに直に言う。
