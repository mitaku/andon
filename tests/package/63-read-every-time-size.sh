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
  local limits=$1 root=$2 m='' f lines n limit count ceil p known
  [ -f "$limits" ] && [ -r "$limits" ] || { echo "[$limits を読めない]"; return; }
  for f in $rs63_files; do
    lines=$(while IFS= read -r p; do [ "${p%%|*}" != "$f" ] || echo "$p"; done < <(grep -v '^#' "$limits"))
    n=$(grep -c . <<<"$lines" || true)
    if [ "$n" != 1 ]; then m+=" [$limits に $f の行が 1 つでない: $n 行]"; continue; fi
    limit=${lines#*|}
    case "$limit" in *$'\r'*) m+=" [$limits の $f の行の終わりに CR がある（CRLF で保存した）]"; continue ;; esac
    case "$limit" in '' | *[!0-9]*) m+=" [$limits の $f の上限が数でない: $limit]"; continue ;; esac
    # 桁があふれると [ -gt ] が比べられずに偽を返し、黙って通るので、9 桁を超える上限は断る
    [ "${#limit}" -le 9 ] || { m+=" [$limits の $f の上限が 9 桁を超える: $limit]"; continue; }
    limit=$((10#$limit))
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
    known=false
    for f in $rs63_files; do [ "${p%%|*}" != "$f" ] || known=true; done
    [ "$known" = true ] || m+=" [$limits に 3 つの文でない行: $p]"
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
# 自己確認の変数は rs63_ で始める（節は同じシェルで続けて回るので、後ろの節に値を漏らさない）
for rs63_f in $rs63_files; do
  rs63_limit=$(while IFS= read -r rs63_p; do [ "${rs63_p%%|*}" != "$rs63_f" ] || echo "${rs63_p#*|}"; done < <(grep -v '^#' "$rs63_limits"))
  # 1 段落を足すと、ファイルの名前と今の字数と上限を出して落ちる
  rs63_copy
  printf '\n%s\n' "$rs63_para" >>"$rs63_root/$rs63_f"
  rs63_grown=$(rs63_chars "$rs63_root/$rs63_f")
  rs63_got=$(rs63_miss "$rs63_limits" "$rs63_root")
  [[ "$rs63_got" == *"[$rs63_f は $rs63_grown 字で、上限 $rs63_limit 字を超えた。"* ]] || rs63_self+=" [$rs63_f に 1 段落を足した写しで、名前と字数 $rs63_grown と上限 $rs63_limit が出ない: $rs63_got]"
  # 削って字数が百の位を下回ると、上限を下げさせて落ちる
  rs63_copy
  head -c -600 "$rs63_f" >"$rs63_root/$rs63_f"
  rs63_got=$(rs63_miss "$rs63_limits" "$rs63_root")
  [[ "$rs63_got" == *"[$rs63_f は "*"同じ変更で上限を "*" に下げる]"* ]] || rs63_self+=" [$rs63_f を削った写しで、上限を下げさせない: $rs63_got]"
  # 上限の行を消した表・数でない上限・行を 2 つにした表で落ちる
  grep -v "^$rs63_f|" "$rs63_limits" >"$tmp/63-gone.txt"
  [[ "$(rs63_miss "$tmp/63-gone.txt" .)" == *"$rs63_f の行が 1 つでない: 0 行"* ]] || rs63_self+=" [$rs63_f の行を消した表で落ちない]"
  sed "s#^$rs63_f|.*#$rs63_f|abc#" "$rs63_limits" >"$tmp/63-nan.txt"
  [[ "$(rs63_miss "$tmp/63-nan.txt" .)" == *"$rs63_f の上限が数でない"* ]] || rs63_self+=" [$rs63_f の上限を数でなくした表で落ちない]"
  { cat "$rs63_limits"; echo "$rs63_f|99999999"; } >"$tmp/63-twice.txt"
  [[ "$(rs63_miss "$tmp/63-twice.txt" .)" == *"$rs63_f の行が 1 つでない: 2 行"* ]] || rs63_self+=" [$rs63_f の行を 2 つにした表で落ちない]"
  # 桁があふれる上限（[ -gt ] が比べられない）・行頭の 0 で 9 桁を超える上限・int64 を超える上限で落ちる
  for rs63_big in 99999999999999999999999 0000000000"$rs63_limit" 9999999999999999999 9999999999; do
    sed "s#^$rs63_f|.*#$rs63_f|$rs63_big#" "$rs63_limits" >"$tmp/63-big.txt"
    [[ "$(rs63_miss "$tmp/63-big.txt" . 2>&1)" == *"$rs63_f の上限が 9 桁を超える: $rs63_big]"* ]] || rs63_self+=" [$rs63_f の上限を $rs63_big にした表で落ちない]"
  done
  # 行の終わりに CR がある表で、CR と名指して落ちる
  sed "s#^\\($rs63_f|.*\\)\$#\\1\\r#" "$rs63_limits" >"$tmp/63-cr.txt"
  [[ "$(rs63_miss "$tmp/63-cr.txt" .)" == *"$rs63_f の行の終わりに CR がある"* ]] || rs63_self+=" [$rs63_f の行に CR を付けた表で落ちない]"
  # 文が無い写しで落ちる
  rs63_copy
  rm "$rs63_root/$rs63_f"
  [[ "$(rs63_miss "$rs63_limits" "$rs63_root")" == *"[$rs63_f を読めない]"* ]] || rs63_self+=" [$rs63_f が無い写しで落ちない]"
done
# 3 つの文でない行（ほかのパス・3 つの文の名前を空白で並べた行・前後に空白のある名前）を足した表・上限のファイルが無いときに落ちる。今の文の写しは通る
while IFS= read -r rs63_p; do
  { cat "$rs63_limits"; echo "$rs63_p"; } >"$tmp/63-extra.txt"
  [[ "$(rs63_miss "$tmp/63-extra.txt" .)" == *"3 つの文でない行: $rs63_p]"* ]] || rs63_self+=" [3 つの文でない行 $rs63_p を足した表で落ちない]"
done <<'EOF'
docs/design.md|999999
AGENTS.md REVIEW.md|1
 AGENTS.md|1
AGENTS.md |1
EOF
[[ "$(rs63_miss "$tmp/63-no-such.txt" .)" == *"を読めない]"* ]] || rs63_self+=" [上限のファイルが無いときに落ちない]"
rs63_copy
[ -z "$(rs63_miss "$rs63_limits" "$rs63_root")" ] || rs63_self+=" [壊していない写しで落ちる: $(rs63_miss "$rs63_limits" "$rs63_root")]"
if [ -z "$rs63_self" ]; then pass "字数の上限の検査は、1 段落を足した写し・削った写し・上限の行を壊した表・文の無い写しで当たる"; else fail "字数の上限の検査が当たらない:$rs63_self"; fi
