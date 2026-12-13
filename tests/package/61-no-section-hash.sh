# tests/package/61-no-section-hash.sh — tests/package.sh が名前の順に source する節。単独では走らない（pass・fail・tmp は入口が置く）。
#  61. tests/package/ の節は、段や節の全体のハッシュを控えと比べない（tests/README.md の「skill の決まりを字面で守る検査の型」）。
#      ハッシュの控えは、決まりにかかわらない行を変えるたびに写し直しを求め、並べて走る PR が控えの行でぶつかる。
#      tests/package/ の下の全部のファイルと入口の tests/package.sh に、ハッシュを取る command（下の nh61_cmd と nh61_built。
#      sha・md5・b2・b3・xxh の sum の族・ck の sum・r の hash・openssl の dgst と sha・python・node・perl のハッシュの口・git の hash の object・
#      ls の tree・rev の parse で中身の id を引く形・base の 64・名前を組み立てた sum）か、32 字以上の 16 進の文字列（全部が 0 の値を除く。
#      ハッシュの控えの形）があると落とす。注釈の行も見る（注釈でハッシュの command を名指さない）。中身そのものを控えで守ると決めた所
#      （ADR-0048 の薄い入口の tests/andon-init.sh など）は tests/package/ の外にあり、見ない。ハッシュを取らずに節の全体を文字列の控えと
#      丸ごと比べる形は、決めた文を丸ごと比べる形と字面で見分けられないので見ず、レビューで見る。
#      この節のパターンは自分に当たらない形（[5] のような字の組）で書く。崩した写しで落ちることと、決めた文の比べの写しが通ることも確かめる。
# === 61. tests/package/ の節に段や節の全体のハッシュの控えが無い ===
# ハッシュを取る command（語の頭と終わりを区切る）
nh61_cmd='(^|[^[:alnum:]_])(sha(1|224|256|384|512|3)?sum|md[5][s]um|b[23][s]um|xx[h][0-9]*[s]um|ck[s]um|sha[s]um|rha[s]h|hash[l]ib|hash-[o]bject|ls-[t]ree|create[H]ash|base[6]4|open[s]sl[[:space:]]+(dgst|sha(1|224|256|384|512)?|md5|blake2[a-z0-9]*))([^[:alnum:]_]|$)'
# 名前を組み立てた sum（引用符か括弧のすぐ後ろの sum）・rev の parse で <rev>:<パス> の id を引く形・command の位置の md5 と sum
nh61_built="[]\"'})][s]um([^[:alnum:]_]|\$)|Diges[t]::|rev-[p]arse[[:space:]]+[^[:space:]]*:|(^|[|;&(\`][[:space:]]*)(md[5]|[s]um)([[:space:]]|\$)"
# ハッシュの控えの形（全部が 0 の値は、偽の commit の id などに使うので除く）
nh61_hex='[0-9a-fA-F]{32,}'
# command と 16 進は、ファイルの行と、行から引用符（" と '）とバックスラッシュを取り除いた行（行の番号は同じ）の両方で探す。
# シェルは隣り合う引用符を取り除いてつなぐので、command の名前の途中に "" や '' や \ を挟んだ形も、実行時にはつないだ名前を呼ぶ。取り除いた行で探すと、この形も当たる
# nh61_miss <ファイル…>: ハッシュの控えの形がある行を「ファイル:行」で出す（空なら無い）
nh61_miss() {
  local f m='' hit
  for f in "$@"; do
    [ -f "$f" ] && [ -r "$f" ] || { m+=" [$f を読めない]"; continue; }
    hit=$({ grep -nE -- "$nh61_cmd" "$f"; tr -d "\"'\\\\" <"$f" | grep -nE -- "$nh61_cmd"; } | cut -d: -f1 | sort -un | tr '\n' ' ')
    [ -z "$hit" ] || m+=" [$f の行 ${hit% } にハッシュを取る command]"
    hit=$(grep -nE -- "$nh61_built" "$f" | cut -d: -f1 | tr '\n' ' ')
    [ -z "$hit" ] || m+=" [$f の行 ${hit% } に名前を組み立てたハッシュの command]"
    hit=$({ grep -noE -- "$nh61_hex" "$f"; tr -d "\"'\\\\" <"$f" | grep -noE -- "$nh61_hex"; } | grep -vE '^[0-9]+:0+$' | cut -d: -f1 | sort -un | tr '\n' ' ')
    [ -z "$hit" ] || m+=" [$f の行 ${hit% } にハッシュの控えの形の 16 進]"
  done
  echo "$m"
}
# 見るのは tests/package/ の下のフォルダでない全部（.sh でない控えのファイル・下のフォルダも）と入口
mapfile -t nh61_files < <({ find tests/package ! -type d; echo tests/package.sh; } | LC_ALL=C sort)
nh61=$(nh61_miss "${nh61_files[@]}")
[ "${#nh61_files[@]}" -gt 2 ] && [ -z "$nh61" ] \
  && pass "tests/package/ の節と入口（${#nh61_files[@]} 本）は、段や節の全体のハッシュを控えと比べない" \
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
# 確かめの文字列は、空の変数 nh61_x で語を割って組む（引用符で割ると、この節の行も引用符を取り除いた形で当たる）
nh61_x=
nh61_s=s
nh61_h=$(printf 'f%.0s' {1..64})
nh61_h16=$(printf 'c%.0s' {1..16})
nh61_h32=$(printf 'a%.0s' {1..32})
nh61_h40=$(printf 'b%.0s' {1..40})
nh61_case sha256 fail "got=\$(sha${nh61_x}256sum <<<\"\$part\" | cut -d' ' -f1)"
nh61_case sha1 fail "got=\$(printf '%s' \"\$s3\" | sha${nh61_x}1sum)"
nh61_case sha3 fail "got=\$(sha${nh61_x}3sum \"\$f\")"
nh61_case md5 fail "got=\$(md${nh61_x}5sum <<<\"\$part\")"
nh61_case perl-sha fail "got=\$(sha${nh61_x}s${nh61_x}um -a 256 \"\$f\")"
nh61_case crc fail "[ \"\$(ck${nh61_x}s${nh61_x}um <\"\$f\")\" = \"\$want\" ]"
nh61_case b2 fail "got=\$(b${nh61_x}2sum \"\$f\")"
nh61_case b3 fail "got=\$(b${nh61_x}3sum \"\$f\")"
nh61_case xxh fail "got=\$(xx${nh61_x}h64sum \"\$f\")"
nh61_case r-hash fail "got=\$(rha${nh61_x}sh --sha256 \"\$f\")"
nh61_case openssl fail "got=\$(open${nh61_x}ssl dgst -sha256 \"\$f\")"
nh61_case openssl-sha256 fail "got=\$(open${nh61_x}ssl sha256 \"\$f\")"
nh61_case openssl-sha1 fail "got=\$(open${nh61_x}ssl sha1 \"\$f\")"
nh61_case python fail "python3 -c 'import hash${nh61_x}lib, sys; print(hash${nh61_x}lib.sha256(sys.stdin.buffer.read()).hexdigest())' <\"\$f\""
nh61_case node fail "node -e 'console.log(require(\"crypto\").create${nh61_x}Hash(\"sha256\").update(\"x\").digest(\"hex\"))'"
nh61_case perl fail "perl -MDiges${nh61_x}t::SHA=sha256_hex -e 'print sha256_hex(<>)' \"\$f\""
nh61_case gitobj fail "got=\$(git hash${nh61_x}-object --stdin <<<\"\$part\")"
nh61_case lstree fail "got=\$(git ls-${nh61_x}tree HEAD -- \"\$f\")"
nh61_case revparse fail "got=\$(git rev-${nh61_x}parse HEAD:docs/design.md)"
nh61_case b64 fail "got=\$(base${nh61_x}64 -w0 \"\$f\")"
# 引用符やバックスラッシュで語を割った command（シェルは取り除いてつなぎ、実行時にハッシュを取る）と、引用符で割った 16 進
nh61_case quote-dq fail "got=\$(sha\"\"${nh61_x}256sum \"\$part\")"
nh61_case quote-sq fail "got=\$(sha''${nh61_x}256sum \"\$part\")"
nh61_case quote-wrap fail "got=\$(s\"ha256s${nh61_x}um\" \"\$part\")"
nh61_case quote-backslash fail "got=\$(sha\\${nh61_x}256sum \"\$part\")"
nh61_case quote-md5 fail "got=\$(md''${nh61_x}5sum \"\$f\")"
nh61_case quote-openssl fail "got=\$(open\"\"${nh61_x}ssl sha256 \"\$f\")"
nh61_case quote-hex fail "want=\"$nh61_h16\"\"$nh61_h16\""
nh61_case built-var fail "h=sha256; got=\$(\$h\"${nh61_s}um\" \"\$f\")"
nh61_case built-printf fail "got=\$(\$(printf sha256)${nh61_s}um \"\$f\")"
nh61_case bsd-md5 fail "got=\$(md${nh61_x}5 -q \"\$f\")"
nh61_case bsd-sum fail "got=\$(${nh61_s}um \"\$f\")"
nh61_case want fail "rb58_s3_want=$nh61_h"
nh61_case want-upper fail "want=${nh61_h^^}"
nh61_case want-md5 fail "want=$nh61_h32"
nh61_case want-sha1 fail "want=$nh61_h40"
nh61_case want-split fail "want=\"$nh61_h32\"\"$nh61_h32\""
nh61_case comment fail "# sha${nh61_x}256sum の控えは使わない"
nh61_case lines pass "grep -qxF -- \"\$want_line\" <<<\"\$part\" || m+=' [要の行が無い]'"
nh61_case zero-sha pass "'.source.sha = \"0000000000000000000000000000000000000000\"'"
nh61_case words pass "# 控えのハッシュは使わない。sum や sha の語だけでは当たらない: summary sha_ok checksum_note"
nh61_case sum-var pass "printf '%s' \"\$${nh61_s}um\"; n=\$((x + ${nh61_s}um))"
nh61_case head pass "base=\$(git rev-${nh61_x}parse HEAD); git merge-base origin/main HEAD"
nh61_case quoted-words pass "printf '%s %s\\n' \"sha\" \"256\"; echo \"md\" '5'"
# フォルダは読めないものとして落ちる（.sh の名前のフォルダが黙って通らない）
mkdir -p "$tmp/nh61-dir.sh"
if [ -n "$(nh61_miss "$tmp/nh61-dir.sh")" ]; then pass "61 の自分の確かめ dir: フォルダは読めないとして落ちる"; else fail "61 の自分の確かめ dir: フォルダが黙って通る"; fi
