# tests/package/48-triage-adr-decided.sh — tests/package.sh が名前の順に source する節。単独では走らない（pass・fail・tmp は入口が置く）。
#  48. トリアージは「〜が決める」の項目を、出どころの ADR の末尾の「決めたこと」まで読んでから仕分ける
#      （decisions/2026-12-01-triage-read-adr-decided-to-end.md）。
#      skill triage の §3 の確かめ方の例（判定表より前）に、その 1 行と理由の文がある。
#      崩した写し（行を消す・末尾まで読む語を消す・行を判定表の後ろへ動かす・<commit> で読む語を消す）で落ちることも確かめる。
# === 48. トリアージの「〜が決める」は ADR の末尾まで読む ===
tsk=package/skills/triage/SKILL.md
ad_miss() {
  local m='' ex
  # §3 の「確かめ方の例:」から判定表の見出しの行の手前まで
  ex=$(sed -n '/^## 3\. /,/^## 4\. /p' "$1" | sed -n '/^確かめ方の例: /,/^| 順 | 条件 | decision |$/p')
  grep -qF '「〜が決める」「オーナーが決める」の形の項目は、出どころの ADR を末尾の「決めたこと」まで `<commit>` で読み、決まっていれば 3 で閉じる。' <<<"$ex" \
    || m="$m [確かめ方の例に ADR の末尾まで読む行が無い]"
  grep -qF '「決めたこと」には、あとから日付つきで足した項があり、途中だけを読むと決まったものを「まだ決まっていない」と誤る。' <<<"$ex" \
    || m="$m [ADR の末尾まで読む理由の文が無い]"
  echo "$m"
}
miss=$(ad_miss "$tsk")
[ -z "$miss" ] && pass "triage: 「〜が決める」の項目は出どころの ADR の末尾の「決めたこと」まで読むと、skill の確かめ方の例が書く" \
  || fail "triage: ADR の末尾まで読む決まり:$miss"
# 検査が当たる場合があること: 行を消した写し・末尾まで読む語を消した写し・行を判定表の後ろへ動かした写しで落ちる
grep -vF '「〜が決める」「オーナーが決める」の形の項目は' "$tsk" >"$tmp/ad1.md"
sed 's/出どころの ADR を末尾の「決めたこと」まで/出どころの ADR を/' "$tsk" >"$tmp/ad2.md"
awk '/^「〜が決める」「オーナーが決める」の形の項目は/ { held = $0; next } { print } held != "" && /^\| 1 \| ゴールの外/ { print held; held = "" }' "$tsk" >"$tmp/ad3.md"
sed 's/「決めたこと」まで `<commit>` で読み/「決めたこと」まで読み/' "$tsk" >"$tmp/ad4.md"
ad_caught=0
for f in "$tmp/ad1.md" "$tmp/ad2.md" "$tmp/ad3.md" "$tmp/ad4.md"; do
  if [ -n "$(ad_miss "$f")" ]; then ad_caught=$((ad_caught + 1)); fi
done
[ "$ad_caught" = 4 ] && pass "triage: ADR の末尾まで読む検査は、行を消す・語を消す・判定表の後ろへ動かす・<commit> の語を消した写しで落ちる" \
  || fail "triage: ADR の末尾まで読む検査が、崩した写し 4 つのうち $ad_caught つでしか落ちない"
