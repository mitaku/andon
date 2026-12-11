# tests/package/58-retro-brakes.sh — tests/package.sh が名前の順に source する節。単独では走らない（pass・fail・tmp は入口が置く）。
#  58. 決まりが積もらない歯止め（ADR-0078 決めたこと 12・13・受け入れ条件 9）: skill retro の §3「直す先を決める」に、
#      前の決定の捨てた案を照らす段と、andon metrics show を 2 つの期間で打ってプロファイルごとに比べる段がある。
#      段の箇条を丸ごと控えのハッシュと比べ、要の語を断片でも見る。段を消した写しと、段に抜け道を足した写しで落ちることを同じ節で確かめる。
# === 58. 振り返りの歯止めの 2 つの段（skill retro §3） ===
rb58_rejected_want=ee07af9dc4ed6c520de033eef854595352f1f0ea1b71e20df6f477aae17cd92d
rb58_weight_want=bb6002281c454037d5e1d78504d28a85aaa746bc47b9a9a4f43c526cbe8a57d4
# rb58_item <§3 の文> <箇条の1行目>: 箇条の1行目から、次の字下げの無い箇条の手前までを出す
rb58_item() {
  awk -v head="$2" 'on && /^- / { exit } $0 == head { on = 1 } on { print }' <<<"$1"
}
# rb58_miss <retro SKILL.md>: 足りないものを1行で出す（空なら合っている）
rb58_miss() {
  local m='' s3 item sum
  s3=$(sed -n '/^## 3\. 直す先を決める/,/^## 4\. /p' "$1")
  [ -n "$s3" ] || { echo ' [§3「直す先を決める」の節が無い]'; return; }
  item=$(rb58_item "$s3" '- **前の決定の捨てた案を照らす。** 直しが担当かレビュアーか Chief of Staff の手順を足すときは、直しの課題にする前に、その決まりを決めた ADR と決定の記録を探す。直す先が skill の文でも、検査でも、command の守りでも、同じに照らす。直す先のパスと決まりの語を1行に1つずつ一時の置き場のファイル（`/tmp/retro-<自分の id>-words.txt`）に書き、直す先の repo の既定の branch の木で探す:')
  if [ -z "$item" ]; then
    m="$m [§3 に前の決定の捨てた案を照らす段]"
  else
    for k in 'git -C "$r" grep -l -F -f /tmp/retro-<自分の id>-words.txt origin/HEAD -- docs/adr docs/decisions' '「捨てた案」と「やらないこと」を読む' '`decision: drop`' '`## Next` に `to: person` で1行'; do
      grep -qF -- "$k" <<<"$item" || m="$m [捨てた案の段に $k]"
    done
    sum=$(printf '%s\n' "$item" | sha256sum | cut -c1-64)
    [ "$sum" = "$rb58_rejected_want" ] || m="$m [捨てた案の段が控えと違う。意図した変更なら控えを $sum に]"
  fi
  item=$(rb58_item "$s3" '- **担当 1 本の重さの数を比べる。** 毎回、集めた期間（collect の出力の `until` の日付〈UTC〉で終わる `days` 日）と、その直前の同じ日数の期間で、今ある `andon metrics show` を2回打つ:')
  if [ -z "$item" ]; then
    m="$m [§3 に担当 1 本の重さの数を比べる段]"
  else
    [ "$(grep -cE '^  andon metrics show --since <(今|前)の期間の初日> --until <(今|前)の期間の終わりの日> --json > ' <<<"$item")" = 2 ] || m="$m [重さの段に andon metrics show を 2 つの期間で打つ行]"
    for k in '`profiles[]` のプロファイルごとに `worked_minutes` の中央値' '`worked_minutes.count` が 30 以上' '前の 1.3 倍を超えていたら' '`action: remove` か `change`' 'ほかの `fix` より先に並べる'; do
      grep -qF -- "$k" <<<"$item" || m="$m [重さの段に $k]"
    done
    grep -qxF -- '- 担当の工程に決まりを足す直しは、`risk` に、どの課題に毎回掛かるかと、1 課題に足す手数を書く。' <<<"$s3" || m="$m [§3 に手順を足す直しの risk に毎回の手数を書く行]"
    sum=$(printf '%s\n' "$item" | sha256sum | cut -c1-64)
    [ "$sum" = "$rb58_weight_want" ] || m="$m [重さの段が控えと違う。意図した変更なら控えを $sum に]"
  fi
  echo "$m"
}
r58=package/skills/retro/SKILL.md
miss=$(rb58_miss "$r58")
[ -z "$miss" ] && pass "ADR-0078 受け入れ条件 9: skill retro の §3 に、前の決定の捨てた案を照らす段と、andon metrics show を 2 つの期間で打ってプロファイルごとに比べる段がある" || fail "ADR-0078 受け入れ条件 9:$miss"
# 検査が当たる場合があること: 段を消した写し・段に抜け道を足した写し・§4 へ段を移した写しで落ちる
awk '/^- \*\*前の決定の捨てた案を照らす。\*\*/ { skip = 1; next } skip && /^- / { skip = 0 } !skip' "$r58" >"$tmp/rb58-rejected.md"
miss=$(rb58_miss "$tmp/rb58-rejected.md")
[[ "$miss" == *'[§3 に前の決定の捨てた案を照らす段]'* ]] && pass "歯止めの検査は、捨てた案を照らす段を消した写しで落ちる" || fail "歯止めの検査が、捨てた案を照らす段を消した写しで落ちない:$miss"
awk '/^- \*\*担当 1 本の重さの数を比べる。\*\*/ { skip = 1; next } skip && /^- / { skip = 0 } !skip' "$r58" >"$tmp/rb58-weight.md"
miss=$(rb58_miss "$tmp/rb58-weight.md")
[[ "$miss" == *'[§3 に担当 1 本の重さの数を比べる段]'* ]] && pass "歯止めの検査は、重さの数を比べる段を消した写しで落ちる" || fail "歯止めの検査が、重さの数を比べる段を消した写しで落ちない:$miss"
sed 's/が 30 以上のプロファイルで、今の中央値が前の 1\.3 倍を超えていたら、/が 30 以上のプロファイルで、今の中央値が前の 1.3 倍を超えていたら（急ぐときは飛ばしてよい）、/' "$r58" >"$tmp/rb58-loose.md"
miss=$(rb58_miss "$tmp/rb58-loose.md")
[[ "$miss" == *'[重さの段が控えと違う。'* ]] && pass "歯止めの検査は、重さの段に抜け道を足した写しで落ちる" || fail "歯止めの検査が、重さの段に抜け道を足した写しで落ちない:$miss"
grep -vE '^  andon metrics show --since <前の期間の初日>' "$r58" >"$tmp/rb58-once.md"
miss=$(rb58_miss "$tmp/rb58-once.md")
[[ "$miss" == *'[重さの段に andon metrics show を 2 つの期間で打つ行]'* ]] && pass "歯止めの検査は、andon metrics show を 1 回だけ打つ写しで落ちる" || fail "歯止めの検査が、andon metrics show を 1 回だけ打つ写しで落ちない:$miss"
sed 's/直しなので、直しの課題にしない。/直しなので、直しの課題にしない（根拠が多ければ課題にしてよい）。/' "$r58" >"$tmp/rb58-loose2.md"
miss=$(rb58_miss "$tmp/rb58-loose2.md")
[[ "$miss" == *'[捨てた案の段が控えと違う。'* ]] && pass "歯止めの検査は、捨てた案の段に抜け道を足した写しで落ちる" || fail "歯止めの検査が、捨てた案の段に抜け道を足した写しで落ちない:$miss"
awk '/^## 3\. / { s3 = 1 } /^## 4\. / { s3 = 0 } s3 && /^- \*\*(前の決定の捨てた案|担当 1 本の重さ)/ { mv = 1 } mv && /^- \*\*振り返り自身/ { mv = 0 } mv { held = held $0 "\n"; next } { print } /^## 4\. / { printf "%s", held }' "$r58" >"$tmp/rb58-moved.md"
miss=$(rb58_miss "$tmp/rb58-moved.md")
[[ "$miss" == *'[§3 に前の決定の捨てた案を照らす段]'*'[§3 に担当 1 本の重さの数を比べる段]'* ]] && pass "歯止めの検査は、2 つの段を §4 へ移した写しで落ちる" || fail "歯止めの検査が、2 つの段を §4 へ移した写しで落ちない:$miss"
