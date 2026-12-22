# tests/package/53-triage-runs-log.sh — tests/package.sh が名前の順に source する節。単独では走らない（pass・fail・tmp は入口が置く）。
#  53. トリアージが当てたあとの検証待ちの項目を確かめるときに grep する、drive.sh の記録の行の形（結果の行・状態の語・当てた記録・
#      検証する commit・andon の行）を drive.sh が出す。崩した写しで落ちることも確かめる。skill triage の文は見ない。
# === 53. トリアージが読む drive.sh の行の形 ===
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
