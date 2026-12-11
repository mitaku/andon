# tests/package/57-overlap-no-rebase.sh — tests/package.sh が名前の順に source する節。単独では走らない（pass・fail・tmp・pb は入口と前の節が置く）。
#  57. ファイルが重なるだけの PR に取り直しを頼まない（docs/decisions/2026-12-11-adr-0068-overlap-no-rebase.md）:
#      CoS の手引き finish.md のマージのあとの影響の表で、「`overlap` だけで `review` にいる」行を決めた文と丸ごと比べ、
#      表の全部の行の判断の欄の並びを控え（ov_judges）と比べる（行を足す・判断を替えると落ちる）。
#      影響の節の表の外の行に、重なり（`overlap`・重な）に触れて rebase か取り直しを頼む文が無い。
#      約束の文書（docs/contract.md）の写しにも、重なるだけの行では repo によらず頼まない文がある。
#      どの検査も、前の形に戻した写し・表に行を足した写し・判断を替えた写し・表の外に文を足した写し・文を消した写しで落ちることを確かめる。
# === 57. ファイルが重なるだけの PR に取り直しを頼まない ===
ov_row='| `overlap` だけ（衝突しない）で、`review` にいる | 影響なし（取り直しを頼まない） | 何もしない。ファイルが重なるだけでは rebase を頼まない。取り直すのは、ぶつかるときと、検査の置き場が動いたとき（上の行）だけ。検査の置き場が動いたのに古い base の checks のまま通っていれば、gate が古い base として返す。PR 自身が検査の置き場を変えていて main が進んだときも同じ（`internal/gate/decide.go`） |'
ov_contract='Chief of Staff は、`overlap` だけ（衝突しない）の行では、どの repo でも rebase を頼まない'
# 表の行ごとの判断の欄（見出しと区切りの行も含め、前後の空白を削る）。行を足すか判断を替えたら、意図した変更かを読んでから控えを直す
ov_judges='判断
---
確かめる
確かめる
影響なし（gate が載せ替えを頼む）
rebase を頼まない
**一度止めて向きを確かめる**
**rebase を頼む**
影響なし（取り込みに任せる）
**rebase を頼む**
影響なし（取り直しを頼まない）
影響なし（いまは）
影響なし'
# overlap_miss <finish.md> <contract.md>: 足りないものを1行で出す（空なら合っている）
overlap_miss() {
  local m='' sec got nov ncm loose re='(rebase|取り直し) ?を頼む'
  # 影響の表は「## マージのあとの影響」の節の中だけで読む（ほかの節の表は見ない）
  sec=$(sed -n '/^## マージのあとの影響/,/^## /p' "$1")
  if [ -z "$sec" ]; then printf '%s' ' [finish.md に影響の節が無い]'; return; fi
  [ "$(grep -cxF -- "$ov_row" <<<"$sec")" = 1 ] || m="$m [finish.md の overlap だけで review の行]"
  got=$(grep '^|' <<<"$sec" | awk -F'|' '{print $3}' | sed 's/^ *//; s/ *$//; s/^-\{3,\}$/---/')
  [[ "$got" == "$ov_judges" ]] || m="$m [finish.md の影響の表の判断の並びが控えと違う]"
  nov=$(grep -nxF -- "$ov_row" <<<"$sec" | sed -n 1p | cut -d: -f1)
  ncm=$(grep -nF '| `checks_moved` があって、`review` にいる | **rebase を頼む** |' <<<"$sec" | sed -n 1p | cut -d: -f1)
  if [[ -z "$nov" || -z "$ncm" ]] || (( ncm > nov )); then m="$m [finish.md の checks_moved の行が overlap の行より上に無い]"; fi
  # 表の外の行（箇条・段落）で、重なりに触れて rebase か取り直しを頼む文
  loose=$(grep -v '^|' <<<"$sec" | grep -E '`overlap`|重な' | grep -E "$re" || true)
  [ -z "$loose" ] || m="$m [finish.md の表の外に重なりで頼む文]"
  grep -qF -- "$ov_contract" "$2" || m="$m [contract.md の重なるだけでは頼まない文]"
  printf '%s' "$m"
}
miss=$(overlap_miss "$pb/finish.md" docs/contract.md)
if [ -z "$miss" ]; then pass "57: finish.md の影響の表と contract.md が、ファイルが重なるだけの review の PR に取り直しを頼まない"
else fail "57: 重なるだけの PR の取り直し:$miss"; fi
# 当たる場合があること
#   (a) 前の形に戻した写し (b) checks_moved の行の判断を弱めた写し (c) overlap の行を checks_moved の行より上へ動かした写し
#   (d) overlap の行の上に、判断に句を付けた rebase の行を足した写し (e) 判断を言い換えた行を足した写し
#   (f) 表の外に重なりで rebase を頼む箇条を足した写し (g) contract.md の文を消した写し
old='| `overlap` だけ（衝突しない）で、`review` にいる | **rebase を頼む** | 同じ文（「ぶつからないが <overlap> が重なる。rebase して検査を通し直す」）。マージの前に新しい main で検査を通すため |'
awk -v r="$old" -v o="$ov_row" '$0 == o {print r; next} {print}' "$pb/finish.md" >"$tmp/fa57.md"
sed 's/^\(| `checks_moved` があって、`review` にいる | \)\*\*rebase を頼む\*\* |/\1影響なし |/' "$pb/finish.md" >"$tmp/fb57.md"
awk -v o="$ov_row" '$0 == o {h=$0; next} /^[|] `checks_moved` があって、`review` にいる [|]/{if (h != "") print h; h=""} {print}' "$pb/finish.md" >"$tmp/fc57.md"
awk -v o="$ov_row" '$0 == o {print "| `overlap` があって、`review` にいる | **rebase を頼む**（重なる） | 同じ文。rebase して検査を通し直す |"} {print}' "$pb/finish.md" >"$tmp/fd57.md"
awk -v o="$ov_row" '$0 == o {print "| `overlap` があり `review` にいる | **取り直しを頼む** | 担当へ hc send で rebase を頼む |"} {print}' "$pb/finish.md" >"$tmp/fe57.md"
awk '{print} /^- 同じ担当に同じマージで二度頼まない。/{print "- `overlap` だけで `review` にいる課題にも、上の表によらず rebase を頼む。"}' "$pb/finish.md" >"$tmp/ff57.md"
grep -vF -- "$ov_contract" docs/contract.md >"$tmp/c57.md"
g=()
for f in fa57 fb57 fc57 fd57 fe57 ff57; do g+=("$(overlap_miss "$tmp/$f.md" docs/contract.md)"); done
g+=("$(overlap_miss "$pb/finish.md" "$tmp/c57.md")")
want=('[finish.md の overlap だけで review の行]' '[finish.md の影響の表の判断の並びが控えと違う]' '[finish.md の checks_moved の行が overlap の行より上に無い]'
  '[finish.md の影響の表の判断の並びが控えと違う]' '[finish.md の影響の表の判断の並びが控えと違う]' '[finish.md の表の外に重なりで頼む文]' '[contract.md の重なるだけでは頼まない文]')
bad=''
for i in "${!want[@]}"; do
  if [[ "${g[$i]}" != *"${want[$i]}"* ]]; then bad="$bad ($i: ${g[$i]:-落ちない})"; fi
done
if [ -z "$bad" ]; then pass "57: 前の形・行を足した写し・判断を替えた写し・行の順・表の外の文・文を消した写しで検査が落ちる（検査が見ている）"
else fail "57: 写しで検査が落ちない:$bad"; fi
