# tests/package/47-triage-repeated-keep.sh — tests/package.sh が名前の順に source する節。単独では走らない（pass・fail・tmp は入口が置く）。
#  47. トリアージで 2 回続けて keep になった項目を、報告の Next の先頭に出す（decisions/2026-11-30-triage-repeated-keep-next.md）。
#      skill triage の §5 の報告の書式で、## Next の最初の行が「2 回続けて keep」の行で、apply を頼む行より前にある。
#      決まりの文が Next の先頭・Chief of Staff の手作業を先・key を書く・signal のタイトルを写さない・判定を変えない、を書く。
#      §2 が kept を書く。§3 は前の回のその行を仕分ける箇条を持たない（トリアージの課題の報告の Next は項目にならない。ADR-0071 決めたこと 2）。
#      崩した写し（Next の行の順を入れ替える・§3 に前の回のその行を仕分ける箇条を戻す）で落ちることも確かめる。
# === 47. トリアージの 2 回続けて keep（Next の先頭） ===
tsk=package/skills/triage/SKILL.md
rk_miss() {
  local m='' nxt
  # §5 の書式の ## Next の下の、最初の 2 つの行（コードの囲みの中）
  nxt=$(sed -n '/^## 5\. /,$p' "$1" | sed -n '/^## Next$/,/^## Remember$/p' | grep -E '^- ' | sed -n 1,2p)
  grep -qE '^- 2 回続けて keep（今回で <kept\+1> 回目）: .*（key: <key>）$' <<<"$(sed -n 1p <<<"$nxt")" || m="$m [Next の最初の行が 2 回続けて keep の行でない]"
  grep -qF -e '- Chief of Staff: andon triage apply' <<<"$(sed -n 2p <<<"$nxt")" || m="$m [apply の行が 2 回続けて keep の行の次でない]"
  grep -qF '`kept` があるもの（前の回も `keep`）を、`## Next` の先頭に1件1行で並べる' "$1" || m="$m [Next の先頭に並べる文が無い]"
  grep -qF '並びは、Chief of Staff が手を動かせば済むものを先に' "$1" || m="$m [手作業を先にする文が無い]"
  grep -qF '末尾には誰が何をすれば済むかと、項目の `key` を書く' "$1" || m="$m [key を書く文が無い]"
  grep -qF '`signal` の項目は、タイトル（外の人の文）を写さず' "$1" || m="$m [signal のタイトルを写さない文が無い]"
  grep -qF '`keep` の判定そのものは `kept` で変えない' "$1" || m="$m [判定を変えない文が無い]"
  # §3 は前の回の「2 回続けて keep」の行を仕分ける箇条を持たない（その行は次の回の項目にならない。ADR-0071 決めたこと 2）
  if grep -qE '^[[:space:]]*- \*\*前のトリアージの「2 回続けて keep」の行\*\*' <<<"$(sed -n '/^## 3\. /,/^## 4\. /p' "$1")"; then m="$m [§3 に前の回の 2 回続けて keep の行を仕分ける箇条が残る]"; fi
  if grep -qF '「済み: 元の項目 <key> の仕分けに任せた」' "$1"; then m="$m [前の回の 2 回続けて keep の行を done で閉じる文が残る]"; fi
  grep -qF '前の回で `keep` にした項目だけ `kept` も' "$1" || m="$m [§2 に kept が無い]"
  echo "$m"
}
miss=$(rk_miss "$tsk")
[ -z "$miss" ] && pass "triage: 2 回続けて keep の項目を Next の先頭に出し、§3 は前の回のその行を仕分ける箇条を持たないと skill が書く" \
  || fail "triage: 2 回続けて keep の決まり:$miss"
# 検査が当たる場合があること: Next の行の順を入れ替えた写し・§3 に前の回の行を仕分ける箇条を戻した写し・閉じる文だけを戻した写しで落ちる
awk '/^- 2 回続けて keep（今回で/ { held = $0; next } { print } held != "" && /^- Chief of Staff: andon triage apply/ { print held; held = "" }' "$tsk" >"$tmp/rk1.md"
sed '/^- \*\*`unreadable`\*\*/i - **前のトリアージの「2 回続けて keep」の行**（`next` の項目）: 判定表より先に当てる。' "$tsk" >"$tmp/rk2.md"
sed '/^- \*\*`unreadable`\*\*/i \  この行は `close`・`closing: done`「済み: 元の項目 <key> の仕分けに任せた」とする。' "$tsk" >"$tmp/rk3.md"
rk_caught=0
for f in "$tmp/rk1.md" "$tmp/rk2.md" "$tmp/rk3.md"; do
  if [ -n "$(rk_miss "$f")" ]; then rk_caught=$((rk_caught + 1)); fi
done
[ "$rk_caught" = 3 ] && pass "triage: 2 回続けて keep の検査は、Next の行の順を崩した写しと、§3 に前の回の行の仕分けを戻した写しで落ちる" \
  || fail "triage: 2 回続けて keep の検査が、崩した写し 3 つのうち $rk_caught つでしか落ちない"
