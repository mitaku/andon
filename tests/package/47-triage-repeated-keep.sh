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
  # §5 より前（§1〜§4）は「2 回続けて keep」を名指さない。書き方（空白・全角の数字・漢数字・大文字）を変えても見る
  local before
  before=$(sed -n '/^## 5\. /q;p' "$1")
  grep -q '^## 5\. ' "$1" && grep -q '^## 3\. ' <<<"$before" || m="$m [§3 か §5 の見出しが読めない]"
  if grep -qiE '[2２二][[:space:]　]*回[[:space:]　]*続けて[[:space:]　]*[kｋ][eｅ][eｅ][pｐ]' <<<"$before"; then m="$m [§5 より前に 2 回続けて keep の行を仕分ける文が残る]"; fi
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
# 言い換えた箇条（見出しの語・太字なし・箇条の印・括弧・空白・全角の数字）・§4 に置いた箇条・§3 の見出しを崩して戻した箇条も落ちる
sed '/^- \*\*`unreadable`\*\*/i - **前の回の「2 回続けて keep」の行**（`next` の項目）: 元の項目に任せて close（done）。' "$tsk" >"$tmp/rk4.md"
sed '/^- \*\*`unreadable`\*\*/i - 前のトリアージの『２回続けて keep』の行は、判定表より先に close にする。' "$tsk" >"$tmp/rk5.md"
sed '/^- \*\*`unreadable`\*\*/i * 前の回の 「2 回 続けて KEEP」 の行は close。' "$tsk" >"$tmp/rk6.md"
sed '/^## 4\. /a - 前の回の「2 回続けて keep」の行は close にする。' "$tsk" >"$tmp/rk7.md"
sed -e 's/^## 3\. /## 3 /' -e '/^- \*\*`unreadable`\*\*/i - 前の回の「2 回続けて keep」の行は close にする。' "$tsk" >"$tmp/rk8.md"
rk_caught=0 rk_all=0
for f in "$tmp"/rk[1-8].md; do
  rk_all=$((rk_all + 1))
  if [ -n "$(rk_miss "$f")" ]; then rk_caught=$((rk_caught + 1)); fi
done
[ "$rk_all" = 8 ] && [ "$rk_caught" = 8 ] && pass "triage: 2 回続けて keep の検査は、Next の行の順を崩した写しと、§3 に前の回の行の仕分けを言い換えて戻した写しで落ちる" \
  || fail "triage: 2 回続けて keep の検査が、崩した写し $rk_all つのうち $rk_caught つでしか落ちない"
# Chief of Staff の手で済む項目は、cos_hand で言い切る（decisions/2026-12-22-triage-repeated-hand-work-stops-apply.md）。skill の §4 が
# 書き方を、§5 が済んだあとの書き直しを、手引きの 3 が済ませるか課題に切ることを書く。
hpb=package/skills/chief-of-staff/playbooks/triage.md
rh_miss() {
  local m='' s4 s5 p3
  s4=$(sed -n '/^## 4\. /,/^## 5\. /p' "$1")
  s5=$(sed -n '/^## 5\. /,$p' "$1")
  p3=$(sed -n '/^3\. \*\*報告が届いたら\*\*/,/^4\. /p' "$2")
  grep -qF -e '- `kept` のある項目を今回も `keep` にするなら、`cos_hand` を必ず書く。' <<<"$s4" || m="$m [§4 に cos_hand を必ず書く文が無い]"
  grep -qF '待つだけのもの（オーナーの答え・実例・PR のマージ・ほかの課題・外の直し）は `false`' <<<"$s4" || m="$m [§4 に待つだけのものを false にする文が無い]"
  grep -qF '実物で確かめて `close`・`closing: done`' <<<"$s5" || m="$m [§5 に済んだあと close に書き直す文が無い]"
  grep -qF '`cos_hand` が `true` の項目は、このターンで済ませるか、課題に切る' <<<"$p3" || m="$m [手引きの 3 に済ませるか課題に切る文が無い]"
  grep -qF '`cos_hand` が `null`（書いていない）の項目は `apply` が断らないので' <<<"$p3" || m="$m [手引きの 3 に書いていない項目の文が無い]"
  echo "$m"
}
miss=$(rh_miss "$tsk" "$hpb")
[ -z "$miss" ] && pass "triage: 続けて keep の項目に cos_hand を書き、Chief of Staff が済ませるか課題に切ると skill と手引きが書く" \
  || fail "triage: cos_hand の決まり:$miss"
# 検査が当たる場合があること: 決まりの行を消した写し 2 つと、手引きの行を 4 の下へ動かした写しで落ちる
sed '/^- `kept` のある項目を今回も/d' "$tsk" >"$tmp/rh1.md"
sed '/実物で確かめて `close`・`closing: done`/d' "$tsk" >"$tmp/rh2.md"
awk '/^   \*\*2 回続けて次回に回った、自分の手で済む項目を残さない/ { held = $0; next } { print } /^4\. / && held != "" { print held; held = "" }' "$hpb" >"$tmp/rh3.md"
[ -n "$(rh_miss "$tmp/rh1.md" "$hpb")" ] && [ -n "$(rh_miss "$tmp/rh2.md" "$hpb")" ] && [ -n "$(rh_miss "$tsk" "$tmp/rh3.md")" ] \
  && pass "triage: cos_hand の検査は、決まりの行を消した写しと段を動かした写しで落ちる" \
  || fail "triage: cos_hand の検査が、崩した写しで落ちない"
