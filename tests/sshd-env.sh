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

# ログインのシェルがコンテナの環境（PID 1 の環境）を戻す台本（image/profile.d/andon-env.sh）。hc 0.1.23 は、hc が自分で起動した core と
# 落ちて起き直した core を、HOME・USER などだけを種にしたログインのシェルの環境から起動するので、image が /etc/profile.d に置く。
# 偽の PID 1 の環境（ANDON_ENV_SOURCE）を、種と同じく env -i の bash に読ませ、戻す変数・戻さない変数・値の形を見る。実機は bt-core-env。
prof=image/profile.d/andon-env.sh
grep -qxF 'COPY --chmod=644 image/profile.d/andon-env.sh /etc/profile.d/andon-env.sh' image/Dockerfile ||
  { echo "FAIL sshd-env: image/Dockerfile が $prof を /etc/profile.d/andon-env.sh に置かない" >&2; exit 1; }
ptmp=$(mktemp -d)
trap 'rm -rf "$ptmp"' EXIT
# PATH の空の置き場（今のフォルダを指す）は足さない
printf '%s\0' 'PATH=/opt/a/bin::/usr/bin:/bin' 'CLAUDE_CONFIG_DIR=/h/.claude' 'TZ=Asia/Tokyo' 'SP=a b  c' 'DOL=$HOME/x`id`' \
  $'NL=one\ntwo=three' 'HOME=/wrong' 'USER=wrong' 'LOGNAME=wrong' 'TERM=dumb' 'HOSTNAME=c1' 'PWD=/wrong' 'SHLVL=9' \
  'bad-name=1' '1ST=1' 'NOEQ' >"$ptmp/environ"
# pread <シェル> <読む元>: 種と同じ形（env -i の HOME・USER・LOGNAME・SHELL・PATH）のシェルに台本を読ませ、環境を NUL 区切りで出す
pread() { env -i HOME=/home/x USER=x LOGNAME=x SHELL=/bin/bash PATH=/usr/bin:/bin ANDON_ENV_SOURCE="$2" "$1" -c '. "$0"; env -0' "$prof"; }
declare -A pe=()
while IFS= read -r -d '' kv; do pe[${kv%%=*}]=${kv#*=}; done < <(pread bash "$ptmp/environ")
pfail=0
for kv in 'PATH=/opt/a/bin:/usr/bin:/bin' 'CLAUDE_CONFIG_DIR=/h/.claude' 'TZ=Asia/Tokyo' 'SP=a b  c' 'DOL=$HOME/x`id`' $'NL=one\ntwo=three' \
  'HOME=/home/x' 'USER=x' 'LOGNAME=x'; do
  k=${kv%%=*}
  if [ "${pe[$k]-<無い>}" != "${kv#*=}" ]; then echo "FAIL sshd-env: $prof を読んだシェルの $k が「${pe[$k]-<無い>}」（「${kv#*=}」でない）" >&2; pfail=1; fi
done
for k in TERM HOSTNAME two bad-name 1ST NOEQ; do
  if [ -n "${pe[$k]+x}" ]; then echo "FAIL sshd-env: $prof が戻さない $k を戻した（${pe[$k]}）" >&2; pfail=1; fi
done
if [ "${pe[SHLVL]-}" = 9 ] || [ "${pe[PWD]-}" = /wrong ]; then echo "FAIL sshd-env: $prof がシェルに固有の SHLVL・PWD を戻した" >&2; pfail=1; fi
# 読めない元は何も足さず、台本は落ちない。bash でないシェル（sh -l）は読まない（NUL で区切って読めない）
out=$(pread bash "$ptmp/none" | tr '\0' '\n') || { echo "FAIL sshd-env: 読めない元で $prof を読んだシェルが落ちた" >&2; pfail=1; }
if grep -q '^CLAUDE_CONFIG_DIR=' <<<"$out"; then echo "FAIL sshd-env: 読めない元で $prof が変数を足した" >&2; pfail=1; fi
if command -v dash >/dev/null; then
  out=$(pread dash "$ptmp/environ" | tr '\0' '\n') || { echo "FAIL sshd-env: dash で $prof を読んだシェルが落ちた" >&2; pfail=1; }
  if grep -q '^CLAUDE_CONFIG_DIR=' <<<"$out"; then echo "FAIL sshd-env: bash でないシェルで $prof が変数を足した" >&2; pfail=1; fi
fi
# 呼び手が渡した値は上書きしない（Codex は毎回の command を bash -lc で打ち、PATH の先頭に自分の置き場を置く）。PATH は無い置き場だけを前に足す
out=$(env -i HOME=/home/x USER=x SHELL=/bin/bash PATH=/codex/arg0:/usr/bin:/bin:/opt/a/bin CLAUDE_CONFIG_DIR=/iso ANDON_ENV_SOURCE="$ptmp/environ" \
  bash -c '. "$0"; printf "%s|%s|%s\n" "$PATH" "$CLAUDE_CONFIG_DIR" "$TZ"' "$prof") ||
  { echo "FAIL sshd-env: 呼び手の値のあるシェルで $prof を読んで落ちた" >&2; pfail=1; }
if [ "$out" != '/codex/arg0:/usr/bin:/bin:/opt/a/bin|/iso|Asia/Tokyo' ]; then
  echo "FAIL sshd-env: $prof が呼び手の値を上書きした（PATH|CLAUDE_CONFIG_DIR|TZ が「$out」）" >&2; pfail=1
fi
# 本番で読む元は PID 1 の環境（コンテナの環境）。検査は元を差し替えて読むので、既定の元を字面で照らす
if [ "$(grep -c '"${ANDON_ENV_SOURCE:-/proc/1/environ}"' "$prof")" != 2 ] || grep -q '/proc/[^1]' "$prof"; then
  echo "FAIL sshd-env: $prof の読む元の既定が /proc/1/environ でない" >&2; pfail=1
fi
[ "$pfail" = 0 ] || exit 1
echo "ok   sshd-env: $prof はログインのシェルに PID 1 の環境のうち無い変数を足す（呼び手の値は上書きせず、PATH は無い置き場だけを前に足す。土台とシェルに固有の変数・名前でないものは足さない。読めない元と bash でないシェルでは何もしない）"
