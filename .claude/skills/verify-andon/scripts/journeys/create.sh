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
# 確かめから書き終えるまでは、ほかの andon project create と1つずつ。鍵を持たれている間に打つと、1行知らせて外れるまで待つ
lock=${XDG_STATE_HOME:-$HOME/.local/state}/andon/project-create.lock
mkdir -p "$(dirname "$lock")"
flock "$lock" sleep 2 &
lp=$!
sleep 0.5
t0=$(date +%s)
step "cr-prefix-refuse: 鍵を持たれている間に、重ならない接頭字 LK で打つ" env HC_TERMINAL_ID=to "$andon" project create "$slug-lock" --prefix LK </dev/null
rc=$?
t1=$(date +%s)
wait "$lp"
[ "$rc" = 0 ] && grep -qF 'ほかの andon project create が終わるのを待つ' "$tmp/step.out" && [ $((t1 - t0)) -ge 1 ] \
  && ok "cr-prefix-refuse: ほかの andon project create が鍵を持つ間は、1行知らせて待ってから作る" \
  || fail "cr-prefix-refuse: 鍵を持たれている間に待たない（終了コード $rc・$((t1 - t0)) 秒）"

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
