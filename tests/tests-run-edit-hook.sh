#!/usr/bin/env bash
# 裏の tests/run が走っている間の書き込みを断る、この repo の Claude Code の PreToolUse のフック（.claude/hooks/tests-run-edit）。
# .claude/settings.json が Edit・Write・MultiEdit・NotebookEdit の PreToolUse でフックを指し、鍵（ANDON_TEST_LOCK）が flock で持たれ、
# 控えの pid が生き、書く先の worktree が控えの PWD と同じときだけ、裏の tests/run が終わるか止めてから書く理由の1行で deny すること。
# 別の worktree・入れ子の worktree・終わった回の控え・鍵が無いときは通すこと。
# tests/run を通さずに直に回した台本（鍵を取らない）が走っている間も、同じ worktree への書き込みを、その台本を名指す理由の1行で
# deny すること。起動の形（絶対・相対のパス・shebang・パイプの途中・sh）に依らず断り、別の worktree・入れ子の worktree の台本・
# 終わった台本・シェルでないプロセスが開いたファイル・台本を持たないシェルの cwd では通すこと。
# 初めの2つは、裏で tests/run を回している間に同じ worktree の台本を Edit で書き換えた出来事と、誤りの戻しを当てかけた出来事を写したもの。
# 直に回した台本の節の初めの2つは、裏で直に回した tests/verify-andon.sh を、回している間に同じ worktree で書き換えた出来事を写したもの。
set -euo pipefail
cd "$(dirname "$0")/.."
fail=0
ok() { echo "ok   $1"; }
ng() { echo "FAIL $1"; fail=1; }
h=.claude/hooks/tests-run-edit
root=$PWD
tmp=$(mktemp -d)
holders=()
# underneath: この検査の一時の置き場を cmdline・作業フォルダ・環境の値に持つプロセス（自分を除く）を under に入れる。
# 子のシェルを作らずに探す（子のシェルは自分と同じ環境を持ち、置き場に当たる）
under=()
underneath() {
  local p s w hit
  under=()
  for p in /proc/[0-9]*; do
    p=${p#/proc/}
    [ "$p" != "$$" ] || continue
    local -a args=() envs=()
    mapfile -d '' -t args 2>/dev/null <"/proc/$p/cmdline" || args=()
    mapfile -d '' -t envs 2>/dev/null <"/proc/$p/environ" || envs=()
    w=$(readlink "/proc/$p/cwd" 2>/dev/null || true)
    hit=''
    for s in "${args[@]}" "${envs[@]}" "$w"; do
      if [[ "$s" == *"$tmp"/* || "$s" == *"$tmp" ]]; then hit=1; break; fi
    done
    [ -z "$hit" ] || under+=("$p")
  done
}
# 片付けは holders のほかに、この検査の一時の置き場を持つプロセスも止める。偽の repo に置いた tests/isolation（写す段は
# $tmp/iso/src/tests/isolation）とその子は holders の孫で、holders を止めても親が init に替わって残る（出来事: 写しの
# tests/isolation が消えた置き場を見ながら何時間も残った）。TERM を2秒送っても止まらなければ KILL を送る
cleanup() {
  local p i
  for p in "${holders[@]+"${holders[@]}"}"; do kill "$p" 2>/dev/null || true; done
  for i in $(seq 40); do
    underneath
    [ "${#under[@]}" -gt 0 ] || break
    if [ "$i" -le 20 ]; then kill -TERM "${under[@]}" 2>/dev/null || true; else kill -KILL "${under[@]}" 2>/dev/null || true; fi
    sleep 0.1
  done
  rm -rf "$tmp"
}
trap cleanup EXIT
# git がセルの本物の HOME と repo を読まないよう切り離す
export HOME=$tmp/home
mkdir -p "$HOME"
. tests/lib/isolate.sh

# フックの在りかと繋ぎ方。settings の command（Claude Code が sh で打つ）をそのまま使って当てる
hook_cmd=$(jq -r '[.hooks.PreToolUse[]? | select(.matcher as $m | ["Edit", "Write", "MultiEdit", "NotebookEdit"] | all(test("^(" + $m + ")$")))
  | .hooks[]? | select(.type == "command") | .command | select(contains(".claude/hooks/tests-run-edit"))][0] // empty' .claude/settings.json 2>/dev/null || true)
if [ -n "$hook_cmd" ] && [ -x "$h" ] && python3 -c 'import ast, sys; ast.parse(open(sys.argv[1]).read())' "$h" 2>/dev/null; then
  ok ".claude/settings.json の PreToolUse（Edit・Write・MultiEdit・NotebookEdit）が .claude/hooks/tests-run-edit を呼び、フックは実行できる"
else
  ng ".claude/settings.json に Edit・Write・MultiEdit・NotebookEdit の PreToolUse のフック（.claude/hooks/tests-run-edit）が無いか、フックが実行できない"
fi
# python3 でフックを読むとできるバイトコードの控え（.claude/hooks/__pycache__/）は git が数えない（git add -A で commit に紛れ込まない）。
# 無視されないパスで当たらないことも見る（照らし方が何も見ていないことを避ける）
if git check-ignore -q .claude/hooks/__pycache__/tests-run-edit.cpython-312.pyc && ! git check-ignore -q .claude/hooks/tests-run-edit; then
  ok "python3 がフックを読んで書く .claude/hooks/__pycache__/ は .gitignore に当たり、フックそのものは当たらない"
else
  ng ".claude/hooks/__pycache__/ が .gitignore に当たらないか、フックそのものが当たる（python3 でフックを読むと .pyc が git status に出る）"
fi

# worktree の置き場。wt と wt-2 は名前の頭が同じ別の worktree、wt/nested は wt の中の入れ子の worktree（.git のファイル）
mkdir -p "$tmp/wt/tests" "$tmp/wt-2" "$tmp/wt/nested" "$tmp/sp ace/wt"
git init -q "$tmp/wt"
git init -q "$tmp/wt-2"
echo 'gitdir: /nowhere' >"$tmp/wt/nested/.git"
git init -q "$tmp/sp ace/wt"
ln -s "$tmp/wt" "$tmp/link"
echo 'echo a' >"$tmp/wt/tests/a.sh"

# hold <lock> <控えの pid（self ならこの回）> <PWD>: tests/run と同じに鍵を flock で取り、控えを書いて待つ。控えを書くまで待って返る
hold() {
  local lock=$1 who=$2 dir=$3
  (
    exec 9>>"$lock"
    flock 9
    if [ "$who" = self ]; then echo "pid $BASHPID $dir" >"$lock"; else echo "pid $who $dir" >"$lock"; fi
    exec sleep 300
  ) &
  holders+=("$!")
  local i
  for i in $(seq 100); do grep -q '^pid ' "$lock" 2>/dev/null && return 0; sleep 0.1; done
  ng "鍵を取る回が控えを書かない（$lock）"
}
release() {
  local p=${holders[-1]}
  kill "$p" 2>/dev/null || true
  wait "$p" 2>/dev/null || true
  unset 'holders[-1]'
}

# pt <lock> <tool> <file_path> [<cwd>]: settings の command でフックに入力を渡し、出力を返す（フックが無ければ空）
pt() {
  [ -n "$hook_cmd" ] || return 0
  local key=file_path
  [ "$2" = NotebookEdit ] && key=notebook_path
  jq -n --arg t "$2" --arg k "$key" --arg f "$3" --arg d "${4:-$root}" \
    '{hook_event_name: "PreToolUse", tool_name: $t, cwd: $d, tool_input: {($k): $f}}' |
    ANDON_TEST_LOCK=$1 CLAUDE_PROJECT_DIR=$root /bin/sh -c "$hook_cmd" 2>/dev/null || true
}
# 断る理由が名指すもの。鍵の回は tests/run、直に回した台本の回はその台本（下の節で替える）
want=tests/run
is_deny() {
  jq -e --arg w "$want" '.hookSpecificOutput | .hookEventName == "PreToolUse" and .permissionDecision == "deny"
    and (.permissionDecisionReason | contains($w) and test("終わるか止めてから") and (contains("\n") | not))' >/dev/null 2>&1 <<<"$1"
}
# deny <説明> <lock> <tool> <file_path> [<cwd>] / pass <同じ>: 断るか、何も出さずに通すか
deny() {
  local what=$1 out
  shift
  out=$(pt "$@")
  if is_deny "$out"; then ok "断る: $what"; else ng "断らない: $what（出力: ${out:-空}）"; fi
}
pass() {
  local what=$1 out
  shift
  out=$(pt "$@")
  if [ -z "$out" ]; then ok "通す: $what"; else ng "通さない: $what（出力: $out）"; fi
}

lock=$tmp/lock
hold "$lock" self "$tmp/wt"
# 出来事を写した形
deny "裏の tests/run が走る worktree の台本（tests/a.sh）を Edit で書き換える" "$lock" Edit "$tmp/wt/tests/a.sh"
deny "裏の tests/run が走る worktree に、誤りの戻しを Write で当てる" "$lock" Write "$tmp/wt/internal/gate/gate.go"
# 同じ種類の形
deny "MultiEdit で書き換える" "$lock" MultiEdit "$tmp/wt/tests/a.sh"
deny "NotebookEdit で書き換える" "$lock" NotebookEdit "$tmp/wt/n.ipynb"
deny "worktree の根の直下のファイル" "$lock" Write "$tmp/wt/AGENTS.md"
deny "symlink を通したパス" "$lock" Edit "$tmp/link/tests/a.sh"
deny "cwd からの相対のパス" "$lock" Edit "tests/a.sh" "$tmp/wt"
deny "まだ無いフォルダの下の新しいファイル" "$lock" Write "$tmp/wt/new/dir/x.md"
# 通す形
pass "名前の頭が同じ別の worktree" "$lock" Edit "$tmp/wt-2/x.sh"
pass "PWD の下の入れ子の worktree" "$lock" Edit "$tmp/wt/nested/x.sh"
# 一時の置き場は tests/isolation では repo の写しの中にあり、そこではこの検査の台本が走っているので、どの .git の下でもない根の直下の
# 無いパスで見る（フックはパスを作らない）
outside=/andon-no-worktree-$$/x.txt
if [ -e /.git ] || [ -e "${outside%/*}" ]; then ng "根に .git があるか ${outside%/*} が在り、worktree の外のパスを作れない"; fi
pass "worktree の外（どの .git の下でもないパス）" "$lock" Write "$outside"
out=$(jq -n --arg f "$tmp/wt/tests/a.sh" '{hook_event_name: "PreToolUse", tool_name: "Read", tool_input: {file_path: $f}}' |
  ANDON_TEST_LOCK=$lock CLAUDE_PROJECT_DIR=$root /bin/sh -c "${hook_cmd:-false}" 2>/dev/null || true)
if [ -n "$hook_cmd" ] && [ -z "$out" ]; then ok "通す: 書かない道具（Read）"; else ng "通さない: 書かない道具（Read）（出力: ${out:-フックが無い}）"; fi
release

# 鍵が外れたあと（ファイルは残り、中身は終わった回の控え）
pass "tests/run が終わって鍵が外れた（控えは残る）" "$lock" Edit "$tmp/wt/tests/a.sh"
# 鍵は持たれているが、控えの pid が終わっている（鍵を取った回が控えを書き直す前）
true &
dead=$!
wait "$dead"
hold "$lock" "$dead" "$tmp/wt"
pass "控えの pid が終わっている" "$lock" Edit "$tmp/wt/tests/a.sh"
release
# 鍵は持たれていないが、控えの pid は生きている（終わった回の pid が別のプロセスに使い回された・回収されずに残った）
sleep 300 &
holders+=("$!")
echo "pid ${holders[-1]} $tmp/wt" >"$lock"
pass "鍵は外れているが、控えの pid は生きている" "$lock" Edit "$tmp/wt/tests/a.sh"
release
# 控えの PWD が symlink を通したパス（書く先は実パス）
hold "$lock" self "$tmp/link"
deny "控えの PWD が symlink を通したパス" "$lock" Edit "$tmp/wt/tests/a.sh"
release
# 鍵のファイルが無い。フックは鍵のファイルを作らない
pass "鍵のファイルが無い" "$tmp/none.lock" Edit "$tmp/wt/tests/a.sh"
if [ ! -e "$tmp/none.lock" ]; then ok "フックは鍵のファイルを作らない"; else ng "フックが鍵のファイルを作った"; fi
# 空白を含む PWD
hold "$tmp/lock2" self "$tmp/sp ace/wt"
deny "空白を含む PWD の worktree" "$tmp/lock2" Edit "$tmp/sp ace/wt/x.sh"
pass "空白を含む PWD とは別の worktree" "$tmp/lock2" Edit "$tmp/wt/tests/a.sh"
release

# 本物の tests/run が書く控えの形で断る。担当の worktree と同じに git worktree add で作り（.git はファイル）、tests/run を写して、
# 走らせる検査の代わりに待つだけの台本を置く
real=$tmp/real
git -C "$tmp/wt-2" -c user.name=t -c user.email=t@example.com commit -q --allow-empty -m init
git -C "$tmp/wt-2" worktree add -q "$real"
if [ -f "$real/.git" ]; then ok "git worktree add の worktree は .git がファイル"; else ng "git worktree add の worktree に .git のファイルが無い"; fi
mkdir -p "$real/tests/lib"
cp tests/run "$real/tests/run"
printf '%s\n' '#!/usr/bin/env bash' 'exec sleep 300' >"$real/tests/lib/run-tests.sh"
ANDON_TEST_LOCK=$tmp/lock3 bash "$real/tests/run" >/dev/null 2>&1 &
holders+=("$!")
for i in $(seq 100); do grep -q '^pid ' "$tmp/lock3" 2>/dev/null && break; sleep 0.1; done
deny "本物の tests/run が鍵を持つ worktree" "$tmp/lock3" Edit "$real/tests/run"
# tests/run にだけ ANDON_TEST_LOCK を渡し、フックの環境は既定の鍵（ここでは無い鍵）を見る
deny "tests/run にだけ渡した ANDON_TEST_LOCK の鍵を、worktree の git の置き場から辿る" "$tmp/none.lock" Edit "$real/tests/run"
pass "本物の tests/run が鍵を持つ worktree とは別の worktree" "$tmp/lock3" Edit "$tmp/wt/tests/a.sh"
pass "tests/run にだけ渡した鍵の回とは別の worktree" "$tmp/none.lock" Edit "$tmp/wt/tests/a.sh"
release
pass "本物の tests/run が止まったあと" "$tmp/lock3" Edit "$real/tests/run"
pass "本物の tests/run が止まったあと（git の置き場に鍵の場所が残る）" "$tmp/none.lock" Edit "$real/tests/run"
# ANDON_TEST_LOCK が相対のパス（tests/run は worktree の根から読む）
ANDON_TEST_LOCK=rel.lock bash "$real/tests/run" >/dev/null 2>&1 &
holders+=("$!")
for i in $(seq 100); do grep -q '^pid ' "$real/rel.lock" 2>/dev/null && break; sleep 0.1; done
deny "tests/run にだけ相対のパスの ANDON_TEST_LOCK を渡した" "$tmp/none.lock" Edit "$real/tests/run"
release
# ANDON_TEST_LOCK を渡さない回は、既定の場所（その worktree の git の置き場の下）に鍵を取る（ADR-0089 決めたこと 4）。
# フックは変えずに、git の置き場に残した鍵の場所から辿って断る。枠の置き場は一時のものを渡す（写しの run-tests.sh は読まない）
dlock=$(git -C "$real" rev-parse --absolute-git-dir)/andon-tests-run.lock
(unset ANDON_TEST_LOCK && export ANDON_TEST_SLOTS=$tmp/slots && exec bash "$real/tests/run") >/dev/null 2>&1 &
holders+=("$!")
for i in $(seq 100); do grep -q '^pid ' "$dlock" 2>/dev/null && break; sleep 0.1; done
if [ "$(cat "$dlock" 2>/dev/null)" = "pid ${holders[-1]} $real" ]; then
  ok "ANDON_TEST_LOCK を渡さない tests/run は、worktree の git の置き場の下に鍵を取って控えを書く"
else
  ng "ANDON_TEST_LOCK を渡さない tests/run が、worktree の git の置き場の下（$dlock）に鍵の控えを書かない: $(cat "$dlock" 2>/dev/null)"
fi
deny "既定の場所（worktree の git の置き場の下）の鍵を持つ回の worktree" "$tmp/none.lock" Edit "$real/tests/run"
pass "既定の場所の鍵を持つ回とは別の worktree" "$tmp/none.lock" Edit "$tmp/wt/tests/a.sh"
release
pass "既定の場所の鍵を持つ回が止まったあと" "$tmp/none.lock" Edit "$real/tests/run"
# clone（.git がディレクトリ）の worktree でも、tests/run にだけ渡した鍵を辿る
mkdir -p "$tmp/wt/tests/lib"
cp tests/run "$tmp/wt/tests/run"
cp "$real/tests/lib/run-tests.sh" "$tmp/wt/tests/lib/run-tests.sh"
ANDON_TEST_LOCK=$tmp/lock4 bash "$tmp/wt/tests/run" >/dev/null 2>&1 &
holders+=("$!")
for i in $(seq 100); do grep -q '^pid ' "$tmp/lock4" 2>/dev/null && break; sleep 0.1; done
deny "clone の worktree で tests/run にだけ渡した ANDON_TEST_LOCK の鍵を辿る" "$tmp/none.lock" Edit "$tmp/wt/tests/a.sh"
pass "clone の worktree の中の入れ子の worktree" "$tmp/none.lock" Edit "$tmp/wt/nested/x.sh"
release
if [ ! -e "$tmp/none.lock" ]; then ok "フックは見る鍵のファイルを作らない（git の置き場から辿った回も）"; else ng "フックが鍵のファイルを作った"; fi

# tests/run を通さずに直に回した台本。鍵は取らない（見る鍵は無い鍵だけ）。台本は自分の pid を SPID に書き、止められたら子の sleep も止める
want=tests/slow.sh
export SPID=$tmp/spid
slow='echo $$ >"$SPID"
trap '\''kill "$c" 2>/dev/null; exit 0'\'' TERM
sleep 300 &
c=$!
wait'
for d in "$tmp/wt" "$tmp/wt-2" "$tmp/wt/nested"; do
  mkdir -p "$d/tests"
  printf '#!/usr/bin/env bash\n%s\n' "$slow" >"$d/tests/slow.sh"
  chmod +x "$d/tests/slow.sh"
done
# start <command…>: 台本を裏で起動し、台本が pid を書くまで待って holders に積む
start() {
  rm -f "$SPID"
  "$@" &
  local i
  for i in $(seq 100); do [ -s "$SPID" ] && break; sleep 0.1; done
  if [ -s "$SPID" ]; then holders+=("$(cat "$SPID")"); else ng "台本が起動しない（$*）"; holders+=("$!"); fi
}
# stop: 最後に積んだ台本を止め、プロセスが消えるまで待つ
stop() {
  local p=${holders[-1]} i
  kill "$p" 2>/dev/null || true
  for i in $(seq 100); do kill -0 "$p" 2>/dev/null || break; sleep 0.1; done
  unset 'holders[-1]'
}
# 出来事を写した形: 検査の台本を Claude Code の裏の Bash から絶対パスで直に回し、その間に同じ worktree を書き換える
start bash "$tmp/wt/tests/slow.sh"
deny "直に回した台本が走る worktree の、その台本を Edit で書き換える" "$tmp/none.lock" Edit "$tmp/wt/tests/slow.sh"
deny "直に回した台本が走る worktree の、ほかのファイルを Write で書く" "$tmp/none.lock" Write "$tmp/wt/internal/gate/gate.go"
pass "直に回した台本が走る worktree とは別の、名前の頭が同じ worktree" "$tmp/none.lock" Edit "$tmp/wt-2/x.sh"
pass "直に回した台本が走る worktree の中の入れ子の worktree" "$tmp/none.lock" Edit "$tmp/wt/nested/x.sh"
stop
pass "直に回した台本が終わったあと" "$tmp/none.lock" Edit "$tmp/wt/tests/slow.sh"
# 同じ種類の起動の形
start sh -c 'cd "$1" && exec bash tests/slow.sh' _ "$tmp/wt"
deny "worktree の中から相対のパスで回した台本" "$tmp/none.lock" Edit "$tmp/wt/tests/slow.sh"
stop
start sh -c 'cd "$1" && exec ./tests/slow.sh' _ "$tmp/wt"
deny "shebang で直に実行した台本" "$tmp/none.lock" Edit "$tmp/wt/tests/slow.sh"
stop
start sh -c 'bash "$1" | cat' _ "$tmp/wt/tests/slow.sh"
deny "パイプの途中で回した台本" "$tmp/none.lock" Edit "$tmp/wt/tests/slow.sh"
stop
start sh "$tmp/wt/tests/slow.sh"
deny "sh（dash）で回した台本" "$tmp/none.lock" Edit "$tmp/wt/tests/slow.sh"
stop
start bash "$tmp/link/tests/slow.sh"
deny "symlink を通したパスで回した台本" "$tmp/none.lock" Edit "$tmp/wt/tests/slow.sh"
stop
start sh -c 'exec bash -s -- --shape <"$1"' _ "$tmp/wt/tests/slow.sh"
deny "標準入力から bash -s で読ませた台本" "$tmp/none.lock" Edit "$tmp/wt/AGENTS.md"
stop
start sh -c 'exec sh <"$1"' _ "$tmp/wt/tests/slow.sh"
deny "標準入力から sh（dash）で読ませた台本" "$tmp/none.lock" Edit "$tmp/wt/AGENTS.md"
stop
start bash -c 'ulimit -n 64 && exec bash "$1"' _ "$tmp/wt/tests/slow.sh"
deny "開いている数の上限が 256 より小さい bash の台本（fd 255 でない）" "$tmp/none.lock" Edit "$tmp/wt/tests/slow.sh"
stop
# 別の worktree・入れ子の worktree の台本は数えない
start bash "$tmp/wt-2/tests/slow.sh"
pass "名前の頭が同じ別の worktree で台本が走る" "$tmp/none.lock" Edit "$tmp/wt/tests/a.sh"
stop
start bash "$tmp/wt/nested/tests/slow.sh"
pass "入れ子の worktree で台本が走る（書く先は外の worktree）" "$tmp/none.lock" Edit "$tmp/wt/tests/a.sh"
deny "入れ子の worktree で台本が走る（書く先も入れ子の worktree）" "$tmp/none.lock" Edit "$tmp/wt/nested/tests/slow.sh"
stop
# シェルでないプロセスが worktree のファイルを開いている・台本を持たないシェルの cwd が worktree の中
bash -c 'exec 10<"$1"; exec sleep 300' _ "$tmp/wt/tests/a.sh" &
holders+=("$!")
for i in $(seq 100); do
  case $(readlink "/proc/${holders[-1]}/exe" 2>/dev/null || true) in */sleep) break ;; esac
  sleep 0.1
done
if [ "$(readlink "/proc/${holders[-1]}/fd/10" 2>/dev/null || true)" != "$(cd "$tmp/wt" && pwd -P)/tests/a.sh" ]; then
  ng "sleep が worktree のファイルを fd 10 で開いていない"
fi
pass "シェルでないプロセス（sleep）が worktree のファイルを fd 10 で開いている" "$tmp/none.lock" Edit "$tmp/wt/tests/a.sh"
stop
sh -c 'cd "$1" && exec bash -c "trap '\''kill \$c; exit 0'\'' TERM; sleep 300 & c=\$!; wait"' _ "$tmp/wt" &
holders+=("$!")
for i in $(seq 100); do [ "$(readlink "/proc/${holders[-1]}/cwd" 2>/dev/null || true)" = "$(cd "$tmp/wt" && pwd -P)" ] && break; sleep 0.1; done
pass "台本を持たないシェル（bash -c）の cwd が worktree の中" "$tmp/none.lock" Edit "$tmp/wt/tests/a.sh"
stop
bash -c 'exec 10<"$1"; trap "kill \$c; exit 0" TERM; sleep 300 & c=$!; wait' _ "$tmp/wt/tests/a.sh" &
holders+=("$!")
for i in $(seq 100); do [ -n "$(readlink "/proc/${holders[-1]}/fd/10" 2>/dev/null || true)" ] && break; sleep 0.1; done
pass "台本を持たない bash（bash -c）が worktree のファイルを exec 10< で開いている" "$tmp/none.lock" Edit "$tmp/wt/AGENTS.md"
stop

# tests/isolation を直に回す回。写す段は本体の台本で走るので断り、写し終えて写しの中の台本へ移ったあと（十数分の検査の間）は通す。
# この repo の tests/isolation を偽の repo（tests/isolation と偽の tests/lib/run-tests.sh だけ）に置き、偽の mise・go・kanban で回す。
# 偽の kanban は写す段の途中（番兵の kanban を作る所）で止まり、偽の run-tests.sh は検査を回す段で止まる。止まった所でフックに当てる。
# 一時の置き場が作業ツリーの外の回と、中の回（写しも作業ツリーの中の、自分の .git を持つ入れ子の repo になる）の2つ
want=tests/isolation
iso=$tmp/iso
isrc=$iso/src
mkdir -p "$iso/bin" "$isrc/tests/lib"
cp tests/isolation "$isrc/tests/isolation"
cat >"$isrc/tests/lib/run-tests.sh" <<'EOF'
#!/usr/bin/env bash
printf '%s\n' "$*" >"$ISO_STATE/args"
: >"$ISO_STATE/testing"
for i in $(seq 600); do [ -e "$ISO_STATE/go-on" ] && exit 0; sleep 0.1; done
exit 1
EOF
git -C "$isrc" init -q
git -C "$isrc" add -A
git -C "$isrc" -c user.name=t -c user.email=t@example.com commit -qm base
printf '#!/usr/bin/env bash\ncase "$1" in env) echo /nonexistent ;; esac\nexit 0\n' >"$iso/bin/go"
printf '#!/usr/bin/env bash\n[ "$1 $2" = "which go" ] || exit 1\necho "$(dirname "$0")/go"\n' >"$iso/bin/mise"
cat >"$iso/bin/kanban" <<'EOF'
#!/usr/bin/env bash
[ "$1" = init ] || exit 0
: >"$ISO_STATE/copying"
for i in $(seq 600); do [ -e "$ISO_STATE/copied" ] && exit 0; sleep 0.1; done
exit 1
EOF
chmod +x "$iso/bin/go" "$iso/bin/mise" "$iso/bin/kanban"
# waitfor <ファイル> <pid>: ファイルができるまで待つ。先にプロセスが終わるか、30 秒で 1
waitfor() {
  local i
  for i in $(seq 300); do
    [ -e "$1" ] && return 0
    kill -0 "$2" 2>/dev/null || return 1
    sleep 0.1
  done
  return 1
}
n=0
for c in "外:$iso/tmp-out" "中:$isrc/.tmp"; do
  n=$((n + 1))
  where=${c%%:*} td=${c#*:} st=$iso/state-$n
  mkdir -p "$td" "$st"
  ISO_STATE=$st PATH="$iso/bin:$PATH" TMPDIR=$td bash "$isrc/tests/isolation" tests/x.sh >"$st/log" 2>&1 &
  ipid=$!
  holders+=("$ipid")
  if ! waitfor "$st/copying" "$ipid"; then
    ng "tests/isolation（一時の置き場は作業ツリーの$where）が写す段の途中の kanban まで来ない: $(cat "$st/log")"
    stop
    continue
  fi
  deny "tests/isolation が写している間（一時の置き場は作業ツリーの$where）の、本体の台本" "$tmp/none.lock" Edit "$isrc/tests/isolation"
  deny "tests/isolation が写している間（一時の置き場は作業ツリーの$where）の、ほかのファイル" "$tmp/none.lock" Write "$isrc/AGENTS.md"
  : >"$st/copied"
  if ! waitfor "$st/testing" "$ipid"; then
    wait "$ipid" 2>/dev/null || true
    unset 'holders[-1]'
    if grep -q 'atime が動かない' "$st/log"; then
      echo "skip tests/isolation の写し終えたあと（一時の置き場は作業ツリーの$where。atime が動かない置き場で、検査を回す段まで来ない）"
    else
      ng "tests/isolation（一時の置き場は作業ツリーの$where）が写し終えたあと、検査を回す段まで来ない: $(cat "$st/log")"
    fi
    continue
  fi
  copies=("$td"/tmp.*/ws/.ghq/example.com/owner/andon)
  pass "tests/isolation が写し終えて、写しの中の台本で検査を回している間（一時の置き場は作業ツリーの$where）の、本体の台本" "$tmp/none.lock" Edit "$isrc/tests/isolation"
  pass "tests/isolation が写し終えて、写しの中の台本で検査を回している間（一時の置き場は作業ツリーの$where）の、ほかのファイル" "$tmp/none.lock" Write "$isrc/AGENTS.md"
  # 通すのは、走る台本が写しの中へ移ったから（フックが見落としたからではない）。tests/isolation のプロセスは写しの中の台本を開いて走り、
  # 写しの中への書き込みは断る（断る理由が名指すのは、写しの中で走る tests/isolation か偽の run-tests.sh のどちらか）
  if [ "${#copies[@]}" = 1 ] && [ -d "${copies[0]}/.git" ]; then
    if [ "$(readlink "/proc/$ipid/fd/255" 2>/dev/null || true)" = "$(cd "${copies[0]}" && pwd -P)/tests/isolation" ]; then
      ok "tests/isolation のプロセスは、写し終えたあと写しの中の台本を開いて走る（一時の置き場は作業ツリーの$where）"
    else
      ng "tests/isolation のプロセスが、写し終えたあと写しの中の台本を開いて走らない（一時の置き場は作業ツリーの$where。fd 255: $(readlink "/proc/$ipid/fd/255" 2>/dev/null || true)）"
    fi
    want="台本 tests/"
    deny "tests/isolation が写しの中の台本で検査を回している間（一時の置き場は作業ツリーの$where）の、写しの中の台本" "$tmp/none.lock" Edit "${copies[0]}/tests/isolation"
    want=tests/isolation
  else
    ng "tests/isolation（一時の置き場は作業ツリーの$where）の repo の写しが1つに決まらない: ${copies[*]}"
  fi
  # 写しの中の台本へ移っても、渡した検査の名前は検査を回す段に届く
  if [ "$(cat "$st/args" 2>/dev/null)" = tests/x.sh ]; then
    ok "tests/isolation（一時の置き場は作業ツリーの$where）は写しの中の台本へ移っても、渡した検査（tests/x.sh）を検査を回す段へ渡す"
  else
    ng "tests/isolation（一時の置き場は作業ツリーの$where）が写しの中の台本へ移ったあと、渡した検査（tests/x.sh）を検査を回す段へ渡さない: $(cat "$st/args" 2>/dev/null)"
  fi
  : >"$st/go-on"
  rc=0
  wait "$ipid" || rc=$?
  unset 'holders[-1]'
  if [ "$rc" = 0 ] && grep -qxF 'ok   番兵のファイルは読まれなかった' "$st/log"; then
    ok "tests/isolation（一時の置き場は作業ツリーの$where）は写しの中の台本へ移っても、番兵の突き合わせまで回して 0 で終わる"
  else
    ng "tests/isolation（一時の置き場は作業ツリーの$where）が写しの中の台本へ移ったあと、番兵の突き合わせまで回して 0 で終わらない（exit $rc）: $(cat "$st/log")"
  fi
  left=$(ls -A "$td")
  if [ -z "$left" ]; then
    ok "tests/isolation（一時の置き場は作業ツリーの$where）は写しの中の台本へ移っても、終わりに一時の置き場を片付ける"
  else
    ng "tests/isolation（一時の置き場は作業ツリーの$where）が写しの中の台本へ移ったあと、一時の置き場を残した: $left"
  fi
done
# --in-copy は写す段が作った置き場の中の台本からだけ受け、渡された置き場を消さない
mkdir -p "$iso/victim/ws"
: >"$iso/victim/tools"
rc=0
out=$(bash "$isrc/tests/isolation" --in-copy "$iso/victim" 2>&1) || rc=$?
if [ "$rc" = 2 ] && grep -qF 'FAIL --in-copy は、写す段が作った一時の置き場の中の tests/isolation からだけ打てる' <<<"$out" && [ -f "$iso/victim/tools" ]; then
  ok "tests/isolation --in-copy を写しの外の台本で打つと、渡された置き場を消さずに 2 で断る"
else
  ng "tests/isolation --in-copy を写しの外の台本で打つと、2 で断らないか、渡された置き場を消す（exit $rc）: $out"
fi

exit "$fail"
