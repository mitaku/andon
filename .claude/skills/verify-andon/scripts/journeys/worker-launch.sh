#!/usr/bin/env bash
# 担当の起動（features/worker-launch.md）。当てたあとにセルで起動した担当・レビュアーの起動の記録（library/launches.jsonl）を読み、
# 当てたパッケージで起動したかと、resume で起動し直した端末の最初のメッセージに印 [resume] があるか（wl-resume）を見る。読むだけ。
# 当てたあとの起動がまだ無いか、resume の起動を1件も確かめられなければ 3（未確認）。
set -uo pipefail
. "$(dirname "$0")/../cell.sh"

# wl-cos-session: 当てたあとの Chief of Staff の起動の記録のうち、command が端末のラベル session を読む形（internal/chiefofstaff の ReadsSession の
# 頭と末尾）の行の session が UUID で、動いている端末のラベルと同じで、その id のセッションの記録が 1 つある。読むだけ。当てた起動が無ければ未確認
cos_logs=("$ws"/projects/*/kanban/chief-of-staff/launches.jsonl)
for f in "${cos_logs[@]}"; do
  [ ! -f "$f" ] || jq -e -s . "$f" >/dev/null 2>&1 || fail "wl-cos-session: 起動の記録 $f が読めない"
done
cos=$(since "${cos_logs[@]}")
echo "-- wl-cos-session: 当てたあとの Chief of Staff の起動の記録 $(grep -c . <<<"$cos" || true) 件"
ncos=0 nlabel=0 unread=
head='s=$(andon issue session); ' tail=' ${s:+--session-id "$s"}'
while IFS= read -r row; do
  [ -n "$row" ] || continue
  cmd=$(jq -r '.command // ""' <<<"$row") addr=$(jq -r '.terminal // ""' <<<"$row") sid=$(jq -r '.session // ""' <<<"$row")
  if [[ "$cmd" != "$head"* || "$cmd" != *"$tail" ]]; then
    echo "  | $addr: command がラベル session を読まない形なので数えない"; continue
  fi
  ncos=$((ncos + 1))
  if ! [[ "$sid" =~ ^[0123456789a-f]{8}-[0123456789a-f]{4}-[0123456789a-f]{4}-[0123456789a-f]{4}-[0123456789a-f]{12}$ ]]; then
    fail "wl-cos-session: $addr の起動の session が UUID の形でない: ${sid:-null}"; continue
  fi
  # hc get の終了コード 3 は not_found（片付いた端末）。ほかの失敗と JSON でない答えは読めていないので、片付いたと数えない
  hrc=0
  t=$(hc get "$addr" --json 2>/dev/null) || hrc=$?
  if [ "$hrc" = 3 ]; then
    echo "  | $addr は片付いていて、ラベルは比べない"
  elif [ "$hrc" = 0 ] && jq -e 'type == "object"' <<<"$t" >/dev/null 2>&1; then
    nlabel=$((nlabel + 1))
    label=$(jq -r '.labels.session // ""' <<<"$t")
    [ "$label" = "$sid" ] || fail "wl-cos-session: $addr の端末のラベル session=（${label:-無し}）が起動の記録の session（$sid）と違う"
  else
    unread="$unread $addr"
    echo "  | $addr は hc get が読めない（終了コード $hrc）"
  fi
  nf=$(find "${CLAUDE_CONFIG_DIR:-$HOME/.claude}/projects" -mindepth 2 -maxdepth 2 -name "$sid.jsonl" 2>/dev/null | grep -c . || true)
  [ "$nf" = 1 ] || fail "wl-cos-session: $addr の session $sid のセッションの記録が 1 つでない（$nf 件）"
  echo "  | $addr: session $sid・セッションの記録 $nf 件"
done <<<"$cos"
if [ "$fails" != 0 ]; then :
elif [ "$ncos" = 0 ]; then
  echo "note wl-cos-session: 当てたあとに、ラベル session を読む command で Chief of Staff を起動していない。wl-cos-session は未確認。オーナーが andon open で起動し直したあとで打ち直す"
elif [ -n "$unread" ]; then
  echo "note wl-cos-session: 端末が読めない起動がある（${unread# }）。wl-cos-session は未確認。hc が答えるようになってから打ち直す"
elif [ "$nlabel" = 0 ]; then
  echo "note wl-cos-session: 端末のラベル session= を 1 件も比べていない（起動 $ncos 件の端末がどれも片付いている）。wl-cos-session は未確認。Chief of Staff の端末が動いている間に打ち直す"
else
  ok "wl-cos-session: 当てたあとの Chief of Staff の起動 $ncos 件は、session がセッションの記録と動いている端末のラベルに合う"
fi

# wl-settings: 当てたパッケージの andon issue create が、予約キーでないキーを課題を足さずに断り、--dry-run で予約キーから書いた欄と
# 足りないもの（profile）を書く次の1手を出す（何も書かない）。当てたあとに足した課題のうち、まだ起動していない（todo）もので、
# 足した直後のほかに予約キーを書いていないもの（あとの kanban set の値は次の起動まで欄に写らないのが正しい）は、依頼書が
# start --dry-run の写し（予約キーから書き直した欄）と同じで、欄を持つ。
wa=$pkg/bin/andon
if [ ! -x "$wa" ]; then
  echo "note wl-settings: 当てたパッケージの andon（$wa）が無い。wl-settings は未確認"
else
  sfails=$fails
  kb0=$(ls -d "$ws"/projects/*/kanban 2>/dev/null | sed -n 1p)
  sout=$("$wa" issue create "verify wl-settings" who=person --dry-run 2>&1); src=$?
  if [ "$src" = 1 ] && grep -qF '予約キーでない' <<<"$sout"; then echo "  | create who=person: 終了コード 1 で断った"
  else fail "wl-settings: andon issue create が予約キーでない who=person を断らない（終了コード $src）: $sout"; fi
  if [ -n "$kb0" ]; then
    sout=$(env KANBAN_ROOT="${kb0%/kanban}" "$wa" issue create "verify wl-settings" --brief - review=off estimate=small --dry-run <<<'# verify' 2>&1); src=$?
    if [ "$src" = 0 ] && grep -qx -- '- Review: off' <<<"$sout" && grep -qx -- '- Estimate: 小' <<<"$sout" && grep -qF "次: kanban set <足した id> 'profile=<名前>'" <<<"$sout"; then
      echo "  | create --dry-run: 欄を予約キーから書き、profile を書く次の1手を出した"
    else fail "wl-settings: andon issue create --dry-run が欄か次の1手を出さない（終了コード $src）: $sout"; fi
  fi
  ncmp=0
  for kb in "$ws"/projects/*/kanban; do
    [ -f "$kb/log.jsonl" ] || continue
    while read -r id; do
      [ -n "$id" ] && grep -qx 'status: todo' "$kb/issues/$id/issue.yaml" 2>/dev/null || continue
      nk=$(cell_rows "$kb/log.jsonl" | jq -c --arg id "$id" 'select(.id == $id and ((.change // {}) | keys | any(IN("review", "must_fix", "reviewer", "review_rounds", "merge", "deliverable", "acceptance", "estimate"))))' | grep -c . || true)
      [ "$nk" = 1 ] || continue
      d=$(env KANBAN_ROOT="${kb%/kanban}" "$wa" issue start "$id" --dry-run --json 2>/dev/null) || continue # 起動の確かめで断る課題（after・profile が無いなど）は比べない
      ncmp=$((ncmp + 1))
      if cmp -s <(jq -j '.brief // ""' <<<"$d") "$kb/issues/$id/brief.md" && grep -qx '## Settings' "$kb/issues/$id/brief.md"; then echo "  | $id: 依頼書の欄は予約キーの写し"
      else fail "wl-settings: $id の依頼書の ## Settings 欄が予約キーの写しでない（start --dry-run が書き直す）"; fi
    done < <(since "$kb/log.jsonl" | jq -r 'select(.change.add) | .id' | sort -u)
  done
  # ok は、--dry-run の確かめと、起動前の課題の依頼書との比べの両方を通したときだけ。どちらかを打てなければ note だけで未確認にする
  if [ "$fails" != "$sfails" ]; then :
  elif [ -z "$kb0" ]; then
    echo "note wl-settings: セルにプロジェクトの kanban が無く、create --dry-run の欄と次の1手を確かめられない。wl-settings は未確認"
  elif [ "$ncmp" = 0 ]; then
    echo "note wl-settings: create は予約キーでないキーを断り、--dry-run で欄と次の1手を出したが、比べられる課題（当てたあとに足し、起動前で、そのあと予約キーを書き直していない）が無く、依頼書の欄は確かめていない。wl-settings は未確認。Chief of Staff が andon issue create で課題を足したあとで打ち直す"
  else
    ok "wl-settings: andon issue create は予約キーでないキーを断り、--dry-run で欄と次の1手を出す。当てたあとに足した起動前の課題 $ncmp 件の依頼書は予約キーの写し"
  fi
fi

wfails=$fails # wl-settings の失敗を wl-terminal の判定に数えない
lines=$(since "$ws"/projects/*/kanban/issues/*/library/launches.jsonl)
n=$(grep -c . <<<"$lines" || true)
echo "-- wl-record: 当てたあとの起動の記録 $n 件"
[ "$n" -gt 0 ] || { echo "note wl-record: 当てたあとに担当もレビュアーも起動していない。Chief of Staff が次に課題を起動したあとで打ち直す"; exit 3; }
jq -c '{at, issue, role, launch, profile, terminal, package: .package | {commit, source, drift}}' <<<"$lines" | sed 's/^/  | /'
bad=$(jq -c --arg c "$a_commit" --arg p "$pkg" 'select(.package.commit != $c or .package.drift != false or .package.root != $p)' <<<"$lines")
wrec= # wl-record を確かめた（ok）か。wl-resume の note が、落ちた wl-record を確かめたと書かないために控える
[ -z "$bad" ] && { ok "wl-record: 当てたあとの起動 $n 件は、全部が当てた commit のパッケージ（$pkg・食い違い無し）で起動した"; wrec=ok; } \
  || { fail "wl-record: 当てた commit と違うパッケージか、食い違いのあるパッケージで起動した"; wfails=$((wfails + 1)); sed 's/^/  | /' <<<"$bad"; } # wl-record の失敗も wl-terminal の判定に数えない

# wl-terminal: 起動した端末のうち今も動いているものが、記録の template と課題のラベルで立っている（読むだけ）。
# hc get の終了コード 3 は not_found（片付いた端末）。ほかの失敗と JSON の object でない答えは読めていないので、片付いたと数えず未確認にする。
# ラベルを 1 件も比べていない（どの端末も片付いている）回も未確認にする（wl-cos-session と同じ）
wunread= wcmp=0
while IFS=$'\t' read -r addr issue; do
  [ -n "$addr" ] || continue
  hrc=0
  t=$(hc get "$addr" --json 2>/dev/null) || hrc=$?
  if [ "$hrc" = 3 ]; then
    echo "  | $addr（$issue）は片付いている"; continue
  fi
  if [ "$hrc" != 0 ] || ! jq -e 'type == "object"' <<<"$t" >/dev/null 2>&1; then
    wunread="$wunread $addr"
    echo "  | $addr（$issue）は hc get が読めない（終了コード $hrc）"; continue
  fi
  wcmp=$((wcmp + 1))
  echo "  | $addr（$issue）: $(jq -c '{state, labels: (.labels | {issue, role})}' <<<"$t")"
  [ "$(jq -r '.labels.issue // empty' <<<"$t")" = "$issue" ] || fail "wl-terminal: $addr のラベル issue= が $issue でない"
done < <(jq -r '[.terminal, .issue] | @tsv' <<<"$lines" | sort -u)
wterm= # wl-terminal を確かめた（ok）か落ちた（fail）か。wl-resume の note が、確かめていない wl-terminal を確かめたと書かないために控える
if [ "$fails" != "$wfails" ]; then wterm=fail
elif [ -n "$wunread" ]; then
  echo "note wl-terminal: 端末が読めない起動がある（${wunread# }）。wl-terminal は未確認。hc が答えるようになってから打ち直す"
elif [ "$wcmp" = 0 ]; then
  echo "note wl-terminal: 端末のラベル issue= を 1 件も比べていない（当てたあとに起動した端末がどれも片付いている）。wl-terminal は未確認。起動した担当かレビュアーの端末が動いている間に打ち直す"
else
  ok "wl-terminal: 動いている端末は、起動した課題のラベルを持つ"; wterm=ok
fi

# wl-review-brief: 当てたあとに dispatcher が起動したレビュアーの課題の依頼書が、対象の repo の REVIEW.md を先に読む指示を持つ（読むだけ）。
# レビュアーの起動が無ければ note を出して先へ進む（wl-resume は別に見る）
rv=$(jq -r 'select(.role == "reviewer" and .launch == "start") | .issue' <<<"$lines" | sort -u)
nrv=$(grep -c . <<<"$rv" || true)
echo "-- wl-review-brief: 当てたあとのレビュアーの起動 $nrv 件"
if [ "$nrv" = 0 ]; then
  echo "note wl-review-brief: 当てたあとにレビュアーが起動していない。Review: on の課題のレビューが起動したあとで打ち直す"
else
  rvbad=0
  while read -r issue; do
    brief=$(ls "$ws"/projects/*/kanban/issues/"$issue"/brief.md 2>/dev/null | sed -n 1p)
    if [ -z "$brief" ]; then
      fail "wl-review-brief: $issue の依頼書が読めない"; rvbad=1
    elif grep -qF '`REVIEW.md` があれば先に読み' "$brief"; then
      echo "  | $issue: 依頼書に REVIEW.md を読む指示がある"
    else
      fail "wl-review-brief: $issue の依頼書（$brief）に REVIEW.md を読む指示が無い"; rvbad=1
    fi
  done <<<"$rv"
  if [ "$rvbad" = 0 ]; then ok "wl-review-brief: 当てたあとのレビュアー $nrv 件の依頼書は、全部 REVIEW.md を読む指示を持つ"; fi
fi

# wl-resume: 当てたあとに andon issue resume（launch が resume。--fresh の fresh は印を付けないので数えない）で起動した端末の最初のメッセージに、
# 送り手の印 [resume] がある。判定は製品（spawn.Marked と振り返りの machineText）と同じで、貼った文の包みを外した文の頭か、最後の段落の頭が印。
# 読むのは、Claude Code なら起動の記録の session のセッションの記録（<CLAUDE_CONFIG_DIR>/projects/*/<session>.jsonl）で、起動の at から、
# 同じ課題の次の起動か次に当てた時刻の前までの、最初のオーナーの印（origin.kind が human）の user の文（hc が打ち込んだ文はこの印を持つ。
# 道具の結果・裏の作業の知らせ〈origin.kind が task-notification〉・isMeta・isSidechain は除く。振り返りの typed と同じ見分け方）。印が無ければ壊れ。
# セッションの記録が読めない（Codex・記録が無い）ときは hc read の画面（履歴を含む）の、その課題の「の続き」の行を参考に出すだけで、未確認にする
# （画面は前の起動の文や担当の言い直しも映し、今回の起動の文と結び付けられないので、ok の証拠にも壊れの証拠にもしない）。1件も確かめられなければ終了コード 3
res=$(jq -c 'select(.launch == "resume")' <<<"$lines")
nres=$(grep -c . <<<"$res" || true)
echo "-- wl-resume: 当てたあとの resume の起動 $nres 件"
conf=$(mktemp "$tmp/wl-resume.XXXXXX")
rfails=$fails # ほかの細かい機能の失敗を wl-resume の判定に数えない（落ちた回も、wl-resume の ok か note を出してから 1 で終える）
cfg=${CLAUDE_CONFIG_DIR:-$HOME/.claude}
while IFS=$'\x1f' read -r at issue addr harness session; do
  [ -n "$at" ] || continue
  up=$(jq -rs --arg i "$issue" --arg a "$at" --arg u "$a_until" '[(.[] | select(.issue == $i and .at > $a) | .at), ($u | select(. != ""))] | min // empty' <<<"$lines")
  f=
  if [ "$harness" = claude ] && [ -n "$session" ]; then
    f=$(find "$cfg/projects" -mindepth 2 -maxdepth 2 -name "$session.jsonl" 2>/dev/null | sed -n 1p)
  fi
  if [ -n "$f" ]; then
    msg=$(jq -c --arg t "${at:0:19}" --arg u "${up:0:19}" 'select(.type == "user" and .origin.kind == "human" and .isMeta != true and .isSidechain != true
        and (.timestamp // "")[0:19] >= $t and ($u == "" or (.timestamp // "")[0:19] < $u))
      | .message.content | if type == "string" then . elif type == "array" then (map(select(.type == "text") | .text) | join("\n")) else "" end
      | select(length > 0)' "$f" 2>/dev/null | sed -n 1p)
    if [ -z "$msg" ]; then
      echo "  | $addr（$issue・$at）: セッションの記録 $f に、起動から ${up:-今} までの user の文が無い。未確認"
      continue
    fi
    # 外す空白は製品と同じにする。文の両端は strings.TrimSpace（Unicode の空白。jq の \s）、包みの前後は Go の正規表現の \s（[\t\n\f\r ]）、
    # 印の前は spawn.Marked の TrimLeft（空白・タブ・改行・復帰）。jq の \s は全角の空白や NBSP も外すので、包みと印の前には使わない
    if jq -e 'sub("^\\s+"; "") | sub("\\s+$"; "") | sub("^<pasted_content[^>]*>[\t\n\f\r ]*"; "") | sub("[\t\n\f\r ]*</pasted_content[^>]*>$"; "")
        | (sub("^[ \t\r\n]+"; "") | startswith("[resume] ")) or (split("\n\n") | last | sub("^[ \t\r\n]+"; "") | startswith("[resume] "))' <<<"$msg" >/dev/null; then
      echo "  | $addr（$issue・$at）: セッションの記録の最初のメッセージに印 [resume] がある"; echo x >>"$conf"
    else
      fail "wl-resume: $addr（$issue・$at）の最初のメッセージの頭にも最後の段落の頭にも [resume] が無い: $(jq -r 'sub("\\s*</pasted_content[^>]*>\\s*$"; "") | split("\n\n") | last | .[0:80]' <<<"$msg")"
    fi
    continue
  fi
  seen=$(hc read "$addr" --lines 5000 2>/dev/null | grep -E "課題 \`[^\`]*/$issue\` の続き" || true)
  if [ -z "$seen" ]; then
    echo "  | $addr（$issue・$at）: セッションの記録が読めず（harness ${harness:--}・session ${session:--}）、画面にも続きの行が無い。未確認"
  elif grep -vqE "\[resume\] 課題 \`[^\`]*/$issue\` の続き" <<<"$seen"; then
    echo "  | $addr（$issue・$at）: 画面に印の無い続きの行がある（前の起動の文か、担当の言い直しかもしれない）。未確認"
  else
    # 続きから起動すると前の起動の印つきの文も画面に映り、今回の起動の文と結び付けられない。画面だけでは確かめたことにしない
    echo "  | $addr（$issue・$at）: 画面の続きの行は全部印 [resume] つきだが、今回の起動の文か前の起動の文かを画面では分けられない。未確認（参考）"
  fi
done < <(jq -r '[.at, .issue, .terminal, (.harness.name // ""), (.session // "")] | join("\u001f")' <<<"$res")
nconf=$(grep -c . "$conf" || true)
if [ "$fails" != "$rfails" ]; then : # wl-resume の FAIL の行が理由
elif [ "$nconf" = 0 ]; then
  # wl-record・wl-terminal の結果は控えた値で書き分ける（ほかの細かい機能が落ちた回もここに来る）
  if [ "$wrec" != ok ]; then checked="wl-record は上の FAIL のとおり落ちていて、wl-resume は未確認"
  elif [ "$wterm" = ok ]; then checked="wl-record と wl-terminal は確かめたが、wl-resume は未確認"
  elif [ "$wterm" = fail ]; then checked="wl-record は確かめたが、wl-terminal は上の FAIL のとおり落ちていて、wl-resume は未確認"
  else checked="wl-record は確かめたが、wl-terminal は上の note wl-terminal のとおり未確認で、wl-resume も未確認"; fi
  echo "note wl-resume: 当てたあとの resume の起動を、画面でもセッションの記録でも確かめられなかった（起動 $nres 件）。$checked。Chief of Staff が andon issue resume で担当を起動し直したあとで打ち直す"
else
  ok "wl-resume: 当てたあとの resume の起動 $nconf 件は、最初のメッセージに印 [resume] がある（確かめられなかったもの $((nres - nconf)) 件）"
fi
[ "$fails" = 0 ] || exit 1
[ "$nconf" != 0 ] || exit 3
