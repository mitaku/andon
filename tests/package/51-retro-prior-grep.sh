# tests/package/51-retro-prior-grep.sh — tests/package.sh が名前の順に source する節。単独では走らない（pass・fail・tmp は入口が置く）。
#  51. skill retro の前例を引く command は、探す言葉を shell の command として実行せず、字面で探す。
# === 51. 振り返りの前例の grep（skill retro） ===
# rg51_miss <retro SKILL.md>: command の塊を取り出し、shell の記号を含む言葉を置いて実行し、足りないものを1行で出す（空なら合っている）
rg51_miss() {
  local d="$tmp/rg51" m='' word block out
  rm -rf "$d"; mkdir -p "$d/issues/self" "$d/issues/old/library"
  printf '{"summaries":[{"id":"old"}]}\n' >"$d/in.json"
  block=$(awk '/^```/ { if (on && index(buf, ".summaries[].id")) { printf "%s", buf; exit } on = !on; buf = ""; next } on { buf = buf $0 "\n" }' "$1")
  [ -n "$block" ] || { echo ' [前例を引く command の塊が無い]'; return; }
  block=${block//'/tmp/retro-<自分の id>.json'/"$d/in.json"}
  for word in "'; touch pwned; #" '"; touch pwned; #' '$(touch pwned)' '`touch pwned`' 'a\' '-v' 'x.*[' 'RETRO_WORD; touch pwned'; do
    printf 'before %s after\n' "$word" >"$d/issues/old/report.md"
    printf 'other\n' >"$d/issues/old/library/journal.md"
    out=$(cd "$d/issues/self" && bash -c "${block//'<跡の言葉>'/"$word"}" 2>&1)
    if [ -e "$d/issues/self/pwned" ]; then m="$m [実行された: $word]"; rm -f "$d/issues/self/pwned"; fi
    [[ "$out" == "../old/report.md:1:before $word after" ]] || m="$m [字面で当たらない: $word]"
  done
  echo "$m"
}
miss=$(rg51_miss package/skills/retro/SKILL.md)
[ -z "$miss" ] && pass "skill retro の前例を引く command は、探す言葉を実行せず字面で探す" || fail "振り返りの前例の grep:$miss"
# 検査が当たる場合があること: 言葉を単一引用符で command の行に埋める形の写しでは落ちる
cat >"$tmp/rg51.md" <<'MD'
```
jq -r '.summaries[].id | "../\(.)/report.md", "../\(.)/library/journal.md"' /tmp/retro-<自分の id>.json | xargs -r grep -nH -E -e '<跡の言葉>' --
```
MD
miss=$(rg51_miss "$tmp/rg51.md")
[[ "$miss" == *'[実行された: '* ]] && pass "前例の grep の検査は、言葉を command の行に埋める写しで落ちる" || fail "前例の grep の検査が、言葉を埋める写しで落ちない:$miss"
