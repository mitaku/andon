# tests/package/59-ce-cut-plan.sh — tests/package.sh が名前の順に source する節。単独では走らない（pass・fail・tmp は入口が置く）。
#  59. 「依頼書に切る案」を PR の計画の形で書き、Chief of Staff がその 1 件を 1 つの課題にする（ADR-0076 決めたこと 5〜10。受け入れ条件 1・2）。
#      skill chief-engineer の「文書の形」と docs/design.md §1.8 が、件ごとに書く 7 つ・分ける 3 つの場合・並べ方を同じ行で持つ。
#      7 つ目（実装が済む決定の番号）は ADR-0077 決めたこと 6 が足した。Chief of Staff は 7 つのどれかが無い件を戻す。
#      7 つと 3 つの場合は、箇条の塊を丸ごと控えと比べる（塊に足した抜け道の行・消した行・入れ替えた並びも落とす）。
#      手引き cut.md の「Chief Engineer の文書を受けたら」が、1 件を 1 つの課題にすること・見込みを estimate に渡すこと・
#      形の合わない文書を戻すこと・閉じる行を最後の課題の依頼書だけに頼むことを持ち、4 の 1 行目が変わらない。
#      崩した写しで落ちることも確かめる。
# === 59. 依頼書に切る案を PR の計画の形で書く（ADR-0076） ===
cp59_ce=package/skills/chief-engineer/SKILL.md
cp59_design=docs/design.md
cp59_cut=package/skills/chief-of-staff/playbooks/cut.md
# 節を切る: <ファイル> <始まりの行の頭> <終わりの行の頭>。始まりの行から、終わりの行の手前までを出す
cp59_span() {
  awk -v s="$2" -v e="$3" 'on && index($0, e) == 1 { exit } !on && index($0, s) == 1 { on = 1 } on { print }' "$1"
}
# 件ごとに書く 7 つ（決めたこと 8 の 6 つに、ADR-0077 の 7 つ目を足した）
cp59_six='1. 何が変わるかの 1 文
2. 触る場所
3. 依る相手（main から出すか、どの件のあとか）
4. 証拠にする受け入れ条件の番号
5. 見込み（小・中・大）
6. オーナーがマージするパスを含むか
7. その件で実装が済む決定の番号（無ければ「無し」）'
# 分ける 3 つの場合（決めたこと 6）
cp59_three='- テストを除いた行数で 1,000 行を超える見込みである。見込みが「大」の件は、分けるか、分けない理由を 1 文で書く。
- オーナーがマージするパスの変更と、それに依らないほかのコードの変更（目安は 100 行以上）が両方あり、別々に main に入れて検査が通る。
- 互いに依らない変更が 2 つ以上ある。'
# 並べ方（決めたこと 7）
cp59_order='並べ方: 依らない件は並べて main から出し、依るときだけ依る相手に前の件を書く。オーナーがマージするパスの件には、できるだけほかの件を依らせない。依らせるしかないとき（依存の追加など）は、その件を先に置く。後ろの件は、その件がオーナーのマージを待つ間、今の条件で積める。'
# cut.md の決まりの行（決めたこと 9・10）
cp59_cut_lines=(
  '   「依頼書に切る案」が PR の計画の形でない文書も、**切らずに Chief Engineer へ戻す**（ADR-0076 決めたこと 9）。形でないのは、件ごとの 7 つ（何が変わるかの 1 文・触る場所・依る相手・証拠にする受け入れ条件の番号・見込み・オーナーがマージするパスを含むか・その件で実装が済む決定の番号）のどれかが無い件があるか、見込みが「大」なのに分けない理由が無い件があるときである。同じ `hc send` で「依頼書に切る案が PR の計画の形でない。<足りない件と、足りないもの> を書いて返して」と送る。'
  '   **切る案の 1 件を 1 つの課題にする**（ADR-0076 決めたこと 9）。件をまとめず、分け直さない（分ける所は、コードを読んだ Chief Engineer が決めている）。件の依る相手が別の件なら、その件の課題を `--after` に書く。触る所が重なる件も 1 つの課題に束ねず（上の「切り方」の束ねる決まりは当てない）、`--after` で並べる。'
  '   件に書かれた見込みを、課題の `estimate` の初めの値にする。小・中・大を `estimate=small`・`estimate=medium`・`estimate=large` にして `andon issue create` に渡す。'
  '   外の issue に結んだ頼みごとから切る課題は、どれも `links` に外の issue の URL を持たせる。PR の本文で外の issue を閉じる行（`Fixes <issue の URL>`）を頼むのは、最後に main に入る課題の依頼書だけにする（ADR-0076 決めたこと 10）。ほかの課題の依頼書には閉じる行を頼まない（途中の PR が閉じると、頼みごとが済む前に閉じて見える）。'
  '   最後に main に入る課題が切る時点で決まらない（ほかの件が依らない件が 2 つ以上ある）ときは、そのうち 1 つを閉じる行を頼む課題にし、残りのその件の課題を `--after` に足して最後にする。'
)
# 4 の 1 行目の決めた文（丸ごと比べる。tests/package/14・26・06 も頭を照らす。行を変えたら、同じ PR でこの文も同じに直す）
cp59_four_line='4. 「依頼書に切る案」を縦に薄く、依存だけ `--after` で並べて切る。依頼書は文書の節を `links` で指し、完了条件に受け入れ条件の番号を書く。同じ番号を `andon issue create` に `acceptance=4,13` で渡して課題に持たせる（正は `issue.yaml`。`brief.md` の Settings の表。持たせないと、報告に行が無くても `andon issue submit` が通る）。`next` に「最初の実装の課題の依頼書に <モデルのパス> を添える」があれば、最初の実装の課題の依頼書の手がかりにそのパスを書き、「担当はこのモデルを土台に実装する。repo にその流れのモデルがあれば、実装の PR でそこへ入れる。モデルが無い流れのモデルは資料のまま使い切り、repo に新しく置かない」と添える。'
cp59_miss() { # <CE skill> <design.md> <cut.md>
  local m='' name f part got l
  for name in ce design; do
    if [ "$name" = ce ]; then f=$1; part=$(cp59_span "$f" '## 文書の形' '## 渡し方'); else f=$2; part=$(cp59_span "$f" '### 1.8 ' '### 1.9 '); fi
    [ -n "$part" ] || { m+=" [$name の節を読めない]"; continue; }
    # 塊は、頭の行（段落の終わりが「書く:」の行）の次から、空でない行が続く所までを切る
    got=$(awk 'on && $0 == "" && seen { exit } on && $0 != "" { seen = 1; print } !on && /1 件ごとに次の 7 つを書く:$/ { on = 1 }' <<<"$part")
    [ "$got" = "$cp59_six" ] || m+=" [$name の件ごとの 7 つが控えと違う]"
    got=$(awk 'on && $0 == "" && seen { exit } on && $0 != "" { seen = 1; print } !on && index($0, "件を分けるのは、次の 3 つの場合だけにする。どれにも当たらない件は分けない") == 1 { on = 1 }' <<<"$part")
    [ "$got" = "$cp59_three" ] || m+=" [$name の分ける 3 つの場合が控えと違う]"
    grep -qxF -- "$cp59_order" <<<"$part" || m+=" [$name の並べ方が無い]"
    grep -qF -- '1 件は確かめられる変更 1 つで、課題 1 つと PR 1 本になる。' <<<"$part" || m+=" [$name の確かめられる変更 1 つ]"
    grep -qF -- '独立レビューが読み切れる大きさ' <<<"$part" || m+=" [$name の確かめられる変更の大きさ]"
    grep -qF -- 'それだけを main に入れて検査が通' <<<"$part" || m+=" [$name の確かめられる変更の main に入れて通る]"
    grep -qF -- '自分の証拠を 1 組持' <<<"$part" || m+=" [$name の確かめられる変更の自分の証拠]"
    grep -qF -- '7 つのどれかが無い件か、見込みが「大」なのに分けない理由が無い件' <<<"$part" || m+=" [$name の 7 つのどれかが無い件を戻す]"
  done
  grep -qxF -- '   「依頼書に切る案」は、下の「文書の形」の PR の計画の形で書き、分ける 3 つの場合と並べ方を当ててから件を決める。' "$1" \
    || m+=" [ce の骨格 8 の行が無い]"
  part=$(cp59_span "$3" '## Chief Engineer の文書を受けたら' '## 観察の課題の報告を受けたら')
  [ -n "$part" ] || m+=" [cut の節を読めない]"
  for l in "${cp59_cut_lines[@]}"; do
    grep -qxF -- "$l" <<<"$part" || m+=" [cut の決まりの行が無い: $(cut -c1-40 <<<"$l")]"
  done
  [ "$(grep -cxF -- "$cp59_four_line" <<<"$part")" = 1 ] || m+=" [cut の 4 の 1 行目が決めた文と違う]"
  echo "$m"
}
cp59=$(cp59_miss "$cp59_ce" "$cp59_design" "$cp59_cut")
[ -z "$cp59" ] && pass "ADR-0076 A1・A2: CE skill の文書の形と design.md §1.8 が件ごとの 7 つ・分ける 3 つの場合・並べ方を持ち、cut.md が 1 件 1 課題・estimate・戻す・閉じる行を持ち、4 の 1 行目が変わらない" \
  || fail "ADR-0076 A1・A2: 依頼書に切る案の形:$cp59"
# 自分の確かめ: 崩した写しで落ちる。写しを作るたびに、書き換えが効いたことを先に見る
cp59_broken() { # <名前> <写すファイルの番号（0 から）> <sed の式> <落ちる理由の断片>
  local name=$1 idx=$2 real=("$cp59_ce" "$cp59_design" "$cp59_cut") copy f got
  copy=("${real[@]}")
  f="$tmp/cp59-$name.md"
  sed "$3" "${real[$idx]}" >"$f"
  if cmp -s "$f" "${real[$idx]}"; then fail "59 の自分の確かめ $name: 写しが書き換わっていない"; return; fi
  copy[$idx]=$f
  got=$(cp59_miss "${copy[@]}")
  if grep -qF -- "$4" <<<"$got"; then pass "59 の自分の確かめ $name: 崩した写しで落ちる"; else fail "59 の自分の確かめ $name: 崩した写しで落ちない（$got）"; fi
}
# 7 つのうち 1 つを消す（CE skill と design.md のそれぞれ）
cp59_broken ce-drop-six 0 '/^4\. 証拠にする受け入れ条件の番号$/d' 'ce の件ごとの 7 つが控えと違う'
cp59_broken design-drop-six 1 '/^5\. 見込み（小・中・大）$/d' 'design の件ごとの 7 つが控えと違う'
cp59_broken ce-drop-seventh 0 '/^7\. その件で実装が済む決定の番号/d' 'ce の件ごとの 7 つが控えと違う'
# 戻す件を 1〜5 に狭める
cp59_broken ce-narrow-return 0 's/7 つのどれかが無い件か/1〜5 のどれかが無い件か/' 'ce の 7 つのどれかが無い件を戻す'
cp59_broken design-narrow-return 1 's/7 つのどれかが無い件か/1〜5 のどれかが無い件か/' 'design の 7 つのどれかが無い件を戻す'
# 3 つの場合のうち 1 つを消す
cp59_broken ce-drop-three 0 '/^- 互いに依らない変更が 2 つ以上ある。$/d' 'ce の分ける 3 つの場合が控えと違う'
cp59_broken design-drop-three 1 '/^- オーナーがマージするパスの変更と、それに依らない/d' 'design の分ける 3 つの場合が控えと違う'
# 3 つの場合の塊に抜け道を足す（4 つ目の場合）
cp59_broken ce-add-case 0 '/^- 互いに依らない変更が 2 つ以上ある。$/a\- 見込みが「中」の件も分けてよい。' 'ce の分ける 3 つの場合が控えと違う'
# 確かめられる変更の定義から、main に入れて通る条件と自分の証拠の条件を消す
cp59_broken ce-drop-mainpass 0 's/それだけを main に入れて検査が通る。//' 'ce の確かめられる変更の main に入れて通る'
cp59_broken design-drop-evidence 1 's/自分の証拠を 1 組持ち（直す前に落ちて直したあとに通る検査か、動かして見る手順）、//' 'design の確かめられる変更の自分の証拠'
# 並べ方を消す
cp59_broken ce-drop-order 0 '/^並べ方: 依らない件は/d' 'ce の並べ方が無い'
# 骨格 8 の行を消す
cp59_broken ce-drop-skeleton 0 '/^   「依頼書に切る案」は、下の「文書の形」の PR の計画の形で書き/d' 'ce の骨格 8 の行が無い'
# cut.md の見込みを渡す行・戻す行・閉じる行を消す
cp59_broken cut-drop-estimate 2 '/^   件に書かれた見込みを、課題の `estimate`/d' 'cut の決まりの行が無い'
cp59_broken cut-drop-return 2 '/^   「依頼書に切る案」が PR の計画の形でない文書も/d' 'cut の決まりの行が無い'
cp59_broken cut-drop-close 2 '/^   外の issue に結んだ頼みごとから切る課題は/d' 'cut の決まりの行が無い'
# 4 の 1 行目を変える
cp59_broken cut-four 2 's/^4\. 「依頼書に切る案」を縦に薄く、/4. 「依頼書に切る案」をまとめて、/' 'cut の 4 の 1 行目が決めた文と違う'
# 4 の 1 行目の後ろに句を足す・2 回書く
cp59_broken cut-four-tail 2 's/^\(4\. 「依頼書に切る案」.*\)$/\1急ぐときは番号を渡さなくてよい。/' 'cut の 4 の 1 行目が決めた文と違う'
cp59_broken cut-four-twice 2 '/^4\. 「依頼書に切る案」/p' 'cut の 4 の 1 行目が決めた文と違う'
# 決めた文の外の言葉を変えた写しは通る（節の全体を控えと比べない）
cp59_kept() { # <名前> <写すファイルの番号（0 から）> <sed の式>
  local real=("$cp59_ce" "$cp59_design" "$cp59_cut") copy f got
  copy=("${real[@]}")
  f="$tmp/cp59-kept-$1.md"
  sed "$3" "${real[$2]}" >"$f"
  if cmp -s "$f" "${real[$2]}"; then fail "59 の自分の確かめ $1: 写しが書き換わっていない"; return; fi
  copy[$2]=$f
  got=$(cp59_miss "${copy[@]}")
  if [ -z "$got" ]; then pass "59 の自分の確かめ $1: 決めた文の外を変えた写しは通る"; else fail "59 の自分の確かめ $1: 決めた文の外を変えた写しで落ちる（$got）"; fi
}
cp59_kept cut-other-line 2 's/^\(   どの課題も Chief Engineer の課題に `--parent` で結ぶ\)/\1（言い換えた）/'
