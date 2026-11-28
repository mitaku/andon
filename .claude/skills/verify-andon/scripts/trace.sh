# trace.sh: journeys/otel.sh が cell.sh のあとに source する。課題 1 件の流れ（andon issue trace --otlp）の判定 trace_verdict と、
# その判定が未確認のときに段の確かめを ok に数えない trace_ok を持つ（ot-trace。ADR-0060 受け入れ条件 8〜10）。
# 読むだけ。何も書かない・何も起動しない。tests/verify-andon.sh が偽のセルで直に呼んで、判定を確かめる。
# 使うもの: common.sh の ok・fail・$fails。trace_verdict は $trace_unconfirmed（true・false）を書く。
#
# Claude Code は interaction の span（claude_code.interaction）をターンの終わりに送る。最初のターンの途中の課題の置き場の記録には、
# モデルの呼び出し（claude_code.llm_request）があっても interaction がまだ無い。そのときは interaction を起動の下に結んだかを確かめられないので、
# 壊れでなく前提の欠けとして note を出し、ok にしない（未確認）。トレースの形（traceId・親の無い span・モデルの呼び出し・端末が死んでいた段）は
# そのときも見て、崩れていれば fail。置き場の記録に interaction があるのに、同じ session の起動の下に入らなければ fail。

# trace_verdict <置き場の traces.jsonl> <課題> <trace の終了コード> <traceId の種類> <親の無い span> <claude_code.llm_request>
#   <同じ session の起動の下の interaction> <レビュアーの端末が死んでいた項目> <端末が死んでいた段> <出力の先頭>
trace_verdict() {
  local raw=$1 tid=$2 trc=$3 ntrace=$4 nroot=$5 nllm=$6 nsame=$7 rgone=$8 ngone=$9 head=${10} nint
  # 置き場の記録の interaction の数。壊れた行は飛ばして数える（途中の 1 行で数えるのをやめない）。読めなければ 0
  nint=$(jq -cR 'fromjson? | select(any(.resourceSpans[]?.scopeSpans[]?.spans[]?; .name == "claude_code.interaction"))' "$raw" 2>/dev/null | grep -c . || true)
  echo "-- ot-trace: 置き場の記録 $raw の claude_code.interaction を持つ行 ${nint:-0}"
  trace_unconfirmed=false
  if [ "$trc" != 0 ] || [ "${ntrace:-0}" != 1 ] || [ "${nroot:-0}" != 1 ] || [ "${nllm:-0}" -le 0 ] || { [ "$rgone" != 0 ] && [ "${ngone:-0}" != "$rgone" ]; }; then
    fail "ot-trace: andon issue trace $tid --otlp が 1 本のトレースにならないか、結び先が違う（出力の先頭: $head）"
  elif [ "${nsame:-0}" -gt 0 ]; then
    ok "ot-trace: 課題 $tid の流れが 1 本のトレースになり、ハーネスのモデルの呼び出しが入り、interaction が同じ session の起動の下に入っている$([ "$rgone" = 0 ] || echo "。レビュアーの端末が死んでいた間 $rgone 件がレビューの段の下にある")"
  elif [ "${nint:-0}" = 0 ]; then
    trace_unconfirmed=true
    echo "note ot-trace: 課題 $tid の置き場の記録に claude_code.interaction がまだ無い（Claude Code は interaction をターンの終わりに送る。最初のターンの途中）。トレースの形は 1 本だが、interaction を起動の下に結ぶことは確かめていない。担当が 1 ターン終えたあとで打ち直す"
  else
    fail "ot-trace: 課題 $tid の置き場の記録に claude_code.interaction が ${nint} 行あるのに、andon issue trace --otlp で同じ session の起動の下に入っていない（出力の先頭: $head）"
  fi
}

# trace_ok <文>: trace_verdict が未確認にした回は、段の確かめが通っても ok に数えない（drive.sh は ok の行が 1 つでもあれば ok と読む）
trace_ok() {
  if [ "${trace_unconfirmed:-false}" = true ]; then
    echo "-- $*（流れの本体が未確認なので ok に数えない）"
  else
    ok "$*"
  fi
}
