#!/usr/bin/env bash
# tests/adr-index.sh [--root <dir>] [--list | --write-list]
#
#   --list        今の ADR の一覧を、1 本 1 行で番号の順に出す（ADR-0055 決めたこと 3）。
#   --write-list  docs/adr/README.md の見出し「## 一覧」から下を、CHANGELOG.md の一番上のバージョンと本数の 1 行と、--list の出力で
#                 置き換える。打つのはバージョンを切る PR（docs/operate.md §14）。ADR の PR は一覧に触らない。
#   --root <dir>  その木を見る・読む・書く（自己確認の写しに使う）。
#
# どちらも無ければ検査する。ADR の冒頭の決定の索引がずれていないこと（ADR-0033 決めたこと 5・6、受け入れ条件 1〜4）。
#   - 全部の ADR に索引（見出し「## 決定の索引」）が要る。索引が冒頭の最初の節にあり、表が 4 列（# ・何を決めたか・今の正・今）で、
#     番号の並びが「決めたこと」の番号の並びと同じ。「今の正」は「この ADR」か、repo に在るパスを `…` で書く。
#     「今」は 生きている・覆された・役目を終えた・まだ実装していない のどれかで始まる。
#     覆されたは、どこが覆したかを「覆された → ADR-NNNN」か「覆された → この ADR の N」で書く（あとに（…）を添えてよい）。
#     ADR-NNNN は在る別の ADR、N はその ADR の「決めたこと」に在る、行の自分と別の番号。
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
# 引数なしは repo を見たあと、壊した写し（索引・状態行・決定の記録・日付つきで足した決定の記録・一覧）でそれぞれ落ちることと、ADR を足しただけ・状態を
# 変えただけの写しで落ちないこと、--list と --write-list が出すものを確かめる。
set -euo pipefail
caller=$PWD # 相対の --root は打った所から読む
cd "$(dirname "$0")/.."

adr() { # adr check|list|write <root>
  python3 - "$1" "$2" <<'PY'
import os, re, sys

mode, root = sys.argv[1:]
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
HEADER = ["#", "何を決めたか", "今の正", "今"]
OVERRIDDEN = re.compile(r"覆された → (?:ADR-([0-9]{4})|この ADR の ([0-9]+))(?:（[^（）]+(?:（[^（）]*）[^（）]*)*）)?")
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

files = sorted(f for f in os.listdir(adr_dir) if re.match(r"^[0-9]{4}-.+\.md$", f))
nums = {f[:4] for f in files}

# 1 行目と状態行は、検査と一覧が同じ所で読む
bodies, listed = {}, []
for f in files:
    path = f"docs/adr/{f}"
    lines = read(path)
    if lines is None:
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
    cells = [[c.strip() for c in r.strip().strip("|").split("|")] for r in rows]
    if len(cells) < 2 or cells[0] != HEADER or not all(re.fullmatch(r":?-+:?", c) for c in cells[1]):
        fail(f"{path}: 索引の表の見出しが「| # | 何を決めたか | 今の正 | 今 |」と区切りの行でない")
        continue
    got = []
    for c in cells[2:]:
        if len(c) != 4:
            fail(f"{path}: 索引の行が 4 列でない: | {' | '.join(c)} |")
            continue
        n, what, src, now = c
        if not n.isdigit():
            fail(f"{path}: 索引の # が番号でない: {n}")
            continue
        got.append(int(n))
        if not what:
            fail(f"{path}: 索引の {n} の「何を決めたか」が空")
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
WIDE = str.maketrans("０１２３４５６７８９－／", "0123456789-/")
DATE = re.compile(r"([0-9]{4})(?:-|/|年)([0-9]{1,2})(?:-|/|月)([0-9]{1,2})日?")
LATER = re.compile(r"\s*(?:(?:に|まで|から|以降|の週)(?!決め|改め|、?オーナー)|を)")  # 先の予定と目的語の日付
LEAD = re.compile(r"^\s*(?:(?:\*\*)?[0-9]+[.)．）](?:\*\*)?\s*|[-*]\s+)?\*\*\s*$")  # 頭の太字の中の日付の前
DONE = re.compile(r"(?:決めた|選んだ)。$")
FENCE = re.compile(r"^\s*(?:```|~~~)")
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
            out.update(range(prev + 1, n + 1) if span and prev is not None and prev < n else [n])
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
[ "$#" -le 1 ] || usage
case "${1:-}" in
  --list) adr list "${root:-.}"; exit ;;
  --write-list) adr write "${root:-.}"; exit ;;
  '') if [ -n "$root" ]; then check "$root"; exit; fi ;;
  *) usage ;;
esac

fail=0
check . || fail=1

# 自己確認（ADR-0033 受け入れ条件 4、ADR-0055 受け入れ条件 2・3）: 写しの根は docs/adr・docs/decisions・docs/decisions.md・docs/design.md と CHANGELOG.md だけを
# 写し、ほかは repo へのリンクにする（「今の正」のパスを本物で見る。--write-list は写しの docs/adr/README.md だけに書く）
tmp=$(mktemp -d)
trap 'rm -rf "$tmp"' EXIT
setup() {
  rm -rf "$tmp/r"; mkdir -p "$tmp/r/docs"
  for p in * .[!.]*; do [ -e "$p" ] && [ "$p" != docs ] && [ "$p" != CHANGELOG.md ] && [ "$p" != .git ] && ln -s "$PWD/$p" "$tmp/r/$p"; done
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

# ADR を足す: 0041 を 9998 に写して 1 行目の番号を替える（索引と状態行は 0041 のまま正しい。価値の仮説 5 の 2026-12-08 の
# 訂正の行は、写しでは記録の無い改めになるので除く。下の 2 日にまたがる写しも同じ）。記録が無ければ落ち、
# 記録を足せば、docs/adr/README.md にも README.md にも触らずに通る（ADR-0055 受け入れ条件 2）
setup; sed '1s/^# ADR-0041: /# ADR-9998: /; /^   訂正（2026-12-08 のオーナーの決定/d' "$a41" >"$tmp/r/docs/adr/9998-no-record.md"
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
  sed -i '/^| 24 | /a | 25 | 足した改め | この ADR | 生きている |' "$tmp/r/$a38"
}
setup; amend '25. **足した改め。**（オーナーが決めた）\n    日付は 2026-12-02。'
expect fail '続きの行にだけ日付を書いた改めで、記録が無い写しは落ちる' "$a38: 決めたこと 25 は 2026-12-02 に足した決定なのに"
printf '# 足した改め\n\n- 日付: 2026-12-02\n- 出典: オーナーの決定 2026-12-02。ADR-0038 の決めたこと 25\n' >"$tmp/r/docs/decisions/2026-12-02-adr-0038-amend.md"
expect ok 'その日付で ADR-0038 を名指す記録を足した写しは通る'
# 同じ日に 2 件の項を足したら、記録の出典は両方の「決めたこと」の番号を名指す（1 件だけの記録では、もう 1 件で落ちる）
sed -i "/^## やらないこと/i 26. **2026-12-02 もう 1 件の改め。**（オーナーが決めた）\\n" "$tmp/r/$a38"
sed -i '/^| 25 | /a | 26 | もう 1 件の改め | この ADR | 生きている |' "$tmp/r/$a38"
expect fail '同じ日に足した 2 件の項のうち 1 件だけを名指す記録では落ちる' "$a38: 決めたこと 26 は 2026-12-02 に足した決定なのに"
for c in '決めたこと 25・26' '決めたこと 25〜26' '決めたこと 25、26' '決めたこと 25 と 26'; do
  sed -i "s/^- 出典: .*/- 出典: オーナーの決定 2026-12-02。ADR-0038 の$c/" "$tmp/r/docs/decisions/2026-12-02-adr-0038-amend.md"
  expect ok "記録の出典が「$c」と両方を名指せば通る"
done
sed -i 's/^- 出典: .*/- 出典: オーナーの決定 2026-12-02。ADR-0038 の決めたこと 2・25・260/' "$tmp/r/docs/decisions/2026-12-02-adr-0038-amend.md"
expect fail '出典の番号が 26 を含む別の番号（2・260）でしか名指さない記録では落ちる' "$a38: 決めたこと 26 は 2026-12-02 に足した決定なのに"
printf '# もう 1 件\n\n- 日付: 2026-12-02\n- 出典: オーナーの決定 2026-12-02。ADR-0038 の決めたこと 26\n' >"$tmp/r/docs/decisions/2026-12-02-adr-0038-amend-2.md"
expect ok '2 件目の項を名指す記録を別に足せば通る'
setup; amend '25. **2026-12-02 足した改め。**（オーナーが決めた）'
printf '# 足した改め\n\n- 日付: 2026-12-02\n- 出典: オーナーの決定 2026-12-02\n' >"$tmp/r/docs/decisions/2026-12-02-adr-0038-amend.md"
expect fail '名前で ADR を名指しても、出典に「決めたこと」の番号が無い記録では落ちる' "$a38: 決めたこと 25 は 2026-12-02 に足した決定なのに"
sed -i 's/^- 出典: .*/- 出典: オーナーの決定 2026-12-02。ADR-0038 の決めたこと 25/' "$tmp/r/docs/decisions/2026-12-02-adr-0038-amend.md"
sed -i "/^## やらないこと/i 26. **もう 1 件の改め。**\\n    （オーナーの決定 2026-12-02）\\n" "$tmp/r/$a38"
sed -i '/^| 25 | /a | 26 | もう 1 件の改め | この ADR | 生きている |' "$tmp/r/$a38"
expect fail '2 件目の項の続きの行にだけ日付を書き、記録が 1 件目しか名指さない写しで落ちる' '行目のオーナーの決定 は 2026-12-02 に足した決定なのに、その日付で ADR-0038 の決めたこと 26 を名指す'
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
setup; printf '%s\n' '足した決まり（2026-12-02 のオーナーの決定。ADR-0038 決めたこと 25）。' >>"$tmp/r/docs/design.md"
printf '# 足した改め\n\n- 日付: 2026-12-02\n- 出典: オーナーの決定 2026-12-02。ADR-0038 の決めたこと 25\n' >"$tmp/r/docs/decisions/2026-12-02-adr-0038-amend.md"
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
setup; sed '1s/^# ADR-0041: /# ADR-9998: /; s/^- 状態: \*\*決定（[0-9-]*）/- 状態: **決定（2026-12-03）/; s/^1\. \*\*2026-11-21 /1. **2026-12-03 /; /^   訂正（2026-12-08 のオーナーの決定/d' "$a41" >"$tmp/r/docs/adr/9998-two-days.md"
printf '# 足した ADR\n' >"$tmp/r/docs/decisions/2026-12-02-adr-9998-two-days.md"
expect ok '2 日にまたがって書いた新しい ADR は、状態行の決定の日までの項に記録を足さなくても通る'
sed -i 's/^- 状態: \*\*決定（2026-12-03）/- 状態: **決定（2026-12-02）/' "$tmp/r/docs/adr/9998-two-days.md"
expect fail '状態行の決定の日より後の項は、新しい ADR でも記録が無ければ落ちる' 'docs/adr/9998-two-days.md: 決めたこと 1 は 2026-12-03 に足した決定なのに'

# 同じ番号の ADR（ADR-0055 受け入れ条件 4）: 今ある 1 本を同じ番号の別の名前で写すと、番号と 2 つの名前を出して落ちる。
# 名前の並びで間に別の名前が入る 3 本でも、全部の名前を出す
setup; cp "$a02" "$tmp/r/docs/adr/0002-same-number.md"
expect fail '今ある 1 本を同じ番号の別の名前で写した写しで落ちる' '番号 0002 の ADR が 2 本ある（0002-herdr-spaces.md・0002-same-number.md）'
cp "$a02" "$tmp/r/docs/adr/0002-a-first.md"
expect fail '同じ番号の 3 本目を足した写しで落ちる' '番号 0002 の ADR が 3 本ある（0002-a-first.md・0002-herdr-spaces.md・0002-same-number.md）'

# 一覧の作り直し忘れ（ADR-0055 受け入れ条件 3）。見出しの書き方の揺れと、今のバージョンで始まる別のバージョンでも落ちる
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

# 状態が変わっただけでは落ちない。--list は今の状態を出す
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

# --write-list は見出しから上を残し、下を --list の出力にする。2 度打っても同じ。読めない ADR があれば書かない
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
