# trace.sh: journeys/otel.sh が ot-records のあとに source する。課題 1 件の流れ（andon issue trace --otlp）を選んで出して判定する trace_check と、
# その判定が未確認のときに段の確かめを ok に数えない trace_ok を持つ（ot-trace。ADR-0060 受け入れ条件 8〜10）。読むだけ。何も書かない・何も起動しない。
# 使うもの: cell.sh の $pkg・ok・fail・$fails と、otel.sh の $root（置き場）・seenl（ot-records が数えた「kanban<TAB>課題」）。
# trace_check は $trace_unconfirmed（true・false）を書く。
#
# Claude Code は interaction の span（claude_code.interaction）をターンの終わりに送る。最初のターンの途中の課題の置き場の記録には、
# モデルの呼び出し（claude_code.llm_request）があっても interaction がまだ無い（検証の担当自身の課題も、検証の途中はそうなる）。
# - 選び方: 数えた課題ごとに、置き場の記録（課題と、そのレビュアーの課題 <id>-r<k> の traces.jsonl。andon issue trace は両方を 1 本に入れる）の
#   interaction の数と、レビュアーの課題の dispatcher の控えの gone の項目の数を数え、interaction も gone もある > interaction がある > gone がある >
#   最後に数えた課題、の順で選ぶ。gone の項目のある課題が選んだ課題と別なら、その課題の流れも打ち、端末が死んでいた段の数を照らす。
# - 判定: トレースの形（終了コード・traceId 1 種・親の無い span 1 つ・モデルの呼び出し・gone の数だけの「端末が死んでいた」の段）が崩れていれば fail。
#   interaction が同じ session の起動の下に入っていれば ok。出力にも置き場の記録にも interaction が無ければ（どの課題も最初のターンの途中）、
#   壊れでなく前提の欠けとして note を出して未確認。出力か置き場の記録に interaction があるのに同じ session の起動の下に入らなければ fail。

# trace_interactions <置き場の issues/> <課題>: 課題とそのレビュアーの課題の traces.jsonl の、claude_code.interaction を持つ行の数。
#   壊れた行・span の形でない行は飛ばして数える（途中の 1 行で数えるのをやめない）。ファイルが無い・読めなければ 0 に数える
trace_interactions() {
  local f c=0 m
  for f in "$1/$2/traces.jsonl" "$1/$2"-r*/traces.jsonl; do
    [ -f "$f" ] || continue
    m=$(jq -cR 'fromjson? | select(any(.resourceSpans[]?.scopeSpans[]?.spans[]?; .name? == "claude_code.interaction"))' "$f" 2>/dev/null | grep -c . || true)
    c=$((c + ${m:-0}))
  done
  echo "$c"
}

# trace_run <kanban> <課題>: 当てたパッケージの andon issue trace --otlp を打ち、trace_check の変数（tout・trc・ntrace・nroot・nllm・nall・nout・nsame・ndiff・ngone・nnotid・nfloat）に数を書く
trace_run() {
  tout=$(cd "$(dirname "$1")" && KANBAN_ROOT=$(dirname "$1") "$pkg/bin/andon" issue trace "$2" --otlp 2>&1) && trc=0 || trc=$?
  ntrace= nroot= nllm= nall= nout= nsame= ndiff=
  read -r ntrace nroot nllm nall nout < <(jq -r '[.resourceSpans[].scopeSpans[].spans[]]
    | [(map(.traceId) | unique | length), (map(select((.parentSpanId // "") == "")) | length), (map(select(.name == "claude_code.llm_request")) | length), length,
       (map(select(.name == "claude_code.interaction")) | length)] | @tsv' <<<"$tout" 2>/dev/null) || true
  # interaction の親（起動の span）の andon.session と interaction の session.id を突き合わせる。合う数・合わない数（session の合う起動が無く、時刻で入れたもの）
  read -r nsame ndiff < <(jq -r '[.resourceSpans[].scopeSpans[].spans[]] as $s
    | ($s | map({key: .spanId, value: ((.attributes // []) | map(select(.key == "andon.session")) | .[0].value.stringValue // "")}) | from_entries) as $sess
    | [$s[] | select(.name == "claude_code.interaction") | {p: ($sess[.parentSpanId] // ""), s: ((.attributes // []) | map(select(.key == "session.id")) | .[0].value.stringValue // "")} | select(.p != "")]
    | [(map(select(.p == .s)) | length), (map(select(.p != .s)) | length)] | @tsv' <<<"$tout" 2>/dev/null) || true
  # traceId の無い span（文字列でないか空）の数と、親を辿って親の無い span に届かない span の数（親が出力に無い・自分か互いが親で循環する・
  #   spanId が無い）。traceId の種類と親の無い span の数だけでは、traceId が全部無い出力や、木が割れた出力が 1 本に見える
  nnotid= nfloat=
  read -r nnotid nfloat < <(jq -r '[.resourceSpans[].scopeSpans[].spans[]] as $s | ($s | length) as $len
    | ($s | map(select((.spanId | type) == "string") | {key: .spanId, value: (.parentSpanId // "" | tostring)}) | from_entries) as $par
    | [($s | map(select((.traceId | type) != "string" or .traceId == "")) | length),
       ([$s[] | if (.spanId | type) != "string" then false else
          {c: .spanId, n: 0} | until(.c as $c | ($par | has($c) | not) or $par[$c] == "" or .n > $len; {c: $par[.c], n: (.n + 1)}) | .c as $c | ($par | has($c)) and $par[$c] == "" end
        | select(. | not)] | length)] | @tsv' <<<"$tout" 2>/dev/null) || true
  ngone=$(jq -r '[.resourceSpans[].scopeSpans[].spans[]] as $s | ($s | map({key: .spanId, value: .name}) | from_entries) as $n
    | [$s[] | select((.name | startswith("端末が死んでいた")) and (($n[.parentSpanId] // "") | startswith("レビュー ")))] | length' <<<"$tout" 2>/dev/null) || ngone=
}

# trace_form <課題> <「端末が死んでいた」の段の数（0 は見ない）> <claude_code.llm_request を求めるか（true・false）>: trace_run の数で
#   トレースの形を条件ごとに照らし（features/otel.md の ot-trace の照らす条件の表の 1 行が 1 つの条件）、外れた条件ごとに理由の文つきで fail を出す。
#   全部通れば 0。終了コードが 0 でなければ、出力は読めないので、ほかの条件は見ずに 1
trace_form() {
  local f0=$fails
  if [ "$trc" != 0 ]; then
    fail "ot-trace: andon issue trace $1 --otlp が終了コード $trc で終わった（出力の先頭: $(sed -n 1p <<<"$tout" | cut -c1-200)）"
    return 1
  fi
  [ "${ntrace:-0}" = 1 ] || fail "ot-trace: andon issue trace $1 --otlp の span の traceId が ${ntrace:-読めない} 種（1 本のトレースにならない）"
  [ "${nnotid:-x}" = 0 ] || fail "ot-trace: andon issue trace $1 --otlp の traceId の無い span が ${nnotid:-読めない} 個（1 本のトレースにならない）"
  [ "${nroot:-0}" = 1 ] || fail "ot-trace: andon issue trace $1 --otlp の親の無い span が ${nroot:-読めない} 個（1 つだけでない）"
  [ "${nfloat:-x}" = 0 ] || fail "ot-trace: andon issue trace $1 --otlp の span のうち、親を辿って親の無い span に届かないもの（親が出力に無い・循環する・spanId が無い）が ${nfloat:-読めない} 個"
  [ "$3" = false ] || [ "${nllm:-0}" -gt 0 ] || fail "ot-trace: andon issue trace $1 --otlp に claude_code.llm_request の span が無い"
  [ "$2" = 0 ] || [ "${ngone:-0}" = "$2" ] \
    || fail "ot-trace: 課題 $1 の andon issue trace --otlp で、レビュアーの端末が死んでいた間 $2 件がレビューの段の下に出ない（段 ${ngone:-読めない}）"
  [ "$fails" = "$f0" ]
}

trace_check() {
  local dstate=${XDG_STATE_HOME:-$HOME/.local/state}/andon/dispatcher p k i n rid rn ni score best=-1 tk= tid= rgone=0 nint=0 gk= gid= gn=0
  local tout trc ntrace nroot nllm nall nsame ndiff nout ngone nnotid nfloat
  for p in "${seenl[@]}"; do
    k=${p%%$'\t'*} i=${p#*$'\t'}
    n=0
    while IFS=$'\t' read -r rid rn; do
      [ -n "$rid" ] && [ -f "$k/issues/$rid/issue.yaml" ] && n=$((n + rn))
    done < <(jq -r --arg i "$i" '.gone // {} | to_entries[] | select(.key | startswith($i + "-r")) | [.key, (.value | length)] | @tsv' "$dstate/$(basename "$(dirname "$k")").json" 2>/dev/null)
    ni=$(trace_interactions "$root/$(basename "$(dirname "$k")")/issues" "$i")
    echo "  | ot-trace: $(basename "$(dirname "$k")")/$i: 置き場の記録（レビュアーの課題を含む）の claude_code.interaction を持つ行 $ni・レビュアーの課題の gone の項目 $n"
    score=$(( (ni > 0 ? 2 : 0) + (n > 0 ? 1 : 0) ))
    if [ "$score" -ge "$best" ]; then best=$score tk=$k tid=$i rgone=$n nint=$ni; fi
    if [ "$n" -gt 0 ]; then gk=$k gid=$i gn=$n; fi
  done
  trace_run "$tk" "$tid"
  echo "-- ot-trace: レビュアーの課題の dispatcher の控えの gone の項目 $rgone・レビューの段の下の「端末が死んでいた」の段 ${ngone:-読めない}"
  [ -n "$gid" ] || echo "note ot-trace: 数えた課題のレビュアーの課題に、dispatcher の控えの gone の項目が無い。レビュアーの端末が死んでいた間をレビューの段の下に出すことは確かめていない"
  echo "-- ot-trace: $(basename "$(dirname "$tk")")/$tid の andon issue trace --otlp: 終了コード $trc・span ${nall:-読めない}・traceId ${ntrace:-?} 種・親の無い span ${nroot:-?}・claude_code.llm_request ${nllm:-?}・interaction ${nout:-?}（同じ session の起動の下 ${nsame:-?}・session の合わない起動の下 ${ndiff:-?}）・置き場の記録の interaction $nint"
  [ "${ndiff:-0}" = 0 ] || echo "note ot-trace: session の合う起動が無く、時刻で前の起動の下に入れた interaction が ${ndiff} 個ある（起動の記録に session が無いか、記録の外で起動し直した）"
  trace_unconfirmed=false
  if ! trace_form "$tid" "$rgone" true; then
    : # 形の崩れは trace_form が条件ごとに出した
  elif [ "${nsame:-0}" -gt 0 ]; then
    ok "ot-trace: 課題 $tid の流れが 1 本のトレースになり、ハーネスのモデルの呼び出しが入り、interaction が同じ session の起動の下に入っている$([ "$rgone" = 0 ] || echo "。レビュアーの端末が死んでいた間 $rgone 件がレビューの段の下にある")"
  elif [ "${nout:-0}" = 0 ] && [ "$nint" = 0 ]; then
    trace_unconfirmed=true
    echo "note ot-trace: 数えた課題のどれの置き場の記録にも claude_code.interaction がまだ無い（Claude Code は interaction をターンの終わりに送る。どれも最初のターンの途中）。課題 $tid のトレースの形は 1 本だが、interaction を起動の下に結ぶことは確かめていない。担当が 1 ターン終えたあとで打ち直す"
  elif [ "${nout:-0}" -gt 0 ]; then
    fail "ot-trace: 課題 $tid の andon issue trace --otlp に interaction が ${nout} 個あるのに、同じ session の起動の下に入っていない"
  else
    fail "ot-trace: 課題 $tid の置き場の記録に claude_code.interaction が ${nint} 行あるのに、andon issue trace --otlp の出力に無い"
  fi
  # gone の項目のある課題が、選んだ課題と別（interaction のある課題を先に選んだ）なら、その課題の流れも打ち、端末が死んでいた段の数を照らす
  if [ "$rgone" = 0 ] && [ -n "$gid" ]; then
    trace_run "$gk" "$gid"
    echo "-- ot-trace: $(basename "$(dirname "$gk")")/$gid の andon issue trace --otlp（gone の段）: 終了コード $trc・traceId ${ntrace:-?} 種・親の無い span ${nroot:-?}・レビューの段の下の「端末が死んでいた」の段 ${ngone:-読めない}・gone の項目 $gn"
    if trace_form "$gid" "$gn" false; then
      trace_ok "ot-trace: 課題 $gid の流れで、レビュアーの端末が死んでいた間 $gn 件がレビューの段の下にある"
    fi
  fi
}

# trace_ok <文>: trace_check が未確認にした回は、段の確かめが通っても ok に数えない（drive.sh は ok の行が 1 つでもあれば ok と読む）
trace_ok() {
  if [ "${trace_unconfirmed:-false}" = true ]; then
    echo "-- $*（流れの本体が未確認なので ok に数えない）"
  else
    ok "$*"
  fi
}
