#!/usr/bin/env bash
# tests/isolation を回し終えたとき、その回の一時の置き場を持つプロセスが残らないこと（tests/isolation の片付け）。
# 出来事: 親が init に替わった tests/isolation の写しが、消えた置き場を見ながら 1 秒の sleep を回し続けて、何時間も残った。
# この repo の tests/isolation を偽の repo（tests/isolation と偽の tests/lib/run-tests.sh だけ）に置き、偽の mise・go・kanban で2回回す。
#   - 終わりまで回す回: 偽の go test が裏にプロセスを残す（cmdline だけが置き場を持つ 1 秒の sleep の loop・作業フォルダだけが置き場の
#     中の sleep・環境の値だけが置き場を指す sleep・TERM を無視する loop。探し方の1つずつでしか見つからないように分ける）。
#     終わったあと、どれも残らないことを見る。置き場のすぐ外のプロセス（名前の頭だけが同じ置き場・同じ TMPDIR の下の兄弟の置き場・
#     置き場の親を作業フォルダか環境の値に持つもの）を止めないことも見る。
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
    if [ "${ISO_MODE:-}" = stuck ]; then
      # 止められないプロセスを偽の /proc に置く。PID は pid_max（最大 4194304）を超えるので、本物のプロセスには当たらない。
      # 環境の値だけがその回の置き場を指す。cmdline は、4194305 では開けず（無い）、4194306 では読んでも空（ファイルでない）
      for p in 4194305 4194306; do
        f=$ISO_STATE/proc/$p
        mkdir -p "$f"
        printf 'TMPDIR=%s\0' "$PWD/tests/.task-tmp" >"$f/environ"
        printf '%s (stuck x) S 1 1 1 0 -1 0 0 0 0 0 0 0 0 0 20 0 1 0 12345 0 0\n' "$p" >"$f/stat"
        ln -s / "$f/cwd"
      done
      mkdir "$ISO_STATE/proc/4194306/cmdline"
      exit 0
    fi
    # 1つの探し方でしか見つからないように分ける（環境を空にする・作業フォルダを / にする）
    # cmdline だけが置き場を持つ: 出来事の形の 1 秒の sleep の loop
    env -i "$BASH" -c 'cd / && while :; do sleep 1; done' "$PWD/tests/leak-loop" </dev/null >/dev/null 2>&1 &
    # 作業フォルダだけが置き場の中
    env -i "$(command -v sleep)" 300 </dev/null >/dev/null 2>&1 &
    # 環境の値だけが置き場を指す
    (cd / && exec sleep 301 </dev/null >/dev/null 2>&1) &
    # TERM を無視する
    bash -c 'trap "" TERM; while :; do sleep 1; done' "$PWD/tests/stubborn" </dev/null >/dev/null 2>&1 &
    : >"$ISO_STATE/leaked"
    # 検査が置き場の外の見張りを起動するまで待つ
    for i in $(seq 300); do
      if [ -e "$ISO_STATE/go-on" ]; then break; fi
      sleep 0.1
    done ;;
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

# 探してから信号を送るまでに PID が別のプロセスに使い回された形: tests/isolation の片付けの関数（「reap: ここから」から「ここまで」）を
# 読み、探したときに控えた起動の時刻が今のプロセスと違えば送らず、同じなら送ることを見る
reapdefs=$(sed -n '/^# reap: ここから/,/^# reap: ここまで/p' tests/isolation)
if grep -q '^reap_signal()' <<<"$reapdefs" && grep -q '^reap_started()' <<<"$reapdefs"; then
  eval "$reapdefs"
  bash -c 'while :; do sleep 1; done' "$tmp/outside/victim" </dev/null >/dev/null 2>&1 &
  victim=$!
  reap_started "$victim"
  started=$REPLY
  if [[ "$started" =~ ^[0123456789]+$ ]]; then
    reap_hits=("$victim")
    reap_start=([$victim]=$((started + 1)))
    reap_signal TERM
    sleep 0.3
    if kill -0 "$victim" 2>/dev/null; then
      ok "片付けは、探したときと起動の時刻が違うプロセス（PID が使い回された形）に信号を送らない"
    else
      ng "片付けが、探したときと起動の時刻が違うプロセス（PID が使い回された形）に信号を送った"
    fi
    reap_start=([$victim]=$started)
    reap_signal TERM
    for i in $(seq 30); do
      if ! kill -0 "$victim" 2>/dev/null; then break; fi
      sleep 0.1
    done
    if kill -0 "$victim" 2>/dev/null; then
      ng "片付けが、探したときと起動の時刻が同じプロセスに信号を送らない（確かめの前提が崩れた）"
    else
      ok "片付けは、探したときと起動の時刻が同じプロセスには信号を送る"
    fi
    # pidfd を使えないとき（python3 が無いか pidfd を持たない形を、落ちる偽の python3 で作る）は、数の PID に送らず、理由を1度出す
    mkdir -p "$tmp/nopy"
    printf '#!/usr/bin/env bash\nexit 1\n' >"$tmp/nopy/python3"
    chmod +x "$tmp/nopy/python3"
    bash -c 'while :; do sleep 1; done' "$tmp/outside/victim2" </dev/null >/dev/null 2>&1 &
    victim2=$!
    reap_started "$victim2"
    reap_hits=("$victim2")
    reap_start=([$victim2]=$REPLY)
    reap_nopidfd=''
    why=$( { PATH="$tmp/nopy:$PATH" reap_signal TERM; PATH="$tmp/nopy:$PATH" reap_signal TERM; } 2>&1 >/dev/null)
    sleep 0.3
    if kill -0 "$victim2" 2>/dev/null && [ "$(grep -c 'pidfd' <<<"$why")" = 1 ]; then
      ok "片付けは、pidfd を使えなければ数の PID に信号を送らず、理由を1度だけ出す"
    else
      ng "片付けが、pidfd を使えないのに信号を送ったか、理由を1度だけ出さない（出力: $why）"
    fi
  else
    ng "片付けの関数 reap_started が起動の時刻を読めない（$started）"
  fi
  # 信号を送る関数に、数の PID へ kill を打つ道が無い（照らしてから送るまでに PID が使い回されると、別のプロセスに届く）
  numkill='(^|[;&|({[:space:]])kill[[:space:]]'
  sigbody=$(declare -f reap_signal)
  if [[ "kill -TERM 1" =~ $numkill ]] && [[ "x; kill \"-\$1\" \"\$p\"" =~ $numkill ]]; then
    if [ -n "$sigbody" ] && ! [[ "$sigbody" =~ $numkill ]]; then
      ok "片付けの信号を送る関数（reap_signal）に、数の PID へ kill を打つ道が無い"
    else
      ng "片付けの信号を送る関数（reap_signal）が、数の PID へ kill を打つ: $sigbody"
    fi
  else
    ng "数の PID へ kill を打つ道を照らす式が、kill の行に当たらない（確かめが何も見ていない）"
  fi
else
  ng "tests/isolation に片付けの関数（reap: ここから〜ここまで の間の reap_started・reap_signal）が無い"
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
  else
    # 偽の go test が裏にプロセスを残したら、その回の置き場のすぐ外に見張りを起動してから先へ進ませる:
    # 名前の頭だけが同じ置き場・同じ TMPDIR の下の兄弟の置き場・置き場の親を作業フォルダか環境の値に持つもの
    for i in $(seq 300); do
      if [ -e "$st/leaked" ] || ! kill -0 "$ipid" 2>/dev/null; then break; fi
      sleep 0.1
    done
    near=()
    run=$(cat "$st/run" 2>/dev/null || true)
    if [ -e "$st/leaked" ] && [ -n "$run" ]; then
      bash -c 'while :; do sleep 1; done' "${run}x" </dev/null >/dev/null 2>&1 &
      near+=("$!:名前の頭だけが同じ置き場（${run##*/}x）を cmdline に持つ")
      bash -c 'while :; do sleep 1; done' "$td/tmp.sibling/x" </dev/null >/dev/null 2>&1 &
      near+=("$!:同じ TMPDIR の下の兄弟の置き場を cmdline に持つ")
      (cd "$td" && exec bash -c 'while :; do sleep 1; done' </dev/null >/dev/null 2>&1) &
      near+=("$!:置き場の親（TMPDIR）を作業フォルダに持つ")
      env NEAR="$td" bash -c 'while :; do sleep 1; done' </dev/null >/dev/null 2>&1 &
      near+=("$!:置き場の親（TMPDIR）を環境の値に持つ")
    fi
    : >"$st/go-on"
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
    what="終わりまで回したあと（裏に残したのは、cmdline だけが置き場を持つ 1 秒の sleep の loop・作業フォルダだけが置き場の中・環境の値だけが置き場を指す・TERM を無視する loop）"
    if [ "${#near[@]}" = 4 ]; then
      for c in "${near[@]}"; do
        if kill -0 "${c%%:*}" 2>/dev/null; then
          ok "tests/isolation の片付けは、置き場のすぐ外のプロセスを止めない: ${c#*:}"
        else
          ng "tests/isolation の片付けが、置き場のすぐ外のプロセスを止めた: ${c#*:}"
        fi
      done
    else
      ng "置き場のすぐ外の見張りを起動できない（偽の go test が裏にプロセスを残さないか、置き場を控えない）: $(cat "$st/log")"
    fi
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

# 止められないプロセスが残る回: 偽の /proc（ISOLATION_REAP_PROC）に、cmdline を読めず環境の値だけがその回の置き場を指す、
# 止められない PID を置く。片付けは cmdline を読めなくても環境の値で見つけ、10 秒で諦めて FAIL を出し、検査が通っていても 0 で終わらない
st=$iso/state-stuck td=$iso/tmp-stuck
mkdir -p "$st" "$td"
rc=0
ISO_MODE=stuck ISO_STATE=$st ISOLATION_REAP_PROC=$st/proc PATH="$iso/bin:$PATH" TMPDIR=$td bash "$isrc/tests/isolation" >"$st/log" 2>&1 || rc=$?
run=$(cat "$st/run" 2>/dev/null || true)
if grep -q 'atime が動かない' "$st/log"; then
  echo "skip 止められないプロセスが残る回（atime が動かない置き場で、検査を回す段まで来ない）"
elif [ ! -d "$st/proc/4194306/cmdline" ] || [ ! -f "$st/proc/4194305/environ" ] || [ -e "$st/proc/4194305/cmdline" ]; then
  ng "偽の go test が止められないプロセスを偽の /proc に置かない: $(cat "$st/log")"
else
  if grep -qxF 'ok   番兵のファイルは読まれなかった' "$st/log" && [ "$rc" != 0 ]; then
    ok "tests/isolation は、検査が通っても止められないプロセスが残れば 0 で終わらない（exit $rc）"
  else
    ng "tests/isolation が、止められないプロセスが残ったのに 0 で終わるか、検査を回し終えない（exit $rc）: $(cat "$st/log")"
  fi
  for c in "4194305:開けない" "4194306:読んでも空の"; do
    if grep -qF "片付け: この回の一時の置き場を持つプロセスが残っていたので止める: pid ${c%%:*}" "$st/log"; then
      ok "片付けは、cmdline を${c#*:}プロセスも、環境の値がその回の置き場を指せば見つける"
    else
      ng "片付けが、cmdline を${c#*:}プロセスを、環境の値がその回の置き場を指しても見つけない: $(cat "$st/log")"
    fi
  done
  if grep -qxF 'FAIL 片付け: この回の一時の置き場を持つプロセスを10秒で止められなかった: 4194305 4194306' "$st/log"; then
    ok "片付けは、止められないプロセスを 10 秒で諦めて FAIL の行に出す"
  else
    ng "片付けが、止められないプロセスを FAIL の行に出さない: $(cat "$st/log")"
  fi
  if [ -n "$run" ] && [ ! -e "$run" ]; then
    ok "片付けは、止められないプロセスが残っても一時の置き場を消す"
  else
    ng "片付けが、止められないプロセスが残ったときに一時の置き場を消さない（控え: $run）"
  fi
fi

exit "$fail"
