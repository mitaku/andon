#!/usr/bin/env bash
# hook（features/hooks.md）。セルの本物の managed settings の hook が当てたパッケージの settings.json と揃うかを読み、
# 切り離した kanban で、担当の端末の Stop フック（/opt/andon/hooks/stop）と PreToolUse フック（/opt/andon/hooks/pre-tool-use）を
# Claude Code と同じく標準入力の JSON で打つ。
set -uo pipefail
managed=${ANDON_MANAGED_SETTINGS:-/etc/claude-code/managed-settings.json}
. "$(dirname "$0")/../sandbox.sh"

# hk-wired: managed settings の hook が当てたパッケージの settings.json の hook と揃い（hooks の中身が欄ごとに同じで、足りないものも
# 余分なものも無く、disableAllHooks も同じ）、disableAllHooks で hook を止めておらず、指す command がどれも実行できる。本数と matcher は決め打ちせず、パッケージの settings.json を
# 正とする（boot が settings.json を managed settings に書く。internal/boot の genManagedSettings）
pkgset=${VERIFY_PACKAGE:-/opt/andon}/settings.json
# hook_rows <file>: hook の組を「イベント<TAB>matcher<TAB>command」の行で並べる（matcher の無い組は空の欄）。読めないとき・値が1つの
# object でないとき・形が Claude Code の hook の形でないとき（hooks が object でない・組が配列でない・matcher が文字列でない・
# hook の type が command でない・command が空か、タブや改行を含む）は 1
hook_rows() {
  jq -ser 'if length == 1 and (.[0] | type) == "object" and ((.[0].hooks // {}) | type) == "object" then
      [(.[0].hooks // {}) | to_entries[] | .key as $k
        | (.value | if type == "array" then .[] else error("組が配列でない") end)
        | if type == "object" and ((has("matcher") | not) or (.matcher | type) == "string") and (.hooks | type) == "array" then . else error("組の形") end
        | .matcher as $m | .hooks[]
        | if type == "object" and .type == "command" and (.command | type) == "string" and (.command | test("\\A[^\t\n\r]+\\z"))
          then "\($k)\t\($m // "")\t\(.command)" else error("hook の形") end] | sort | join("\n")
    else error("object でない") end' "$1" 2>/dev/null
}
# hook_all <file>: 比べる欄の全部（hooks の中身を timeout・asyncRewake などの欄ごとと、disableAllHooks）を、キーの順を揃えた1行で出す
hook_all() { jq -sSc '.[0] | {hooks: (.hooks // {}), disableAllHooks: (.disableAllHooks // false)}' "$1" 2>/dev/null; }
echo "-- hk-wired: $managed の hooks を $pkgset の hooks と比べる"
cmds=
if ! want=$(hook_rows "$pkgset"); then
  fail "hk-wired: パッケージの $pkgset を JSON の object で読めないか、hook の形でない"
elif [ -z "$want" ]; then
  fail "hk-wired: パッケージの $pkgset が hook を1つも持たない（比べる元が無い）"
else
  cmds=$(cut -f3 <<<"$want" | LC_ALL=C sort -u)
  if ! got=$(hook_rows "$managed"); then
    fail "hk-wired: managed settings の $managed を JSON の object で読めないか、hook の形でない"
  else
    sed 's/^/  | /' <<<"$got"
    n=$(grep -c . <<<"$want")
    if [ "$got" != "$want" ]; then
      fail "hk-wired: managed settings の hook がパッケージの settings.json の $n 本と違う"
      LC_ALL=C comm -23 <(echo "$want") <(echo "$got") | sed 's/^/  | 足りない: /'
      LC_ALL=C comm -13 <(echo "$want") <(echo "$got") | sed 's/^/  | 余分: /'
    elif [ "$(hook_all "$managed")" != "$(hook_all "$pkgset")" ]; then
      fail "hk-wired: managed settings の hook の組は揃うが、組の外の欄（timeout・asyncRewake・disableAllHooks など）がパッケージの settings.json と違う"
    else
      ok "hk-wired: managed settings の hook はパッケージの settings.json の $n 本と、欄ごとに揃う"
    fi
    # disableAllHooks が無いか false でないと、Claude Code は managed settings の hook も止める。パッケージと揃っていても FAIL にする
    if ! jq -se '.[0] | (has("disableAllHooks") | not) or .disableAllHooks == false' "$managed" >/dev/null 2>&1; then
      fail "hk-wired: managed settings の disableAllHooks が false でない（$(jq -sc '.[0].disableAllHooks' "$managed" 2>/dev/null)）。hook が全部止まる"
    else
      ok "hk-wired: managed settings は disableAllHooks で hook を止めていない"
    fi
  fi
  bad=0
  while IFS= read -r c; do
    [ -x "$c" ] || { fail "hk-wired: $c が実行できない"; bad=1; }
  done <<<"$cmds"
  [ "$bad" = 0 ] && ok "hk-wired: パッケージの settings.json が指す command $(grep -c . <<<"$cmds") 本はどれも実行できる"
fi

# 担当の課題（doing）。端末 tw のラベル issue= がこの課題を指す
ledger_init V
id=$(HC_TERMINAL_ID=tc "$kanban" add "$run の hook" --profile claude)
HC_TERMINAL_ID=tc "$kanban" set "$id" status=doing >/dev/null
echo "{\"labels\":{\"issue\":\"$id\"}}" >"$tmp/hc/tw.json"
export HC_TERMINAL_ID=tw

# hk-stop-block: doing で報告も問いも無いまま止まろうとすると、Stop フックが block を返す
step "hk-stop-block: 報告の無い担当の Stop フック" /opt/andon/hooks/stop <<<'{"stop_hook_active":false}'
jq -e '.decision == "block" and (.reason | length > 0)' "$tmp/step.out" >/dev/null \
  && ok "hk-stop-block: 報告も問いも無い doing の担当は block（理由つき）" || fail "hk-stop-block: block が出ない"

# hk-stop-bg: 終われば担当へ知らせる裏の仕事の終わりを待つだけのターンは、報告が無くても通す。終わった裏の仕事と数えない裏の仕事では今までどおり block
# フックは当てたパッケージの hooks/stop（tests/verify-andon.sh の偽のセルでは VERIFY_PACKAGE が偽のパッケージを指す）
stophook=${VERIFY_PACKAGE:-/opt/andon}/hooks/stop
# トランスクリプトの行は Claude Code が書く形（起動の結果・TaskStop の結果・知らせの待ち行列の行）を写す。
# ファイルの名前の頭は、待つもの（wait-）か、終わったか数えないもの（done-）か
now=$(date -u +%s)
iso() { date -u -d "@$((now + $1))" +%Y-%m-%dT%H:%M:%S.000Z; }
# 担当の端末 tw は 10 分前に作った（それより前の起動は、起き直す前のセッションのもの）
echo "{\"labels\":{\"issue\":\"$id\"},\"created_ms\":$(((now - 600) * 1000))}" >"$tmp/hc/tw.json"
launch_l() { # launch_l <起動の結果の JSON> <何秒前>
  jq -cn --argjson r "$1" --arg at "$(iso "-$2")" \
    '{type: "user", timestamp: $at, isSidechain: false, message: {role: "user", content: [{tool_use_id: "toolu_hk", type: "tool_result", content: "started"}]}, toolUseResult: $r}'
}
bash_l() { launch_l "{\"stdout\": \"\", \"stderr\": \"\", \"interrupted\": false, \"backgroundTaskId\": \"$1\", \"backgroundOutputPath\": \"/tmp/x/tasks/$1.output\"}" "$2"; }
agent_l() { launch_l "{\"isAsync\": true, \"status\": \"async_launched\", \"agentId\": \"$1\", \"description\": \"反論の段\", \"outputFile\": \"/tmp/x/tasks/$1.output\"}" "$2"; }
monitor_l() { launch_l "{\"taskId\": \"$1\", \"timeoutMs\": 1800000, \"persistent\": false}" "$2"; }
notice_l() { # notice_l <id> <status（空なら Monitor の出来事の知らせ）>
  jq -cn --arg id "$1" --arg st "$2" '{type: "queue-operation", operation: "enqueue", timestamp: "2026-12-03T00:00:00.000Z",
    content: ("<task-notification>\n<task-id>\($id)</task-id>\n" + (if $st == "" then "" else "<status>\($st)</status>\n" end) + "<summary>done</summary>\n</task-notification>")}'
}
stop_l() { launch_l "{\"message\": \"Successfully stopped task: $1\", \"task_id\": \"$1\", \"task_type\": \"local_bash\", \"command\": \"sleep 600\"}" 30; }
bash_l b0wait 60 >"$tmp/wait-bash.jsonl"
agent_l a0wait 60 >"$tmp/wait-agent.jsonl"
{ monitor_l m0wait 60; notice_l m0wait ''; } >"$tmp/wait-monitor.jsonl"
: >"$tmp/wait-hc.jsonl"
{ bash_l b0done 60; notice_l b0done completed; } >"$tmp/done-bash.jsonl"
{ bash_l b0stop 60; stop_l b0stop; } >"$tmp/done-stop.jsonl"
{ monitor_l m0done 60; notice_l m0done completed; } >"$tmp/done-monitor.jsonl"
bash_l b0before 1200 >"$tmp/done-before.jsonl"
stopin() { jq -cn --arg p "$tmp/$1.jsonl" '{stop_hook_active: false, transcript_path: $p, hook_event_name: "Stop"}'; }
waits() { # waits <名前> <何を待つか>: 報告の無いまま待つターンを通すか
  step "hk-stop-bg: $2を待つ担当の Stop フック" "$stophook" <<<"$(stopin "wait-$1")"
  [ ! -s "$tmp/step.out" ] && ok "hk-stop-bg: $2を待つターンは何も出さずに通す" || fail "hk-stop-bg: $2を待つターンを止めた"
}
dones() { # dones <名前> <何か>: 待ちに数えず、報告が無ければ block か
  step "hk-stop-bg: $2のあとの担当の Stop フック" "$stophook" <<<"$(stopin "done-$1")"
  jq -e '.decision == "block"' "$tmp/step.out" >/dev/null && ok "hk-stop-bg: $2は待ちに数えず、報告が無ければ block" || fail "hk-stop-bg: $2なのに block が出ない"
}
waits bash '裏の Bash の終わり'
waits agent '裏のサブエージェントの終わり'
waits monitor '期限の中の Monitor の終わり'
# 子の端末 twc は、親が tw で、終われば親へ知らせる（--no-notify でない）。この段の間だけ hc ls に出す
echo '{"terminals": [{"address": "tw"}, {"address": "twc"}]}' >"$tmp/hc/ls.json"
echo "{\"parent\": \"tw\", \"notify\": true, \"state\": \"live\", \"created_ms\": $(((now - 60) * 1000))}" >"$tmp/hc/twc.json"
waits hc '終われば知らせる hc の子の端末の終わり'
rm -f "$tmp/hc/ls.json" "$tmp/hc/twc.json"
dones bash '終わりの知らせが届いた裏の Bash '
dones stop 'TaskStop で止めた裏の Bash '
dones monitor 'status のある知らせが届いた Monitor '
dones before '自分の端末より前に起動した裏の Bash '
# 子の端末 twn は --no-notify で起動した（終わっても親へ知らせない）。この段の間だけ hc ls に出す
: >"$tmp/done-nonotify.jsonl"
echo '{"terminals": [{"address": "tw"}, {"address": "twn"}]}' >"$tmp/hc/ls.json"
echo "{\"parent\": \"tw\", \"notify\": false, \"state\": \"live\", \"created_ms\": $(((now - 60) * 1000))}" >"$tmp/hc/twn.json"
dones nonotify '--no-notify で起動した hc の子の端末'
rm -f "$tmp/hc/ls.json" "$tmp/hc/twn.json"
# 起動から2時間を過ぎた裏の Bash と期限を過ぎた Monitor。自分の端末より前の起動と分けるため、この段の間だけ tw を 5 時間前に作ったことにする
echo "{\"labels\":{\"issue\":\"$id\"},\"created_ms\":$(((now - 18000) * 1000))}" >"$tmp/hc/tw.json"
bash_l b0old 10800 >"$tmp/done-old.jsonl"
monitor_l m0expired 3600 >"$tmp/done-expired.jsonl"
dones old '起動から2時間を過ぎた裏の Bash '
dones expired '期限を過ぎた Monitor '
# 子の端末 twd は live のまま作業を終えた（status が done）。この段の間だけ hc ls に出す
: >"$tmp/done-idlechild.jsonl"
echo '{"terminals": [{"address": "tw"}, {"address": "twd"}]}' >"$tmp/hc/ls.json"
echo "{\"parent\": \"tw\", \"notify\": true, \"state\": \"live\", \"status\": {\"app\": \"claude-code\", \"state\": \"done\"}, \"created_ms\": $(((now - 60) * 1000))}" >"$tmp/hc/twd.json"
dones idlechild 'live のまま作業を終えた hc の子の端末'
rm -f "$tmp/hc/ls.json" "$tmp/hc/twd.json"
# 自分の端末の作られた時刻が読めない（tw に created_ms が無い）。今のセッションの起動か分からないので、裏の Bash を待ちに数えない
echo "{\"labels\":{\"issue\":\"$id\"}}" >"$tmp/hc/tw.json"
bash_l b0unknown 60 >"$tmp/done-unknown.jsonl"
dones unknown '自分の端末の作られた時刻が読めないときの裏の Bash '
echo "{\"labels\":{\"issue\":\"$id\"},\"created_ms\":$(((now - 600) * 1000))}" >"$tmp/hc/tw.json"

# hk-stop-pass: 報告を書けば、同じ Stop フックは何も出さずに通す
HC_TERMINAL_ID=tw "$kanban" report "$id" <<<"## Report
$run の検証" >/dev/null
step "hk-stop-pass: 報告を書いた担当の Stop フック" /opt/andon/hooks/stop <<<'{"stop_hook_active":false}'
[ ! -s "$tmp/step.out" ] && ok "hk-stop-pass: 報告のあとは何も出さずに通す" || fail "hk-stop-pass: 報告のあとも何かを出す"

# hk-pre-deny: コマンドの位置にある pgrep -f の Bash の呼び出しを、PreToolUse フックが deny と理由で返す
pretool() { jq -n --arg c "$1" '{tool_name: "Bash", tool_input: {command: $c}}'; }
step "hk-pre-deny: pgrep -f で待つ Bash の呼び出し" /opt/andon/hooks/pre-tool-use <<<"$(pretool 'while pgrep -f sample-site; do sleep 1; done')"
jq -e '.hookSpecificOutput | .hookEventName == "PreToolUse" and .permissionDecision == "deny" and (.permissionDecisionReason | length > 0)' "$tmp/step.out" >/dev/null \
  && ok "hk-pre-deny: コマンドの位置の pgrep -f は deny（理由つき）" || fail "hk-pre-deny: deny が出ない"

# hk-pre-pass: ふつうの呼び出しと、'pgrep -f' を引数の文字列に含むだけの呼び出しは、何も出さずに 0 で通す
for c in 'git status' "grep -n 'pgrep -f' AGENTS.md"; do
  if step "hk-pre-pass: Bash の呼び出し $c" /opt/andon/hooks/pre-tool-use <<<"$(pretool "$c")" && [ ! -s "$tmp/step.out" ]; then
    ok "hk-pre-pass: $c は何も出さずに通す"
  else
    fail "hk-pre-pass: $c で何かを出すか 0 で終わらない"
  fi
done

# hk-old-news: 前のバージョンが書いた形の控え（detail を map で書いていたころの通知。見本は検証する commit の
# internal/dispatcher/testdata/old-notifications.jsonl）を、当てた andon の Chief of Staff のフックが kind ごとの型で読み、
# 前のバージョンが描いた <news> の文（同じ置き場の old-notifications.txt）と同じ行で届ける。控えの置き方は3つ:
# 待ちの通知を Stop で届ける・前の turn に渡して確かめられていない通知を Stop で届け直す・待ちの通知を UserPromptSubmit で届ける。
# 見本が無い commit では未確認
td=$VERIFY_REPO/internal/dispatcher/testdata
oldnews() { # oldnews <何で> <フック> <控えを作る jq の式（$ns が見本の配列）> <フックの入力>
  mkdir -p "$HOME/.local/state/andon/dispatcher"
  jq -s "$3" "$td/old-notifications.jsonl" >"$HOME/.local/state/andon/dispatcher/sample-site.json"
  HC_TERMINAL_ID=tco step "hk-old-news: $1。前のバージョンの形の控えを持つ Chief of Staff のフック" "$2" <<<"$4"
  # <news> の見出しと末尾の2行（NewsFoot と </news>）を除いた通知の行
  local got want n raw
  got=$(jq -r '.hookSpecificOutput.additionalContext // empty' "$tmp/step.out" 2>/dev/null | sed -n '/^<news project="sample-site">$/,/^<\/news>$/p' | sed '1d' | sed '$d' | sed '$d')
  want=$(cat "$td/old-notifications.txt")
  n=$(grep -c . <<<"$want")
  # kind の型で読めなかった detail は、kind の文でなく「<id> <kind>: {…}」と JSON のまま描かれる
  raw=$(grep -E '^[^ ]* [a-z-]+: [{]' <<<"$got" || true)
  if [ -n "$raw" ]; then
    fail "hk-old-news: $1。kind の型で読めず、detail の JSON のまま描いた通知がある"
    sed 's/^/  | /' <<<"$raw"
  elif [ "$got" = "$want" ]; then
    ok "hk-old-news: $1。前のバージョンの形の通知 $n 件を、前のバージョンと同じ <news> の文で届けた"
  else
    fail "hk-old-news: $1。届けた <news> の文が、前のバージョンの文と違う（下の差分。< が当てた andon、> が前の文）"
    diff <(printf '%s\n' "$got") <(printf '%s\n' "$want") | sed 's/^/  | /'
  fi
}
if [ -s "$td/old-notifications.jsonl" ] && [ -s "$td/old-notifications.txt" ]; then
  echo '{"state":"live","turn":3,"labels":{"role":"chief-of-staff","project":"sample-site"}}' >"$tmp/hc/tco.json"
  oldnews "待ちの通知を Stop で届ける" "$stophook" '. as $ns | {reviewers: {}, pending: $ns}' \
    '{"stop_hook_active":false,"session_id":"s-old","prompt_id":"p-old"}'
  # 前の turn（p-prev）に渡して、その turn の終わりを見ていない通知は、別の turn の Stop で届け直す（drain の again）
  oldnews "前の turn に渡した通知を Stop で届け直す" "$stophook" \
    '. as $ns | {reviewers: {}, pending: [], hook: {terminal: "tco", via: "stop", session_id: "s-old", prompt_id: "p-prev", news: $ns}}' \
    '{"stop_hook_active":false,"session_id":"s-old","prompt_id":"p-next"}'
  oldnews "待ちの通知を UserPromptSubmit で届ける" "${VERIFY_PACKAGE:-/opt/andon}/hooks/user-prompt-submit" '. as $ns | {reviewers: {}, pending: $ns}' \
    '{"session_id":"s-old","prompt_id":"p-prompt","prompt":"続けて"}'
else
  echo "note hk-old-news: 検証する commit に前のバージョンの通知の見本（$td/old-notifications.jsonl・.txt）が無い。hk-old-news は未確認"
fi

# hk-other-pass: 担当でも Chief of Staff でもない端末では、パッケージの settings.json が指す hook がどれも何も出さずに 0 で通す
export HC_TERMINAL_ID=tx
if [ -z "$cmds" ]; then
  fail "hk-other-pass: パッケージの $pkgset から hook を読めていない（hk-wired の FAIL を見る）"
else
  other=0
  while IFS= read -r h; do
    if step "hk-other-pass: ラベルの無い端末の ${h##*/}" timeout 30 "$h" <<<'{}' && [ ! -s "$tmp/step.out" ]; then :; else
      fail "hk-other-pass: ラベルの無い端末で ${h##*/} が何かを出すか 0 で終わらない"; other=1
    fi
  done <<<"$cmds"
  [ "$other" = 0 ] && ok "hk-other-pass: ラベルの無い端末では $(grep -c . <<<"$cmds") 本とも何も出さずに通す"
fi

touch "$tmp/hc.calls" "$tmp/gh.calls"
echo "偽の hc への呼び出し: $(wc -l <"$tmp/hc.calls") 件。偽の gh への呼び出し: $(wc -l <"$tmp/gh.calls") 件"
sed 's/^/  /' "$tmp/hc.calls" "$tmp/gh.calls"
[ "$fails" = 0 ]
