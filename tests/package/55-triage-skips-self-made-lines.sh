# tests/package/55-triage-skips-self-made-lines.sh — tests/package.sh が名前の順に source する節。単独では走らない（pass・fail・tmp は入口が置く）。
#  55. collect が、仕分けても何も変わらない 4 種類の行を項目にしない（ADR-0071 決めたこと 2・受け入れ条件 9 の前の 2 つ）。
#      skill triage の §5 に、報告の ## Next の行が次の回の項目にならないことの 3 行があり、§2 に collect が項目にしない
#      4 種類の 3 行がある。Chief of Staff の手引き triage.md の 3（報告が届いたら）に、Next の自分宛ての行をそのターンで読み、
#      済ませられない頼みは課題に切る行がある。行は丸ごと控えと比べ、段（§5・§2・手引きの 3）の中にあることも見る。
#      崩した写し（行を消す・同じ行に抜け道を足す・行を別の段へ動かす）で落ちることも確かめる。
# === 55. トリアージの報告の Next は次の回の項目にならない ===
tsk=package/skills/triage/SKILL.md
tpb=package/skills/chief-of-staff/playbooks/triage.md
sk55_s5=$(cat <<'MD'
- **報告の `## Next` の行は、次の回の項目にならない**: collect は、トリアージの課題の報告の `## Next` の行と見送りの行を拾わない（ADR-0071 決めたこと 2）。
  Chief of Staff が、この報告を受けたターンに読む。「2 回続けて keep」の行は、元の項目が次の回に戻るので、今までどおり書く。
  `## Remember` の行と `For AGENTS.md:` の行と申告は、今までどおり次の回の項目になる。
MD
)
sk55_s2=$(cat <<'MD'
- 仕分けても何も変わらない次の行は、collect が項目にしない（ADR-0071 決めたこと 2・4・5・6）。
  トリアージの課題の報告の `## Next` の行と見送りの行・レビュアーの子課題の読めない報告・見送りが無いと書いた行とそのすぐ下の箇条書き・本文が「無し」だけの行である。
  前の回に集めた項目のうち、これらの行の `key` の判定も、`apply` は今までどおり受ける。
MD
)
sk55_pb='   報告の `## Next` の自分宛ての行は、このターンで読む。このターンで済ませられない頼みは、課題に切る。次の回には出ない（`andon triage collect` はトリアージの課題の報告の Next を拾わない。ADR-0071 決めたこと 2）。'
sk55_miss() {
  local m='' s5 s2 got
  s5=$(sed -n '/^## 5\. /,$p' "$1")
  got=$(grep -F -A2 -e '- **報告の `## Next` の行は、次の回の項目にならない**' <<<"$s5" || true)
  [ "$got" = "$sk55_s5" ] || m="$m [§5 の Next が次の回の項目にならない 3 行が控えと違うか無い]"
  s2=$(sed -n '/^## 2\. /,/^## 3\. /p' "$1")
  got=$(grep -F -A2 -e '- 仕分けても何も変わらない次の行は' <<<"$s2" || true)
  [ "$got" = "$sk55_s2" ] || m="$m [§2 の項目にしない行の 3 行が控えと違うか無い]"
  echo "$m"
}
sk55_pb_miss() {
  local got
  got=$(sed -n '/^3\. \*\*報告が届いたら\*\*/,/^4\. /p' "$1" | grep -F '報告の `## Next` の自分宛ての行は' || true)
  [ "$got" = "$sk55_pb" ] || echo " [手引きの 3 に Next の自分宛ての行をそのターンで読む行が無いか控えと違う]"
}
miss="$(sk55_miss "$tsk")$(sk55_pb_miss "$tpb")"
[ -z "$miss" ] && pass "triage: 報告の Next は次の回の項目にならないと skill と Chief of Staff の手引きが書く" \
  || fail "triage: 報告の Next が次の回の項目にならない決まり:$miss"
# 検査が当たる場合があること: 行を消した写し・同じ行に抜け道を足した写し・行を別の段へ動かした写しで落ちる
sed '/^- \*\*報告の `## Next` の行は、次の回の項目にならない\*\*/d' "$tsk" >"$tmp/sk55a.md"
sed 's/今までどおり次の回の項目になる。$/今までどおり次の回の項目になる。Next の行も急ぎなら項目になる。/' "$tsk" >"$tmp/sk55b.md"
sed 's/本文が「無し」だけの行である。$/本文が「無し」だけの行である。ただし前のバージョンの collect は拾う。/' "$tsk" >"$tmp/sk55c.md"
awk '/^- 仕分けても何も変わらない次の行は/ { n = 3 } n > 0 { held = held $0 "\n"; n--; next } { print } /^## 4\. / { printf "%s", held }' "$tsk" >"$tmp/sk55d.md"
sk55_caught=0
for f in "$tmp/sk55a.md" "$tmp/sk55b.md" "$tmp/sk55c.md" "$tmp/sk55d.md"; do
  if [ -n "$(sk55_miss "$f")" ]; then sk55_caught=$((sk55_caught + 1)); fi
done
sed 's/課題に切る。次の回には出ない/課題に切るか、次の回に回す/' "$tpb" >"$tmp/sk55e.md"
awk '/^   報告の `## Next` の自分宛ての行は/ { held = $0; next } { print } /^4\. / && held != "" { print held; held = "" }' "$tpb" >"$tmp/sk55f.md"
for f in "$tmp/sk55e.md" "$tmp/sk55f.md"; do
  if [ -n "$(sk55_pb_miss "$f")" ]; then sk55_caught=$((sk55_caught + 1)); fi
done
[ "$sk55_caught" = 6 ] && pass "triage: Next が次の回の項目にならない決まりの検査は、行を消す・抜け道を足す・段を動かした写しで落ちる" \
  || fail "triage: Next が次の回の項目にならない決まりの検査が、崩した写し 6 つのうち $sk55_caught つでしか落ちない"
