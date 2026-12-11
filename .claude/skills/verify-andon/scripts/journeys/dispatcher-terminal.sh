#!/usr/bin/env bash
# dispatcher の端末（features/dispatcher-terminal.md）。切り離したセルの repo で、本物の andon を偽の hc の端末として動かす。
# dt-arm: 常駐の andon dispatcher run を script の端末（pty）の中で起動し、端末に書いた再開の合図（OSC 7577）を読む。
# dt-resume-wait: 担当の Stop フック（andon issue stop-check）を打ち、偽の hc get dispatcher の前に出ているもので、
#   dispatcher の端末を片付けるか（偽の hc に keep・kill・rm・run が届くか）を見る。本物の dispatcher と herdr-core には触れない。
set -uo pipefail
. "$(dirname "$0")/../sandbox.sh"

export ANDON_WORKSPACE=$tmp/ws
mkdir -p "$ANDON_WORKSPACE/projects"
token=verify-token-$run
command -v script >/dev/null || { echo "FAIL script（util-linux）が無いので、端末の中で dispatcher を起動できない"; exit 1; }

# arm <説明> <端末のラベル role の値> <鍵> <dispatcher run の引数…>: script の pty の中で dispatcher を起動し、
# 自分の端末を引く hc get td が届くか、--once で終わるまで待って止める。端末に書いたものは $tmp/tty.log、pid は $tmp/pid
arm() {
  local what=$1 role=$2 key=$3; shift 3
  echo "{\"state\":\"live\",\"labels\":{\"role\":\"$role\"}}" >"$tmp/hc/td.json"
  : >"$tmp/hc.calls"; rm -f "$tmp/tty.log" "$tmp/pid"
  echo "-- $what"
  echo "\$ script -qfec 'exec $andon dispatcher run $*' （HC_TERMINAL_ID=td・OSC7577_TOKEN=${key:-（空）}）"
  HC_TERMINAL_ID=td OSC7577_TOKEN=$key DT_ANDON=$andon DT_PID=$tmp/pid \
    script -qfec 'echo $$ >"$DT_PID"; exec "$DT_ANDON" dispatcher run '"$*" "$tmp/tty.log" </dev/null >/dev/null 2>&1 &
  local sp=$! i
  for i in $(seq 1 100); do
    kill -0 "$sp" 2>/dev/null || break
    grep -q '^hc get td --json' "$tmp/hc.calls" 2>/dev/null && { sleep 1; break; }
    sleep 0.1
  done
  [ -s "$tmp/pid" ] && kill "$(cat "$tmp/pid")" 2>/dev/null
  wait "$sp" 2>/dev/null
  echo "  pid $(cat "$tmp/pid" 2>/dev/null)・端末に書いた合図 $(grep -c $'\x1b]7577;' "$tmp/tty.log" 2>/dev/null) 件"
  sed 's/^/  | /' "$tmp/hc.calls"
}

# 合図を1つ読み、本体の欄と署名を確かめる。違えば理由を1行出して 1
check_signal() {
  local body pid want_pid=$1 mac sum argv cwd
  body=$(LC_ALL=C sed -n $'s/.*\x1b]7577;\\([^\a]*\\)\a.*/\\1/p' "$tmp/tty.log" | sed -n 1p)
  [ -n "$body" ] || { echo "合図が無い"; return 1; }
  echo "  合図の本体: $body"
  mac=${body##*:mac=}
  sum=$(printf '%s:%s' "${body%:mac=*}" "$token" | sha256sum | cut -d' ' -f1)
  [ "$mac" = "$sum" ] || { echo "署名が、本体と鍵の SHA-256（$sum）と合わない"; return 1; }
  pid=$(sed -n 's/^pid=\([0-9]*\):.*/\1/p' <<<"$body")
  [ "$pid" = "$want_pid" ] || { echo "pid が $pid で、dispatcher の pid $want_pid でない"; return 1; }
  argv=$(sed -n 's/.*:argv=\([^:]*\):.*/\1/p' <<<"$body" | tr ',' '\n' | while read -r w; do printf '%s ' "$(base64 -d <<<"$w")"; done)
  [ "$argv" = "$andon dispatcher run " ] || { echo "command が「$argv」で、「$andon dispatcher run」でない"; return 1; }
  cwd=$(base64 -d <<<"$(sed -n 's/.*:cwd=\([^:]*\):.*/\1/p' <<<"$body")")
  [ "$cwd" = "$ANDON_WORKSPACE" ] || { echo "作業フォルダが $cwd で、セルの repo でない"; return 1; }
  return 0
}

# dt-arm: role=dispatcher の端末の常駐の回は、自分の pid で <andon> dispatcher run の合図を、鍵で署名して出す
arm "dt-arm: role=dispatcher の端末で常駐の dispatcher を起動する" dispatcher "$token"
if why=$(check_signal "$(cat "$tmp/pid" 2>/dev/null)"); then
  ok "dt-arm: role=dispatcher の端末の常駐の dispatcher は、自分の pid で $andon dispatcher run（作業フォルダはセルの repo）の合図を、鍵で署名して端末に書く"
else
  fail "dt-arm: role=dispatcher の端末で合図が正しくない: $why"
fi
# 出さない回: --once・ほかの役のラベルの端末・鍵の無い端末
arm "dt-arm: --once の回" dispatcher "$token" --once
once=$(grep -c $'\x1b]7577;' "$tmp/tty.log" 2>/dev/null)
arm "dt-arm: role=chief-of-staff の端末で常駐の dispatcher を起動する" chief-of-staff "$token"
other=$(grep -c $'\x1b]7577;' "$tmp/tty.log" 2>/dev/null)
oget=$(grep -c '^hc get td --json' "$tmp/hc.calls")
[ "${once:-x}" = 0 ] && [ "${other:-x}" = 0 ] && [ "$oget" -ge 1 ] \
  && ok "dt-arm: --once の回と、ラベルが role=dispatcher でない端末の回は、合図を書かない" \
  || fail "dt-arm: 出さない回に合図を書いたか、端末のラベルを読んでいない（--once ${once:-読めない} 件・別の役 ${other:-読めない} 件・hc get td $oget 回）"

# dt-resume-wait: 担当の Stop フックは、dispatcher の端末の前に再開の途中のもの（引数つきのシェル・再開の helper）が出ていれば、
# 始まって 30 秒を過ぎるまで片付けない。過ぎていれば片付けて起動し直す。引数の無いシェルはすぐ片付ける
echo '{"labels":{"issue":"VC-0001"}}' >"$tmp/hc/tw.json"
sleep 300 &
young=$!
old=1
read -r up _ </proc/uptime
st=$(sed 's/.*) //' /proc/1/stat | cut -d' ' -f20)
[ $(( ${up%.*} - st / 100 )) -gt 60 ] || old=
shell='{"name":"bash","pid":PID,"argv":["/bin/bash","-lic","exec \"$1\" __resume \"$2\" --first","/bin/bash","/h/herdr-core","/s/resume-1-ab.json"]}'
helper='{"name":"herdr-core","pid":PID,"argv":["/h/herdr-core","__resume","/s/resume-1-ab.json","--first"]}'
bare='{"name":"bash","pid":PID,"argv":["/bin/bash"]}'
hook() {
  local what=$1 fg=${2//PID/$3}
  echo "{\"address\":\"t1\",\"state\":\"live\",\"argv\":[\"/bin/bash\"],\"labels\":{\"role\":\"dispatcher\"},\"foreground\":$fg}" >"$tmp/hc/dispatcher.json"
  : >"$tmp/hc.calls"
  step "$what" env -C "$ANDON_WORKSPACE" HC_TERMINAL_ID=tw "$andon" issue stop-check </dev/null
  sed 's/^/  | /' "$tmp/hc.calls"
}
touched() { grep -qE '^hc (keep|kill|rm|run) ' "$tmp/hc.calls"; }
restarted() {
  [ "$(grep -E '^hc (keep|kill|rm|run) ' "$tmp/hc.calls" | cut -d' ' -f2-3 | tr '\n' ' ')" = "keep t1 kill t1 rm t1 run --bg " ]
}
rw=0
for f in shell helper; do
  hook "dt-resume-wait: 始まって間もない再開の途中（$f）" "${!f}" "$young"
  if touched || grep -q 'dispatcher' "$tmp/step.out"; then
    fail "dt-resume-wait: 始まって間もない再開の途中（$f）を片付けたか、フックが行を出した"; rw=1
  fi
done
[ "$rw" = 0 ] && ok "dt-resume-wait: 前に引数つきのシェルか再開の helper が出ていて、始まって 30 秒以内なら、フックは dispatcher の端末を片付けず、行も出さない"
if [ -n "$old" ]; then
  hook "dt-resume-wait: 始まって 30 秒を過ぎた再開の途中（helper。pid 1 の古いプロセス）" "$helper" 1
  restarted && grep -q '再開が止まっていた' "$tmp/step.out" \
    && ok "dt-resume-wait: 始まって 30 秒を過ぎた再開の途中は、止まった再開として keep --off・kill・rm で片付けて起動し直す" \
    || fail "dt-resume-wait: 30 秒を過ぎた再開の途中を片付けて起動し直さない"
else
  echo "note dt-resume-wait: pid 1 が始まって 60 秒以内なので、30 秒を過ぎた再開の場合は確かめていない"
fi
hook "dt-resume-wait: 引数の無いシェル" "$bare" "$young"
restarted && grep -q 'シェルに替わっていた' "$tmp/step.out" \
  && ok "dt-resume-wait: 前が引数の無いシェルなら、今までどおり待たずに片付けて起動し直す" \
  || fail "dt-resume-wait: 引数の無いシェルを片付けて起動し直さない"
kill "$young" 2>/dev/null
wait "$young" 2>/dev/null

[ "$fails" = 0 ]
