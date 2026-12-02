# tests/package/50-diff-limit.sh — tests/package.sh が名前の順に source する節。単独では走らない（pass・fail・tmp は入口が置く）。
#  50. dispatcher の large-diff の線（internal/dispatcher/estimate.go の diffLimit）は、worker skill §2 の横展開の既定の上限
#      （「合計がテストを除いて N 行未満」）の写し。2つの数が同じことを見る。どちらかの数をずらした写しと、
#      どちらかの行を消した写しで落ちることも確かめる。
# === 50. diffLimit と横展開の既定の行数 ===
# diff_limit_miss <estimate.go> <worker SKILL.md>: 食い違いを1行で出す（空なら合っている）
diff_limit_miss() {
  local code skill
  code=$(sed -n 's/^const diffLimit = \([0-9][0-9]*\)$/\1/p' "$1")
  skill=$(sed -n 's/.*合計がテストを除いて \([0-9][0-9]*\) 行未満.*/\1/p' "$2")
  if [ -z "$code" ]; then echo "[$1 に const diffLimit = <数> の行が無い]"; return; fi
  if [ -z "$skill" ]; then echo "[$2 に横展開の既定の「合計がテストを除いて <数> 行未満」が無い]"; return; fi
  if [ "$(wc -l <<<"$code")" != 1 ] || [ "$(wc -l <<<"$skill")" != 1 ]; then echo "[数の行が1つでない: diffLimit=$code 横展開=$skill]"; return; fi
  if [ "$code" != "$skill" ]; then echo "[diffLimit は $code、worker skill の横展開の既定は $skill 行]"; fi
}
de=internal/dispatcher/estimate.go dw=package/skills/worker/SKILL.md
miss=$(diff_limit_miss "$de" "$dw")
if [ -z "$miss" ]; then pass "diffLimit と worker skill の横展開の既定の行数が同じ"; else fail "diffLimit と worker skill の横展開の既定の行数:$miss"; fi
# 自己確認: 数をずらした写しと、行を消した写しで当たる
sed 's/^const diffLimit = \([0-9]*\)$/const diffLimit = 1\1/' "$de" >"$tmp/50-estimate-shift.go"
sed 's/合計がテストを除いて \([0-9]*\) 行未満/合計がテストを除いて 1\1 行未満/' "$dw" >"$tmp/50-skill-shift.md"
grep -v '^const diffLimit = ' "$de" >"$tmp/50-estimate-gone.go"
grep -vF '合計がテストを除いて' "$dw" >"$tmp/50-skill-gone.md"
selfmiss=''
[[ "$(diff_limit_miss "$tmp/50-estimate-shift.go" "$dw")" == *"diffLimit は"* ]] || selfmiss="$selfmiss diffLimit をずらした写し"
[[ "$(diff_limit_miss "$de" "$tmp/50-skill-shift.md")" == *"diffLimit は"* ]] || selfmiss="$selfmiss skill の数をずらした写し"
[[ "$(diff_limit_miss "$tmp/50-estimate-gone.go" "$dw")" == *"const diffLimit"* ]] || selfmiss="$selfmiss diffLimit の行を消した写し"
[[ "$(diff_limit_miss "$de" "$tmp/50-skill-gone.md")" == *"行未満」が無い"* ]] || selfmiss="$selfmiss skill の行を消した写し"
if [ -z "$selfmiss" ]; then pass "diffLimit の検査は数をずらした写しと行を消した写しで当たる"; else fail "diffLimit の検査が当たらない:$selfmiss"; fi
