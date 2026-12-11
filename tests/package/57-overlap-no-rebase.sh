# tests/package/57-overlap-no-rebase.sh — tests/package.sh が名前の順に source する節。単独では走らない（pass・fail・tmp・pb は入口と前の節が置く）。
#  57. ファイルが重なるだけの PR に取り直しを頼まない（2026-12-11 のオーナーの答え。ADR-0068 決めたこと 5 の続き）:
#      CoS の手引き finish.md のマージのあとの影響の表で、「`overlap` だけで `review` にいる」行の判断が影響なしで、
#      判断が「rebase を頼む」の行は `conflict: true` と「`checks_moved` があって `review` にいる」の 2 行だけ。
#      2 行は決めた文と丸ごと比べ、`checks_moved` の行が `overlap` の行より上にある。
#      約束の文書（docs/contract.md）の写しにも、重なるだけの行では repo によらず頼まない文がある。
#      どの検査も、前の形（重なるだけで rebase を頼む）に戻した写しと、`checks_moved` の行の判断を消した写しで落ちることを確かめる。
# === 57. ファイルが重なるだけの PR に取り直しを頼まない ===
ov_row='| `overlap` だけ（衝突しない）で、`review` にいる | 影響なし（取り直しを頼まない） | 何もしない。ファイルが重なるだけでは rebase を頼まない。取り直すのは、ぶつかるときと、検査の置き場が動いたとき（上の行）だけ。検査の置き場が動いたのに古い base の checks のまま通っていれば、gate が古い base として返す。PR 自身が検査の置き場を変えていて main が進んだときも同じ（`internal/gate/decide.go`） |'
ov_contract='Chief of Staff は、`overlap` だけ（衝突しない）の行では、どの repo でも rebase を頼まない'
# overlap_miss <finish.md> <contract.md>: 足りないものを1行で出す（空なら合っている）
overlap_miss() {
  local m='' sec asks want nov ncm
  # 影響の表は「## マージのあとの影響」の節の中だけで読む（ほかの節の表は見ない）
  sec=$(sed -n '/^## マージのあとの影響/,/^## /p' "$1")
  [ -n "$sec" ] || { printf '%s' ' [finish.md に影響の節が無い]'; return; }
  [ "$(grep -cxF -- "$ov_row" <<<"$sec")" = 1 ] || m="$m [finish.md の overlap だけで review の行]"
  # 判断の欄（3 つ目）が「rebase を頼む」の行の、事実の欄（2 つ目）の並び
  asks=$(grep '^|' <<<"$sec" | awk -F'|' '$3 == " **rebase を頼む** " {print $2}')
  want=$(printf '%s\n' ' `conflict: true` ' ' `checks_moved` があって、`review` にいる ')
  [[ "$asks" == "$want" ]] || m="$m [finish.md の rebase を頼む行が conflict と checks_moved の 2 行でない]"
  nov=$(grep -nxF -- "$ov_row" <<<"$sec" | sed -n 1p | cut -d: -f1)
  ncm=$(grep -nF '| `checks_moved` があって、`review` にいる |' <<<"$sec" | sed -n 1p | cut -d: -f1)
  if [[ -z "$nov" || -z "$ncm" ]] || (( ncm > nov )); then m="$m [finish.md の checks_moved の行が overlap の行より上に無い]"; fi
  grep -qF -- "$ov_contract" "$2" || m="$m [contract.md の重なるだけでは頼まない文]"
  printf '%s' "$m"
}
miss=$(overlap_miss "$pb/finish.md" docs/contract.md)
if [ -z "$miss" ]; then pass "57: finish.md の影響の表と contract.md が、ファイルが重なるだけの review の PR に取り直しを頼まない"
else fail "57: 重なるだけの PR の取り直し:$miss"; fi
# 当たる場合があること（前の形に戻した写し・checks_moved の行を弱めた写し・行の順を替えた写し・文を消した写し）
old='| `overlap` だけ（衝突しない）で、`review` にいる | **rebase を頼む** | 同じ文（「ぶつからないが <overlap> が重なる。rebase して検査を通し直す」）。マージの前に新しい main で検査を通すため |'
awk -v r="$old" -v o="$ov_row" '$0 == o {print r; next} {print}' "$pb/finish.md" >"$tmp/fa57.md"
sed 's/^\(| `checks_moved` があって、`review` にいる | \)\*\*rebase を頼む\*\* |/\1影響なし |/' "$pb/finish.md" >"$tmp/fb57.md"
awk -v o="$ov_row" '$0 == o {h=$0; next} /^[|] `checks_moved` があって、`review` にいる [|]/{if (h != "") print h; h=""} {print}' "$pb/finish.md" >"$tmp/fc57.md"
grep -vF -- "$ov_contract" docs/contract.md >"$tmp/c57.md"
ga=$(overlap_miss "$tmp/fa57.md" docs/contract.md); gb=$(overlap_miss "$tmp/fb57.md" docs/contract.md)
gc=$(overlap_miss "$tmp/fc57.md" docs/contract.md); gd=$(overlap_miss "$pb/finish.md" "$tmp/c57.md")
if [[ "$ga" == *'[finish.md の overlap だけで review の行]'* && "$ga" == *'[finish.md の rebase を頼む行が conflict と checks_moved の 2 行でない]'* \
   && "$gb" == *'[finish.md の rebase を頼む行が conflict と checks_moved の 2 行でない]'* \
   && "$gc" == *'[finish.md の checks_moved の行が overlap の行より上に無い]'* \
   && "$gd" == *'[contract.md の重なるだけでは頼まない文]'* ]]; then
  pass "57: 前の形に戻した写し・判断を弱めた写し・行の順を替えた写し・文を消した写しで検査が落ちる（検査が見ている）"
else fail "57: 写しで検査が落ちない: a=$ga b=$gb c=$gc d=$gd"; fi
