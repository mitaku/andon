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
  `For AGENTS.md:` の行と申告は、今までどおり次の回の項目になる。`## Remember` の行は、どの課題の報告でも項目にならない（ADR-0087 決めたこと 2）。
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
sed 's/項目にならない（ADR-0087 決めたこと 2）。$/項目にならない（ADR-0087 決めたこと 2）。Next の行も急ぎなら項目になる。/' "$tsk" >"$tmp/sk55b.md"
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

# ADR-0087 受け入れ条件 5（決めたこと 2・4・5）: skill triage に remember の決まりが無く、待つ課題の行を 7 日伏せると書き、
# §2 に Remember と節の外の見送りを項目にしない行がある。start.md の 1 はダイジェストの次にトリアージを起動し、
# idle.md はほかの課題を起動する段（2・3）より先にトリアージを起動する。
spb=package/skills/chief-of-staff/playbooks/start.md
ipb=package/skills/chief-of-staff/playbooks/idle.md
sk87_miss() {
  local m='' s2 st1 steps tri two
  if grep -qF '`remember`' "$1"; then m="$m [skill triage に remember の決まりが残る]"; fi
  grep -qF '待つ課題の行（種類が `person` と `issue`）だけは、20 時間でなく 7 日伏せる（ADR-0087 決めたこと 4）' "$1" || m="$m [skill triage に 7 日伏せる行が無い]"
  s2=$(sed -n '/^## 2\. /,/^## 3\. /p' "$1")
  grep -qF -e '- 報告の `## Remember` の節の行（`For AGENTS.md:` の行を除く）と、`## Next` とオーナーに聞くことの節の外の見送りの行とその続きの箇条書きも、collect が項目にしない（ADR-0087 決めたこと 2）' <<<"$s2" || m="$m [§2 に Remember と見送りを項目にしない行が無い]"
  st1=$(sed -n '/^1\. \*\*枠を確かめる\*\*/,/^2\. /p' "$2")
  grep -qF 'ダイジェストの課題（`routine: daily-digest`）があれば、それを先に起動する（`digest.md`）。その次はトリアージの課題（タイトルが「トリアージ」で始まる課題）で、ほかの課題より先に起動する（`triage.md`。ADR-0087 決めたこと 5）' <<<"$st1" || m="$m [start.md の 1 にダイジェストの次にトリアージを起動する文が無い]"
  steps=$(sed -n '/^## 受けたら（この順）$/,/^## オーナーへ$/p' "$3")
  tri=$(grep -nF 'があれば、2 と 3 より先に、枠の中で起動する（`triage.md` の 2' <<<"$steps" | sed -n 1p | cut -d: -f1)
  two=$(grep -n '^2\. \*\*' <<<"$steps" | sed -n 1p | cut -d: -f1)
  if [ -z "$tri" ] || [ -z "$two" ] || [ "$tri" -ge "$two" ]; then m="$m [idle.md がほかの課題より先にトリアージを起動しない]"; fi
  if grep -qF 'トリアージは `triage.md` の 2' <<<"$steps"; then m="$m [idle.md の 3 にトリアージが残る]"; fi
  echo "$m"
}
miss=$(sk87_miss "$tsk" "$spb" "$ipb")
[ -z "$miss" ] && pass "ADR-0087 A5: skill triage に remember の決まりが無く 7 日伏せると書き、start.md と idle.md がトリアージをほかの課題より先に起動する" \
  || fail "ADR-0087 A5:$miss"
# 検査が当たる場合があること: remember を戻した写し・7 日の行を消した写し・start.md の順の文を消した写し・idle.md のトリアージの段を 3 の後ろへ動かした写しで落ちる
sed 's/`next`・`memory` の項目のうち/`remember`・`next`・`memory` の項目のうち/' "$tsk" >"$tmp/sk87a.md"
sed 's/だけは、20 時間でなく 7 日伏せる/だけは、20 時間伏せる/' "$tsk" >"$tmp/sk87b.md"
sed 's/その次はトリアージの課題（タイトルが「トリアージ」で始まる課題）で、ほかの課題より先に起動する/その次はほかの課題を起動する/' "$spb" >"$tmp/sk87c.md"
awk '/2 と 3 より先に、枠の中で起動する/ { held = $0; next } { print } /^4\. / && held != "" { print held; held = "" }' "$ipb" >"$tmp/sk87d.md"
sed 's/トリアージは 1 で起動してある。/トリアージは `triage.md` の 2、/' "$ipb" >"$tmp/sk87e.md"
sk87_caught=0
for c in "$tmp/sk87a.md|$spb|$ipb" "$tmp/sk87b.md|$spb|$ipb" "$tsk|$tmp/sk87c.md|$ipb" "$tsk|$spb|$tmp/sk87d.md" "$tsk|$spb|$tmp/sk87e.md"; do
  IFS='|' read -r a b c3 <<<"$c"
  if [ -n "$(sk87_miss "$a" "$b" "$c3")" ]; then sk87_caught=$((sk87_caught + 1)); fi
done
[ "$sk87_caught" = 5 ] && pass "ADR-0087 A5: 検査は remember・7 日・start.md の順・idle.md の順を崩した写しで落ちる" \
  || fail "ADR-0087 A5: 検査が、崩した写し 5 つのうち $sk87_caught つでしか落ちない"
