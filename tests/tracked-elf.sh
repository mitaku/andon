#!/usr/bin/env bash
# 追跡したファイルに ELF（ビルドした実行ファイル）が無いかの検査。
#   repo は public で、焼いた andon や kanban を根に置いたまま commit すると、数 MB の実行ファイルが履歴に残る。
#   index（git ls-files -s。衝突の stage も全部）と HEAD の tree が持つ中身の先頭 4 byte が ELF の印（0x7f 'E' 'L' 'F'）の
#   ファイルを出して落ちる。worktree のファイルでなく git の中身を読むので、worktree から消しただけのもの・index から消して
#   commit していないもの・index の無い repo の HEAD のものも見つける。symlink（120000）も中身を読む。submodule（160000）は
#   中身がこの repo に無いので見ない。見るのは今の index と HEAD だけで、前の commit は見ない。
# 使い方: bash tests/tracked-elf.sh [検査する git の repo（既定: この repo の根）]
#   引数を渡したときは、その repo だけを見る（自己確認はしない）。
#   引数なしでは、この repo を見たあと、一時の repo で、ELF を足すと落ち・消すと通ることを自分で確かめる。
set -euo pipefail

here="$(cd "$(dirname "$0")" && pwd)"
# 受け継いだ GIT_DIR・GIT_INDEX_FILE などに引かれて別の repo を読んだり、自己確認の add で外の index に書いたりしない
while IFS= read -r v; do unset "$v"; done < <(git rev-parse --local-env-vars)

# scan <repo>: 追跡した ELF を1行1つで標準出力に出す。repo を読めなければ理由を標準エラーに出して 2 で終わる
scan() {
  python3 - "$1" <<'PY'
import subprocess, sys, threading
repo = sys.argv[1]

def die(msg):
    sys.stderr.write("tracked-elf: %s\n" % msg)
    sys.exit(2)

def git(*args, ok=(0,)):
    try:
        r = subprocess.run(["git", "-C", repo, *args], capture_output=True)
    except OSError as e:
        die("git を起動できない: %s" % e)
    if r.returncode not in ok:
        die("git %s が落ちた: %s %s" % (args[0], repo, r.stderr.decode(errors="replace").strip()))
    return r

# sha → パスの集まり。submodule（160000・commit）は中身がこの repo に無いので見ない。symlink（120000）も中身を読む
paths = {}
def add(sha, path):
    paths.setdefault(sha, set()).add(path)

# index（衝突の stage を全部。index が無ければ空）
for rec in git("ls-files", "-s", "-z").stdout.split(b"\0"):
    if not rec:
        continue
    meta, path = rec.split(b"\t", 1)
    mode, sha, _stage = meta.split(b" ")
    if mode != b"160000":
        add(sha, path)

# HEAD の tree（index から消しただけで commit していない ELF と、index が無い repo のため）。生まれる前の branch は飛ばす
head = git("rev-parse", "--verify", "-q", "HEAD^{commit}", ok=(0, 1)).stdout.strip()
if not head:
    ref = git("symbolic-ref", "-q", "HEAD", ok=(0, 1)).stdout.strip()
    if not ref or git("show-ref", "--verify", "-q", ref.decode(), ok=(0, 1)).returncode == 0:
        die("HEAD を読めない: %s" % repo)
else:
    for rec in git("ls-tree", "-r", "-z", "--full-tree", head.decode()).stdout.split(b"\0"):
        if not rec:
            continue
        meta, path = rec.split(b"\t", 1)
        _mode, kind, sha = meta.split(b" ")
        if kind == b"blob":
            add(sha, path)

if not paths:
    sys.exit(0)
shas = list(paths)
p = subprocess.Popen(["git", "-C", repo, "cat-file", "--batch"],
                     stdin=subprocess.PIPE, stdout=subprocess.PIPE)
# 入力は別の thread で書く。書き終えてから読むと、sha の並びが pipe の容量を超えたところで互いに待って止まる
def feed():
    try:
        p.stdin.write(b"".join(s + b"\n" for s in shas))
    except BrokenPipeError:
        pass
    finally:
        try:
            p.stdin.close()
        except BrokenPipeError:
            pass
w = threading.Thread(target=feed, daemon=True)
w.start()
found = set()
for sha in shas:
    line = p.stdout.readline().split()
    if len(line) != 3 or line[1] != b"blob":
        p.kill()
        die("中身を読めない: %s" % b" ".join(sorted(paths[sha])).decode(errors="replace"))
    size = int(line[2])
    body = p.stdout.read(min(size, 4))
    rest = size - len(body)
    while rest > 0:
        chunk = p.stdout.read(min(rest, 1 << 20))
        if not chunk:
            break
        rest -= len(chunk)
    if rest != 0 or p.stdout.read(1) != b"\n":
        p.kill()
        die("中身が途中で切れた: %s" % b" ".join(sorted(paths[sha])).decode(errors="replace"))
    if body == b"\x7fELF":
        found |= paths[sha]
w.join()
if p.wait() != 0:
    die("git cat-file が落ちた")
for f in sorted(found):
    print(f.decode(errors="replace").replace("\\", "\\\\").replace("\n", "\\n"))
PY
}

# check <repo>: 見つけたら1件1行で出して 1、無ければ 0、読めなければ 2
check() {
  local out rc=0
  out=$(scan "$1") || rc=$?
  [ "$rc" -eq 0 ] || return 2
  if [ -n "$out" ]; then
    while IFS= read -r f; do echo "  追跡した ELF: $f" >&2; done <<<"$out"
    return 1
  fi
  return 0
}

if [ $# -gt 0 ]; then
  rc=0; check "$1" || rc=$?
  [ "$rc" -eq 0 ] && echo "ok   tracked-elf: 追跡したファイルに ELF は無い"
  [ "$rc" -eq 1 ] && echo "FAIL tracked-elf: 追跡したファイルに ELF がある。git rm し、.gitignore に足す" >&2
  exit "$rc"
fi

fail=0
rc=0; check "$here/.." || rc=$?
case "$rc" in
  0) echo "ok   tracked-elf: 追跡したファイルに ELF は無い" ;;
  1) echo "FAIL tracked-elf: 追跡したファイルに ELF がある。git rm し、.gitignore に足す"; fail=1 ;;
  *) echo "FAIL tracked-elf: この repo の追跡したファイルを読めない"; fail=1 ;;
esac

# 自己確認: 一時の repo の index に足して、落ちる・通るを見る
tmp=$(mktemp -d)
trap 'rm -rf "$tmp"' EXIT
r="$tmp/r"
git init -q "$r"
printf 'text\n' >"$r/a.txt"
printf 'no \x7fELF here\n' >"$r/b.txt" # 先頭でない印は ELF ではない
git -C "$r" add a.txt b.txt
expect() { # expect <期待の終了コード> <説明>
  local got=0
  check "$r" 2>/dev/null || got=$?
  if [ "$got" = "$1" ]; then echo "ok   tracked-elf: $2"; else echo "FAIL tracked-elf: $2（終了コード $got）"; fail=1; fi
}
expect 0 'ELF の無い repo は通る（先頭でない印は数えない）'
printf '\x7fELF\x02\x01\x01\x00rest' >"$r/kanban"
git -C "$r" add kanban
expect 1 'ELF を 1 つ足すと落ちる'
rm "$r/kanban"
expect 1 'worktree から消しただけで追跡したままの ELF でも落ちる'
git -C "$r" rm -q --cached kanban
expect 0 'ELF を追跡から消すと通る'
mkdir "$r/sub"; printf '\x7fELF' >"$r/sub/tool"; git -C "$r" add sub/tool
expect 1 '下のフォルダの ELF でも落ちる'
git -C "$r" rm -q -f sub/tool
expect 0 '下のフォルダの ELF を消すと通る'
printf '\x7fELF' >"$tmp/elf"; ln -s "$tmp/elf" "$r/link"; git -C "$r" add link
expect 0 'ELF を指す symlink は通る（中身は指す先のパスの文字）'
elf_blob=$(printf '\x7fELF\x02' | git -C "$r" hash-object -w --stdin)
git -C "$r" update-index --add --cacheinfo "120000,$elf_blob,fake-link"
expect 1 'symlink の形で index に入れた ELF の中身でも落ちる'
git -C "$r" update-index --add --cacheinfo "120000,$elf_blob,deep/fake-link"
git -C "$r" rm -q --cached fake-link
expect 1 '下のフォルダの symlink の形の ELF の中身でも落ちる'
git -C "$r" rm -q --cached deep/fake-link
git -C "$r" update-index --add --cacheinfo "160000,$(printf '%040d' 1),gitlink"
expect 0 'submodule（中身の無い commit を指す）は見ずに通る'
git -C "$r" rm -q --cached gitlink
expect_plain() { # expect_plain <repo> <期待の終了コード> <説明>: 引数を渡す形で、待つ長さを切って回す
  local got=0
  timeout 120 bash "$here/tracked-elf.sh" "$1" >"$tmp/out" 2>&1 || got=$?
  if [ "$got" = "$2" ]; then echo "ok   tracked-elf: $3"; else echo "FAIL tracked-elf: $3（終了コード $got）"; fail=1; fi
}
expect_plain "$r" 0 '引数で repo を渡す形でも通る'
mkdir "$tmp/not-repo"
GIT_CEILING_DIRECTORIES="$tmp" expect_plain "$tmp/not-repo" 2 'git の repo でない所は通さずに 2 で落ちる'

# 外から受け継いだ GIT_DIR・GIT_INDEX_FILE・GIT_WORK_TREE・GIT_OBJECT_DIRECTORY に引かれず、渡した repo を読む
clean="$tmp/clean"; git init -q "$clean"; printf 'x\n' >"$clean/x"; git -C "$clean" add x
printf '\x7fELF' >"$r/kanban"; git -C "$r" add kanban
GIT_DIR="$clean/.git" expect_plain "$r" 1 'GIT_DIR が別の repo を指しても、渡した repo の ELF で落ちる'
GIT_INDEX_FILE="$clean/.git/index" expect_plain "$r" 1 'GIT_INDEX_FILE が別の index を指しても、渡した repo の ELF で落ちる'
GIT_WORK_TREE="$clean" expect_plain "$r" 1 'GIT_WORK_TREE が別の木を指しても、渡した repo の ELF で落ちる'
GIT_OBJECT_DIRECTORY="$clean/.git/objects" expect_plain "$r" 1 'GIT_OBJECT_DIRECTORY が別の置き場を指しても、渡した repo の ELF で落ちる'
before=$(git -C "$clean" ls-files | tr '\n' ' ')
GIT_INDEX_FILE="$clean/.git/index" GIT_CEILING_DIRECTORIES="$tmp" expect_plain "$tmp/not-repo" 2 'GIT_INDEX_FILE があっても repo でない所は 2 で落ちる'
[ "$(git -C "$clean" ls-files | tr '\n' ' ')" = "$before" ] && echo "ok   tracked-elf: 受け継いだ GIT_INDEX_FILE の index に書かない" || { echo "FAIL tracked-elf: 受け継いだ GIT_INDEX_FILE の index に書いた"; fail=1; }
if [ -z "${TRACKED_ELF_NESTED:-}" ]; then # 引数なしの回（自己確認の一時の repo に add する）を、入れ子の 1 段だけ回す
  TRACKED_ELF_NESTED=1 GIT_INDEX_FILE="$clean/.git/index" timeout 300 bash "$here/tracked-elf.sh" >/dev/null 2>&1 || true
  [ "$(git -C "$clean" ls-files | tr '\n' ' ')" = "$before" ] && echo "ok   tracked-elf: 引数なしの自己確認も受け継いだ GIT_INDEX_FILE の index に書かない" || { echo "FAIL tracked-elf: 引数なしの自己確認が受け継いだ GIT_INDEX_FILE の index に書いた"; fail=1; }
fi

# index と HEAD の片方だけに ELF がある形。commit した ELF は、index から消しても、index が無くても落ちる
h="$tmp/h"; git init -q "$h"
printf '\x7fELF' >"$h/kanban"; printf 'x\n' >"$h/x"; git -C "$h" add kanban x
git -C "$h" -c user.name=t -c user.email=t@example.com -c commit.gpgsign=false commit -q -m elf
git -C "$h" rm -q --cached kanban
expect_plain "$h" 1 'index から消しても commit していない間は、HEAD の ELF で落ちる'
git -C "$h" -c user.name=t -c user.email=t@example.com -c commit.gpgsign=false commit -q -m rm
expect_plain "$h" 0 '消したことを commit すると通る'
git -C "$h" reset -q --soft HEAD~1; git -C "$h" add kanban
git -C "$h" -c user.name=t -c user.email=t@example.com -c commit.gpgsign=false commit -q --amend -m keep
rm "$h/.git/index"
expect_plain "$h" 1 'index が無くても、HEAD の ELF で落ちる'

# 件数の多い repo でも止まらない（cat-file の入力と出力の pipe が詰まらない）
m="$tmp/m"; git init -q "$m"; mkdir "$m/d"
(cd "$m/d" && seq 3000 | xargs touch)
printf '\x7fELF' >"$m/d/zz-elf"
git -C "$m" add d
expect_plain "$m" 1 '3000 件の index でも止まらずに、最後の ELF で落ちる'
head -c 3000000 /dev/zero >"$m/big1"; head -c 3000000 /dev/zero | tr '\0' a >"$m/big2"
git -C "$m" add big1 big2; git -C "$m" rm -q --cached d/zz-elf
expect_plain "$m" 0 '大きなファイルの混ざる 3000 件の index でも止まらずに通る'

# パスに改行を含む ELF は 1 行で出し、衝突の stage が重なっても同じパスを 1 回だけ出す
n="$tmp/n"; git init -q "$n"; printf '\x7fELF' >"$n/a
b"; git -C "$n" add .
expect_plain "$n" 1 '改行を含むパスの ELF で落ちる'
grep -qxF '  追跡した ELF: a\nb' "$tmp/out" && echo "ok   tracked-elf: 改行を含むパスを 1 行で出す" || { echo "FAIL tracked-elf: 改行を含むパスを 1 行で出さない"; fail=1; }
git -C "$n" rm -q --cached -r .
printf '100644 %s 2\tc\n100644 %s 3\tc\n' "$elf_blob" "$elf_blob" | git -C "$n" update-index --index-info
git -C "$n" cat-file -e "$elf_blob" 2>/dev/null || printf '\x7fELF\x02' | git -C "$n" hash-object -w --stdin >/dev/null
expect_plain "$n" 1 '衝突の stage 2 と 3 の ELF で落ちる'
[ "$(grep -c '追跡した ELF: c$' "$tmp/out")" = 1 ] && echo "ok   tracked-elf: 衝突の stage が重なっても 1 回だけ出す" || { echo "FAIL tracked-elf: 衝突の stage が重なると同じパスを 2 回出す"; fail=1; }

exit "$fail"
