#!/usr/bin/env bash
# ハーネスの受け口（features/otel.md）。受け口が listen しているかと、当てたあとに起動した Claude Code の担当・レビュアーの
# 課題の置き場（~/.local/state/andon/otel/<slug>/issues/<id>/traces.jsonl）を読む。読むだけ。何も起動しない・止めない。
# 当てたあとに Claude Code で起動した課題がまだ無いか、どの課題もまだ記録を持たないか、流れを出した課題の記録に interaction がまだ無いか、
# 次に当てた時刻が読めなければ 3（未確認）。FAIL が 1 つでもあれば、未確認があっても 1。
set -uo pipefail
. "$(dirname "$0")/../cell.sh"
# 段は前の段が落ちても止めず、どれも自分の ok・FAIL・note を出す（features/README.md の「証拠と未確認の書き方」）。段の ok は、段の頭で控えた
# 落ちた数（fails）と比べて自分の段の FAIL だけで決める。前の段の結果に頼る段（ot-trace は ot-records が数えた課題）は、頼る結果が無ければ
# 理由を書いた note を出す。終了コードは最後に決める: FAIL が 1 つでもあれば 1、未確認（unconf）があれば 3、ほかは 0
unconf=false
root=${XDG_STATE_HOME:-$HOME/.local/state}/andon/otel

# ot-listen: 127.0.0.1:4318 が andon の受け口の名前を返す（今の状態）
name=$(curl -s -m 2 http://127.0.0.1:4318/ 2>/dev/null | tr -d '\r\n') || name=
echo "-- ot-listen: GET http://127.0.0.1:4318/ → ${name:-返らない}"
[ "$name" = andon-otel ] && ok "ot-listen: 受け口が listen し、名前 andon-otel を返す" || fail "ot-listen: 受け口が listen していないか、ほかのプロセスがポートを取っている"
# 当てる道具は受け口を起動し直す（ot-applied）が、前のバージョンの道具で当てたときや失敗したときは残る。検証する commit を当てる前から動く受け口は、
# その commit の受け口のコード（internal/otel/ の受けて書く処理・落とす属性）を持たない。記録の読み方が変わるので書き出す。
# 見えるのは今動いている受け口だけで、検証する間に記録を書いた受け口が別のこともある（起動が当てた時刻より後のとき）。
# 起動の時刻は ps の lstart（秒まで。ps と date は同じ TZ で読む）。当てた時刻と同じ秒の起動は当てたあとに数える。
rfound=0
while read -r rpid rargs; do
  case "$rargs" in *"andon otel serve"*) ;; *) continue ;; esac
  rfound=$((rfound + 1))
  rs=$(date -d "$(ps -o lstart= -p "$rpid" 2>/dev/null)" +%s 2>/dev/null) || rs=
  rstart=$([ -n "$rs" ] && date -u -d "@$rs" +%Y-%m-%dT%H:%M:%SZ || echo ?)
  rexe=$(readlink "/proc/$rpid/exe" 2>/dev/null) || rexe=?
  echo "  | 受け口: pid $rpid・起動 $rstart・実体 $rexe"
  if [ "$rstart" = ? ]; then
    echo "note ot-listen: 受け口の起動の時刻が読めない。置き場の記録を当てた commit の受け口が書いたかは確かめていない"
  elif [[ "$rstart" < "$a_at" ]]; then
    echo "note ot-listen: 受け口は検証する commit を当てた $a_at より前から動いている。ot-codex・ot-records の落とした・残ったの判定（ok も FAIL も）は前のコードの受け口の結果で、検証する commit の internal/otel/ の受けて書く処理は確かめていない"
  else
    echo "note ot-listen: 受け口は $rstart に起動した。検証する間（$a_at から）のうちそれより前の記録は、今は動いていない別の受け口が書いた"
  fi
done < <(ps -eo pid=,args= 2>/dev/null)
[ "$rfound" -gt 0 ] || echo "note ot-listen: 受け口のプロセスが ps に見えない（ps が無いか、別の名前空間）。置き場の記録を書いた受け口のコードは確かめていない"

# ot-applied: 受け口のプロセス（argv が「<パッケージ>/bin/andon otel serve」）の実体が当てたパッケージで、起動の時刻が最後に当てた時刻より後（今の状態）
rpid=
for p in /proc/[0-9]*; do
  mapfile -d '' -t argv 2>/dev/null <"$p/cmdline" || continue
  if [ "${#argv[@]}" = 3 ] && [ "${argv[0]}" = "$pkg/bin/andon" ] && [ "${argv[1]} ${argv[2]}" = "otel serve" ]; then rpid=${p#/proc/}; fi
done
if [ -z "$rpid" ]; then
  fail "ot-applied: $pkg/bin/andon otel serve のプロセスが無い"
else
  exe=$(readlink "/proc/$rpid/exe" 2>/dev/null) || exe=
  st=$(cat "/proc/$rpid/stat" 2>/dev/null) || st=
  read -ra f <<<"${st##*) }"
  btime=$(awk '/^btime /{print $2}' /proc/stat)
  started_ms=$((btime * 1000 + ${f[19]:-0} * 1000 / $(getconf CLK_TCK))) # stat の 22 番目（状態から数えて 20 番目）は起動からの tick
  echo "-- ot-applied: pid $rpid・実体 ${exe:-読めない}・起動 $(date -u -d "@$((started_ms / 1000))" +%Y-%m-%dT%H:%M:%SZ)"
  if [ -z "$exe" ] || [[ "$exe" == *"(deleted)" ]]; then
    fail "ot-applied: 受け口の実体 ${exe:-（読めない）} が今のパッケージのファイルでない（消えたファイルか読めない。前のパッケージのまま動いている）"
  elif [ "$started_ms" -lt "$now_ms" ]; then
    fail "ot-applied: 受け口の起動が最後に当てた時刻より前（前のパッケージのまま動いている）"
  else
    ok "ot-applied: 受け口の実体は当てたパッケージで、最後に当てた時刻より後に起動している"
  fi
fi

# ot-codex: 当てたあとに Codex のプロファイルで起動した課題ごとに、置き場の traces.jsonl と logs.jsonl を読む（ADR-0060 受け入れ条件 17）。
# 記録が無いことは報告に書く条件なので、note にして道の終了コードを変えない。個人の属性かツールの出力が残っていれば fail。
# 数えるのは、その課題を当てたあとに Codex で最初に起動した時刻より後の時刻（span の startTimeUnixNano・ログの timeUnixNano）を
# 持つ行だけ（同じ課題の前の起動の行で ok にしない）。起動の記録の時刻は秒までなので、起動と同じ秒の行は前の起動のものと
# 見分けられず、数えない（次の秒の頭から数える。Codex は立ち上がりに 1 秒より長くかかる）。検証する commit のあとに別の commit を
# 当てていれば、ot-records と同じく、その時刻（秒まで）より前の時刻を持つ行だけを数える（次に当てたあとに起動し直した記録で ok にしない）。
# 個人の属性とツールの出力は、前の行も次に当てたあとの行も、壊れた行の後ろの行も含めてファイルの全部を見る。
# codex_kind は、行ごとに、数える行（in）・resource に andon.issue か andon.role が無い行（noattr）・時刻がどれも起動より前か同じ秒の行（early）・
# それ以外（次に当てた時刻より後。late）のどれかを出す。$t・$u はナノ秒で、$u が 0 なら上の端は無い。壊れた行は飛ばして数える。
# Codex のログは timeUnixNano を "0" で送り、時刻は observedTimeUnixNano にだけある（v0.166.0）ので、それも読む。
codex_kind='fromjson? | objects
  | [.. | objects | (.startTimeUnixNano?, .timeUnixNano?, .observedTimeUnixNano?) | select(type == "string" or type == "number") | (tonumber? // 0)] as $ts
  | if ([((.resourceSpans // .resourceLogs)[0]?.resource.attributes?)[]? | objects | .key] | (index("andon.issue") == null or index("andon.role") == null)) then "noattr"
    elif any($ts[]; . >= $t and ($u == 0 or . < $u)) then "in"
    elif all($ts[]; . < $t) then "early"
    else "late" end'
# 次に当てた時刻（ナノ秒）。ot-codex と ot-records が上の端に使う。今も当たっていれば 0
# cell.sh の since と breakdown.sh は時刻を字の順で比べる。字の順が時刻の順になるのは、秒までの UTC の Z の形（2026-01-01T00:00:00Z）だけで、
# 読めない字（英字は数字より後に並ぶ）では端が無くなり、+01:00 などのずれの付いた形では端がずれて、別の commit の記録まで数えてしまう。
# 当てた間の端（当てた時刻・次に当てた時刻）がその形でなければ（ubad）、当てた間で絞る段（ot-codex・ot-records・ot-trace-codex・ot-breakdown-codex）を、
# dispatcher が切り替わった間の端がその形でなければ（dbad）、その間で結果の記録を絞る段（ot-breakdown-codex・ot-breakdown・ot-knowledge・ot-ciwait）を、
# 数えずに note を出して未確認にし、後ろの段へ進む。ot-breakdown は起動の記録も当てた間で読むので、ubad でも数えない。
# 検証する commit を当てた回の記録に switched_at が無い（cell.sh の $d_nosw）ときも、dispatcher が切り替わった間の下の端が決まらない（cell.sh は
# 当てた時刻に戻すが、当ててから前の dispatcher が見回りを終えるまでの結果の記録は前のパッケージが書く）ので、dbad と同じに扱う
zform='^[0123456789]{4}-[0123456789]{2}-[0123456789]{2}T[0123456789]{2}:[0123456789]{2}:[0123456789]{2}Z$'
# zreal <時刻>: 秒までの UTC の Z の形の時刻を date が読み、同じ字に戻す（形だけ合う実在しない日時でない）
zreal() { [ "$(date -u -d "$1" +%Y-%m-%dT%H:%M:%SZ 2>/dev/null)" = "$1" ]; }
# zbad <名前> <時刻>: 時刻が空でなく、秒までの UTC の Z の形でないか date が読めなければ、理由の1行を出す
zbad() { [ -z "$2" ] || { [[ "$2" =~ $zform ]] && date -u -d "$2" +%s >/dev/null 2>&1; } || echo "$1 $2 が読めない（秒までの UTC の Z の形でない）"; }
ubad_why=$(zbad 当てた時刻 "$a_at"; zbad 次に当てた時刻 "$a_until") ubad_why=${ubad_why//$'\n'/・}
dbad_why=$(zbad 'dispatcher に切り替わった時刻' "$d_at"; zbad '次の dispatcher に切り替わった時刻' "$d_until") dbad_why=${dbad_why//$'\n'/・}
[ -z "$d_nosw" ] || dbad_why=${dbad_why:+$dbad_why・}$d_nosw
u=0 ubad=false dbad=false
[ -z "$ubad_why" ] || ubad=true
[ -z "$dbad_why" ] || dbad=true
if [ -n "$a_until" ] && [ "$ubad" = false ]; then u=$(date -u -d "$a_until" +%s)000000000; fi
if [ "$dbad" = true ]; then unconf=true; fi
if [ "$ubad" = true ]; then
  unconf=true
  echo "note ot-codex: $ubad_why（ot-codex と ot-records の数える間の端が決まらないので、どちらも確かめない）"
fi
cx=0
cx_fails0=$fails
prev=
while IFS=$'\t' read -r kanban id at; do
  [ -n "$id" ] || continue
  [ "$kanban/$id" != "$prev" ] || continue # 同じ課題は最初の起動の時刻で数える（並びは課題ごとに時刻の順）
  prev=$kanban/$id
  slug=$(basename "$(dirname "$kanban")")
  t=$(date -u -d "$at" +%s 2>/dev/null) || { echo "  | $slug/$id: 起動の時刻 $at が読めない"; continue; }
  for kind in traces logs; do
    f=$root/$slug/issues/$id/$kind.jsonl
    [ -f "$f" ] || { echo "  | $slug/$id: Codex の $kind.jsonl が無い"; continue; }
    kinds=$(jq -rR --argjson t "$((t + 1))000000000" --argjson u "$u" "$codex_kind" "$f" 2>/dev/null)
    tied=$(grep -cx in <<<"$kinds" || true) early=$(grep -cx early <<<"$kinds" || true) late=$(grep -cx late <<<"$kinds" || true) noattr=$(grep -cx noattr <<<"$kinds" || true)
    email=$(grep -c '"user.email"' "$f" || true)
    output=$(jq -cR 'fromjson? | .. | objects | select(.attributes? and ((.attributes | map(select(.key == "event.name")) | .[0].value.stringValue) == "codex.tool_result" or .eventName? == "codex.tool_result")) | .attributes[] | select(.key == "output")' "$f" 2>/dev/null | grep -c . || true)
    echo "  | $slug/$id: Codex の $kind.jsonl の、起動（$at）より後${a_until:+で次に当てた時刻より前}で andon.issue・andon.role を持つ行 $tied・起動より前か同じ秒の行 $early・次に当てた時刻（${a_until:-無し}）より後の行 $late・andon.issue か andon.role の無い行 $noattr・user.email を持つ行 $email・codex.tool_result の output $output"
    [ "$email" = 0 ] || fail "ot-codex: $f に user.email が残っている"
    [ "$output" = 0 ] || fail "ot-codex: $f に codex.tool_result の output が残っている"
    [ "$tied" -gt 0 ] && cx=$((cx + 1))
  done
done < <([ "$ubad" = true ] || for f in "$ws"/projects/*/kanban/issues/*/library/launches.jsonl; do
  since "$f" | jq -r --arg k "${f%/issues/*}" 'select(.profile | test("codex")) | [$k, .issue, .at] | @tsv'; done | sort -t$'\t' -k1,1 -k2,2 -k3,3)
if [ "$ubad" = true ]; then
  : # 上の note ot-codex が理由
elif [ "$fails" -gt "$cx_fails0" ]; then
  : # ot-codex の FAIL の行が理由。ok を出さない
elif [ "$cx" -gt 0 ]; then
  ok "ot-codex: 当てたあとに Codex で起動した課題の記録 $cx 本が課題に結ばれ、user.email と codex.tool_result の output が無い"
else
  echo "note ot-codex: 当てたあとに Codex で起動した課題の記録が無い（Codex の起動が無いか、送っていない・結べていない）。受け入れ条件 17 のとおり、その事実を報告に書く"
fi

# ot-records: 当てたあとに Claude Code のプロファイル（codex でない）で起動した課題ごとに、置き場の traces.jsonl を読む。
# 数えるのは ot-codex と同じく、その課題を当てたあとに Claude Code で最初に起動した時刻より後の時刻（span の startTimeUnixNano）を持つ
# claude_code.llm_request の span がある行だけ（同じ課題の前の起動の行で ok にしない）。起動の記録の時刻は秒までなので、起動と同じ秒の
# span は前の起動のものと見分けられず、数えない（次の秒の頭から数える）。検証する commit のあとに別の commit を当てていれば、
# その時刻（秒まで）より前の span だけを数える（次に当てたあとに起動し直した記録で ok にしない）。user.email は、前の行も含めてファイルの全部を見る。
# records_kind は、claude_code.llm_request の span を持つ行ごとに、数える行（in）・resource に andon.issue か andon.role が無い行（noattr）・
# span がどれも起動より前か同じ秒の行（early）・それ以外（次に当てた時刻より後。late）のどれかを出す。$t・$u はナノ秒で、$u が 0 なら上の端は無い。
# 壊れた行・span の形でない行は飛ばして数える（途中の 1 行で数えるのをやめない）
records_kind='fromjson? | .resourceSpans[0]? | objects
  | [.scopeSpans[]?.spans[]? | objects | select(.name == "claude_code.llm_request") | ((.startTimeUnixNano // 0) | (tonumber? // 0))] as $ts
  | select($ts | length > 0)
  | if ((.resource.attributes // []) | map(.key?) | (index("andon.issue") == null or index("andon.role") == null)) then "noattr"
    elif any($ts[]; . >= $t and ($u == 0 or . < $u)) then "in"
    elif all($ts[]; . < $t) then "early"
    else "late" end'
lines=$(since "$ws"/projects/*/kanban/issues/*/library/launches.jsonl | jq -c 'select(.profile | test("codex") | not)')
n=$(grep -c . <<<"$lines" || true)
echo "-- ot-records: 当てたあとに Claude Code で起動した課題の起動 $n 件"
rec_fails0=$fails
seen=0 seenl=()
if [ "$ubad" = true ]; then
  echo "note ot-records: $ubad_why。数える span の間の端が決まらないので確かめない"
elif [ "$n" = 0 ]; then
  unconf=true
  echo "note ot-records: 当てたあとに Claude Code の担当もレビュアーも起動していない。Chief of Staff が次に課題を起動したあとで打ち直す"
fi
prev=
while IFS=$'\t' read -r kanban id at; do
  [ -n "$id" ] || continue
  [ "$kanban/$id" != "$prev" ] || continue # 同じ課題は最初の起動の時刻で数える（並びは課題ごとに時刻の順）
  prev=$kanban/$id
  slug=$(basename "$(dirname "$kanban")")
  t=$(date -u -d "$at" +%s 2>/dev/null) || { echo "  | $slug/$id: 起動の時刻 $at が読めない"; continue; }
  f=$root/$slug/issues/$id/traces.jsonl
  [ -f "$f" ] || { echo "  | $slug/$id: 記録が無い（まだターンが無いか、受け口が止まっていた）"; continue; }
  kinds=$(jq -rR --argjson t "$((t + 1))000000000" --argjson u "$u" "$records_kind" "$f" 2>/dev/null)
  llm=$(grep -cx in <<<"$kinds" || true) early=$(grep -cx early <<<"$kinds" || true) late=$(grep -cx late <<<"$kinds" || true) noattr=$(grep -cx noattr <<<"$kinds" || true)
  email=$(grep -c '"user.email"' "$f" || true)
  echo "  | $slug/$id: claude_code.llm_request を持つ行のうち、起動（$at）より後${a_until:+で次に当てた時刻より前}で andon.issue・andon.role を持つ行 $llm・起動より前か同じ秒の行 $early・次に当てた時刻（${a_until:-無し}）より後の行 $late・andon.issue か andon.role の無い行 $noattr・user.email を持つ行 $email"
  [ "$email" = 0 ] || fail "ot-records: $f に user.email が残っている"
  if [ "$llm" -gt 0 ]; then seen=$((seen + 1)); seenl+=("$kanban"$'\t'"$id"); fi
done < <([ "$ubad" = true ] || for f in "$ws"/projects/*/kanban/issues/*/library/launches.jsonl; do
  since "$f" | jq -r --arg k "${f%/issues/*}" 'select(.profile | test("codex") | not) | [$k, .issue, .at] | @tsv'; done | sort -t$'\t' -k1,1 -k2,2 -k3,3)
if [ "$ubad" = true ] || [ "$n" = 0 ]; then
  : # 上の note ot-records が理由
elif [ "$fails" -gt "$rec_fails0" ]; then
  : # ot-records の FAIL の行が理由。ok を出さない（前の段の FAIL では黙らない）
elif [ "$seen" = 0 ]; then
  unconf=true
  echo "note ot-records: 当てたあとに起動した課題のどれにも、まだ数える claude_code.llm_request の記録が無い（前の起動の記録と、次に当てたあとの記録は数えない）。担当が 1 ターン以上動いたあとで打ち直す"
else
  ok "ot-records: 当てたあとに起動した $seen 件の課題の記録に claude_code.llm_request と andon.issue・andon.role があり、user.email が無い"
fi

# ot-trace: ot-records が数えた課題から、置き場の記録に interaction のある課題を先に選び、当てたパッケージの andon issue trace --otlp を打つ（読むだけ）。
# 選び方と判定は scripts/trace.sh。どの課題にも interaction がまだ無ければ（最初のターンの途中）、未確認の note にして ok にしない。
# ot-records が数えた課題が無ければ（ot-records が未確認の回）、選ぶ課題が無いので note にして未確認にする。ot-records が落ちた回も、数えた課題があれば打つ
. "$(dirname "$0")/../trace.sh"
if [ "${#seenl[@]}" = 0 ]; then
  trace_unconfirmed=true
  echo "note ot-trace: ot-records が数えた課題が無いので、流れを打つ課題が無い（理由は note ot-records の行）。課題 1 件の流れは確かめていない"
else
  trace_check
fi
# 段の表の 2 行（ADR-0061 決めたこと 16）: 依頼書が wiki のページを名指す課題と、report.json に申告のある課題を 1 件ずつ探し、
# 当てたパッケージの andon issue trace --json にその段（brief_wiki・gaps）が出ることを見る（読むだけ。無ければ未確認の note）
for want in brief_wiki gaps; do
  sk= sid=
  for d in "$ws"/projects/*/kanban/issues/*/; do
    case $want in
      brief_wiki) grep -qE "$ws/wiki/(entities|topics|sources)/[A-Za-z0-9_.@+/-]+\.md|(^|[^A-Za-z0-9_.@+/~-])wiki/(entities|topics|sources)/[A-Za-z0-9_.@+/-]+\.md" "$d/brief.md" 2>/dev/null || continue ;;
      gaps) jq -e '(.gaps // []) | length > 0' "$d/library/report.json" >/dev/null 2>&1 || continue ;;
    esac
    sk=${d%/issues/*} sid=$(basename "$d"); break
  done
  if [ -z "$sid" ]; then
    echo "note ot-trace: 段 $want の元の記録を持つ課題が無い。この段は確かめていない"
    continue
  fi
  nst=$(cd "$(dirname "$sk")" && KANBAN_ROOT=$(dirname "$sk") "$pkg/bin/andon" issue trace "$sid" --json 2>/dev/null | jq -r --arg k "$want" '[.tree.children[] | select(.kind == $k)] | length' 2>/dev/null) || nst=
  echo "-- ot-trace: $(basename "$(dirname "$sk")")/$sid の段 $want ${nst:-読めない}"
  [ "${nst:-0}" -gt 0 ] && trace_ok "ot-trace: 課題 $sid の流れに段 $want が出る" || fail "ot-trace: 課題 $sid は段 $want の元の記録を持つのに、andon issue trace --json にその段が無い"
done

# ot-trace-codex: 当てたあとに Codex のプロファイルで起動した課題の置き場の traces.jsonl から、打たれたプロンプトのターン（turn/start の span のうち
# rpc.request_id が temporary- で始まらないもの。同じ trace と span の id は 1 つに数える）を数え、1 つ以上ある課題を候補に控え（cxcands。
# ot-breakdown-codex が読む）、最初の候補の課題で、当てたパッケージの
# andon issue trace <その課題> --json に同じ数のプロンプト 1 つ分（kind interaction・名前 turn/start）が出て、どれも下にターンの span を持つ
# （summary.spans が 2 以上）ことを見る（読むだけ）。そういう課題が無ければ note にして ok にしない。
# トークン: 打たれたプロンプトのターンと同じ trace の session_task.turn の codex.turn.token_usage.*（同じ span は 1 つ）を、andon issue trace と同じに
# 4 つに分けた和（入力からキャッシュの読み書きを引いて負なら 0、に出力と読みと書きを足す）が、出力のプロンプトの summary.tokens の 4 つの和の合計と同じことと、
# 人が読む表（andon issue trace <その課題>）のプロンプトの行の 1 つ以上がトークンを出すことを見る。和が 0（ターンが終わっていない・属性の名前が変わった）なら、
# トークンを確かめていないので note にして ok にしない
cxtok() { # cxtok <traces.jsonl>: 打たれたプロンプトのターンの trace の session_task.turn のトークンの和
  jq -nR '[inputs | fromjson? | .resourceSpans[]?.scopeSpans[]?.spans[]? | objects
      | {t: .traceId, k: "\(.traceId)/\(.spanId)", n: .name, a: ((.attributes // []) | map({(.key): (.value.stringValue // .value.intValue)}) | add // {})}]
    | unique_by(.k) as $s
    | ([$s[] | select(.n == "turn/start" and ((.a["rpc.request_id"] // "") | startswith("temporary-") | not)) | .t] | unique) as $ts
    | [$s[] | select(.n == "session_task.turn" and (.t as $t | $ts | index($t)))
        | .a as $a | ["input_tokens", "cached_input_tokens", "cache_write_input_tokens", "output_tokens"]
        | map(($a["codex.turn.token_usage." + .] // 0) | tonumber) | ([.[0] - .[1] - .[2], 0] | max) + .[1] + .[2] + .[3]] | add // 0' "$1" 2>/dev/null
}
cxk= cxid= cxn=0 cxslug= cxcands=() cxprev=
while IFS=$'\t' read -r kanban id _; do
  [ -n "$id" ] || continue
  # 同じ課題の起動は時刻の順に続くので、2 つ目からは読まない
  [ "$kanban/$id" != "$cxprev" ] || continue
  cxprev=$kanban/$id
  slug=$(basename "$(dirname "$kanban")")
  n=$(jq -rR 'fromjson? | .resourceSpans[]?.scopeSpans[]?.spans[]? | select(.name? == "turn/start")
    | select(((.attributes // []) | map(select(.key == "rpc.request_id")) | .[0].value.stringValue // "") | startswith("temporary-") | not)
    | "\(.traceId)/\(.spanId)"' "$root/$slug/issues/$id/traces.jsonl" 2>/dev/null | sort -u | grep -c . || true)
  if [ "${n:-0}" -gt 0 ]; then
    cxcands+=("$kanban"$'\t'"$id"$'\t'"$n"$'\t'"$slug")
    [ -n "$cxid" ] || cxk=$kanban cxid=$id cxn=$n cxslug=$slug
  fi
done < <([ "$ubad" = true ] || for f in "$ws"/projects/*/kanban/issues/*/library/launches.jsonl; do
  since "$f" | jq -r --arg k "${f%/issues/*}" 'select(.profile | test("codex")) | [$k, .issue, .at] | @tsv'; done | sort -t$'\t' -k1,1 -k2,2 -k3,3)
if [ "$ubad" = true ]; then
  echo "note ot-trace-codex: $ubad_why。当てたあとの起動を数える間の端が決まらないので、Codex のターンをプロンプトとして木に入れることは確かめていない"
elif [ -z "$cxid" ]; then
  echo "note ot-trace-codex: 当てたあとに Codex で起動した課題の置き場の記録に、打たれたプロンプトのターン（turn/start）がまだ無い。Codex のターンをプロンプトとして木に入れることは確かめていない"
else
  np= nb= nt=
  read -r np nb nt < <(cd "$(dirname "$cxk")" && KANBAN_ROOT=$(dirname "$cxk") "$pkg/bin/andon" issue trace "$cxid" --json 2>/dev/null \
    | jq -r '[.. | objects | select(.kind? == "interaction" and .name? == "turn/start")]
      | [length, (map(select((.summary.spans // 0) < 2)) | length), (map(.summary.tokens // {} | [.input, .output, .cache_read, .cache_write] | map(. // 0) | add) | add // 0)] | @tsv' 2>/dev/null) || true
  cxt=$(cxtok "$root/$cxslug/issues/$cxid/traces.jsonl") || cxt=
  # 人が読む表の Codex のプロンプトの行（プロンプトの名前は空なので「プロンプト」のあとに数えが続く）のうち、トークンを出す行の数
  ntl=$(cd "$(dirname "$cxk")" && KANBAN_ROOT=$(dirname "$cxk") "$pkg/bin/andon" issue trace "$cxid" 2>/dev/null | grep -cE ' プロンプト  span [0-9]+ 個(・失敗 [0-9]+)?・トークン 入力 [0-9]+ 出力 ') || true
  echo "-- ot-trace-codex: $cxslug/$cxid の置き場の記録の打たれたプロンプトのターン $cxn・トークン ${cxt:-読めない}・andon issue trace --json のプロンプト（turn/start）${np:-読めない}・下にターンの span の無いもの ${nb:-?}・プロンプトのトークン ${nt:-?}"
  if [ "${np:-x}" != "$cxn" ]; then
    fail "ot-trace-codex: 課題 $cxid の置き場の記録に打たれたプロンプトのターンが $cxn あるのに、andon issue trace --json のプロンプトが ${np:-読めない}"
  elif [ "${nb:-x}" != 0 ]; then
    fail "ot-trace-codex: 課題 $cxid の andon issue trace --json に、下にターンの span の無いプロンプトが ${nb:-?} ある"
  elif [ -z "$cxt" ] || [ "${nt:-x}" != "$cxt" ]; then
    fail "ot-trace-codex: 課題 $cxid の置き場の記録の打たれたプロンプトのターンのトークンが ${cxt:-読めない} なのに、andon issue trace --json のプロンプトのトークンが ${nt:-読めない}"
  elif [ "$cxt" = 0 ]; then
    echo "note ot-trace-codex: 課題 $cxid の Codex のターン $cxn 個はプロンプト 1 つ分として木に入るが、記録の打たれたプロンプトのターンにトークン（session_task.turn の codex.turn.token_usage.*）がまだ無い。トークンを数えることは確かめていない。ターンが終わってから打ち直す"
  elif [ "${ntl:-0}" = 0 ]; then
    fail "ot-trace-codex: 課題 $cxid の置き場の記録の打たれたプロンプトのターンにトークン $cxt があるのに、人が読む表 andon issue trace $cxid のプロンプトの行にトークンが出ない"
  else
    ok "ot-trace-codex: 課題 $cxid の Codex のターン $cxn 個が、プロンプト 1 つ分として下のターンの span とトークン $cxt ごと木に入る"
  fi
fi

# ot-breakdown-codex: ot-trace-codex が控えた候補の課題（当てたあとに Codex で起動し、打たれたプロンプトのターンを持つもの）のうち、当てた dispatcher が
# 書いた結果の記録を持つ最初の課題で、内訳の interactions が置き場の記録の打たれたプロンプトのターンの数と同じことを見る（読むだけ）。
# 結果の記録は dispatcher が書くので、ot-breakdown と同じに、outcome.json の at を dispatcher が切り替わった時刻 $d_at と次の切り替わり $d_until で
# 両端切る（前の dispatcher・次の dispatcher が書いた記録は読まない）。最初の候補の記録が前の dispatcher のものでも、後ろの候補を読む
# （最初の候補だけを読むと、その記録は書き直されないので、以後ずっと note のままになる）。
# 候補が無いか、どの候補も間の中の結果の記録を持たなければ、候補ごとの理由を並べた note にして ok にしない。
# トークン: 置き場の記録の session_task.turn の全部（一時のスレッドのターンも。同じ span は 1 つ、時刻の読めない span は除く）の codex.turn.token_usage.* を、
# 内訳と同じに 4 つに分けて足したもの（キャッシュの読み書きは負なら 0、入力はそれを引いて負なら 0、負の値は足さない）が、内訳の tokens の 4 つと
# 欄ごとに同じことを見る（和だけを比べると、キャッシュをどの欄に振ったかの誤りが見えない）。claude_code.llm_request の span があれば、その 4 つ
# （負は足さない）も足す。4 つの和が 0（ターンが終わっていない・属性の名前が変わった）なら note にして ok にしない
cxtokall() { # cxtokall <traces.jsonl>: 内訳が数えるトークンの input output cache_read cache_write（空白で区切る）
  jq -nrR 'def pos: if . > 0 then . else 0 end; def n($k): ((.a[$k] // 0) | tonumber? // 0);
    def nanos($v): ($v // "" | tostring | tonumber? // 0) > 0;
    [inputs | fromjson? | .resourceSpans[]?.scopeSpans[]?.spans[]? | objects
      | select((.traceId // "") != "" and (.spanId // "") != "" and nanos(.startTimeUnixNano) and nanos(.endTimeUnixNano))
      | {k: "\(.traceId)/\(.spanId)", n: .name, a: ((.attributes // []) | map({(.key): (.value.stringValue // .value.intValue)}) | add // {})}]
    | unique_by(.k)
    | [.[] | if .n == "session_task.turn" then
          (n("codex.turn.token_usage.cached_input_tokens") | pos) as $r | (n("codex.turn.token_usage.cache_write_input_tokens") | pos) as $w
          | [(n("codex.turn.token_usage.input_tokens") - $r - $w | pos), (n("codex.turn.token_usage.output_tokens") | pos), $r, $w]
        elif .n == "claude_code.llm_request" then
          [(n("input_tokens") | pos), (n("output_tokens") | pos), (n("cache_read_tokens") | pos), (n("cache_creation_tokens") | pos)]
        else [0, 0, 0, 0] end]
    | [range(4) as $i | map(.[$i]) | add // 0] | map(tostring) | join(" ")' "$1" 2>/dev/null
}
# cxmiss <traces.jsonl>: session_task.turn のうち、記録が別の欄 non_cached_input_tokens を持ち、キャッシュの書きが無い（0 か欄が無い）のに、
# input_tokens から cached_input_tokens を引いた数がそれと合わないものの数。キャッシュの読みの欄だけが名前を変えると、内訳も道も読みを 0 と読んで
# 4 欄が揃ってしまうので、記録の中の別の欄と照らして拾う
cxmiss() {
  jq -nrR 'def n($a; $k): (($a[$k] // 0) | tonumber? // 0); def p: "codex.turn.token_usage.";
    [inputs | fromjson? | .resourceSpans[]?.scopeSpans[]?.spans[]? | objects | select(.name? == "session_task.turn")
      | {k: "\(.traceId)/\(.spanId)", a: ((.attributes // []) | map({(.key): (.value.stringValue // .value.intValue)}) | add // {})}]
    | unique_by(.k) | map(.a | select(has(p + "non_cached_input_tokens") and n(.; p + "cache_write_input_tokens") == 0)
      | select(n(.; p + "input_tokens") - n(.; p + "cached_input_tokens") != n(.; p + "non_cached_input_tokens"))) | length' "$1" 2>/dev/null
}
if [ "$ubad" = true ] || [ "$dbad" = true ]; then
  cxwhy=$ubad_why; [ -z "$dbad_why" ] || cxwhy=${cxwhy:+$cxwhy・}$dbad_why
  echo "note ot-breakdown-codex: $cxwhy。当てたあとの起動と結果の記録を読む間の端が決まらないので、内訳の interactions に Codex のプロンプトを数えることは確かめていない"
elif [ -z "$cxid" ]; then
  echo "note ot-breakdown-codex:当てたあとに Codex で起動した課題の置き場の記録に、打たれたプロンプトのターン（turn/start）がまだ無い。内訳の interactions に Codex のプロンプトを数えることは確かめていない"
else
  # 候補を順に見て、間の中の結果の記録を持つ最初の課題を選ぶ。外れた候補の理由は 1 行ずつ控える
  bid= bn= bslug= co= coat= ci= bwhys=()
  for c in "${cxcands[@]}"; do
    IFS=$'\t' read -r k id n slug <<<"$c"
    f=$k/issues/$id/library/outcome.json
    # at は字の順で端と比べるので、秒までの UTC の Z の形の文字列でなければ（ずれの付いた形・秒の下の桁・文字列でない値）比べずに読めないとする。
    # 形だけ合う実在しない時刻（99:99:99・12 月 32 日・24:00:00）も字の順では間に入るので、date で読み直して同じ字に戻ることも見る（zreal）。
    # 結果の記録は dispatcher が 1 回だけ書いて書き直さないので、前の dispatcher が書いた記録は打ち直しても変わらない
    at=$(jq -r '.at | strings' "$f" 2>/dev/null) || at=
    if [ ! -e "$f" ]; then
      bwhys+=("$slug/$id: 当てたあとに書いた結果の記録（$f）がまだ無い")
    elif ! [[ "$at" =~ $zform ]] || ! zreal "$at"; then
      bwhys+=("$slug/$id: 結果の記録 $f の at ${at:-（無いか文字列でない）} が読めない（秒までの UTC の Z の形でない。どの dispatcher が書いたか決まらない）")
    elif ! [[ "$at" > "$d_at" ]]; then
      # 時刻は秒までなので、切り替わりと同じ秒に書いた記録は、前の dispatcher が書いたか見分けられない。前に数えて読まない
      bwhys+=("$slug/$id: 結果の記録 $f は $at に書かれ、dispatcher が切り替わった $d_at より前か同じ秒（前の dispatcher が書いたか見分けられない）")
    elif [ -n "$d_until" ] && ! [[ "$at" < "$d_until" ]]; then
      bwhys+=("$slug/$id: 結果の記録 $f は $at に書かれ、次の dispatcher に切り替わった $d_until から後（次の dispatcher が書いた）")
    else
      bid=$id bn=$n bslug=$slug co=$f coat=$at
      break
    fi
  done
  if [ -z "$bid" ]; then
    echo "note ot-breakdown-codex: 当てたあとに Codex で起動した候補の課題 ${#cxcands[@]} 件のどれにも、当てた dispatcher が書いた結果の記録が無い。比べていない。課題が片付いて dispatcher が書いたあとに打ち直す"
    printf '  | %s\n' "${bwhys[@]}"
    # 内訳を確かめていないので、ほかの段が通っても道を 0 で終わらせない
    unconf=true
  else
    ci=$(jq -r '.breakdown.interactions // "null"' "$co" 2>/dev/null) || ci=
    bt=$(jq -r '.breakdown.tokens // empty | [.input, .output, .cache_read, .cache_write] | map(. // 0 | tostring) | join(" ")' "$co" 2>/dev/null) || bt=
    ct=$(cxtokall "$root/$bslug/issues/$bid/traces.jsonl") || ct=
    cm=$(cxmiss "$root/$bslug/issues/$bid/traces.jsonl") || cm=
    echo "-- ot-breakdown-codex: $bslug/$bid の置き場の記録の打たれたプロンプトのターン $bn・トークン（input output cache_read cache_write）${ct:-読めない}・結果の記録の内訳の interactions ${ci:-読めない}・トークン ${bt:-読めない}"
    if [ "${ci:-x}" != "$bn" ]; then
      fail "ot-breakdown-codex: 課題 $bid の置き場の記録に打たれたプロンプトのターンが $bn あるのに、結果の記録 $co の内訳の interactions が ${ci:-読めない}"
    elif [ -z "$ct" ] || [ "${bt:-x}" != "$ct" ]; then
      fail "ot-breakdown-codex: 課題 $bid の置き場の記録のトークンが ${ct:-読めない} なのに、結果の記録 $co の内訳のトークンが ${bt:-読めない}"
    elif [ "${cm:-x}" != 0 ]; then
      fail "ot-breakdown-codex: 課題 $bid の置き場の記録のターンのうち ${cm:-読めない} 個で、input_tokens から cached_input_tokens を引いた数が non_cached_input_tokens と合わない（キャッシュの読みの欄の名前が変わったか）"
    elif [ "$ct" = "0 0 0 0" ]; then
      echo "note ot-breakdown-codex: 課題 $bid の結果の記録の内訳の interactions は Codex の打たれたプロンプトのターンの数 $bn と同じだが、置き場の記録のターンにトークン（session_task.turn の codex.turn.token_usage.*）が無い。内訳にトークンを数えることは確かめていない"
    else
      ok "ot-breakdown-codex: 課題 $bid の結果の記録の内訳の interactions が、Codex の打たれたプロンプトのターンの数 $bn と同じで、トークンの 4 欄（input output cache_read cache_write）が置き場の記録と同じ $ct"
    fi
  fi
fi

# ot-breakdown: 当てたあとに片付いた Claude Code の担当の課題の結果の記録の内訳を比べる（ADR-0060 受け入れ条件 16。判定は scripts/breakdown.sh）
. "$(dirname "$0")/../breakdown.sh"
if [ "$ubad" = true ] || [ "$dbad" = true ]; then
  # 結果の記録を dispatcher が切り替わった間で絞れないので、ot-breakdown と、同じ結果の記録を読む ot-knowledge・ot-ciwait は確かめない
  bwhy=$ubad_why; [ -z "$dbad_why" ] || bwhy=${bwhy:+$bwhy・}$dbad_why
  for s in ot-breakdown ot-knowledge ot-ciwait; do
    echo "note $s: $bwhy。結果の記録を読む間の端が決まらないので確かめない"
  done
else
  breakdown_check
fi
echo "note ot-restart: 受け口を止めてから担当を起動する確かめは、この道では動かさない。features/otel.md の手順で、Chief of Staff の試しの課題で確かめる"
# 全部の段を回したあとで終了コードを決める。FAIL が 1 つでもあれば 1、ot-codex・ot-records・流れの本体（ot-trace）が未確認なら 3
[ "$fails" = 0 ] || exit 1
[ "$unconf" = false ] && [ "$trace_unconfirmed" = false ] || exit 3
