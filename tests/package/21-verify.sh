# tests/package/21-verify.sh — tests/package.sh が名前の順に source する節。単独では走らない（pass・fail・fm・tmp は入口が置き、前の節が置いた変数も使う）。
#  21. 点検と名指しの検証（ADR-0080 受け入れ条件 8。ADR-0035 受け入れ条件 13 の後半を読み替える）: CoS の手引き verify.md に、「当てたら」の節と
#      features.sh の行が無く、点検の報告を受ける手順と、機能を名指す検証の課題の雛形（同時に1つ・名指した機能だけ）があり、名指す検証の skill が在る。
#      依頼書の雛形は、地図を直す PR がレベル B で Review: off でもレビューが要ることと、gate が読む Must fix を書く。
# === 21. 点検と名指しの検証（ADR-0080 受け入れ条件 8・決めたこと 2・3） ===
# verify_miss <手引き>: CoS の手引きに、点検の報告を受ける手順と、名指しの検証の課題を切る手順と雛形がそろい、差分の検証の手が無いか
verify_miss() {
  local m='' k
  for k in '## 点検の報告が届いたら' '## 機能を名指して切る' '## 検証の課題の報告が届いたら' \
    '同時に動く検証の課題は1つ' 'select(.title | startswith("検証: "))' '差分から機能を引かない' \
    '読む skill: .claude/skills/verify-andon/SKILL.md' '   前の検証が見た commit: <当てた commit>' '   機能: <機能の名前>' \
    'kanban review <id> で返す' \
    '   レビュー: 地図を直す PR は .claude/skills/ の中なのでレベル B になり、Review: off でも gate が独立レビューを求める' '   - Review: off' '   - Must fix: major'; do
    grep -qF -- "$k" "$1" || m="$m [$k]"
  done
  # 当てるたびの差分の検証の手は残さない（ADR-0080 決めたこと 2）
  ! grep -q '^## 当てたら' "$1" || m="$m [「当てたら」の節がある]"
  ! grep -qF 'features.sh' "$1" || m="$m [features.sh の行がある]"
  echo "$m"
}
miss=$(verify_miss "$pb/verify.md")
# 手引きが名指すものが repo に在り、検証の skill が依頼書の同じ行を読む
[ -f .claude/skills/verify-andon/SKILL.md ] || miss="$miss [.claude/skills/verify-andon/SKILL.md が無い]"
grep -qF '前の検証が見た commit' .claude/skills/verify-andon/SKILL.md || miss="$miss [検証の skill が「前の検証が見た commit」を読まない]"
grep -q '^| 点検か検証の課題の報告が届いた.* | `verify.md` |$' "$cos" || miss="$miss [SKILL.md の目次に verify.md]"
[ -z "$miss" ] && pass "ADR-0080 A8: CoS の手引き verify.md に「当てたら」の節と features.sh の行が無く、点検の報告を受ける手順と、名指しの検証の課題（同時に1つ）の雛形がある" || fail "ADR-0080 A8:$miss"
# 検査が当たる場合があること: 同時に1つの行を消した手引きでは落ちる
grep -vF '同時に動く検証の課題は1つ' "$pb/verify.md" >"$tmp/verify.md"
[ -n "$(verify_miss "$tmp/verify.md")" ] && pass "ADR-0080 A8: 同時に1つの行が無い手引きは当たる（検査が見ている）" || fail "ADR-0080 A8: 検査が何も見ていない"
# 雛形のレビューの行を雛形の外（行頭の字下げ無し）へ動かした手引きと、Review を on にした手引きも当たる
sed -e 's/^   レビュー: /レビュー: /' "$pb/verify.md" >"$tmp/verify.md"
[ -n "$(verify_miss "$tmp/verify.md")" ] && pass "ADR-0080 A8: 雛形の外へ動かしたレビューの行は当たる（検査が見ている）" || fail "ADR-0080 A8: 雛形の外のレビューの行で通る"
sed -e 's/^   - Review: off$/   - Review: on/' "$pb/verify.md" >"$tmp/verify.md"
[ -n "$(verify_miss "$tmp/verify.md")" ] && pass "ADR-0080 A8: Review を on にした雛形は当たる（検査が見ている）" || fail "ADR-0080 A8: Review を on にした雛形で通る"
# 差分の検証の手を戻した手引きも当たる: 「当てたら」の節を足した写しと、features.sh を打つ行を足した写し
{ cat "$pb/verify.md"; printf '\n## 当てたら\n\n1. 差分から機能を引いて切る。\n'; } >"$tmp/verify.md"
[[ "$(verify_miss "$tmp/verify.md")" == *'[「当てたら」の節がある]'* ]] && pass "ADR-0080 A8: 「当てたら」の節を戻した手引きは当たる（検査が見ている）" || fail "ADR-0080 A8: 「当てたら」の節を戻した手引きで通る"
sed -e 's/^2\. \*\*名指す機能を決める。\*\* /&`bash scripts\/features.sh <始まり>..<当てた commit>` で引いた機能も足す。/' "$pb/verify.md" >"$tmp/verify.md"
grep -qF 'features.sh' "$tmp/verify.md" || fail "ADR-0080 A8: features.sh の行を足した写しを作れない（2 の行が無い）"
[[ "$(verify_miss "$tmp/verify.md")" == *'[features.sh の行がある]'* ]] && pass "ADR-0080 A8: features.sh を打つ行を戻した手引きは当たる（検査が見ている）" || fail "ADR-0080 A8: features.sh を打つ行を戻した手引きで通る"
