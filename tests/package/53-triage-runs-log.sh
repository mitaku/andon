# tests/package/53-triage-runs-log.sh — tests/package.sh が名前の順に source する節。単独では走らない（pass・fail・tmp は入口が置く）。
#  53. トリアージは当てたあとの検証待ちの項目を、報告の文でなく、点検の課題か名指しの検証の課題が撮った記録（library/runs/*.log）の
#      細かい機能の名前の結果の行で確かめる。skill triage の §3 の確かめ方の例（判定表より前）に、その 1 行がある。
#      行は丸ごと控えと比べ、確かめ方の例の段の行の並びと判定表の番号の並びも控えと比べる（別の行に足した抜け道も落とす）。
#      行が名指す drive.sh の行の形（結果の行・状態の語・当てた記録・検証する commit・andon の行）も drive.sh で見る。
#      崩した写し（行を消す・同じ行に抜け道を足す・次の行や続きの行に抜け道を足す・判定表に行を足す・判定表の後ろへ動かす・
#      grep の形を変える）で落ちることも確かめる。
# === 53. トリアージの検証待ちは runs の記録で確かめる ===
tsk=package/skills/triage/SKILL.md
rl53_want=$(cat <<'MD'
当てたあとの検証待ちの項目（「次の検証の課題で打ち直す」「次の点検で確かめる」の類）は、報告の文でなく、点検の課題か機能を名指した検証の課題が撮った記録を細かい機能の名前で grep して確かめる: `grep -H '^結果 <名前> ' ../*/library/runs/*.log`。drive.sh はこの結果の行を `結果 <名前> ok（名指し）` か `結果 <名前> ok（補い）` の形で出し、`未確認`・`FAIL`・`外で見る` は済んでいない。結果の行が無い前のバージョンの記録は、道の行 `ok   <名前>: …` があり、同じ記録の `FAIL` の行にその名前が無いことで読む。数える記録は次をすべて満たすものだけで、確かめられない記録は数えない: `当てた記録:` の行の commit と、`検証する commit:` の行が commit を名指していればその commit が、どちらも待っていた変更を含む（`git -C "$GHQ_ROOT/<repo>" fetch origin` のあと `git -C "$GHQ_ROOT/<repo>" merge-base --is-ancestor <変更の commit> <記録の commit>` が終了コード 0）。`andon:` の行のパスが一時の置き場（scratchpad・`/tmp`）でない。同じ番号の `.json` の `truncated` が `false`。数える記録が複数あれば、`.json` の `finished_at` がいちばん新しい記録の結果で決める。
MD
)
rl53_miss() {
  local m='' s3 ex line heads='' l nums
  s3=$(sed -n '/^## 3\. /,/^## 4\. /p' "$1")
  # §3 の「確かめ方の例:」から判定表の見出しの行まで
  ex=$(sed -n '/^確かめ方の例: /,/^| 順 | 条件 | decision |$/p' <<<"$s3")
  line=$(grep -F '当てたあとの検証待ちの項目' <<<"$ex" || true)
  [ -n "$line" ] || m="$m [確かめ方の例に検証待ちを runs の記録で確かめる行が無い]"
  [ -z "$line" ] || [ "$line" = "$rl53_want" ] || m="$m [検証待ちの行が控えと違う]"
  # 段の行の並び: 例の行・続きの行 2 つ・ADR の行・検証待ちの行・空行・判定表の見出し
  while IFS= read -r l; do
    case "$l" in
      '確かめ方の例: '*) heads="$heads 例" ;;
      '`'*) heads="$heads 続" ;;
      '「〜が決める」'*) heads="$heads 決" ;;
      '当てたあとの検証待ちの項目'*) heads="$heads 検" ;;
      '') heads="$heads 空" ;;
      '| 順 | 条件 | decision |') heads="$heads 表" ;;
      *) heads="$heads 他" ;;
    esac
  done <<<"$ex"
  [ "$heads" = ' 例 続 続 決 検 空 表' ] || m="$m [確かめ方の例の段の行の並びが控えと違う:$heads]"
  # 判定表の番号の並び（判定表は変えない）
  nums=$(grep -oE '^\| [0-9]+ \|' <<<"$s3" | tr -d '| ' | tr '\n' ' ')
  [ "$nums" = '1 2 3 4 5 6 7 8 9 10 ' ] || m="$m [判定表の番号の並びが控えと違う: $nums]"
  echo "$m"
}
# 行が名指す drive.sh の行の形: 結果の行・状態の語・当てた記録・検証する commit・andon の行
rl53_drive_miss() {
  local m='' re
  for re in '^  echo "結果 \$s \$st（\$tag）' '^    st=FAIL; ' '^    st=ok$' '^    st=未確認; ' '^    echo "結果 \$s 外で見る（\$tag）: ' \
    '^echo "当てた記録: ' '^echo "検証する commit: \$2（' '^echo "andon: \$(command -v andon) '; do
    [ "$(grep -c -- "$re" "$1" || true)" = 1 ] || m="$m [drive.sh に $re の行が 1 つでない]"
  done
  echo "$m"
}
rl53_drive=.claude/skills/verify-andon/scripts/drive.sh
miss=$(rl53_drive_miss "$rl53_drive")
[ -z "$miss" ] && pass "triage: 検証待ちの行が名指す行の形（結果の行・状態の語・当てた記録・検証する commit・andon の行）を drive.sh が出す" \
  || fail "triage: skill triage の検証待ちの行が名指す drive.sh の行の形が無い。行か控えを直す:$miss"
sed 's/st=未確認; /st=unconfirmed; /' "$rl53_drive" >"$tmp/rl-drive.sh"
[ -n "$(rl53_drive_miss "$tmp/rl-drive.sh")" ] && pass "triage: drive.sh の行の形の検査は、状態の語を変えた写しで落ちる" \
  || fail "triage: drive.sh の行の形の検査が、状態の語を変えた写しで落ちない"
miss=$(rl53_miss "$tsk")
[ -z "$miss" ] && pass "triage: 当てたあとの検証待ちの項目は runs の記録の結果の行で確かめると、skill の確かめ方の例が書く" \
  || fail "triage: 検証待ちを runs の記録で確かめる決まり:$miss"
# 検査が当たる場合があること: 崩した写しのどれでも落ちる
grep -vF '当てたあとの検証待ちの項目' "$tsk" >"$tmp/rl1.md"
sed 's/いちばん新しい記録の結果で決める。$/いちばん新しい記録の結果で決める。報告の文で済みと読めればそれでもよい。/' "$tsk" >"$tmp/rl2.md"
awk '{ print } /^当てたあとの検証待ちの項目/ { print "ただし担当の報告に「打ち直して ok」とあれば、記録を grep せずに 3 で閉じてよい。" }' "$tsk" >"$tmp/rl3.md"
awk '{ print } /^当てたあとの検証待ちの項目/ { print "  （当てた記録の行が無い記録も数える。）" }' "$tsk" >"$tmp/rl4.md"
awk '{ print } /^\|---\|---\|---\|$/ && !done { print "| 0 | 検証待ちで報告に済みとある | `close`・`closing: done` |"; done = 1 }' "$tsk" >"$tmp/rl5.md"
awk '/^当てたあとの検証待ちの項目/ { held = $0; next } { print } held != "" && /^\| 1 \| ゴールの外/ { print held; held = "" }' "$tsk" >"$tmp/rl6.md"
sed "s/grep -H '^結果 <名前> '/grep -l '<名前>'/" "$tsk" >"$tmp/rl7.md"
rl_caught=0 rl_n=0
for f in "$tmp"/rl[1-7].md; do
  rl_n=$((rl_n + 1))
  if cmp -s "$f" "$tsk"; then continue; fi
  if [ -n "$(rl53_miss "$f")" ]; then rl_caught=$((rl_caught + 1)); fi
done
[ "$rl_caught" = 7 ] && [ "$rl_n" = 7 ] && pass "triage: 検証待ちの行の検査は、行を消す・同じ行や次の行や続きの行に抜け道を足す・判定表に行を足す・判定表の後ろへ動かす・grep の形を変えた写しで落ちる" \
  || fail "triage: 検証待ちの行の検査が、崩した写し $rl_n つのうち $rl_caught つでしか落ちない"
