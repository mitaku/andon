#!/usr/bin/env bash
# tests/adr-index.sh [--root <dir>] [--list | --write-list | --guards | --pending [<ADR の番号> [<決定の番号>…]] | --find <語かパス>]
#
#   --list        今の ADR の一覧を、1 本 1 行で番号の順に出す（ADR-0055 決めたこと 3）。
#   --write-list  docs/adr/README.md の見出し「## 一覧」から下を、CHANGELOG.md の一番上のバージョンと本数の 1 行と、--list の出力で
#                 置き換える。打つのはバージョンを切る PR（docs/operate.md §14）。ADR の PR は一覧に触らない。
#   読むだけの口（ADR-0077 決めたこと 8）。行は「ADR-NNNN | 決定の番号 | 何を決めたか | 今の正 | 守るもの | 今」の 1 行で出す。
#   --pending     「今」が「まだ実装していない」で始まる行を出す。ADR の番号を渡すと、その ADR の行（決定の番号も渡すと、その行）の
#                 どれかが残っていれば終了コード 1 でその行を、残っていなければ 0 で 1 行を出す。索引に無い番号は終了コード 2。
#   --find        「何を決めたか」か「今の正」に語かパスを含む行を出す。無ければ終了コード 1。
#   --guards      守るものの値ごとの件数と、「生きている」で「まだ無い」の行と、一部だけ実装した行と、「（言及）」の印の数を出す。
#   --root <dir>  その木を見る・読む・書く（自己確認の写しに使う）。
#
# 口が無ければ検査する。ADR の冒頭の決定の索引がずれていないこと（ADR-0033 決めたこと 5・6、受け入れ条件 1〜4）。
#   - 全部の ADR に索引（見出し「## 決定の索引」）が要る。索引が冒頭の最初の節にあり、表が 5 列
#     （# ・何を決めたか・今の正・守るもの・今。ADR-0077 決めたこと 3）で、番号の並びが「決めたこと」の番号の並びと同じ。
#     守るものの無い 4 列の表は落ちる（ADR-0077 決めたこと 11）。「今の正」は「この ADR」か、repo に在るパスを `…` で書く。
#     「今」は 生きている・覆された・役目を終えた・まだ実装していない のどれかで始まる。
#     覆されたは、どこが覆したかを「覆された → ADR-NNNN」か「覆された → この ADR の N」で書く（あとに（…）を添えてよい）。
#     ADR-NNNN は在る別の ADR、N はその ADR の「決めたこと」に在る、行の自分と別の番号。
#   - 守るものは 検査・まだ無い・文・記録・— のどれか。「今」が 生きている か まだ実装していない の行は — でない。
#     記録の行の「今の正」は「この ADR」。
#   - 検査が指す決定（ADR-0077 決めたこと 4・5）: 検査の置き場（internal/gate/gate.go の CheckPlaces に model/ を足したもののうち、
#     Markdown でないファイル）が「ADR-NNNN 決めたこと N」「ADR-NNNN の決めたこと N」と書いた所を、決定を指す所と読む。番号は「・」
#     「、」で並べてよく、「N〜M」は範囲。全角の数字と、ASCII の「,」（並び）と「-」（範囲）も同じに読む。番号のすぐ後に「（言及）」と
#     書いた所は数えない。印が外すのは、すぐ前の 1 つ（並びの最後の番号か範囲）だけ。読めないファイルとフォルダがあれば落ちる。
#     symlink は辿るが、辿ってきた道の実体かその上を指すものは辿らない。指す決定は索引に在り、その行の「今」は
#     「まだ実装していない」でない（「まだ実装していない（一部」で始まる行はよい）。
#     指す行の守るものが 検査 か — で、守るものが 検査 の行はどこかが指す。
#   - 覆す行（ADR-0077 決めたこと 7）: 「決めたこと」の項の下の「覆す: ADR-NNNN 決めたこと N」は相手の行の「今」に「覆された → ADR-<自分>」を、
#     「（一部）」を付けた行は相手の「今」のどこかに「ADR-<自分>」を求める。同じ ADR の中は「覆す: この ADR の N」で、「ADR-<自分>」の
#     代わりに「この ADR の <項>」を求める。相手は「・」で並べてよい。逆に、ADR-0077 から後の ADR に覆された行は、その ADR の
#     「決めたこと」に相手を名指す「覆す:」の行を求める。行の頭か項の番号の直後に「覆す」と「:」「：」を置いた行で、この形でない
#     もの（全角のコロン・太字・項の 1 行目）は落ちる。
#   読むだけの口は、索引か検査の置き場を読み切れないと、落ちた文を出して終了コード 2 で答えない。
#   索引は ADR の中の表のまま読み、YAML の正本や作った表を持たない（ADR-0077 決めたこと 9（言及）。守る検査は無い）。
#   - 全部の ADR: 状態行（「- 状態: **決定…**」。語は 決定・提案・覆された）がある。
#   - 同じ 4 桁で始まる ADR のファイルが 2 つ以上無い（ADR-0055 決めたこと 7）。あれば番号と名前を出す。番号の連なり（詰めること）は見ない。
#   - docs/adr/README.md に見出し「## 一覧」があり、その下の 1 行のバージョンが CHANGELOG.md の一番上のバージョンと同じで、
#     続く行はどれも一覧の行の形で、在る ADR を同じ番号で指す（ADR-0055 決めたこと 5）。一覧は前のバージョンまでの写しなので、
#     ADR ごとの行があることと、行のタイトル・状態が今の ADR と同じことは見ない。
#   - 全部の ADR に決定の記録が要る（AGENTS.md の表の決まり）。docs/decisions/ の「YYYY-MM-DD-adr-NNNN-<タイトル>.md」か、
#     docs/decisions.md の凍結した表（§14）の行で、出典の欄が在る ADR のファイル（docs/adr/NNNN-….md）を同じ名前で指すもの。
#     §14 の外の行と、番号だけ合って在りえない名前を指すリンクは数えない。
#   - 2026-11-30 から日付つきで足した決定にも、その日付の決定の記録が要る。ADR の「決めたこと」の項と見出しのうち、ADR の最初の
#     記録より後の日付のもの（改め）は、その日付の docs/decisions/ の記録が名前か本文で ADR-NNNN を名指す。docs/design.md の行に
#     書いたオーナーの決定（「D のオーナーの決定」「オーナーの決定 D」など）は、その日付の記録が design.md か行の ADR を名指す。
# 引数なしは repo を見たあと、壊した写し（索引・守るもの・検査が指す決定・覆す行・状態行・決定の記録・日付つきで足した決定の記録・一覧）で
# それぞれ落ちることと、ADR を足しただけ・状態を変えただけの写しで落ちないこと、--list・--write-list・読むだけの口が出すものを確かめる。
set -euo pipefail
caller=$PWD # 相対の --root は打った所から読む
cd "$(dirname "$0")/.."

adr() { # adr check|list|write|pending|find|guards <root> [<引数>…]
  python3 - "$@" <<'PY'
import os, re, sys

mode, root, args = sys.argv[1], sys.argv[2], sys.argv[3:]
adr_dir = os.path.join(root, "docs", "adr")
LIST = "docs/adr/README.md"
LIST_HEADING = "## 一覧"
LIST_ROW = re.compile(r"- \[([0-9]{4}) .+\]\(([^()\s]+)\): (?:決定|提案|覆された)")
LIST_TOP = re.compile(r"CHANGELOG の一番上が (v[0-9]+\.[0-9]+\.[0-9]+) のときに作り直した [0-9]+ 本。.*")
VERSION = re.compile(r"##\s+(v[0-9]+\.[0-9]+\.[0-9]+)(?![0-9.])")
REWRITE = "bash tests/adr-index.sh --write-list を打つ"
# タイトルから落とす末尾の括弧（「（仕様・設計。日付…）」「（日付…）」）。ほかの括弧はタイトルのうち
TITLE_TAIL = re.compile(r"（(?:仕様・設計|[0-9]{4}-[0-9]{2}-[0-9]{2})(?:[^（）]|（[^（）]*）)*）$")
NOW = ("生きている", "覆された", "役目を終えた", "まだ実装していない")
HEADER = ["#", "何を決めたか", "今の正", "守るもの", "今"]  # 5 列目「守るもの」（ADR-0077 決めたこと 3）
HEADER4 = ["#", "何を決めたか", "今の正", "今"]  # 守るものの無い前の形。全部の ADR が 5 列になったので落とす（ADR-0077 決めたこと 11）
GUARDS = ("検査", "まだ無い", "文", "記録")
DASH = "—"
PENDING = "まだ実装していない"
PARTLY = "まだ実装していない（一部"
OVERRIDDEN = re.compile(r"覆された → (?:ADR-([0-9]{4})|この ADR の ([0-9]+))(?:（[^（）]+(?:（[^（）]*）[^（）]*)*）)?")
# 検査が決定を指す書き方（ADR-0077 決めたこと 4）: 番号は「・」「、」で並べ、「N〜M」は範囲。すぐ後の「（言及）」は守っていない言及
# 全角の数字と、ASCII の「,」「-」も同じに読む（取りこぼすより、読んで照らす側に倒す）。印は、すぐ前の 1 つ（並びの最後の番号か範囲）だけを外す
POINT = re.compile(r"ADR-([0-9]{4})\s*(?:の\s*)?決めたこと\s*([0-9０-９]+(?:\s*[・、,，〜～-]\s*[0-9０-９]+)*)(（言及）)?")
# 前の決定を覆す行（ADR-0077 決めたこと 7）。「覆す: ADR-NNNN 決めたこと N（一部）・この ADR の N」
OVERRIDE_LINE = re.compile(r"^\s*(?:[-*]\s+)?覆す:\s*(.*?)\s*$")
# 決まった形でなくても、行の頭か項の番号の直後に「覆す」と「:」「：」を置いた行（太字も）は、覆す行を書いたつもりの行と読む
OVERRIDE_LIKE = re.compile(r"^\s*(?:[-*]\s+|(?:\*\*)?[0-9]+[.)．）](?:\*\*)?\s*)?(?:\*\*)?\s*覆す\s*(?:\*\*)?\s*[:：]")
TARGET = r"(?:ADR-([0-9]{4}) 決めたこと |この ADR の )([0-9]+(?:・[0-9]+)*)(（一部）)?"
SPAN = 1000  # 「N〜M」を 1 件ずつに広げる幅の上限。決定の番号は数十までで、これより広い範囲は書き誤り
WIDE = str.maketrans("０１２３４５６７８９－／", "0123456789-/")
OVERRIDE_FROM = "0077"  # 逆向き（覆された行の相手に「覆す:」の行を求める）は、この番号から後の ADR が覆した行にだけ当てる
fails = []

def fail(msg):
    fails.append(msg)

def sections(lines):
    """「## 」の見出しごとに (見出し, 行の並び) を返す。"""
    out, cur = [], None
    for ln in lines:
        if ln.startswith("## "):
            cur = (ln[3:].strip(), [])
            out.append(cur)
        elif cur is not None:
            cur[1].append(ln)
    return out

def status_word(text):
    m = re.match(r"(決定|提案|覆された)", text.strip())
    return m.group(1) if m else None

def read(rel):
    """root からの相対パスの行の並び。読めなければ落として None。"""
    try:
        with open(os.path.join(root, rel), encoding="utf-8") as fh:
            return fh.read().split("\n")
    except OSError as e:
        fail(f"{rel} を読めない（{e.strerror}）")
        return None

def stop():
    for m in fails:
        print(f"FAIL {m}", file=sys.stderr)
    sys.exit(1)

unread = []  # 読めなかった ADR（と一覧できなかった docs/adr）の落ちた文。読むだけの口は、これがあると答えない
try:
    files = sorted(f for f in os.listdir(adr_dir) if re.match(r"^[0-9]{4}-.+\.md$", f))
except OSError as e:
    files = []
    fail(f"docs/adr を読めない（{e.strerror}）")
    unread.append(fails[-1])
nums = {f[:4] for f in files}

# 1 行目と状態行は、検査と一覧が同じ所で読む
bodies, listed = {}, []
for f in files:
    path = f"docs/adr/{f}"
    lines = read(path)
    if lines is None:
        unread.append(fails[-1])
        continue
    bodies[f] = lines
    head = f"# ADR-{f[:4]}: "
    if not lines[0].startswith(head):
        fail(f"{path}: 1 行目が「{head}」で始まらない")
    st = next((m.group(1) for ln in lines if (m := re.match(r"^- 状態: \*\*(.+?)\*\*", ln))), None)
    word = status_word(st) if st is not None else None
    if word is None:
        fail(f"{path}: 状態行（- 状態: **決定…** / **提案…** / **覆された…**）が無い")
    title = TITLE_TAIL.sub("", lines[0][len(head):].rstrip()).rstrip()
    listed.append(f"- [{f[:4]} {title}]({f}): {word}")

if mode == "list":
    if fails:
        stop()
    print("\n".join(listed))
    sys.exit()

top = None  # CHANGELOG.md の一番上のバージョン
changelog = read("CHANGELOG.md")
if changelog is not None:
    top = next((m.group(1) for ln in changelog if (m := VERSION.match(ln))), None)
    if top is None:
        fail("CHANGELOG.md にバージョンの見出し（## vX.Y.Z）が無い")

board = read(LIST)
if board is not None and LIST_HEADING not in board:
    fail(f"{LIST}: 見出し「{LIST_HEADING}」が無い")
    board = None

if mode == "write":
    if fails:
        stop()
    summary = f"CHANGELOG の一番上が {top} のときに作り直した {len(files)} 本。それより新しい ADR と変わった状態は `bash tests/adr-index.sh --list` で出せる。"
    out = board[:board.index(LIST_HEADING) + 1] + ["", summary, ""] + listed
    dst = os.path.join(root, LIST)
    part = f"{dst}.{os.getpid()}.tmp"  # 同時に打った回と一時ファイルを取り合わない
    with open(part, "w", encoding="utf-8") as fh:
        fh.write("\n".join(out) + "\n")
    os.replace(part, dst)
    sys.exit()

# 同じ番号の ADR（ADR-0055 決めたこと 7）。番号は tests/adr-new で取り、重なったらあとからマージする側が取り直す（決めたこと 8）
for n in sorted(nums):
    same = [f for f in files if f[:4] == n]
    if len(same) > 1:
        fail(f"docs/adr/: 番号 {n} の ADR が {len(same)} 本ある（{'・'.join(same)}）。あとからマージする側が tests/adr-new で番号を取り直す")

index_from = len(fails)  # ここから先の落ちた文は索引と検査の置き場のもの。読むだけの口は、これがあると答えない
table = {}  # (ADR の番号, 決定の番号) →{"what", "src", "guard", "now"}
indexed = set()  # 索引の表を読めた ADR の番号
for f, lines in bodies.items():
    path = f"docs/adr/{f}"
    num = f[:4]
    secs = sections(lines)
    idx = [s for s in secs if s[0] == "決定の索引"]
    if not idx:
        fail(f"{path}: 決定の索引（見出し「## 決定の索引」）が無い")
        continue
    dec = next((s for s in secs if s[0].startswith("決めたこと")), None)
    want = [int(m.group(1)) for ln in (dec[1] if dec else []) if (m := re.match(r"^([0-9]+)\. ", ln))]
    if secs[0][0] != "決定の索引":
        fail(f"{path}: 決定の索引が冒頭（状態行の下の最初の節）に無い（最初の節は「{secs[0][0]}」）")
    rows = [ln for ln in idx[0][1] if ln.startswith("|")]
    cells = [[c.strip() for c in r.strip().removeprefix("|").removesuffix("|").split("|")] for r in rows]  # 端の「|」は 1 つだけ落とす
    if cells and cells[0] == HEADER4:
        fail(f"{path}: 索引が 4 列で、「守るもの」の列が無い。全部の ADR の索引は「| # | 何を決めたか | 今の正 | 守るもの | 今 |」の 5 列")
        continue
    if len(cells) < 2 or cells[0] != HEADER or len(cells[1]) != len(HEADER) or not all(re.fullmatch(r":?-+:?", c) for c in cells[1]):
        fail(f"{path}: 索引の表の見出しが「| # | 何を決めたか | 今の正 | 守るもの | 今 |」と区切りの行でない")
        continue
    indexed.add(num)
    got = []
    for c in cells[2:]:
        if len(c) != 5:
            fail(f"{path}: 索引の行が 5 列でない: | {' | '.join(c)} |")
            continue
        n, what, src, guard, now = c
        if not n.isdigit():
            fail(f"{path}: 索引の # が番号でない: {n}")
            continue
        got.append(int(n))
        table[(num, int(n))] = {"what": what, "src": src, "guard": guard, "now": now}
        if not what:
            fail(f"{path}: 索引の {n} の「何を決めたか」が空")
        if guard not in GUARDS + (DASH,):
            fail(f"{path}: 索引の {n} の「守るもの」が {'・'.join(GUARDS)} のどれでも「{DASH}」でもない: {guard}")
        elif guard == DASH and now.startswith(("生きている", PENDING)):
            fail(f"{path}: 索引の {n} の「今」が {now.split('（')[0].split('。')[0]} なのに「守るもの」が「{DASH}」。{'・'.join(GUARDS)} のどれかを書く")
        elif guard == "記録" and src != "この ADR":
            fail(f"{path}: 索引の {n} の「守るもの」が記録なのに、「今の正」が「この ADR」でない: {src}")
        if src != "この ADR":
            ps = re.findall(r"`([^`]+)`", src)
            if not ps:
                fail(f"{path}: 索引の {n} の「今の正」が「この ADR」でも `パス` でもない: {src}")
            for p in ps:
                if p.startswith("/") or ".." in p.split("/") or not os.path.exists(os.path.join(root, p)):
                    fail(f"{path}: 索引の {n} の「今の正」のパスが repo に無い: {p}")
        w = next((w for w in NOW if now.startswith(w)), None)
        if w is None:
            fail(f"{path}: 索引の {n} の「今」が {'・'.join(NOW)} のどれでもない: {now}")
        elif w == "覆された":
            m = OVERRIDDEN.fullmatch(now)
            if m is None:
                fail(f"{path}: 索引の {n} の「今」が覆されたのに、どこが覆したかを「覆された → ADR-NNNN」か「覆された → この ADR の N」で書いていない: {now}")
            elif m.group(1) and (m.group(1) == num or m.group(1) not in nums):
                fail(f"{path}: 索引の {n} を覆した ADR-{m.group(1)} が、在る別の ADR でない")
            elif m.group(2) and (int(m.group(2)) == int(n) or int(m.group(2)) not in want):
                fail(f"{path}: 索引の {n} を覆した「この ADR の {m.group(2)}」が、この ADR の「決めたこと」に在る別の番号でない")
    if got != want:
        fail(f"{path}: 索引の番号 {got} が「決めたこと」の番号 {want} と違う")

def doc(num):
    """ADR の番号のファイルのパス。"""
    return next((f"docs/adr/{f}" for f in files if f[:4] == num), f"docs/adr/{num}")

def row_line(key):
    """--pending・--find が出す 1 行: ADR の番号、決定の番号、何を決めたか、今の正、守るもの、今。"""
    r = table[key]
    return " | ".join([f"ADR-{key[0]}", str(key[1]), r["what"], r["src"], r["guard"], r["now"]])

def spread(text):
    """「3・5、7〜9」を [3, 5, 7, 8, 9] に広げる（範囲は「〜」「～」「-」）。"""
    out, prev, span = [], None, False
    for t in re.findall(r"[0-9]+|[〜～-]", text):
        if t in "〜～-":
            span = True
            continue
        n = int(t)
        # 範囲は SPAN 個までだけ広げる。それより広い範囲は終わりの番号だけを読む（索引に無い番号として落ちる。巨大な範囲で止まらない）
        out += list(range(prev + 1, n + 1)) if span and prev is not None and prev < n <= prev + SPAN else [n]
        prev, span = n, False
    return out

def glob_re(g):
    """条件表の glob（** と *）を正規表現にする。"""
    out, i = "", 0
    while i < len(g):
        if g.startswith("**/", i):
            out, i = out + "(?:.*/)?", i + 3
        elif g.startswith("**", i):
            out, i = out + ".*", i + 2
        elif g[i] == "*":
            out, i = out + "[^/]*", i + 1
        else:
            out, i = out + re.escape(g[i]), i + 1
    return re.compile(out + r"\Z")

def points():
    """検査の置き場（gate の CheckPlaces に model/ を足したもののうち、Markdown でないファイル）が決定を指す所
    （ADR-0077 決めたこと 4）。[(ファイル:行, ADR の番号, 決定の番号, 言及か)]。定義は検査を置いた repo の
    internal/gate/gate.go から読む（写しを持たない）。ファイルは root の木を辿って集める。"""
    gate = "internal/gate/gate.go"
    # root の木に在ればそれを、無ければ（作り物の小さな木）検査を置いた repo のものを読む
    gate = os.path.join(root, gate) if os.path.lexists(os.path.join(root, gate)) else gate
    try:
        with open(gate, encoding="utf-8") as fh:
            m = re.search(r"var CheckPlaces = \[\]string\{(.*?)\}", fh.read(), re.S)
    except OSError as e:
        fail(f"{gate} を読めない（{e.strerror}）。検査が決定を指す所を数えられない")
        return []
    globs = re.findall(r'"([^"]+)"', m.group(1)) if m else []
    if not globs:
        fail(f"{gate} の CheckPlaces（var CheckPlaces = []string{{…}}）から glob を読めない。検査が決定を指す所を数えられない")
        return []
    odd = [g for g in globs if not re.fullmatch(r"[A-Za-z0-9_./*-]+", g)]
    if odd:
        fail(f"{gate} の CheckPlaces に、この検査が読めない字（? や {{}} など）を含む glob がある: {'・'.join(odd)}")
        return []
    pats = [glob_re(g) for g in globs + ["model/**"]]
    out = []
    chain = {root: {os.path.realpath(root)}}  # フォルダ → そこまで辿ったフォルダの実体
    # 辿ってよいのは、実体が root の木か検査を置いた repo の木の中のフォルダだけ（自己確認の写しは repo へのリンクを持つ）
    homes = [os.path.realpath(root), os.path.realpath(".")]

    def inside(p, top):
        return p == top or p.startswith(top.rstrip("/") + "/")

    def unreadable(e):
        fail(f"{os.path.relpath(e.filename, root)} を読めない（{e.strerror}）。検査の置き場が決定を指す所を数えられない")
    for d, subs, names in os.walk(root, onerror=unreadable, followlinks=True):
        rel = os.path.relpath(d, root)
        keep = []
        for s in sorted(subs):
            sr = os.path.realpath(os.path.join(d, s))
            # .git・node_modules・tests/isolation の一時の置き場・入れ子の repo と worktree（.git を持つフォルダ）は別の木。
            # symlink で、2 つの木の外（/ など）か、辿ってきた道のどれかの実体かその上を指すフォルダは辿らない
            # （木の外を読まず、輪を回って同じファイルを別の名前で読まない）
            if s in (".git", "node_modules") or os.path.normpath(os.path.join(rel, s)) == "tests/.task-tmp" \
                    or os.path.lexists(os.path.join(d, s, ".git")) \
                    or not any(inside(sr, h) for h in homes) or any(inside(c, sr) for c in chain[d]):
                continue
            chain[os.path.join(d, s)] = chain[d] | {sr}
            keep.append(s)
        subs[:] = keep
        for name in sorted(names):
            r = os.path.normpath(os.path.join(rel, name))
            if r.endswith(".md") or not any(p.match(r) for p in pats):
                continue
            try:
                with open(os.path.join(d, name), "rb") as fh:
                    text = fh.read().decode("utf-8", errors="replace")  # 文字でない所があっても、読める行は読む
            except OSError as e:
                fail(f"{r} を読めない（{e.strerror}）。検査の置き場が決定を指す所を数えられない")
                continue
            for i, ln in enumerate(text.split("\n"), 1):
                for p in POINT.finditer(ln):
                    parts = re.split(r"\s*[・、,，]\s*", p.group(2).translate(WIDE))
                    for j, part in enumerate(parts):
                        mention = p.group(3) is not None and j == len(parts) - 1
                        out += [(f"{r}:{i}", p.group(1), n, mention) for n in spread(part)]
    return out

def overrides():
    """「決めたこと」の項の下の「覆す:」の行（ADR-0077 決めたこと 7）。[(ADR の番号, 項の番号, 相手の ADR, 相手の決定, 一部か, 場所)]。"""
    out = []
    for f, lines in bodies.items():
        num, sec, fence, item = f[:4], None, False, None
        for i, ln in enumerate(lines, 1):
            if FENCE.match(ln):
                fence = not fence
                continue
            if fence:
                continue
            if ln.startswith("## "):
                sec, item = ln[3:], None
                continue
            if sec is None or not sec.startswith("決めたこと"):
                continue
            where = f"docs/adr/{f}:{i}"
            m = re.match(r"^(?:\*\*)?([0-9]+)[.)．）]", ln)
            if m:
                item = int(m.group(1))
                if OVERRIDE_LIKE.match(ln):
                    fail(f"{where}: 「覆す:」を項の 1 行目に書いている。項の下の行に「覆す: ADR-NNNN 決めたこと N」の形で書く: {ln.strip()[:60]}")
                continue
            m = OVERRIDE_LINE.match(ln)
            if m is None:
                if OVERRIDE_LIKE.match(ln):
                    fail(f"{where}: 「覆す:」の行が決まった形でない（コロンは半角の「:」、太字にしない）: {ln.strip()}")
                continue
            if item is None or not re.fullmatch(f"{TARGET}(?:・{TARGET})*", m.group(1)):
                fail(f"{where}: 「覆す:」の行が「決めたこと」の項の下で「覆す: ADR-NNNN 決めたこと N（一部）」か「覆す: この ADR の N」を「・」で並べた形でない: {ln.strip()}")
                continue
            for t in re.finditer(TARGET, m.group(1)):
                for n in spread(t.group(2)):
                    out.append((num, item, t.group(1) or num, n, t.group(3) is not None, where))
    return out

FENCE = re.compile(r"^\s*(?:```|~~~)")

def unsure():
    """索引か検査の置き場を読み切れていなければ、落ちた文を出して終了コード 2（読めた分だけで答えない）。"""
    if unread or fails[index_from:]:
        for m in unread + fails[index_from:]:
            print(f"FAIL {m}", file=sys.stderr)
        print("索引を読み切れないので答えない。bash tests/adr-index.sh で直す所を見る", file=sys.stderr)
        sys.exit(2)

if mode in ("find", "pending"):
    unsure()

if mode == "find":
    word = args[0]
    hits = [k for k in sorted(table) if word in table[k]["what"] or word in table[k]["src"]]
    for k in hits:
        print(row_line(k))
    sys.exit(0 if hits else 1)

if mode == "pending":
    keys = sorted(k for k in table if table[k]["now"].startswith(PENDING))
    if args:
        a = args[0].removeprefix("ADR-").zfill(4)
        if a not in indexed:
            print(f"ADR-{a} の索引が無い", file=sys.stderr)
            sys.exit(2)
        named = [(a, int(n)) for n in args[1:]] or [k for k in table if k[0] == a]
        missing = [k for k in named if k not in table]
        if missing:
            print(f"ADR-{a} の索引に {'・'.join(str(k[1]) for k in missing)} の行が無い", file=sys.stderr)
            sys.exit(2)
        keys = [k for k in keys if k in named]
        print("\n".join(row_line(k) for k in keys) if keys else f"ADR-{a} の名指した行に「{PENDING}」は残っていない")
        sys.exit(1 if keys else 0)
    if keys:
        print("\n".join(row_line(k) for k in keys))
    sys.exit()

ptrs = points()

if mode == "guards":
    unsure()
    print(f"守るもの（ADR {len(indexed)} 本・{len(table)} 行）:")
    for g in GUARDS + (DASH,):
        print(f"  {g}: {sum(1 for k in table if table[k]['guard'] == g)}")
    weak = [k for k in sorted(table) if table[k]["guard"] == "まだ無い" and table[k]["now"].startswith("生きている")]
    print(f"「生きている」で「まだ無い」の行: {len(weak)}")
    for k in weak:
        print(f"  {row_line(k)}")
    part = sorted(k for k in table if table[k]["now"].startswith(PARTLY))
    print(f"一部だけ実装した行: {len(part)}")
    for k in part:
        print(f"  {row_line(k)}")
    print(f"「（言及）」の印: {len({(w, a) for w, a, n, mention in ptrs if mention})} か所")
    sys.exit()

# 検査が指す決定と索引を照らす（ADR-0077 決めたこと 5）。印の付いた所は数えない
pointed = {}
for where, a, n, mention in ptrs:
    if not mention:
        pointed.setdefault((a, n), []).append(where)
for (a, n), wheres in sorted(pointed.items()):
    at = f"{wheres[0]}{f' ほか {len(wheres) - 1} か所' if len(wheres) > 1 else ''}"
    r = table.get((a, n))
    if r is None:
        fail(f"{at}: ADR-{a} の決めたこと {n} を指すが、その決定は索引に無い")
        continue
    if r["now"].startswith(PENDING) and not r["now"].startswith(PARTLY):
        fail(f"{doc(a)}: 索引の {n} の「今」が「{PENDING}」なのに、{at} が指している。実装が済んだなら直し、一部なら「{PARTLY}。残りは…）」と残りを書く")
    if r["guard"] not in ("検査", DASH):
        fail(f"{doc(a)}: 索引の {n} の「守るもの」が{r['guard']}なのに、{at} が指している。守っているなら「検査」と書き、守っていない言及なら番号のすぐ後に「（言及）」を書く")
for k in sorted(table):
    if table[k]["guard"] == "検査" and k not in pointed:
        fail(f"{doc(k[0])}: 索引の {k[1]} の「守るもの」が検査なのに、検査の置き場のどのファイルも「ADR-{k[0]} 決めたこと {k[1]}」と指していない")

# 覆す行と相手の索引の行（ADR-0077 決めたこと 7）
said = set()
for num, item, a, n, part, where in overrides():
    said.add((num, item, a, n))
    r = table.get((a, n))
    if r is None:
        fail(f"{where}: 覆す相手の ADR-{a} の決めたこと {n} が索引に無い")
        continue
    mark = f"この ADR の {item}" if a == num else f"ADR-{num}"
    m = OVERRIDDEN.fullmatch(r["now"])
    if part:
        if not re.search(re.escape(mark) + r"(?![0-9])", r["now"]):
            fail(f"{where}: ADR-{a} の決めたこと {n} を一部覆すのに、相手の索引の行の「今」に「{mark}」が無い: {r['now']}")
    elif m is None or (m.group(1) or "") != ("" if a == num else num) or (a == num and int(m.group(2)) != item):
        fail(f"{where}: ADR-{a} の決めたこと {n} を覆すのに、相手の索引の行の「今」が「覆された → {mark}」でない: {r['now']}")
for (a, n), r in sorted(table.items()):
    m = OVERRIDDEN.fullmatch(r["now"])
    if m is None:
        continue
    by, item = (m.group(1), None) if m.group(1) else (a, int(m.group(2)))
    if by < OVERRIDE_FROM:
        continue
    if not any(s[0] == by and (item is None or s[1] == item) and s[2:] == (a, n) for s in said):
        which = f"ADR-{by}" if item is None else f"この ADR の {item}"
        fail(f"{doc(a)}: 索引の {n} は {which} に覆されたのに、{which} の「決めたこと」に「覆す: {'この ADR の ' + str(n) if item is not None else f'ADR-{a} 決めたこと {n}'}」の行が無い")

# 一覧は前のバージョンまでの写し。見出しの下の 1 行のバージョンと、行が指す先だけを見る
if board is not None:
    below = [ln for ln in board[board.index(LIST_HEADING) + 1:] if ln.strip()]
    m = LIST_TOP.fullmatch(below[0]) if below else None
    if m is None:
        fail(f"{LIST}: 見出し「{LIST_HEADING}」の下の 1 行（どのバージョンで作り直した何本か）が読めない。{REWRITE}")
    elif top is not None and m.group(1) != top:
        fail(f"{LIST}: 一覧を作り直したバージョン {m.group(1)} が CHANGELOG.md の一番上の {top} と違う。{REWRITE}")
    for ln in below[1:]:
        row = LIST_ROW.fullmatch(ln)
        if row is None:
            fail(f"{LIST}: 一覧の行の形（- [NNNN タイトル](NNNN-<名前>.md): 状態の語）でない: {ln}")
            continue
        num, name = row.groups()
        if not name.startswith(num + "-"):
            fail(f"{LIST}: 一覧の番号 {num} とファイル {name} が違う")
        if name not in files:
            fail(f"{LIST}: 一覧の docs/adr/{name} が無い")

# 決定の記録: ADR 1 本につき docs/decisions/ の YYYY-MM-DD-adr-NNNN-<タイトル>.md か、docs/decisions.md の凍結した表（§14）の行
recorded = {}
dec_dir = os.path.join(root, "docs", "decisions")
for d in sorted(os.listdir(dec_dir)) if os.path.isdir(dec_dir) else []:
    m = re.match(r"^[0-9]{4}-[0-9]{2}-[0-9]{2}-adr-([0-9]{4})-.+\.md$", d)
    if m:
        recorded.setdefault(m.group(1), f"docs/decisions/{d}")
dlog = os.path.join(root, "docs", "decisions.md")
if os.path.exists(dlog):
    with open(dlog, encoding="utf-8") as fh:
        frozen = next((s for s in sections(fh.read().split("\n")) if s[0].startswith("14. ")), None)
    if frozen is None:
        fail("docs/decisions.md: 凍結した ADR の表（見出し「## 14. 」）が無い")
    else:
        for ln in frozen[1]:
            if not ln.startswith("| 20"):
                continue
            # リンク先が在る ADR のファイルと同じ名前のときだけ数える（番号だけ合う在りえない名前は数えない）
            for name in re.findall(r"\]\(adr/([0-9]{4}-[^)]*\.md)\)", ln.rstrip().rstrip("|").rsplit("|", 1)[-1]):
                if name in files:
                    recorded.setdefault(name[:4], "docs/decisions.md §14")
else:
    fail("docs/decisions.md が無い")
for f in files:
    if f[:4] not in recorded:
        fail(f"docs/adr/{f}: 決定の記録（docs/decisions/YYYY-MM-DD-adr-{f[:4]}-<タイトル>.md か docs/decisions.md §14 の行）が無い")

# 日付つきで足した決定の記録（SINCE の日から）: ADR に後の日付で足した決定と、docs/design.md に日付つきで書いたオーナーの
# 決定は、その日付の docs/decisions/ の記録が、名前か出典の行で同じ ADR か design.md を名指す（本文の通りがかりは数えない）。
# ADR の決定の日付は、「決めたこと」の節の項・見出し・太字の中の日付と、どの節でもオーナーと並べて書いた日付。項の日付は
# 1 行目の決めた日付（頭の太字・オーナーと並べた日付・「決めた。D」のうち一番新しいもの。無ければ先の予定でない最初の日付）で、
# 1 行目に日付が無ければ続きの行の、先の予定でない最初の日付。ADR の最初の記録（docs/decisions/ の adr-NNNN の名前か §14 の
# 行）の日付と、状態行の決定の日付の遅い方より後のものだけを改めと読む。コードフェンスの中は読まない。
# 日付は 2026-11-30・2026/11/30・2026年11月30日 と全角の数字を読む。先の予定は、日付のすぐ後が「に・まで・から」などのもの
SINCE = "2026-11-30"
DATE = re.compile(r"([0-9]{4})(?:-|/|年)([0-9]{1,2})(?:-|/|月)([0-9]{1,2})日?")
LATER = re.compile(r"\s*(?:(?:に|まで|から|以降|の週)(?!決め|改め|、?オーナー)|を)")  # 先の予定と目的語の日付
LEAD = re.compile(r"^\s*(?:(?:\*\*)?[0-9]+[.)．）](?:\*\*)?\s*|[-*]\s+)?\*\*\s*$")  # 頭の太字の中の日付の前
DONE = re.compile(r"(?:決めた|選んだ)。$")
by_date = {}  # 日付 → [(記録のパス, 名前と出典の行)]
for d in sorted(os.listdir(dec_dir)) if os.path.isdir(dec_dir) else []:
    m = re.match(r"^([0-9]{4}-[0-9]{2}-[0-9]{2})-.+\.md$", d)
    if m:
        body = read(f"docs/decisions/{d}")
        if body is not None:
            cite = [ln for ln in body if ln.startswith("- 出典:")]
            by_date.setdefault(m.group(1), []).append((f"docs/decisions/{d}", "\n".join([d] + cite)))
first = {}  # ADR の番号 → 最初の記録の日付
for d in by_date:
    for path, text in by_date[d]:
        m = re.match(r"^docs/decisions/[0-9-]{10}-adr-([0-9]{4})-", path)
        if m and (m.group(1) not in first or d < first[m.group(1)]):
            first[m.group(1)] = d
if os.path.exists(dlog) and frozen is not None:
    for ln in frozen[1]:
        m = re.match(r"^\| ([0-9]{4}-[0-9]{2}-[0-9]{2})", ln)
        if not m:
            continue
        for name in re.findall(r"\]\(adr/([0-9]{4}-[^)]*\.md)\)", ln.rstrip().rstrip("|").rsplit("|", 1)[-1]):
            if name in files and (name[:4] not in first or m.group(1) < first[name[:4]]):
                first[name[:4]] = m.group(1)

def names(text, nums):
    """記録の名前と出典の行が、番号のどれかの ADR を名指すか。"""
    return any(f"ADR-{n}" in text or f"adr/{n}-" in text or f"-adr-{n}-" in text for n in nums)

def found(ln):
    """行（WIDE で直したもの）の日付の並び（YYYY-MM-DD、始まり、終わり）。"""
    return [(f"{m.group(1)}-{int(m.group(2)):02d}-{int(m.group(3)):02d}", m.start(), m.end()) for m in DATE.finditer(ln)]

def first_plain(ln):
    """先の予定でない最初の日付。"""
    ln = ln.translate(WIDE)
    return next((d for d, a, b in found(ln) if not LATER.match(ln, b)), None)

def owner_dates(ln):
    """オーナーと並べて書いた日付（前後 12 字にオーナーがあり、先の予定でないもの）。"""
    ln = ln.translate(WIDE)
    return [d for d, a, b in found(ln) if "オーナー" in ln[max(0, a - 12):b + 12] and not LATER.match(ln, b)]

def marked_dates(ln):
    """頭の太字の中・太字の中・「決めた。」の直後の日付。"""
    ln = ln.translate(WIDE)
    return [d for d, a, b in found(ln) if LEAD.match(ln[:a]) or DONE.search(ln[:a]) or ln[:a].count("**") % 2 == 1]

def decided(ln):
    """項の 1 行目の決めた日付。決めた印のある日付の一番新しいもの、無ければ先の予定でない最初の日付。
    本文が書く先の日付（観察の日・見る日）や前の決定の日付より、決めた日付を先に読む。"""
    marked = marked_dates(ln) + owner_dates(ln)
    return max(marked) if marked else first_plain(ln)

def numbered(text):
    """出典の行が名指す「決めたこと」の番号の集まり（「決めたこと 24」「25・26」「9〜14」「25 と 26」）。"""
    out = set()
    for m in re.finditer(r"決めたこと\s*([0-9]+(?:\s*(?:・|、|〜|～|-|と|,)\s*[0-9]+)*)", text.translate(WIDE)):
        prev, span = None, False
        for t in re.findall(r"[0-9]+|[〜～-]", m.group(1)):
            if t in "〜～-":
                span = True
                continue
            n = int(t)
            out.update(range(prev + 1, n + 1) if span and prev is not None and prev < n <= prev + SPAN else [n])
            prev, span = n, False
    return out

def recorded_on(day, nums, design=False, item=None):
    """その日付の記録のどれかが、名前か出典の行で ADR（item があれば出典で、その「決めたこと」の番号も）か design.md を名指すか。"""
    # design.md は名前の頭で見る（ADR のファイルの名前 NNNN-…-design.md は数えない）
    return any((names(text, nums) and (item is None or item in numbered(text)))
               or (design and re.search(r"(?:^|[^A-Za-z0-9_-])design\.md", text)) for _, text in by_date.get(day, []))

for f, lines in bodies.items():
    path, num = f"docs/adr/{f}", f[:4]
    base = first.get(num)
    if base is None:
        continue  # 記録の無い ADR は上で落ちる
    st = next((m.group(1) for ln in lines if (m := re.match(r"^- 状態: \*\*決定（([0-9]{4}-[0-9]{2}-[0-9]{2})", ln))), None)
    base = max(base, st) if st else base  # 2 日にまたがって書いた新しい ADR は、状態行の決定の日までを元の決定と読む
    sec, fence, item = None, False, None
    items = []  # [呼び名, 決めた日付か None, 「決めたこと」の番号か None]。項の続きの行の日付は、1 行目に日付が無いときだけ使う
    for i, ln in enumerate(lines, 1):
        if FENCE.match(ln):
            fence = not fence
            continue
        if fence:
            continue
        if ln.startswith("## "):
            sec, item = ln[3:], None
            continue
        dec = sec is not None and sec.startswith("決めたこと")
        m = re.match(r"^(?:\*\*)?([0-9]+)[.)．）]", ln)
        if dec and m:
            item = [f"決めたこと {m.group(1)}", decided(ln), int(m.group(1))]
            items.append(item)
            continue
        if dec and ln.startswith("#"):
            items.append([f"見出し「{ln.lstrip('#').strip()}」の改め", decided(ln), None])
            item = None
            continue
        if ln.strip() and not ln[0].isspace():
            item = None
        elif item is not None and item[1] is None and ln.strip():
            item[1] = first_plain(ln)
        n = item[2] if item is not None else None  # 項の続きの行の決定は、その項の番号で名指す
        for d in owner_dates(ln):
            items.append([f"{i} 行目のオーナーの決定", d, n])
        for d in marked_dates(ln) if dec else []:
            items.append([f"「決めたこと」の {i} 行目の太字の決定", d, n])
    for what, day, n in items:
        if day is None:
            continue
        if day >= SINCE and day > base and not recorded_on(day, [num], item=n):
            which = f"ADR-{num} の決めたこと {n}" if n is not None else f"ADR-{num}"
            fail(f"{path}: {what} は {day} に足した決定なのに、その日付で {which} を名指す決定の記録が docs/decisions/ に無い。"
                 f"docs/decisions/{day}-adr-{num}-<タイトル>.md を足し、出典に {which} を書く（書き方は docs/decisions.md の冒頭）")

design, fence = read("docs/design.md"), False
for i, ln in enumerate(design or [], 1):
    if FENCE.match(ln):
        fence = not fence
    if fence or FENCE.match(ln):
        continue
    for day in owner_dates(ln):
        if day >= SINCE and not recorded_on(day, re.findall(r"(?:ADR-|adr/)([0-9]{4})", ln), design=True):
            fail(f"docs/design.md:{i}: {day} のオーナーの決定を書いたのに、その日付で design.md を名指す決定の記録が docs/decisions/ に無い。"
                 f"docs/decisions/{day}-<タイトル>.md を足し、出典に design.md の節を書く（書き方は docs/decisions.md の冒頭）")

for m in fails:
    print(f"FAIL {m}")
if not fails:
    print(f"ok   ADR {len(files)} 本の番号が重ならず、すべての状態行があり、索引が本文と repo に合い、決定の記録がある。{SINCE} から日付つきで足した決定にも、その日付の記録がある。一覧の見出しは CHANGELOG の {top} に合い、行の指す先が在る")
sys.exit(1 if fails else 0)
PY
}
check() { adr check "$1"; }
usage() { sed -n '2,/^set /{/^set /d;s/^# \{0,1\}//;p;}' "$0" >&2; exit 2; }

root=
if [ "${1:-}" = --root ]; then
  [ -n "${2:-}" ] || usage
  case "$2" in /*) root=$2 ;; *) root=$caller/$2 ;; esac
  shift 2
fi
case "${1:-}" in
  --pending)
    shift
    # ADR の番号だけ「ADR-」を付けてよい。決定の番号は数字だけ（字を並べるのは、locale で全角の数字に当たらないため）
    if [ "$#" -ge 1 ]; then [[ "$1" =~ ^(ADR-)?[0123456789]+$ ]] || usage; fi
    for a in "${@:2}"; do [[ "$a" =~ ^[0123456789]+$ ]] || usage; done
    adr pending "${root:-.}" "$@"; exit ;;
  --find) [ "$#" -eq 2 ] && [ -n "$2" ] || usage; adr find "${root:-.}" "$2"; exit ;;
esac
[ "$#" -le 1 ] || usage
case "${1:-}" in
  --list) adr list "${root:-.}"; exit ;;
  --write-list) adr write "${root:-.}"; exit ;;
  --guards) adr guards "${root:-.}"; exit ;;
  '') if [ -n "$root" ]; then check "$root"; exit; fi ;;
  *) usage ;;
esac

fail=0
check . || fail=1

# 自己確認（ADR-0033 受け入れ条件 4、ADR-0055 受け入れ条件 2・3）: 写しの根は docs/adr・docs/decisions・docs/decisions.md・docs/design.md と CHANGELOG.md だけを
# 写し、ほかは repo へのリンクにする（「今の正」のパスを本物で見る。--write-list は写しの docs/adr/README.md だけに書く）
tmp=$(mktemp -d)
trap 'rm -rf "$tmp"' EXIT
# tests/ は中身ごとのリンクにし、検査の置き場に見本のファイルを足せるようにする
setup() {
  rm -rf "$tmp/r"; mkdir -p "$tmp/r/docs" "$tmp/r/tests"
  for p in * .[!.]*; do [ -e "$p" ] && [ "$p" != docs ] && [ "$p" != tests ] && [ "$p" != CHANGELOG.md ] && [ "$p" != .git ] && ln -s "$PWD/$p" "$tmp/r/$p"; done
  for p in tests/* tests/.[!.]*; do [ -e "$p" ] && ln -s "$PWD/$p" "$tmp/r/$p"; done
  for p in docs/*; do case "$p" in docs/adr | docs/decisions | docs/decisions.md | docs/design.md) ;; *) ln -s "$PWD/$p" "$tmp/r/$p" ;; esac; done
  cp -r docs/adr docs/decisions docs/decisions.md docs/design.md "$tmp/r/docs/"; cp CHANGELOG.md "$tmp/r/CHANGELOG.md"
}
verify() { # verify <説明> <command>…
  local what=$1; shift
  if "$@"; then echo "ok   自己確認: $what"; else echo "FAIL 自己確認: $what"; fail=1; fi
}
copy() { bash tests/adr-index.sh --root "$tmp/r" "$@"; } # 写しに command を打つ
rejects() { ! "$@" >/dev/null 2>&1; }
expect() { # expect ok|fail <説明> [<落ちた文に要る語>]
  local out got
  if out=$(check "$tmp/r" 2>&1); then got=ok; else got=fail; fi
  if [ "$got" = "$1" ] && { [ -z "${3:-}" ] || grep -qF -- "$3" <<<"$out"; }; then
    echo "ok   自己確認: $2"
    if [ "$got" = fail ]; then sed -n 's/^FAIL /       落ちた文: /p' <<<"$out"; fi
  else
    echo "FAIL 自己確認: $2（$got）"; sed 's/^/       /' <<<"$out"; fail=1
  fi
}
a33=docs/adr/0033-adr-inventory-and-slimming.md
a15=docs/adr/0015-inbox-needs-you.md
a02=docs/adr/0002-herdr-spaces.md
grep -q '^| 3 | ' "$a33" || { echo "FAIL 自己確認の前提: $a33 の索引に 3 の行が無い"; exit 1; }
grep -q '`package/host/inbox/main.js`' "$a15" || { echo "FAIL 自己確認の前提: $a15 の索引に main.js のパスが無い"; exit 1; }
grep -q '^| 21 | .* | 覆された → この ADR の 22 |$' "$a02" || { echo "FAIL 自己確認の前提: $a02 の索引の 21 が「覆された → この ADR の 22」でない"; exit 1; }
grep -q '^| 1 | .* | 覆された → ADR-0003（' "$a02" || { echo "FAIL 自己確認の前提: $a02 の索引の 1 が「覆された → ADR-0003」でない"; exit 1; }
a03=docs/adr/0003-task-spaces.md
board=docs/adr/README.md
grep -q '^- 状態: \*\*決定' "$a03" || { echo "FAIL 自己確認の前提: $a03 の状態行が「決定」でない"; exit 1; }
grep -qF '](0002-herdr-spaces.md): ' "$board" || { echo "FAIL 自己確認の前提: $board の一覧に 0002 の行が無い"; exit 1; }
grep -qx '## 一覧' "$board" || { echo "FAIL 自己確認の前提: $board に見出し「## 一覧」が無い"; exit 1; }
cur=$(sed -n 's/^## \(v[0-9.]*\).*/\1/p' CHANGELOG.md | sed -n 1p)
[ -n "$cur" ] || { echo "FAIL 自己確認の前提: CHANGELOG.md にバージョンの見出しが無い"; exit 1; }
a41=docs/adr/0041-delegation-cap-out-of-command.md
d41=$(ls docs/decisions/*-adr-0041-*.md 2>/dev/null | sed -n 1p)
[ -n "$d41" ] || { echo "FAIL 自己確認の前提: docs/decisions/ に ADR-0041 の記録が無い"; exit 1; }
ls docs/decisions/*-adr-0002-*.md >/dev/null 2>&1 && { echo "FAIL 自己確認の前提: ADR-0002 の記録が docs/decisions/ にもある（§14 の行だけのはず）"; exit 1; }
[ "$(sed -n '/^## 14\. /,/^## 15\. /p' docs/decisions.md | grep -cF '](adr/0002-herdr-spaces.md)')" -eq 1 ] || { echo "FAIL 自己確認の前提: decisions.md §14 に ADR-0002 の行が 1 つでない"; exit 1; }
[ "$(grep -c '](adr/0002-' docs/decisions.md)" -gt 1 ] || { echo "FAIL 自己確認の前提: decisions.md の §14 の外に ADR-0002 を指す行が無い"; exit 1; }
[ ! -e docs/adr/9998-no-record.md ] || { echo "FAIL 自己確認の前提: docs/adr/9998-no-record.md が在る"; exit 1; }
for f in 0002-same-number.md 0002-a-first.md; do [ ! -e "docs/adr/$f" ] || { echo "FAIL 自己確認の前提: docs/adr/$f が在る"; exit 1; }; done

setup; expect ok '壊していない写しは通る'
setup; sed -i '/^| 3 | /d' "$tmp/r/$a33"; expect fail '索引から 1 行を抜いた写しで落ちる' '索引の番号 [1, 2, 4, 5, 6, 7] が「決めたこと」の番号 [1, 2, 3, 4, 5, 6, 7] と違う'
setup; sed -i '0,/`package\/host\/inbox\/main.js`/s//`package\/host\/inbox\/no-such-file.js`/' "$tmp/r/$a15"; expect fail '在りえないパスを書いた写しで落ちる' '「今の正」のパスが repo に無い: package/host/inbox/no-such-file.js'
setup; sed -i '/^- 状態: /d' "$tmp/r/$a03"; expect fail '状態行を消した写しで落ちる' "$a03: 状態行"

setup; sed -i '/^## 決定の索引$/,/^## /{/^## 決定の索引$/d;/^## /!d}' "$tmp/r/$a33"; expect fail '索引の節を消した写しで落ちる' "$a33: 決定の索引（見出し「## 決定の索引」）が無い"
setup; sed -i 's/| 覆された → この ADR の 22 |$/| 覆された。 |/' "$tmp/r/$a02"; expect fail '覆したところを消した写しで落ちる' '索引の 21 の「今」が覆されたのに、どこが覆したかを'
setup; sed -i '0,/| 覆された → ADR-0003（/s//| 覆された → ADR-9999（/' "$tmp/r/$a02"; expect fail '在りえない ADR を覆した先に書いた写しで落ちる' '索引の 1 を覆した ADR-9999 が、在る別の ADR でない'

# 守るもの・検査が指す決定・覆す行（ADR-0077 受け入れ条件 1〜8）。写しに作り物の ADR（9990・9991 は ADR-0077 より後、0000 は前）を置き、
# 検査の置き場の見本のファイル（tests/guard-sample.sh）に決定を指す行を書く。見本の文の「ADR-NNNN 決めたこと N」は語を変数 k で入れる。
# そのまま書くと、このファイル（検査の置き場）が索引に無い決定を指す所に読まれる
k=決めたこと
for n in 9989 9990 9991 0000; do [ -z "$(ls docs/adr/$n-*.md 2>/dev/null)" ] || { echo "FAIL 自己確認の前提: docs/adr/ に $n の ADR が在る"; exit 1; }; done
# 見本のファイルの名前が repo に在ると、写しの symlink を通って本物に書いてしまう
for p in tests/guard-sample.sh tests/guard-sample.md tests/guard-sample.md.sh tests/guard-loop tests/guard-unread.sh tests/guard-unread docs/guard-sample.sh; do
  [ ! -e "$p" ] && [ ! -L "$p" ] || { echo "FAIL 自己確認の前提: $p が在る"; exit 1; }
done
fake() { # fake <番号> 4|5 <索引の行>…: 写しに作り物の ADR を置く。「決めたこと」は行の数だけ「N. **作り物 N。**」で、決定の記録も 1 件
  local num=$1 w=$2 i=0; shift 2
  {
    printf '# ADR-%s: 作り物\n\n- 状態: **決定（2026-01-01）**\n\n## 決定の索引\n\n' "$num"
    if [ "$w" = 5 ]; then printf '| # | 何を決めたか | 今の正 | 守るもの | 今 |\n|---|---|---|---|---|\n'; else printf '| # | 何を決めたか | 今の正 | 今 |\n|---|---|---|---|\n'; fi
    printf '%s\n' "$@"
    printf '\n## 決めたこと\n\n'
    for _ in "$@"; do i=$((i + 1)); printf '%s. **作り物 %s。**\n' "$i" "$i"; done
  } >"$tmp/r/docs/adr/$num-fake.md"
  printf '# 作り物\n' >"$tmp/r/docs/decisions/2026-01-01-adr-$num-fake.md"
}
under() { sed -i "/^$2\. \*\*作り物 $2。/a \\   $3" "$tmp/r/docs/adr/$1-fake.md"; } # under <番号> <項> <行>: 項の下に行を足す
row() { sed -i "s/^| $2 | .*/$3/" "$tmp/r/docs/adr/$1-fake.md"; }                     # row <番号> <決定> <行>: 索引の行を替える
point() { printf '# %s\n' "$@" >"$tmp/r/tests/guard-sample.sh"; }                          # point <行>…: 検査の置き場に決定を指す行を置く
a9990="docs/adr/9990-fake.md: 索引の"
rc() { local c=0; "$@" >"$tmp/out" 2>&1 || c=$?; echo "$c"; } # rc <command>…: 終了コードを出し、出力を $tmp/out に残す

# 1: 守るものの値と「—」
setup; fake 9990 5 '| 1 | 作り物 | この ADR | たぶん | 生きている |'
expect fail '守るものが 4 つの値でも「—」でもない写しで落ちる' "$a9990 1 の「守るもの」が 検査・まだ無い・文・記録 のどれでも「—」でもない: たぶん"
setup; fake 9990 5 '| 1 | 作り物 | この ADR | — | 生きている |'
expect fail '「生きている」で守るものが「—」の写しで落ちる' "$a9990 1 の「今」が 生きている なのに「守るもの」が「—」"
setup; fake 9990 5 '| 1 | 作り物 | この ADR | — | まだ実装していない |'
expect fail '「まだ実装していない」で守るものが「—」の写しで落ちる' "$a9990 1 の「今」が まだ実装していない なのに「守るもの」が「—」"
setup; fake 9990 5 '| 1 | 作り物 | この ADR | 文 |'
expect fail '5 列の索引に 4 列の行がある写しで落ちる' 'docs/adr/9990-fake.md: 索引の行が 5 列でない'
setup; fake 9990 5 '| 1 | 作り物 | この ADR | — | 役目を終えた |' '| 2 | 作り物 | この ADR | 文 | 生きている |' '| 3 | 作り物 | この ADR | まだ無い | まだ実装していない |' \
  '| 4 | 作り物 | この ADR | — | 覆された → この ADR の 2 |'
under 9990 2 '覆す: この ADR の 4'
expect ok '役目を終えた・覆された の行が「—」の写しは通る'
fake 0000 4 '| 1 | 作り物 | この ADR | 生きている |'
expect fail '守るものの無い 4 列の ADR が 1 本ある写しで落ちる' 'docs/adr/0000-fake.md: 索引が 4 列で、「守るもの」の列が無い'
setup; sed -i '/^## 決定の索引$/,/^## /s/^\(|[^|]*|[^|]*|[^|]*\)|[^|]*\(|[^|]*|\)$/\1\2/' "$tmp/r/$a02"
expect fail '本物の ADR の索引から守るものの列を抜いた写しで落ちる' "$a02: 索引が 4 列で、「守るもの」の列が無い"
verify '4 列の ADR があると --find は終了コード 2 で答えない' test "$(rc copy --find tests/adr-index.sh)" = 2
verify '4 列の ADR があると --pending も終了コード 2 で答えない' test "$(rc copy --pending 0077)" = 2
# 見出しは 5 列でも、区切りの行の列の数が違う表（GFM は表に描かない）と、頭か終わりの「|」を重ねた表（空の列が付く）は落ちる
for sep in '|---|---|---|---|' '|---|---|---|---|---|---|'; do
  setup; sed -i "0,/^|---|---|---|---|---|$/s//$sep/" "$tmp/r/$a02"
  expect fail "区切りの行が $sep の写しで落ちる" "$a02: 索引の表の見出しが"
done
setup; sed -i '/^## 決定の索引$/,/^## /s/^|/||/' "$tmp/r/$a02"
expect fail '索引の行の頭の「|」を重ねた写しで落ちる' "$a02: 索引の表の見出しが"
setup; sed -i '/^## 決定の索引$/,/^## /s/|$/||/' "$tmp/r/$a02"
expect fail '索引の行の終わりの「|」を重ねた写しで落ちる' "$a02: 索引の表の見出しが"
setup; sed -i 's/^| 21 | /|| 21 | /' "$tmp/r/$a02"
expect fail '索引の 1 行だけ頭の「|」を重ねた写しで落ちる' "$a02: 索引の行が 5 列でない: |  | 21 |"

# 2: 守るものが検査の行を、どこかが指す。印の付いた所・Markdown・検査の置き場の外は数えない
setup; fake 9990 5 '| 1 | 作り物 | この ADR | 検査 | 生きている |'
expect fail '守るものが検査の行をどこも指さない写しで落ちる' "$a9990 1 の「守るもの」が検査なのに、検査の置き場のどのファイルも"
point "ADR-9990 $k 1"; expect ok '検査の置き場が「ADR-NNNN 決めたこと N」で指せば通る'
point "ADR-9990 の$k 1"; expect ok '「ADR-NNNN の決めたこと N」で指しても通る'
point "ADR-9990 $k 1（言及）"; expect fail '指す所に「（言及）」の印を付けた写しで落ちる' "$a9990 1 の「守るもの」が検査なのに"
rm "$tmp/r/tests/guard-sample.sh"; printf '%s\n' "ADR-9990 $k 1" >"$tmp/r/tests/guard-sample.md"
expect fail '検査の置き場の Markdown だけが指す写しで落ちる' "$a9990 1 の「守るもの」が検査なのに"
rm "$tmp/r/tests/guard-sample.md"; printf '%s\n' "ADR-9990 $k 1" >"$tmp/r/docs/guard-sample.sh"
expect fail '検査の置き場の外のファイルだけが指す写しで落ちる' "$a9990 1 の「守るもの」が検査なのに"

# 3: 指す行の守るものは検査か「—」。並び（・、）と範囲（〜）は 1 件ずつ読む
setup; fake 9990 5 '| 1 | 作り物 | この ADR | 記録 | 生きている |' '| 2 | 作り物 | この ADR | 文 | 生きている |' '| 3 | 作り物 | この ADR | — | 役目を終えた |' \
  '| 4 | 作り物 | この ADR | 検査 | 生きている |'
point "ADR-9990 $k 4"; expect ok '検査の行だけを指す写しは通る'
point "ADR-9990 $k 4・1"; expect fail '「・」で並べた 2 つ目が記録の行の写しで落ちる' "$a9990 1 の「守るもの」が記録なのに、tests/guard-sample.sh:1 が指している"
point "ADR-9990 $k 4、2"; expect fail '「、」で並べた 2 つ目が文の行の写しで落ちる' "$a9990 2 の「守るもの」が文なのに"
point "ADR-9990 $k 1〜2" "ADR-9990 $k 4"; expect fail '「〜」の範囲の中の行が記録の写しで落ちる' "$a9990 1 の「守るもの」が記録なのに"
point "ADR-9990 $k 1〜2" "ADR-9990 $k 4"; expect fail '「〜」の範囲の中の行が文の写しで落ちる' "$a9990 2 の「守るもの」が文なのに"
point "ADR-9990 $k 3〜4"; expect ok '「〜」の範囲が「—」の行と検査の行だけの写しは通る'
point "ADR-9990 $k 4・1（言及）"; expect ok '並びの最後の番号のすぐ後の「（言及）」は、その番号を外す'
point "ADR-9990 $k 1・2（言及）" "ADR-9990 $k 4"; expect fail '並びの最後に付けた「（言及）」は、前の番号を外さない' "$a9990 1 の「守るもの」が記録なのに"
point "ADR-9990 $k 4、1〜2（言及）"; expect ok '並びの最後の範囲のすぐ後の「（言及）」は、範囲の全部を外す'
point "ADR-9990 $k 4・１"; expect fail '全角の数字の番号も読む' "$a9990 1 の「守るもの」が記録なのに"
point "ADR-9990 $k 4, 1"; expect fail 'ASCII の「,」で並べた番号も読む' "$a9990 1 の「守るもの」が記録なのに"
point "ADR-9990 $k 3-4" "ADR-9990 $k 1-2"; expect fail 'ASCII の「-」の範囲の終わりの番号も読む' "$a9990 2 の「守るもの」が文なのに"
point "ADR-9990 $k 3-4"; expect ok 'ASCII の「-」の範囲が「—」と検査の行だけなら通る'

# 読めない・文字でないファイルと、symlink の輪
setup; fake 9990 5 '| 1 | 作り物 | この ADR | 検査 | 生きている |'; point "ADR-9990 $k 1"
printf '\377\376# ADR-9990 %s 7\n' "$k" >"$tmp/r/tests/guard-sample.md.sh"
expect fail 'UTF-8 でない字の後ろの行も読む' "tests/guard-sample.md.sh:1: ADR-9990 の$k 7 を指すが"
rm "$tmp/r/tests/guard-sample.md.sh"
mkdir -p "$tmp/r/tests/guard-loop/a" "$tmp/r/tests/guard-loop/c"
ln -s ../.. "$tmp/r/tests/guard-loop/up"; ln -s ../c "$tmp/r/tests/guard-loop/a/b"; ln -s ../a "$tmp/r/tests/guard-loop/c/d"
expect ok '上を指す symlink と、互いを指す symlink の輪を辿り直さず、置き場の外のファイルを置き場の名前で読まない'
rm -r "$tmp/r/tests/guard-loop"
mkdir "$tmp/r/tests/guard-loop"; ln -s / "$tmp/r/tests/guard-loop/root"; ln -s ../../../../../../../../../../../.. "$tmp/r/tests/guard-loop/rel"
expect ok '/ を指す symlink（絶対と相対）を辿らない'
rm -r "$tmp/r/tests/guard-loop"
# 大きな範囲は広げずに、終わりの番号を読む（広げると止まらない）
point "ADR-9990 $k 1〜50000000"; expect fail '大きな「〜」の範囲は広げず、終わりの番号で落ちる' "ADR-9990 の$k 50000000 を指すが、その決定は索引に無い"
point "ADR-9990 $k 1-50000000"; expect fail '大きな「-」の範囲も広げない' "ADR-9990 の$k 50000000 を指すが"
point "ADR-9990 $k １〜５００００００００"; expect fail '全角の大きな範囲も広げない' "ADR-9990 の$k 500000000 を指すが"
point "ADR-9990 $k 1"
if [ "$(id -u)" -eq 0 ]; then
  echo "ok   自己確認: 読めないファイルとフォルダの確かめは root では作れないので飛ばす"
else
  printf '# ADR-9990 %s 7\n' "$k" >"$tmp/r/tests/guard-unread.sh"; chmod 000 "$tmp/r/tests/guard-unread.sh"
  expect fail '読めない検査の置き場のファイルがあると落ちる' 'tests/guard-unread.sh を読めない'
  rm -f "$tmp/r/tests/guard-unread.sh"; mkdir "$tmp/r/tests/guard-unread"; chmod 000 "$tmp/r/tests/guard-unread"
  expect fail '読めない検査の置き場のフォルダがあると落ちる' 'tests/guard-unread を読めない'
  chmod 700 "$tmp/r/tests/guard-unread"
  # 読めない ADR・一覧できない docs/adr があると、読むだけの口は読めた分だけで答えない
  setup; chmod 000 "$tmp/r/$a33"
  verify '読めない ADR があると --pending は終了コード 2' test "$(rc copy --pending)" = 2
  verify 'そのとき読めない ADR を名指す' grep -qF "$a33 を読めない" "$tmp/out"
  verify '読めない ADR があると --find は終了コード 2' test "$(rc copy --find tests/adr-index.sh)" = 2
  verify '読めない ADR があると --guards は終了コード 2' test "$(rc copy --guards)" = 2
  chmod 600 "$tmp/r/$a33"; chmod 000 "$tmp/r/docs/adr"
  verify 'docs/adr を一覧できないと --pending は終了コード 2' test "$(rc copy --pending)" = 2
  verify 'そのとき docs/adr を名指す' grep -qF 'docs/adr を読めない' "$tmp/out"
  chmod 700 "$tmp/r/docs/adr"
fi

# 検査の置き場の定義: 写しの木の internal/gate/gate.go を読む。読めない glob・定義の無い gate.go では落ち、読むだけの口も答えない
gatecopy() { # 写しの internal/ と internal/gate/ を中身ごとのリンクにし、gate.go だけを実体で写す
  local p
  rm "$tmp/r/internal"; mkdir -p "$tmp/r/internal/gate"
  for p in internal/*; do [ "$p" = internal/gate ] || ln -s "$PWD/$p" "$tmp/r/$p"; done
  for p in internal/gate/*; do [ "$p" = internal/gate/gate.go ] || ln -s "$PWD/$p" "$tmp/r/$p"; done
  cp internal/gate/gate.go "$tmp/r/internal/gate/gate.go"
}
setup; gatecopy; expect ok '写しの木の gate.go を読んでも、元のままなら通る'
sed -i 's|var CheckPlaces = \[\]string{|&"tests/?.sh", |' "$tmp/r/internal/gate/gate.go"
expect fail 'CheckPlaces に「?」の glob を足した写しで落ちる' 'この検査が読めない字'
setup; gatecopy; sed -i 's|var CheckPlaces = |var placesRenamed = |' "$tmp/r/internal/gate/gate.go"
expect fail 'gate.go に CheckPlaces が無い写しで落ちる' 'から glob を読めない'
verify 'そのとき --guards は終了コード 2 で答えない' test "$(rc copy --guards)" = 2

# 4: 指す行の「今」が「まだ実装していない」。「（一部」で始まる行は除く。ADR-0077 より前の ADR も同じ
setup; fake 0000 5 '| 1 | 作り物 | この ADR | 検査 | まだ実装していない |'; point "ADR-0000 $k 1"
expect fail 'ADR-0077 より前の ADR の「まだ実装していない」の行を指す写しで落ちる' 'docs/adr/0000-fake.md: 索引の 1 の「今」が「まだ実装していない」なのに、tests/guard-sample.sh:1 が指している'
row 0000 1 '| 1 | 作り物 | この ADR | 検査 | まだ実装していない（一部。残りは作り物） |'
expect ok '「まだ実装していない（一部」で始まる行は、指されても通る'
row 0000 1 '| 1 | 作り物 | この ADR | 検査 | まだ実装していない。一部 |'
expect fail '「一部」を「（一部」で始めない行は落ちる' 'docs/adr/0000-fake.md: 索引の 1 の「今」が「まだ実装していない」なのに'
setup; fake 9990 5 '| 1 | 作り物 | この ADR | 検査 | まだ実装していない |'; point "ADR-9990 $k 1"
expect fail '5 列の ADR の「まだ実装していない」の行を指す写しで落ちる' "$a9990 1 の「今」が「まだ実装していない」なのに"

# 5: 索引に無い決定を指す。記録の行の「今の正」
setup; fake 9990 5 '| 1 | 作り物 | この ADR | 記録 | 生きている |'; point "ADR-9990 $k 7"
expect fail '索引に無い決定の番号を指す写しで落ちる' "tests/guard-sample.sh:1: ADR-9990 の$k 7 を指すが、その決定は索引に無い"
point "ADR-9989 $k 1"; expect fail '無い ADR の決定を指す写しで落ちる' "tests/guard-sample.sh:1: ADR-9989 の$k 1 を指すが"
point "ADR-9989 $k 1（言及）"; expect ok '索引に無い決定でも「（言及）」の印を付ければ数えない'
setup; fake 9990 5 '| 1 | 作り物 | `tests/adr-index.sh` | 記録 | 生きている |'
expect fail '記録の行の「今の正」が「この ADR」でない写しで落ちる' "$a9990 1 の「守るもの」が記録なのに、「今の正」が「この ADR」でない"

# 6: 覆す行と相手の索引の行。9991 が 9990 を覆す
cover() { # cover: 9990 の 3 行と 9991 の 3 行を置く
  setup
  fake 9990 5 '| 1 | 作り物 | この ADR | 記録 | 生きている |' '| 2 | 作り物 | この ADR | 記録 | 生きている |' '| 3 | 作り物 | この ADR | 記録 | 生きている |'
  fake 9991 5 '| 1 | 作り物 | この ADR | 記録 | 生きている |' '| 2 | 作り物 | この ADR | 記録 | 生きている |' '| 3 | 作り物 | この ADR | 記録 | 生きている |'
}
cover; under 9991 1 "覆す: ADR-9990 $k 1"
expect fail '全部を覆す行の相手が「覆された → ADR-NNNN」でない写しで落ちる' "docs/adr/9991-fake.md:$(grep -n '^   覆す:' "$tmp/r/docs/adr/9991-fake.md" | sed -n '1s/:.*//p'): ADR-9990 の$k 1 を覆すのに、相手の索引の行の「今」が「覆された → ADR-9991」でない"
row 9990 1 '| 1 | 作り物 | この ADR | — | 覆された → ADR-9991 |'; expect ok '相手を「覆された → ADR-NNNN」にすれば通る'
row 9990 1 '| 1 | 作り物 | この ADR | — | 覆された → ADR-0077（作り物） |'; expect fail '相手が別の ADR に覆されたと書く写しで落ちる' '「今」が「覆された → ADR-9991」でない'
cover; under 9991 2 "覆す: ADR-9990 $k 2（一部）"
expect fail '一部を覆す行の相手の「今」に番号が無い写しで落ちる' "ADR-9990 の$k 2 を一部覆すのに、相手の索引の行の「今」に「ADR-9991」が無い"
row 9990 2 '| 2 | 作り物 | この ADR | 記録 | 生きている（ADR-99910 が作り物） |'; expect fail '相手の「今」が番号を頭に含む別の番号だけの写しで落ちる' '「今」に「ADR-9991」が無い'
row 9990 2 '| 2 | 作り物 | この ADR | 記録 | 生きている（ADR-9991 が一部を覆す） |'; expect ok '相手の「今」に番号を書けば通る'
cover; under 9991 3 '覆す: この ADR の 1'
expect fail '同じ ADR の中で覆す行の相手が「覆された → この ADR の N」でない写しで落ちる' "ADR-9991 の$k 1 を覆すのに、相手の索引の行の「今」が「覆された → この ADR の 3」でない"
row 9991 1 '| 1 | 作り物 | この ADR | — | 覆された → この ADR の 3 |'; expect ok '相手を「覆された → この ADR の N」にすれば通る'
cover; under 9991 1 "覆す: ADR-9990 $k 1・ADR-9990 $k 2（一部）"; row 9990 1 '| 1 | 作り物 | この ADR | — | 覆された → ADR-9991 |'
expect fail '相手を「・」で並べた行の 2 つ目の相手が合わない写しで落ちる' "ADR-9990 の$k 2 を一部覆すのに"
row 9990 2 '| 2 | 作り物 | この ADR | 記録 | 生きている（ADR-9991 が一部を覆す） |'; expect ok '並べた相手が両方合えば通る'
cover; row 9990 3 '| 3 | 作り物 | この ADR | — | 覆された → ADR-9991 |'
expect fail 'ADR-0077 より後の ADR が覆した行で、相手に「覆す:」の行が無い写しで落ちる' "docs/adr/9990-fake.md: 索引の 3 は ADR-9991 に覆されたのに、ADR-9991 の「決めたこと」に「覆す: ADR-9990 $k 3」の行が無い"
under 9991 2 "覆す: ADR-9990 $k 3"; expect ok '覆した側に「覆す:」の行を足せば通る'
cover; row 9991 1 '| 1 | 作り物 | この ADR | — | 覆された → この ADR の 2 |'
expect fail '同じ ADR の中で覆された行に、覆した項の「覆す:」の行が無い写しで落ちる' '索引の 1 は この ADR の 2 に覆されたのに'
cover; fake 0000 5 '| 1 | 作り物 | この ADR | — | 覆された → この ADR の 2 |' '| 2 | 作り物 | この ADR | 記録 | 生きている |'
expect ok 'ADR-0076 までの ADR が覆した行には「覆す:」の行を求めない'
cover; under 9991 1 '覆す: 9990 の 1'
expect fail '「覆す:」の行が決まった形でない写しで落ちる' '「覆す:」の行が「決めたこと」の項の下で'
cover; under 9991 1 "覆す：ADR-9990 $k 1"; expect fail '全角のコロンの「覆す：」の行で落ちる' '「覆す:」の行が決まった形でない'
cover; under 9991 1 "**覆す:** ADR-9990 $k 1"; expect fail '太字の「**覆す:**」の行で落ちる' '「覆す:」の行が決まった形でない'
cover; sed -i "s/^1\. \*\*作り物 1。/1. **覆す: ADR-9990 $k 1。/" "$tmp/r/docs/adr/9991-fake.md"
expect fail '項の 1 行目に「覆す:」を書いた写しで落ちる' '「覆す:」を項の 1 行目に書いている'
cover; sed -i "s/^1\. \*\*作り物 1。/1. **2 を覆す: 作り物 1。/" "$tmp/r/docs/adr/9991-fake.md"
expect ok '項の 1 行目の文の途中の「〜を覆す:」は覆す行に読まない'
cover; under 9991 1 "覆す: ADR-9990 $k 9"
expect fail '覆す相手が索引に無い写しで落ちる' "覆す相手の ADR-9990 の$k 9 が索引に無い"

# 7・8: 読むだけの口
setup; fake 9990 5 '| 1 | 索引の作り物 | この ADR | 記録 | まだ実装していない |' '| 2 | 作り物 | `tests/adr-new` | 文 | 生きている |' \
  '| 3 | 作り物 | この ADR | まだ無い | 生きている |' '| 4 | 作り物 | この ADR | 記録 | まだ実装していない（一部。残りは作り物） |'
line1='ADR-9990 | 1 | 索引の作り物 | この ADR | 記録 | まだ実装していない'
verify '--pending <番号> <決定> は残った行を終了コード 1 で出す' test "$(rc copy --pending 9990 1)" = 1
verify 'そのとき残った行を 1 行で出す' cmp -s "$tmp/out" <(printf '%s\n' "$line1")
verify '--pending <番号> <決定> は残っていなければ終了コード 0' test "$(rc copy --pending 9990 2 3)" = 0
verify '--pending は「（一部」で始まる行も残りに数える' test "$(rc copy --pending 9990 4)" = 1
verify '--pending <番号> だけは、その ADR のどれかが残れば終了コード 1' test "$(rc copy --pending 9990)" = 1
verify 'そのとき残った行を全部出す' test "$(grep -c '^ADR-9990 | ' "$tmp/out")" -eq 2
verify '--pending の決定が索引に無ければ終了コード 2' test "$(rc copy --pending 9990 9)" = 2
verify '--pending の ADR が無ければ終了コード 2' test "$(rc copy --pending 9989)" = 2
verify '--pending の番号でない引数は断る' test "$(rc copy --pending 9990 x)" = 2
verify '--pending の決定の番号に「ADR-」を付けると断る' test "$(rc copy --pending 9990 ADR-1)" = 2
verify '--pending の ADR の番号には「ADR-」を付けてよい' test "$(rc copy --pending ADR-9990 2)" = 0
verify '番号なしの --pending は終了コード 0' test "$(rc copy --pending)" = 0
verify '番号なしの --pending は全部の ADR の残った行を出す' grep -qxF "$line1" "$tmp/out"
verify '番号なしの --pending の行の数は「今」が「まだ実装していない」で始まる行の数' \
  test "$(wc -l <"$tmp/out")" -eq "$(cat "$tmp"/r/docs/adr/[0-9]*.md | grep -c '| まだ実装していない[^|]*|$')"
verify '--find は「何を決めたか」に語を含む行を 1 行で出す' test "$(rc copy --find 索引の作り物)" = 0
verify 'そのときの行は ADR・決定・何を決めたか・今の正・守るもの・今' cmp -s "$tmp/out" <(printf '%s\n' "$line1")
verify '--find は「今の正」にパスを含む行を出す' test "$(rc copy --find tests/adr-new)" = 0
verify 'そのとき作り物の 2 の行を出す' grep -qxF 'ADR-9990 | 2 | 作り物 | `tests/adr-new` | 文 | 生きている' "$tmp/out"
verify '--find は当たらなければ終了コード 1' test "$(rc copy --find 'どの行にも無い語-x')" = 1
verify 'そのとき何も出さない' test ! -s "$tmp/out"
guards() { sed -n "s/^$1: //p" "$tmp/g"; } # guards <見出し>: --guards の出力（$tmp/g）のその行の数
copy --guards >"$tmp/g"; weak0=$(guards '「生きている」で「まだ無い」の行') part0=$(guards '一部だけ実装した行') ment0=$(guards '「（言及）」の印') none0=$(guards '  まだ無い')
point "ADR-9990 $k 1（言及）"; copy --guards >"$tmp/g"
verify '--guards は「生きている」で「まだ無い」の行を 1 行で並べる' grep -qxF '  ADR-9990 | 3 | 作り物 | この ADR | まだ無い | 生きている' "$tmp/g"
verify '--guards は一部だけ実装した行を並べる' grep -qxF '  ADR-9990 | 4 | 作り物 | この ADR | 記録 | まだ実装していない（一部。残りは作り物）' "$tmp/g"
verify '--guards の印の数は、印を付けた所の分だけ増える' test "$(guards '「（言及）」の印')" = "$((${ment0% か所} + 1)) か所"
verify '--guards の守るものの数は、5 列の行を数える' test "$(guards '  記録')" -ge 2
setup; copy --guards >"$tmp/g"
verify '作り物の無い写しの --guards は、作り物の行の分だけ少ない' \
  test "$((weak0 - 1))/$((part0 - 1))/$((none0 - 1))" = "$(guards '「生きている」で「まだ無い」の行')/$(guards '一部だけ実装した行')/$(guards '  まだ無い')"
fake 0000 5; copy --guards >"$tmp/g"
verify '--guards の ADR の本数は、行の無い索引の ADR も数える' \
  grep -qx "守るもの（ADR $(ls "$tmp"/r/docs/adr/[0-9]*.md | wc -l) 本・[0-9]* 行）:" "$tmp/g"
# 索引を読み切れないときは、読めた分だけで答えない（読めない行を「残っていない」と取り違えない）
for bad in '| 1 | 索引の作り物 | この ADR | まだ実装していない |' '| 1 | 索引の作り物 | この ADR | 記録 | まだ | 実装していない |'; do
  setup; fake 9990 5 "$bad"
  verify "列の数が合わない行（$bad）があると --pending <番号> は終了コード 2" test "$(rc copy --pending 9990)" = 2
  verify 'そのとき理由を出す' grep -qF 'docs/adr/9990-fake.md: 索引の行が 5 列でない' "$tmp/out"
  verify 'そのとき --find も終了コード 2' test "$(rc copy --find 索引の作り物)" = 2
  verify 'そのとき --guards も終了コード 2' test "$(rc copy --guards)" = 2
done

# ADR を足す: 0041 を 9998 に写して 1 行目の番号を替える（索引と状態行は 0041 のまま正しい。価値の仮説 5 の 2026-12-08 の
# 訂正の行は、写しでは記録の無い改めになるので除く。下の 2 日にまたがる写しも同じ）。記録が無ければ落ち、
# 記録を足せば、docs/adr/README.md にも README.md にも触らずに通る（ADR-0055 決めたこと 2。受け入れ条件 2）。0041 の索引は 5 列で、検査の置き場は
# 9998 を指さないので、写しの守るもの「検査」は「まだ無い」にする（g41）
g41='s/^\(| [0-9]* | .*\) | 検査 | /\1 | まだ無い | /'
setup; sed "1s/^# ADR-0041: /# ADR-9998: /; /^   訂正（2026-12-08 のオーナーの決定/d; $g41" "$a41" >"$tmp/r/docs/adr/9998-no-record.md"
expect fail '決定の記録の無い ADR を足した写しで落ちる' 'docs/adr/9998-no-record.md: 決定の記録'
echo '# 足した ADR の決定の記録' >"$tmp/r/docs/decisions/2026-01-01-adr-9998-no-record.md"
expect ok 'ADR と決定の記録だけを足し、一覧に触らない写しは通る'
verify 'その写しの docs/adr/README.md は元のまま' cmp -s "$board" "$tmp/r/$board"
verify 'その写しの README.md は元のまま' cmp -s README.md "$tmp/r/README.md"
setup; sed -i '/^## 14\. /,/^## 15\. /{/](adr\/0002-/d}' "$tmp/r/docs/decisions.md"; expect fail 'decisions.md §14 の行を消した写しで落ちる（§14 の外の行は数えない）' 'docs/adr/0002-herdr-spaces.md: 決定の記録'
setup; sed -i '/^## 14\. /,/^## 15\. /s/](adr\/0002-herdr-spaces\.md)/](adr\/0002-no-such-title.md)/' "$tmp/r/docs/decisions.md"
expect fail 'decisions.md §14 の行のリンクを番号だけ合う在りえない名前にした写しで落ちる' 'docs/adr/0002-herdr-spaces.md: 決定の記録'
setup; rm "$tmp/r"/docs/decisions/*-adr-0041-*.md; expect fail 'docs/decisions/ の ADR-0041 の記録をすべて消した写しで落ちる' "$a41: 決定の記録"

# 「決めたこと」の外の行のオーナーの決定: ADR-0041 の価値の仮説 5 の訂正の行（2026-12-08 のオーナーの決定）は、その日付の
# 記録を消した写し・記録の日付を変えた写し・記録から ADR の名指しを消した写しで落ちる
r41=docs/decisions/2026-12-08-adr-0041-c-share-excludes-size-and-runtime.md
l41=$(grep -n '^   訂正（2026-12-08 のオーナーの決定' "$a41" | sed -n '1s/:.*//p')
if [ ! -f "$r41" ] || [ -z "$l41" ]; then echo "FAIL 自己確認の前提: $a41 の価値の仮説 5 の訂正の行か $r41 が無い"; exit 1; fi
setup; rm "$tmp/r/$r41"; expect fail 'ADR-0041 の訂正の行の記録を消した写しで落ちる' "$a41: $l41 行目のオーナーの決定 は 2026-12-08 に足した決定なのに"
setup; mv "$tmp/r/$r41" "$tmp/r/docs/decisions/2026-12-09-adr-0041-c-share-excludes-size-and-runtime.md"
expect fail 'ADR-0041 の訂正の行の記録の日付を変えた写しで落ちる' "$a41: $l41 行目のオーナーの決定 は 2026-12-08 に足した決定なのに"
setup; sed -i 's/ADR-0041//g; s/adr\/0041-//g' "$tmp/r/$r41"; mv "$tmp/r/$r41" "$tmp/r/docs/decisions/2026-12-08-c-share-excludes-size-and-runtime.md"
expect fail 'ADR-0041 の訂正の行の記録から ADR の名指しを消した写しで落ちる' "$a41: $l41 行目のオーナーの決定 は 2026-12-08 に足した決定なのに"

# 日付つきで足した決定の記録（2026-11-30 から）: その日に足した ADR の改め 3 件と design.md のオーナーの決定 1 件は、記録を
# 1 件ずつ消した写しで、その決定を名指して落ちる。日付の違う記録・ADR を名指さない記録・続きの行や見出しにだけ日付を書いた改め・
# 前の日付を先に書いた改め・design.md の言い方の違いでも落ち、その日付で名指す記録を足せば通る。2026-11-30 より前の日付は求めない
a38=docs/adr/0038-statechart-in-chief-engineer-design.md r38=docs/decisions/2026-11-30-adr-0038-keep-pstack-user-keys.md
a40=docs/adr/0040-kanban-gate-version-words.md r40=docs/decisions/2026-11-30-adr-0040-glossary-avoid-rows-not-counted.md
a14=docs/adr/0014-issue-estimate.md r14=docs/decisions/2026-11-30-estimate-large-90.md
rds=docs/decisions/2026-11-30-ce-show-picture-at-entrance.md
for p in "$r38" "$r40" "$r14" "$rds"; do [ -f "$p" ] || { echo "FAIL 自己確認の前提: $p が無い"; exit 1; }; done
grep -q '^24\. \*\*2026-11-30 ' "$a38" || { echo "FAIL 自己確認の前提: $a38 の決めたこと 24 が 2026-11-30 でない"; exit 1; }
grep -q '^14\. \*\*2026-11-30 ' "$a40" || { echo "FAIL 自己確認の前提: $a40 の決めたこと 14 が 2026-11-30 でない"; exit 1; }
grep -q '^12\. \*\*2026-11-30 ' "$a14" || { echo "FAIL 自己確認の前提: $a14 の決めたこと 12 が 2026-11-30 でない"; exit 1; }
[ "$(grep -c '^## やらないこと' "$a38")" -eq 1 ] || { echo "FAIL 自己確認の前提: $a38 に「## やらないこと」が 1 つでない"; exit 1; }
grep -q '^| 24 | ' "$a38" || { echo "FAIL 自己確認の前提: $a38 の索引に 24 の行が無い"; exit 1; }
lds=$(grep -n '（2026-11-30 のオーナーの決定）' docs/design.md | sed -n '1s/:.*//p')
[ -n "$lds" ] || { echo "FAIL 自己確認の前提: docs/design.md に「（2026-11-30 のオーナーの決定）」が無い"; exit 1; }
[ "$(grep -lE '(^|[^A-Za-z0-9_-])design\.md' docs/decisions/2026-11-30-*.md | wc -l)" -eq 1 ] || { echo "FAIL 自己確認の前提: 2026-11-30 の記録のうち design.md を名指すものが 1 件でない"; exit 1; }
for n in 0038 0040 0014; do
  [ "$(grep -lE "ADR-$n|adr/$n-" docs/decisions/2026-11-30-*.md | wc -l)" -eq 1 ] || { echo "FAIL 自己確認の前提: 2026-11-30 の記録のうち ADR-$n を名指すものが 1 件でない"; exit 1; }
done
setup; rm "$tmp/r/$r38"; expect fail 'ADR-0038 の改めの記録を消した写しで落ちる' "$a38: 決めたこと 24 は 2026-11-30 に足した決定なのに"
setup; rm "$tmp/r/$r40"; expect fail 'ADR-0040 の改めの記録を消した写しで落ちる' "$a40: 決めたこと 14 は 2026-11-30 に足した決定なのに"
setup; rm "$tmp/r/$r14"; expect fail 'ADR-0014 の改めの記録を消した写しで落ちる' "$a14: 決めたこと 12 は 2026-11-30 に足した決定なのに"
setup; rm "$tmp/r/$rds"; expect fail 'design.md のオーナーの決定の記録を消した写しで落ちる' "docs/design.md:$lds: 2026-11-30 のオーナーの決定を書いたのに"
setup; mv "$tmp/r/$r38" "$tmp/r/docs/decisions/2026-12-01-adr-0038-keep-pstack-user-keys.md"
expect fail 'ADR-0038 の改めの記録の日付を変えた写しで落ちる' "$a38: 決めたこと 24 は 2026-11-30"
setup; sed -i 's/ADR-0038//g; s/adr\/0038-//g' "$tmp/r/$r38"; mv "$tmp/r/$r38" "$tmp/r/docs/decisions/2026-11-30-keep-pstack-user-keys.md"
expect fail 'ADR-0038 の改めの記録から ADR の名指しを消した写しで落ちる' "$a38: 決めたこと 24 は 2026-11-30"
setup; mv "$tmp/r/$r38" "$tmp/r/docs/decisions/2026-11-30-keep-pstack-user-keys.md"
expect ok 'ADR-0038 の改めの記録の名前から adr-0038 を外しても、本文が ADR-0038 を名指せば通る'
amend() { # amend <決めたこと 25 の行の並び>: ADR-0038 の写しの「決めたこと」の末尾に 25 を足し、索引にも 25 の行を足す
  sed -i "/^## やらないこと/i $1\\n" "$tmp/r/$a38"
  sed -i '/^| 24 | /a | 25 | 足した改め | この ADR | 記録 | 生きている |' "$tmp/r/$a38"   # 0038 の索引は 5 列
}
setup; amend '25. **足した改め。**（オーナーが決めた）\n    日付は 2026-12-02。'
expect fail '続きの行にだけ日付を書いた改めで、記録が無い写しは落ちる' "$a38: 決めたこと 25 は 2026-12-02 に足した決定なのに"
printf "# 足した改め\n\n- 日付: 2026-12-02\n- 出典: オーナーの決定 2026-12-02。ADR-0038 の$k 25\n" >"$tmp/r/docs/decisions/2026-12-02-adr-0038-amend.md"
expect ok 'その日付で ADR-0038 を名指す記録を足した写しは通る'
# 同じ日に 2 件の項を足したら、記録の出典は両方の「決めたこと」の番号を名指す（1 件だけの記録では、もう 1 件で落ちる）
sed -i "/^## やらないこと/i 26. **2026-12-02 もう 1 件の改め。**（オーナーが決めた）\\n" "$tmp/r/$a38"
sed -i '/^| 25 | /a | 26 | もう 1 件の改め | この ADR | 記録 | 生きている |' "$tmp/r/$a38"
expect fail '同じ日に足した 2 件の項のうち 1 件だけを名指す記録では落ちる' "$a38: 決めたこと 26 は 2026-12-02 に足した決定なのに"
for c in '決めたこと 25・26' '決めたこと 25〜26' '決めたこと 25、26' '決めたこと 25 と 26'; do
  sed -i "s/^- 出典: .*/- 出典: オーナーの決定 2026-12-02。ADR-0038 の$c/" "$tmp/r/docs/decisions/2026-12-02-adr-0038-amend.md"
  expect ok "記録の出典が「$c」と両方を名指せば通る"
done
sed -i "s/^- 出典: .*/- 出典: オーナーの決定 2026-12-02。ADR-0038 の$k 2・25・260/" "$tmp/r/docs/decisions/2026-12-02-adr-0038-amend.md"
expect fail '出典の番号が 26 を含む別の番号（2・260）でしか名指さない記録では落ちる' "$a38: 決めたこと 26 は 2026-12-02 に足した決定なのに"
printf "# もう 1 件\n\n- 日付: 2026-12-02\n- 出典: オーナーの決定 2026-12-02。ADR-0038 の$k 26\n" >"$tmp/r/docs/decisions/2026-12-02-adr-0038-amend-2.md"
expect ok '2 件目の項を名指す記録を別に足せば通る'
setup; amend '25. **2026-12-02 足した改め。**（オーナーが決めた）'
printf "# 足した改め\n\n- 日付: 2026-12-02\n- 出典: オーナーの決定 2026-12-02。ADR-0038 の$k 30〜50000000\n" >"$tmp/r/docs/decisions/2026-12-02-adr-0038-amend.md"
expect fail '出典の大きな範囲は広げずに照らす（広げると止まらない）' "$a38: 決めたこと 25 は 2026-12-02 に足した決定なのに"
setup; amend '25. **2026-12-02 足した改め。**（オーナーが決めた）'
printf '# 足した改め\n\n- 日付: 2026-12-02\n- 出典: オーナーの決定 2026-12-02\n' >"$tmp/r/docs/decisions/2026-12-02-adr-0038-amend.md"
expect fail '名前で ADR を名指しても、出典に「決めたこと」の番号が無い記録では落ちる' "$a38: 決めたこと 25 は 2026-12-02 に足した決定なのに"
sed -i "s/^- 出典: .*/- 出典: オーナーの決定 2026-12-02。ADR-0038 の$k 25/" "$tmp/r/docs/decisions/2026-12-02-adr-0038-amend.md"
sed -i "/^## やらないこと/i 26. **もう 1 件の改め。**\\n    （オーナーの決定 2026-12-02）\\n" "$tmp/r/$a38"
sed -i '/^| 25 | /a | 26 | もう 1 件の改め | この ADR | 記録 | 生きている |' "$tmp/r/$a38"
expect fail '2 件目の項の続きの行にだけ日付を書き、記録が 1 件目しか名指さない写しで落ちる' "行目のオーナーの決定 は 2026-12-02 に足した決定なのに、その日付で ADR-0038 の$k 26 を名指す"
setup; amend '25. **決めたこと 3（2026-11-20）を改める。**（オーナー 2026-12-02）'
expect fail '前の決定の日付を先に書いた改めで、記録が無い写しは落ちる' "$a38: 決めたこと 25 は 2026-12-02 に足した決定なのに"
setup; amend '25. **2026-11-29 足した改め。**（オーナーが決めた）'
expect ok '2026-11-30 より前の日付の改めは、記録が無くても通る'
setup; sed -i '/^## やらないこと/i ### 足した改め（2026-12-02）\n\n改めの文。\n' "$tmp/r/$a38"
expect fail '「決めたこと」の中の見出しにだけ日付を書いた改めで、記録が無い写しは落ちる' "$a38: 見出し「足した改め（2026-12-02）」の改め は 2026-12-02 に足した決定なのに"
for ln in '足した決まり（オーナーの決定 2026-12-02）。' '足した決まり（2026-12-02 のオーナーの指摘）。' '足した決まり。オーナーが 2026-12-02 に決めた。' '足した決まり（オーナー、2026-12-02）。'; do
  setup; printf '%s\n' "$ln" >>"$tmp/r/docs/design.md"
  expect fail "design.md に「$ln」を足し、記録が無い写しで落ちる" "docs/design.md:$(wc -l <"$tmp/r/docs/design.md"): 2026-12-02 のオーナーの決定を書いたのに"
done
printf '# 足した決まり\n\n- 日付: 2026-12-02\n- 出典: オーナーの決定 2026-12-02。ADR-0038-design.md の節\n' >"$tmp/r/docs/decisions/2026-12-02-rule.md"
expect fail 'design.md を ADR のファイルの名前の一部でしか名指さない記録では落ちる' 'docs/design.md:'
printf '# 足した決まり\n\n- 日付: 2026-12-02\n- 出典: オーナーの決定 2026-12-02。[design.md](../design.md) §1\n' >"$tmp/r/docs/decisions/2026-12-02-rule.md"
expect ok 'その日付で design.md を名指す記録を足した写しは通る'
setup; printf '%s\n' "足した決まり（2026-12-02 のオーナーの決定。ADR-0038 $k 25）。" >>"$tmp/r/docs/design.md"
printf "# 足した改め\n\n- 日付: 2026-12-02\n- 出典: オーナーの決定 2026-12-02。ADR-0038 の$k 25\n" >"$tmp/r/docs/decisions/2026-12-02-adr-0038-amend.md"
expect ok 'design.md の行が名指す ADR をその日付の記録が名指せば通る'

# 書き方の別形: 番号の形・字下げ・箇条・段落・日付の書き方・前の日付を先に書く形・「決めたこと」の外でも、記録が無ければ落ちる
put() { # put <行の並び>: ADR-0038 の写しの「決めたこと」の末尾（決めたこと 24 の下）に行を入れる
  sed -i "/^## やらないこと/i $1\\n" "$tmp/r/$a38"
}
for ln in '- **2026-12-02 足した改め。**（オーナーが決めた）' '25) **2026-12-02 足した改め。**' '25． **2026-12-02 足した改め。**' \
  '**25.** **2026-12-02 足した改め。**' '   25. **2026-12-02 足した改め。**' '    - **改め（2026-12-02）**: 24 に足した。' \
  '改め（2026-12-02 のオーナーの決定）: 足した。' '25. **2026/12/02 足した改め。**' '25. **２０２６－１２－０２ 足した改め。**' \
  '25. **2026年12月2日 足した改め。**' '25. **2026-11-20 の決めたこと 3 を改める。**（オーナー 2026-12-02）' \
  '25. **決めたこと 3 を改める。** オーナーの決定 2026-11-20 を、2026-12-02 に改めた。' \
  '25. **決めたこと 3（2026-11-20）を改める。**\n    （オーナーの決定 2026-12-02）'; do
  setup; put "$ln"; expect fail "「決めたこと」に「$ln」を足し、記録が無い写しで落ちる" '2026-12-02 に足した決定なのに'
done
setup; printf '\n6. 足した条件（2026-12-02 のオーナーの決定で改めた）。\n' >>"$tmp/r/$a38"
expect fail '「決めたこと」の外にオーナーの決定の日付を足し、記録が無い写しで落ちる' '2026-12-02 に足した決定なのに'
for ln in 'オーナー（2026-12-02）: 「足した決まり」。' '足した決まり（オーナーの決定（2026-12-02））。' '足した決まり（オーナーが決めた。2026-12-02）。' \
  '足した決まり（2026-12-02、オーナーの決定）。' '足した決まり（オーナーの判断 2026-12-02）。' '足した決まり（2026-12-02 オーナー）。' \
  '足した決まり（オーナー 2026/12/02）。'; do
  setup; printf '%s\n' "$ln" >>"$tmp/r/docs/design.md"
  expect fail "design.md に「$ln」を足し、記録が無い写しで落ちる" '2026-12-02 のオーナーの決定を書いたのに'
done
# 同じ日の関係の無い記録では足りない: 記録は名前か出典の行で名指す（本文の通りがかりの名指しは数えない）
setup; sed -i "/^## やらないこと/i 15. **2026-12-01 足した改め。**\\n" "$tmp/r/$a40"
expect fail '本文で ADR-0040 を通りがかりに名指すだけの同じ日の記録では落ちる' "$a40: 決めたこと 15 は 2026-12-01 に足した決定なのに"
setup; printf '%s\n' '足した決まり（2026-12-01 のオーナーの決定）。' >>"$tmp/r/docs/design.md"
expect fail '出典で design.md を名指さない同じ日の記録では落ちる' '2026-12-01 のオーナーの決定を書いたのに'

# 決定でない日付は求めない: 先の予定・コードフェンスの中・続きの行の先の日付・2 日にまたがって書いた新しい ADR
setup; printf '%s\n' '数え直しは、オーナーが 2026-12-20 に見る。' '```' '足した決まり（2026-12-02 のオーナーの決定）' '```' >>"$tmp/r/docs/design.md"
expect ok 'design.md の先の予定の日付とコードフェンスの中の例は求めない'
setup; put '```\n# 2026-12-05 から数える\n```'; expect ok '「決めたこと」の中のコードフェンスの注釈の行は見出しに読まない'
setup; amend '25. **足した改め。**\n    理由: 2026-12-20 に見直す。'; expect ok '日付の無い項の続きの行の先の予定は求めない'
grep -q '^1\. \*\*2026-11-21 ' "$a41" || { echo "FAIL 自己確認の前提: $a41 の決めたこと 1 が 2026-11-21 でない"; exit 1; }
setup; sed '1s/^# ADR-0041: /# ADR-9998: /; s/^- 状態: \*\*決定（[0-9-]*）/- 状態: **決定（2026-12-03）/; s/^1\. \*\*2026-11-21 /1. **2026-12-03 /; /^   訂正（2026-12-08 のオーナーの決定/d; '"$g41" "$a41" >"$tmp/r/docs/adr/9998-two-days.md"
printf '# 足した ADR\n' >"$tmp/r/docs/decisions/2026-12-02-adr-9998-two-days.md"
expect ok '2 日にまたがって書いた新しい ADR は、状態行の決定の日までの項に記録を足さなくても通る'
sed -i 's/^- 状態: \*\*決定（2026-12-03）/- 状態: **決定（2026-12-02）/' "$tmp/r/docs/adr/9998-two-days.md"
expect fail '状態行の決定の日より後の項は、新しい ADR でも記録が無ければ落ちる' 'docs/adr/9998-two-days.md: 決めたこと 1 は 2026-12-03 に足した決定なのに'

# 同じ番号の ADR（ADR-0055 決めたこと 7。受け入れ条件 4）: 今ある 1 本を同じ番号の別の名前で写すと、番号と 2 つの名前を出して落ちる。
# 名前の並びで間に別の名前が入る 3 本でも、全部の名前を出す
setup; cp "$a02" "$tmp/r/docs/adr/0002-same-number.md"
expect fail '今ある 1 本を同じ番号の別の名前で写した写しで落ちる' '番号 0002 の ADR が 2 本ある（0002-herdr-spaces.md・0002-same-number.md）'
cp "$a02" "$tmp/r/docs/adr/0002-a-first.md"
expect fail '同じ番号の 3 本目を足した写しで落ちる' '番号 0002 の ADR が 3 本ある（0002-a-first.md・0002-herdr-spaces.md・0002-same-number.md）'

# 一覧の作り直し忘れ（ADR-0055 決めたこと 2・5。受け入れ条件 3）。見出しの書き方の揺れと、今のバージョンで始まる別のバージョンでも落ちる
for h in '## v999.0.0 — 2026-01-01' '## v999.0.0' '##  v999.0.0 — 2026-01-01' '## v999.0.0—2026-01-01' "## ${cur}0 — 2026-01-01"; do
  setup; sed -i "0,/^## v/s//$h\n\n&/" "$tmp/r/CHANGELOG.md"
  expect fail "CHANGELOG の一番上に「$h」を足した写しで落ちる" '--write-list'
done
setup; sed -i '0,/^## /s//## v999.0.0 — 2026-01-01\n\n&/' "$tmp/r/CHANGELOG.md"
expect fail 'CHANGELOG の「未リリース」より上に新しいバージョンを足した写しで落ちる' '--write-list'
verify 'その写しに --write-list を打てる' copy --write-list
expect ok 'バージョンを足した写しは --write-list のあと通る'
verify '--write-list は見出しの下にそのバージョンを書く' grep -qF 'CHANGELOG の一番上が v999.0.0 のときに' "$tmp/r/$board"
setup; sed -i '/^## v/d' "$tmp/r/CHANGELOG.md"; expect fail 'CHANGELOG にバージョンの見出しが無い写しで落ちる' 'バージョンの見出し（## vX.Y.Z）が無い'
setup; rm "$tmp/r/CHANGELOG.md"; expect fail 'CHANGELOG の無い写しで落ちる' 'CHANGELOG.md を読めない'

# 一覧の形と、在りえない行
setup; sed -i 's/](0002-herdr-spaces\.md): /](0002-no-such-title.md): /' "$tmp/r/$board"
expect fail '一覧の行のファイルの名前を在りえない名前にした写しで落ちる' '一覧の docs/adr/0002-no-such-title.md が無い'
for row in '- [9997 在りえない番号](9997-no-such.md): 決定' '- [0001 番号違い](0002-herdr-spaces.md): 決定' \
  '- [0002 前の置き場からの相対](docs/adr/0002-herdr-spaces.md): 決定' '- [0002 範囲の外](../design.md): 決定' \
  "- [0002 引用符]('0002-herdr-spaces.md'): 決定" '  - [0002 字下げ](0002-herdr-spaces.md): 決定' \
  '-  [0002 空白が 2 つ](0002-herdr-spaces.md): 決定' '-[0002 空白が無い](0002-herdr-spaces.md): 決定' \
  '- [0002 状態の語でない](0002-herdr-spaces.md): 検討中' '手で足した文'; do
  setup; printf '%s\n' "$row" >>"$tmp/r/$board"; expect fail "一覧に「$row」を足した写しで落ちる" "$board: 一覧の"
done
setup; sed -i '/^## 一覧$/d' "$tmp/r/$board"; expect fail '見出し「## 一覧」を消した写しで落ちる' '見出し「## 一覧」が無い'
verify '見出しの無い写しに --write-list は書かない' rejects copy --write-list
for h in '##  一覧' '##一覧' '### 一覧'; do
  setup; sed -i "s/^## 一覧$/$h/" "$tmp/r/$board"; expect fail "見出しを「$h」にした写しで落ちる" '見出し「## 一覧」が無い'
done
setup; sed -i '/^CHANGELOG の一番上が /d' "$tmp/r/$board"; expect fail '見出しの下の 1 行を消した写しで落ちる' '--write-list'
setup; sed -i '/^## 一覧$/q' "$tmp/r/$board"; expect fail '見出しの下が空の写しで落ちる' '--write-list'
setup; rm "$tmp/r/$board"; expect fail 'docs/adr/README.md の無い写しで落ちる' "$board を読めない"

# 状態が変わっただけでは落ちない。--list は今の状態を出す（ADR-0055 決めたこと 3）
setup; copy --list >"$tmp/list.before"
verify '--list の行数が ADR の本数と同じ' test "$(wc -l <"$tmp/list.before")" -eq "$(ls docs/adr/[0-9]*.md | wc -l)"
verify '--list は番号の順' env LC_ALL=C sort -c "$tmp/list.before"
verify '--list の 0003 は「決定」' grep -q '^- \[0003 .*](0003-task-spaces\.md): 決定$' "$tmp/list.before"
sed -i '0,/^- 状態: \*\*決定/s//- 状態: **提案/' "$tmp/r/$a03"
expect ok '状態行を「提案」に変えただけの写しは通る'
copy --list >"$tmp/list.after"
verify 'その写しの --list は 0003 が「提案」に変わる' grep -q '^- \[0003 .*](0003-task-spaces\.md): 提案$' "$tmp/list.after"

# タイトルは末尾の「（仕様・設計。日付…）」だけを落とす
setup; sed -i '1s/.*/# ADR-0003: 分ける（`x ack`）（仕様・設計。2026-01-01（2 日目））/' "$tmp/r/$a03"; copy --list >"$tmp/list.after"
verify '--list のタイトルは末尾の括弧だけを落とす' grep -qF -- '- [0003 分ける（`x ack`）](0003-task-spaces.md): ' "$tmp/list.after"

# --write-list は見出しから上を残し、下を --list の出力にする（ADR-0055 決めたこと 3・4）。2 度打っても同じ。読めない ADR があれば書かない
setup; copy --write-list; cp "$tmp/r/$board" "$tmp/board"; copy --write-list
verify '--write-list は 2 度打っても同じ' cmp -s "$tmp/board" "$tmp/r/$board"
verify '--write-list は見出しから上を残す' cmp -s <(sed '/^## 一覧$/q' "$board") <(sed '/^## 一覧$/q' "$tmp/r/$board")
verify '--write-list の行は --list の出力と同じ' cmp -s <(copy --list) <(sed -n '/^## 一覧$/,$p' "$tmp/r/$board" | grep '^- ')
setup; sed -i '/^- 状態: /d' "$tmp/r/$a03"
verify '状態行の無い ADR があると --list は落ちる' rejects copy --list
verify '状態行の無い ADR があると --write-list は落ちる' rejects copy --write-list
verify '落ちた --write-list は一覧に書かない' cmp -s "$board" "$tmp/r/$board"

# --root の相対パスは打った所から読む（repo の根から読むと、写しでなく repo の一覧に書く）
setup; sed -i '0,/^## v/s//## v999.0.0\n\n&/' "$tmp/r/CHANGELOG.md"; cp "$board" "$tmp/board"
(cd "$tmp" && bash "$OLDPWD/tests/adr-index.sh" --root r --write-list) >/dev/null 2>&1 || true
verify '打った所からの相対の --root に --write-list を打つと、写しの一覧に書く' grep -qF 'CHANGELOG の一番上が v999.0.0 のときに' "$tmp/r/$board"
verify 'そのとき repo の一覧は元のまま' cmp -s "$tmp/board" "$board"

exit "$fail"
