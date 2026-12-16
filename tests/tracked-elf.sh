#!/usr/bin/env bash
# 追跡したファイルに ELF（ビルドした実行ファイル）が無いかの検査。
#   repo は public で、焼いた andon や kanban を根に置いたまま commit すると、数 MB の実行ファイルが履歴に残る。
#   index（git ls-files -s）が持つ中身の先頭 4 byte が ELF の印（0x7f 'E' 'L' 'F'）のファイルを出して落ちる。
#   読むのは worktree のファイルでなく index の中身なので、worktree から消しただけで追跡したままのものも見つける。
#   symlink（120000）と submodule（160000）は中身がファイルでないので見ない。
# 使い方: bash tests/tracked-elf.sh [検査する git の repo（既定: この repo の根）]
#   引数を渡したときは、その repo だけを見る（自己確認はしない）。
#   引数なしでは、この repo を見たあと、一時の repo で、ELF を足すと落ち・消すと通ることを自分で確かめる。
set -euo pipefail

here="$(cd "$(dirname "$0")" && pwd)"

# scan <repo>: 追跡した ELF を1行1つで標準出力に出す。repo を読めなければ理由を標準エラーに出して 2 で終わる
scan() {
  python3 - "$1" <<'PY'
import subprocess, sys
repo = sys.argv[1]
try:
    out = subprocess.run(["git", "-C", repo, "ls-files", "-s", "-z"], check=True,
                         capture_output=True).stdout
except (subprocess.CalledProcessError, OSError) as e:
    err = getattr(e, "stderr", b"") or b""
    sys.stderr.write("tracked-elf: git ls-files を読めない: %s %s\n" % (repo, err.decode(errors="replace").strip()))
    sys.exit(2)
entries = []
for rec in out.split(b"\0"):
    if not rec:
        continue
    meta, path = rec.split(b"\t", 1)
    mode, sha, _stage = meta.split(b" ")
    if mode in (b"120000", b"160000"):
        continue
    entries.append((sha, path))
if not entries:
    sys.exit(0)
p = subprocess.Popen(["git", "-C", repo, "cat-file", "--batch"],
                     stdin=subprocess.PIPE, stdout=subprocess.PIPE)
p.stdin.write(b"".join(sha + b"\n" for sha, _ in entries))
p.stdin.close()
found = []
for sha, path in entries:
    head = p.stdout.readline().split()
    if len(head) != 3 or head[1] != b"blob":
        sys.stderr.write("tracked-elf: 中身を読めない: %s\n" % path.decode(errors="replace"))
        sys.exit(2)
    size = int(head[2])
    body = p.stdout.read(size)
    p.stdout.read(1)  # 中身のあとの改行
    if len(body) != size:
        sys.stderr.write("tracked-elf: 中身が途中で切れた: %s\n" % path.decode(errors="replace"))
        sys.exit(2)
    if body[:4] == b"\x7fELF":
        found.append(path.decode(errors="replace"))
if p.wait() != 0:
    sys.stderr.write("tracked-elf: git cat-file が落ちた\n")
    sys.exit(2)
for f in found:
    print(f)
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
expect 0 'ELF を指す symlink は数えない'
expect_plain() { # 引数を渡す形でも同じ終了コードになるか
  local got=0
  bash "$here/tracked-elf.sh" "$1" >/dev/null 2>&1 || got=$?
  if [ "$got" = "$2" ]; then echo "ok   tracked-elf: $3"; else echo "FAIL tracked-elf: $3（終了コード $got）"; fail=1; fi
}
expect_plain "$r" 0 '引数で repo を渡す形でも通る'
mkdir "$tmp/not-repo"
GIT_CEILING_DIRECTORIES="$tmp" expect_plain "$tmp/not-repo" 2 'git の repo でない所は通さずに 2 で落ちる'

exit "$fail"
