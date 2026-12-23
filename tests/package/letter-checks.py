#!/usr/bin/env python3
"""tests/package/letter-checks.py — 文の字面を固定する検査の文が、base より増えていないかを見る（tests/README.md の
「文の字面を固定する検査を、新しく足さない」の行）。節 tests/package/67-no-new-letter-checks.sh が打つ。

usage: letter-checks.py [-C <repo>] --base <rev> [--head <rev>] [--list]

base と head（省くと作業の木。まだ add していないファイルも読む）の tests/package/ の下のシェル（*.sh）と台本（.py・.js・.mjs・.cjs・.ts。全体を 1 つの台本の本文として読む）と、
入口の tests/package.sh を同じ読み方で読み、「字面の文」を数える。全部のファイルの合計が base より多ければ、数の増えたファイルと行の番号を出して終了コード 1 で終わる。
tests/lib/ は変数と関数を辿るためだけに読み、文は数えない。tests/ のほかの検査は読まない（ADR-0093 決めたこと 3。字面の検査を足したかはレビューで見る）。
今ある文を書き換えるだけ（文の直しに合わせて決めた文を直す）・ファイルの名前を変えるだけ・行を分けるだけなら数は増えない。
--list は head の字面の文を持つ行を全部出す。

字面の文は、文書を読む段にある文である。
1. 文は、かな・漢字・全角の字を 4 字以上含む文字列である。引用符の中（"…" の中の $( … ) も）・引用符の外の語・here-doc の本文
   （python などの台本に渡す here-doc は、本文の引用符の中）から拾う。pass・fail・die・ok・note・skip・warn の引数と、出力を
   pipe・ファイル・$( … ) に渡さない echo・printf の引数と、自分に足す代入（m="$m …"・m+=…・m="${m:+$m }…"・a=("${a[@]}" …)）の
   文字列は、検査の結果を言う文なので数えない。
2. 段は空の行で区切った行の並びである。木に在る文書（package/skills・package/templates・package/ の下の .md・docs・
   .claude/skills・root の大文字で始まる .md・tests などの README.md）のパスか、それを代入した変数を、読む command（grep・sed・cat・
   diff・git・rg など）に渡すか < で読むか、位置の引数を読む関数に渡すか、台本の here-doc の本文で名指す段を、文書を読む段と見る。
   変数は、同じファイルのその行より前の最後の代入で決め、ファイルの中に代入が無ければ、同じシェルで回るファイル（tests/package/ の
   節と入口 tests/package.sh）と tests/lib/ の代入のどれかが文書なら文書と見る。./ と $PWD/ と $(dirname "$0")/../ の後ろのパスも見る。
   木に無いパス（振る舞いの検査が偽の repo に作る docs/a.md など）と、$tmp のような変数の後ろのパスは文書と見ない。

例外は、秘密・権限・公開・消す操作・マージの線を書いた文を照らす検査だけである。その段に注釈「# 字面の例外: <線> <理由>」
（線は 秘密・権限・公開・消す操作・マージの線 のどれか。理由は空にしない）を書くと、その段の文は数えない。線か理由の誤った注釈は
誤りとして出す。この節 tests/package/67-no-new-letter-checks.sh は自分の確かめに字面の文の見本を持つので数えない。
終了コード: 0 増えていない・1 増えた（か注釈の誤り）・2 引数・git の誤りか読めないファイル。
"""
import fnmatch
import io
import os
import re
import subprocess
import sys
import tarfile

KINDS = ("秘密", "権限", "公開", "消す操作", "マージの線")
SELF = ("tests/package/67-no-new-letter-checks.sh", "tests/package/letter-checks.py")
# シェルのほかに読む台本（全体を 1 つの台本の本文として読む）
SCRIPT = (".py", ".js", ".mjs", ".cjs", ".ts")
TARGET = re.compile(r">\s*[\"']?[^\s\"']*\.(?:py|js|mjs|cjs|ts|pl|rb|sh)[\"']?\s*$")
EXEMPT = re.compile(r"字面の例外:\s*(\S*)\s*(.*)")
WIDE = re.compile(r"[\u3000-\u30ff\u3400-\u9fff\uff00-\uffef]")
DOC = re.compile(
    r"(?<![\w$/.{}~-])(?:package/skills(?:/[\w.*/-]*)?|package/templates(?:/[\w.*/-]*)?|package/[\w.*/-]*\.md|docs(?:/[\w.*/-]*)?"
    r"|\.claude/skills(?:/[\w.*/-]*)?|(?:tests|tests/host|model|schema|process)/README\.md|[A-Z][\w.-]*\.md)(?![\w])"
)
# 文書のパスの前に付いても、木の中を指すままの書き方
PREFIX = re.compile(r"\$\{?PWD\}?/|\$\(pwd\)/|\$\(dirname \"?\$\{?0\}?\"?\)/\.\./|(?<![\w.])\./")
READ = re.compile(
    r"^\s*(?:(?:if|then|else|elif|do|while|until|!|command|time|local|export)\s+)*(?:[A-Za-z_]\w*=\S*\s+)*(?:\S*/)?"
    r"(grep|egrep|fgrep|rg|git|sed|awk|cat|head|tail|diff|cmp|comm|wc|cut|sort|uniq|jq|python3?|perl|ruby|node|mapfile|readarray|read|find|ls)(?=\s|$)"
)
FIRST = re.compile(r"^\s*(?:(?:if|then|else|elif|do|while|until|!|command|local)\s+)*(?:[A-Za-z_]\w*=\S*\s+)*([A-Za-z_][\w-]*)")
SPLIT = re.compile(r"\|\||&&|[|;&()`]|\{\s")
POS = re.compile(r"\$\{?[1-9@*]")
VAR = re.compile(r"\$\{?([A-Za-z_]\w*)")
FOR = re.compile(r"(?:^|[\s;&|(])for\s+([A-Za-z_]\w*)\s+in\s+([^;]*)")
ASSIGN = re.compile(
    r"(?:^|[\s;&|(])(?:local\s+|readonly\s+|export\s+|declare\s+(?:-\w+\s+)*)?([A-Za-z_]\w*)\+?=((?:\"[^\"]*\"|'[^']*'|\([^)]*\)|[^\s;&|)])*)"
)
FUNC = re.compile(r"(?:^|[\s;&|(])(?:function\s+)?([A-Za-z_][\w-]*)\s*\(\)\s*\{?")
MSG = r"(?:pass|fail|die|ok|note|skip|warn)"
SAY = r"(?:echo|printf)"
HEREDOC = re.compile(r"(?<!<)<<(?!<)(-?)\s*(?:'([^']*)'|\"([^\"]*)\"|\\?([A-Za-z_][\w-]*))")
INTERP = re.compile(r"(?:^|[\s;&|(])(?:\S*/)?(?:python3?|node|perl|ruby|jq|awk|bash|sh)(?=\s|$)")
TREE = set()  # 読んでいる木の全部のファイルのパス（count が置く）
DIRS = set()


def gitenv():
    """受け継いだ GIT_DIR などを外す（-C で渡した repo を読む）"""
    return {k: v for k, v in os.environ.items() if k not in ("GIT_DIR", "GIT_WORK_TREE", "GIT_INDEX_FILE", "GIT_COMMON_DIR")}


def git(repo, *args):
    p = subprocess.run(["git", "-C", repo, *args], capture_output=True, env=gitenv())
    if p.returncode != 0:
        sys.stderr.write("git %s: %s\n" % (" ".join(args), p.stderr.decode(errors="replace").strip()))
        sys.exit(2)
    return p.stdout


def counted(path):
    """字面の文を数えるファイルか（tests/package/ の下と、入口の tests/package.sh）"""
    return path.startswith("tests/package/") or path == "tests/package.sh"


def readable(path):
    """中身を読むファイルか（数えるファイルと、変数と関数を辿るだけの tests/lib/）"""
    return path.endswith((".sh",) + SCRIPT) and (counted(path) or path.startswith("tests/lib/"))


def files_at(repo, rev):
    """rev の読むファイルを {パス: 中身} で返す（rev が None なら作業の木。symlink は git と同じくリンク先の文字列）"""
    out = {}
    if rev is None:
        names = git(repo, "ls-files", "--cached", "--others", "--exclude-standard", "-z", "--", "tests").decode().split("\0")
        for n in names:
            if not readable(n):
                continue
            full = os.path.join(repo, n)
            try:
                if os.path.islink(full):
                    out[n] = os.readlink(full)
                    continue
                with open(full, encoding="utf-8", errors="replace") as fh:
                    out[n] = fh.read()
            except FileNotFoundError:
                continue  # 一覧を取ったあとに消えたファイル（並べて走る検査の一時のファイル）
            except OSError as e:
                sys.stderr.write("%s を読めない: %s\n" % (n, e))
                sys.exit(2)
        return out
    stack = ["tests"]
    while stack:
        d = stack.pop()
        p = subprocess.run(["git", "-C", repo, "show", "%s:%s/" % (rev, d)], capture_output=True, env=gitenv())
        if p.returncode != 0:
            if d == "tests":
                return out
            sys.stderr.write("git show %s:%s/: %s\n" % (rev, d, p.stderr.decode(errors="replace").strip()))
            sys.exit(2)
        for e in p.stdout.decode(errors="replace").splitlines()[2:]:
            if not e:
                continue
            path = "%s/%s" % (d, e)
            if e.endswith("/"):
                if path.startswith(("tests/package/", "tests/lib/")):
                    stack.append(path[:-1])
            elif readable(path):
                out[path] = git(repo, "show", "%s:%s" % (rev, path)).decode("utf-8", errors="replace")
    return out


def tree(repo, rev):
    """rev の全部のファイルのパス（rev が None なら作業の木。まだ add していないファイルも）"""
    if rev is None:
        return set(git(repo, "ls-files", "--cached", "--others", "--exclude-standard", "-z").decode().split("\0")) - {""}
    tar = subprocess.run(["git", "-C", repo, "archive", "--format=tar", rev], capture_output=True, env=gitenv())
    if tar.returncode != 0:
        sys.stderr.write("git archive %s: %s\n" % (rev, tar.stderr.decode(errors="replace").strip()))
        sys.exit(2)
    with tarfile.open(fileobj=io.BytesIO(tar.stdout)) as t:
        return {m.name for m in t.getmembers() if not m.isdir()}


def wide(s):
    return len(WIDE.findall(s)) >= 4


def message(prefix, s):
    """引用符の前の行の頭から、この文字列が結果を言う文か（pass・fail などの引数か、自分に足す代入か）"""
    seg = re.split(r"\|\||&&|[|;&]|\$\(|`", prefix)[-1]
    if re.match(r"\s*!?\s*%s(?:\s|$)" % MSG, seg):
        return True
    m = re.search(r"([A-Za-z_]\w*)(\+?)=\(?(.*)$", seg)
    if m:
        name, rest = m.group(1), m.group(3)
        if m.group(2) or re.search(r"\$\{?%s(?![\w])" % re.escape(name), rest) or s.startswith("$" + name) or s.startswith("${" + name):
            return True
    return False


def saying(prefix):
    """引用符の前の行の頭から、この文字列が echo・printf の引数か"""
    seg = re.split(r"\|\||&&|[|;&]|\$\(|`", prefix)[-1]
    return bool(re.match(r"\s*!?\s*%s(?:\s|$)" % SAY, seg))


def sent(prefix, rest):
    """echo・printf の出力が pipe・ファイル・$( … ) に渡るか（渡れば文は比べに使う文）"""
    seg = re.split(r"\$\(", prefix)
    if len(seg) > 1 and re.match(r"\s*%s(?:\s|$)" % SAY, seg[-1]):
        return True
    tail = re.split(r"\|\||&&|;", rest)[0]
    if re.search(r"(?<![|])\|(?![|])", tail):
        return True
    return bool(re.search(r"(?<![0-9&])>>?\s*(?!&|/dev/null)\S", tail))


def parse_script(text):
    """.py などの台本: 全体を 1 つの台本の本文（here-doc の番号 0）として読む。文は引用符の中の文字列"""
    res = []
    for raw in text.split("\n"):
        info = {"code": raw, "path": PREFIX.sub("", raw), "texts": [], "comment": "", "blank": raw.strip() == "", "raw": raw, "body": True, "hid": 0}
        for m in re.finditer(r"'([^'\n]*)'|\"([^\"\n]*)\"|`([^`\n]*)`", raw):
            t = next(g for g in m.groups() if g is not None)
            if wide(t):
                info["texts"].append(t)
        m = re.search(r"(?:#|//)\s*(字面の例外:.*)", raw)
        if m:
            info["comment"] = m.group(1)
        res.append(info)
    return res


def parse(text, name=""):
    if name.endswith(SCRIPT):
        return parse_script(text)
    """行ごとに {code, path, texts, comment, blank, body} を返す。code は注釈を落とした行、path は文書のパスを探す行
    （一重引用符の中の文と here-doc の本文を除く。文の中に書いたパスは偽の入力の文で、読む文書でない）、texts は数える文、
    blank は段を区切る空の行か、body は台本の here-doc の本文で文書を名指すか"""
    lines = text.split("\n")
    res = []
    quote = None  # None・"'"・'"'・"$'"
    qbuf, qpath, qprefix = "", "", ""
    heredocs = []  # 次の行から始まる here-doc の (区切り, タブを除くか, 台本か)
    inbody = None
    pend = []  # echo・printf の引数（行の終わりで、出力の行き先を見て決める）
    hid = 0  # here-doc の番号
    for raw in lines:
        info = {"code": "", "path": "", "texts": [], "comment": "", "blank": False, "raw": raw, "body": False, "hid": None}
        if inbody is not None:
            delim, strip, interp, h = inbody
            body = raw.lstrip("\t") if strip else raw
            if interp is None:
                # 本文の 1 行目が #! なら台本。台本の本文の文は、その本文が文書を名指すときだけ数える（偽の command の台本は数えない）
                interp = body.startswith("#!")
                inbody = (delim, strip, interp, h)
            if body == delim:
                inbody = heredocs.pop(0) if heredocs else None
            elif interp:
                info["body"] = True
                info["hid"] = h
                info["path"] = PREFIX.sub("", raw)
                for m in re.finditer(r"'([^']*)'|\"([^\"]*)\"", raw):
                    t = m.group(1) if m.group(1) is not None else m.group(2)
                    if wide(t):
                        info["texts"].append(t)
            elif wide(raw):
                info["texts"].append(raw)
            info["code"] = raw
            res.append(info)
            continue
        if quote is None and raw.strip() == "":
            info["blank"] = True
            res.append(info)
            continue
        code, path, unq = [], [], []
        pend = []
        i, n = 0, len(raw)

        def close():
            if quote == "'" and wide(qbuf):
                pass  # 一重引用符の中の文に書いたパスは読まない
            else:
                path.append(qpath)
            if wide(qbuf) and not message(qprefix, qbuf):
                if saying(qprefix):
                    pend.append((qprefix, len(code), qbuf))
                else:
                    info["texts"].append(qbuf)

        while i < n:
            c = raw[i]
            if quote is not None:
                if quote in ('"', "$'") and c == "\\" and i + 1 < n:
                    qbuf += raw[i : i + 2]
                    qpath += raw[i : i + 2]
                    code.append(raw[i : i + 2])
                    i += 2
                    continue
                if c == quote[-1]:
                    close()
                    quote = None
                    path.append(c)
                else:
                    qbuf += c
                    qpath += c
                code.append(c)
                i += 1
                continue
            if c == "\\" and i + 1 < n:
                code.append(raw[i : i + 2])
                path.append(raw[i : i + 2])
                unq.append(" ")
                i += 2
                continue
            if c == "#" and (i == 0 or raw[i - 1] in " \t;&|("):
                info["comment"] = raw[i:]
                break
            if c in "'\"":
                quote, qbuf, qpath = c, "", ""
                qprefix = "".join(code)
                if c == "'" and code and code[-1] == "$":
                    quote = "$'"
                    qprefix = qprefix[:-1]
                code.append(c)
                path.append(c)
                unq.append(" ")
                i += 1
                continue
            m = HEREDOC.match(raw, i)
            if m:
                before = "".join(code)
                if before.count("((") > before.count("))"):
                    code.append(m.group(0))  # 算術の中の << はずらし
                    path.append(m.group(0))
                    unq.append(" ")
                    i = m.end()
                    continue
                seg = SPLIT.split(before)[-1] if SPLIT.split(before) else before
                # 台本に渡す here-doc と、台本のファイルに書き出す here-doc は台本の本文として読む
                interp = True if INTERP.search(" " + seg) or TARGET.search(seg) else None
                hid += 1
                heredocs.append((m.group(2) or m.group(3) or m.group(4), m.group(1) == "-", interp, hid))
                code.append(m.group(0))
                path.append(m.group(0))
                unq.append(" ")
                i = m.end()
                continue
            code.append(c)
            path.append(c)
            unq.append(c)
            i += 1
        if quote is not None:
            # 行をまたぐ引用符: この行の分を閉じたものとして扱い、次の行へ続ける
            q = quote
            close()
            quote = q
            qbuf, qpath = "", ""
        info["code"] = "".join(code)
        info["path"] = PREFIX.sub("", "".join(path))
        for qp, end, t in pend:
            if sent(qp, info["code"][end:]):
                info["texts"].append(t)
        # 引用符の外の語（結果を言う command の行を除く）
        first = FIRST.match(info["code"])
        if not (first and re.fullmatch(MSG + "|" + SAY, first.group(1))):
            for w in re.findall(r"\S+", "".join(unq)):
                if wide(w):
                    info["texts"].append(w)
        if quote is None and heredocs and inbody is None:
            inbody = heredocs.pop(0)
        res.append(info)
    return res


def exists(tok):
    """文書のパスが木に在るか（偽の repo に作る docs/a.md のような、木に無いパスは文書と見ない）"""
    tok = tok.rstrip("/")
    if any(c in tok for c in "*?["):
        return any(fnmatch.fnmatchcase(f, tok) or fnmatch.fnmatchcase(f, tok + "/*") for f in TREE)
    return tok in TREE or tok in DIRS


def has_doc(path, dv):
    if any(exists(m.group(0)) for m in DOC.finditer(path)):
        return True
    return any(v in dv for v in VAR.findall(path))


def docvalue(v, dv):
    """代入の右辺が文書のパスか、文書を読む command の出力か"""
    v2 = v.lstrip('"')
    if v2.startswith("$("):
        return any(reads(seg, dv) for seg in SPLIT.split(v2[2:]))
    return has_doc(v, dv)


def reads(seg, dv):
    """段（command の 1 つ）が文書を読むか: 読む command に文書を渡すか、文書から入力を取る"""
    if READ.match(seg) and has_doc(seg, dv):
        return True
    m = re.search(r"(?<![<])<(?![<(])\s*(.*)", seg)
    return bool(m and has_doc(m.group(1), dv))


def paragraphs(parsed):
    out, cur = [], []
    for idx, ln in enumerate(parsed):
        if ln["blank"]:
            if cur:
                out.append(cur)
            cur = []
        else:
            cur.append(idx)
    if cur:
        out.append(cur)
    return out


def linevars(parsed, anydoc):
    """行ごとに、その行で文書と見る変数の集まり（その行より前の最後の代入で決める。代入の無い名前は anydoc）"""
    cur = {}
    out = []
    for ln in parsed:
        dv = {n for n in anydoc if n not in cur} | {n for n, d in cur.items() if d}
        out.append(dv)
        for m in ASSIGN.finditer(ln["path"]):
            cur[m.group(1)] = bool(docvalue(m.group(2), dv)) or (cur.get(m.group(1), False) and "+=" in m.group(0))
        for m in FOR.finditer(ln["path"]):
            cur[m.group(1)] = all(has_doc(w, dv) for w in m.group(2).split()) if m.group(2).split() else False
    return out


def anydocvars(parsed_files):
    """どこかで文書のパスか文書を読んだ中身を代入した変数の名前"""
    found = set()
    changed = True
    while changed:
        changed = False
        for parsed in parsed_files:
            for ln in parsed:
                pairs = [(m.group(1), m.group(2)) for m in ASSIGN.finditer(ln["path"])]
                pairs += [(m.group(1), m.group(2)) for m in FOR.finditer(ln["path"])]
                for name, v in pairs:
                    if name not in found and docvalue(v, found):
                        found.add(name)
                        changed = True
    return found


def scan(group, context):
    """group: {パス: 中身}（同じシェルで回るファイルの組）。context は変数と関数を辿るだけのファイル（tests/lib/）。
    {パス: [(行番号, 文の数, 行), …]} と注釈の誤り [(パス, 行番号, 語)] を返す"""
    parsed = {p: parse(t, p) for p, t in group.items()}
    ctx = {p: parse(t, p) for p, t in context.items() if p not in group}
    anydoc = anydocvars(list(parsed.values()) + list(ctx.values()))
    lv = {p: linevars(lines, anydoc) for p, lines in list(parsed.items()) + list(ctx.items())}
    # 文書を渡して呼ぶ command の名前と、位置の引数を読む関数の名前
    called, posread = set(), set()
    for p, lines in list(parsed.items()) + list(ctx.items()):
        for para in paragraphs(lines):
            defs, pos, rd = [], False, False
            for idx in para:
                path = lines[idx]["path"]
                defs += FUNC.findall(lines[idx]["code"])
                if POS.search(path):
                    pos = True
                for seg in SPLIT.split(path):
                    if has_doc(seg, lv[p][idx]):
                        m = FIRST.match(seg)
                        if m:
                            called.add(m.group(1))
                    if READ.match(seg):
                        rd = True
            if pos and rd:
                posread.update(defs)
    docfunc = called & posread
    hits, bad = {}, []
    for p, lines in parsed.items():
        hits[p] = []
        # 文書を名指す台本の本文（here-doc の番号）
        hdoc = {ln["hid"] for ln in lines if ln["body"] and any(exists(m.group(0)) for m in DOC.finditer(ln["path"]))}
        for para in paragraphs(lines):
            doc = False
            exempt = False
            for idx in para:
                ln = lines[idx]
                dv = lv[p][idx]
                if ln["body"] and ln["hid"] in hdoc:
                    doc = True
                for seg in SPLIT.split(ln["path"]):
                    if reads(seg, dv):
                        doc = True
                    m = FIRST.match(seg)
                    if m and m.group(1) in docfunc and has_doc(seg, dv):
                        doc = True
                if any(f in docfunc for f in FUNC.findall(ln["code"])):
                    doc = True
                m = EXEMPT.search(ln["comment"])
                if m:
                    if m.group(1) in KINDS and m.group(2).strip():
                        exempt = True
                    else:
                        bad.append((p, idx + 1, (m.group(1) + " " + m.group(2)).strip()))
            if not doc or exempt:
                continue
            for idx in para:
                if lines[idx]["body"] and lines[idx]["hid"] not in hdoc:
                    continue
                if lines[idx]["texts"]:
                    hits[p].append((idx + 1, len(lines[idx]["texts"]), lines[idx]["raw"]))
    return hits, bad


def count(files, paths):
    global TREE, DIRS
    TREE = paths
    DIRS = set()
    for f in paths:
        d = os.path.dirname(f)
        while d and d not in DIRS:
            DIRS.add(d)
            d = os.path.dirname(d)
    lib = {p: t for p, t in files.items() if p.startswith("tests/lib/")}
    # 節と入口は同じシェルで回るので、1 つの組で読む
    return scan({p: t for p, t in files.items() if counted(p) and p not in SELF}, lib)


def total(h):
    return sum(k for _, k, _ in h)


def main(argv):
    repo, base, head, listing = ".", None, None, False
    i = 0
    while i < len(argv):
        a = argv[i]
        if a in ("-C", "--base", "--head") and i + 1 < len(argv):
            if a == "-C":
                repo = argv[i + 1]
            elif a == "--base":
                base = argv[i + 1]
            else:
                head = argv[i + 1]
            i += 2
        elif a == "--list":
            listing = True
            i += 1
        else:
            sys.stderr.write("usage: letter-checks.py [-C <repo>] --base <rev> [--head <rev>] [--list]\n")
            return 2
    hh, hbad = count(files_at(repo, head), tree(repo, head))
    if listing:
        for p in sorted(hh):
            for n, k, raw in hh[p]:
                print("%s:%d: (%d) %s" % (p, n, k, raw.strip()))
        return 0
    if base is None:
        sys.stderr.write("usage: letter-checks.py [-C <repo>] --base <rev> [--head <rev>] [--list]\n")
        return 2
    git(repo, "rev-parse", "-q", "--verify", base + "^{commit}")
    bh, bbad = count(files_at(repo, base), tree(repo, base))
    rc = 0
    old_bad = {(p, w) for p, _, w in bbad}
    for p, n, w in hbad:
        if (p, w) in old_bad:
            continue
        print("%s:%d: 注釈「字面の例外: %s」の線が 5 つのどれでもないか、理由が無い（線は %s のどれか）" % (p, n, w, "・".join(KINDS)))
        rc = 1
    hsum = sum(total(h) for h in hh.values())
    bsum = sum(total(h) for h in bh.values())
    if hsum > bsum:
        for p in sorted(hh):
            before = bh.get(p, [])
            if total(hh[p]) <= total(before):
                continue
            seen = {}
            for _, _, raw in before:
                k = " ".join(raw.split())
                seen[k] = seen.get(k, 0) + 1
            new = []
            for n, _, raw in hh[p]:
                k = " ".join(raw.split())
                if seen.get(k):
                    seen[k] -= 1
                else:
                    new.append(str(n))
            print(
                "%s: 文の字面を固定する文が %d から %d に増えた（新しい行 %s）"
                % (p, total(before), total(hh[p]), " ".join(new[:12]) + (" …" if len(new) > 12 else ""))
            )
        print("tests/package/ の下と tests/package.sh の合計: %d から %d" % (bsum, hsum))
        rc = 1
    if rc:
        print(
            "文の字面を固定する検査は新しく足さない（tests/README.md）。例外は %s を書いた文を照らす検査だけで、"
            "その段に注釈「# 字面の例外: <線> <理由>」を書く。振る舞いの検査は command の出力を照らし、文書を読む行と同じ段に置かない"
            % "・".join(KINDS)
        )
    return rc


if __name__ == "__main__":
    sys.exit(main(sys.argv[1:]))
