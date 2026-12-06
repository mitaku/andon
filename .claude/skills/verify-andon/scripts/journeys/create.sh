#!/usr/bin/env bash
# プロジェクトを立てる（features/create.md）。切り離したセルの repo で、オーナーと同じく andon project create を端末でなく打つ。
# repo の clone は先に一時の GHQ_ROOT に置き、ghq get（ネットワーク）を打たせない。
# dispatcher の置き場合わせは偽の hc に届き、本物の dispatcher には触れない（偽の hc get dispatcher は Gone を返す）。
set -uo pipefail
. "$(dirname "$0")/../sandbox.sh"

export ANDON_WORKSPACE=$tmp/ws GHQ_ROOT=$tmp/ghq
mkdir -p "$ANDON_WORKSPACE/projects"
repo=github.com/example/sample-site
git init -q "$GHQ_ROOT/$repo" && git -C "$GHQ_ROOT/$repo" commit -q --allow-empty -m init
slug=verify-$$
p=$ANDON_WORKSPACE/projects/$slug
echo '{"state":"exited","labels":{}}' >"$tmp/hc/dispatcher.json"

# cr-role-refuse: 役の端末（ラベル role=）では打てず、何も作らない
echo '{"labels":{"role":"chief-of-staff"}}' >"$tmp/hc/tc.json"
step "cr-role-refuse: Chief of Staff の端末で打つ" env HC_TERMINAL_ID=tc "$andon" project create "$slug" --repo "$repo" </dev/null \
  && fail "cr-role-refuse: 役の端末で create が通った" \
  || { [ ! -e "$p" ] && ok "cr-role-refuse: 役の端末では断り、projects/$slug を作らない" || fail "cr-role-refuse: 断ったのに projects/$slug が在る"; }

# cr-create: オーナーの端末（役のラベルの無い端末）で打つと、kanban・project.json の下書き・AGENTS.md ができる
echo '{"labels":{}}' >"$tmp/hc/to.json"
step "cr-create: オーナーの端末で打つ" env HC_TERMINAL_ID=to "$andon" project create "$slug" --repo "$repo" --prefix VC --title "$run のプロジェクト" </dev/null
rc=$?
echo "  | projects/$slug: $(cd "$p" 2>/dev/null && find . -maxdepth 2 | sort | tr '\n' ' ')"
jq -c . "$p/project.json" 2>/dev/null | sed 's/^/  project.json: /'
[ "$rc" = 0 ] && [ -f "$p/kanban/config.yaml" ] && [ -f "$p/AGENTS.md" ] \
  && jq -e --arg r "$repo" '.project.prefix == "VC" and .repos == [$r] and (.delegation == null) and any(.signals[]; .source == "github-ci")' "$p/project.json" >/dev/null \
  && ok "cr-create: kanban・委譲の無い project.json の下書き（prefix・repos・CI の信号の行）・AGENTS.md ができる" \
  || fail "cr-create: 終了コード $rc か、作ったものが足りないか形が違う"
# 作った kanban を別の口（kanban の CLI）で読み直す: 課題を足すと接頭字 VC の番号になる
id=$(cd "$p" && KANBAN_ROOT=$p HC_TERMINAL_ID=to "$kanban" add "$run の最初の課題" --repo "$repo" 2>&1)
echo "  | kanban add: $id"
[[ "$id" == VC-* ]] && ok "cr-create: 作った kanban に課題を足すと $id（接頭字 VC）になる" || fail "cr-create: 作った kanban に接頭字 VC の課題を足せない"
grep -q '^hc run --bg .*--name dispatcher .* dispatcher run$' "$tmp/hc.calls" \
  && ok "cr-create: dispatcher が無いので、置き場を合わせて hc run で andon dispatcher run を起動しようとした（偽の hc に届いた）" \
  || fail "cr-create: dispatcher の置き場合わせの hc run が無い"

# cr-list: andon project list が、立てたプロジェクトの slug を1行で出す（読むだけ）
step "cr-list: andon project list を打つ" "$andon" project list
[ "$(cat "$tmp/step.out")" = "$slug" ] && ok "cr-list: andon project list が立てた $slug だけを1行で出す" \
  || fail "cr-list: andon project list の出力が $slug の1行でない"

# cr-exists-refuse: 同じ slug を打ち直すと、何も変えずに断る
s0=$(find "$p" -type f -exec sha256sum {} + | sort)
step "cr-exists-refuse: 同じ slug を打ち直す" env HC_TERMINAL_ID=to "$andon" project create "$slug" </dev/null \
  && fail "cr-exists-refuse: 在る slug で create が通った" \
  || { grep -qF "projects/$slug が既にある" "$tmp/step.out" && [ "$s0" = "$(find "$p" -type f -exec sha256sum {} + | sort)" ] \
    && ok "cr-exists-refuse: 在る slug は断り、projects/$slug の中身を変えない" || fail "cr-exists-refuse: 理由が違うか、中身が変わった"; }

# cr-prefix-refuse: 別の slug でも、ほかのプロジェクトと同じ接頭字は断り、何も作らず ghq も打たない（ADR-0069 決めたこと 3）。
# 判定は条件ごとに分けて出す（地図の照らす条件の表の行ごとに、理由の文が違う）
# repo は clone の無いもの。断らなければ ghq get に届くので、偽の ghq で打ったかを見る（ネットワークへ出ない）
mkdir -p "$tmp/ghqbin"
printf '#!/bin/sh\necho "$*" >>"%s"\nexit 1\n' "$tmp/ghq.log" >"$tmp/ghqbin/ghq"
chmod +x "$tmp/ghqbin/ghq"
: >"$tmp/ghq.log"
pr=$ANDON_WORKSPACE/projects
step "cr-prefix-refuse: 立てたプロジェクトと同じ接頭字 VC を、別の slug で渡す" env HC_TERMINAL_ID=to PATH="$tmp/ghqbin:$PATH" "$andon" project create "$slug-prefix" --prefix VC --repo github.com/example/other </dev/null
rc=$?
pf=0
[ "$rc" = 1 ] && [ ! -e "$pr/$slug-prefix" ] || { fail "cr-prefix-refuse: 渡した接頭字 VC が重なっても断らない（終了コード $rc）"; pf=1; }
grep -qF "projects/$slug が使っている" "$tmp/step.out" && grep -qF -- '--prefix' "$tmp/step.out" \
  || { fail "cr-prefix-refuse: 断りの行に相手の projects/$slug か --prefix が無い"; pf=1; }
[ ! -s "$tmp/ghq.log" ] || { fail "cr-prefix-refuse: 重なったのに repo を取りに行った（ghq: $(cat "$tmp/ghq.log")）"; pf=1; }
[ "$pf" = 1 ] || ok "cr-prefix-refuse: 渡した接頭字が重なると、相手の slug と --prefix を出して断り、projects/$slug-prefix を作らず ghq も打たない"
# 端末でなく接頭字を渡さないとき、既定（v-c → VC）が重なれば断る。既定を替えない
step "cr-prefix-refuse: 既定の接頭字が VC になる slug を、接頭字を渡さずに打つ" env HC_TERMINAL_ID=to "$andon" project create v-c </dev/null
rc=$?
[ "$rc" = 1 ] && [ ! -e "$pr/v-c" ] && grep -qF "接頭字 VC は projects/$slug が使っている" "$tmp/step.out" \
  && ok "cr-prefix-refuse: 端末でなく既定の接頭字 VC が重なると断り、既定を替えない" \
  || fail "cr-prefix-refuse: 端末でなく既定の接頭字 VC が重なっても断らない（終了コード $rc）"
rm -rf "$pr/v-c"
# project.json だけの相手（commit の前の下書き）も相手にする
mkdir -p "$pr/pj-only"
echo '{"version": 1, "project": {"title": "pj", "prefix": "PJ"}, "repos": []}' >"$pr/pj-only/project.json"
step "cr-prefix-refuse: project.json だけの相手と同じ接頭字 PJ を渡す" env HC_TERMINAL_ID=to "$andon" project create "$slug-pj" --prefix PJ </dev/null
rc=$?
[ "$rc" = 1 ] && [ ! -e "$pr/$slug-pj" ] && grep -qF 'projects/pj-only が使っている' "$tmp/step.out" \
  && ok "cr-prefix-refuse: project.json だけの相手の接頭字 PJ も断る" \
  || fail "cr-prefix-refuse: project.json だけの相手の接頭字 PJ を断らない（終了コード $rc）"
rm -rf "$pr/pj-only" "$pr/$slug-pj"
# prefix の行の無い config.yaml は kanban の既定の W と読む
mkdir -p "$pr/w-only/kanban"
printf 'version: 3\n' >"$pr/w-only/kanban/config.yaml"
step "cr-prefix-refuse: prefix の行の無い kanban の相手に --prefix W を渡す" env HC_TERMINAL_ID=to "$andon" project create "$slug-w" --prefix W </dev/null
rc=$?
[ "$rc" = 1 ] && [ ! -e "$pr/$slug-w" ] && grep -qF 'projects/w-only が使っている' "$tmp/step.out" \
  && ok "cr-prefix-refuse: prefix の行の無い config.yaml を W と読んで断る" \
  || fail "cr-prefix-refuse: prefix の行の無い config.yaml を W と読まない（終了コード $rc）"
rm -rf "$pr/w-only" "$pr/$slug-w"
# 相手の config.yaml が壊れていれば、重なりを確かめられないので、そのファイルの名前を出して断る
mkdir -p "$pr/broken/kanban"
printf 'version: 3\nprefix: [VB\n' >"$pr/broken/kanban/config.yaml"
step "cr-prefix-refuse: 壊れた config.yaml の相手があるセルで、重ならない接頭字 QB を渡す" env HC_TERMINAL_ID=to "$andon" project create "$slug-b" --prefix QB </dev/null
rc=$?
[ "$rc" = 1 ] && [ ! -e "$pr/$slug-b" ] && grep -qF 'projects/broken/kanban/config.yaml が読めない' "$tmp/step.out" \
  && ok "cr-prefix-refuse: 読めない相手の config.yaml の名前を出して断る" \
  || fail "cr-prefix-refuse: 読めない相手のファイルの名前を出して断らない（終了コード $rc）"
rm -rf "$pr/broken" "$pr/$slug-b"
# 確かめから書き終えるまでは、ほかの andon project create と1つずつ。鍵を持たれている間に打つと、1行知らせて外れるまで待ち、
# 外れたら確かめ直して、鍵を持ったまま作る。待ったかは経った秒で見ない（tests/andon-issue.sh の lock_wait_run と同じ形）。
# 鍵を持つ側は鍵を取った印を置き、放す合図まで持つ（上限 300 秒）。andon が /proc/locks に鍵を待って止まる行（「->」の行）を出す
# まで待ち（上限 60 秒）、待ちの行をさらに 10 回見るまで（0.1 秒おき）、andon が生きていて projects/<slug> をまだ作っていないことを
# 見る。待ちの行は正しく待つ命令でも一瞬消える（待ちの途中でシグナルを受けるとカーネルが外して入れ直す）ので、続けて 50 回
# 消えたときだけ鍵の前から離れたと読む。知らせの1行も放す前に見る（待ち終わってから出す andon を通さない）
lock=${XDG_STATE_HOME:-$HOME/.local/state}/andon/project-create.lock
mkdir -p "$(dirname "$lock")"
alive() { local s; s=$(cat "/proc/$1/stat" 2>/dev/null) || return 1; s=${s##*) }; [ "${s%% *}" != Z ]; }
# descends <pid> <祖先の pid>: pid が祖先そのものか、その子孫か（$andon が包みのスクリプトでもよい）
descends() {
  local p=$1 s
  while [ -n "$p" ] && [ "$p" -gt 1 ]; do
    [ "$p" != "$2" ] || return 0
    s=$(cat "/proc/$p/stat" 2>/dev/null) || return 1
    s=${s##*) }; s=${s#* }; p=${s%% *}
  done
  return 1
}
# waiting_now <inode> <pid>: いま /proc/locks に、inode を待って止まっている FLOCK の行（「->」の行）があり、その pid が pid
# そのものかその子孫か。プロセスの名前や開いた fd では見ない（鍵を一度だけ試して放したプロセスも同じ名前と fd を持てる）
waiting_now() {
  local arrow kind pid id
  while read -r _ arrow kind _ _ pid id _; do
    if [ "$arrow $kind" = '-> FLOCK' ] && [ "${id##*:}" = "$1" ] && descends "$pid" "$2"; then return 0; fi
  done </proc/locks
  return 1
}
# holding_now <inode> <pid>: いま /proc/locks に、inode の鍵を持っている FLOCK の行（「->」の無い行）があり、その pid が pid
# そのものかその子孫か
holding_now() {
  local kind pid id
  while read -r _ kind _ _ pid id _; do
    if [ "$kind" = FLOCK ] && [ "${id##*:}" = "$1" ] && descends "$pid" "$2"; then return 0; fi
  done </proc/locks
  return 1
}
# lock_hold: 裏で鍵を取らせ（pid は lp）、取った印を待つ（上限 30 秒）。取れなければ fail を出して 1
lock_hold() {
  rm -f "$tmp/lock.held" "$tmp/lock.release"
  flock "$lock" sh -c ': >"$1"; i=0; while [ ! -e "$2" ]; do i=$((i + 1)); [ "$i" -le 3000 ] || exit 1; sleep 0.1; done' \
    _ "$tmp/lock.held" "$tmp/lock.release" &
  lp=$!
  for _ in $(seq 300); do
    if [ -e "$tmp/lock.held" ] || ! alive "$lp"; then break; fi
    sleep 0.1
  done
  [ ! -e "$tmp/lock.held" ] || { ino=$(stat -c %i "$lock"); return 0; }
  kill "$lp" 2>/dev/null
  fail "cr-prefix-refuse: 鍵を持つ側が $lock の鍵を 30 秒で取らない（道の前提が崩れた）"
  return 1
}
# lock_wait <説明> <slug> <prefix> <引数…>: 鍵を持たれている間に andon project create を裏で起動し（pid は ap、出力は
# $tmp/lock.out。PATH は $lpath）、待ちの行・待つ間に作らないこと・知らせの1行を見る。外れたら lmiss（待たない）・lmade（作った）・
# lquiet（知らせない）に理由を置いて andon を止める。鍵はまだ放さない
lock_wait() {
  local what=$1 s=$2 p=$3 waited= gone=0; shift 3
  lmiss= lmade= lquiet= seen=0
  echo "-- cr-prefix-refuse: $what（裏で起動し、鍵を待つのを /proc/locks で見る）"
  echo "\$ env HC_TERMINAL_ID=to $andon project create $s --prefix $p $*"
  env HC_TERMINAL_ID=to PATH="$lpath" "$andon" project create "$s" --prefix "$p" "$@" </dev/null >"$tmp/lock.out" 2>&1 &
  ap=$!
  for _ in $(seq 600); do
    if waiting_now "$ino" "$ap"; then waited=1; break; fi
    alive "$ap" || break
    sleep 0.1
  done
  if [ -z "$waited" ]; then
    if alive "$ap"; then lmiss='60 秒経っても待ちの行が出ない'; else lmiss='待ちの行が出ないまま andon が終わった'; fi
  fi
  while [ -z "$lmiss$lmade" ] && [ "$seen" -lt 10 ]; do
    if ! alive "$ap"; then
      lmiss="andon が鍵を待ったまま終わった（待ちの行を $seen 回見たあと）"
    elif [ -e "$pr/$s" ]; then
      lmade="待ちの行を $seen 回見たあと"
    elif waiting_now "$ino" "$ap"; then
      seen=$((seen + 1)) gone=0
    else
      gone=$((gone + 1))
      [ "$gone" -lt 50 ] || lmiss='andon が鍵の前から離れた（待ちの行が続けて 50 回無い）'
    fi
    sleep 0.1
  done
  if [ -z "$lmiss$lmade" ] && ! grep -qF 'ほかの andon project create が終わるのを待つ' "$tmp/lock.out"; then
    lquiet="待ちの行を $seen 回見たあと"
  fi
  if [ -n "$lmiss$lmade$lquiet" ]; then
    pkill -P "$ap" 2>/dev/null
    kill "$ap" 2>/dev/null
  fi
  echo "  | 放す前に、待ちの行を $seen 回見た"
}
# lock_release: 放す合図を置き、鍵を持つ側の終了コードを lrc に置く（0 でなければ、合図の前に上限で抜けた）
lock_release() { : >"$tmp/lock.release"; wait "$lp"; lrc=$?; }
# lock_end: andon の終わりを待ち、終了コードを rc に置いて出力を証拠に出す
lock_end() { wait "$ap"; rc=$?; sed 's/^/  | /' "$tmp/lock.out"; echo "  終了コード $rc"; }
# lock_judge <slug>: 鍵の前の判定を出す。どれかが外れたら 1
lock_judge() {
  local bad=
  [ -z "$lmiss" ] || { fail "cr-prefix-refuse: 鍵を持たれている間に待たない（$lmiss）"; bad=1; }
  [ -z "$lmade" ] || { fail "cr-prefix-refuse: 鍵を待つ間に projects/$1 を作った（$lmade）"; bad=1; }
  [ -z "$lquiet" ] || { fail "cr-prefix-refuse: 鍵を待つ間に、待つことを知らせる1行を出さない（$lquiet）"; bad=1; }
  [ "$lrc" = 0 ] || { fail "cr-prefix-refuse: 鍵を持つ側が、放す合図の前に上限で抜けた（終了コード $lrc）"; bad=1; }
  [ -z "$bad" ]
}

# 作る回: clone の無い repo を渡し、偽の ghq get と偽の kanban init を合図まで止める。どちらも鍵の中（確かめ直しのあと）で打つので、
# 止めている間に andon（かその子孫）が鍵を持つ行が /proc/locks に在るかを見る。kanban init は config.yaml（ほかの andon project create が
# 接頭字を読む所）を書き終えてから止める。鍵の外れを待つだけで鍵を持たずに作る andon も、clone のあと config.yaml を書く前に鍵を放す
# andon も通さない
mkdir -p "$tmp/lockghq"
cat >"$tmp/lockghq/ghq" <<EOF
#!/bin/sh
# 偽の ghq: get を打たれた印を置き、合図まで止まってから（上限 300 秒）、clone の代わりに空の repo を作る
[ "\$1" = get ] || exit 1
: >"$tmp/ghq.held"
i=0; while [ ! -e "$tmp/ghq.go" ]; do i=\$((i + 1)); [ "\$i" -le 3000 ] || exit 1; sleep 0.1; done
git init -q "$GHQ_ROOT/\$2"
EOF
cat >"$tmp/lockghq/kanban" <<EOF
#!/bin/sh
# 偽の kanban: 本物を打ち、init のときだけ、書き終えた印を置いて合図まで止まる（上限 300 秒）
"$kanban" "\$@" || exit \$?
[ "\$1" = init ] || exit 0
: >"$tmp/kinit.held"
i=0; while [ ! -e "$tmp/kinit.go" ]; do i=\$((i + 1)); [ "\$i" -le 3000 ] || exit 1; sleep 0.1; done
EOF
chmod +x "$tmp/lockghq/ghq" "$tmp/lockghq/kanban"
rm -f "$tmp/ghq.held" "$tmp/ghq.go" "$tmp/kinit.held" "$tmp/kinit.go"
# stalled <印>: 印が置かれるか andon が終わるまで待つ（上限 60 秒）。印が在れば 0
stalled() {
  for _ in $(seq 600); do
    if [ -e "$1" ] || ! alive "$ap"; then break; fi
    sleep 0.1
  done
  [ -e "$1" ]
}
lpath="$tmp/lockghq:$PATH"
if lock_hold; then
  lock_wait "鍵を持たれている間に、重ならない接頭字 LK で打つ" "$slug-lock" LK --repo github.com/example/lock-repo
  lock_release
  lnolock=
  if [ -z "$lmiss$lmade$lquiet" ] && stalled "$tmp/ghq.held"; then
    if ! holding_now "$ino" "$ap"; then
      lnolock='ghq get の間に、andon が鍵を持つ行が /proc/locks に無い'
    else
      : >"$tmp/ghq.go"
      if ! stalled "$tmp/kinit.held"; then
        lnolock='ghq get のあと、kanban init を打たないまま andon が終わった'
      elif ! holding_now "$ino" "$ap"; then
        lnolock='kanban init が config.yaml を書き終えたとき、andon が鍵を持つ行が /proc/locks に無い'
      fi
    fi
  fi
  : >"$tmp/ghq.go"
  : >"$tmp/kinit.go"
  lock_end
  if lock_judge "$slug-lock"; then
    pf=
    [ -z "$lnolock" ] || { fail "cr-prefix-refuse: 鍵を持たずに作った（$lnolock）"; pf=1; }
    [ "$rc" = 0 ] && [ -f "$pr/$slug-lock/kanban/config.yaml" ] && [ -e "$tmp/ghq.held" ] || { fail "cr-prefix-refuse: 鍵が外れたあとに作らない（終了コード $rc）"; pf=1; }
    [ -n "$pf" ] || ok "cr-prefix-refuse: ほかの andon project create が鍵を持つ間は、1行知らせて作らずに待ち、鍵が外れてから鍵を持ったまま作る"
  fi
fi

# 確かめ直す回: andon が鍵を待つ間に、同じ接頭字 RK の相手（project.json だけ）を足してから放す。鍵が外れたら確かめ直して、
# 相手の slug を出して断り、projects/<slug> を作らない
lpath=$PATH
if lock_hold; then
  lock_wait "鍵を待つ間に同じ接頭字 RK の相手ができる" "$slug-relk" RK
  if [ -z "$lmiss$lmade$lquiet" ]; then
    mkdir -p "$pr/$slug-rival"
    echo '{"version": 1, "project": {"title": "rival", "prefix": "RK"}, "repos": []}' >"$pr/$slug-rival/project.json"
  fi
  lock_release
  lock_end
  if lock_judge "$slug-relk"; then
    [ "$rc" = 1 ] && [ ! -e "$pr/$slug-relk" ] && grep -qF "projects/$slug-rival が使っている" "$tmp/lock.out" \
      && ok "cr-prefix-refuse: 鍵を待つ間に同じ接頭字の相手ができると、鍵が外れてから確かめ直して断り、作らない" \
      || fail "cr-prefix-refuse: 鍵を待つ間にできた同じ接頭字 RK の相手を確かめ直さない（終了コード $rc）"
  fi
fi
rm -rf "${pr:?}/$slug-rival" "${pr:?}/$slug-relk"

# 断ることは、葉の使い方（--help）と葉の一覧（andon help --all）にも出る
step "cr-prefix-refuse: andon project create --help を打つ" "$andon" project create --help
grep -qF '同じ接頭字を使っていれば' "$tmp/step.out" && ok "cr-prefix-refuse: --help が、同じ接頭字なら止まると言う" \
  || fail "cr-prefix-refuse: --help に、同じ接頭字なら止まることが無い"
step "cr-prefix-refuse: andon help --all を打つ" "$andon" help --all
grep -E 'project create.*接頭字がほかのプロジェクトと重なれば断る' "$tmp/step.out" >/dev/null && ok "cr-prefix-refuse: andon help --all の project create の行が、接頭字が重なれば断ると言う" \
  || fail "cr-prefix-refuse: andon help --all の project create の行に、重なれば断ることが無い"

# cr-not-andon: 名前が andon でない写し（go test のバイナリを真似る）で打つと、kanban は作るが dispatcher は起動せず、理由を1行出す
mkdir -p "$tmp/copy"
cp "$(readlink -f "$andon")" "$tmp/copy/andon-copy"
n0=$(grep -c ' dispatcher run$' "$tmp/hc.calls")
step "cr-not-andon: 名前が andon でない写しで打つ" env HC_TERMINAL_ID=to "$tmp/copy/andon-copy" project create "$slug-copy" </dev/null
rc=$?
n1=$(grep -c ' dispatcher run$' "$tmp/hc.calls")
if [ "$rc" != 0 ] || [ ! -f "$p-copy/kanban/config.yaml" ]; then
  fail "cr-not-andon: 終了コード $rc か、kanban ができていない"
elif [ "$n1" != "$n0" ]; then
  fail "cr-not-andon: 名前が andon でない写しで dispatcher を起動しようとした"
elif ! grep -qF 'andon のバイナリでないので dispatcher を起動しない' "$tmp/step.out"; then
  fail "cr-not-andon: 起動しない理由の行が無い"
else
  ok "cr-not-andon: 名前が andon でない写しでは、kanban を作り、dispatcher を起動せずに理由を1行出す"
fi
# 同じ写しの andon dispatcher run --once は見回らない。守りが無くても本物の kanban を回さないよう、空のセルの repo と控えの置き場に向ける
mkdir -p "$tmp/copy/ws" "$tmp/copy/state"
c0=$(wc -l <"$tmp/hc.calls")
step "cr-not-andon: 名前が andon でない写しで dispatcher run --once を打つ" env ANDON_WORKSPACE="$tmp/copy/ws" XDG_STATE_HOME="$tmp/copy/state" "$tmp/copy/andon-copy" dispatcher run --once </dev/null
rc=$?
if [ "$rc" = 1 ] && grep -qF 'は andon のバイナリでないので動かない' "$tmp/step.out" && [ "$(wc -l <"$tmp/hc.calls")" = "$c0" ]; then
  ok "cr-not-andon: 名前が andon でない写しの dispatcher run --once は、見回らずに終了コード 1 と理由の1行を返す"
else
  fail "cr-not-andon: 名前が andon でない写しの dispatcher run --once が見回った（終了コード $rc か、理由の行が無いか、hc を打った）"
fi
# 同じ写しで担当の Stop フック（issue stop-check。ラベル issue= の端末）を打つと、dispatcher の端末を確かめずに理由を1行出す
echo '{"labels":{"issue":"VC-0001"}}' >"$tmp/hc/tw.json"
c0=$(grep -c 'dispatcher' "$tmp/hc.calls")
step "cr-not-andon: 名前が andon でない写しで担当の Stop フックを打つ" env -C "$tmp/copy/ws" HC_TERMINAL_ID=tw ANDON_WORKSPACE="$tmp/copy/ws" XDG_STATE_HOME="$tmp/copy/state" "$tmp/copy/andon-copy" issue stop-check </dev/null
if grep -qF 'andon issue stop-check: andon のバイナリでないので dispatcher を起動しない' "$tmp/step.out" && [ "$(grep -c 'dispatcher' "$tmp/hc.calls")" = "$c0" ]; then
  ok "cr-not-andon: 名前が andon でない写しの Stop フックは、dispatcher の端末を確かめずに理由を1行出す"
else
  fail "cr-not-andon: 名前が andon でない写しの Stop フックが理由を出さないか、dispatcher の端末に触れた"
fi

touch "$tmp/hc.calls" "$tmp/gh.calls"
echo "偽の hc への呼び出し: $(wc -l <"$tmp/hc.calls") 件。偽の gh への呼び出し: $(wc -l <"$tmp/gh.calls") 件"
sed 's/^/  /' "$tmp/hc.calls" "$tmp/gh.calls"
[ "$fails" = 0 ]
