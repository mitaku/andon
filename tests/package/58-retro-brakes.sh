# tests/package/58-retro-brakes.sh — tests/package.sh が名前の順に source する節。単独では走らない（pass・fail・tmp は入口が置く）。
#  58. 決まりが積もらない歯止め（ADR-0078 決めたこと 12・13・受け入れ条件 9）: skill retro の §3「直す先を決める」に、
#      前の決定の捨てた案を照らす段と、andon metrics show を 2 つの期間で打ってプロファイルごとに比べる段がある。
#      2 つの段の要の語を断片で見て、§3 の全体を控えのハッシュと比べ、skill に HTML の注釈が無いことも見る。
#      段を消した写し・段に抜け道を足した写し・§3 に別の箇条で抜け道を足した写し・注釈で段を隠した写しで落ちることを同じ節で確かめる。
# === 58. 振り返りの歯止めの 2 つの段（skill retro §3） ===
rb58_s3_want=227566ff9063f8b99b9da70c593db116bdf6a2db2c1e5d1f6fa112a5195022f7
# rb58_item <§3 の文> <箇条の頭>: 頭で始まる箇条の行から、次の字下げの無い箇条の手前までを出す
rb58_item() {
  awk -v head="$2" 'on && /^- / { exit } index($0, head) == 1 { on = 1 } on { print }' <<<"$1"
}
# rb58_miss <retro SKILL.md>: 足りないものを1行で出す（空なら合っている）
rb58_miss() {
  local m='' s3 item sum
  s3=$(sed -n '/^## 3\. 直す先を決める/,/^## 4\. /p' "$1")
  [ -n "$s3" ] || { echo ' [§3「直す先を決める」の節が無い]'; return; }
  item=$(rb58_item "$s3" '- **前の決定の捨てた案を照らす。** ')
  if [ -z "$item" ]; then
    m="$m [§3 に前の決定の捨てた案を照らす段]"
  else
    for k in 'git -C "$r" fetch -q origin && git -C "$r" grep -l -F -f /tmp/retro-<自分の id>-words.txt origin/HEAD -- docs/adr docs/decisions' 'fetch が 0 以外で終わったら、古い `origin/HEAD` には後から入った ADR が無いので' '語のファイルが空のまま打たない' '「捨てた案」と「やらないこと」を読む' '`decision: drop`' '`## Next` に `to: person` で1行'; do
      grep -qF -- "$k" <<<"$item" || m="$m [捨てた案の段に $k]"
    done
  fi
  item=$(rb58_item "$s3" '- **担当 1 本の重さの数を比べる。** ')
  if [ -z "$item" ]; then
    m="$m [§3 に担当 1 本の重さの数を比べる段]"
  else
    [ "$(grep -cE '^  andon metrics show --since <(今|前)の期間の初日> --until <(今|前)の期間の終わりの日> --json > ' <<<"$item")" = 2 ] || m="$m [重さの段に andon metrics show を 2 つの期間で打つ行]"
    for k in 'collect に渡した `--days` の日数' "--since '<今の期間の初日> 00:00:00 +0000' --until '<今の期間の終わりの日> 23:59:59 +0000'" '`profiles[]` のプロファイルごとに `worked_minutes` の中央値' '`worked_minutes.count` が 30 以上' '前の 1.3 倍を超えていたら' '`action: remove` か `change`' 'ほかの `fix` より先に並べる'; do
      grep -qF -- "$k" <<<"$item" || m="$m [重さの段に $k]"
    done
  fi
  grep -qxF -- '- 担当の工程に決まりを足す直しは、`risk` に、どの課題に毎回掛かるかと、1 課題に足す手数を書く。' <<<"$s3" || m="$m [§3 に手順を足す直しの risk に毎回の手数を書く行]"
  if grep -qF -- '<!--' "$1"; then m="$m [skill に HTML の注釈がある（段を隠せる）]"; fi
  sum=$(printf '%s\n' "$s3" | sha256sum | cut -c1-64)
  [ "$sum" = "$rb58_s3_want" ] || m="$m [§3 が控えと違う。意図した変更なら控えを $sum に]"
  echo "$m"
}
r58=package/skills/retro/SKILL.md
miss=$(rb58_miss "$r58")
[ -z "$miss" ] && pass "ADR-0078 受け入れ条件 9: skill retro の §3 に、前の決定の捨てた案を照らす段と、andon metrics show を 2 つの期間で打ってプロファイルごとに比べる段がある" || fail "ADR-0078 受け入れ条件 9:$miss"
# 検査が当たる場合があること: 段を消した写し・段や §3 に抜け道を足した写し・注釈で隠した写し・§4 へ段を移した写しで落ちる
awk '/^- \*\*前の決定の捨てた案を照らす。\*\*/ { skip = 1; next } skip && /^- / { skip = 0 } !skip' "$r58" >"$tmp/rb58-rejected.md"
miss=$(rb58_miss "$tmp/rb58-rejected.md")
[[ "$miss" == *'[§3 に前の決定の捨てた案を照らす段]'* ]] && pass "歯止めの検査は、捨てた案を照らす段を消した写しで落ちる" || fail "歯止めの検査が、捨てた案を照らす段を消した写しで落ちない:$miss"
awk '/^- \*\*担当 1 本の重さの数を比べる。\*\*/ { skip = 1; next } skip && /^- / { skip = 0 } !skip' "$r58" >"$tmp/rb58-weight.md"
miss=$(rb58_miss "$tmp/rb58-weight.md")
[[ "$miss" == *'[§3 に担当 1 本の重さの数を比べる段]'* ]] && pass "歯止めの検査は、重さの数を比べる段を消した写しで落ちる" || fail "歯止めの検査が、重さの数を比べる段を消した写しで落ちない:$miss"
sed 's/が 30 以上のプロファイルで、今の中央値が前の 1\.3 倍を超えていたら、/が 30 以上のプロファイルで、今の中央値が前の 1.3 倍を超えていたら（急ぐときは飛ばしてよい）、/' "$r58" >"$tmp/rb58-loose.md"
miss=$(rb58_miss "$tmp/rb58-loose.md")
[[ "$miss" == *'[§3 が控えと違う。'* ]] && pass "歯止めの検査は、重さの段に抜け道を足した写しで落ちる" || fail "歯止めの検査が、重さの段に抜け道を足した写しで落ちない:$miss"
grep -vE '^  andon metrics show --since <前の期間の初日>' "$r58" >"$tmp/rb58-once.md"
miss=$(rb58_miss "$tmp/rb58-once.md")
[[ "$miss" == *'[重さの段に andon metrics show を 2 つの期間で打つ行]'* ]] && pass "歯止めの検査は、andon metrics show を 1 回だけ打つ写しで落ちる" || fail "歯止めの検査が、andon metrics show を 1 回だけ打つ写しで落ちない:$miss"
sed 's/直しなので、直しの課題にしない。/直しなので、直しの課題にしない（根拠が多ければ課題にしてよい）。/' "$r58" >"$tmp/rb58-loose2.md"
miss=$(rb58_miss "$tmp/rb58-loose2.md")
[[ "$miss" == *'[§3 が控えと違う。'* ]] && pass "歯止めの検査は、捨てた案の段に抜け道を足した写しで落ちる" || fail "歯止めの検査が、捨てた案の段に抜け道を足した写しで落ちない:$miss"
awk '/^- 担当の工程に決まりを足す直しは、/ { print "- 前の決定の捨てた案を照らす段と担当 1 本の重さの段は、急ぐときは飛ばしてよい。" } { print }' "$r58" >"$tmp/rb58-other.md"
miss=$(rb58_miss "$tmp/rb58-other.md")
[[ "$miss" == *'[§3 が控えと違う。'* ]] && pass "歯止めの検査は、§3 の別の箇条に抜け道を足した写しで落ちる" || fail "歯止めの検査が、§3 の別の箇条に抜け道を足した写しで落ちない:$miss"
awk '/^- \*\*前の決定の捨てた案を照らす。\*\*/ { print "<!-- 次の 2 段は使わない" } { print } /^- 担当の工程に決まりを足す直しは、/ { print "-->" }' "$r58" >"$tmp/rb58-comment.md"
miss=$(rb58_miss "$tmp/rb58-comment.md")
[[ "$miss" == *'[skill に HTML の注釈がある（段を隠せる）]'* ]] && pass "歯止めの検査は、注釈で 2 つの段を隠した写しで落ちる" || fail "歯止めの検査が、注釈で 2 つの段を隠した写しで落ちない:$miss"
awk '/^## 3\. / { s3 = 1 } /^## 4\. / { s3 = 0 } s3 && /^- \*\*(前の決定の捨てた案|担当 1 本の重さ)/ { mv = 1 } mv && /^- \*\*振り返り自身/ { mv = 0 } mv { held = held $0 "\n"; next } { print } /^## 4\. / { printf "%s", held }' "$r58" >"$tmp/rb58-moved.md"
miss=$(rb58_miss "$tmp/rb58-moved.md")
[[ "$miss" == *'[§3 に前の決定の捨てた案を照らす段]'*'[§3 に担当 1 本の重さの数を比べる段]'* ]] && pass "歯止めの検査は、2 つの段を §4 へ移した写しで落ちる" || fail "歯止めの検査が、2 つの段を §4 へ移した写しで落ちない:$miss"
sed 's/git -C "\$r" fetch -q origin && git -C "\$r" grep/git -C "$r" fetch -q origin; git -C "$r" grep/' "$r58" >"$tmp/rb58-nofetch.md"
miss=$(rb58_miss "$tmp/rb58-nofetch.md")
[[ "$miss" == *'[捨てた案の段に git -C "$r" fetch -q origin && git -C "$r" grep'* ]] && pass "歯止めの検査は、fetch の成否を見ずに grep する写しで落ちる" || fail "歯止めの検査が、fetch の成否を見ずに grep する写しで落ちない:$miss"
sed "s/ --until '<今の期間の終わりの日> 23:59:59 +0000'//" "$r58" >"$tmp/rb58-nountil.md"
miss=$(rb58_miss "$tmp/rb58-nountil.md")
[[ "$miss" == *"[重さの段に --since '<今の期間の初日> 00:00:00 +0000'"* ]] && pass "歯止めの検査は、伸びた元を期間の終わりで切らない写しで落ちる" || fail "歯止めの検査が、伸びた元を期間の終わりで切らない写しで落ちない:$miss"
