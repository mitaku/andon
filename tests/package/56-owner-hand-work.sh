# tests/package/56-owner-hand-work.sh — tests/package.sh が名前の順に source する節。単独では走らない（pass・fail・tmp は入口が置く）。
#  56. オーナーの手作業のふるい・束・感想の問い・済んだかの確かめ・手順の正・設計が生む手作業の数（ADR-0074 決めたこと 10・12〜17。受け入れ条件 15）。
#      skill triage の判定表の 5 と「手作業のふるい」と「開いている手作業の確かめ」と decisions.json の手作業の欄、
#      skill ask-one-by-one の §1 の 1・§3 の「手作業の作り方」と「手作業が済んだと言われたら」・§5、Chief of Staff の手引き
#      cut.md・wake.md の「置いてある束を読む」・triage.md、skill worker の「オーナーにしかできない一手」、skill chief-engineer と
#      design.md §1.8 の手作業の数に、決まりがある。決めたことごとに断片の grep で見たうえで、決まりの段を丸ごと控えのハッシュと比べる
#      （同じ行や続きの行に足した抜け道も落とす）。kanban add と kanban set で手作業を作る文が 8 つのファイルの全体に無いことと、
#      「手作業」と kanban add・kanban set を同じ行に持つ行が控えの 1 行だけなことも見る。崩した写しで落ちることも確かめる。
# === 56. オーナーの手作業のふるいと束（ADR-0074） ===
hw_tsk=package/skills/triage/SKILL.md
hw_aobo=package/skills/ask-one-by-one/SKILL.md
hw_cut=package/skills/chief-of-staff/playbooks/cut.md
hw_wake=package/skills/chief-of-staff/playbooks/wake.md
hw_ttri=package/skills/chief-of-staff/playbooks/triage.md
hw_worker=package/skills/worker/SKILL.md
hw_ce=package/skills/chief-engineer/SKILL.md
hw_design=docs/design.md
# 段を切る: <ファイル> <始まりの行の頭> <終わりの行の頭>。始まりの行から、終わりの行の手前までを出す（終わりが無ければファイルの終わりまで）
hw_span() {
  awk -v s="$2" -v e="$3" 'on && index($0, e) == 1 { exit } !on && index($0, s) == 1 { on = 1 } on { print }' "$1"
}
# 1 行を切る: <ファイル> <行の頭>。頭で始まる行を全部出す
hw_line() { awk -v s="$2" 'index($0, s) == 1 { print }' "$1"; }
# ファイルごとの決まりの段。並びと中身を控えのハッシュと比べる
hw_part() { # <種類> <ファイル>
  case "$1" in
    triage)
      hw_line "$2" '| 5 | **オーナーにしかできない**'
      hw_span "$2" '- **手作業のふるい**' '- **「オーナーが PR #n をマージする」**'
      hw_span "$2" '- **開いている手作業の確かめ**' '### 閉じ方'
      hw_line "$2" '  - 手作業（5）: '
      hw_line "$2" '  - 束の行（ふるいの 3）: '
      hw_line "$2" '  - 判断も手作業も、`later` を必ず書く' ;;
    aobo)
      hw_line "$2" '  1. **オーナーにしかできないか**'
      hw_span "$2" '**手作業の作り方**' '- 判断の課題を `kanban add`'
      hw_line "$2" '  §1 の1のオーナーにしかできない手作業は'
      hw_line "$2" '- **問いの番号の無い判断の行を先に直す**'
      hw_line "$2" '- **手作業が済んだと言われたら**'
      hw_line "$2" '印 `only_owner` の手作業と、置いてある束も'
      hw_line "$2" '- オーナーが「あとで」と言ったオーナー待ちには' ;;
    cut)
      hw_line "$2" '- オーナーの判断とオーナーにしかできない手作業は'
      hw_line "$2" '   「依頼書に切る案」のオーナーの手作業' ;;
    wake)
      hw_line "$2" '- 打つコマンドは '
      hw_line "$2" '4. 下の「置いてある束を読む」をする。'
      hw_span "$2" '## 置いてある束を読む' '## 毎ターン' ;;
    ttri)
      hw_line "$2" '   手作業の `person`（`only_owner`）は'
      hw_line "$2" '   報告の `## Next` の自分宛ての行は'
      hw_line "$2" '   オーナーの課題は ask-one-by-one skill §3 と同じ形で足される' ;;
    worker)
      hw_span "$2" '- **オーナーにしかできない一手**' '- 報告・問い・`hc send` の文で' ;;
    ce)
      hw_line "$2" '7. **出口: 要点を見せ'
      hw_line "$2" '**受け入れ条件の節**'
      hw_line "$2" '**依頼書に切る案の節には' ;;
    design)
      hw_line "$2" '7. **出口: 要点を見せ'
      hw_line "$2" '**設計が生むオーナーの手作業を数えて書く**' ;;
  esac
}
hw_sum() { hw_part "$1" "$2" | sha256sum | cut -d' ' -f1; }
# 意図して決まりの段を変えたら、FAIL の行に出る値を読んでから、ここに写す（Edit ツールで直す）
declare -A hw_want=(
  [triage]=32a58e5327ee11e0f946c93a645158fd78ccb07d20f8f1b290e40e2599e97f9d
  [aobo]=9c604e15253421e454074f96c8bd9d4c3f2323994d1a0f192c6161ace0489bfe
  [cut]=40165f1854bf5f4dced3bee110434e8a76337f01c9029ff7b1dd221cf7318d6b
  [wake]=3490ab20f1162ba008b6d4da1a6b5d4eabf50fc72010fa9ec095638fe0da9733
  [ttri]=faa341eeaf75e876f3c726b6ca971ebdc05ff6c3780c3d5ee27cdbf237f8df29
  [worker]=e1c3d2092c055e0f1a808fff073cc89cdb70a38ea287529d4e098ba57b302fb2
  [ce]=42f31c5073f3758dc60216754616cc8d1b5298fb2da5def40699377741b42556
  [design]=b88944e36915d6a07a0a818007bab64cc827db1a20df0aab8e67a8e77f5b7a50
)
# 決めたことごとの断片（どのファイルに何の決まりがあるか）
hw_frag() { # <ファイル> <断片> <名前>: 無ければ名前を出す
  grep -qF -- "$2" "$1" || echo " [$3]"
}
# 消した文: kanban set の only_owner="…"・kanban add で手作業を作る文・手作業を置いておく同じ kanban set
hw_old='only_owner="|kanban add "<何をしてほしいか>"|同じ `kanban set` に `later='
# 「手作業」と kanban add・kanban set を同じ行に持つ行（今は ask-one-by-one §5 の「あとで」の 1 行。印を付ける文で、手作業を作る文でない）
hw_mixed_want=$(hw_line "$hw_aobo" '- オーナーが「あとで」と言ったオーナー待ちには')
hw_miss() { # <triage> <aobo> <cut> <wake> <ttri> <worker> <ce> <design>
  local m='' f got kinds=(triage aobo cut wake ttri worker ce design) files=("$@") i
  # 決めたこと 10: 3 つのふるい（トリアージの担当と Chief of Staff）
  m+=$(hw_frag "$1" '1. **機械で確かめられるか**: 担当の検査・当てたあとの検証・読むだけの command で確かめられるものは、オーナーへ回さない。' "10 triage のふるい 1")
  m+=$(hw_frag "$1" '3. **置いておけるか**: 下準備が要るもの（セルの作り直し・手元の部品の置き直し）と、急がないもの' "10 triage のふるい 3")
  m+=$(hw_frag "$1" 'どれにも当たらないもの（急ぐもの・後ろで課題を止めるもの・日付の決まったもの）だけを' "10 triage のどれにも当たらないもの")
  m+=$(hw_frag "$2" '1. **機械で確かめられるか**: 担当の検査・当てたあとの検証・読むだけの command で確かめられるものは、オーナーへ回さない。' "10 ask-one-by-one のふるい 1")
  m+=$(hw_frag "$3" '「手作業の作り方」の3つのふるい（機械で確かめられるか・感想か記憶を聞くものか・置いておけるか）を順に当ててから' "10 cut.md のふるい")
  m+=$(hw_frag "$5" '手作業の `person`（`only_owner`）は、triage skill §3 の「手作業のふるい」を通っているかを見る' "10 triage.md のふるい")
  # 決めたこと 12: 手作業は andon task create で作る
  m+=$(hw_frag "$2" 'andon task create "<してほしいこと>" --only-owner "<オーナーにしかできない理由>" --batch rebuild --see' "12 ask-one-by-one の束の行")
  m+=$(hw_frag "$2" 'andon task create "<してほしいこと>" --only-owner "<オーナーにしかできない理由>" --now' "12 ask-one-by-one の 1 本の手作業")
  m+=$(hw_frag "$3" '`andon task create "<してほしいこと>" --only-owner "<オーナーにしかできない理由>"` で作る' "12 cut.md の andon task create")
  m+=$(hw_frag "$1" '`apply` は `andon task create` と同じ関数で' "12 triage の apply")
  # 決めたこと 13: 束はセルを作り直したあとに呼ぶ。束でない手作業は日付が無ければ置かない
  m+=$(hw_frag "$4" '`andon task call <束> --carry <まだ image に入っていない行の番号,…>`' "13 wake.md の call")
  m+=$(hw_frag "$4" '当てた控え `/opt/andon/applied.json` の `image_commit` を使い、控えが無ければ `/opt/andon/version.json` の `commit` を使う。`andon version` の commit は当てた commit なので使わない。' "13 wake.md の image の commit")
  m+=$(hw_frag "$4" 'merge-base --is-ancestor <マージ commit> <image の元の commit>' "13 wake.md の merge-base")
  m+=$(hw_frag "$4" '"部品が古いので bin/bootstrap host-install を打つ"' "13 wake.md の host-install の行")
  m+=$(hw_frag "$2" '置いておけるのは、呼び戻す日を書けるときだけで、日付の無い「置いておく」は束に足す' "13 ask-one-by-one の日付")
  m+=$(hw_frag "$1" '束でない手作業を置いておくなら `later_until` も書く' "13 triage の later_until")
  # 決めたこと 14: 感想や記憶は選択肢つきの問い
  m+=$(hw_frag "$1" '2. **オーナーの感想か記憶を聞くものか**: 手作業にせず、`person` の判断にする。`kind` は `users`' "14 triage の問い")
  m+=$(hw_frag "$2" '2. **オーナーの感想か記憶を聞くものか**: 手作業にせず、選択肢つきの問いにする。' "14 ask-one-by-one の問い")
  m+=$(hw_frag "$2" '先頭はその問いを使う仮説が当たったときの答えにする' "14 ask-one-by-one の先頭の選択肢")
  m+=$(hw_frag "$3" '感想か記憶を聞くものは手作業にせず、`kind` が `users` の問いにする' "14 cut.md の問い")
  # 決めたこと 15: 済んだかの確かめ
  m+=$(hw_frag "$1" '依頼書の「済んだかの確かめ:」の行の command を打つ。' "15 triage の確かめ")
  m+=$(hw_frag "$2" '- **手作業が済んだと言われたら**（ADR-0074 決めたこと 13・15）: 依頼書の「済んだかの確かめ:」の command を打ってから閉じる。' "15 ask-one-by-one の確かめ")
  m+=$(hw_frag "$5" 'その行の確かめの command を自分でも打って済んでいるのを見てから、`andon task close` で済みにする' "15 triage.md の確かめ")
  # 決めたこと 16: 手順は写さず正を指す
  m+=$(hw_frag "$1" '手作業には、手順を写さず、手順の正を `steps` に書く。' "16 triage の手順の正")
  m+=$(hw_frag "$2" '`--steps` には手順を写さず、手順の正' "16 ask-one-by-one の手順の正")
  m+=$(hw_frag "$6" '手順そのものは写さない。手順の正（`docs/operate.md` の節・検証の地図の手作業の項・ADR の受け入れ条件の番号）' "16 worker の手順の正")
  # 決めたこと 17: 設計が生む手作業の数
  m+=$(hw_frag "$7" '節の末尾に「この設計が生むオーナーの手作業は N 個」と数を書き、出口の要点にも同じ数を載せる。' "17 chief-engineer の数")
  m+=$(hw_frag "$7" 'オーナーが見ると書くときは、いつ見るか（セルを作り直したあとに束で見るか、いつでも見られるか）も書く。' "17 chief-engineer の manual")
  m+=$(hw_frag "$8" '**設計が生むオーナーの手作業を数えて書く**（[ADR-0074](adr/0074-owner-hand-work-batched.md) 決めたこと 17。' "17 design.md §1.8")
  # 決まりの段を丸ごと控えと比べる
  for i in "${!kinds[@]}"; do
    f=${files[$i]}
    got=$(hw_sum "${kinds[$i]}" "$f")
    [ "$got" = "${hw_want[${kinds[$i]}]}" ] || m+=" [${kinds[$i]} の決まりの段が控えと違う。意図した変更なら控えを $got に]"
  done
  # 消した文が 8 つのファイルの全体に無い
  got=$(grep -nE -- "$hw_old" "$@" || true)
  [ -z "$got" ] || m+=" [kanban add・kanban set で手作業を作る文が残る: $got]"
  # 「手作業」と kanban add・kanban set を同じ行に持つ行は控えの 1 行だけ
  got=$(cat -- "$@" | grep -E 'kanban (add|set)' | grep -F '手作業' || true)
  [ "$got" = "$hw_mixed_want" ] || m+=" [手作業と kanban add・kanban set を同じ行に持つ行が控えと違う]"
  echo "$m"
}
hw_real=("$hw_tsk" "$hw_aobo" "$hw_cut" "$hw_wake" "$hw_ttri" "$hw_worker" "$hw_ce" "$hw_design")
[ -n "$hw_mixed_want" ] || fail "ADR-0074 A15: ask-one-by-one §5 の「あとで」の行が無い（控えの行を読めない）"
hw=$(hw_miss "${hw_real[@]}")
[ -z "$hw" ] && pass "ADR-0074 A15: skill と手引きに、手作業のふるい・束・感想の問い・済んだかの確かめ・手順の正・手作業の数の決まりがあり、kanban add と kanban set で手作業を作る文が無い" \
  || fail "ADR-0074 A15: 手作業の決まり:$hw"
# 自分の確かめ: 崩した写しで落ちる。写しを作るたびに、書き換えが効いたことを先に見る
hw_broken() { # <名前> <写すファイルの番号（0 から）> <sed の式> <落ちる理由の断片>
  local name=$1 idx=$2 f copy=("${hw_real[@]}") got
  f="$tmp/hw56-$name.md"
  sed "$3" "${hw_real[$idx]}" >"$f"
  if cmp -s "$f" "${hw_real[$idx]}"; then fail "56 の自分の確かめ $name: 写しが書き換わっていない"; return; fi
  copy[$idx]=$f
  got=$(hw_miss "${copy[@]}")
  if grep -qF -- "$4" <<<"$got"; then pass "56 の自分の確かめ $name: 崩した写しで落ちる"; else fail "56 の自分の確かめ $name: 崩した写しで落ちない（$got）"; fi
}
# 同じ行に抜け道を足す（ふるいの 1 に例外の句）
hw_broken same-line 0 's/、オーナーへ回さない。自分で確かめて/、オーナーへ回さない（急ぐときは回してよい）。自分で確かめて/' 'triage の決まりの段が控えと違う'
# 続きの行に抜け道を足す（手作業の作り方の段に行を足す）
hw_broken next-line 1 '/^- `--check` には、済んだかを確かめる/a\- 急ぐときは確かめを書かなくてよい。' 'aobo の決まりの段が控えと違う'
# ふるいの 2 を消す
hw_broken drop-q 0 '/^  2\. \*\*オーナーの感想か記憶を聞くものか\*\*/d' '14 triage の問い'
# 古い作り方を戻す（cut.md の手作業の文を kanban add と kanban set に戻す）
hw_broken old-cut 2 's/`andon task create "<してほしいこと>" --only-owner "<オーナーにしかできない理由>"` で作る/`kanban add "<何をしてほしいか>" --brief -` のあと `kanban set <id> who=person only_owner="<オーナーにしかできない理由>"` で作る/' 'kanban add・kanban set で手作業を作る文が残る'
# 別の所に手作業を kanban set で作る文を足す（段の外。消した文の形でない言い方）
hw_broken mixed 4 '$a\手作業は `kanban set <id> who=person` でも作ってよい。' '手作業と kanban add・kanban set を同じ行に持つ行が控えと違う'
# 束を呼ぶ段を消す
hw_broken drop-call 3 '/^6\. `andon task call <束>/d' '13 wake.md の call'
# 設計の手作業の数を消す
hw_broken drop-count 6 's/節の末尾に「この設計が生むオーナーの手作業は N 個」と数を書き、出口の要点にも同じ数を載せる。//' '17 chief-engineer の数'
# 消した文の検査が当たる場合: 古い文の写しで 3 行とも当たる
printf '%s\n' '手作業は `kanban add "<何をしてほしいか>" --brief -`（依頼書に期限の目安）のあと、' \
  '`kanban set <id> who=person only_owner="<オーナーにしかできない理由>"` で印を付ける' \
  '置いておくなら同じ `kanban set` に `later="<理由>"` を足す（印の無い手作業は呼ぶ）。' >"$tmp/hw56-old.md"
[ "$(grep -cE -- "$hw_old" "$tmp/hw56-old.md")" = 3 ] \
  && pass "ADR-0074 A15: kanban add・kanban set で手作業を作る文の検査は、古い文の写しで 3 行とも当たる" \
  || fail "ADR-0074 A15: kanban add・kanban set で手作業を作る文の検査が古い文の写しに当たらない"
