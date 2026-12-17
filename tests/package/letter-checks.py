#!/usr/bin/env python3
"""tests/package/letter-checks.py — 文の字面を固定する検査の行が、base より増えていないかを見る（tests/README.md の
「文の字面を固定する検査を、新しく足さない」の行）。節 tests/package/67-no-new-letter-checks.sh が打つ。

usage: letter-checks.py [-C <repo>] --base <rev> [--head <rev>] [--list]

base と head（省くと作業の木。まだ add していないファイルも読む）の tests/ の下のシェル（*.sh）を同じ読み方で読み、ファイルごとに
「字面の行」を数える。どれかのファイルで head の数が base より多ければ、ファイルと新しい行の番号を出して終了コード 1 で終わる。
今ある行を書き換えるだけ（文の直しに合わせて決めた文を直す）なら数は増えないので落とさない。--list は head の字面の行を全部出す。

字面の行は、次の 2 つを満たす行である。
1. 行に「文」がある。文は、引用符の中か here-doc の本文にある、かな・漢字・全角の字を 4 字以上含む文字列である。
   ただし pass・fail・die・echo・printf の引数と、自分に足す代入（m="$m …"）の文字列は、検査の結果を言う文なので数えない。
2. 行が、文書を読む段にある。段は空の行で区切った行の並びで、段の中に文書のパス（package/skills の下・docs/ の下・
   .claude/skills の下・repo の中の .md）か、文書のパスを代入した変数か、文書のパスを渡して呼ぶ関数の定義があれば、文書を読む段と見る。
   変数は同じファイルの代入から辿る（tests/package/ の節と入口 tests/package.sh は同じシェルで回るので、まとめて辿る）。
   $tmp の下のような変数の下のパスは文書と見ない（command の出力や偽の入力を照らす振る舞いの検査は数えない）。

例外は、秘密・権限・公開・消す操作・マージの線を書いた文を照らす検査だけである。その段に注釈「# 字面の例外: <線> <理由>」
（線は 秘密・権限・公開・消す操作・マージの線 のどれか）を書くと、その段の行は数えない。ほかの語の注釈は誤りとして出す。
終了コード: 0 増えていない・1 増えた（か注釈の誤り）・2 引数か git の誤り。
"""
import fnmatch
import io
import os
import re
import subprocess
import sys
import tarfile

KINDS = ("秘密", "権限", "公開", "消す操作", "マージの線")
SELF = ("tests/package/67-no-new-letter-checks.sh",)
EXEMPT = re.compile(r"字面の例外:\s*(\S*)")
WIDE = re.compile(r"[\u3000-\u30ff\u3400-\u9fff\uff00-\uffef]")
DOC = re.compile(
    r"(?<![\w$/.{}~-])(?:package/skills(?:/[\w.*/-]*)?|package/templates(?:/[\w.*/-]*)?|package/[\w.*/-]*\.md|docs/[\w.*/-]+"
    r"|\.claude/skills/[\w.*/-]*|(?:tests|tests/host|model|schema|process)/README\.md|[A-Z][\w.-]*\.md)(?![\w])"
)
# 文書を読む command（段の頭の語）と、段を区切る記号
READ = re.compile(
    r"^\s*(?:(?:if|then|else|elif|do|while|until|!|command|time|local|export)\s+)*(?:[A-Za-z_]\w*=\S*\s+)*(?:\S*/)?"
    r"(grep|egrep|fgrep|sed|awk|cat|head|tail|diff|cmp|comm|wc|cut|sort|uniq|jq|python3|perl|mapfile|readarray|read)(?=\s|$)"
)
FIRST = re.compile(r"^\s*(?:(?:if|then|else|elif|do|while|until|!|command|local)\s+)*(?:[A-Za-z_]\w*=\S*\s+)*([A-Za-z_][\w-]*)")
SPLIT = re.compile(r"\|\||&&|[|;&()`]|\{\s")
POS = re.compile(r"\$\{?[1-9@*]")
FOR = re.compile(r"(?:^|[\s;&|(])for\s+([A-Za-z_]\w*)\s+in\s+([^;]*)")
ASSIGN = re.compile(r"(?:^|[\s;&|(])(?:local\s+|readonly\s+|export\s+|declare\s+(?:-\w+\s+)*)?([A-Za-z_]\w*)=((?:\"[^\"]*\"|'[^']*'|\([^)]*\)|[^\s;&|)])*)")
FUNC = re.compile(r"(?:^|[\s;&|(])(?:function\s+)?([A-Za-z_][\w-]*)\s*\(\)\s*\{?")
SELFADD = re.compile(r"([A-Za-z_]\w*)\+?=$")
HEREDOC = re.compile(r"(?<!<)<<(?!<)(-?)\s*(?:'([^']*)'|\"([^\"]*)\"|\\?([A-Za-z_][\w-]*))")


def git(repo, *args):
    p = subprocess.run(["git", "-C", repo, *args], capture_output=True)
    if p.returncode != 0:
        sys.stderr.write("git %s: %s\n" % (" ".join(args), p.stderr.decode(errors="replace").strip()))
        sys.exit(2)
    return p.stdout


def files_at(repo, rev):
    """rev の tests/ の下の *.sh を {パス: 中身} で返す（rev が None なら作業の木）"""
    out = {}
    if rev is None:
        names = git(repo, "ls-files", "--cached", "--others", "--exclude-standard", "-z", "--", "tests").decode().split("\0")
        for n in names:
            if n.endswith(".sh") and os.path.isfile(os.path.join(repo, n)):
                with open(os.path.join(repo, n), encoding="utf-8", errors="replace") as fh:
                    out[n] = fh.read()
        return out
    stack = ["tests"]
    while stack:
        d = stack.pop()
        p = subprocess.run(["git", "-C", repo, "show", "%s:%s/" % (rev, d)], capture_output=True)
        if p.returncode != 0:
            if d == "tests":
                return out
            continue
        for e in p.stdout.decode(errors="replace").splitlines()[2:]:
            if not e:
                continue
            if e.endswith("/"):
                stack.append("%s/%s" % (d, e[:-1]))
            elif e.endswith(".sh"):
                path = "%s/%s" % (d, e)
                out[path] = git(repo, "show", "%s:%s" % (rev, path)).decode("utf-8", errors="replace")
    return out


def wide(s):
    return len(WIDE.findall(s)) >= 4


def parse(text):
    """行ごとに {code, path, texts, comment, blank} を返す。code は注釈を落とした行（引用符の中は残す）、path は文書のパスを
    探す行（code から、文を持つ引用符の中身と here-doc の本文を除いたもの。文の中に書いたパスは偽の入力の文で、読む文書でない）、
    texts は数える文、blank は段を区切る空の行か（here-doc や引用符の中の空の行は区切らない）。
    here-doc の本文は、変数に代入する here-doc（x=$(cat <<'MD' …）のときだけ文として数える。ファイルや command に渡す
    here-doc は偽の入力で、振る舞いの検査の材料である"""
    lines = text.split("\n")
    res = []
    quote = None  # None・"'"・'"'
    qbuf, qpath, qstart_prefix = "", "", ""
    heredocs = []  # 次の行から始まる here-doc の (区切り, タブを除くか, 代入か)
    inbody = None
    for raw in lines:
        info = {"code": "", "path": "", "texts": [], "comment": "", "blank": False, "raw": raw}
        if inbody is not None:
            delim, strip, const = inbody
            body = raw.lstrip("\t") if strip else raw
            if body == delim:
                inbody = heredocs.pop(0) if heredocs else None
            elif const and wide(raw):
                info["texts"].append(raw)
            info["code"] = raw
            res.append(info)
            continue
        if quote is None and raw.strip() == "":
            info["blank"] = True
            res.append(info)
            continue
        code, path = [], []
        i, n = 0, len(raw)

        def close():
            if wide(qbuf):
                if not message(qstart_prefix, qbuf):
                    info["texts"].append(qbuf)
            else:
                path.append(qpath)

        while i < n:
            c = raw[i]
            if quote is not None:
                if quote == '"' and c == "\\" and i + 1 < n:
                    qbuf += raw[i : i + 2]
                    qpath += raw[i : i + 2]
                    code.append(raw[i : i + 2])
                    i += 2
                    continue
                if c == quote:
                    quote = None
                    close()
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
                i += 2
                continue
            if c == "#" and (i == 0 or raw[i - 1] in " \t;&|("):
                info["comment"] = raw[i:]
                break
            if c in "'\"":
                quote, qbuf, qpath = c, "", ""
                qstart_prefix = "".join(code)
                if c == "'" and code and code[-1] == "$":
                    qstart_prefix = qstart_prefix[:-1]
                code.append(c)
                path.append(c)
                i += 1
                continue
            m = HEREDOC.match(raw, i)
            if m:
                const = bool(re.search(r"[A-Za-z_]\w*=\$\(", "".join(code)))
                heredocs.append((m.group(2) or m.group(3) or m.group(4), m.group(1) == "-", const))
                code.append(m.group(0))
                path.append(m.group(0))
                i = m.end()
                continue
            code.append(c)
            path.append(c)
            i += 1
        if quote is not None:
            # 行をまたぐ引用符: この行の分を閉じたものとして扱い、次の行へ続ける
            if wide(qbuf):
                if not message(qstart_prefix, qbuf):
                    info["texts"].append(qbuf)
            else:
                path.append(qpath)
            qbuf, qpath = "", ""
        info["code"] = "".join(code)
        info["path"] = "".join(path)
        if quote is None and heredocs and inbody is None:
            inbody = heredocs.pop(0)
        res.append(info)
    return res


def message(prefix, s):
    """引用符の前の行の頭から、この文字列が結果を言う文か（pass・fail などの引数か、自分に足す代入か）"""
    seg = re.split(r"\|\||&&|[|;&]|\$\(|`", prefix)[-1]
    if re.match(r"\s*!?\s*(?:pass|fail|die|ok|note|skip|warn|echo|printf)(?:\s|$)", seg):
        return True
    m = SELFADD.search(prefix)
    if m and (prefix.endswith("+=") or s.startswith("$" + m.group(1)) or s.startswith("${" + m.group(1) + "}")):
        return True
    return False


def docvars(parsed_files):
    """文書のパスか文書を読んだ中身を代入した変数の名前の集まり（for の変数も、並べた語が全部文書なら入れる）。
    名前を使い回す（ほかの所で文書でない値を代入する）変数は入れない"""
    rhs = {}
    for parsed in parsed_files:
        for ln in parsed:
            for m in ASSIGN.finditer(ln["path"]):
                rhs.setdefault(m.group(1), []).append(m.group(2))
            for m in FOR.finditer(ln["path"]):
                rhs.setdefault(m.group(1), []).append(m.group(2))
    found = set()
    changed = True
    while changed:
        changed = False
        rx = varrx(found)
        for name, vals in rhs.items():
            if name not in found and all(docvalue(v, rx) for v in vals):
                found.add(name)
                changed = True
    return found


def docvalue(v, rx):
    """代入の右辺が文書のパスか、文書を読む command の出力か"""
    if v.startswith("$(") or v.startswith('"$('):
        return any(reads(seg, rx) for seg in SPLIT.split(v.lstrip('"')[2:]))
    return has_doc(v, rx)


def reads(seg, rx):
    """段（command の 1 つ）が文書を読むか: 読む command に文書を渡すか、文書から入力を取る"""
    if READ.match(seg) and has_doc(seg, rx):
        return True
    m = re.search(r"(?<![<])<(?![<(])\s*(.*)", seg)
    return bool(m and has_doc(m.group(1), rx))


def varrx(dv):
    if not dv:
        return None
    return re.compile(r"\$\{?(?:%s)(?![\w])" % "|".join(sorted(map(re.escape, dv))))


TREE = set()  # 読んでいる木の全部のファイルのパス（count が置く）


def exists(tok):
    """文書のパスが木に在るか（偽の repo に作る docs/a.md のような、木に無いパスは文書と見ない）"""
    tok = tok.rstrip("/")
    if any(c in tok for c in "*?["):
        return any(fnmatch.fnmatchcase(f, tok) or fnmatch.fnmatchcase(f, tok + "/*") for f in TREE)
    return tok in TREE or any(f.startswith(tok + "/") for f in TREE)


def has_doc(path, rx):
    return bool(any(exists(m.group(0)) for m in DOC.finditer(path)) or (rx and rx.search(path)))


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


def scan(group):
    """group: {パス: 中身}（同じシェルで回るファイルの組）。{パス: [(行番号, 行), …]} と注釈の誤り [(パス, 行番号, 語)] を返す"""
    parsed = {p: parse(t) for p, t in group.items()}
    rx = varrx(docvars(parsed.values()))
    # 文書を渡して呼ぶ command の名前と、位置の引数を読む command を持つ関数の名前
    called, posread = set(), set()
    for p, lines in parsed.items():
        for para in paragraphs(lines):
            defs, pos = [], False
            for idx in para:
                path = lines[idx]["path"]
                defs += FUNC.findall(lines[idx]["code"])
                for seg in SPLIT.split(path):
                    if has_doc(seg, rx):
                        m = FIRST.match(seg)
                        if m:
                            called.add(m.group(1))
                    if READ.match(seg) and POS.search(seg):
                        pos = True
            if pos:
                posread.update(defs)
    docfunc = called & posread
    hits, bad = {}, []
    for p, lines in parsed.items():
        hits[p] = []
        for para in paragraphs(lines):
            doc = False
            exempt = False
            for idx in para:
                ln = lines[idx]
                for seg in SPLIT.split(ln["path"]):
                    if reads(seg, rx):
                        doc = True
                    m = FIRST.match(seg)
                    if m and m.group(1) in docfunc and has_doc(seg, rx):
                        doc = True
                if any(f in docfunc for f in FUNC.findall(ln["code"])):
                    doc = True
                m = EXEMPT.search(ln["comment"])
                if m:
                    if m.group(1) in KINDS:
                        exempt = True
                    else:
                        bad.append((p, idx + 1, m.group(1)))
            if not doc or exempt:
                continue
            for idx in para:
                if lines[idx]["texts"]:
                    hits[p].append((idx + 1, lines[idx]["raw"]))
    return hits, bad


def groups(files):
    pkg = {p: t for p, t in files.items() if p.startswith("tests/package/") or p == "tests/package.sh"}
    out = [pkg] if pkg else []
    out += [{p: t} for p, t in files.items() if p not in pkg]
    return out


def tree(repo, rev):
    """rev の全部のファイルのパス（rev が None なら作業の木。まだ add していないファイルも）"""
    if rev is None:
        return set(git(repo, "ls-files", "--cached", "--others", "--exclude-standard", "-z").decode().split("\0")) - {""}
    tar = subprocess.run(["git", "-C", repo, "archive", "--format=tar", rev], capture_output=True)
    if tar.returncode != 0:
        sys.stderr.write("git archive %s: %s\n" % (rev, tar.stderr.decode(errors="replace").strip()))
        sys.exit(2)
    with tarfile.open(fileobj=io.BytesIO(tar.stdout)) as t:
        return {m.name for m in t.getmembers() if m.isfile()}


def count(files, paths):
    global TREE
    TREE = paths
    files = {p: t for p, t in files.items() if p not in SELF}
    hits, bad = {}, []
    for g in groups(files):
        h, b = scan(g)
        hits.update(h)
        bad += b
    return hits, bad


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
            for n, raw in hh[p]:
                print("%s:%d: %s" % (p, n, raw.strip()))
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
        print("%s:%d: 注釈「字面の例外: %s」の線が 5 つのどれでもない（%s のどれかを書く）" % (p, n, w or "（空）", "・".join(KINDS)))
        rc = 1
    for p in sorted(hh):
        before = bh.get(p, [])
        if len(hh[p]) <= len(before):
            continue
        seen = {}
        for _, raw in before:
            k = " ".join(raw.split())
            seen[k] = seen.get(k, 0) + 1
        new = []
        for n, raw in hh[p]:
            k = " ".join(raw.split())
            if seen.get(k):
                seen[k] -= 1
            else:
                new.append(str(n))
        print(
            "%s: 文の字面を固定する行が %d 行から %d 行に増えた（新しい行 %s）"
            % (p, len(before), len(hh[p]), " ".join(new[:12]) + (" …" if len(new) > 12 else ""))
        )
        rc = 1
    if rc:
        print(
            "文の字面を固定する検査は新しく足さない（tests/README.md）。例外は %s を書いた文を照らす検査だけで、"
            "その段に注釈「# 字面の例外: <線> <理由>」を書く。振る舞いの検査は command の出力を照らし、文書のパスと同じ段に置かない"
            % "・".join(KINDS)
        )
    return rc


if __name__ == "__main__":
    sys.exit(main(sys.argv[1:]))
