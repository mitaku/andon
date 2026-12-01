# tests/package/48-stall-gh-allowed.sh — tests/package.sh が名前の順に source する節。単独では走らない（pass・fail・tmp は入口が置く）。
#  48. Chief of Staff の手引き gate.md の「予約した PR が進まないとき」の節が Chief of Staff に打たせる gh の command は、
#      どれも package/settings.json の allow に在る（ADR-0068 決めたこと 14）。許可に無い command を勧めると、Chief of Staff は許可の確認で止まる。
#      「打てない」と書いた文の command（オーナーに画面で頼む手の説明）は数えない。
#      許可に無い command を打たせる文を足した写しと、節の見出しを変えた写しで落ちることも確かめる。
# === 48. 予約した PR が進まないときの gh の command が許可に在る ===
stall_gh_miss() {
  local m='' sec cmd
  sec=$(sed -n '/^## 予約した PR が進まないとき$/,/^## /p' "$1" | sed '$d')
  [ -n "$sec" ] || { echo " [節「予約した PR が進まないとき」が無い]"; return; }
  # 文（「。」で区切る）ごとに見て、「打てない」と書いた文を外し、バッククォートの中の gh <名詞> <動詞> を拾う
  while IFS= read -r cmd; do
    [ -n "$cmd" ] || continue
    jq -e --arg c "$cmd" 'any(.permissions.allow[]; . == "Bash(\($c):*)")' "$2" >/dev/null || m="$m [$cmd が allow に無い]"
  done < <(sed 's/。/\n/g' <<<"$sec" | grep -v '打てない' | grep -oE '`gh [a-z-]+ [a-z-]+' | tr -d '`' | sort -u)
  grep -qE '`gh run (list|view) ' <<<"$sec" || m="$m [節に gh run list・view の手が無い]"
  echo "$m"
}
pbg=package/skills/chief-of-staff/playbooks/gate.md
miss=$(stall_gh_miss "$pbg" package/settings.json)
[ -z "$miss" ] && pass "gate.md の予約した PR が進まないときの節が Chief of Staff に打たせる gh の command は、どれも settings.json の allow に在る" \
  || fail "gate.md の予約した PR が進まないときの gh の command:$miss"
# 検査が当たる場合があること: 許可に無い command を打たせる文を節に足した写し・節の見出しを変えた写しで落ちる
sed 's/^2\. \*\*main の検査が落ちている\*\*/&。`gh run rerun 1 --failed` で回し直す/' "$pbg" >"$tmp/stall-rerun.md"
grep -q 'gh run rerun 1 --failed` で回し直す' "$tmp/stall-rerun.md" || fail "48 の写し（gh run rerun を足す）が作れていない"
grep -qF '[gh run rerun が allow に無い]' <<<"$(stall_gh_miss "$tmp/stall-rerun.md" package/settings.json)" \
  && pass "48 は許可に無い gh run rerun を打たせる写しで落ちる" || fail "48 が許可に無い gh run rerun を打たせる写しを通す"
sed 's/^## 予約した PR が進まないとき$/## 予約が進まない/' "$pbg" >"$tmp/stall-head.md"
grep -qF '[節「予約した PR が進まないとき」が無い]' <<<"$(stall_gh_miss "$tmp/stall-head.md" package/settings.json)" \
  && pass "48 は節の見出しを変えた写しで落ちる" || fail "48 が節の見出しを変えた写しを通す"
