# tests/package/56-owner-hand-work.sh — tests/package.sh が名前の順に source する節。単独では走らない（pass・fail・tmp は入口が置く）。
#  56. オーナーの手作業のふるい・束・感想の問い・済んだかの確かめ・手順の正・設計が生む手作業の数（ADR-0074 決めたこと 10・12〜17。受け入れ条件 15）。
#      skill triage の判定表の 5 と「手作業のふるい」と「開いている手作業の確かめ」と decisions.json の手作業の欄、
#      skill ask-one-by-one の §1 の 1・§3 の「手作業の作り方」と「手作業が済んだと言われたら」・§5、Chief of Staff の手引き
#      cut.md・wake.md の「置いてある束を読む」・triage.md、skill worker の「オーナーにしかできない一手」、skill chief-engineer と
#      design.md §1.8 の手作業の数に、決まりがある。決めたことごとに断片の grep で見たうえで、決まりを持つ節の全体を控えのハッシュと
#      比べる（同じ行・続きの行・同じ節の別の箇条に足した抜け道も落とす）。節の外に足した抜け道は、kanban add と kanban set で手作業を
#      作る文（who=person と only_owner= の組・kanban add の古い文・同じ kanban set の later）が 8 つのファイルと package/skills の全体に
#      無いことと、only_owner= を持つ行・who=person を持つ行・「手作業」と kanban add・kanban set を同じ行に持つ行・worker skill の
#      to: person を持つ行が控えの行だけなことで見る。崩した写しで落ちることも確かめる。
#      節を意図して変えたら、FAIL の行に出る値を、意図した変更かを読んでから hw_want に写す（Edit ツールで直す）。
# === 56. オーナーの手作業のふるいと束（ADR-0074） ===
hw_tsk=package/skills/triage/SKILL.md
hw_aobo=package/skills/ask-one-by-one/SKILL.md
hw_cut=package/skills/chief-of-staff/playbooks/cut.md
hw_wake=package/skills/chief-of-staff/playbooks/wake.md
hw_ttri=package/skills/chief-of-staff/playbooks/triage.md
hw_worker=package/skills/worker/SKILL.md
hw_ce=package/skills/chief-engineer/SKILL.md
hw_design=docs/design.md
# 節を切る: <ファイル> <始まりの行の頭> [<終わりの行の頭>]。始まりの行から、終わりの行の手前までを出す（終わりを渡さなければファイルの終わりまで）
hw_span() {
  awk -v s="$2" -v e="${3:-}" 'on && e != "" && index($0, e) == 1 { exit } !on && index($0, s) == 1 { on = 1 } on { print }' "$1"
}
# 1 行を切る: <ファイル> <行の頭>。頭で始まる行を全部出す
hw_line() { awk -v s="$2" 'index($0, s) == 1 { print }' "$1"; }
# ファイルごとの、決まりを持つ節。並びと中身を控えのハッシュと比べる
hw_part() { # <種類> <ファイル>
  case "$1" in
    triage) hw_span "$2" '## 3. ' '## 5. ' ;;                      # 判定表と種類ごとの決まり（§3）と decisions.json（§4）
    aobo)
      hw_span "$2" '## 1. ' '## 2. '                                 # 間引く（オーナーにしかできないか）
      hw_span "$2" '## 3. ' '## 4. '                                 # 手作業の作り方・手作業が済んだと言われたら
      hw_span "$2" '## 5. ' ;;                                       # 置いてあるもの・「あとで」
    cut)
      hw_span "$2" '## 切り方' '## Chief Engineer の文書を受けたら'
      hw_span "$2" '## Chief Engineer の文書を受けたら' '## 観察の課題の報告を受けたら' ;;
    wake) cat -- "$2" ;;                                              # 手引きの全体（置いてある束を読む・打つコマンド）
    ttri) cat -- "$2" ;;                                              # 手引きの全体（ふるいを見る・確かめてから済みにする）
    worker) hw_span "$2" '## 2. ' '### 日報' ;;                       # 工程の節（オーナーにしかできない一手）
    ce)
      hw_line "$2" '7. **出口: 要点を見せ'
      hw_span "$2" '## 文書の形' '## 渡し方' ;;                      # 受け入れ条件の節・依頼書に切る案の節
    design) hw_span "$2" '### 1.8 ' '### 1.9 ' ;;
  esac
}
hw_sum() { hw_part "$1" "$2" | sha256sum | cut -d' ' -f1; }
# 意図して節を変えたら、FAIL の行に出る値を読んでから、ここに写す（Edit ツールで直す）
declare -A hw_want=(
  [triage]=7aac11820e0776d3cb8615e3653ca8f2e910665d8a8846d0aaee291fba6e9d01
  [aobo]=6101c595cb0e6b5492d6dd1e9664e5e0f8188ac2150e519d851584c3ad16dcb7
  [cut]=7cf4828746e302316dd4998f72d770f39abb9654fb1814dafd2ec54b0f3e10f9
  [wake]=e6d41c30986e65a28e0c3b23a016374e64a8dee746b8407219a4c383bfa6b2be
  [ttri]=75e1521345ebdc6438ec1a2295165a4d5f72c696a877d7d1b292491359f85ae2
  [worker]=2ba1ee581dd201574924c30e56514d8b309740587a95a4c5afe87f33b4bad91c
  [ce]=3c731d45468ef800b9560c5a0c8caae3578b4698b94a037876d12a16b059e86d
  [design]=2e959ad5ae44798b6e727d00ecd4669a7cc5520dcb28c5a31ca3b8f0fbe741a2
)
# 決めたことごとの断片（どのファイルに何の決まりがあるか）
hw_frag() { # <ファイル> <断片> <名前>: 無ければ名前を出す
  grep -qF -- "$2" "$1" || echo " [$3]"
}
# 消した文: kanban set の who=person と only_owner= の組・kanban add で手作業を作る文・手作業を置いておく同じ kanban set
hw_old='who=person only_owner=|kanban add "<何をしてほしいか>"|同じ `kanban set` に `later='
# 控えの行: only_owner= を持つ行（ask-one-by-one §3 の、問いの番号の無い行を印で直す 1 行。今ある課題の直しで、手作業を作る文でない）と、
# 「手作業」と kanban add・kanban set を同じ行に持つ行（その 1 行と、§5 の「あとで」の 1 行。印を付ける文）
hw_assign_want=$(hw_line "$hw_aobo" '- **問いの番号の無い判断の行を先に直す**')
hw_mixed_want=$(printf '%s\n' "$hw_assign_want" "$(hw_line "$hw_aobo" '- オーナーが「あとで」と言ったオーナー待ちには')")
# who=person を持つ行の控え（ask-one-by-one §3 の、判断の課題を kanban add と kanban set で作らないと言う 1 行）
hw_who_want=$(hw_line "$hw_aobo" '- 判断の課題を `kanban add` と `kanban set <id> who=person` で作らない。')
# worker skill の to: person を持つ行の控え（§2 のオーナーにしかできない一手と、観察の課題の 1 行）
hw_person_want=$(printf '%s\n' "$(hw_line "$hw_worker" '- **オーナーにしかできない一手**')" "$(hw_line "$hw_worker" '- **直さない・課題を切らない・出所へ書き戻さない**')")
# 行の控えと比べる文の置き場: 渡した 8 つのファイル（写しの回は写し）と、package/skills の下のほかの .md の全部
hw_corpus() {
  local f r skip
  printf '%s\n' "$@"
  while IFS= read -r f; do
    skip=
    for r in "${hw_real[@]}"; do [ "$f" != "$r" ] || skip=1; done
    [ -n "$skip" ] || printf '%s\n' "$f"
  done < <(find package/skills -name '*.md' -type f | LC_ALL=C sort)
}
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
  m+=$(hw_frag "$2" 'andon task create "<してほしいこと>" --only-owner "<オーナーにしかできない理由>" --batch rebuild [--see]' "12 ask-one-by-one の束の行")
  m+=$(hw_frag "$2" 'andon task create "<してほしいこと>" --only-owner "<オーナーにしかできない理由>" --now' "12 ask-one-by-one の 1 本の手作業")
  m+=$(hw_frag "$3" '`andon task create "<してほしいこと>" --only-owner "<オーナーにしかできない理由>"` で作る' "12 cut.md の andon task create")
  m+=$(hw_frag "$1" '`apply` は `andon task create` と同じ関数で' "12 triage の apply")
  # 決めたこと 13: 束はセルを作り直したあとに呼ぶ。束でない手作業は日付が無ければ置かない
  m+=$(hw_frag "$4" '`andon task call <束の id> --carry <まだ image に入っていない行の番号,…>`' "13 wake.md の call")
  m+=$(hw_frag "$4" '当てた控え `/opt/andon/applied.json` があれば、その `image_commit` だけを使う。控えがあるのに値が16進の字でない（`unknown` など）ときは、`/opt/andon/version.json` へ戻らない' "13 wake.md の image の commit")
  m+=$(hw_frag "$4" '控えが無いときだけ、`/opt/andon/version.json` の `commit` を末尾の `-dirty` を落として使う。`andon version` の commit は当てた commit なので使わない。' "13 wake.md の控えが無いとき")
  m+=$(hw_frag "$4" 'URL の owner と repo で Andon の repo の PR かを決める。' "13 wake.md の Andon の repo の見分け")
  m+=$(hw_frag "$4" '`report.json` が読めないか、key の 2 つ目の欄が課題の id でないときは、確かめられない行とする。' "13 wake.md の読めない出どころ")
  m+=$(hw_frag "$1" '下準備が要る行は、それが要る変更の PR の URL を `question` の文に入れる' "13 triage の下準備の PR")
  m+=$(hw_frag "$4" 'merge-base --is-ancestor <マージ commit> <image の元の commit>' "13 wake.md の merge-base")
  m+=$(hw_frag "$4" '確かめられない行は持ち越さず、見られる行と同じに呼び' "13 wake.md の確かめられない行")
  m+=$(hw_frag "$4" 'その課題の `library/report.json` の `pr` を使う' "13 wake.md の課題の出どころ")
  m+=$(hw_frag "$4" '"部品が古いので bin/bootstrap host-install を打つ"' "13 wake.md の host-install の行")
  m+=$(hw_frag "$4" '短い方の長さで頭をそろえて比べる' "13 wake.md の commit の長さ")
  m+=$(hw_frag "$2" '置いておけるのは、呼び戻す日を書けるときだけで、日付の無い「置いておく」は束に足す' "13 ask-one-by-one の日付")
  m+=$(hw_frag "$2" '後ろで待つ課題があれば、束に移さず（元を閉じると後ろの課題が動き出す）' "13 ask-one-by-one の後ろで待つ課題")
  m+=$(hw_frag "$1" '束でない手作業を置いておくなら `later_until` も書く' "13 triage の later_until")
  # 決めたこと 14: 感想や記憶は選択肢つきの問い
  m+=$(hw_frag "$1" '2. **オーナーの感想か記憶を聞くものか**: 手作業にせず、`person` の判断にする。`kind` は `users`' "14 triage の問い")
  m+=$(hw_frag "$2" '2. **オーナーの感想か記憶を聞くものか**: 手作業にせず、選択肢つきの問いにする。' "14 ask-one-by-one の問い")
  m+=$(hw_frag "$2" '先頭はその問いを使う仮説が当たったときの答えにする' "14 ask-one-by-one の先頭の選択肢")
  m+=$(hw_frag "$3" '感想か記憶を聞くものは手作業にせず、`kind` が `users` の問いにする' "14 cut.md の問い")
  # 決めたこと 15: 済んだかの確かめ（読むだけの command だけを打つ）
  m+=$(hw_frag "$1" '依頼書の「済んだかの確かめ:」の行の command を打つ（読むだけの command でなければ打たず' "15 triage の確かめ")
  m+=$(hw_frag "$2" '- **手作業が済んだと言われたら**（ADR-0074 決めたこと 13・15）: 依頼書の「済んだかの確かめ:」の command を打ってから閉じる。' "15 ask-one-by-one の確かめ")
  m+=$(hw_frag "$2" '読むだけの command でない（書く・閉じる・消す command か、`;`・`&&`・`|`・`$(`・`>` を含む command）なら打たず' "15 ask-one-by-one の読むだけ")
  m+=$(hw_frag "$5" 'その行の確かめの command を自分でも打って済んでいるのを見てから、`andon task close` で済みにする' "15 triage.md の確かめ")
  # 決めたこと 16: 手順は写さず正を指す
  m+=$(hw_frag "$1" '手作業には、手順を写さず、手順の正を `steps` に書く。' "16 triage の手順の正")
  m+=$(hw_frag "$2" '`--steps` には手順を写さず、手順の正' "16 ask-one-by-one の手順の正")
  m+=$(hw_frag "$6" '手順そのものは写さない。手順の正（`docs/operate.md` の節・検証の地図の、オーナーが見る細かい機能・ADR の受け入れ条件の番号）' "16 worker の手順の正")
  # 決めたこと 17: 設計が生む手作業の数
  m+=$(hw_frag "$7" '節の末尾に「この設計が生むオーナーの手作業は N 個」と数を書き、出口の要点にも同じ数を載せる。' "17 chief-engineer の数")
  m+=$(hw_frag "$7" 'オーナーが見ると書くときは、いつ見るか（セルを作り直したあとに束で見るか、いつでも見られるか）も書く。' "17 chief-engineer の manual")
  m+=$(hw_frag "$8" '**設計が生むオーナーの手作業を数えて書く**（[ADR-0074](adr/0074-owner-hand-work-batched.md) 決めたこと 17。' "17 design.md §1.8")
  # 決まりを持つ節を丸ごと控えと比べる
  for i in "${!kinds[@]}"; do
    f=${files[$i]}
    got=$(hw_sum "${kinds[$i]}" "$f")
    [ "$got" = "${hw_want[${kinds[$i]}]}" ] || m+=" [${kinds[$i]} の決まりを持つ節が控えと違う。意図した変更なら控えを $got に]"
  done
  # 消した文が 8 つのファイルと package/skills の全体に無い
  local corpus=()
  mapfile -t corpus < <(hw_corpus "$@")
  [ "${#corpus[@]}" -gt "$#" ] || m+=" [package/skills の下の .md を読めない]"
  got=$(grep -nE -- "$hw_old" "${corpus[@]}" || true)
  [ -z "$got" ] || m+=" [kanban add・kanban set で手作業を作る文が残る: $got]"
  # only_owner= を持つ行は控えの 1 行だけ（節の外・ほかの skill に印で作る文を足しても落とす）
  got=$(cat -- "${corpus[@]}" | grep -F 'only_owner=' || true)
  [ "$got" = "$hw_assign_want" ] || m+=" [only_owner= を持つ行が控えと違う]"
  # who=person を持つ行は控えの 1 行だけ（「手作業」の語を書かずに kanban set でオーナーの課題を作る文も落とす）
  got=$(cat -- "${corpus[@]}" | grep -F 'who=person' || true)
  [ "$got" = "$hw_who_want" ] || m+=" [who=person を持つ行が控えと違う]"
  # 「手作業」と kanban add・kanban set を同じ行に持つ行は控えの 2 行だけ
  got=$(cat -- "${corpus[@]}" | grep -E 'kanban (add|set)' | grep -F '手作業' || true)
  [ "$got" = "$hw_mixed_want" ] || m+=" [手作業と kanban add・kanban set を同じ行に持つ行が控えと違う]"
  # worker skill の to: person を持つ行は控えの 2 行だけ（§3 などに手順を写せと足しても落とす）
  got=$(grep -F 'to: person' "$6" || true)
  [ "$got" = "$hw_person_want" ] || m+=" [worker skill の to: person を持つ行が控えと違う]"
  echo "$m"
}
hw_real=("$hw_tsk" "$hw_aobo" "$hw_cut" "$hw_wake" "$hw_ttri" "$hw_worker" "$hw_ce" "$hw_design")
[ -n "$hw_assign_want" ] || fail "ADR-0074 A15: ask-one-by-one §3 の問いの番号の無い行を直す行が無い（控えの行を読めない）"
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
hw_broken same-line 0 's/、オーナーへ回さない。自分で確かめて/、オーナーへ回さない（急ぐときは回してよい）。自分で確かめて/' 'triage の決まりを持つ節が控えと違う'
# 続きの行に抜け道を足す（手作業の作り方に行を足す）
hw_broken next-line 1 '/^- `--check` には、済んだかを確かめる/a\- 急ぐときは確かめを書かなくてよい。' 'aobo の決まりを持つ節が控えと違う'
# 同じ節の別の箇条に、手順を写してよいと足す（決めたこと 16 の逆）
hw_broken other-bullet 1 '/^- 判断の課題を `kanban add`/a\- 手順の正がまだ無いときは、`--steps` に手順をそのまま写してよい。' 'aobo の決まりを持つ節が控えと違う'
# decisions.json の節に、感想を手作業にしてよいと足す（決めたこと 14 の逆）
hw_broken triage-s4 0 '/^  - 束の行（ふるいの 3）: /a\  - 感想を聞く手作業は `person` の手作業（`only_owner`）にしてよい。' 'triage の決まりを持つ節が控えと違う'
# 手引き triage.md の続きの行に、確かめの無い手作業を通してよいと足す
hw_broken ttri-next 4 '/^   手作業の `person`（`only_owner`）は/a\   ただし `check` が無いだけなら戻さずに当てる。' 'ttri の決まりを持つ節が控えと違う'
# cut.md の続きの行に、ふるいを飛ばしてよいと足す
hw_broken cut-next 2 '/^- オーナーの判断とオーナーにしかできない手作業は/a\  急ぐときは、ふるいを当てずに `--now` で作ってよい。' 'cut の決まりを持つ節が控えと違う'
# wake.md のどこかに、kanban add と kanban set で作る文を足す
hw_broken wake-any 3 '$a\- 急ぐときは `kanban add` のあと `kanban set <id> who=person only_owner=<理由>` で作る。' 'kanban add・kanban set で手作業を作る文が残る'
# ふるいの 2 を消す
hw_broken drop-q 0 '/^  2\. \*\*オーナーの感想か記憶を聞くものか\*\*/d' '14 triage の問い'
# 古い作り方を戻す（cut.md の手作業の文を kanban add と kanban set に戻す）
hw_broken old-cut 2 's/`andon task create "<してほしいこと>" --only-owner "<オーナーにしかできない理由>"` で作る/`kanban add "<何をしてほしいか>" --brief -` のあと `kanban set <id> who=person only_owner="<オーナーにしかできない理由>"` で作る/' 'kanban add・kanban set で手作業を作る文が残る'
# 節の外（triage skill の §5 の末尾）に、消した作り方を 2 行に割って足す。who=person を書かない形でも only_owner= の行で落ちる
hw_broken split-old 0 '$a\オーナーにしかできないものは、次の 2 手で作ってよい:\n`kanban add "<してほしいこと>" --brief -` のあと `kanban set <id> only_owner=<理由>`' 'only_owner= を持つ行が控えと違う'
# 節の外に、手作業を kanban set で作る文を足す（消した文の形でも only_owner= でもない言い方）
hw_broken mixed 0 '$a\手作業は `kanban set <id> who=person` でも作ってよい。' '手作業と kanban add・kanban set を同じ行に持つ行が控えと違う'
# 束を呼ぶ段を消す
hw_broken drop-call 3 '/^6\. `andon task call <束の id>/d' '13 wake.md の call'
# ほかの節に、「手作業」の語も only_owner= も書かずに kanban add と kanban set でオーナーの課題を作る文を足す
hw_broken who-s4 1 '/^## 4\. /a\- オーナーにしかできない一手は `kanban add "<一手>" --brief -` のあと `kanban set <id> who=person` で置く。' 'who=person を持つ行が控えと違う'
# triage skill の末尾に、作り方を 2 行に割って足す
hw_broken who-split 0 '$a\手作業は次で作ってよい:\n`kanban add` のあと `kanban set <id> who=person` を打つ。' 'who=person を持つ行が控えと違う'
# worker skill の §3 に、to: person の行へ手順を写せと足す（§2 の節の外）
hw_broken person-s3 5 '/^## 3\. /a\- to: person の行には手順を全部写す。' 'worker skill の to: person を持つ行が控えと違う'
# 戻り先の誤り: applied.json の値が読めないときに version.json へ戻す
hw_broken wake-fallback 3 's/控えがあるのに値が16進の字でない（`unknown` など）ときは、`\/opt\/andon\/version.json` へ戻らない/控えが無いか値が16進の字でなければ `\/opt\/andon\/version.json` へ戻る/' '13 wake.md の image の commit'
# 設計の手作業の数を消す
hw_broken drop-count 6 's/節の末尾に「この設計が生むオーナーの手作業は N 個」と数を書き、出口の要点にも同じ数を載せる。//' '17 chief-engineer の数'
# 消した文の検査が当たる場合: 古い文の写しで 3 行とも当たる
printf '%s\n' '手作業は `kanban add "<何をしてほしいか>" --brief -`（依頼書に期限の目安）のあと、' \
  '`kanban set <id> who=person only_owner="<オーナーにしかできない理由>"` で印を付ける' \
  '置いておくなら同じ `kanban set` に `later="<理由>"` を足す（印の無い手作業は呼ぶ）。' >"$tmp/hw56-old.md"
[ "$(grep -cE -- "$hw_old" "$tmp/hw56-old.md")" = 3 ] \
  && pass "ADR-0074 A15: kanban add・kanban set で手作業を作る文の検査は、古い文の写しで 3 行とも当たる" \
  || fail "ADR-0074 A15: kanban add・kanban set で手作業を作る文の検査が古い文の写しに当たらない"
