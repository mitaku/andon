# tests/package/64-retro-read-size.sh — tests/package.sh が名前の順に source する節。単独では走らない（pass・fail・tmp は入口が置く）。
#  64. 手引き playbooks/retro.md の 3 が書く「開いている縮める課題を探す」command（ADR-0084 決めたこと 8、受け入れ条件 5）を、偽の kanban で
#      打って見る。段と行の文は控えと比べない。
# === 64. 開いている縮める課題を探す command（手引き retro.md の 3） ===
p64=package/skills/chief-of-staff/playbooks/retro.md
# 一覧を読めない回（kanban が失敗して出力が空・0 で終わって出力が空・一覧でない JSON）に 0 で終わると、開いている課題が無いと読めて
# 2 件目を切るので、0 以外で終わることを見る。title の無い課題があっても、開いている縮める課題の id を出して 0 で終わることも見る。
# rs64_cmd_miss <playbooks/retro.md>: 合わないものを1行で出す（空なら合っている）
rs64_cmd_miss() {
  local line cmd m='' c out rc
  line=$(grep -F '「毎回読む文を縮める:」で始まる行があれば' "$1")
  cmd=${line#*先に \`}
  cmd=${cmd%%\` で開いている縮める課題を探し*}
  { [ -n "$cmd" ] && [ "$cmd" != "$line" ]; } || { echo ' [手引きに開いている縮める課題を探す command]'; return; }
  mkdir -p "$tmp/rs64-bin"
  for c in fail-empty ok-empty ok-object open; do
    case $c in
      fail-empty) printf '#!/bin/sh\nexit 1\n' ;;
      ok-empty) printf '#!/bin/sh\nexit 0\n' ;;
      ok-object) printf '#!/bin/sh\necho "{}"\n' ;;
      open) printf '#!/bin/sh\necho %s\n' "'[{\"id\":\"X-1\",\"title\":null},{\"id\":\"X-2\",\"title\":\"毎回読む文を縮める: 線 75000 字\"}]'" ;;
    esac >"$tmp/rs64-bin/kanban"
    chmod +x "$tmp/rs64-bin/kanban"
    out=$(PATH="$tmp/rs64-bin:$PATH" bash -c "$cmd" 2>/dev/null </dev/null); rc=$?
    if [ "$c" = open ]; then
      { [ "$rc" = 0 ] && [ "$out" = X-2 ]; } || m="$m [開いている縮める課題を出さない（終了コード $rc）]"
    else
      [ "$rc" != 0 ] || m="$m [$c で 0 で終わる]"
    fi
  done
  echo "$m"
}
miss=$(rs64_cmd_miss "$p64")
[ -z "$miss" ] && pass "ADR-0084 受け入れ条件 5: 手引きの開いている縮める課題を探す command は、一覧を読めない回に 0 以外で終わり、開いている課題の id を出す" || fail "ADR-0084 受け入れ条件 5: 開いている縮める課題を探す command:$miss"
sed "s/先に \`l=\$(kanban list --json) \&\& jq -nr 'input | if type == \"array\" then .\[\] else error(\"一覧でない\") end | /先に \`kanban list --json | jq -r '.[] | /; s/ | .id' <<<\"\$l\"\` で開いている/ | .id'\` で開いている/" "$p64" >"$tmp/rs64-pipe.md"
if cmp -s "$tmp/rs64-pipe.md" "$p64"; then fail "64 の自分の確かめ: 手引きの command をパイプの形に戻す写しが書き換わっていない"
else
  miss=$(rs64_cmd_miss "$tmp/rs64-pipe.md")
  [[ "$miss" == *'[fail-empty で 0 で終わる]'*'[ok-empty で 0 で終わる]'* ]] && pass "探す command の検査は、パイプで jq に渡す形に戻した写しで落ちる" || fail "探す command の検査が、パイプで jq に渡す形に戻した写しで落ちない:$miss"
fi
