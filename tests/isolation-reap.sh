#!/usr/bin/env bash
# tests/isolation を回し終えたとき、その回の一時の置き場を持つプロセスが残らないこと（tests/isolation の片付け）。
# 出来事: 親が init に替わった tests/isolation の写しが、消えた置き場を見ながら 1 秒の sleep を回し続けて、何時間も残った。
# この repo の tests/isolation を偽の repo（tests/isolation と偽の tests/lib/run-tests.sh だけ）に置き、偽の mise・go・kanban で2回回す。
#   - 終わりまで回す回: 偽の go test が裏にプロセスを残す（置き場を cmdline に持つ 1 秒の sleep の loop・作業フォルダだけが置き場の中の
#     sleep・環境の値だけが置き場を指す sleep・TERM を無視する loop）。終わったあと、どれも残らないことを見る。
#   - 検査を回す段の途中で tests/isolation に TERM を送る回（親の検査の片付けや hc で止めた形）: 前台の子（偽の run-tests.sh の loop）と
#     裏のプロセスが残らないことを見る。
# 残ったかは、その回の一時の置き場を cmdline・作業フォルダ・環境の値に持つプロセスを /proc から探して見る。
# 置き場の外のプロセス（この検査が先に起動した loop）は止めないことと、止めたものを stderr に出すことも見る。
# 直しを戻すと残ったプロセスが無限に回るので、この検査の片付けが、この検査の一時の置き場の下のプロセスだけを止める。
set -euo pipefail
cd "$(dirname "$0")/.."
fail=0
ok() { echo "ok   $1"; }
ng() { echo "FAIL $1"; fail=1; }
tmp=$(mktemp -d)
export HOME=$tmp/home
mkdir -p "$HOME"
. tests/lib/isolate.sh

# held <置き場>: 置き場を cmdline・作業フォルダ・環境の値に持つプロセス（この検査そのものを除く）を held に入れ、held_desc に説明を入れる。
# 子のシェルを作らずに探す（子のシェルはこの検査と同じ環境を持つ）
held=()
held_desc=''
held_scan() {
  local d=$1 p s w hit
  held=() held_desc=''
  for p in /proc/[0-9]*; do
    p=${p#/proc/}
    [ "$p" != "$$" ] || continue
    local -a args=() envs=()
    mapfile -d '' -t args 2>/dev/null <"/proc/$p/cmdline" || continue
    [ "${#args[@]}" -gt 0 ] || continue
    mapfile -d '' -t envs 2>/dev/null <"/proc/$p/environ" || envs=()
    w=$(readlink "/proc/$p/cwd" 2>/dev/null || true)
    hit=''
    for s in "${args[@]}" "${envs[@]}" "$w"; do
      [[ "$s" == *"$d"/* || "$s" == *"$d" ]] && { hit=1; break; }
    done
    [ -z "$hit" ] && continue
    held+=("$p")
    held_desc+=" [pid $p: ${args[*]:0:4} cwd=$w]"
  done
}
cleanup() {
  local i
  for i in $(seq 50); do
    held_scan "$tmp"
    [ "${#held[@]}" -gt 0 ] || break
    if [ "$i" -le 20 ]; then kill -TERM "${held[@]}" 2>/dev/null || true; else kill -KILL "${held[@]}" 2>/dev/null || true; fi
    sleep 0.1
  done
  rm -rf "$tmp"
}
trap cleanup EXIT

iso=$tmp/iso
isrc=$iso/src
mkdir -p "$iso/bin" "$isrc/tests/lib"
cp tests/isolation "$isrc/tests/isolation"
cat >"$isrc/tests/lib/run-tests.sh" <<'EOF'
#!/usr/bin/env bash
[ "${ISO_MODE:-}" = term ] || exit 0
: >"$ISO_STATE/testing"
while :; do sleep 1; done
EOF
git -C "$isrc" init -q
git -C "$isrc" add -A
git -C "$isrc" -c user.name=t -c user.email=t@example.com commit -qm base
# 偽の go test は、その回の一時の置き場を控えてから、裏にプロセスを残して先に終わる
cat >"$iso/bin/go" <<'EOF'
#!/usr/bin/env bash
case "$1" in
  env) echo /nonexistent ;;
  test)
    printf '%s\n' "${PWD%/ws/.ghq/example.com/owner/andon}" >"$ISO_STATE/run"
    [ "${ISO_MODE:-}" = term ] && exit 0
    bash -c 'while :; do sleep 1; done' "$PWD/tests/leak-loop" </dev/null >/dev/null 2>&1 &
    bash -c 'exec sleep 300' </dev/null >/dev/null 2>&1 &
    (cd / && exec sleep 301 </dev/null >/dev/null 2>&1) &
    bash -c 'trap "" TERM; while :; do sleep 1; done' "$PWD/tests/stubborn" </dev/null >/dev/null 2>&1 &
    : >"$ISO_STATE/leaked" ;;
esac
EOF
printf '#!/usr/bin/env bash\n[ "$1 $2" = "which go" ] || exit 1\necho "$(dirname "$0")/go"\n' >"$iso/bin/mise"
printf '#!/usr/bin/env bash\nexit 0\n' >"$iso/bin/kanban"
chmod +x "$iso/bin/go" "$iso/bin/mise" "$iso/bin/kanban"

# 置き場の外のプロセス。tests/isolation の片付けはこれを止めない
mkdir -p "$tmp/outside"
bash -c 'while :; do sleep 1; done' "$tmp/outside/control" </dev/null >/dev/null 2>&1 &
control=$!

# 自分の確かめ: 探し方が置き場の外のプロセスを見つけ、置き場の名前の頭だけが同じものには当たらない
held_scan "$tmp/outside"
if [[ " ${held[*]} " == *" $control "* ]]; then
  ok "探し方は、置き場を cmdline に持つプロセス（この検査の loop）を見つける"
else
  ng "探し方が、置き場を cmdline に持つプロセス（この検査の loop。pid $control）を見つけない:$held_desc"
fi
held_scan "$tmp/outsid"
if [ "${#held[@]}" = 0 ]; then
  ok "探し方は、置き場の名前の頭だけが同じプロセスには当たらない"
else
  ng "探し方が、置き場の名前の頭だけが同じプロセスに当たる:$held_desc"
fi

for mode in end term; do
  st=$iso/state-$mode td=$iso/tmp-$mode
  mkdir -p "$st" "$td"
  ISO_MODE=$mode ISO_STATE=$st PATH="$iso/bin:$PATH" TMPDIR=$td bash "$isrc/tests/isolation" >"$st/log" 2>&1 &
  ipid=$!
  if [ "$mode" = term ]; then
    for i in $(seq 300); do
      if [ -e "$st/testing" ] || ! kill -0 "$ipid" 2>/dev/null; then break; fi
      sleep 0.1
    done
    if [ ! -e "$st/testing" ]; then
      wait "$ipid" 2>/dev/null || true
      if grep -q 'atime が動かない' "$st/log"; then
        echo "skip tests/isolation に TERM を送った回（atime が動かない置き場で、検査を回す段まで来ない）"
      else
        ng "tests/isolation が検査を回す段まで来ない: $(cat "$st/log")"
      fi
      continue
    fi
    kill -TERM "$ipid"
  fi
  rc=0
  for i in $(seq 300); do kill -0 "$ipid" 2>/dev/null || break; sleep 0.1; done
  if kill -0 "$ipid" 2>/dev/null; then
    ng "tests/isolation（$mode の回）が 30 秒で終わらない: $(cat "$st/log")"
    kill -KILL "$ipid" 2>/dev/null || true
  fi
  wait "$ipid" || rc=$?
  if [ "$mode" = end ] && grep -q 'atime が動かない' "$st/log"; then
    echo "skip tests/isolation を終わりまで回す回（atime が動かない置き場で、検査を回す段まで来ない）"
    continue
  fi
  run=$(cat "$st/run" 2>/dev/null || true)
  case "$run" in
    "$td"/tmp.*) ;;
    *) ng "偽の go test がその回の一時の置き場を控えない（$mode の回。控え: $run）: $(cat "$st/log")"; continue ;;
  esac
  if [ "$mode" = end ]; then
    if [ "$rc" = 0 ] && [ -e "$st/leaked" ] && grep -qxF 'ok   番兵のファイルは読まれなかった' "$st/log"; then
      ok "tests/isolation は、裏にプロセスを残す検査を終わりまで回して 0 で終わる"
    else
      ng "tests/isolation が、裏にプロセスを残す検査を終わりまで回して 0 で終わらない（exit $rc）: $(cat "$st/log")"
    fi
    what="終わりまで回したあと（裏に残したのは、置き場を cmdline に持つ 1 秒の sleep の loop・作業フォルダだけが置き場の中・環境の値だけが置き場を指す・TERM を無視する loop）"
  else
    if [ "$rc" != 0 ]; then
      ok "tests/isolation は、検査を回す段の途中で TERM を受けると 0 でなく終わる（exit $rc）"
    else
      ng "tests/isolation が、検査を回す段の途中で TERM を受けたのに 0 で終わる: $(cat "$st/log")"
    fi
    what="検査を回す段の途中で TERM を受けたあと（前台の子は 1 秒の sleep の loop）"
  fi
  held_scan "$run"
  if [ "${#held[@]}" = 0 ]; then
    ok "tests/isolation を$what、その回の一時の置き場を持つプロセスは残らない"
  else
    ng "tests/isolation を$what、その回の一時の置き場を持つプロセスが残った:$held_desc"
  fi
  if grep -qF '片付け: この回の一時の置き場を持つプロセスが残っていたので止める: pid ' "$st/log"; then
    ok "tests/isolation は、止めたプロセスを1行ずつ出す（$mode の回）"
  else
    ng "tests/isolation が、止めたプロセスを出さない（$mode の回）: $(cat "$st/log")"
  fi
  if [ -e "$run" ]; then
    ng "tests/isolation（$mode の回）が一時の置き場を残した: $run"
  else
    ok "tests/isolation は、プロセスを止めたあとで一時の置き場を片付ける（$mode の回）"
  fi
done
if kill -0 "$control" 2>/dev/null; then
  ok "tests/isolation の片付けは、置き場の外のプロセス（この検査の loop）を止めない"
else
  ng "tests/isolation の片付けが、置き場の外のプロセス（この検査の loop）を止めた"
fi

exit "$fail"
