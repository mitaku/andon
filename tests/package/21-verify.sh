# tests/package/21-verify.sh — tests/package.sh が名前の順に source する節。単独では走らない（pass・fail・fm・tmp は入口が置き、前の節が置いた変数も使う）。
#  21. 点検と名指しの検証（ADR-0080 受け入れ条件 8。ADR-0035 受け入れ条件 13 の後半を読み替える）: CoS の手引き verify.md に、「当てたら」の節と
#      features.sh の行が無く、点検の報告を受ける手順と、機能を名指す検証の課題の雛形（同時に1つ・名指した機能だけ）があり、名指す検証の skill が在る。
#      依頼書の雛形は、地図を直す PR がレベル B で Review: off でもレビューが要ることと、gate が読む Must fix を書く。
# === 21. 点検と名指しの検証（ADR-0080 受け入れ条件 8・決めたこと 2・3） ===
# 見出しの並び（別の見出しで差分の検証の節を戻すと落ちる）と、切る条件の段（見出しから 1 の手前まで。丸ごと比べる）
verify_heads_want=$(printf '%s\n' '## 点検の報告が届いたら' '## 機能を名指して切る' '## 検証の課題の報告が届いたら')
verify_cut_want=$(cat <<'MD'
## 機能を名指して切る

セルへ当てたら、当てた範囲にマージした変更のうち、Chief Engineer の文書の受け入れ条件がセルへ当てたあとの確かめを証拠にするものが無いかを見る（文書の受け入れ条件の証拠の欄と、その文書から切った課題の依頼書の完了条件で見る）。切るのは次のどちらかのときだけ。セルへ当てただけでは切らない。

- Chief Engineer の文書の受け入れ条件が、セルへ当てたあとの確かめを証拠にしていて、その変更をセルへ当てたとき。
- オーナーか自分が、当てた変更をセルの本物で確かめる要があると見たとき。
MD
)
verify_row_want='| マージした変更をセルへ当てた（当てたあとの確かめを求める受け入れ条件があるか）・点検か検証の課題の報告が届いた | `verify.md` |'
# verify_miss <手引き>: CoS の手引きに、点検の報告を受ける手順と、名指しの検証の課題を切る手順と雛形がそろい、差分の検証の手が無いか
# 検証の課題が同時に 1 つであること（ADR-0035 決めたこと 9 の生きている所）も見る
verify_miss() {
  local m='' k
  for k in '同時に動く検証の課題は1つ' 'select(.title | startswith("検証: "))' '差分から機能を引かない' \
    '3 で切る課題に `--after <出た id>` を付けて並べる' \
    '読む skill: .claude/skills/verify-andon/SKILL.md' '   前の検証が見た commit: <当てた commit>' '   機能: <機能の名前>' '   細かい機能: ' \
    '1 の 3 で機能が出なくても終えず' 'kanban review <id> で返す' \
    '   レビュー: 地図を直す PR は .claude/skills/ の中なのでレベル B になり、Review: off でも gate が独立レビューを求める' '   - Review: off' '   - Must fix: major'; do
    grep -qF -- "$k" "$1" || m="$m [$k]"
  done
  [ "$(grep '^## ' "$1")" = "$verify_heads_want" ] || m="$m [見出しの並びが控えと違う]"
  [ "$(sed -n '/^## 機能を名指して切る$/,/^1\. /p' "$1" | sed '$d')" = "$verify_cut_want" ] || m="$m [切る条件の段が控えと違う]"
  # 当てるたびの差分の検証の手は残さない（ADR-0080 決めたこと 2）
  ! grep -qE 'features\.sh|scripts/features' "$1" || m="$m [features.sh の行がある]"
  ! grep -qF '変えたら動かすパス' "$1" || m="$m [差分から機能を引く語がある]"
  echo "$m"
}
# verify_row_miss <CoS の SKILL.md>: 目次の verify.md の行が控えと同じか
verify_row_miss() { grep -qxF -- "$verify_row_want" "$1" || echo " [SKILL.md の目次の verify.md の行が控えと違う]"; }
miss=$(verify_miss "$pb/verify.md")$(verify_row_miss "$cos")
# 手引きが名指すものが repo に在り、検証の skill が依頼書の同じ行を読む
[ -f .claude/skills/verify-andon/SKILL.md ] || miss="$miss [.claude/skills/verify-andon/SKILL.md が無い]"
grep -qF '前の検証が見た commit' .claude/skills/verify-andon/SKILL.md || miss="$miss [検証の skill が「前の検証が見た commit」を読まない]"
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
[[ "$(verify_miss "$tmp/verify.md")" == *'[見出しの並びが控えと違う]'* ]] && pass "ADR-0080 A8: 「当てたら」の節を戻した手引きは当たる（検査が見ている）" || fail "ADR-0080 A8: 「当てたら」の節を戻した手引きで通る"
# 別の見出しと別の語で戻した写し（「## 当てたとき」に、scripts/features で引くと書く）も当たる
{ cat "$pb/verify.md"; printf '\n## 当てたとき\n\n1. scripts/features で引き、出た機能で切る。\n'; } >"$tmp/verify.md"
[[ "$(verify_miss "$tmp/verify.md")" == *'[見出しの並びが控えと違う]'* ]] && pass "ADR-0080 A8: 別の見出しで差分の検証の節を戻した手引きは当たる（検査が見ている）" || fail "ADR-0080 A8: 別の見出しで差分の検証の節を戻した手引きで通る"
# 切る条件の箇条に、差分が地図に当たったときを足した写しも当たる
sed -e 's/^- オーナーか自分が、当てた変更をセルの本物で確かめる要があると見たとき。$/&\n- セルへ当てて、差分が検証の地図の機能に当たったとき。/' "$pb/verify.md" >"$tmp/verify.md"
grep -qF '差分が検証の地図の機能に当たったとき' "$tmp/verify.md" || fail "ADR-0080 A8: 切る条件を足した写しを作れない（条件の箇条が無い）"
[[ "$(verify_miss "$tmp/verify.md")" == *'[切る条件の段が控えと違う]'* ]] && pass "ADR-0080 A8: 切る条件に差分が地図に当たったときを足した手引きは当たる（検査が見ている）" || fail "ADR-0080 A8: 切る条件に差分の検証を足した手引きで通る"
# 動いている検証の課題があると頼みを捨てる写し（--after で並べない）も当たる
sed -e 's/3 で切る課題に `--after <出た id>` を付けて並べる/ここで終える/' "$pb/verify.md" >"$tmp/verify.md"
[ -n "$(verify_miss "$tmp/verify.md")" ] && pass "ADR-0080 A8: 動いている検証の課題があると頼みを捨てる手引きは当たる（検査が見ている）" || fail "ADR-0080 A8: 頼みを捨てる手引きで通る"
# 目次の行を、当てたことを起点にしない形や、点検の報告を落とした形に変えた写しも当たる
sed -e 's/^| マージした変更をセルへ当てた（当てたあとの確かめを求める受け入れ条件があるか）・/| /' "$cos" >"$tmp/cos.md"
[ -n "$(verify_row_miss "$tmp/cos.md")" ] && pass "ADR-0080 A8: 目次の行から当てたときを外した写しは当たる（検査が見ている）" || fail "ADR-0080 A8: 目次の行から当てたときを外した写しで通る"
sed -e 's/・点検か検証の課題の報告が届いた | `verify.md` |$/・検証の課題の報告が届いた | `verify.md` |/' "$cos" >"$tmp/cos.md"
[ -n "$(verify_row_miss "$tmp/cos.md")" ] && pass "ADR-0080 A8: 目次の行から点検の報告を外した写しは当たる（検査が見ている）" || fail "ADR-0080 A8: 目次の行から点検の報告を外した写しで通る"
sed -e 's/^2\. \*\*名指す機能を決める。\*\* /&`bash scripts\/features.sh <始まり>..<当てた commit>` で引いた機能も足す。/' "$pb/verify.md" >"$tmp/verify.md"
grep -qF 'features.sh' "$tmp/verify.md" || fail "ADR-0080 A8: features.sh の行を足した写しを作れない（2 の行が無い）"
[[ "$(verify_miss "$tmp/verify.md")" == *'[features.sh の行がある]'* ]] && pass "ADR-0080 A8: features.sh を打つ行を戻した手引きは当たる（検査が見ている）" || fail "ADR-0080 A8: features.sh を打つ行を戻した手引きで通る"
