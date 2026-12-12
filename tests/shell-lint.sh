#!/usr/bin/env bash
# tests/shell-lint.sh [<ファイル> …]
#
# 検査と検証の道のシェルで、手元と CI で結果が変わる書き方を探し、ファイルと行と代わりの書き方を出して落ちる。
#   eq-glob   [[ ]] の = と == と != の右辺に、引用符の外の $（変数・$( … )）を置く。右辺が glob に読まれる。
#   digit     [[ =~ ]] の正規表現に数字の範囲（0-9・1-9 など）を書く。locale が en_US.utf8 だと全角の数字にも当たる。
#             =~ の右辺に置いた変数（[[ $x =~ $re ]]）に、同じファイルで数字の範囲を代入する行も拾う。
#   awk-v     awk の -v か --assign の値に \. か \* を書く。CI の gawk は . と * に読み替え、セルの mawk は逃がしを残す。
# 害が無いと分かっている行は、その行の注釈に「# shell-lint: ok <理由>」と書く（右辺を glob として照らす行など）。
# 見るのは注釈の行を除いた行で、here-doc の中も見る。[[ が ]] より多い行と \ で終わる行は、次の行とつないで1つに読み、
# 始まりの行で出す。
# 引数なしは、自分の読み手を見本で確かめてから、tests/ と .claude/skills/verify-andon/scripts/ の下のシェルを全部見る
# （git が追跡するか、まだ add していない新しいファイルのうち、*.sh と先頭行が bash か sh の #! のもの。この台本自身を除く）。
# 引数を渡すと、そのファイルだけを見る。
set -euo pipefail
cd "$(dirname "$0")/.."
tmp=$(mktemp -d)
trap 'rm -rf "$tmp"' EXIT

die() { echo "FAIL $*" >&2; exit 1; }

# scan <ファイル> …: 拾った行を「<ファイル>:<行>: <規則>: <代わりの書き方>」で出す。読めないファイルがあれば終了コード 2
scan() {
  python3 - "$@" <<'PY'
import re, sys

INSTEAD = {
    "eq-glob": '右辺を引用符で包む（[[ "$a" == "$b" ]]）。glob として照らすなら、その行に「# shell-lint: ok <理由>」と書く',
    "digit": "[[ =~ ]] の数字の範囲は全角の数字にも当たる。数字は [0123456789] と字を並べる（[0-9a-f] は [0123456789a-f]、[1-9] は [123456789]）",
    "awk-v": "awk -v の値の \\. と \\* は gawk が . と * に読み替える。[.] と [*] と書く",
}
OK = re.compile(r"(^|\s)#\s*shell-lint: ok\b")
# 引用符と $( … ) をひとかたまりに読む語
WORD = re.compile(r"""(?:\$'(?:\\.|[^'\\])*'|"(?:\\.|[^"\\])*"|'[^']*'|\$\((?:[^()]|\([^()]*\))*\)|[^\s"'])+""")
QUOTED = re.compile(r"""\$'(?:\\.|[^'\\])*'|"(?:\\.|[^"\\])*"|'[^']*'""")
TEST = re.compile(r"\[\[(.*?)\s\]\](?!\])", re.S)
RANGE = re.compile(r"\[[^\]]*[0-9]-[0-9]")
REGEX_VAR = re.compile(r"=~\s+\"?\$\{?([A-Za-z_]\w*)")
ASSIGN_VAL = re.compile(r"""(?:-v\s*|--assign[=\s]\s*)[A-Za-z_]\w*=('[^']*'|"(?:\\.|[^"\\])*"|[^\s;|)&]*)""")
# 名前ごと引用符で包んだ形（-v "pat=x\*"）。(引用符, 値) を返す
QUOTED_ASSIGN = re.compile(r"""(?:-v\s*|--assign[=\s]\s*)(["'])[A-Za-z_]\w*=((?:\\.|(?!\1).)*)\1""")

def awk_value(v):
    """シェルが解いたあとの -v の値。"""
    if v.startswith("'"):
        return v[1:-1]
    if v.startswith('"'):
        return re.sub(r'\\([\\"$`])', r"\1", v[1:-1])
    return re.sub(r"\\(.)", r"\1", v)

def awk_bad(v):
    """awk の値の中に、逃がしていない \\. か \\* があるか（\\\\. は字の \\ と . なので拾わない）。"""
    return re.search(r"(?<!\\)(?:\\\\)*\\[.*]", v) is not None

def units(lines):
    """(始まりの行番号, つないだ本文) を返す。[[ が閉じていない行と \\ で終わる行は次の行とつなぐ。"""
    i = 0
    while i < len(lines):
        start, text = i + 1, lines[i]
        while i + 1 < len(lines) and (text.endswith("\\") or text.count("[[") > text.count("]]")) and i + 1 - start < 20:
            i += 1
            text = (text[:-1] if text.endswith("\\") else text) + " " + lines[i]
        yield start, text
        i += 1

bad = False
for path in sys.argv[1:]:
    try:
        lines = open(path, encoding="utf-8").read().split("\n")
    except (OSError, UnicodeDecodeError) as e:
        print(f"{path}: 読めない: {e}", file=sys.stderr)
        bad = True
        continue
    regex_vars = set(REGEX_VAR.findall("\n".join(lines)))
    # =~ の右辺に置いた変数への代入。export・local・declare・readonly のあとも、1行に並べた2つ目以降も、+= も拾う
    assign = re.compile(r"(?:^|[\s;&|(])(" + "|".join(map(re.escape, regex_vars)) + r")\+?=") if regex_vars else None
    for no, text in units(lines):
        if text.lstrip().startswith("#"):
            continue
        # [[ ]] を読むときは、$( … ) を中の引用符ごと $X に畳む（"$(cat "$f")" を引用符の中と読む）
        folded = text
        while True:
            again = re.sub(r"\$\((?:[^()]|\([^()]*\))*\)", "$X", folded)
            if again == folded:
                break
            folded = again
        # 引用符と $( … ) の外だけ。外しの注釈と代入の名前はここで探す（文字列の中の「# shell-lint: ok」では外さない）
        bare = QUOTED.sub('""', folded)
        if OK.search(bare):
            continue
        hits = []
        for m in TEST.finditer(folded):
            words = WORD.findall(m.group(1))
            for j, w in enumerate(words[:-1]):
                if w in ("=", "==", "!=") and "$" in QUOTED.sub("", words[j + 1]):
                    hits.append("eq-glob")
                    break
            if "=~" in words and RANGE.search(m.group(1).split("=~", 1)[1]):
                hits.append("digit")
        if assign and assign.search(bare) and RANGE.search(text):
            hits.append("digit")
        values = [awk_value(v) for v in ASSIGN_VAL.findall(text)]
        values += [awk_value(q + v + q) for q, v in QUOTED_ASSIGN.findall(text)]
        if any(awk_bad(v) for v in values):
            hits.append("awk-v")
        for h in dict.fromkeys(hits):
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

# tests/ と検証の道の下で git が追跡するか、まだ add していない新しいシェルを files に入れる（この台本自身を除く）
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
  done < <(git ls-files --cached --others --exclude-standard tests .claude/skills/verify-andon/scripts)
  [ "${#files[@]}" -ge 100 ] || die "見るファイルが少なすぎる（${#files[@]} 本）"
}

if [ $# -gt 0 ]; then
  check "$@"
  echo "ok shell-lint: $# ファイル"
  exit 0
fi

# 見本: 拾う形（行の末尾に「#!」と規則の名前を書いた行。つないで読む形は始まりの行に書く）と拾わない形
cat >"$tmp/sample.sh" <<'SAMPLE'
[[ "$a" == $b ]] || die x                                  #!eq-glob
[[ $a != $(cat f) ]] && die x                              #!eq-glob
[[ "$a" == ${b} && -n $c ]]                                #!eq-glob
[[ $a = $b ]] || die x                                     #!eq-glob
[[ "${arr[0]}" == $b ]] || die x                           #!eq-glob
[[ $a == x$b ]] || die x                                   #!eq-glob
[[ -n $a &&                                                #!eq-glob
   $a == $b ]] || die x
[[ $a == $b ]] || die "shell-lint: ok"                     #!eq-glob
[[ $a == $b ]] || echo " # shell-lint: ok"                 #!eq-glob
[[ $a == $b ]] || echo ' # shell-lint: ok'                 #!eq-glob
[[ $a == $b ]] || echo $'x # shell-lint: ok'               #!eq-glob
[[ $a == $b ]] || x=$(echo " # shell-lint: ok")            #!eq-glob
[[ $a == $b ]] || die " x" # shell-lint: ok 注釈は引用符の外
[[ "$a" == "$b" ]] || die x
[[ "$a" == *"$b"* ]] || die x
[[ $a == $'x\ny' ]] || die x
[[ $a = "$b" && $c != "${d}x" ]] || die x
[[ "$(cat "$f")" == "$(cat "$g" | sort)" ]] || die x
[[ $k == "$(tr ' ' '\n' <<<"$a $b")" ]] || die x
[ "$a" = $b ] || die x
x=$b
[[ "$2" == $1 ]] # shell-lint: ok 右辺を glob として照らす
[[ "$out" =~ ^T-[0-9]+$ ]] || die x                        #!digit
[[ $s =~ ^[0-9a-f]{8}$ ]] || die x                         #!digit
[[ $x =~ ^[1-9]$ ]] || die x                               #!digit
re='^[0-9]+$'                                              #!digit
[[ $x =~ $re ]] || die x
export re2='^[0-9]+$'                                      #!digit
local a=1 re3='^[1-9]$'                                    #!digit
declare -r re4='^[0-9]$'                                   #!digit
f; re5='^[0-9]$'                                           #!digit
re6='^x'; re6+='[0-9]$'                                    #!digit
[[ $x =~ $re2 || $x =~ ${re3} || $x =~ $re4 || $x =~ $re5 || $x =~ $re6 ]] || die x
echo "re2=[0-9]"
[[ "$out" =~ ^T-[0123456789]+$ ]] || die x
other='^[0-9]+$'
[[ $x =~ ^[a-z-]+$ ]] || die x
x=$(awk -v pat='a\.b' '$0 ~ pat' f)                         #!awk-v
x=$(awk -v "pat=x\*" '$0 ~ pat' f)                          #!awk-v
x=$(awk -vpat='a\.b' '$0 ~ pat' f)                          #!awk-v
x=$(awk --assign pat='a\.b' '$0 ~ pat' f)                   #!awk-v
x=$(awk -v pat='a\.b' '$0 ~ pat' f \                        #!awk-v
  | sort)
x=$(awk \                                                  #!awk-v
  -v pat='a\.b' '$0 ~ pat' f)
x=$(awk -v pat='a\.b' '                                    #!awk-v
  $0 ~ pat' f) # it's
x=$(awk -v pat='a[.]b' '$0 ~ pat' f)
x=$(awk -v pat='a\\.b' '$0 ~ pat' f)
x=$(awk -v s="$n" 'NR>s && /^[0-9]+\. \*\*/ {print}' f)
SAMPLE
# 印は外した写しを読ませる（\ で終わる行の印が、つないで読む形を崩さないように）
sed -E 's/[[:space:]]*#![a-z-]+$//' "$tmp/sample.sh" >"$tmp/bare.sh"
scan "$tmp/bare.sh" | sed -E 's/^[^:]*:([0-9]+): ([a-z-]+):.*/\1 \2/' >"$tmp/got"
grep -nE '#![a-z-]+$' "$tmp/sample.sh" | sed -E 's/^([0-9]+):.*#!([a-z-]+)$/\1 \2/' >"$tmp/want"
[ -s "$tmp/want" ] || die "見本に拾う形が無い"
cmp -s "$tmp/got" "$tmp/want" || die "見本で読み手が合わない（印の行と拾った行）: $(diff "$tmp/want" "$tmp/got" | tr '\n' ' ')"
# 拾った行は、規則ごとの代わりの書き方を出す
check_out=$(bash tests/shell-lint.sh "$tmp/sample.sh" 2>&1 || true)
for want in '[[ "$a" == "$b" ]]' '[0123456789]' '[.] と [*]'; do
  grep -qF -- "$want" <<<"$check_out" || die "拾った行の文が代わりの書き方「$want」を名指さない"
done

list_files
check "${files[@]}"
echo "ok shell-lint: ${#files[@]} ファイル"
