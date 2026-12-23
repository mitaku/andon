#!/usr/bin/env bash
# tests/shell-lint.sh [<ファイル> …]
#
# repo のシェルで、手元と CI で（locale・awk・負荷の違いで）結果が変わる書き方を探し、ファイルと行と代わりの書き方を出して落ちる。
#   eq-glob   [[ ]] の = と == と != の右辺に、引用符の外の $（変数・$( … )）を置く。右辺が glob に読まれる。
#   digit     [[ =~ ]] の正規表現に数字の範囲（0-9・1-9 など）を書く。locale が en_US.utf8 だと全角の数字にも当たる。
#             =~ の右辺に置いた変数（[[ $x =~ $re ]]）に、同じファイルで数字の範囲を代入する行も拾う。
#   awk-v     awk の -v か --assign の値に \. か \* を書く。CI の gawk は . と * に読み替え、セルの mawk は逃がしを残す。
#   wait-n    wait -n が子を返さずに 127 で帰る空振りを、子の終わりか終了コードとして受け取る。bash 5.2 の wait -n は、負荷の下で、
#             終わりを返していない子がいるのに 127 で帰り、-p の変数を置かないことがある（その子は次の wait -n が返す）。通すのは次の 2 つの形だけ:
#               打ち直す形  ループの中の wait -n -p pid の直後で "${pid:-}" が空かを見て、空なら打ち直す（手本は tests/lib/run-tests.sh の reap）
#               読み直す形  while の条件が $(jobs …) で走っている数を読み直し、本体が wait -n || true だけ（手本は tests/schema.sh）
#             1行の文字列の中の wait -n（bash -c '…'・eval）は、文の中の語と見分けられないので見ない。引用符か変数に置いた -n も見ない。
# 害が無いと分かっている行は、その行の注釈に「# shell-lint: ok <理由>」と書く（右辺を glob として照らす行など）。
# 見るのは注釈の行を除いた行で、here-doc の中も見る。[[ が ]] より多い行と \ で終わる行は、次の行とつないで1つに読み、
# 始まりの行で出す。
# 引数なしは、自分の読み手を見本で確かめてから、repo のシェルを全部見る。モデルの検査の台本（model/ の下）のように、tests/ の外にあって CI が回すものも入る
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
import bisect, re, sys

INSTEAD = {
    "eq-glob": '右辺を引用符で包む（[[ "$a" == "$b" ]]）。glob として照らすなら、その行に「# shell-lint: ok <理由>」と書く',
    "digit": "[[ =~ ]] の数字の範囲は全角の数字にも当たる。数字は [0123456789] と字を並べる（[0-9a-f] は [0123456789a-f]、[1-9] は [123456789]）",
    "awk-v": "awk -v の値の \\. と \\* は gawk が . と * に読み替える。[.] と [*] と書く",
    "wait-n": 'wait -n は負荷の下で、子を返さずに 127 で帰ることがある。ループの中で wait -n -p pid の直後に [ -z "${pid:-}" ] || break と見て打ち直し、回に限りがあるループならすぐ後でも "${pid:-}" が空かを見る（手本は tests/lib/run-tests.sh の reap）。|| st=$? で受けるなら、ループの中で先に st=0 に戻す。set -e の下では必ず || で受ける',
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
    """(始まりの行番号, 終わりの行番号, つないだ本文) を返す。[[ が閉じていない行と \\ で終わる行は次の行とつなぐ。
    注釈の行はつながない（注釈の中の [[ や行末の \\ で、次の行を読み飛ばさない）。"""
    i = 0
    while i < len(lines):
        start, text = i + 1, lines[i]
        while not text.lstrip().startswith("#") and i + 1 < len(lines) and (text.endswith("\\") or text.count("[[") > text.count("]]")) and i + 1 - start < 20:
            i += 1
            text = (text[:-1] if text.endswith("\\") else text) + " " + lines[i]
        yield start, i + 1, text
        i += 1

def blank(m):
    return "_" * len(m.group(0))

def mask(line):
    """(注釈を消した行, さらに引用符と $( … ) の中を _ で潰した行, 次の行へ続くか)。どちらの行も元と同じ長さ。"""
    skel = line
    while True:
        again = re.sub(r"\$\((?:[^()]|\([^()]*\))*\)", blank, skel)
        if again == skel:
            break
        skel = again
    skel = QUOTED.sub(blank, skel)
    m = re.search(r"(?:^|(?<=[\s;&|(]))#", skel)
    if m:
        pad = " " * (len(line) - m.start())
        return line[: m.start()] + pad, skel[: m.start()] + pad, False
    if re.search(r"(?<!\\)(?:\\\\)*\\$", skel):
        return line[:-1] + " ", skel[:-1] + " ", True
    return line, skel, False

HEAD = r"(?:^|(?<=[\s;&|({!`]))"  # command か予約語の始まり
WAIT = re.compile(HEAD + r"wait(?=\s)")
LOOP = re.compile(HEAD + r"(do|done)(?=$|[\s;&|)])", re.M)
KEYWORD = re.compile(HEAD + r"(for|while|until|select)(?=\s|\()", re.M)
ERREXIT = re.compile(HEAD + r"set\s[^;&|\n]*?-(?:[a-zA-Z]*e[a-zA-Z]*(?=[\s;]|$)|o\s+errexit)", re.M)
GAP = r"[ \t]*[;\n]\s*"  # command の区切り

def wait_opts(skel, pos):
    """wait の option を読む。(-n があるか, -p の変数, option の終わり)。"""
    n, var = False, None
    while True:
        m = re.compile(r"[ \t]+-([A-Za-z]+)").match(skel, pos)
        if not m:
            return n, var, pos
        flags, p, rest = m.group(1).partition("p")
        n, pos = n or "n" in flags, m.end()
        if p:
            v = re.compile(r"[ \t]+([A-Za-z_]\w*)").match(skel, pos)
            if rest:
                var = rest
            elif v:
                var, pos = v.group(1), v.end()

def loop_of(skel, at):
    """at を本体に持つ一番内のループの (頭の始まり, do, done)。無ければ None。"""
    marks = list(LOOP.finditer(skel))
    depth, do = 0, None
    for m in reversed([m for m in marks if m.start() < at]):
        depth += 1 if m.group(1) == "done" else -1
        if depth < 0:
            do = m
            break
    if do is None:
        return None
    heads = list(KEYWORD.finditer(skel, 0, do.start()))
    depth = 0
    for m in marks:
        if m.start() < at:
            continue
        depth += 1 if m.group(1) == "do" else -1
        if depth < 0:
            return (heads[-1].start(), do, m) if heads else None
    return None

def wait_ok(code, skel, at, pos, var):
    """at の wait -n が、空振りを受ける形か。pos は option の終わり。"""
    loop = loop_of(skel, at)
    if loop is None:
        return False
    head_at, do, done = loop
    head, before = code[head_at : do.start()].strip(), code[do.end() : at]
    # 待つ子の並びと 2>/dev/null など（command の区切りまで）
    pos = re.compile(r"(?:\d?>&\d|[^;&|\n])*").match(skel, pos).end()
    if var is None:
        # 読み直す形: 本体は wait だけで、終了コードを捨てる
        return (
            re.match(r"(?:while|until)\b", head) is not None
            and re.search(r"\$\(\s*jobs(?:\s+-[lprs]+)*\s*[|)]", head) is not None
            and before.strip() == ""
            and re.fullmatch(r"\|\|\s*(?:true|:)\s*;?\s*", code[pos : done.start()]) is not None
        )
    # [ ] の中は引用符が要る（空だと [ -n ] になり、いつも真）。[[ ]] の中は無くてもよい。括弧と引用符は対で閉じる
    v = r"\$\{" + re.escape(var) + r":?-\}"
    empty, filled = (
        r'(?:\[\s+' + op + r'\s+"' + v + r'"\s+\](?!\])|\[\[\s+' + op + r'\s+(?:"' + v + '"|' + v + r")\s+\]\])" for op in ("-z", "-n")
    )
    # 終了コードの受け方。|| st=$? は成功のとき st を書かないので、空振りの 127 が残らないよう、同じ回で先に 0 に戻す
    got = re.compile(r"(?:(?:&&\s*(\w+)=0\s*)?\|\|\s*(?:true|:|(\w+)=\$\?))?[ \t]*(?=[;\n]|$)").match(code, pos)
    if not got:
        return False
    if ERREXIT.search(skel) and "||" not in got.group(0):
        return False
    st = got.group(2)
    if st and got.group(1) != st and not re.search(r"(?:^|[\s;])" + st + r"=0\s*[;\n]", before):
        return False
    rest = re.sub(r"\A" + GAP + r"(?:local\s+)?\w+=\$\?[ \t]*(?=[;\n]|$)", "", code[got.end() : done.start()])
    nap = r"(?:sleep\s+[\w.]+" + GAP + ")?"
    # 条件が pid の空を見るループ: 本体の残りは無いか sleep だけ
    if re.fullmatch(r"while\s+" + empty + r"\s*;?", head) or re.fullmatch(r"until\s+" + filled + r"\s*;?", head):
        return re.fullmatch(r"[\s;]*" + nap, rest) is not None
    then, end = r"\s*;?\s*then\s+", r"(?=\s*(?:[;\n}]|$))"
    either = r"(?:\{\s*" + nap + ")?"
    # 空なら次の回へ。for は回が尽きると空のまま抜けるので、continue で打ち直すのは while と until だけ
    again = (filled + r"\s*\|\|\s*" + either + "continue", empty + r"\s*&&\s*" + either + "continue", r"if\s+" + empty + then + nap + "continue")
    if re.match(GAP + "(?:" + "|".join(again) + ")" + end, rest):
        return head.startswith(("while", "until"))
    # 空でなければ抜ける
    leave = (empty + r"\s*\|\|\s*break", filled + r"\s*&&\s*break", r"if\s+" + filled + then + "break")
    if not re.match(GAP + "(?:" + "|".join(leave) + ")" + end, rest):
        return False
    # 回に限りがあるループは空のまま抜けるので、すぐ後でも空かを見る
    if re.fullmatch(r"while\s+(?:true|:)\s*;?", head):
        return True
    return re.compile(GAP + r"(?:if\s+)?(?:" + empty + "|" + filled + ")").match(code, done.end()) is not None

def wait_lines(lines):
    """空振りを受けない wait -n の行番号の集合。"""
    code = skel = ""
    starts = []
    for line in lines:
        starts.append(len(code))
        c, k, more = mask(line)
        code += c + (" " if more else "\n")
        skel += k + (" " if more else "\n")
    found = set()
    # 1行の $( … ) の中（skel では潰れている）の wait -n は、形を見ずにどれも拾う
    for s in re.finditer(r"\$\(((?:[^()\n]|\([^()\n]*\))*)\)", code):
        inner = mask(s.group(1))[1]
        if any(wait_opts(inner, m.end())[0] for m in WAIT.finditer(inner)):
            found.add(bisect.bisect_right(starts, s.start()))
    for m in WAIT.finditer(skel):
        n, var, pos = wait_opts(skel, m.end())
        if n and not wait_ok(code, skel, m.start(), pos, var):
            found.add(bisect.bisect_right(starts, m.start()))
    return found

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
    waits = wait_lines(lines)
    for no, last, text in units(lines):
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
        if any(no <= w <= last for w in waits):
            hits.append("wait-n")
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

# 今いる repo で git が追跡するか、まだ add していない新しいシェルを files に入れる（この台本自身を除く）。
# 一覧を最後まで取れないときと、読めないファイルがあるときは落ちる（無いものとして飛ばさない）
collect() {
  files=()
  local f first
  git ls-files -z --cached --others --exclude-standard >"$tmp/list" || die "git ls-files が失敗した"
  while IFS= read -r -d '' f; do
    [ "$f" != tests/shell-lint.sh ] || continue
    if [ ! -f "$f" ]; then
      # 消したファイルは飛ばす。置き場に入れないなら、在るかが分からない
      if [ -d "$(dirname "$f")" ] && [ ! -x "$(dirname "$f")" ]; then die "読めないファイルがある: $f"; fi
      continue
    fi
    [ -r "$f" ] || die "読めないファイルがある: $f"
    case "$f" in
      *.sh) files+=("$f") ;;
      *) first='' # 画像なども通るので、先頭の 200 字だけを読む
        IFS= read -r -n 200 first <"$f" || true
        if [[ $first =~ ^#!.*[/\ ](bash|sh)([[:space:]]|$) ]]; then files+=("$f"); fi ;;
    esac
  done <"$tmp/list"
}
list_files() {
  local f
  collect
  [ "${#files[@]}" -ge 100 ] || die "見るファイルが少なすぎる（${#files[@]} 本）"
  # tests/ の外の台本（名前に .sh の無いものも）と、tests/ と検証の道の台本が入っているか
  for f in model/ image/build.sh tests/run tests/lib/run-tests.sh .claude/skills/verify-andon/scripts/drive.sh; do
    case " ${files[*]} " in *" $f"*) ;; *) die "見るファイルに $f が無い" ;; esac
  done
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
# 注釈の中の [[ の右辺
[[ $a == $b ]] || die x                                    #!eq-glob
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
# wait -n の見本。拾う形の 1 つ目と 2 つ目は、tests/run の runner とモデルの検査の台本に実際に書かれた形の写し
cat >"$tmp/wait.sh" <<'SAMPLE'
reap() {
  local pid st f s
  wait -n -p pid                                           #!wait-n
  st=$?
  f=${name_of[$pid]}
}
reap() {
  local p="" c=0
  wait -n -p p "${!pids[@]}" || c=$?                       #!wait-n
  [ -n "$p" ] || fail "終わりを受けられない（終了コード $c）"
}
wait -n || failed=1                                        #!wait-n
if ! wait -n; then failed=1; fi                            #!wait-n
wait -f -n "$a" "$b"; st=$?                                #!wait-n
wait -np pid; st=$?                                        #!wait-n
wait \                                                     #!wait-n
  -n
while wait -n; do n=$((n - 1)); done                       #!wait-n
while [ "$running" -ge "$jobs" ]; do wait -n || true; done #!wait-n
while [ "$(jobs -rp | wc -l)" -ge 2 ]; do wait -n || failed=1; done #!wait-n
while [ "$(jobs -rp | wc -l)" -ge 2 ]; do wait -n || true; n=$((n - 1)); done #!wait-n
for i in 1 2; do
  wait -n -p pid                                           #!wait-n
  [ -z "${pid:-}" ] || break
done
echo "$pid"
for i in 1 2; do
  wait -n -p pid || st=$?                                  #!wait-n
  [ -z "${pid:-}" ] || break
done
[ -n "${pid:-}" ] || die x
for i in 1 2; do
  wait -n -p pid                                           #!wait-n
  [ -z "$pid" ] || break
done
[ -n "${pid:-}" ] || die x
for i in 1 2; do
  wait -n -p pid                                           #!wait-n
  [ -n "${pid:-}" ] || continue
  break
done
while [ "$running" -gt 0 ]; do
  wait -n -p pid                                           #!wait-n
  running=$((running - 1))
  [ -n "${pid:-}" ] || continue
done
while [ "$running" -gt 0 ]; do
  wait -n -p pid                                           #!wait-n
  [ -n "${pid:-}" ] || { running=$((running - 1)); continue; }
done
while :; do
  wait -n -p pid # [ -z "${pid:-}" ] || break              #!wait-n
done
# 続きの印で終わる注釈 \
wait -n                                                    #!wait-n
[ -z "$a" ] && (wait -n)                                   #!wait-n
builtin wait -n 2>/dev/null                                #!wait-n
x="$(work & wait -n; echo "$?")"                           #!wait-n
for i in 1 2; do
  wait -n -p pid                                           #!wait-n
  [ -n ${pid:-} ] && break
done
[ -n "${pid:-}" ] || die x
for i in 1 2; do
  wait -n -p pid                                           #!wait-n
  [ -z "${pid:-}" ] || break
done
[ -n ${pid-} ] || die x
while [ "$running" -gt 0 ]; do wait -n -p pid; [ -n ${pid:-} ] || continue; done #!wait-n
until [ -n ${pid:-} ]; do wait -n -p pid; done             #!wait-n
while true; do wait -n -p pid; [ -z "${pid:-}" ]] || break; done #!wait-n
while true; do wait -n -p pid; [[ -n ${pid:-} ]] && break; done
for i in 1 2; do
  wait -n -p pid
  st=$?
  [ -z "${pid:-}" ] || break
done
if [ -z "${pid:-}" ]; then exit 2; fi
for i in 1 2 3; do
  c=0
  wait -n -p p "${!pids[@]}" || c=$? # 注釈
  [ -z "${p:-}" ] || break
  sleep 0.1
done
[ -n "${p:-}" ] || fail x
while [ "$running" -gt 0 ]; do
  wait -n -p pid && st=0 || st=$?
  [ -n "${pid:-}" ] || { sleep 0.1; continue; }
  running=$((running - 1))
done
while true; do wait -n -p pid; st=$?; if [ -n "${pid:-}" ]; then break; fi; done
pid=''; while [ -z "${pid:-}" ]; do wait -n -p pid; st=$?; done
while [ "$(jobs -rp | wc -l)" -ge "$par" ]; do wait -n || true; done
while [ "$(jobs -rp | wc -l)" -ge "$par" ]; do
  wait -n 2>/dev/null || :
done
wait -n || true # shell-lint: ok 終わりを数えない
wait
wait "$pid" || st=$?
wait -p pid "$a"
die "wait -n が空で帰る"
# wait -n は空で帰る
SAMPLE
# set -e の下では、|| で受けていない wait -n が 127 で帰ると、打ち直す前に台本が落ちる
cat >"$tmp/errexit.sh" <<'SAMPLE'
set -euo pipefail
while :; do
  wait -n -p pid                                           #!wait-n
  [ -z "${pid:-}" ] || break
done
while :; do
  wait -n -p pid || true
  [ -z "${pid:-}" ] || break
done
SAMPLE
# 印は外した写しを読ませる（\ で終わる行の印が、つないで読む形を崩さないように）
for sample in sample wait errexit; do
  sed -E 's/[[:space:]]*#![a-z-]+$//' "$tmp/$sample.sh" >"$tmp/bare.sh"
  scan "$tmp/bare.sh" | sed -E 's/^[^:]*:([0-9]+): ([a-z-]+):.*/\1 \2/' >"$tmp/got"
  grep -nE '#![a-z-]+$' "$tmp/$sample.sh" | sed -E 's/^([0-9]+):.*#!([a-z-]+)$/\1 \2/' >"$tmp/want"
  [ -s "$tmp/want" ] || die "見本 $sample に拾う形が無い"
  cmp -s "$tmp/got" "$tmp/want" || die "見本 $sample で読み手が合わない（印の行と拾った行）: $(diff "$tmp/want" "$tmp/got" | tr '\n' ' ')"
done
# 拾った行は、規則ごとの代わりの書き方を出す
check_out=$(bash tests/shell-lint.sh "$tmp/sample.sh" "$tmp/wait.sh" 2>&1 || true)
for want in '[[ "$a" == "$b" ]]' '[0123456789]' '[.] と [*]' '[ -z "${pid:-}" ] || break'; do
  grep -qF -- "$want" <<<"$check_out" || die "拾った行の文が代わりの書き方「$want」を名指さない"
done

# 一覧の取り方: 名前が英字でないシェルも入り、読めないファイルと git の失敗では落ちる
mkdir "$tmp/repo"
git init -q "$tmp/repo"
printf '#!/bin/sh\n' >"$tmp/repo/台本"
cp "$tmp/repo/台本" "$tmp/repo/日本語.sh"
got=$(cd "$tmp/repo" && collect && printf '%s\n' "${files[@]}" | sort | tr '\n' ' ') || die "見本の repo の一覧を取れない"
[ "$got" = "$(printf '%s\n' 台本 日本語.sh | sort | tr '\n' ' ')" ] || die "見本の repo の一覧が違う: $got"
if (cd "$tmp/repo" && git() { command git "$@"; return 3; } && collect) 2>/dev/null; then die "git ls-files の失敗を飛ばした"; fi
if [ "$(id -u)" != 0 ]; then # root は読み取りの権限に縛られない
  chmod 000 "$tmp/repo/台本"
  if (cd "$tmp/repo" && collect) 2>/dev/null; then die "読めないファイルを飛ばした"; fi
fi

list_files
check "${files[@]}"
echo "ok shell-lint: ${#files[@]} ファイル"
