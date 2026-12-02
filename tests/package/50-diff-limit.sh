# tests/package/50-diff-limit.sh — tests/package.sh が名前の順に source する節。単独では走らない（pass・fail・tmp は入口が置く）。
#  50. dispatcher の large-diff の線（internal/dispatcher/estimate.go の diffLimit）は、横展開の既定の上限の写し。写しは4か所:
#      worker skill §2 の横展開の既定、CoS の手引き brief.md の「横展開」の行の既定、blocked.md の「直し方」の行、
#      docs/dispatcher.md の large-diff の兆し。どれも diffLimit と同じ数で、写しの行がちょうど1つあることを見る。
#      写しごとに、数をずらした写しと行を消した写しで落ちることも確かめる。
# === 50. diffLimit と横展開の既定の行数 ===
# diff_limit_copies: 写しの「<ファイル>|<数を拾う sed の式>」を1行ずつ（式は \(N\) の1つで数を拾う）
diff_limit_copies() {
  cat <<'EOF'
package/skills/worker/SKILL.md|合計がテストを除いて \([0-9][0-9]*\) 行未満
package/skills/chief-of-staff/playbooks/brief.md|「守ること」の場所を除く・テストを除いて \([0-9][0-9]*\) 行未満
package/skills/chief-of-staff/playbooks/blocked.md|元の PR に収まる（テストを除いて \([0-9][0-9]*\) 行未満）
docs/dispatcher.md|`large-diff`（テストを除いた変更が \([0-9][0-9]*\) 行超）
EOF
}
# diff_limit_miss <estimate.go> <写しのファイル> <式>: 食い違いを1行で出す（空なら合っている）
diff_limit_miss() {
  local code copy
  code=$(sed -n 's/^const diffLimit = \([0-9][0-9]*\)$/\1/p' "$1")
  copy=$(sed -n "s/.*$3.*/\\1/p" "$2")
  if [ -z "$code" ]; then echo "[$1 に const diffLimit = <数> の行が無い]"; return; fi
  if [ -z "$copy" ]; then echo "[$2 に写しの行（$3）が無い]"; return; fi
  if [ "$(wc -l <<<"$code")" != 1 ] || [ "$(wc -l <<<"$copy")" != 1 ]; then echo "[数の行が1つでない: diffLimit=$code $2=$copy]"; return; fi
  if [ "$code" != "$copy" ]; then echo "[diffLimit は $code、$2 は $copy 行]"; fi
}
de=internal/dispatcher/estimate.go
miss='' selfmiss='' ncopies=0
sed 's/^const diffLimit = \([0-9]*\)$/const diffLimit = 1\1/' "$de" >"$tmp/50-estimate-shift.go"
grep -v '^const diffLimit = ' "$de" >"$tmp/50-estimate-gone.go"
while IFS='|' read -r f rx; do
  ncopies=$((ncopies + 1))
  miss="$miss$(diff_limit_miss "$de" "$f" "$rx")"
  # 自己確認: diffLimit をずらす・消す、写しの数をずらす・行を消す、のどれでも当たる
  line_rx=${rx/'\([0-9][0-9]*\)'/'[0-9][0-9]*'}
  num=$(sed -n "s/.*$rx.*/\\1/p" "$f" | sed -n 1p)
  sed "/$line_rx/s/$num/1$num/" "$f" >"$tmp/50-copy-shift"
  grep -v "$line_rx" "$f" >"$tmp/50-copy-gone" || true
  [[ "$(diff_limit_miss "$tmp/50-estimate-shift.go" "$f" "$rx")" == *"diffLimit は"* ]] || selfmiss="$selfmiss [$f: diffLimit をずらした写し]"
  [[ "$(diff_limit_miss "$tmp/50-estimate-gone.go" "$f" "$rx")" == *"const diffLimit"* ]] || selfmiss="$selfmiss [$f: diffLimit の行を消した写し]"
  [[ "$(diff_limit_miss "$de" "$tmp/50-copy-shift" "$rx")" == *"diffLimit は"* ]] || selfmiss="$selfmiss [$f: 数をずらした写し]"
  [[ "$(diff_limit_miss "$de" "$tmp/50-copy-gone" "$rx")" == *"写しの行"* ]] || selfmiss="$selfmiss [$f: 行を消した写し]"
done < <(diff_limit_copies)
if [ "$ncopies" != 4 ]; then miss="$miss [写しの表が 4 行でない: $ncopies]"; fi
if [ -z "$miss" ]; then pass "diffLimit と横展開の既定の行数の写し（worker skill・brief.md・blocked.md・docs/dispatcher.md）が同じ"; else fail "diffLimit と横展開の既定の行数の写し:$miss"; fi
if [ -z "$selfmiss" ]; then pass "diffLimit の検査は、どの写しでも数をずらした写しと行を消した写しで当たる"; else fail "diffLimit の検査が当たらない:$selfmiss"; fi
