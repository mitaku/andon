#!/usr/bin/env bash
# dispatcher の端末（features/dispatcher-terminal.md）。切り離したセルの repo で、本物の andon を偽の hc の端末として動かす。
# dt-arm: 常駐の andon dispatcher run を script の端末（pty）の中で起動し、端末に書いた再開の合図（OSC 7577）を読む。
# dt-resume-wait: 担当の Stop フック（andon issue stop-check）を打ち、偽の hc get dispatcher の前に出ているもので、
#   dispatcher の端末を片付けるか（偽の hc に keep・kill・rm・run が届くか）を見る。本物の dispatcher と herdr-core には触れない。
set -uo pipefail
. "$(dirname "$0")/../sandbox.sh"

export ANDON_WORKSPACE=$tmp/ws
mkdir -p "$ANDON_WORKSPACE/projects"
key=verify-key-$run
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
  sum=$(printf '%s:%s' "${body%:mac=*}" "$key" | sha256sum | cut -d' ' -f1)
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
arm "dt-arm: role=dispatcher の端末で常駐の dispatcher を起動する" dispatcher "$key"
if why=$(check_signal "$(cat "$tmp/pid" 2>/dev/null)"); then
  ok "dt-arm: role=dispatcher の端末の常駐の dispatcher は、自分の pid で $andon dispatcher run（作業フォルダはセルの repo）の合図を、鍵で署名して端末に書く"
else
  fail "dt-arm: role=dispatcher の端末で合図が正しくない: $why"
fi
# 出さない回: --once・ほかの役のラベルの端末・鍵の無い端末
arm "dt-arm: --once の回" dispatcher "$key" --once
once=$(grep -c $'\x1b]7577;' "$tmp/tty.log" 2>/dev/null)
arm "dt-arm: role=chief-of-staff の端末で常駐の dispatcher を起動する" chief-of-staff "$key"
other=$(grep -c $'\x1b]7577;' "$tmp/tty.log" 2>/dev/null)
oget=$(grep -c '^hc get td --json' "$tmp/hc.calls")
[ "${once:-x}" = 0 ] && [ "${other:-x}" = 0 ] && [ "$oget" -ge 1 ] \
  && ok "dt-arm: --once の回と、ラベルが role=dispatcher でない端末の回は、合図を書かない" \
  || fail "dt-arm: 出さない回に合図を書いたか、端末のラベルを読んでいない（--once ${once:-読めない} 件・別の役 ${other:-読めない} 件・hc get td $oget 回）"

# 出さない回（続き）: 鍵が無い・hc の端末の外は、端末のラベルも読まない。読む口が無いので、起動して 2 秒たっても合図が無いことを見る
quiet() {
  local what=$1; shift
  : >"$tmp/hc.calls"; rm -f "$tmp/tty.log" "$tmp/pid"
  echo "-- $what"
  env "$@" DT_ANDON="$andon" DT_PID="$tmp/pid" \
    script -qfec 'echo $$ >"$DT_PID"; exec "$DT_ANDON" dispatcher run' "$tmp/tty.log" </dev/null >/dev/null 2>&1 &
  local sp=$!
  sleep 2
  [ -s "$tmp/pid" ] && kill "$(cat "$tmp/pid")" 2>/dev/null
  wait "$sp" 2>/dev/null
  echo "  端末に書いた合図 $(grep -c $'\x1b]7577;' "$tmp/tty.log" 2>/dev/null) 件・hc get td $(grep -c '^hc get td' "$tmp/hc.calls") 回"
}
echo '{"state":"live","labels":{"role":"dispatcher"}}' >"$tmp/hc/td.json"
quiet "dt-arm: 鍵の無い端末（herdr-core が古い）" HC_TERMINAL_ID=td OSC7577_TOKEN=
nokey=$(grep -c $'\x1b]7577;' "$tmp/tty.log" 2>/dev/null); nokeyget=$(grep -c '^hc get td' "$tmp/hc.calls")
quiet "dt-arm: hc の端末の外" HC_TERMINAL_ID= OSC7577_TOKEN="$key"
noterm=$(grep -c $'\x1b]7577;' "$tmp/tty.log" 2>/dev/null); notermget=$(grep -c '^hc get td' "$tmp/hc.calls")
[ "${nokey:-x}" = 0 ] && [ "$nokeyget" = 0 ] && [ "${noterm:-x}" = 0 ] && [ "$notermget" = 0 ] \
  && ok "dt-arm: 鍵の無い端末と hc の端末の外では、ラベルも読まず合図も書かない" \
  || fail "dt-arm: 鍵の無い端末か hc の端末の外で、合図を書いたかラベルを読んだ（鍵 ${nokey:-読めない} 件・${nokeyget} 回、外 ${noterm:-読めない} 件・${notermget} 回）"
# 書けない回: herdr-core が受け取らない長さの合図（セルの repo のパスが 9000 字で、作業フォルダの欄が 8192 バイトを超える）と、
# 端末の無い起動（pty の外）。どちらも合図を書かず、stderr に理由を1行出して見回りを続ける。
# --project は葉がプロジェクトの在るかを先に確かめるので、長い値では Main に届かない。セルの repo のパスは確かめない
long=/$(printf 'a%.0s' $(seq 1 9000))
ANDON_WORKSPACE=$long arm "dt-arm: セルの repo のパスが 9000 字（列が 8192 バイトを超える）" dispatcher "$key"
toolong=$(grep -c $'\x1b]7577;' "$tmp/tty.log" 2>/dev/null)
grep -q '再開の合図を出せなかった.*上限' "$tmp/tty.log" && tlline=1 || tlline=0
: >"$tmp/hc.calls"
HC_TERMINAL_ID=td OSC7577_TOKEN=$key setsid "$andon" dispatcher run >"$tmp/nopty.out" 2>&1 </dev/null &
np=$!
for i in $(seq 1 50); do grep -q '^hc get td' "$tmp/hc.calls" && { sleep 1; break; }; sleep 0.1; done
kill "$np" 2>/dev/null; wait "$np" 2>/dev/null
echo "-- dt-arm: 端末の無い起動（setsid・出力はファイル）"
sed 's/^/  | /' "$tmp/nopty.out"
[ "${toolong:-x}" = 0 ] && [ "$tlline" = 1 ] && ! grep -q $'\x1b]7577;' "$tmp/nopty.out" && grep -q '再開の合図を出せなかった.*端末が無い' "$tmp/nopty.out" \
  && ok "dt-arm: 長すぎる合図と端末の無い起動では、合図を書かず、出せなかった理由を1行出す" \
  || fail "dt-arm: 書けない回に合図を書いたか、理由の行が無い（長い合図 ${toolong:-読めない} 件・理由 $tlline）"

# dt-resume-wait: 担当の Stop フックは、dispatcher の端末の前に再開の途中のもの（名前もシェルの引数つきのシェル・再開の helper）が
# 出ていれば、始まって 30 秒を過ぎるまで片付けない。過ぎていれば片付けて起動し直す。引数の無いシェルはすぐ片付ける。
# 始まった時刻が読めない（無い pid）ときと、シェルを直に指す shebang の台本（名前は台本の名前）は触らない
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
hook "dt-resume-wait: 始まった時刻の読めない再開の途中（無い pid）" "$helper" 2147483646
! touched && grep -q '始まった時刻が読めない' "$tmp/step.out" \
  && ok "dt-resume-wait: 前に出ている再開の途中のプロセスの始まった時刻が読めなければ、確かめられなかったと1行出して触らない" \
  || fail "dt-resume-wait: 始まった時刻の読めない再開の途中を片付けたか、理由の行が無い"
script='{"name":"run","pid":PID,"argv":["/bin/bash","./tests/run"]}'
other='{"name":"backup","pid":PID,"argv":["/opt/bin/backup","__resume","/tmp/job"]}'
if [ -n "$old" ]; then
  hook "dt-resume-wait: 2 語目が __resume のほかのプログラム（名前は backup。pid 1 の古いプロセス）" "$other" 1
  ! touched && grep -q '触らない' "$tmp/step.out" \
    && ok "dt-resume-wait: 2 語目が __resume でも、argv の頭と名前が herdr-core でないプログラムは helper と読まず、30 秒を過ぎても触らない" \
    || fail "dt-resume-wait: 2 語目が __resume のほかのプログラムを片付けたか、触らない理由の行が無い"
  hook "dt-resume-wait: シェルを直に指す shebang の台本（名前は run。pid 1 の古いプロセス）" "$script" 1
  ! touched && grep -q '触らない' "$tmp/step.out" \
    && ok "dt-resume-wait: シェルを直に指す shebang の台本は、argv の頭がシェルでも再開の途中と読まず、30 秒を過ぎても触らない" \
    || fail "dt-resume-wait: シェルを直に指す shebang の台本を片付けたか、触らない理由の行が無い"
fi
hook "dt-resume-wait: 引数の無いシェル" "$bare" "$young"
restarted && grep -q 'シェルに替わっていた' "$tmp/step.out" \
  && ok "dt-resume-wait: 前が引数の無いシェルなら、今までどおり待たずに片付けて起動し直す" \
  || fail "dt-resume-wait: 引数の無いシェルを片付けて起動し直さない"
kill "$young" 2>/dev/null
wait "$young" 2>/dev/null

# dt-boot-wait: andon boot は、dispatcher の端末の前に再開の途中のものが出ていれば、始まって 30 秒を過ぎるまで読み直す。
# 途中で andon dispatcher run に替われば触らず、替わらなければ止まった再開として片付けて起動し直す。
# boot は切り離して打つ（tests/andon-boot.sh と同じ env -i と一時のパッケージ・HOME・セルの repo。PATH には andon と偽の hc だけ）
bt=$tmp/boot
mkdir -p "$bt/pkg/bin" "$bt/pkg/templates" "$bt/pkg/skills/worker" "$bt/ws/projects/demo/kanban" "$bt/home" "$bt/path"
echo '{"permissions":{"deny":["Bash(gh pr merge:*)"]}}' >"$bt/pkg/settings.json"
cp "$VERIFY_REPO/package/codex.rules" "$bt/pkg/codex.rules"
printf -- '---\nname: claude\n---\nパッケージ\n' >"$bt/pkg/templates/claude.md"
echo worker >"$bt/pkg/skills/worker/SKILL.md"
echo '# 環境' >"$bt/pkg/environment.md"
echo '# 書き方' >"$bt/pkg/writing.md"
echo '# 案件' >"$bt/ws/AGENTS.local.md"
printf 'version: 3\n' >"$bt/ws/projects/demo/kanban/config.yaml"
cp "$andon" "$bt/pkg/bin/andon" && cp "$andon" "$bt/path/andon"
# 偽の hc: get dispatcher は、印のファイルが無ければ before、在れば after を返す。ほかの get は無い端末。ほかは記録して 0
cat >"$bt/path/hc" <<EOF
#!/bin/sh
PATH=/usr/bin:/bin
echo "hc \$*" >>"$bt/calls"
if [ "\$1 \$2 \$3" = "get dispatcher --json" ]; then
  if [ -e "$bt/switch" ]; then cat "$bt/after"; elif [ -e "$bt/gap" ]; then cat "$bt/none"
  elif [ -s "$bt/young" ]; then sed "s/PID/\$(cat "$bt/young")/" "$bt/before.tmpl"; else cat "$bt/before"; fi
  exit 0
fi
[ "\$1" = get ] && exit 1
exit 0
EOF
chmod +x "$bt/path/hc"
boot() {
  : >"$bt/calls"
  echo "-- $1"
  local t0 rc=0
  t0=$(date +%s)
  env -i PATH="$bt/path" HOME="$bt/home" CLAUDE_CONFIG_DIR="$bt/home/.claude" ANDON_HOME="$bt/pkg" \
    ANDON_WORKSPACE="$bt/ws" ANDON_MANAGED_SETTINGS="$bt/managed.json" andon boot >"$bt/out" 2>&1 || rc=$?
  took=$(( $(date +%s) - t0 ))
  grep -i 'dispatcher' "$bt/out" | sed 's/^/  | /'
  echo "  終了コード $rc・$took 秒"
  grep -E '^hc (get dispatcher|keep|kill|rm|run .*--name dispatcher)' "$bt/calls" | sort | uniq -c | sed 's/^/  /'
}
moved() { grep -qE '^hc (keep|kill|rm) |^hc run .*--name dispatcher' "$bt/calls"; }
sleep 300 &
young=$!
echo "{\"address\":\"t1\",\"state\":\"live\",\"argv\":[\"/bin/bash\"],\"labels\":{\"role\":\"dispatcher\"},\"foreground\":${helper//PID/$young}}" >"$bt/before"
echo '{"address":"t1","state":"live","argv":["/bin/bash"],"labels":{"role":"dispatcher","herdr.space":"andon-demo","herdr.tab":"andon-demo-dispatcher"},"foreground":{"name":"andon","pid":1,"argv":["/opt/andon/bin/andon","dispatcher","run"]}}' >"$bt/after"
echo '{"address":"t1","state":"live","argv":["/bin/bash"],"labels":{"role":"dispatcher"},"foreground":null}' >"$bt/none"
rm -f "$bt/switch" "$bt/gap" "$bt/young"
# 2 秒あとから前に何も出ない間が 5 秒（boot の前に出ているものを待つ長さを越える）続き、7 秒あとに替わる
( sleep 2; touch "$bt/gap"; sleep 5; touch "$bt/switch" ) &
boot "dt-boot-wait: 再開の途中が、前に何も出ない間を挟んで 7 秒あとに andon dispatcher run に替わる"
if ! moved && [ "$took" -ge 7 ] && grep -q 'すでに動いている' "$bt/out"; then
  ok "dt-boot-wait: boot は再開の途中を、前に何も出ない間も読み直し、andon dispatcher run に替わったら端末に触らない（$took 秒待った）"
else
  fail "dt-boot-wait: 替わる再開の途中を boot が片付けたか、待たなかったか、何も出ない間で諦めた（$took 秒）"
fi
rm -f "$bt/switch" "$bt/gap"
kill "$young" 2>/dev/null; wait "$young" 2>/dev/null
sleep 300 &
young=$!
echo "{\"address\":\"t1\",\"state\":\"live\",\"argv\":[\"/bin/bash\"],\"labels\":{\"role\":\"dispatcher\"},\"foreground\":${helper//PID/$young}}" >"$bt/before"
rm -f "$bt/switch"
boot "dt-boot-wait: 再開の途中のまま替わらない"
calls=$(grep -E '^hc (keep|kill|rm) |^hc run .*--name dispatcher' "$bt/calls" | cut -d' ' -f2-3 | tr '\n' ' ')
if [ "$calls" = "keep t1 kill t1 rm t1 run --bg " ] && [ "$took" -ge 25 ] && grep -q '再開が止まっていた' "$bt/out"; then
  ok "dt-boot-wait: 替わらない再開の途中は、boot が 30 秒まで読み直したあと止まった再開として片付けて起動し直す（$took 秒）"
else
  fail "dt-boot-wait: 替わらない再開の途中を、30 秒待ってから片付けて起動し直さない（$took 秒・$calls）"
fi
kill "$young" 2>/dev/null; wait "$young" 2>/dev/null
# 再開の途中のあと前に何も出ないまま 30 秒を過ぎる → 止まった再開として片付けて起動し直す
sleep 300 &
young=$!
echo "{\"address\":\"t1\",\"state\":\"live\",\"argv\":[\"/bin/bash\"],\"labels\":{\"role\":\"dispatcher\"},\"foreground\":${helper//PID/$young}}" >"$bt/before"
rm -f "$bt/switch" "$bt/gap" "$bt/young"
( sleep 2; touch "$bt/gap" ) &
boot "dt-boot-wait: 再開の途中のあと、前に何も出ないまま"
calls=$(grep -E '^hc (keep|kill|rm) |^hc run .*--name dispatcher' "$bt/calls" | cut -d' ' -f2-3 | tr '\n' ' ')
if [ "$calls" = "keep t1 kill t1 rm t1 run --bg " ] && [ "$took" -ge 25 ] && grep -q '前に何も出ない' "$bt/out"; then
  ok "dt-boot-wait: 再開の途中のあと前に何も出ないまま 30 秒を過ぎたら、boot は止まった再開として片付けて起動し直す（$took 秒）"
else
  fail "dt-boot-wait: 再開の途中のあと前に何も出ない端末を、30 秒のあとに片付けて起動し直さない（$took 秒・$calls）"
fi
kill "$young" 2>/dev/null; wait "$young" 2>/dev/null
rm -f "$bt/gap"
# 再開のプロセスが 10 秒ごとに入れ替わり、いつも若く読まれる → boot は上限（30 秒と前に出ているものを待つ 5 秒）で止まり、触らない
printf '%s' "{\"address\":\"t1\",\"state\":\"live\",\"argv\":[\"/bin/bash\"],\"labels\":{\"role\":\"dispatcher\"},\"foreground\":$helper}" >"$bt/before.tmpl"
( while [ ! -e "$bt/stop" ]; do sleep 10 & echo $! >"$bt/young.new"; mv "$bt/young.new" "$bt/young"; wait $!; done ) &
cyc=$!
for i in $(seq 1 50); do [ -s "$bt/young" ] && break; sleep 0.1; done
boot "dt-boot-wait: 再開のプロセスが 10 秒ごとに入れ替わり続ける"
touch "$bt/stop"; kill "$(cat "$bt/young" 2>/dev/null)" 2>/dev/null; wait "$cyc" 2>/dev/null
if ! moved && [ "$took" -ge 30 ] && [ "$took" -le 45 ] && grep -q '待ちの上限を過ぎたので触らなかった' "$bt/out"; then
  ok "dt-boot-wait: 再開のプロセスが入れ替わり続けても、boot は上限で読み直しをやめ、端末に触らずに理由を1行出す（$took 秒）"
else
  fail "dt-boot-wait: 入れ替わり続ける再開の途中で、boot が上限で止まらないか、片付けたか、理由の行が無い（$took 秒）"
fi

[ "$fails" = 0 ]
