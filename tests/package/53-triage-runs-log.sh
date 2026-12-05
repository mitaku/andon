# tests/package/53-triage-runs-log.sh — tests/package.sh が名前の順に source する節。単独では走らない（pass・fail・tmp は入口が置く）。
#  53. トリアージは当てたあとの検証待ちの項目を、報告の文でなく、検証の課題が撮った記録（library/runs/*.log）の
#      細かい機能の名前の結果の行で確かめる。skill triage の §3 の確かめ方の例（判定表より前）に、その 1 行がある。
#      行は丸ごと控えと比べる（同じ行に足した抜け道も落とす）。
#      崩した写し（行を消す・同じ行に抜け道を足す・判定表の後ろへ動かす・grep の形を変える）で落ちることも確かめる。
# === 53. トリアージの検証待ちは runs の記録で確かめる ===
tsk=package/skills/triage/SKILL.md
rl53_want=$(cat <<'MD'
当てたあとの検証待ちの項目（「次の検証の課題で打ち直す」の類）は、報告の文でなく、検証の課題が撮った記録を細かい機能の名前で grep して確かめる: `grep -H '^結果 <名前> ' ../*/library/runs/*.log`。drive.sh はこの結果の行を `結果 <名前> ok（名指し）` か `結果 <名前> ok（補い）` の形で出し、`未確認`・`FAIL`・`外で見る` は済んでいない。結果の行が無い前のバージョンの記録は、道の行 `ok   <名前>: …` があり、同じ記録の `FAIL` の行にその名前が無いことで読む。ok の記録は、同じファイルの `当てた記録:` の行の commit が待っていた変更を含むか（`git -C "$GHQ_ROOT/<repo>" merge-base --is-ancestor <変更の commit> <記録の commit>`）も確かめ、含まない古い記録は数えない。
MD
)
rl53_miss() {
  local m='' ex line
  # §3 の「確かめ方の例:」から判定表の見出しの行の手前まで
  ex=$(sed -n '/^## 3\. /,/^## 4\. /p' "$1" | sed -n '/^確かめ方の例: /,/^| 順 | 条件 | decision |$/p')
  line=$(grep -F '当てたあとの検証待ちの項目' <<<"$ex" || true)
  [ -n "$line" ] || { echo ' [確かめ方の例に検証待ちを runs の記録で確かめる行が無い]'; return; }
  [ "$line" = "$rl53_want" ] || m="$m [検証待ちの行が控えと違う]"
  echo "$m"
}
# 控えの行が drive.sh の出す結果の行の形と合うこと（「結果 <名前> <状態>（<名指し|補い>）」）
rl53_drive=.claude/skills/verify-andon/scripts/drive.sh
rl53_shape=$(grep -c '^  echo "結果 \$s \$st（\$tag）' "$rl53_drive" || true)
[ "$rl53_shape" = 1 ] && pass "triage: 検証待ちの行が名指す結果の行の形を drive.sh が出す" \
  || fail "triage: drive.sh が「結果 <名前> <状態>（<名指し|補い>）」の行を出さない（$rl53_shape 行）。skill triage の検証待ちの行を直す"
miss=$(rl53_miss "$tsk")
[ -z "$miss" ] && pass "triage: 当てたあとの検証待ちの項目は runs の記録の結果の行で確かめると、skill の確かめ方の例が書く" \
  || fail "triage: 検証待ちを runs の記録で確かめる決まり:$miss"
# 検査が当たる場合があること: 行を消した写し・同じ行に抜け道を足した写し・判定表の後ろへ動かした写し・grep の形を変えた写しで落ちる
grep -vF '当てたあとの検証待ちの項目' "$tsk" >"$tmp/rl1.md"
sed 's/含まない古い記録は数えない。$/含まない古い記録は数えない。報告の文で済みと読めればそれでもよい。/' "$tsk" >"$tmp/rl2.md"
awk '/^当てたあとの検証待ちの項目/ { held = $0; next } { print } held != "" && /^\| 1 \| ゴールの外/ { print held; held = "" }' "$tsk" >"$tmp/rl3.md"
sed "s/grep -H '^結果 <名前> '/grep -l '<名前>'/" "$tsk" >"$tmp/rl4.md"
rl_caught=0
for f in "$tmp/rl1.md" "$tmp/rl2.md" "$tmp/rl3.md" "$tmp/rl4.md"; do
  if cmp -s "$f" "$tsk"; then continue; fi
  if [ -n "$(rl53_miss "$f")" ]; then rl_caught=$((rl_caught + 1)); fi
done
[ "$rl_caught" = 4 ] && pass "triage: 検証待ちの行の検査は、行を消す・抜け道を足す・判定表の後ろへ動かす・grep の形を変えた写しで落ちる" \
  || fail "triage: 検証待ちの行の検査が、崩した写し 4 つのうち $rl_caught つでしか落ちない"
