#!/usr/bin/env bash
# ダイジェスト（features/digest.md）。切り離した kanban とセルの repo で、担当が打つ道（collect → build → send）をそのまま通す。
# 送り先（project.json の digest）を書かないので、send は files/ だけに出す。Slack へは何も送らない。
set -uo pipefail
. "$(dirname "$0")/../sandbox.sh"

# セルの repo（files/ の親。project.json を読む HEAD）。送り先の無い project.json を owner の commit で置く
export ANDON_WORKSPACE=$tmp/ws
ledger_init V
mkdir -p "$ANDON_WORKSPACE"
git init -q "$ANDON_WORKSPACE" && git -C "$ANDON_WORKSPACE" commit -q --allow-empty -m init

# 期間に片付いた課題 1 件と、ダイジェストの課題
done_id=$(HC_TERMINAL_ID=tc "$kanban" add "$run の片付いた課題" --profile claude)
HC_TERMINAL_ID=tc "$kanban" set "$done_id" status=doing >/dev/null
HC_TERMINAL_ID=tc "$kanban" set "$done_id" status=done >/dev/null
# dg-redact: 片付いた課題のタイトルの2行目に、改行の直後のトークンと、入れ子の JSON の引用符つきの値を置く（トークンは組み立てる）
tok="gh""p_$(printf 'Ab1%.0s' {1..12})" nested='{"tool_parameters":"{\"api_key\":\"hunter2xyz\"}"}'
HC_TERMINAL_ID=tc "$kanban" set "$done_id" "title=$run の片付いた課題
$tok $nested" >/dev/null
# オーナーの判断 2 件: Chief of Staff（tc）が呼ぶもの（--now）と、置いておくもの（--later）を足す（dg-later）
echo '{"labels":{"role":"chief-of-staff"}}' >"$tmp/hc/tc.json"
q="{\"kind\": \"users\", \"question\": \"$run の書き出しは CSV だけにするか\", \"options\": [{\"label\": \"CSV だけ\", \"pick\": true}, {\"label\": \"Excel も\"}], \"from\": \"chief-of-staff\"}"
why="$run 急がない。答えを待つ仕事が無い"
called=$(HC_TERMINAL_ID=tc "$andon" issue ask --new --now - <<<"$q" | sed -n 's/^\([A-Z]*-[0-9]*\)#1$/\1/p')
placed=$(HC_TERMINAL_ID=tc "$andon" issue ask --new --later "$why" - <<<"${q/CSV だけにするか/並びを変えるか}" | sed -n 's/^\([A-Z]*-[0-9]*\)#1$/\1/p')
echo "  | 呼ぶ判断: ${called:-無い}。置いておく判断: ${placed:-無い}"
# オーナーがマージを予約した PR（dg-reserved）: review にいて、dispatcher が置く予約の控え（library/reserved.json）を手で置く
rsv=$(HC_TERMINAL_ID=tc "$kanban" add "$run の予約した PR" --profile claude)
if [ -n "$rsv" ] && HC_TERMINAL_ID=tc "$kanban" set "$rsv" status=doing >/dev/null && HC_TERMINAL_ID=tc "$kanban" set "$rsv" status=review >/dev/null; then
  mkdir -p "$tmp/project/kanban/issues/$rsv/library"
  printf '{"commit": "%s", "pr": "https://github.com/example/app/pull/7"}\n' 4444444444444444444444444444444444444444 >"$tmp/project/kanban/issues/$rsv/library/report.json"
  printf '{"at": "2026-11-21T05:00:00Z", "waiting": "order"}\n' >"$tmp/project/kanban/issues/$rsv/library/reserved.json"
else
  rsv=
fi
echo "  | 予約した PR の課題: ${rsv:-無い}"
id=$(HC_TERMINAL_ID=tc "$kanban" add "$run のダイジェスト" --profile claude)
HC_TERMINAL_ID=tc "$kanban" set "$id" status=doing >/dev/null
d=$tmp/project/kanban/issues/$id/library/digest
export HC_TERMINAL_ID=tw
echo "{\"labels\":{\"issue\":\"$id\"}}" >"$tmp/hc/tw.json"

# dg-collect: 期間の記録が input.json に集まり、片付いた課題が入る
step "dg-collect: 期間の記録を集める" "$andon" digest collect "$id" \
  && jq -e --arg d "$done_id" 'any(.issues[]; .id == $d)' "$d/input.json" >/dev/null \
  && ok "dg-collect: input.json が書かれ、期間に片付いた $done_id が入る" \
  || fail "dg-collect: input.json が無いか、片付いた課題が入らない"
jq -c '{since, until, issues: [.issues[] | {id, status}], skipped}' "$d/input.json" 2>/dev/null | sed 's/^/  input.json: /'
step "dg-collect: andon digest collect --help を打つ" "$andon" digest collect --help >/dev/null
grep -q '^プロジェクト: --project <slug>' "$tmp/step.out" && ! grep -q 'projects/<slug>/ .*で打つ' "$tmp/step.out" \
  && ok "dg-collect: --help は --project の行を持ち、projects/<slug>/ で打つと言わない" \
  || fail "dg-collect: --help に --project の行が無いか、projects/<slug>/ で打つと言う"

# dg-symlink: issue.yaml が kanban の外を指す symlink の課題は、digest collect が中身を読まず、飛ばした記録に名指して数えない。
# 戻したあと集め直し、続く段は symlink の無い input.json を読む
sl=$("$kanban" add "$run の外を指す issue.yaml の課題" --profile claude)
slf=$tmp/project/kanban/issues/$sl/issue.yaml
printf 'id: %s\ntitle: %s の外の中身\nstatus: done\n' "$sl" "$run" >"$tmp/outside-issue.yaml"
mv "$slf" "$tmp/symlink-own.yaml" && ln -s "$tmp/outside-issue.yaml" "$slf"
step "dg-symlink: issue.yaml が外を指す課題 $sl のある kanban で期間の記録を集める" "$andon" digest collect "$id"
jq -c --arg s "$sl" '[.skipped[] | select(.source | contains($s))]' "$d/input.json" 2>/dev/null | sed 's/^/  input.json の skipped: /'
jq -e --arg s "kanban/issues/$sl/issue.yaml" 'any(.skipped[]; .source == $s)' "$d/input.json" >/dev/null && ! grep -qF "$run の外の中身" "$d/input.json" \
  && ok "dg-symlink: 外を指す issue.yaml の課題 $sl を読まず、input.json の飛ばした記録に名指す" \
  || fail "dg-symlink: 外を指す issue.yaml の中身を input.json に入れたか、飛ばした記録に名指さない"
rm -f "$slf" && mv "$tmp/symlink-own.yaml" "$slf" && "$kanban" done "$sl" >/dev/null && "$andon" digest collect "$id" >/dev/null \
  || fail "dg-symlink: 課題 $sl を戻して集め直せない"

# dg-deep: kanban の CLI が読めない、alias なしで 32 段より深い issue.yaml・questions.yaml は、digest collect が中身を読まず、飛ばした記録に
# 名指す。深いのは足した行 deep: だけで、その行を消せば、片付いた課題は issues に、端末が答えた範囲の問いの答えは decided に入る。
# 消したあと集め直し、続く段は深い文書の無い input.json を読む
deep=$(printf '%.0s[' $(seq 40))x$(printf '%.0s]' $(seq 40))
dgi=$("$kanban" add "$run の深い issue.yaml の課題" --profile claude)
dgq=$("$kanban" add "$run の深い questions.yaml の課題" --profile claude)
dgif=$tmp/project/kanban/issues/$dgi/issue.yaml dgqf=$tmp/project/kanban/issues/$dgq/questions.yaml
"$kanban" done "$dgi" >/dev/null && echo "deep: $deep" >>"$dgif" \
  && printf -- '- n: 1\n  text: どれを直すか\n  kind: scope\n  status: received\n  answer: %s の深い答え\n  answered: "%s"\n  answeredBy: terminal:tc\n  deep: %s\n' \
    "$run" "$(date -u -d '-1 min' +%Y-%m-%dT%H:%M:%SZ)" "$deep" >"$dgqf" \
  || fail "dg-deep: 深い issue.yaml と questions.yaml の課題を作れない"
step "dg-deep: 深い issue.yaml の課題 $dgi と深い questions.yaml の課題 $dgq のある kanban で期間の記録を集める" "$andon" digest collect "$id"
jq -c --arg i "$dgi" --arg q "$dgq" '[.skipped[] | select(.source | contains($i) or contains($q))]' "$d/input.json" 2>/dev/null | sed 's/^/  input.json の skipped: /'
jq -e --arg s "kanban/issues/$dgi/issue.yaml" --arg i "$dgi" 'any(.skipped[]; .source == $s) and all(.issues[]; .id != $i)' "$d/input.json" >/dev/null \
  && ok "dg-deep: 深い issue.yaml の片付いた課題 $dgi を読まず、input.json の飛ばした記録に名指す" \
  || fail "dg-deep: 深い issue.yaml の課題を input.json に入れたか、飛ばした記録に名指さない"
jq -e --arg s "kanban/issues/$dgq/questions.yaml" 'any(.skipped[]; .source == $s)' "$d/input.json" >/dev/null && ! grep -qF "$run の深い答え" "$d/input.json" \
  && ok "dg-deep: 深い questions.yaml の範囲の問いの答えを読まず、input.json の飛ばした記録に名指す" \
  || fail "dg-deep: 深い questions.yaml の答えを input.json に入れたか、飛ばした記録に名指さない"
sed -i '/^ *deep: \[/d' "$dgif" && rm -f "$dgqf" && "$kanban" done "$dgq" >/dev/null && "$andon" digest collect "$id" >/dev/null \
  || fail "dg-deep: 課題 $dgi・$dgq を戻して集め直せない"
# dg-deep のルーチンの定義: 32 段より深い行を足したルーチン dgdeep と、alias を開くと 64 KiB を超えて膨らむルーチン dgbomb は、
# kanban の CLI（kanban lint）が読めないと言い、digest collect もタイトルを読まず、飛ばした記録に名指す。消したあと集め直す
dgr=$tmp/project/kanban/routines/dgdeep.yaml dgb=$tmp/project/kanban/routines/dgbomb.yaml
mkdir -p "${dgr%/*}" && printf 'title: %s の深いルーチン\nprofile: claude\nbrief: |\n  検証\nschedule: "0 6 * * *"\ndeep: %s\n' "$run" "$deep" >"$dgr" \
  && printf 'title: %s の膨らむルーチン\nprofile: claude\nbrief: |\n  検証\nschedule: "0 6 * * *"\ns: &s "%s"\nr: [*s, *s, *s, *s]\n' "$run" "$(printf '%.0s0' $(seq 20000))" >"$dgb" \
  || fail "dg-deep: 上限を超えるルーチンの定義を置けない"
step "dg-deep: 上限を超えるルーチンの定義 dgdeep と dgbomb のある kanban で期間の記録を集める" "$andon" digest collect "$id"
jq -c '[.skipped[] | select(.source | contains("routines/"))]' "$d/input.json" 2>/dev/null | sed 's/^/  input.json の skipped: /'
lint=$("$kanban" lint 2>&1)
grep -E 'dgdeep|dgbomb' <<<"$lint" | sed 's/^/  kanban lint: /'
# dgskip <名前> <lint の理由>: input.json が飛ばした記録にそのルーチンを名指し、kanban lint がその理由で読めないと言う
dgskip() { jq -e --arg s "kanban/routines/$1.yaml" '[.skipped[] | select(.source == $s and (.reason | contains("読めない")))] | length == 1' "$d/input.json" >/dev/null && grep -q "$1.*$2" <<<"$lint"; }
if dgskip dgdeep 'deeper than 32' && ! grep -qF "$run の深いルーチン" "$d/input.json"; then
  ok "dg-deep: kanban lint が読めないと言う深いルーチンの定義 dgdeep を、digest collect も読まず、input.json の飛ばした記録に名指す"
else
  fail "dg-deep: 深いルーチンの定義のタイトルを input.json に入れたか、飛ばした記録に名指さないか、kanban lint が読めないと言わない"
fi
if dgskip dgbomb 'aliases expand past' && ! grep -qF "$run の膨らむルーチン" "$d/input.json"; then
  ok "dg-deep: kanban lint が読めないと言う alias で膨らむルーチンの定義 dgbomb を、digest collect も読まず、input.json の飛ばした記録に名指す"
else
  fail "dg-deep: alias で膨らむルーチンの定義のタイトルを input.json に入れたか、飛ばした記録に名指さないか、kanban lint が読めないと言わない"
fi
rm -f "$dgr" "$dgb" && "$andon" digest collect "$id" >/dev/null || fail "dg-deep: ルーチン dgdeep と dgbomb を消して集め直せない"
# dg-deep の config.yaml: 32 段より深い行を足した config.yaml は、kanban の CLI（kanban list）も digest collect も読めないと言って止まる。戻したあと集め直す
dgc=$tmp/project/kanban/config.yaml
cp "$dgc" "$tmp/config-own.yaml" && echo "deep: $deep" >>"$dgc" || fail "dg-deep: config.yaml に深い行を足せない"
step "dg-deep: 深い config.yaml の kanban で期間の記録を集める" "$andon" digest collect "$id"
dgcrc=$? dgcout=$(cat "$tmp/step.out" 2>/dev/null)
klist=$("$kanban" list 2>&1); klrc=$?
echo "  | digest collect（終了コード $dgcrc）: $(grep -F config.yaml <<<"$dgcout" | sed -n 1p)"
echo "  | kanban list（終了コード $klrc）: $(sed -n 1p <<<"$klist")"
[ "$dgcrc" != 0 ] && grep -q 'config.yaml.*deeper than 32' <<<"$dgcout" && [ "$klrc" != 0 ] && grep -q 'deeper than 32' <<<"$klist" \
  && ok "dg-deep: 深い config.yaml は、kanban list と同じに digest collect も読めないと言って止まる" \
  || fail "dg-deep: 深い config.yaml を digest collect か kanban list が読み通した（または読めない理由が深さでない）"
cp "$tmp/config-own.yaml" "$dgc" && "$andon" digest collect "$id" >/dev/null || fail "dg-deep: config.yaml を戻して集め直せない"

# dg-redact: collect は input.json で、タイトルの改行の直後のトークンと、入れ子の JSON の引用符つきの値を伏せる
jq -c --arg d "$done_id" '.issues[] | select(.id == $d) | .title' "$d/input.json" 2>/dev/null | sed 's/^/  dg-redact の title: /'
if [ -s "$d/input.json" ] && ! grep -qF "$tok" "$d/input.json" && grep -qF '[REDACTED:github]' "$d/input.json"; then
  ok "dg-redact: input.json で、タイトルの改行の直後のトークンが伏せられる"
else
  fail "dg-redact: input.json に改行の直後のトークンが残るか、伏せた印が無い"
fi
if [ -s "$d/input.json" ] && ! grep -qF hunter2xyz "$d/input.json" && grep -qF '[REDACTED:assignment]' "$d/input.json"; then
  ok "dg-redact: input.json で、タイトルの入れ子の JSON の引用符つきの値が伏せられる"
else
  fail "dg-redact: input.json に入れ子の JSON の引用符つきの値が残るか、伏せた印が無い"
fi
# dg-redact: 伏せた印を元の形に書き戻し（担当が入力を書き戻した場合）、build が組み立てる前にもう一度伏せるかを見る
sed -i -e "s/\[REDACTED:github\]/$tok/" -e 's/\[REDACTED:assignment\]/hunter2xyz/' "$d/input.json"

# dg-build-refuse: 入力に無い課題を指す文は、理由1行で断り何も書かない
bad="{\"headline\": [\"$run の要旨の1文目。\", \"2文目。\"], \"themes\": [{\"title\": \"無い課題\", \"body\": [\"入力に無い課題を指す。\"], \"issues\": [\"V-9999\"]}], \"concerns\": []}"
step "dg-build-refuse: 入力に無い課題を指す文を渡す" "$andon" digest build "$id" - <<<"$bad" \
  && fail "dg-build-refuse: 入力に無い課題を指したのに build が通った" \
  || { [ ! -e "$d/digest.json" ] && [ ! -e "$d/digest.html" ] \
    && ok "dg-build-refuse: 入力に無い課題を指す文は断り、digest.json と digest.html を書かない" \
    || fail "dg-build-refuse: 断ったのに digest.json か digest.html が書かれた"; }

# dg-build: 照らした文から digest.json・digest.html・message.txt が書かれる
good="{\"headline\": [\"$run の要旨の1文目。\", \"オーナーの判断を待っているものは無い。\"], \"themes\": [{\"title\": \"片付けた\", \"body\": [\"課題を1つ片付けた。\"], \"issues\": [\"$done_id\"]}], \"concerns\": []}"
step "dg-build: 担当の文を渡して組み立てる" "$andon" digest build "$id" - <<<"$good" \
  && [ -s "$d/digest.json" ] && grep -q '<svg' "$d/digest.html" && grep -qF "$run の要旨の1文目" "$d/message.txt" \
  && ok "dg-build: digest.json・図を持つ digest.html・要旨の入った message.txt が書かれる" \
  || fail "dg-build: 3つのファイルが揃わないか、中身が違う"
ls -l "$d" 2>/dev/null | sed 's/^/  | /'
# dg-redact: 書き戻した入力からでも、build は digest.html と message.txt で2つの形を伏せる
if [ -s "$d/digest.html" ] && [ -s "$d/message.txt" ] && ! grep -qF -e "$tok" -e hunter2xyz "$d/digest.html" "$d/message.txt" \
  && grep -qF '[REDACTED:github]' "$d/digest.html" && grep -qF '[REDACTED:assignment]' "$d/digest.html"; then
  ok "dg-redact: 書き戻した入力からでも、digest.html と message.txt で2つの形が伏せられる"
else
  fail "dg-redact: build の digest.html か message.txt に秘密の形が残るか、伏せた印が無い"
fi

# dg-later: 冒頭の呼ばれている数と琥珀は呼んでいる行だけで、節 2 は呼んでいるものと置いてあるものに分かれ、短い文は 2 つの数を書く
grep -E -o '<h3>(呼んでいるもの|置いてあるもの)（[0-9]+ 件）</h3>|置いた理由: [^<]*' "$d/digest.html" 2>/dev/null | sed 's/^/  | /'
grep -E '^(オーナーを呼んでいるもの|置いてあるもの):' "$d/message.txt" 2>/dev/null | sed 's/^/  message.txt: /'
html=$(cat "$d/digest.html" 2>/dev/null) msg=$(cat "$d/message.txt" 2>/dev/null)
if [ -n "$called" ] && [ -n "$placed" ] && grep -qF '<div class="c-amber"><b>1</b><span>オーナーが呼ばれている</span>' <<<"$html" \
  && grep -qF '呼んでいるもの（1 件）' <<<"$html" && grep -qF '置いてあるもの（1 件）' <<<"$html" && grep -qF "置いた理由: $why" <<<"$html" \
  && [[ "${html#*置いてあるもの（}" == *"$placed"* ]] && [[ "${html#*置いてあるもの（}" != *"$called"* ]] \
  && grep -qF 'オーナーを呼んでいるもの: 1 件（マージの依頼 0・判断 1・手作業 0）' <<<"$msg" && grep -qF '置いてあるもの: 1 件' <<<"$msg"; then
  ok "dg-later: 呼ぶ $called は呼んでいるものに、置いた $placed は置いた理由つきで置いてあるものに分かれ、呼ばれている数と短い文の数は 1"
else
  fail "dg-later: 節 2 が分かれないか、置いた判断が呼んでいるものに入ったか、数が違う"
fi

# dg-reserved: 予約した PR は呼ばない行（ADR-0068 決めたこと 13 の 2026-12-05 の追記）。節 2 の予約済みの見出しの下に描き、
# 呼んでいるものにも置いてあるものにも入れない。短い文は予約済みの数の行を書き、行を並べない
grep -E -o '<h3>予約済み（[0-9]+ 件）</h3>' "$d/digest.html" 2>/dev/null | sed 's/^/  | /'
grep -E '^予約済み:' "$d/message.txt" 2>/dev/null | sed 's/^/  message.txt: /'
seg=${html#*呼んでいるもの（} seg=${seg%%<h3>予約済み（*}
if [ -n "$rsv" ] && grep -qF '<h3>予約済み（1 件）</h3>' <<<"$html" && [[ "${html#*<h3>予約済み（}" == *"$rsv"* ]] && [[ "$seg" != *"$rsv"* ]]; then
  ok "dg-reserved: 予約した $rsv は、節 2 の予約済みの見出しの下にだけ描かれる"
else
  fail "dg-reserved: digest.html の節 2 に予約済みの見出しが無いか、予約した課題が呼んでいるものか置いてあるものに入った"
fi
if [ -n "$rsv" ] && grep -qF '予約済み: 1 件（全文に載せた）' <<<"$msg" && [[ "$msg" != *"$rsv"* ]]; then
  ok "dg-reserved: message.txt は予約済みの数の行を書き、予約した $rsv を並べない"
else
  fail "dg-reserved: message.txt に予約済みの数の行が無いか、予約した課題が並んだ"
fi

# dg-send: 送り先の無い project.json では files/ だけに出し、置いたパスと sent.json を残す。
# 切り離した道はローカルの tray へ送らない（tests/lib/isolate.sh）ので、files の行は files/ に倒れた path の行になる
step "dg-send: 送る" "$andon" digest send "$id"
url=$(grep -m1 '^files/' "$tmp/step.out")
f=$(find "$ANDON_WORKSPACE/files" -name '*.html' 2>/dev/null | sed -n 1p)
echo "  | files/: ${f:-無い}"
jq -c . "$d/sent.json" 2>/dev/null | sed 's/^/  sent.json: /'
[ -n "$url" ] && [ -n "$f" ] && cmp -s "$f" "$d/digest.html" && jq -e --arg p "$url" '(.destinations | length) > 0 and all(.destinations[]; .kind == "files" and .ok and .path == $p)' "$d/sent.json" >/dev/null \
  && ok "dg-send: digest.html が files/ にそのまま出て置いたパスが返り、sent.json の送り先が files だけ" \
  || fail "dg-send: files/ に出ないか、パスか sent.json が無いか、files のほかの送り先がある"

# dg-check-refuse: 送り先が無ければ、確かめのファイルもどこへも送らない
step "dg-check-refuse: 送り先の無いまま確かめを打つ" "$andon" digest check \
  && fail "dg-check-refuse: 送り先が無いのに check が通った" \
  || { grep -qF '送り先の設定が無いので何も送らない' "$tmp/step.out" \
    && ok "dg-check-refuse: 送り先が無ければ何も送らずに断る" || fail "dg-check-refuse: 断りの理由が違う"; }

# dg-tray: 切り離した置き場で当てたパッケージのローカルの tray を起動し、送りを入れて（ANDON_TRAY_OFF=0）打ち直す。
# files/ に倒れた files の行は tray の URL に置き直され、andon file publish は tray の URL を返し、andon tray status が枚数を出す。
# 一覧の面は 0 番（空いている番号）で起動する（セルの本物の tray が既定の番号を持っている）。データは切り離した HOME の下
pkg=${VERIFY_PACKAGE:-/opt/andon}
if [ ! -f "$pkg/tray/scripts/serve.mjs" ]; then
  echo "note dg-tray: $pkg/tray が無い（tray を入れていないパッケージ）。tray へ送る道とダウンロード名の拡張子は確かめていない"
  echo "note dg-tray-old: $pkg/tray が無い（tray を入れていないパッケージ）。出し直しの掃除は確かめていない"
  echo "note dg-tray-remote: $pkg/tray が無い（tray を入れていないパッケージ）。project.json の tray の読み方は確かめていない"
else
  printf 'TRAY_PORT=0\nPORTLESS_PORT=1355\n' >>"$ANDON_WORKSPACE/.env"
  ctl=$HOME/.local/state/andon/tray/serve.json
  # serve は検証するパッケージ（$pkg）の tray を動かす（既定の /opt/andon なら ANDON_HOME を付けないのと同じ）
  ANDON_TRAY_OFF=0 ANDON_HOME="$pkg" "$andon" tray serve >"$tmp/serve.log" 2>&1 &
  spid=$!
  for _ in $(seq 120); do [ -s "$ctl" ] && break; kill -0 "$spid" 2>/dev/null || break; sleep 0.5; done
  echo "  | 控え: $(cat "$ctl" 2>/dev/null || echo 無い)"
  if [ ! -s "$ctl" ]; then
    sed 's/^/  | serve: /' "$tmp/serve.log"
    fail "dg-tray: 切り離したローカルの tray が起動しない"
  else
    step "dg-tray: tray が動いたあとに送り直す" env ANDON_TRAY_OFF=0 "$andon" digest send "$id"
    turl=$(grep -m1 '^http' "$tmp/step.out")
    jq -c . "$d/sent.json" 2>/dev/null | sed 's/^/  sent.json: /'
    echo "dg-tray の確かめ" >"$tmp/tray-check.md"
    step "dg-tray: publish" env ANDON_TRAY_OFF=0 "$andon" file publish "$tmp/tray-check.md" tray-check
    purl=$(grep -m1 '^http' "$tmp/step.out")
    step "dg-tray: status" env ANDON_TRAY_OFF=0 "$andon" tray status
    traystatus=$(cat "$tmp/step.out")
    if [ -n "$turl" ] && jq -e --arg u "$turl" '.destinations[0] | .kind == "files" and .ok and .url == $u and (has("path") | not)' "$d/sent.json" >/dev/null \
      && [[ "$purl" == http*"/r/"* ]] && ! [ -e "$ANDON_WORKSPACE/files/tray-check.md" ] && grep -qF '上がった 2 枚' "$tmp/step.out"; then
      ok "dg-tray: files/ に倒れた files の行が tray の URL に置き直り、publish が tray の URL を返して files/ に写さず、status が 2 枚と数える"
    else
      fail "dg-tray: files の行が置き直らないか、publish が tray の URL を返さないか files/ に写したか、status の枚数が違う"
    fi
    # dg-tray-old: 同じ slug で中身を変えて出し直すと、報告は新しいバージョンになり、アップロードの口が前の中身の掃除を通る。
    # 前の中身は置いてから1日に満たないので残り、前に開いた署名付き URL（5分）で読める。今の中身も開ける。
    # 続けて、切り離したローカルの tray の R2（miniflare の sqlite）で、前の中身の置いた時刻を 25 時間前と 23 時間前に、
    # ほかの報告の中身を 25 時間前に書き換えてから出し直し、同じ報告の 25 時間前の中身だけが消えるのを見る
    lst=$(jq -r '.list // empty' "$ctl" 2>/dev/null) lo=$(jq -r '.list_origin // empty' "$ctl" 2>/dev/null)
    rid=${purl##*/r/}
    # open_report <id>: 一覧の面の既読の口を、ローカルの tray の一覧の面の番号へ Host を付けて打ち、署名付き URL を出す
    open_report() { curl -s -X POST -H "Host: ${lo#http://}" -H "Origin: $lo" "$lst/api/reports/$1/open" | jq -r '.url // empty'; }
    # fetch_view <署名付き URL>: 報告の面の URL を、同じ番号へ Host を付けて読む
    fetch_view() { local hp=${1#http://}; hp=${hp%%/*}; curl -s -H "Host: $hp" "$lst${1#http://"$hp"}"; }
    u1=$(open_report "$rid")
    echo "dg-tray-old の確かめ 2" >"$tmp/tray-check.md"
    step "dg-tray-old: 同じ slug で中身を変えて publish" env ANDON_TRAY_OFF=0 "$andon" file publish "$tmp/tray-check.md" tray-check
    u2=$(open_report "$rid")
    # Markdown は報告の面が HTML にして出すので、本文の段落（<p>…</p>）を取り出して比べる
    b1=$(fetch_view "$u1" | sed -n 's/.*<p>\([^<]*\)<\/p>.*/\1/p') b2=$(fetch_view "$u2" | sed -n 's/.*<p>\([^<]*\)<\/p>.*/\1/p')
    echo "  | 前の URL の中身: ${b1:-読めない}・今の URL の中身: ${b2:-読めない}"
    if [ -n "$u1" ] && [ -n "$u2" ] && [[ "$u1" != "$u2" ]] && [[ "$b1" == "dg-tray の確かめ" ]] && [[ "$b2" == "dg-tray-old の確かめ 2" ]]; then
      ok "dg-tray-old: 出し直すと今の中身が開け、置いてから1日に満たない前の中身は前の URL で読める"
    else
      fail "dg-tray-old: 出し直したあと、今の中身か前の中身が読めない"
    fi
    # r2 keys <prefix> は置いた順にキーを出し、r2 age <key> <時間> はそのキーの置いた時刻を今からその時間前にする。
    # r2 del <key> はそのキーの中身を R2 から消す（dg-tray の、R2 に無い中身を置き直す確かめ）
    r2db=$(find "$HOME/.local/state/andon/tray/data/r2/miniflare-R2BucketObject" -name '*.sqlite' ! -name metadata.sqlite 2>/dev/null | sed -n 1p)
    r2() {
      node -e '
        const { DatabaseSync } = require("node:sqlite");
        const [db, op, a, h] = process.argv.slice(1);
        const d = new DatabaseSync(db);
        if (op === "keys") for (const r of d.prepare("SELECT key FROM _mf_objects WHERE key LIKE ? ORDER BY uploaded, key").all(a + "%")) console.log(r.key);
        else if (op === "age") d.prepare("UPDATE _mf_objects SET uploaded = ? WHERE key = ?").run(Date.now() - Number(h) * 3600e3, a);
        else if (op === "del") d.prepare("DELETE FROM _mf_objects WHERE key = ?").run(a);
      ' "$r2db" "$@"
    }
    echo "dg-tray-old の確かめ 3" >"$tmp/tray-check.md"
    step "dg-tray-old: 3 つ目の中身を publish" env ANDON_TRAY_OFF=0 "$andon" file publish "$tmp/tray-check.md" tray-check
    mapfile -t k < <(r2 keys "$rid/")
    oid=${turl##*/r/}
    okey=$(r2 keys "$oid/" | sed -n 1p)
    echo "  | R2: ${r2db:-無い}。この報告の中身 ${#k[@]} 個（${k[*]}）。ほかの報告の中身 ${okey:-無い}"
    if [ "${#k[@]}" = 3 ] && [ -n "$okey" ]; then
      r2 age "${k[0]}" 25 && r2 age "${k[1]}" 23 && r2 age "$okey" 25 || fail "dg-tray-old: R2 の置いた時刻を書き換えられない"
      echo "dg-tray-old の確かめ 4" >"$tmp/tray-check.md"
      step "dg-tray-old: 置いた時刻を戻したあとに publish" env ANDON_TRAY_OFF=0 "$andon" file publish "$tmp/tray-check.md" tray-check
      after=$(r2 keys "$rid/")
      echo "  | 出し直したあとのこの報告の中身: $(tr '\n' ' ' <<<"$after")。ほかの報告の中身: $(r2 keys "$oid/" | tr '\n' ' ')"
      if ! grep -qxF "${k[0]}" <<<"$after" && grep -qxF "${k[1]}" <<<"$after" && grep -qxF "${k[2]}" <<<"$after" \
        && [ "$(grep -c . <<<"$after")" = 3 ] && grep -qxF "$okey" < <(r2 keys "$oid/"); then
        ok "dg-tray-old: 出し直すと、同じ報告の置いてから 25 時間の中身だけが消え、23 時間の中身・前の中身・今の中身・ほかの報告の中身は残る"
      else
        fail "dg-tray-old: 消えた中身が違う（25 時間の中身が残ったか、残すべき中身が消えた）"
      fi
    else
      fail "dg-tray-old: 出し直した3つの中身か、ほかの報告の中身が R2 に無い"
    fi
    # dg-tray（ダウンロード名の拡張子）: 形式から拡張子が決まらない csv（application/octet-stream で上がる）を publish すると、andon は元のファイル名を
    # X-Tray-Filename で送り、報告の面のダウンロード名に .csv が付く。続けてアップロードの口を直に打つ。元のファイル名を送らない
    # 前のバージョンのセルの、同じ中身の出し直しは付いた拡張子を残し、元のファイル名を替えた同じ中身の出し直しは拡張子を替える。
    # R2 から消した中身は、送らない同じ中身の出し直しが D1 の元のファイル名で置き直し、送らない新しい中身は拡張子を持たない。
    # 読めない元のファイル名は 400 で断る。形式から拡張子が決まる
    # 中身（application/json）は、元のファイル名の拡張子（.geojson）でなく形式の拡張子（.json）を足す。
    # 制御文字を含む名前のファイルの publish は、元のファイル名を送らずに出す（拡張子は付かない）
    # view_disposition <署名付き URL>: 報告の面の Content-Disposition を読む
    view_disposition() { local hp=${1#http://}; hp=${hp%%/*}; curl -s -o /dev/null -D - -H "Host: $hp" "$lst${1#http://"$hp"}" | tr -d '\r' | sed -n 's/^[Cc]ontent-[Dd]isposition: //p'; }
    printf 'a,b\n1,2\n' >"$tmp/data.csv"
    step "dg-tray: csv を publish" env ANDON_TRAY_OFF=0 "$andon" file publish "$tmp/data.csv" tray-csv
    fu=$(grep -m1 '^http' "$tmp/step.out")
    cd1=$(view_disposition "$(open_report "${fu##*/r/}")")
    up=$(jq -r '.upload // empty' "$ctl" 2>/dev/null)
    # up_put <名前> <本文> [<元のファイル名を符号化した値>]: アップロードの口へ、鍵なし（ローカルの tray）で形式 ut（既定は
    # application/octet-stream）の中身を PUT し、本文と状態（最後の行）を出す。3つ目を省くと X-Tray-Filename を送らない（前のバージョンのセルの形）。
    # disp_of <up_put の出力>: 答えの報告を開き、報告の面の Content-Disposition を出す
    up_put() {
      local h=(-H "Content-Type: ${ut:-application/octet-stream}" -H "X-Tray-Kind: publish" -H "X-Tray-Title: $1"
        -H "X-Tray-Sha256: $(printf '%s' "$2" | sha256sum | cut -d' ' -f1)")
      [ $# -ge 3 ] && h+=(-H "X-Tray-Filename: $3")
      curl -s -w '\n%{http_code}' -X PUT "${h[@]}" --data-binary "$2" "$up/v1/reports/-/$1"
    }
    disp_of() { local u; u=$(sed -n 1p <<<"$1" | jq -r '.url // empty' 2>/dev/null); view_disposition "$(open_report "${u##*/r/}")"; }
    r1=$(up_put verify-file 'x,y' old.csv) r2=$(up_put verify-file 'x,y') r3=$(up_put verify-bad 'x,y' 'a%2Fb.csv')
    vid=$(sed -n 1p <<<"$r2" | jq -r '.url // empty' 2>/dev/null) vid=${vid##*/r/}
    cd2=$(view_disposition "$(open_report "$vid")")
    r5=$(up_put verify-file 'x,y' new.tsv); cd5=$(disp_of "$r5")
    xk="$vid/$(printf '%s' 'x,y' | sha256sum | cut -d' ' -f1)"
    r2 del "$xk"; xgone=$(r2 keys "$vid/" | grep -cxF "$xk")
    r7=$(up_put verify-file 'x,y'); cd7=$(disp_of "$r7")
    r6=$(up_put verify-file 'p,q'); cd6=$(disp_of "$r6")
    r4=$(ut=application/json up_put verify-geo '{}' geo.geojson)
    gid=$(sed -n 1p <<<"$r4" | jq -r '.url // empty' 2>/dev/null) gid=${gid##*/r/}
    cd4=$(view_disposition "$(open_report "$gid")")
    cf="$tmp/ctl$(printf '\001').csv"
    printf 'a,b\n' >"$cf"
    step "dg-tray: 制御文字を含む名前の csv を publish" env ANDON_TRAY_OFF=0 "$andon" file publish "$cf" tray-ctl
    cu=$(grep -m1 '^http' "$tmp/step.out")
    cd3=$(view_disposition "$(open_report "${cu##*/r/}")")
    echo "  | csv: ${cd1:-読めない}。送らない出し直し: $(tr '\n' ' ' <<<"$r2")→ ${cd2:-読めない}。元のファイル名を替えた出し直し: ${cd5:-読めない}。R2 から消したあとの送らない出し直し（消したあとに残ったキー ${xgone:-?} 個）: $(tail -1 <<<"$r7") ${cd7:-読めない}。送らない新しい中身: ${cd6:-読めない}。読めない元のファイル名: $(tail -1 <<<"$r3")。形式が決まる中身: ${cd4:-読めない}。制御文字の名前: ${cd3:-読めない}"
    if [[ "$cd1" == 'attachment; filename="'*'-tray-csv.csv"; '* ]] && [ "$(tail -1 <<<"$r1")" = 200 ] && [ "$(tail -1 <<<"$r2")" = 200 ] \
      && sed -n 1p <<<"$r2" | jq -e '.bumped == false' >/dev/null && [[ "$cd2" == 'attachment; filename="verify-file.csv"; '* ]] \
      && [[ "$cd5" == 'attachment; filename="verify-file.tsv"; '* ]] && [ "$xgone" = 0 ] && [ "$(tail -1 <<<"$r7")" = 200 ] && [[ "$cd7" == 'attachment; filename="verify-file.tsv"; '* ]] \
      && [[ "$cd6" == 'attachment; filename="verify-file"; '* ]] \
      && [ "$(tail -1 <<<"$r3")" = 400 ] && [[ "$cd4" == 'attachment; filename="verify-geo.json"; '* ]] \
      && [[ "$cd3" == 'attachment; filename="'*'-tray-ctl"; '* ]]; then
      ok "dg-tray: csv のダウンロード名に .csv が付き、同じ中身の出し直しは送られた元のファイル名に替え、送らなければ D1 の値を残して R2 に無い中身も置き直し、送らない新しい中身は拡張子を持たず、読めない元のファイル名は断り、形式から決まる拡張子が先で、制御文字の名前は送らずに出す"
    else
      fail "dg-tray: csv のダウンロード名の拡張子が違うか、読めない元のファイル名を受けたか、制御文字の名前で出せない"
    fi
    # dg-tray-remote: owner の commit で project.json に tray を書くと、そのプロジェクトは Cloudflare の tray へ送ると読む。
    # 鍵を置かないので Cloudflare へは何も出ず、publish はローカルの tray に倒れて理由を出す。owner でない commit の tray は読まない
    slug=$(sed -n 's/^Cloudflare の tray: \(.*\) は選んでいない.*/\1/p' <<<"$traystatus")
    echo "  | プロジェクト: ${slug:-引けない}"
    printf 'owner = "%s"\n' "$GIT_AUTHOR_EMAIL" >"$ANDON_WORKSPACE/andon.toml"
    mkdir -p "$ANDON_WORKSPACE/projects/${slug:-none}"
    printf '{"version": 1, "project": {"title": "verify", "prefix": "V"}, "repos": [], "tray": {"upload": "https://tray-up.invalid"}}\n' >"$ANDON_WORKSPACE/projects/${slug:-none}/project.json"
    git -C "$ANDON_WORKSPACE" add -A && git -C "$ANDON_WORKSPACE" commit -q -m "tray を選ぶ"
    step "dg-tray-remote: status" env ANDON_TRAY_OFF=0 "$andon" tray status
    chosen=$(cat "$tmp/step.out")
    echo "dg-tray-remote の確かめ" >"$tmp/tray-remote.md"
    step "dg-tray-remote: publish" env ANDON_TRAY_OFF=0 "$andon" file publish "$tmp/tray-remote.md" tray-remote
    rurl=$(grep -m1 '^http' "$tmp/step.out")
    published=$(cat "$tmp/step.out")
    printf ' \n' >>"$ANDON_WORKSPACE/projects/${slug:-none}/project.json"
    git -C "$ANDON_WORKSPACE" add -A && GIT_AUTHOR_EMAIL=someone@example.com git -C "$ANDON_WORKSPACE" commit -q -m "owner でない"
    step "dg-tray-remote: owner でない commit の status" env ANDON_TRAY_OFF=0 "$andon" tray status
    if [ -n "$slug" ] && grep -qF "Cloudflare の tray: $slug は https://tray-up.invalid へ送る" <<<"$chosen" && grep -qF 'API キー: 無い' <<<"$chosen" \
      && [[ "$rurl" == http*"/r/"* ]] && grep -qF 'API キーが無い' <<<"$published" \
      && grep -qF "Cloudflare の tray: $slug の設定を読めない" "$tmp/step.out" && grep -qF 'owner でない' "$tmp/step.out"; then
      ok "dg-tray-remote: owner の commit の tray は Cloudflare へ送ると読み、鍵が無いと publish はローカルの tray に倒れ、owner でない commit の tray は読まない"
    else
      fail "dg-tray-remote: project.json の tray の読み方が違う（status・publish の出力を見る）"
    fi
  fi
  kill -TERM "$spid" 2>/dev/null
  wait "$spid" 2>/dev/null
  [ ! -e "$ctl" ] || fail "dg-tray: 止めた serve の控えが残った"
fi

touch "$tmp/hc.calls" "$tmp/gh.calls"
echo "偽の hc への呼び出し: $(wc -l <"$tmp/hc.calls") 件。偽の gh への呼び出し: $(wc -l <"$tmp/gh.calls") 件"
sed 's/^/  /' "$tmp/hc.calls" "$tmp/gh.calls"
[ "$fails" = 0 ]
