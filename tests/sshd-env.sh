#!/usr/bin/env bash
# sshd の SetEnv（image/sshd_config.d/andon.conf）が image/Dockerfile の ENV（HOME 以外）と揃っているか。
# compose（package/compose.yaml）が environment で上書きするものは compose の値と比べる。
# 実機の比較（ssh のセッションと docker exec の env）は tests/image.sh がする。
set -euo pipefail
cd "$(dirname "$0")/.."

conf=image/sshd_config.d/andon.conf
# ubuntu の base image の PATH（Dockerfile の ${PATH}）
base_path=/usr/local/sbin:/usr/local/bin:/usr/sbin:/usr/bin:/sbin:/bin

setenv_lines=$(grep -c '^SetEnv ' "$conf" || true)
if [ "$setenv_lines" != 1 ]; then
  echo "FAIL sshd-env: $conf の SetEnv は1行に（今 $setenv_lines 行。2行目以降は sshd が黙って無視する）" >&2
  exit 1
fi
declare -A got
for kv in $(sed -n 's/^SetEnv //p' "$conf"); do got[${kv%%=*}]=${kv#*=}; done

declare -A want
while IFS= read -r kv; do
  k=${kv%%=*} v=${kv#*=}
  [ "$k" = HOME ] && continue
  want[$k]=${v//\$\{PATH\}/$base_path}
done < <(sed -n 's/^ENV //p' image/Dockerfile)
# compose の environment（`      KEY: value` の行）が上書きするもの
while IFS= read -r line; do
  k=${line%%:*} v=${line#*: }
  [ -n "${want[$k]+x}" ] && want[$k]=$v
done < <(sed -n '/^    environment:/,/^    [a-z]/{s/^      \([A-Z_][A-Z0-9_]*\): \(.*\)$/\1: \2/p}' package/compose.yaml)

fail=0
for k in "${!want[@]}"; do
  if [ "${got[$k]-<無い>}" != "${want[$k]}" ]; then
    echo "FAIL sshd-env: $k が揃っていない（SetEnv: ${got[$k]-<無い>} / image: ${want[$k]}）" >&2
    fail=1
  fi
done
for k in "${!got[@]}"; do
  if [ -z "${want[$k]+x}" ]; then
    echo "FAIL sshd-env: SetEnv の $k は image の ENV に無い" >&2
    fail=1
  fi
done
[ "$fail" = 0 ] || exit 1
echo "ok   sshd-env: SetEnv matches image ENV (${#want[@]} keys)"

# image の ENV（compose が上書きすればその値）の TMPDIR は、書ける一時の置き場の絶対パスで、/workspace（worktree の置き場）の外。
# 空か無いと、役のシェルで "$TMPDIR/<名前>" が / の直下を指して書き込みが断られる。worktree の中だと並べて走る検査が揺れる。
# 上の照合で、ssh のセッション（SetEnv）にも同じ値が渡る。実機で書けることは tests/image.sh が見る。
# tmpdir_problem <値>: 合わない理由を1行で出す（合っていれば何も出さない）
tmpdir_problem() {
  case $1 in
    '') echo '無いか空（"$TMPDIR/<名前>" が / の直下を指す）' ;;
    *//* | */. | */./* | */.. | */../*) echo "$1 は正規の形の絶対パスでない" ;;
    / | /workspace | /workspace/*) echo "$1 は / か /workspace の中（/ の直下に書くか、worktree の中で並べて走る検査が揺れる）" ;;
    /*) ;;
    *) echo "$1 は絶対パスでない" ;;
  esac
}
# 当たる場合があることを先に確かめる: 根拠の形（空）と、/・相対・/workspace の下・正規でない形は合わず、/tmp は合う
for v in '' / tmp /workspace /workspace/ /workspace/.worktrees/x/tmp /tmp/../workspace //workspace; do
  if [ -z "$(tmpdir_problem "$v")" ]; then
    echo "FAIL sshd-env: TMPDIR の検査が「$v」を通す" >&2
    exit 1
  fi
done
if [ -n "$(tmpdir_problem /tmp)" ]; then
  echo "FAIL sshd-env: TMPDIR の検査が /tmp を断る" >&2
  exit 1
fi
why=$(tmpdir_problem "${want[TMPDIR]-}")
if [ -n "$why" ]; then
  echo "FAIL sshd-env: image の ENV の TMPDIR が $why" >&2
  exit 1
fi
echo "ok   sshd-env: image の ENV の TMPDIR（${want[TMPDIR]}）は /workspace の外の絶対パス（空・/・相対・/workspace の下は断る）"
