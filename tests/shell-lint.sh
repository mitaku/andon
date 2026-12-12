#!/usr/bin/env bash
# tests/shell-lint.sh [<ファイル> …]
#
# tests/ の下のシェルで、手元と CI で結果が変わる書き方を行ごとに探し、ファイルと行と代わりの書き方を出して落ちる。
#   eq-glob   [[ ]] の == と != の右辺に引用符の無い変数か $( … ) を置く。右辺が glob に読まれる。
#   digit     [[ =~ ]] の正規表現に 0-9 の範囲を書く。locale が en_US.utf8 だと全角の数字にも当たる。
#   awk-v     awk -v の値に \. か \* を書く。CI の gawk は . と * に読み替え、セルの mawk は逃がしを残す。
# 害が無いと分かっている行は、その行の注釈に「shell-lint: ok <理由>」と書く（右辺を glob として照らす行など）。
# 見るのは注釈の行を除いた行で、here-doc の中も見る。[[ =~ ]] の正規表現を変数に置いた行（[[ $x =~ $re ]]）は見ない。
# 引数なしは、自分の読み手を見本で確かめてから、tests/ の下のシェルを全部見る（git が追跡するか、まだ add していない新しい
# ファイルのうち、*.sh と先頭行が bash か sh の #! のもの。この台本自身を除く）。引数を渡すと、そのファイルだけを見る。
set -euo pipefail
cd "$(dirname "$0")/.."
tmp=$(mktemp -d)
trap 'rm -rf "$tmp"' EXIT

die() { echo "FAIL $*" >&2; exit 1; }

# scan <ファイル> …: 拾った行を「<ファイル>:<行>: <規則>: <代わりの書き方>」で出す。読めないファイルがあれば終了コード 2
scan() {
  python3 - "$@" <<'PY'
import re, shlex, sys

INSTEAD = {
    "eq-glob": '右辺を引用符で包む（[[ "$a" == "$b" ]]）。glob として照らすなら、その行に「shell-lint: ok <理由>」と書く',
    "digit": "[[ =~ ]] の 0-9 は全角の数字にも当たる。数字は [0123456789] と字を並べる（[0-9a-f] は [0123456789a-f]）",
    "awk-v": "awk -v の値の \\. と \\* は gawk が . と * に読み替える。[.] と [*] と書く",
}
EQ = re.compile(r"\[\[[^\]]*?\s(==|!=)\s+(\$\(|\$[A-Za-z_{@*0-9#?])")
DIGIT = re.compile(r"\[\[.*=~.*0-9")
AWK = re.compile(r"\bawk\b")

def awk_values(line):
    """awk の -v の値（引用符を解いたもの）を返す。字句に割れない行は空。"""
    try:
        words = shlex.split(line, comments=False, posix=True)
    except ValueError:
        return []
    out = []
    for i, w in enumerate(words):
        if w == "-v" and i + 1 < len(words) and "=" in words[i + 1]:
            out.append(words[i + 1].split("=", 1)[1])
        elif w.startswith("-v") and "=" in w[2:]:
            out.append(w[2:].split("=", 1)[1])
    return out

bad = False
for path in sys.argv[1:]:
    try:
        lines = open(path, encoding="utf-8").read().split("\n")
    except (OSError, UnicodeDecodeError) as e:
        print(f"{path}: 読めない: {e}", file=sys.stderr)
        bad = True
        continue
    for no, line in enumerate(lines, start=1):
        if line.lstrip().startswith("#") or "shell-lint: ok" in line:
            continue
        hits = []
        if EQ.search(line):
            hits.append("eq-glob")
        if DIGIT.search(line):
            hits.append("digit")
        if AWK.search(line) and any(re.search(r"\\[.*]", v) for v in awk_values(line)):
            hits.append("awk-v")
        for h in hits:
            print(f"{path}:{no}: {h}: {INSTEAD[h]}")
sys.exit(2 if bad else 0)
PY
}

# check <ファイル> …: 拾った行を出して落ちる
check() {
  local rc=0
  scan "$@" >"$tmp/found" || rc=$?
  [ "$rc" = 0 ] || die "読めないファイルがある（終了コード $rc）"
  if [ -s "$tmp/found" ]; then
    cat "$tmp/found"
    die "手元と CI で結果が変わる書き方がある（行ごとの代わりの書き方は上）"
  fi
}

# tests/ の下で git が追跡するか、まだ add していない新しいシェルを files に入れる（この台本自身を除く）
list_files() {
  files=()
  local f first
  while IFS= read -r f; do
    [ "$f" != tests/shell-lint.sh ] || continue
    [ -f "$f" ] || continue
    case "$f" in
      *.sh) files+=("$f") ;;
      *) first=$(sed -n 1p "$f")
        if [[ $first =~ ^#!.*[/\ ](bash|sh)([[:space:]]|$) ]]; then files+=("$f"); fi ;;
    esac
  done < <(git ls-files --cached --others --exclude-standard tests)
  [ "${#files[@]}" -ge 50 ] || die "見るファイルが少なすぎる（${#files[@]} 本）"
}

if [ $# -gt 0 ]; then
  check "$@"
  echo "ok shell-lint: $# ファイル"
  exit 0
fi

# 見本: 拾う形（行の末尾に「#!」と規則の名前を書いた行）と拾わない形。期待は注釈でなく行の末尾の印から読む
cat >"$tmp/sample.sh" <<'SAMPLE'
[[ "$a" == $b ]] || die x                                  #!eq-glob
[[ $a != $(cat f) ]] && die x                              #!eq-glob
[[ "$a" == ${b} && -n $c ]]                                #!eq-glob
[[ "$a" == "$b" ]] || die x
[[ "$a" == *"$b"* ]] || die x
[[ $a == $'x\ny' ]] || die x
[[ "$2" == $1 ]] # shell-lint: ok 右辺を glob として照らす
[[ "$out" =~ ^T-[0-9]+$ ]] || die x                        #!digit
[[ $s =~ ^[0-9a-f]{8}$ ]] || die x                         #!digit
[[ "$out" =~ ^T-[0123456789]+$ ]] || die x
[[ $x =~ $re ]] || die x
re='^[0-9]+$'
x=$(awk -v pat='a\.b' '$0 ~ pat' f)                         #!awk-v
x=$(awk -v "pat=x\*" '$0 ~ pat' f)                          #!awk-v
x=$(awk -vpat='a\.b' '$0 ~ pat' f)                          #!awk-v
x=$(awk -v pat='a[.]b' '$0 ~ pat' f)
x=$(awk -v s="$n" 'NR>s && /^[0-9]+\. \*\*/ {print}' f)
SAMPLE
scan "$tmp/sample.sh" | sed -E 's/^[^:]*:([0-9]+): ([a-z-]+):.*/\1 \2/' >"$tmp/got"
grep -nE '#!' "$tmp/sample.sh" | sed -E 's/^([0-9]+):.*#!([a-z-]+)$/\1 \2/' >"$tmp/want"
[ -s "$tmp/want" ] || die "見本に拾う形が無い"
cmp -s "$tmp/got" "$tmp/want" || die "見本で読み手が合わない（拾った行と印の行）: $(diff "$tmp/want" "$tmp/got" | tr '\n' ' ')"
# 拾った行は、規則ごとの代わりの書き方を出す
check_out=$(bash tests/shell-lint.sh "$tmp/sample.sh" 2>&1 || true)
for want in '[[ "$a" == "$b" ]]' '[0123456789]' '[.] と [*]'; do
  grep -qF -- "$want" <<<"$check_out" || die "拾った行の文が代わりの書き方「$want」を名指さない"
done

list_files
check "${files[@]}"
echo "ok shell-lint: ${#files[@]} ファイル"
