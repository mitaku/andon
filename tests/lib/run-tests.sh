#!/usr/bin/env bash
# tests/lib/run-tests.sh [<tests/x.sh>...]
#
# tests/*.sh を並べて走らせる。出力は1本ごとに一時ファイルへ受け、終わった順に1本ずつまとめて出す（混ざらない）。
# 最後に1本ごとの所要時間の表を出す（GITHUB_STEP_SUMMARY があればそこにも）。1本でも落ちれば 1 で終わる。
#   引数が無ければ tests/*.sh 全部。ANDON_TEST_SKIP（空白区切りのパス）は走らせず、表に skip と出す。
#   並べる数は ANDON_TEST_JOBS（既定はコンテナの CPU の上限から 4 分の 1 を引いた数、上限が無ければ nproc。
#   tests/lib/cpus.sh --headroom）。長いもの（image.sh・andon-dispatcher.sh）を先に起動する。
#   command の出力を読む検査（ANDON_TEST_EMIT_READER。既定は tests/schema.sh）は、`<読み手> --emitters` が出す検査を
#   回し直さない。同じ回に渡された emitters には ANDON_EMIT_DIR=<置き場>/out を渡し、終わったら <置き場>/<名前>.status に
#   終了コード、<名前>.log に出力を置く。読み手は最後に、その emitters が全部終わってから ANDON_EMITTED=<置き場> で起動する。
#   ANDON_TEST_STREAM（空白区切りのパス。既定は tests/image.sh）は溜めずに、1行ごとに「[パス] 」を付けて流す。
#   長いものが job の上限で打ち切られても、どこまで進んだかがログに残る。終わったときは見出しだけ出す（本文は流した分）。
# tests/run が渡す鍵（fd 9。同じ worktree の tests/run を1本にする）はこの runner が持ち、検査には渡さない（9>&-）。
#   検査が裏に残したプロセスが鍵を持ち続けて、次の tests/run が止まらないように。
# 検査の枠（ADR-0089 決めたこと 2・3・5・7）: tests/run が枠の置き場（ANDON_TEST_RUN_SLOTS）を渡したときだけ、検査を1本起動する
#   たびに、置き場の slot.<n>（n は 1 から ANDON_TEST_SLOT_MAX。既定は tests/lib/cpus.sh --headroom）のどれかを flock で取る。
#   取れなければ、自分の終わった検査を片付けながら 1 秒ずつ置いて試し直し、回に1度だけ理由を1行出す（順番は保証しない）。
#   枠はこの runner が持ち、検査には渡さない。検査が終わって片付けたら返す。runner が落ちれば外れる。
#   表の秒は枠を取ってから終わるまで。終わるときに置き場の runs.jsonl へ1行足し、枠を待った回は表の前に待った秒を1行出す。
#   直に呼んだ回（CI・tests/isolation）は枠を取らず、記録も書かない。
#   検査には印 ANDON_TEST_INSIDE=1 を置き、枠の値（ANDON_TEST_SLOTS・ANDON_TEST_SLOT_MAX・ANDON_TEST_RUN_*）を外して渡す。
# tests/*.sh は互いに独立（一時ディレクトリだけに書く。docker を使うのは image.sh だけ）であることを前提にする。
#   ただし mise の道具の置き場は共有なので、go を mise で使うときは並べる前に mise install を一度打つ。
set -uo pipefail
cd "$(dirname "$0")/../.."

slots=${ANDON_TEST_RUN_SLOTS:-}
run_mode=${ANDON_TEST_RUN_MODE:-all}
run_start=${ANDON_TEST_RUN_START:-$EPOCHREALTIME}
unset ANDON_TEST_RUN_SLOTS ANDON_TEST_RUN_MODE ANDON_TEST_RUN_START ANDON_TEST_SLOTS
slot_max=
if [ -n "$slots" ]; then
  slot_max=${ANDON_TEST_SLOT_MAX:-$(bash tests/lib/cpus.sh --headroom)}
  [[ "$slot_max" =~ ^[123456789][0123456789]*$ ]] || { echo "tests/run: ANDON_TEST_SLOT_MAX が 1 以上の数でない（$slot_max）" >&2; exit 2; }
  mkdir -p "$slots" || { echo "tests/run: 検査の枠の置き場 $slots を作れない" >&2; exit 2; }
fi
unset ANDON_TEST_SLOT_MAX
export ANDON_TEST_INSIDE=1

if [ "$#" -gt 0 ]; then all=("$@"); else all=(tests/*.sh); fi
skip=" ${ANDON_TEST_SKIP:-} "
jobs_max=${ANDON_TEST_JOBS:-$(bash tests/lib/cpus.sh --headroom)}
gha=${GITHUB_ACTIONS:-false}
stream=" ${ANDON_TEST_STREAM-tests/image.sh} "

reader=${ANDON_TEST_EMIT_READER:-tests/schema.sh}
declare -A emitter=()   # 読み手と同じ回に走る emitters（skip は除く）
has_reader=false
for f in "${all[@]}"; do [ "$f" = "$reader" ] && [[ "$skip" != *" $f "* ]] && has_reader=true; done
if [ "$has_reader" = true ]; then
  while IFS= read -r e; do
    for f in "${all[@]}"; do [ "$f" = "$e" ] && [[ "$skip" != *" $f "* ]] && emitter[$f]=1; done
  done < <(bash "$reader" --emitters)
fi

# 長いものを先に、読み手は emitters を待つので最後に
queue=()
for slow in tests/image.sh tests/andon-dispatcher.sh; do
  for f in "${all[@]}"; do [ "$f" = "$slow" ] && [ "$f" != "$reader" ] && queue+=("$f"); done
done
for f in "${all[@]}"; do
  case " tests/image.sh tests/andon-dispatcher.sh $reader " in *" $f "*) ;; *) queue+=("$f") ;; esac
done
for f in "${all[@]}"; do [ "$f" = "$reader" ] && queue+=("$f"); done

# go が PATH に無く mise で焼くとき（tests/lib/andon.sh・kanban.sh）は、並べる前に一度だけ mise install する。
# 入っていない道具を並べた mise exec が同時に入れると、入れ終わる前の go を exec して「go couldn't exec」で落ちる。
# 枠を取る回どうしは重なって走るので、セルの全体で1本ずつ打つ（枠の置き場の mise.lock。ADR-0089 決めたこと 6）。
# flock -o は鍵の fd を mise に渡さない（mise が裏に残したプロセスが鍵を持ち続けないように）
if [ -z "${ANDON_BIN:-}${KANBAN_BIN:-}" ] && ! command -v go >/dev/null && command -v mise >/dev/null; then
  if [ -n "$slots" ]; then
    flock -o "$slots/mise.lock" mise install >&2 9>&- || echo "mise install に失敗（このまま回す）" >&2
  else
    mise install >&2 || echo "mise install に失敗（このまま回す）" >&2
  fi
fi

logs=$(mktemp -d)
trap 'rm -rf "$logs"' EXIT
emitted="$logs/emitted"
[ "${#emitter[@]}" -eq 0 ] || mkdir -p "$emitted/out"
declare -A name_of=() start_of=() result=() secs=()
running=0 failed=0 emitting=0
log_of() { echo "$logs/${1//\//_}.log"; }

# 検査の枠。slot_of[<pid>] はその検査に取った枠の fd。検査には持った枠の fd を全部閉じて渡す（close_slots）
declare -A slot_of=()
slot_fd='' slot_wait=0 stalled=0 told=false ran=0
close_slots() {
  local fd
  for fd in "${slot_of[@]}"; do exec {fd}>&-; done
  if [ -n "$slot_fd" ]; then exec {slot_fd}>&-; fi
}
# 起動した検査のうち、終わって片付け（reap）を待つものがあれば 0。bash は終わった子を先に拾うので /proc から消えたものと、
# まだ拾われていない zombie の両方を終わったと読む
finished_child() {
  local pid st
  for pid in "${!name_of[@]}"; do
    [ -z "${secs[${name_of[$pid]}]:-}" ] || continue
    st=$(cat "/proc/$pid/stat" 2>/dev/null) || return 0
    st=${st##*) }
    [ "${st%% *}" != Z ] || return 0
  done
  return 1
}
add_secs() { awk -v w="$1" -v a="$2" -v b="$EPOCHREALTIME" 'BEGIN { printf "%.3f", w + b - a }'; }
# take_slot <検査>: 枠を1つ取り、fd を slot_fd に置く。取れるまで、終わった自分の検査を片付けながら 1 秒ずつ置いて試し直す
take_slot() {
  local i fd t0 t1 was opened waited=false
  t0=$EPOCHREALTIME
  while :; do
    opened=0
    for ((i = 1; i <= slot_max; i++)); do
      # 2>/dev/null は括りに付ける（exec に付けると、この shell の標準エラーがずっと /dev/null に向く）
      { exec {fd}>>"$slots/slot.$i"; } 2>/dev/null || continue
      opened=$((opened + 1))
      if flock -n "$fd"; then
        echo "pid $$ $PWD $1" >"$slots/slot.$i"
        slot_fd=$fd
        # 待った（1 秒置いた）検査だけを数える。試すだけの数ミリ秒を検査の本数ぶん積まない
        [ "$waited" = false ] || slot_wait=$(add_secs "$slot_wait" "$t0")
        return 0
      fi
      exec {fd}>&-
    done
    # 枠のファイルが1つも開けない（置き場の権限・ファイルでないもの）なら、待っても空かないので止める
    if [ "$opened" -eq 0 ]; then
      echo "tests/run: 検査の枠のファイル（$slots/slot.1 から slot.$slot_max）を1つも開けない。置き場を直すか ANDON_TEST_SLOTS で別の置き場を渡す" >&2
      exit 2
    fi
    # 自分の終わった検査が枠を持ったままなら、先に片付けて返し、試し直す（待ったとは数えない）
    if [ "$running" -gt 0 ] && finished_child; then
      reap
      continue
    fi
    if [ "$told" = false ]; then
      echo "tests/run: セルの検査の枠（$slot_max 本。$slots）が埋まっている。空くまで $1 を待たせる" >&2
      told=true
    fi
    waited=true
    was=$running t1=$EPOCHREALTIME
    (close_slots; exec sleep 1) 9>&-
    # 自分の検査が1本も走っていない間の待ちを数える（stalled_secs）
    [ "$was" -gt 0 ] || stalled=$(add_secs "$stalled" "$t1")
  done
}
# JSON の文字列にする（\ と " と改行・タブ・復帰を逃がす）
json_str() {
  local s=$1
  s=${s//\\/\\\\}
  s=${s//\"/\\\"}
  s=${s//$'\n'/\\n}
  s=${s//$'\t'/\\t}
  s=${s//$'\r'/\\r}
  printf '"%s"' "$s"
}

reap() {
  local pid st f s i
  # bash 5.2 の wait -n は、終わった子を探したあとで、走っている子が残っているかを見る。残りの子がその間に終わると、
  # 終わりを返していない子がいるのに 127 で帰り、pid を置かない（負荷の下で起きる）。その子は次の wait -n が返すので打ち直す
  for i in 1 2; do
    wait -n -p pid
    st=$?
    [ -z "${pid:-}" ] || break
  done
  if [ -z "${pid:-}" ]; then
    echo "tests/run: 走っているはずの検査 $running 本の終わりを wait が返さない（終了コード $st）" >&2
    exit 2
  fi
  f=${name_of[$pid]}
  s=$(awk -v a="${start_of[$pid]}" -v b="$EPOCHREALTIME" 'BEGIN { printf "%.0f", b - a }')
  secs[$f]=$s
  running=$((running - 1))
  if [ -n "${slot_of[$pid]:-}" ]; then
    local fd=${slot_of[$pid]}
    exec {fd}>&-
    unset "slot_of[$pid]"
  fi
  if [ -n "${emitter[$f]:-}" ]; then
    local b; b=$(basename "$f" .sh)
    cp "$(log_of "$f")" "$emitted/$b.log"
    echo "$st" >"$emitted/$b.status"
    emitting=$((emitting - 1))
  fi
  if [ "$st" -eq 0 ]; then
    result[$f]=ok
    if [[ "$stream" == *" $f "* ]]; then
      echo "== $f（ok ${s}s。出力は上に流した）"
    else
      if [ "$gha" = true ]; then echo "::group::== $f（ok ${s}s）"; else echo "== $f（ok ${s}s）"; fi
      cat "$(log_of "$f")"
      [ "$gha" = true ] && echo "::endgroup::"
    fi
  else
    result[$f]="FAIL($st)"
    failed=1
    echo "== $f（FAIL exit $st, ${s}s）"
    [[ "$stream" == *" $f "* ]] || cat "$(log_of "$f")"
    [ "$gha" = true ] && echo "::error title=$f::$f が exit $st で落ちた"
  fi
  return 0
}

for f in "${queue[@]}"; do
  case "$skip" in *" $f "*) result[$f]=skip; secs[$f]=-; continue ;; esac
  # 読み手は、同じ回の emitters が全部終わってから
  if [ "$f" = "$reader" ]; then while [ "$emitting" -gt 0 ]; do reap; done; fi
  while [ "$running" -ge "$jobs_max" ]; do reap; done
  slot_fd=''
  [ -z "$slots" ] || take_slot "$f"
  env=()
  if [ -n "${emitter[$f]:-}" ]; then env=(ANDON_EMIT_DIR="$emitted/out"); emitting=$((emitting + 1)); fi
  if [ "$f" = "$reader" ] && [ "${#emitter[@]}" -gt 0 ]; then env=(ANDON_EMITTED="$emitted"); fi
  start=$EPOCHREALTIME
  if [[ "$stream" == *" $f "* ]]; then
    # 流すものも出力を控える（emitters の結果として読み手が skip の行を読む）
    { close_slots; env "${env[@]}" bash "$f" </dev/null 2>&1 | tee "$(log_of "$f")" | sed -u "s|^|[$f] |"; exit "${PIPESTATUS[0]}"; } 9>&- &
  else
    (close_slots; exec env "${env[@]}" bash "$f") </dev/null >"$(log_of "$f")" 2>&1 9>&- &
  fi
  name_of[$!]=$f
  start_of[$!]=$start
  [ -z "$slot_fd" ] || slot_of[$!]=$slot_fd
  slot_fd=''
  running=$((running + 1))
  ran=$((ran + 1))
done
while [ "$running" -gt 0 ]; do reap; done

# 枠を取った回の記録（runs.jsonl に1行）。枠を待った回は表の前に待った秒を1行出す
if [ -n "$slots" ]; then
  slot_wait=$(awk -v w="$slot_wait" 'BEGIN { printf "%.0f", w }')
  stalled=$(awk -v w="$stalled" 'BEGIN { printf "%.0f", w }')
  [ "$told" = false ] || echo "検査の枠を待った: 検査ごとの和 ${slot_wait} 秒（自分の検査が1本も走っていなかった ${stalled} 秒）"
  printf '{"at":"%s","worktree":%s,"mode":%s,"tests":%d,"wall_secs":%s,"stalled_secs":%s,"slot_wait_secs":%s,"exit":%d}\n' \
    "$(date -u +%Y-%m-%dT%H:%M:%SZ)" "$(json_str "$PWD")" "$(json_str "$run_mode")" "$ran" \
    "$(awk -v a="$run_start" -v b="$EPOCHREALTIME" 'BEGIN { printf "%.0f", b - a }')" "$stalled" "$slot_wait" "$failed" \
    >>"$slots/runs.jsonl" || echo "tests/run: 検査の枠の記録 $slots/runs.jsonl に書けない" >&2
fi

table=$(
  echo "| test | 結果 | 秒 |"
  echo "|---|---|---:|"
  for f in "${all[@]}"; do echo "| $f | ${result[$f]} | ${secs[$f]} |"; done
)
echo "$table"
[ -n "${GITHUB_STEP_SUMMARY:-}" ] && printf '### tests/*.sh（並べる数 %s）\n\n%s\n' "$jobs_max" "$table" >>"$GITHUB_STEP_SUMMARY"
exit "$failed"
