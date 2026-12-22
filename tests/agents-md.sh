#!/usr/bin/env bash
# tests/agents-md.sh [--root <dir>]
#
# repo の直下の AGENTS.md が「決まり｜守らせるもの」の対の表になっていること（ADR-0035 決めたこと 6、受け入れ条件 10）。
#   - 書いてよい行は、1 行目の「# 」のタイトル・「## 」の見出し・空行・表の行だけ。表の外に決まり（箇条書きや段落）を書くと落ちる。
#   - 表はどれも、見出しが「| 決まり | 守らせるもの |」で、次の行が区切り。行は 2 列で、どちらも空でない（セルの中の | は \| と書く）。
#   - 守らせるものは「無し。」と理由か、`…` で名指した検査・command・hook・repo の設定。名指しの中のパスに見える語
#     （/ を含むか、.sh・.yml などで終わる語。<…>・*・...・$ を含む語と - で始まる語は除く）は、repo に在ること。
#     語は末尾の / を除いて照らす。repo の根を指す語（/ だけ・./）・/ で始まる語・.. の段を持つ語は、在っても落とす。
#     symlink を辿った実体が repo の根か repo の外にある語も落とす。
#     空か空白だけの囲み・\ だけの語と、囲みのどれにも名前が無い（記号だけの）行も落とす。閉じていない囲みの中も照らす。
#   - 製品の PR に検証の地図を触らせる決まりの語（Verify-features・見るファイル・照らす条件・検証の道）が、どの行にも無い（ADR-0080 決めたこと 10）。
# AGENTS.md から作法を移した先の文書（ADR-0078 決めたこと 16。下の moved）も、「| 決まり | 守らせるもの |」の表を同じ形で見る。
#   移した先は表の外に文を書いてよく、見出しの違う表とコードの囲み（``` と ~~~）の中は見ない。「決まり｜守らせるもの」の表が 1 つも無いと落ちる。
#   字下げした表の行も表の行に数え、見出しの違う表にも区切りの行を求める（表の途中に行を挟んで後ろを素通りさせない）。
#   地図の決まりの語は、移した先では表の行で見る。AGENTS.md の表の行が、移した先を `…` で 1 つずつ名指す（入口の行）。
# 引数なしは repo を見たあと、壊した写し（表の外に箇条書きを足す・守らせるものを空にする・在りえない検査を名指す・
# 「無し。」の理由を消す・根や repo の外を指す語や symlink を名指す・名前の無い囲みを書く・消した mod の行を戻す・地図の決まりの語を行に足す・移した先の表に在りえない検査を名指す行を足す・
# 移した先の表を消す）でそれぞれ落ちることを確かめる。--root はその写しを見るときに使う。
# AGENTS.md だけを変えた PR でも走るよう、tests/lib/scope.sh の「いつも」に入れている。
set -euo pipefail
cd "$(dirname "$0")/.."

# AGENTS.md から作法を移した先（ADR-0078 決めたこと 16）。表の外の文を許す
moved=(tests/README.md tests/host/README.md schema/README.md model/README.md .claude/skills/verify-andon/SKILL.md)

check() { # check <root>
  python3 - "$1" "${moved[@]}" <<'PY'
import os, re, sys

root = sys.argv[1]
MOVED = sys.argv[2:]
path = "AGENTS.md"
HEADER = ["決まり", "守らせるもの"]
EXT = re.compile(r"\.(sh|ya?ml|json|toml|go|md|py|mjs|tla|cfg|txt)$")
fails = []

def fail(n, msg):
    fails.append(f"{path}:{n}: {msg}")

def cells(line):
    """表の行をセルに割る（\\| は割らずに | に戻す）。"""
    body = line.strip()
    body = body[1:] if body.startswith("|") else body
    body = body[:-1] if body.endswith("|") and not body.endswith("\\|") else body
    return [c.strip().replace("\\|", "|") for c in re.split(r"(?<!\\)\|", body)]

# 名指した先の実体が在ってよい木: 見ている根と、検査を置いた repo（自己確認の写しは repo へのリンクを持つ）
HOMES = [os.path.realpath(root), os.path.realpath(".")]

# 在るパスの実体（symlink を辿った先）が、repo の根そのものか repo の外か
def outside(p):
    real = os.path.realpath(os.path.join(root, p))
    return real in HOMES or not any(real.startswith(h.rstrip("/") + "/") for h in HOMES)

# `…` の囲みの中身。空の囲みも 1 つに数え（飛ばすと、後ろの囲みの内と外が入れ替わる）、閉じていない囲みは終わりまでを中身と読む
def boxes(text):
    return re.findall(r"`([^`]*)(?:`|$)", text)

def named(text):
    """守らせるものの `…` の中から、repo に在るはずのパスの語を返す。"""
    out = []
    for span in boxes(text):
        # 空か空白だけの囲みと、\ だけの語は、名前の無い名指しとして返す（在るはずのファイルが無いので落ちる）
        if not span.strip():
            out.append(span)
        out += [w for w in span.split() if re.fullmatch(r"\\+", w)]
        for w in span.split():
            if w.startswith("-") or any(s in w for s in ("<", ">", "*", "...", "$")):
                continue
            if "/" in w or EXT.search(w):
                out.append(w)
    return out

# 製品の PR に検証の地図を触らせる決まりは置かない（ADR-0080 決めたこと 4・10）。消した決まりの語が戻った行を落とす
# 語の間の空白（全角も）と、Verify と features の間の別の記号では逃げられない
MAPWORDS = re.compile(r"Verify.{0,3}features|見るファイル|照らす条件|検証の道")

def check_file(name, strict):
    """name の「決まり｜守らせるもの」の表を見て、行の数と「無し。」の行の数を返す。
    strict は AGENTS.md（表の外に決まりを書かせず、地図の決まりの語も見る）。移した先は表の外の文と、見出しの違う表を許す。"""
    global path
    path = name
    try:
        with open(os.path.join(root, path), encoding="utf-8") as fh:
            lines = fh.read().split("\n")
    except OSError as e:
        fail(1, f"読めない（{e.strerror}）")
        return 0, 0
    if strict:
        if not lines[0].startswith("# "):
            fail(1, "1 行目が「# 」のタイトルでない")
        for i, ln in enumerate(lines, start=1):
            flat = re.sub(r"\s", "", ln)
            # 検証の地図の置き場を名指したまま、同じ PR で直させる行も落とす（4語を使わずに地図の写しを直させる形）
            if "verify-andon/" in flat and "同じPR" in flat:
                fail(i, "検証の地図（.claude/skills/verify-andon/）を名指したまま、同じ PR で直させる行がある（ADR-0080 決めたこと 10 で外した）")
            m = MAPWORDS.search(flat)
            if m:
                fail(i, f"製品の PR に検証の地図を触らせる決まりの語「{m.group(0)}」がある（ADR-0080 決めたこと 10 で外した）")
    rows = nones = 0
    state = "out"  # out（表の外）・sep（見出しの次は区切り）・body（表の中）・other（見出しの違う表。移した先だけ）
    fence = False
    for i, ln in enumerate(lines[1:], start=2):
        if not strict:
            # 移した先は字下げした表の行も表の行に数える（描くと同じ表に見える）
            ln = ln.lstrip()
            if ln.startswith(("```", "~~~")):
                fence, state = not fence, "out"
                continue
        if fence:
            continue
        if state == "othersep":
            # 見出しの違う表は見ないが、表の形（見出しの次が区切り）は求める。表の途中に別の行を挟んで、
            # 後ろの行を「見出しの違う表」に見せて素通りさせる形を落とす
            if not re.fullmatch(r"\|(\s*:?-+:?\s*\|)+", ln.strip()):
                fail(i, f"表の見出しの次が区切りの行でない（表の途中に | で始まらない行を挟んでいないか）: {ln}")
            state = "other" if ln.startswith("|") else "out"
            if state == "other":
                continue
        if not ln.startswith("|"):
            state = "out"
            if not strict or ln.strip() == "" or ln.startswith("## "):
                continue
            fail(i, f"表の外に書いた行（決まりは「| 決まり | 守らせるもの |」の表の行で書く）: {ln}")
            continue
        if state == "other":
            continue
        c = cells(ln)
        if state == "out":
            if c != HEADER:
                if not strict:
                    state = "othersep"
                    continue
                fail(i, f"表の見出しが「| 決まり | 守らせるもの |」でない: {ln}")
            state = "sep"
            continue
        if state == "sep":
            if len(c) != 2 or not all(re.fullmatch(r":?-+:?", x) for x in c):
                fail(i, f"見出しの次が 2 列の区切りの行でない: {ln}")
            state = "body"
            continue
        if len(c) != 2:
            fail(i, f"行が 2 列（決まり｜守らせるもの）でない（{len(c)} 列）: {ln}")
            continue
        rule, guard = c
        rows += 1
        if not strict:
            # 製品の PR に検証の地図を触らせる決まりは、移した先の表にも戻さない（AGENTS.md は上で全部の行を見る）
            flat = re.sub(r"\s", "", ln)
            if "verify-andon/" in flat and "同じPR" in flat:
                fail(i, "検証の地図（.claude/skills/verify-andon/）を名指したまま、同じ PR で直させる行がある（ADR-0080 決めたこと 10 で外した）")
            m = MAPWORDS.search(flat)
            if m:
                fail(i, f"製品の PR に検証の地図を触らせる決まりの語「{m.group(0)}」がある（ADR-0080 決めたこと 10 で外した）")
        if not rule:
            fail(i, "決まりが空")
        if not guard:
            fail(i, f"守らせるものが空（名前か「無し。」と理由を書く）: {rule}")
            continue
        if guard.startswith("無し"):
            nones += 1
            if not re.fullmatch(r"無し。\s*\S.*", guard):
                fail(i, f"守らせるものが「無し」なのに、「無し。」に続く理由が無い: {guard}")
            continue
        # `#` のような記号だけの囲みは説明に使ってよいが、それだけでは何も名指していない
        if not any(re.search(r"\w", s) for s in boxes(guard)):
            fail(i, f"守らせるものに `…` で名指した検査・command・hook・設定が無い: {guard}")
        for w in named(guard):
            p = w.rstrip("/")
            # / だけの語・./ は末尾の / を除くと repo の根になり、在ると読まれて通るので落とす
            if os.path.normpath(p) == "." or p.startswith("/") or ".." in p.split("/") or not os.path.exists(os.path.join(root, p)) or outside(p):
                fail(i, f"守らせるものが名指したファイルが repo に無い: {w}（repo の外の置き場は「決まり」の列に書く）")
    if state == "othersep":
        fail(len(lines), "ファイルの終わりの | の行が、区切りの行を持たない表になっている（表の途中に | で始まらない行を挟んでいないか）")
    if rows == 0:
        fail(1, "「| 決まり | 守らせるもの |」の表の行が 1 つも無い")
    return rows, nones

rows, nones = check_file("AGENTS.md", True)
moved = [(m, check_file(m, False)[0]) for m in MOVED]
# 担当が移した先に辿り着けるよう、AGENTS.md の表の行が移した先を `…` で名指す（入口の行）
path = "AGENTS.md"
try:
    with open(os.path.join(root, path), encoding="utf-8") as fh:
        top = [l for l in fh.read().split("\n") if l.startswith("|")]
except OSError:
    top = []
for m in MOVED:
    if not any(f"`{m}`" in l for l in top):
        fail(1, f"{m} を名指す入口の行が無い（「先に `{m}` の表を読む」の行を表に置く）")
for m in fails:
    print(f"FAIL {m}")
if not fails:
    print(f"ok   AGENTS.md の決まり {rows} 行が全部「決まり｜守らせるもの」の対で、名指したファイルが在る（守らせるものが無い行は {nones}）")
    print("ok   移した先の表も同じ形で、名指したファイルが在る: " + "・".join(f"{m} {n} 行" for m, n in moved))
sys.exit(1 if fails else 0)
PY
}

case "${1:-}" in
  --root) check "$2"; exit ;;
  '') ;;
  *) sed -n '2,18p' "$0" | sed 's/^# \{0,1\}//' >&2; exit 2 ;;
esac

fail=0
check . || fail=1

# 自己確認（受け入れ条件 10）: 写しの根は AGENTS.md だけを写し、ほかは repo へのリンクにする（名指したファイルを本物で見る）
tmp=$(mktemp -d)
trap 'rm -rf "$tmp"' EXIT
setup() {
  rm -rf "$tmp/r"; mkdir -p "$tmp/r"
  for p in * .[!.]*; do [ -e "$p" ] && [ "$p" != AGENTS.md ] && [ "$p" != .git ] && ln -s "$PWD/$p" "$tmp/r/$p"; done
  cp AGENTS.md "$tmp/r/AGENTS.md"
  # 移した先の文書も実体で写す（途中のフォルダの symlink を、子を指す symlink を並べた実体のフォルダに替える。本物を書き換えない）
  local m rel p c part
  for m in "${moved[@]}"; do
    rel=
    IFS=/ read -r -a part <<<"${m%/*}"
    for p in "${part[@]}"; do
      rel=$rel$p/
      if [ -L "$tmp/r/$rel" ] || [ -L "$tmp/r/${rel%/}" ]; then
        rm "$tmp/r/${rel%/}"; mkdir "$tmp/r/${rel%/}"
        for c in "$PWD/$rel"* "$PWD/$rel".[!.]*; do
          if [ -e "$c" ]; then ln -s "$c" "$tmp/r/$rel${c##*/}"; fi
        done
      fi
    done
    rm -f "$tmp/r/$m"; cp "$m" "$tmp/r/$m"
  done
}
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
row='| `tests/isolation` は15分以上かかるので、hc の端末（`hc run --bg`）で裏に回す。 | 無し。'
grep -qF "$row" AGENTS.md || { echo "FAIL 自己確認の前提: AGENTS.md に「tests/isolation は15分以上」の「無し。」の行が無い"; exit 1; }
grep -qF '| `tests/public.sh`。' AGENTS.md || { echo "FAIL 自己確認の前提: AGENTS.md に tests/public.sh を名指す行が無い"; exit 1; }

setup; expect ok '壊していない写しは通る'
setup; printf '%s\n' '- 新しい決まりを箇条書きで足す。' >>"$tmp/r/AGENTS.md"
expect fail '表の外に箇条書きを足した写しで落ちる' '表の外に書いた行'
setup; sed -i "s/^\(| \`tests\/isolation\` は15分以上.*。\) | 無し。[^|]* |$/\1 |  |/" "$tmp/r/AGENTS.md"
expect fail '守らせるものを空にした写しで落ちる' '守らせるものが空'
setup; sed -i '0,/| `tests\/public.sh`。/s//| `tests\/no-such-check.sh`。/' "$tmp/r/AGENTS.md"
expect fail '在りえない検査を名指した写しで落ちる' '名指したファイルが repo に無い: tests/no-such-check.sh（repo の外の置き場は「決まり」の列に書く）'
# 根や repo の外を指す語は、在っても名指しにならない（/ だけの語は末尾の / を除くと空になり、repo の根と読まれていた）
for w in / // ./ .// ./. /usr/bin/env tests/../tests/public.sh; do
  setup; W=$w python3 -c '
import os, sys
f = sys.argv[1]
s = open(f, encoding="utf-8").read()
open(f, "w", encoding="utf-8").write(s.replace("| `tests/public.sh`。", "| `" + os.environ["W"] + "`。", 1))' "$tmp/r/AGENTS.md"
  grep -qF "| \`$w\`。" "$tmp/r/AGENTS.md" || { echo "FAIL 自己確認の前提: $w を名指す写しが作れない"; exit 1; }
  expect fail "守らせるものが $w を名指した写しで落ちる" "名指したファイルが repo に無い: $w（"
done

# guard <守らせるもの>: tests/public.sh の行の「守らせるもの」の頭を差し替えた写しを作る
guard() {
  setup; W=$1 python3 -c '
import os, sys
f = sys.argv[1]
s = open(f, encoding="utf-8").read()
open(f, "w", encoding="utf-8").write(s.replace("| `tests/public.sh`。", "| " + os.environ["W"] + "。", 1))' "$tmp/r/AGENTS.md"
  grep -qF -- "| $1。" "$tmp/r/AGENTS.md" || { echo "FAIL 自己確認の前提: 守らせるものが $1 の写しが作れない"; exit 1; }
}
# symlink を通して根や repo の外を指す名指し（名前は在るので、実体を見ないと通る）
for p in guard-out guard-up guard-root; do [ ! -e "$p" ] && [ ! -L "$p" ] || { echo "FAIL 自己確認の前提: $p が在る"; exit 1; }; done
# 外の見本は /usr/bin。$tmp は tests/isolation の下では repo の中にあるので、外の見本にならない
links() { ln -s /usr/bin "$tmp/r/guard-out"; ln -sr /usr/bin "$tmp/r/guard-up"; ln -s . "$tmp/r/guard-root"; }
for w in guard-out/env guard-out/ guard-up/env guard-root/; do
  guard "\`$w\`"; links
  [ -e "$tmp/r/$w" ] || { echo "FAIL 自己確認の前提: 写しに $w が無い"; exit 1; }
  expect fail "symlink を通して根や repo の外を指す $w を名指した写しで落ちる" "名指したファイルが repo に無い: $w（"
done
guard '`guard-root/AGENTS.md`'; links; expect ok 'symlink を通しても、実体が repo の中のファイルなら通る'
# 名前の無い囲みと \ だけの語。空の囲みの後ろの名指しも照らす
for w in '``' '` `' '`　`' '`\`' '`\\`' '`\ tests/public.sh`' '`tests/public.sh`・``'; do
  guard "$w"; expect fail "守らせるものが $w の写しで落ちる" '名指したファイルが repo に無い: '
done
guard '`#`・`…`'; expect fail '記号だけの囲みしか無い写しで落ちる' 'で名指した検査・command・hook・設定が無い'
guard '`tests/public.sh` が `#` を見る'; expect ok '名指しに添えた記号だけの囲みは通る'
guard '``と`tests/no-such-check.sh`'; expect fail '空の囲みの後ろの在りえない検査も照らす' '名指したファイルが repo に無い: tests/no-such-check.sh'
guard '`tests/no-such-check.sh'; expect fail '閉じていない囲みの中の在りえない検査も照らす' '名指したファイルが repo に無い: tests/no-such-check.sh'

setup; sed -i "s/^\(| \`tests\/isolation\` は15分以上.*。\) | 無し。[^|]* |$/\1 | 無し |/" "$tmp/r/AGENTS.md"
expect fail '「無し」の理由を消した写しで落ちる' '「無し。」に続く理由が無い'
# ADR-0080 決めたこと 10 で外した行を戻した写し（mod の画面の振る舞いを変えたら地図に手順を足させる行）
setup; printf '%s\n' '| `package/host/` の mod は検証の地図が覆わないものがある。mod の画面の振る舞いを変えたら、`.claude/skills/verify-andon/features/` の手作業の項に、メンテナーが画面で見る手順を同じ PR で足す。地図が覆わない mod のファイルは「見るファイル:」に書かない。 | 無し。手順が足されたかを見る検査は無い。 |' >>"$tmp/r/AGENTS.md"
expect fail '消した mod の行を戻した写しで落ちる' '決まりの語「見るファイル」がある'
setup; sed -i "s/^\(| \`tests\/isolation\` は15分以上[^|]*\)。 |/\1。報告に検証の道の行を書く。 |/" "$tmp/r/AGENTS.md"
cmp -s AGENTS.md "$tmp/r/AGENTS.md" && { echo "FAIL 自己確認の前提: 地図の決まりの語を足す写しが作れない"; exit 1; }
expect fail '行に地図の決まりの語を足した写しで落ちる' '決まりの語「検証の道」がある'
setup; sed -i "s/^\(| \`tests\/isolation\` は15分以上[^|]*\)。 |/\1。報告に検証の　道の行と Verify‐features: の行を書く。 |/" "$tmp/r/AGENTS.md"
cmp -s AGENTS.md "$tmp/r/AGENTS.md" && { echo "FAIL 自己確認の前提: 空白と記号で崩した語を足す写しが作れない"; exit 1; }
expect fail '語の間に全角の空白を挟み、別のハイフンで書いた写しでも落ちる' '決まりの語「'
# 振り返りの reviewLine の行を、地図の写しも同じ PR で直させる前の形に戻した写しと、判定の一覧の道を戻した写し
setup; sed -i 's/`package\/skills\/chief-of-staff\/playbooks\/retro.md` の 5 に同じ文で写されている。行の文を変えたら、同じ PR で2つの写しも直す。/`package\/skills\/chief-of-staff\/playbooks\/retro.md` の 5・`.claude\/skills\/verify-andon\/features\/retro.md` の `rt-fix-brief` に同じ文で写されている。行の文を変えたら、同じ PR で3つの写しも直す。/' "$tmp/r/AGENTS.md"
cmp -s AGENTS.md "$tmp/r/AGENTS.md" && { echo "FAIL 自己確認の前提: reviewLine の行を戻す写しが作れない"; exit 1; }
expect fail 'reviewLine の行に地図の写しを戻した写しで落ちる' '同じ PR で直させる行がある'
setup; sed -i 's/YAML を変えたら `andon process render`）。 |/YAML を変えたら `andon process render`）、`.claude\/skills\/verify-andon\/scripts\/journeys\/gate.sh` の判定の一覧。 |/' "$tmp/r/AGENTS.md"
cmp -s AGENTS.md "$tmp/r/AGENTS.md" && { echo "FAIL 自己確認の前提: 判定の一覧の道を戻す写しが作れない"; exit 1; }
expect fail '判定の値の行に道の一覧を戻した写しで落ちる' '同じ PR で直させる行がある'
# 移した先の表（ADR-0078 受け入れ条件 11）: 表の見出しの次の区切りの後ろに、在りえない検査を名指す行を足した写し
bad='| 移した先に足した決まり。 | `tests/no-such-check.sh`。 |'
for m in "${moved[@]}"; do
  setup; sed -i "/^| 決まり | 守らせるもの |\$/{n;a $bad
}" "$tmp/r/$m"
  grep -qxF -- "$bad" "$tmp/r/$m" || { echo "FAIL 自己確認の前提: $m の写しに行を足せない"; exit 1; }
  cmp -s "$m" "$tmp/r/$m" && { echo "FAIL 自己確認の前提: $m の写しが本物と同じ"; exit 1; }
  expect fail "移した先 $m の表に在りえない検査を名指す行を足した写しで落ちる" "FAIL $m:"
  expect fail "（同じ写しの落ちた文が名指しを出す）" '名指したファイルが repo に無い: tests/no-such-check.sh'
done
setup; sed -i '/^| 決まり | 守らせるもの |$/d' "$tmp/r/model/README.md"
expect fail '移した先の表を消した写しで落ちる' 'model/README.md:1: 「| 決まり | 守らせるもの |」の表の行が 1 つも無い'
# 表の途中に | で始まらない行を挟んで、その後ろに誤りの行を置いた写し（挟んだ後ろの行が見られずに通る形）
# after_row <file> <n> <行…>: 「決まり｜守らせるもの」の見出しから n 行後ろに行を差し込む（空の行も差し込める）
after_row() {
  python3 -c '
import sys
f, n, add = sys.argv[1], int(sys.argv[2]), sys.argv[3:]
ls = open(f, encoding="utf-8").read().split("\n")
i = ls.index("| 決まり | 守らせるもの |") + n
open(f, "w", encoding="utf-8").write("\n".join(ls[:i + 1] + add + ls[i + 1:]))' "$@"
}
for gap in '' '<!-- x -->' '```' '~~~'; do
  setup
  if [ "${#gap}" = 3 ]; then after_row "$tmp/r/tests/README.md" 2 "$gap" "$gap" "$bad"; else after_row "$tmp/r/tests/README.md" 2 "$gap" "$bad"; fi
  grep -qxF -- "$bad" "$tmp/r/tests/README.md" && grep -qxF -- "$gap" "$tmp/r/tests/README.md" \
    || { echo "FAIL 自己確認の前提: 挟んだ写しが作れない（${gap:-空行}）"; exit 1; }
  expect fail "移した先の表の途中に「${gap:-空行}」を挟んだ後ろの誤りの行でも落ちる" 'tests/README.md:'
done
# 同じ道の変種: 別の文書（表の後ろに見出しが続く）の表の途中に空行を挟む・タブで字下げした誤りの行
setup; after_row "$tmp/r/.claude/skills/verify-andon/SKILL.md" 2 '' "$bad"
expect fail '検証の skill の表の途中に空行を挟んだ後ろの誤りの行でも落ちる' '.claude/skills/verify-andon/SKILL.md:'
setup; after_row "$tmp/r/model/README.md" 2 "	$bad"
grep -qxF -- "	$bad" "$tmp/r/model/README.md" || { echo "FAIL 自己確認の前提: タブで字下げした行を足せない"; exit 1; }
expect fail 'model/README.md の表にタブで字下げした誤りの行を足した写しでも落ちる' '名指したファイルが repo に無い: tests/no-such-check.sh'
# 表の末尾（ファイルの終わり）に、空行を挟んで誤りの行を 1 行だけ足した写し
setup; printf '\n%s\n' "$bad" >>"$tmp/r/tests/README.md"
expect fail '移した先のファイルの終わりに空行を挟んで誤りの行を足した写しでも落ちる' 'tests/README.md:'
setup; after_row "$tmp/r/schema/README.md" 1 "  $bad"
grep -qxF -- "  $bad" "$tmp/r/schema/README.md" || { echo "FAIL 自己確認の前提: 字下げした行を足せない"; exit 1; }
expect fail '移した先の表に字下げした誤りの行を足した写しでも落ちる' '名指したファイルが repo に無い: tests/no-such-check.sh'
# 入口の行を消した写し（移した先に辿り着けない）
setup; sed -i '/先に `schema\/README.md` の表を読む/d' "$tmp/r/AGENTS.md"
cmp -s AGENTS.md "$tmp/r/AGENTS.md" && { echo "FAIL 自己確認の前提: 入口の行を消せない"; exit 1; }
expect fail 'AGENTS.md から入口の行を消した写しで落ちる' 'schema/README.md を名指す入口の行が無い'
# 移した先の表にも、製品の PR に検証の地図を触らせる決まりを戻せない
setup; after_row "$tmp/r/tests/README.md" 1 '| 検査を変える PR は、同じ PR で `.claude/skills/verify-andon/` の見るファイルも直す。 | 無し。見るものが無い。 |'
expect fail '移した先の表に地図の決まりを戻した写しで落ちる' 'tests/README.md:'
# 移した先は表の外に文を書いてよい（strict は AGENTS.md だけ）
setup; printf '%s\n' '- 移した先の表の外に書いた箇条。' >>"$tmp/r/model/README.md"
expect ok '移した先の表の外に箇条を足した写しは通る'

exit "$fail"
