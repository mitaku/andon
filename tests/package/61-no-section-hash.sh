# tests/package/61-no-section-hash.sh — tests/package.sh が名前の順に source する節。単独では走らない（pass・fail・tmp は入口が置く）。
#  61. tests/package/ の節は、段や節の全体のハッシュを控えと比べない（tests/README.md の「skill の決まりを字面で守る検査の型」）。
#      ハッシュの控えは、決まりにかかわらない行を変えるたびに写し直しを求め、並べて走る PR が控えの行でぶつかる。
#      節のファイルに、ハッシュを取る command（下の nh61_cmd。sha の sum の族・md5 と b2 の sum・ck の sum・openssl の dgst・python のハッシュの module・git の hash の object）か、
#      56 字以上の 16 進の文字列（ハッシュの控えの形）があると落とす。中身そのものを控えで守ると決めた所（ADR-0048 の薄い入口の
#      tests/andon-init.sh など）は tests/package/ の外にあり、見ない。
#      この節のパターンは自分に当たらない形（[5] のような字の組）で書く。崩した写しで落ちることと、決めた文の比べの写しが通ることも確かめる。
# === 61. tests/package/ の節に段や節の全体のハッシュの控えが無い ===
# ハッシュを取る command（語の頭と終わりを区切る）と、ハッシュの控えの形
nh61_cmd='(^|[^[:alnum:]_])(sha(1|224|256|384|512)?sum|md[5]sum|b[2]sum|ck[s]um|sha[s]um|hash[l]ib|hash-[o]bject|open[s]sl[[:space:]]+(dgst|sha|md5|blake2))([^[:alnum:]_]|$)'
nh61_hex='[0-9a-fA-F]{56,}'
# nh61_miss <節のファイル…>: ハッシュの控えの形がある行を「ファイル:行」で出す（空なら無い）
nh61_miss() {
  local f m='' hit
  for f in "$@"; do
    [ -r "$f" ] || { m+=" [$f を読めない]"; continue; }
    hit=$(grep -nE -- "$nh61_cmd" "$f" | cut -d: -f1 | tr '\n' ' ')
    [ -z "$hit" ] || m+=" [$f の行 ${hit% } にハッシュを取る command]"
    hit=$(grep -nE -- "$nh61_hex" "$f" | cut -d: -f1 | tr '\n' ' ')
    [ -z "$hit" ] || m+=" [$f の行 ${hit% } にハッシュの控えの形の 16 進]"
  done
  echo "$m"
}
mapfile -t nh61_files < <(printf '%s\n' tests/package/*.sh | LC_ALL=C sort)
nh61=$(nh61_miss "${nh61_files[@]}")
[ "${#nh61_files[@]}" -gt 1 ] && [ -z "$nh61" ] \
  && pass "tests/package/ の節（${#nh61_files[@]} 本）は、段や節の全体のハッシュを控えと比べない" \
  || fail "tests/package/ の節に段や節の全体のハッシュの控えがある（決めた文と丸ごと比べる形にする。tests/README.md）:$nh61"
# 自分の確かめ: ハッシュの控えを足した写しで落ち、決めた文の比べだけの写しは通る
nh61_case() { # <名前> <want: fail|pass> <写しの中身>
  local f="$tmp/nh61-$1.sh" got
  printf '%s\n' "$3" >"$f"
  got=$(nh61_miss "$f")
  if [ "$2" = fail ]; then
    if [ -n "$got" ]; then pass "61 の自分の確かめ $1: 落ちる"; else fail "61 の自分の確かめ $1: 落ちない"; fi
  else
    if [ -z "$got" ]; then pass "61 の自分の確かめ $1: 通る"; else fail "61 の自分の確かめ $1: 通らない（$got）"; fi
  fi
}
nh61_h=$(printf 'f%.0s' {1..64})
nh61_case sha256 fail "got=\$(sha""256sum <<<\"\$part\" | cut -d' ' -f1)"
nh61_case sha1 fail "sum=\$(printf '%s' \"\$s3\" | sha""1sum)"
nh61_case md5 fail "got=\$(md""5sum <<<\"\$part\")"
nh61_case perl-sha fail "got=\$(sha""sum -a 256 \"\$f\")"
nh61_case crc fail "[ \"\$(ck""sum <\"\$f\")\" = \"\$want\" ]"
nh61_case b2 fail "got=\$(b""2sum \"\$f\")"
nh61_case openssl fail "got=\$(open""ssl dgst -sha256 \"\$f\")"
nh61_case python fail "python3 -c 'import hash""lib, sys; print(hash""lib.sha256(sys.stdin.buffer.read()).hexdigest())' <\"\$f\""
nh61_case gitobj fail "got=\$(git hash""-object --stdin <<<\"\$part\")"
nh61_case want fail "rb58_s3_want=$nh61_h"
nh61_case want-upper fail "want=${nh61_h^^}"
nh61_case lines pass "grep -qxF -- \"\$want_line\" <<<\"\$part\" || m+=' [要の行が無い]'"
nh61_case zero-sha pass "'.source.sha = \"0000000000000000000000000000000000000000\"'"
nh61_case words pass "# 控えのハッシュは使わない。sum や sha の語だけでは当たらない: summary sha_ok checksum_note"
