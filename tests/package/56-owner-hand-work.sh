# tests/package/56-owner-hand-work.sh — tests/package.sh が名前の順に source する節。単独では走らない（pass・fail・tmp は入口が置く）。
#  56. オーナーの手作業のふるい・束・感想の問い・済んだかの確かめ・手順の正・設計が生む手作業の数（ADR-0074 決めたこと 10・12〜17。受け入れ条件 15）。
#      skill triage の判定表の 5 と「手作業のふるい」と「開いている手作業の確かめ」と decisions.json の手作業の欄、
#      skill ask-one-by-one の §1 の 1・§3 の「手作業の作り方」と「手作業を見せるとき」と「手作業が済んだと言われたら」・§5、Chief of Staff の手引き
#      cut.md・wake.md の「置いてある束を読む」・triage.md、skill worker の「オーナーにしかできない一手」、skill chief-engineer と
#      design.md §1.8 の手作業の数に、決まりがある。決めたことごとに決めた文の断片を grep で見る（決めた文を消す・変える・戻す写しを落とす）。
#      足した抜け道は、kanban add と kanban set で手作業を作る文（who=person と only_owner= の組・kanban add の古い文・同じ kanban set の
#      later）が 8 つのファイルと package/skills の全体に無いことと、only_owner= を持つ行・who=person を持つ行・「手作業」と kanban add・
#      kanban set を同じ行に持つ行・worker skill の to: person を持つ行が控えの行だけなことで見る。崩した写しで落ちることも確かめる。
#      決まりを持つ節の全体はハッシュの控えと比べない。前は比べていたが、wake.md と triage.md の全体や worker skill §2 のような広い節を
#      変えるたびに控えを写し直し、並べて走る PR が控えの行でぶつかった。決めた文の外の行や箇条に足した抜け道は、字面の検査で見ず、レビューで見る。
# === 56. オーナーの手作業のふるいと束（ADR-0074） ===
hw_tsk=package/skills/triage/SKILL.md
hw_aobo=package/skills/ask-one-by-one/SKILL.md
hw_cut=package/skills/chief-of-staff/playbooks/cut.md
hw_wake=package/skills/chief-of-staff/playbooks/wake.md
hw_ttri=package/skills/chief-of-staff/playbooks/triage.md
hw_worker=package/skills/worker/SKILL.md
hw_ce=package/skills/chief-engineer/SKILL.md
hw_design=docs/design.md
# 1 行を切る: <ファイル> <行の頭>。頭で始まる行を全部出す
hw_line() { awk -v s="$2" 'index($0, s) == 1 { print }' "$1"; }
# 決めたことごとの断片（どのファイルに何の決まりがあるか）
# 断片のすぐ後ろ（断片の終わりから、その次の「。」まで）に、例外や許しの句を足した写しも落とす（断片のすぐ後ろに
# 「ただし急ぐときは回してよい。」を足すと、断片は残る）。見るのは断片のすぐ後ろの文だけで、同じ行の離れた所の言葉では落ちない。
# 句の並びの外の言い方（「期限が近いものは回す。」など）は見ず、レビューで見る。断片を注釈で包む写しは、注釈の頭で落とす。
hw_except='ただし|急ぐ|もよい|してよい|でよい|なくてよい|構わない|差し支え|省|飛ば|不要'
hw_frag() { # <ファイル> <断片> <名前>: 無ければ名前を出す
  local lines l rest
  lines=$(grep -F -- "$2" "$1") || { echo " [$3]"; return; }
  while IFS= read -r l; do
    case "${l#"${l%%[![:space:]]*}"}" in '<!--'*) echo " [$3 の行が注釈の中にある]"; return ;; esac
    rest=${l#*"$2"}
    rest=${rest%%。*}
    if grep -qE -- "$hw_except" <<<"$rest"; then echo " [$3 の行に例外か許しの句がある]"; return; fi
  done <<<"$lines"
}
# 消した文: kanban set の who=person と only_owner= の組・kanban add で手作業を作る文・手作業を置いておく同じ kanban set
hw_old='who=person only_owner=|kanban add "<何をしてほしいか>"|同じ `kanban set` に `later='
# 控えの行: only_owner= を持つ行（ask-one-by-one §3 の、問いの番号の無い行を印で直す 1 行。今ある課題の直しで、手作業を作る文でない）と、
# 「手作業」と kanban add・kanban set を同じ行に持つ行（その 1 行と、§5 の「あとで」の 1 行。印を付ける文）
# 控えの行は決めた文で、skill のファイルから切り出さない（切り出すと自分と自分を比べ、行を消しても句を足しても通る）。
# 行の間には空の行を置き（別々の行を変える2つの PR がこのファイルでぶつからないように）、使うときは空の行を除く。
hw_wants=$(cat <<'MD'
- **問いの番号の無い判断の行を先に直す**: `andon waiting list` を読むたびに、問いの番号の無い判断の行（問いも印も無いオーナーの課題）を先に直す。判断なら `andon issue ask <id> -` で問いを置き、手作業なら `kanban set <id> only_owner="<理由>"` で印を足して直す（今ある課題の直しで、手作業を新しく作るのは上の「手作業の作り方」）。

- オーナーが「あとで」と言ったオーナー待ちには、`kanban set <id> later="<オーナーの言葉>（オーナー <YYYY-MM-DD>）"` を書く。日を言われたら `later_until=<その日の前の日>` も足す。束でない手作業は、日を言われなければ印を書かない（日付の無い「置いておく」は束に足す）。後ろで待つ課題（その手作業を `after` に持つ課題）が無ければ、同じしてほしいことで束に1行足し（`andon task create … --batch rebuild --from <元の id>`）、元の課題を `kanban done` で閉じる。後ろで待つ課題があれば、束に移さず（元を閉じると後ろの課題が動き出す）、日付が無いと置いておけないことをオーナーに1文で返す。置いておけるのは、オーナーの課題か、`todo`・`queued` の課題だけ。マージの依頼と、動いている担当の課題の問いは置いておけない（印を書いても呼ぶ）ので、オーナーにそう1文で返す。

- 判断の課題を `kanban add` と `kanban set <id> who=person` で作らない。問いを置く手順が抜けると、オーナーはペインから答えられない。今あるオーナーの課題に問いを置くときだけ `andon issue ask <id> -` を打つ。

- **オーナーにしかできない一手**（実機・オーナーの目視・外のサービスの画面・オーナーの感想か記憶）を `to: person` の行に書くときは、してほしいことに加えて、手順の正と、済んだかの確かめを同じ行に書く（ADR-0074 決めたこと 10・14〜16）。トリアージと Chief of Staff は、この行からオーナーの課題か束の行か問いを作る。

- **直さない・課題を切らない・出所へ書き戻さない**。結果が `miss`・`unknown` でも、次（戻す・直す・諦める）はオーナーが Chief Engineer と決める。気づいたことは報告の `## Next` に `to: person` で1行ずつ。
MD
)
hw_wants=$(grep -v '^$' <<<"$hw_wants")
hw_assign_want=$(sed -n 1p <<<"$hw_wants")
hw_mixed_want=$(sed -n 1,2p <<<"$hw_wants")
# who=person を持つ行の控え（ask-one-by-one §3 の、判断の課題を kanban add と kanban set で作らないと言う 1 行）
hw_who_want=$(sed -n 3p <<<"$hw_wants")
# worker skill の to: person を持つ行の控え（§2 のオーナーにしかできない一手と、観察の課題の 1 行）
hw_person_want=$(sed -n 4,5p <<<"$hw_wants")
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
  local m='' got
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
  # 決めたこと 16 の補い: 呼んで見せるときは、手順の正から引いた手順と確かめに使うものを返事に載せる（指し先だけでは手を動かせない）
  m+=$(hw_frag "$2" '行ごとに、依頼書の「手順の正:」が指す所（`docs/operate.md` の節・検証の地図の細かい機能・ADR の受け入れ条件）を呼ぶターンに開いて読み、その行の手順と、確かめに使うもの（開くファイル・見る画面・打つ 1 行・見る細かい機能の名前と中身）を返事に載せる。' "16 ask-one-by-one の見せ方")

  m+=$(hw_frag "$2" '読んで引いた手順は返事に載せるだけで、依頼書と `--steps` には写さない' "16 ask-one-by-one の引いた手順を写さない")

  m+=$(hw_frag "$4" '行ごとに手順の正を開いて読み、その行の手順と、確かめに使うもの（開くファイル・見る画面・打つ 1 行・見る細かい機能の名前と中身）を返事に載せる。手順の正の指し先だけを並べない。' "16 wake.md の見せ方")
  # 決めたこと 17: 設計が生む手作業の数
  m+=$(hw_frag "$7" '節の末尾に「この設計が生むオーナーの手作業は N 個」と数を書き、出口の要点にも同じ数を載せる。' "17 chief-engineer の数")

  m+=$(hw_frag "$7" 'オーナーが見ると書くときは、いつ見るか（セルを作り直したあとに束で見るか、いつでも見られるか）も書く。' "17 chief-engineer の manual")

  m+=$(hw_frag "$8" '**設計が生むオーナーの手作業を数えて書く**（[ADR-0074](adr/0074-owner-hand-work-batched.md) 決めたこと 17。' "17 design.md §1.8")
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
# 決めた文の中に例外の句を差し込む（ふるいの 1）
hw_broken same-line 0 's/、オーナーへ回さない。自分で確かめて/、オーナーへ回さない（急ぐときは回してよい）。自分で確かめて/' '10 triage のふるい 1'
# 決めた文の断片のすぐ後ろに例外の句を足す（断片は残る）
hw_broken after-frag 0 's/、オーナーへ回さない。自分で確かめて/、オーナーへ回さない。ただし急ぐときは回してよい。自分で確かめて/' '10 triage のふるい 1 の行に例外か許しの句がある'
hw_broken ttri-after 4 's/`andon task close` で済みにする/`andon task close` で済みにする（急ぐときは打たずに済みにしてよい）/' '15 triage.md の確かめ の行に例外か許しの句がある'
hw_broken aobo-skip 1 's/の command を打ってから閉じる。/の command を打ってから閉じる。確かめの command は省ける。/' '15 ask-one-by-one の確かめ の行に例外か許しの句がある'
hw_broken comment 0 '/^ *1\. \*\*機械で確かめられるか\*\*/s/^\( *\)/\1<!-- 古い文: /' '10 triage のふるい 1 の行が注釈の中にある'
# 控えの行（決めた文）を消す・行末に句を足す
hw_broken who-gone 1 '/^- 判断の課題を `kanban add` と `kanban set <id> who=person` で作らない。/d' 'who=person を持つ行が控えと違う'
hw_broken who-tail 1 '/^- 判断の課題を `kanban add` と `kanban set <id> who=person` で作らない。/s/$/急ぎの判断は、問いを置かずに kanban set で印を付けるだけで足りる。/' 'who=person を持つ行が控えと違う'
hw_broken later-tail 1 '/^- オーナーが「あとで」と言ったオーナー待ちには/s/$/束でない手作業も、日付が無いまま置いておく。/' '手作業と kanban add・kanban set を同じ行に持つ行が控えと違う'
hw_broken obs-gone 5 '/^- \*\*直さない・課題を切らない・出所へ書き戻さない\*\*/d' 'worker skill の to: person を持つ行が控えと違う'
hw_broken obs-tail 5 '/^- \*\*直さない・課題を切らない・出所へ書き戻さない\*\*/s/$/手順は to: person の行に全部写す。/' 'worker skill の to: person を持つ行が控えと違う'
# 決めた文を変える（済んだかの確かめを打たずに閉じてよい形へ）
hw_broken check-word 1 's/依頼書の「済んだかの確かめ:」の command を打ってから閉じる。/依頼書の「済んだかの確かめ:」の command は打たずに閉じてよい。/' '15 ask-one-by-one の確かめ'
# 決めた文を変える（手順を写してよい形へ。決めたこと 16 の逆）
hw_broken steps-word 0 's/手作業には、手順を写さず、手順の正を `steps` に書く。/手作業には、手順を `steps` に写す。/' '16 triage の手順の正'
# 決めた文を変える（感想を手作業にしてよい形へ。決めたこと 14 の逆）
hw_broken feel-word 2 's/感想か記憶を聞くものは手作業にせず、`kind` が `users` の問いにする/感想か記憶を聞くものも手作業にしてよい/' '14 cut.md の問い'
# 決めた文を消す（確かめてから済みにする文）
hw_broken ttri-word 4 's/その行の確かめの command を自分でも打って済んでいるのを見てから、`andon task close` で済みにする/`andon task close` で済みにする/' '15 triage.md の確かめ'
# 決めた文を変える（ふるいを当てずに作る形へ）
hw_broken cut-word 2 's/「手作業の作り方」の3つのふるい（機械で確かめられるか・感想か記憶を聞くものか・置いておけるか）を順に当ててから/ふるいを当てずに/' '10 cut.md のふるい'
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
# 束を見せるとき、手順の正の指し先だけを並べる形へ戻す（根拠の出来事の形）
hw_broken wake-show 3 's/行ごとに手順の正を開いて読み、その行の手順と、確かめに使うもの（開くファイル・見る画面・打つ 1 行・見る細かい機能の名前と中身）を返事に載せる。手順の正の指し先だけを並べない。/行ごとに手順の正の指し先を並べる。/' '16 wake.md の見せ方'
hw_broken aobo-show 1 's/を呼ぶターンに開いて読み、その行の手順と、確かめに使うもの（開くファイル・見る画面・打つ 1 行・見る細かい機能の名前と中身）を返事に載せる。/を返事に並べる。/' '16 ask-one-by-one の見せ方'
# 見せる段の後ろに、読むのを飛ばしてよい句を足す
hw_broken aobo-show-skip 1 's/見る細かい機能の名前と中身）を返事に載せる。手順の正の指し先/見る細かい機能の名前と中身）を返事に載せる。行が多ければ読むのは飛ばしてよい。手順の正の指し先/' '16 ask-one-by-one の見せ方 の行に例外か許しの句がある'
# 引いた手順を依頼書に写す形へ
hw_broken aobo-show-copy 1 's/読んで引いた手順は返事に載せるだけで、依頼書と `--steps` には写さない/読んで引いた手順は依頼書と `--steps` にも写す/' '16 ask-one-by-one の引いた手順を写さない'
# 設計の手作業の数を消す
hw_broken drop-count 6 's/節の末尾に「この設計が生むオーナーの手作業は N 個」と数を書き、出口の要点にも同じ数を載せる。//' '17 chief-engineer の数'
# 決めた文の外の行を変えた写しは通る。前は手引きの全体や worker skill §2 をハッシュの控えと比べたので、
# この写しでも控えを写し直す必要があり、並べて走る PR が控えの行でぶつかった
hw_ok() { # <名前> <写すファイルの番号（0 から）> <sed の式>
  local name=$1 idx=$2 f copy=("${hw_real[@]}") got
  f="$tmp/hw56-$name.md"
  sed "$3" "${hw_real[$idx]}" >"$f"
  if cmp -s "$f" "${hw_real[$idx]}"; then fail "56 の自分の確かめ $name: 写しが書き換わっていない"; return; fi
  copy[$idx]=$f
  got=$(hw_miss "${copy[@]}")
  if [ -z "$got" ]; then pass "56 の自分の確かめ $name: 決めた文の外を変えた写しは通る（控えを写し直さずに通る）"; else fail "56 の自分の確かめ $name: 決めた文の外を変えた写しで落ちる（$got）"; fi
}
hw_ok wake-title 3 's/^# 起動したとき・毎ターンの最初$/# 起動したときと毎ターンの最初/'
hw_ok worker-s2 5 '/^- 書く仕事・長い仕事・範囲の外の仕事を見つけたら/s/1行書く。/1行で書く。/'
hw_ok ttri-title 4 's/^# トリアージ$/# トリアージの手引き/'
# 消した文の検査が当たる場合: 古い文の写しで 3 行とも当たる
printf '%s\n' '手作業は `kanban add "<何をしてほしいか>" --brief -`（依頼書に期限の目安）のあと、' \
  '`kanban set <id> who=person only_owner="<オーナーにしかできない理由>"` で印を付ける' \
  '置いておくなら同じ `kanban set` に `later="<理由>"` を足す（印の無い手作業は呼ぶ）。' >"$tmp/hw56-old.md"
[ "$(grep -cE -- "$hw_old" "$tmp/hw56-old.md")" = 3 ] \
  && pass "ADR-0074 A15: kanban add・kanban set で手作業を作る文の検査は、古い文の写しで 3 行とも当たる" \
  || fail "ADR-0074 A15: kanban add・kanban set で手作業を作る文の検査が古い文の写しに当たらない"
