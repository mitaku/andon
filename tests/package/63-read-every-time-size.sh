# tests/package/63-read-every-time-size.sh — tests/package.sh が名前の順に source する節。単独では走らない（pass・fail・tmp は入口が置く）。
#  63. 毎回読む 3 つの文（worker skill・AGENTS.md・REVIEW.md）の字数が、上限を超えない（ADR-0078 決めたこと 15・受け入れ条件 10）。
#      3 つの文は、どの担当にも起動のたびに全部入る。上限は tests/package/63-read-every-time-limits.txt に置き、この節だけが読む。
#      字数は LC_ALL=C.UTF-8 の wc -m で数える。上限は今の字数を百の位で切り上げた値で、字数が減って上限がそれより大きくなったら落とし、
#      同じ変更で上限を下げさせる。この節と上限のファイルは package/gate.json の tier_c_paths に入り、上限を上げる変更はオーナーが見る。
#      写しに 1 段落を足すと、ファイルの名前と今の字数と上限を出して落ちることを、3 つの文のどれでも確かめる。
# === 63. 毎回読む 3 つの文の字数の上限 ===
rs63_limits=tests/package/63-read-every-time-limits.txt
rs63_files='package/skills/worker/SKILL.md AGENTS.md REVIEW.md'
# rs63_chars <ファイル>: 字数（読めなければ空）
rs63_chars() {
  [ -f "$1" ] && [ -r "$1" ] || return 0
  LC_ALL=C.UTF-8 wc -m <"$1" | tr -d ' '
}
# rs63_miss <上限のファイル> <根>: 食い違いを1行で出す（空なら合っている）
rs63_miss() {
  local limits=$1 root=$2 m='' f lines n limit count ceil p
  [ -f "$limits" ] && [ -r "$limits" ] || { echo "[$limits を読めない]"; return; }
  for f in $rs63_files; do
    lines=$(while IFS= read -r p; do [ "${p%%|*}" != "$f" ] || echo "$p"; done < <(grep -v '^#' "$limits"))
    n=$(grep -c . <<<"$lines" || true)
    if [ "$n" != 1 ]; then m+=" [$limits に $f の行が 1 つでない: $n 行]"; continue; fi
    limit=${lines#*|}
    case "$limit" in '' | *[!0-9]*) m+=" [$limits の $f の上限が数でない: $limit]"; continue ;; esac
    count=$(rs63_chars "$root/$f")
    if [ -z "$count" ]; then m+=" [$f を読めない]"; continue; fi
    ceil=$(((count + 99) / 100 * 100))
    if [ "$count" -gt "$limit" ]; then
      m+=" [$f は $count 字で、上限 $limit 字を超えた。同じ変更で同じ置き場から削るか、要るときだけ読む文書へ移す]"
    elif [ "$limit" -gt "$ceil" ]; then
      m+=" [$f は $count 字で、上限 $limit 字は字数を百の位で切り上げた $ceil 字より大きい。同じ変更で上限を $ceil に下げる]"
    fi
  done
  # 3 つの文のほかの行は置かない（上限の置き場を広げるのも、この表を変える変更でする）
  while IFS= read -r p; do
    [ -n "$p" ] || continue
    case " $rs63_files " in *" ${p%%|*} "*) ;; *) m+=" [$limits に 3 つの文でない行: $p]" ;; esac
  done < <(grep -v '^#' "$limits")
  echo "$m"
}
rs63_self=''
# wc -m が字で数える（バイトで数えると、日本語の文は 3 倍になる）
[ "$(printf 'あい' | LC_ALL=C.UTF-8 wc -m | tr -d ' ')" = 2 ] || rs63_self+=" [LC_ALL=C.UTF-8 の wc -m が字で数えない]"
rs63=$(rs63_miss "$rs63_limits" .)
if [ -z "$rs63" ]; then pass "毎回読む 3 つの文（worker skill・AGENTS.md・REVIEW.md）の字数が上限の内で、上限は字数を百の位で切り上げた値（ADR-0078 決めたこと 15）"; else fail "毎回読む 3 つの文の字数の上限:$rs63"; fi

# 自己確認: 写しの根に 3 つの文を写し、1 つずつ壊して当たるかを見る
rs63_root=$tmp/63-root
rs63_para=$(printf 'あ%.0s' $(seq 1 200))
rs63_copy() {
  local f
  rm -rf "$rs63_root"
  for f in $rs63_files; do mkdir -p "$rs63_root/$(dirname "$f")" && cp "$f" "$rs63_root/$f"; done
}
for f in $rs63_files; do
  limit=$(while IFS= read -r p; do [ "${p%%|*}" != "$f" ] || echo "${p#*|}"; done < <(grep -v '^#' "$rs63_limits"))
  # 1 段落を足すと、ファイルの名前と今の字数と上限を出して落ちる
  rs63_copy
  printf '\n%s\n' "$rs63_para" >>"$rs63_root/$f"
  grown=$(rs63_chars "$rs63_root/$f")
  got=$(rs63_miss "$rs63_limits" "$rs63_root")
  [[ "$got" == *"[$f は $grown 字で、上限 $limit 字を超えた。"* ]] || rs63_self+=" [$f に 1 段落を足した写しで、名前と字数 $grown と上限 $limit が出ない: $got]"
  # 削って字数が百の位を下回ると、上限を下げさせて落ちる
  rs63_copy
  head -c -600 "$f" >"$rs63_root/$f"
  got=$(rs63_miss "$rs63_limits" "$rs63_root")
  [[ "$got" == *"[$f は "*"同じ変更で上限を "*" に下げる]"* ]] || rs63_self+=" [$f を削った写しで、上限を下げさせない: $got]"
  # 上限の行を消した表・数でない上限・行を 2 つにした表で落ちる
  rs63_copy
  grep -v "^$f|" "$rs63_limits" >"$tmp/63-gone.txt"
  [[ "$(rs63_miss "$tmp/63-gone.txt" .)" == *"$f の行が 1 つでない: 0 行"* ]] || rs63_self+=" [$f の行を消した表で落ちない]"
  sed "s#^$f|.*#$f|abc#" "$rs63_limits" >"$tmp/63-nan.txt"
  [[ "$(rs63_miss "$tmp/63-nan.txt" .)" == *"$f の上限が数でない"* ]] || rs63_self+=" [$f の上限を数でなくした表で落ちない]"
  { cat "$rs63_limits"; echo "$f|99999999"; } >"$tmp/63-twice.txt"
  [[ "$(rs63_miss "$tmp/63-twice.txt" .)" == *"$f の行が 1 つでない: 2 行"* ]] || rs63_self+=" [$f の行を 2 つにした表で落ちない]"
  # 文が無い写しで落ちる
  rs63_copy
  rm "$rs63_root/$f"
  [[ "$(rs63_miss "$rs63_limits" "$rs63_root")" == *"[$f を読めない]"* ]] || rs63_self+=" [$f が無い写しで落ちない]"
done
# 3 つの文でない行を足した表・上限のファイルが無いときに落ちる。今の文の写しは通る
{ cat "$rs63_limits"; echo "docs/design.md|999999"; } >"$tmp/63-extra.txt"
[[ "$(rs63_miss "$tmp/63-extra.txt" .)" == *"3 つの文でない行: docs/design.md|999999"* ]] || rs63_self+=" [3 つの文でない行を足した表で落ちない]"
[[ "$(rs63_miss "$tmp/63-no-such.txt" .)" == *"を読めない]"* ]] || rs63_self+=" [上限のファイルが無いときに落ちない]"
rs63_copy
[ -z "$(rs63_miss "$rs63_limits" "$rs63_root")" ] || rs63_self+=" [壊していない写しで落ちる: $(rs63_miss "$rs63_limits" "$rs63_root")]"
if [ -z "$rs63_self" ]; then pass "字数の上限の検査は、1 段落を足した写し・削った写し・上限の行を壊した表・文の無い写しで当たる"; else fail "字数の上限の検査が当たらない:$rs63_self"; fi
