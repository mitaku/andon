#!/usr/bin/env bash
# 流れの数え（features/measure.md）。切り離した kanban に数の分かっている履歴を作り、オーナーと同じく andon metrics show を打つ。
# 読むだけの command なので、打つ前と後で kanban とセッションの記録が変わらないことも確かめる。
set -uo pipefail
. "$(dirname "$0")/../sandbox.sh"

ledger_init V
# 片付いた課題 1 件（todo → doing → review → done）と、doing のまま残る課題 1 件
done_id=$(HC_TERMINAL_ID=tc "$kanban" add "$run の片付いた課題" --profile claude)
for s in doing review done; do HC_TERMINAL_ID=tc "$kanban" set "$done_id" "status=$s" >/dev/null; done
wip_id=$(HC_TERMINAL_ID=tc "$kanban" add "$run の途中の課題" --profile claude)
HC_TERMINAL_ID=tc "$kanban" set "$wip_id" status=doing >/dev/null
# 片付いた課題の見込みは大。Chief of Staff（tc）が書く（ms-estimate）
HC_TERMINAL_ID=tc "$kanban" set "$done_id" estimate=large >/dev/null
# 片付いた課題の担当のセッションの記録（Claude Code の置き場。HOME は一時）。トークンは入力 11・出力 22・キャッシュの読み 33・書き 44
session=$(cat /proc/sys/kernel/random/uuid)
HC_TERMINAL_ID=tc "$kanban" set "$done_id" "session=$session" >/dev/null
mkdir -p "$HOME/.claude/projects/verify"
echo '{"type":"assistant","requestId":"req_1","message":{"id":"msg_1","model":"claude-verify","usage":{"input_tokens":11,"output_tokens":22,"cache_read_input_tokens":33,"cache_creation_input_tokens":44}}}' \
  >"$HOME/.claude/projects/verify/$session.jsonl"
# オーナーの判断 2 件: Chief of Staff（tc）が呼ぶもの（--now）と、置いておくもの（--later）を足す。問いはどちらも開いたまま（ms-question-later）
echo '{"labels":{"role":"chief-of-staff"}}' >"$tmp/hc/tc.json"
q="{\"kind\": \"users\", \"question\": \"$run の書き出しは CSV だけにするか\", \"options\": [{\"label\": \"CSV だけ\", \"pick\": true}, {\"label\": \"Excel も\"}], \"from\": \"chief-of-staff\"}"
called=$(HC_TERMINAL_ID=tc "$andon" issue ask --new --now - <<<"$q" | sed -n 's/^\([A-Z]*-[0-9]*\)#1$/\1/p')
placed=$(HC_TERMINAL_ID=tc "$andon" issue ask --new --later "$run 急がない" - <<<"${q/CSV だけにするか/並びを変えるか}" | sed -n 's/^\([A-Z]*-[0-9]*\)#1$/\1/p')
echo "  | 呼ぶ判断: ${called:-無い}。置いておく判断: ${placed:-無い}"
# 片付いた課題の結果の記録の内訳（dispatcher が書く形。ここでは手で置く）と、Chief of Staff の役ごとの生の記録 1 日分（今日の日付。ms-breakdown）
mkdir -p "$tmp/project/kanban/issues/$done_id/library"
cat >"$tmp/project/kanban/issues/$done_id/library/outcome.json" <<EOF
{"issue": "$done_id", "breakdown": {"role": "worker", "coverage": {"sessions": 1, "traced": 1}, "interactions": 1, "llm_ms": 100, "tool_ms": 50, "blocked_ms": 0,
 "tokens": {"input": 1, "output": 2, "cache_read": 3, "cache_write": 4}, "errors": {"llm": 0, "tool": 0},
 "tools": [{"name": "Bash", "argv0": "go", "count": 1, "ms": 50, "errors": 0}, {"name": "Read", "argv0": null, "count": 3, "ms": 20, "errors": 0}],
 "waits": {"question_ms": 1000, "review_ms": 2000, "ci_ms": 3000, "gone_ms": 4000},
 "knowledge": {"index_reads": 1, "pages": [{"path": "topics/shell.md", "reads": 2}]}}}
EOF
# 知識の節（ms-knowledge）: 片付いた課題の依頼書に日本語の名前の wiki のページ（.md の後ろに空白を置かない文が続く）、報告に同じ先への申告 2 件。wiki の置き場は一時のセルの repo に向ける
# （セルの本物の wiki を読まない）。読まれたページ 1 枚と、読まれなかった Topics と Entities のページ 1 枚ずつ
export ANDON_WORKSPACE=$tmp/workspace
mkdir -p "$ANDON_WORKSPACE/wiki/topics" "$ANDON_WORKSPACE/wiki/entities"
for p in index.md topics/shell.md topics/ci.md entities/owner.md; do echo '# x' >"$ANDON_WORKSPACE/wiki/$p"; done
echo '先に wiki/topics/日本語.mdを読む。' >>"$tmp/project/kanban/issues/$done_id/brief.md"
echo '{"gaps": [{"kind": "missing", "where": "AGENTS.md", "text": "x"}, {"kind": "wrong", "where": "AGENTS.md", "text": "y"}]}' \
  >"$tmp/project/kanban/issues/$done_id/library/report.json"
# 片付いた課題のレビュアーの課題（結果の記録が無い）。流れにもプロファイルにも数えないが、内訳の無い課題に数え、親の周回になる
rev_id=$(HC_TERMINAL_ID=tc "$kanban" add "$run のレビュー" --profile codex-review --parent "$done_id" --round 1)
# レビュアーの課題は報告が無いと review に入れない（kanban）ので、review の前に報告を書く
HC_TERMINAL_ID=tc "$kanban" set "$rev_id" status=doing >/dev/null && HC_TERMINAL_ID=tc "$kanban" report "$rev_id" <<<'レビューした。' >/dev/null \
  && HC_TERMINAL_ID=tc "$kanban" set "$rev_id" status=review >/dev/null && HC_TERMINAL_ID=tc "$kanban" set "$rev_id" status=done >/dev/null \
  || fail "ms-*: レビュアーの課題 $rev_id に報告を書いて doing・review・done と進められない"
otel=$HOME/.local/state/andon/otel/project/roles/chief-of-staff
mkdir -p "$otel"
echo '{"resourceSpans":[{"resource":{"attributes":[]},"scopeSpans":[{"spans":[{"traceId":"v","spanId":"1","name":"claude_code.llm_request","startTimeUnixNano":"1","endTimeUnixNano":"2","attributes":[{"key":"input_tokens","value":{"intValue":"5"}},{"key":"output_tokens","value":{"intValue":"6"}},{"key":"cache_read_tokens","value":{"intValue":"7"}},{"key":"cache_creation_tokens","value":{"intValue":"8"}}]}]}]}]}' \
  >"$otel/$(date -u +%F).traces.jsonl"
sums() { find "$tmp/project" "$HOME/.claude" "$HOME/.local/state/andon/otel" -type f -exec sha256sum {} + | sort; }
before=$(sums)

# ms-flow: 期間の流れが履歴どおり数えられる（片付いた 1・残った WIP 1）
step "ms-flow: andon metrics show --json を打つ" "$andon" metrics show --json
jq -c '{project, since, until, closed: .flow.closed, wip_end: .flow.wip_end}' "$tmp/step.out" 2>/dev/null | sed 's/^/  measure: /'
jq -e '.flow.closed.count == 1 and .flow.wip_end == 1' "$tmp/step.out" >/dev/null \
  && ok "ms-flow: 片付いた課題 1・期間の終わりの WIP 1 を数える" \
  || fail "ms-flow: 流れの数が履歴と違うか、JSON が読めない"

# ms-question-later: 問いが開いていた時間の平均は、置いておける課題の問いを入れない（開いている問い 2 つのうち 1 つだけ数える）
jq -c '.flow.question_open' "$tmp/step.out" 2>/dev/null | sed 's/^/  question_open: /'
if [ -n "$called" ] && [ -n "$placed" ] && jq -e '.flow.question_open.count == 1' "$tmp/step.out" >/dev/null; then
  ok "ms-question-later: 呼ぶ $called の問いだけを数え、置いた $placed の問いを入れない"
else
  fail "ms-question-later: 判断を足せなかったか、置いた判断の問いを数えた"
fi

# ms-tokens: 片付いた課題の担当のセッションの記録から、トークンを数える。記録の無い課題は null
jq -c '.tokens[]' "$tmp/step.out" 2>/dev/null | sed 's/^/  tokens: /'
jq -e --arg d "$done_id" --arg w "$wip_id" \
  'any(.tokens[]; .issue == $d and .usage == {"input": 11, "output": 22, "cache_read": 33, "cache_write": 44}) and any(.tokens[]; .issue == $w and .usage == null)' \
  "$tmp/step.out" >/dev/null \
  && ok "ms-tokens: $done_id のトークンをセッションの記録のとおり数え、記録の無い $wip_id は null" \
  || fail "ms-tokens: トークンの数が記録と違うか、記録の無い課題が null でない"

# ms-breakdown: 内訳の節が片付いた課題の outcome.json の breakdown を役ごとに合わせ、Chief of Staff の分を役ごとの生の記録から数える。
# プロファイルごとの節に片付いた担当の課題が出る
jq -c '{breakdown, profiles}' "$tmp/step.out" 2>/dev/null | sed 's/^/  breakdown: /'
jq -e '.breakdown.issues == 2 and .breakdown.none == 1
  and .breakdown.waits == {"issues": 1, "question_ms": 1000, "review_ms": 2000, "ci_ms": 3000, "gone_ms": 4000}
  and .breakdown.roles == [{"role": "worker", "issues": 1, "token_issues": 1, "tokens": {"input": 1, "output": 2, "cache_read": 3, "cache_write": 4}, "cache_read_rate": 0.38, "errors": {"llm": 0, "tool": 0}}]
  and (.breakdown.tools | map(.name)) == ["Bash", "Read"]
  and .breakdown.chief_of_staff == {"days": 1, "tokens": {"input": 5, "output": 6, "cache_read": 7, "cache_write": 8}, "share": 0.72}
  and (.profiles | map({profile, issues, tokens, review_rounds})) == [{"profile": "claude", "issues": 1, "tokens": {"count": 1, "median": 10}, "review_rounds": {"count": 1, "median": 1}}]' \
  "$tmp/step.out" >/dev/null \
  && ok "ms-breakdown: $done_id の内訳を担当の行と待ちとツールに合わせ、結果の記録の無い $rev_id を内訳の無い課題に数え、Chief of Staff の 1 日分を数え、プロファイル claude に 1 件（周回 1）を出す" \
  || fail "ms-breakdown: 内訳の節かプロファイルごとの節の数が置いた記録と違う"

# ms-knowledge: 知識の節が、片付いた担当の課題の依頼書・内訳の読み・申告を数え、読まれなかったページを wiki の置き場から並べる
jq -c '.knowledge' "$tmp/step.out" 2>/dev/null | sed 's/^/  knowledge: /'
jq -e '.knowledge.briefed == 1' "$tmp/step.out" >/dev/null \
  && ok "ms-knowledge: 依頼書に空白なしで文に続けた日本語の名前のページ（wiki/topics/日本語.mdを読む）を数え、依頼書に載せた課題 1" \
  || fail "ms-knowledge: 依頼書の日本語の名前のページを数えない"
jq -e --arg d "$done_id" '.knowledge == {"issues": 1, "briefed": 1, "read": {"issues": 1, "index_only": 0, "no_record": 0},
    "pages": [{"path": "topics/shell.md", "reads": 2, "issues": 1}], "unread": ["entities/owner.md", "topics/ci.md"],
    "gaps": {"count": 2, "issues": 1, "by_kind": {"missing": 1, "wrong": 1, "hard_to_find": 0},
      "wheres": [{"where": "AGENTS.md", "count": 2, "issues": [$d]}], "repeated": [{"where": "AGENTS.md", "count": 2, "issues": [$d]}]}}' \
  "$tmp/step.out" >/dev/null \
  && ok "ms-knowledge: $done_id を依頼書に載せた課題と読んだ課題に数え、topics/shell.md の 2 回、読まれなかった 2 枚、AGENTS.md への申告の繰り返しを出す" \
  || fail "ms-knowledge: 知識の節の数が置いた記録と違う"

# ms-estimate: Chief of Staff が見込み大を書いた片付いた課題の見込みの分が 90
jq -c '.issues[]' "$tmp/step.out" 2>/dev/null | sed 's/^/  issues: /'
jq -e --arg d "$done_id" 'any(.issues[]; .issue == $d and .estimate_minutes == 90)' "$tmp/step.out" >/dev/null \
  && ok "ms-estimate: Chief of Staff が見込み大を書いた $done_id の見込みの分を 90 と数える" \
  || fail "ms-estimate: 見込み大の分が 90 でないか、$done_id の行が無い"

# ms-table: 人向けの表は価値の行で始まる
step "ms-table: andon metrics show を打つ" "$andon" metrics show \
  && sed -n 1p "$tmp/step.out" | grep -q '^価値: ' \
  && grep -q '^内訳（' "$tmp/step.out" && grep -q '^  片付いた課題  *2件・内訳の無い課題 1件$' "$tmp/step.out" \
  && grep -q '^  chief-of-staff 1日分 ' "$tmp/step.out" && grep -q '^プロファイル（' "$tmp/step.out" && grep -q '^  claude  *1件・実働 ' "$tmp/step.out" \
  && grep -q '^知識（' "$tmp/step.out" && grep -q '^    AGENTS.md 2件（繰り返し） ' "$tmp/step.out" \
  && ok "ms-table: 人向けの表が「価値:」の行で始まり、内訳の節とプロファイルの節と知識の節が出る" || fail "ms-table: 表が出ないか、先頭が価値の行でないか、内訳かプロファイルか知識の節が無い"

# ms-readonly: 打つ前と後で、kanban とセッションの記録が1バイトも変わらない
[ "$before" = "$(sums)" ] && ok "ms-readonly: measure の前後で kanban とセッションの記録が変わらない" \
  || fail "ms-readonly: measure が kanban かセッションの記録を書き換えた"

# ms-knowledge（続き）: 内訳の読みが目録だけなら読んだ課題に入れず、内訳が null なら記録なしに入れて、読まれなかったページを null（記録なし）にする
lib=$tmp/project/kanban/issues/$done_id/library
jq '.breakdown.knowledge = {"index_reads": 2, "pages": []}' "$lib/outcome.json" >"$tmp/outcome.json" && mv "$tmp/outcome.json" "$lib/outcome.json"
step "ms-knowledge: 目録だけの内訳で andon metrics show --json を打つ" "$andon" metrics show --json
jq -c '.knowledge.read, .knowledge.unread' "$tmp/step.out" 2>/dev/null | sed 's/^/  knowledge: /'
jq -e '.knowledge.read == {"issues": 0, "index_only": 1, "no_record": 0} and .knowledge.pages == []
  and .knowledge.unread == ["entities/owner.md", "topics/ci.md", "topics/shell.md"]' "$tmp/step.out" >/dev/null \
  && ok "ms-knowledge: 目録だけを読んだ $done_id を読んだ課題に入れず、目録だけの課題に数える" \
  || fail "ms-knowledge: 目録だけの課題を読んだ課題に数えたか、読まれなかったページが違う"
jq '.breakdown = null' "$lib/outcome.json" >"$tmp/outcome.json" && mv "$tmp/outcome.json" "$lib/outcome.json"
step "ms-knowledge: 内訳が null で andon metrics show を打つ" "$andon" metrics show \
  && grep -q '^  wiki のページを読んだ課題  *0件・目録だけ 0件・読みの記録なし 1件$' "$tmp/step.out" \
  && grep -q '^  1 回も読まれなかった Topics と Entities のページ  記録なし$' "$tmp/step.out" \
  && ok "ms-knowledge: 内訳が null の $done_id を読みの記録なしに数え、読まれなかったページを「記録なし」にする" \
  || fail "ms-knowledge: 内訳が null の課題を記録なしに数えないか、読みの記録の無い期間に読まれなかったページを並べた"

# ms-behind: gate の差し戻しの率は、前の PR 待ち（behind）の記録と、載せ替えを頼む直し（restack: true の fix）の記録を、効率の節にも
# プロファイルごとの節にも数えない。印の無い fix は数える（ADR-0067 受け入れ条件 15）。取り込みの形の head で前の判定を引き継いだ記録
# （carried_from）も数えない（ADR-0068 決めたこと 8）。片付いた課題に通した記録を置いてから 1 つずつ足して打ち直し、1 つ前の数と比べる
gdir=$tmp/project/kanban/issues/$done_id/library/gate
mkdir -p "$gdir"
gput() { # gput <head の 1 字> <decision> [<足す欄の JSON>]: 片付いた課題に、今の時刻の gate の記録を 1 つ置く（restack・carried_from の印を足せる）
  local h; h=$(printf "$1%.0s" {1..40})
  jq -n --arg h "$h" --arg id "$done_id" --arg at "$(date -u +%FT%TZ)" --arg d "$2" --argjson x "${3:-{\}}" \
    '{head: $h, at: $at, id: $id, tier: "B", decision: $d, reasons: ["verify"], merged: false} + $x' >"$gdir/$h.json"
}
gates() { # gates <見出し>: andon metrics show --json を打ち、効率の節とプロファイル claude の節の gate の数を 1 行の JSON で出す（打てなければ空）
  step "ms-behind: $1" "$andon" metrics show --json >"$tmp/behind.log" || { cat "$tmp/behind.log" >&2; return 0; }
  sed -n '1,2p;$p' "$tmp/behind.log" >&2 # 見出しと打った command と終了コードを残す（出力の全文は長いので残さない）
  jq -c '{efficiency: .efficiency.gate, profile: ([.profiles[] | select(.profile == "claude") | .gate] | first)}' "$tmp/step.out" 2>/dev/null || true
}
same() { [ -n "$2" ] && [ -n "$3" ] && [ "$(jq -c ".$1" <<<"$2")" = "$(jq -c ".$1" <<<"$3")" ]; } # same <節> <前> <後>: 節の gate の数が同じ
grew() { [ -n "$2" ] && [ -n "$3" ] && jq -e --argjson p "$2" ".$1.records == \$p.$1.records + 1 and .$1.fix == \$p.$1.fix + 1" <<<"$3" >/dev/null; } # 記録と fix が 1 ずつ増えた
gput a approve
g0=$(gates "通した記録 1 件で andon metrics show --json を打つ")
gput b behind
g1=$(gates "前の PR 待ち（behind）の記録を足して打つ")
gput c fix '{"restack": true}'
g2=$(gates "載せ替えを頼む直し（restack の fix）を足して打つ")
gput d fix
g3=$(gates "印の無い fix を足して打つ")
gput e fix "{\"carried_from\": \"$(printf 'd%.0s' {1..40})\"}"
g4=$(gates "取り込みの形の head で引き継いだ fix（carried_from）を足して打つ")
for g in "$g0" "$g1" "$g2" "$g3" "$g4"; do echo "  gate: ${g:-打てない}"; done
[ -n "$g0" ] && jq -e '.efficiency.records == 1 and .efficiency.fix == 0 and .profile.records == 1 and .profile.fix == 0' <<<"$g0" >/dev/null \
  && ok "ms-behind: 通した記録 1 件を、効率の節とプロファイルの節に 1 件ずつ数える（比べの前提）" \
  || fail "ms-behind: 通した記録 1 件を数えない（比べの前提が無い）"
same efficiency "$g0" "$g1" && ok "ms-behind: 効率の節の差し戻しの率は、前の PR 待ち（behind）の記録を数えない" \
  || fail "ms-behind: 効率の節の差し戻しの率が、前の PR 待ち（behind）の記録を数える"
same profile "$g0" "$g1" && ok "ms-behind: プロファイルの節の差し戻しの率は、前の PR 待ち（behind）の記録を数えない" \
  || fail "ms-behind: プロファイルの節の差し戻しの率が、前の PR 待ち（behind）の記録を数える"
same efficiency "$g1" "$g2" && ok "ms-behind: 効率の節の差し戻しの率は、載せ替えを頼む直し（restack の fix）を数えない" \
  || fail "ms-behind: 効率の節の差し戻しの率が、載せ替えを頼む直し（restack の fix）を数える"
same profile "$g1" "$g2" && ok "ms-behind: プロファイルの節の差し戻しの率は、載せ替えを頼む直し（restack の fix）を数えない" \
  || fail "ms-behind: プロファイルの節の差し戻しの率が、載せ替えを頼む直し（restack の fix）を数える"
grew efficiency "$g2" "$g3" && ok "ms-behind: 効率の節の差し戻しの率は、印の無い fix を記録と fix に 1 件ずつ数える" \
  || fail "ms-behind: 効率の節の差し戻しの率が、印の無い fix を数えない"
grew profile "$g2" "$g3" && ok "ms-behind: プロファイルの節の差し戻しの率は、印の無い fix を記録と fix に 1 件ずつ数える" \
  || fail "ms-behind: プロファイルの節の差し戻しの率が、印の無い fix を数えない"
same efficiency "$g3" "$g4" && ok "ms-behind: 効率の節の差し戻しの率は、前の判定を引き継いだ記録（carried_from）を数えない" \
  || fail "ms-behind: 効率の節の差し戻しの率が、前の判定を引き継いだ記録（carried_from）を数える"
same profile "$g3" "$g4" && ok "ms-behind: プロファイルの節の差し戻しの率は、前の判定を引き継いだ記録（carried_from）を数えない" \
  || fail "ms-behind: プロファイルの節の差し戻しの率が、前の判定を引き継いだ記録（carried_from）を数える"

# ms-symlink: issue.yaml が kanban の外を指す symlink の課題は、andon metrics show が中身を読まず、飛ばした記録に
# 「読めない（symbolic link）」と出す。同じ課題の andon issue trace も、中身を出さずに読めない課題として終了コード 1 で終わる
sl=$("$kanban" add "$run の外を指す issue.yaml の課題" --profile claude)
"$kanban" done "$sl" >/dev/null
slf=$tmp/project/kanban/issues/$sl/issue.yaml
printf 'id: %s\ntitle: %s の外の中身\nstatus: done\nprofile: %s-outside\n' "$sl" "$run" "$run" >"$tmp/outside-issue.yaml"
mv "$slf" "$tmp/symlink-own.yaml" && ln -s "$tmp/outside-issue.yaml" "$slf"
step "ms-symlink: issue.yaml が外を指す課題 $sl のある kanban で andon metrics show --json を打つ" "$andon" metrics show --json
jq -c --arg s "$sl" '[.skipped[] | select(.source | contains($s))]' "$tmp/step.out" 2>/dev/null | sed 's/^/  skipped: /'
jq -e --arg s "kanban/issues/$sl/issue.yaml" 'any(.skipped[]; .source == $s and .reason == "読めない（symbolic link）")' "$tmp/step.out" >/dev/null \
  && ! grep -qF "$run-outside" "$tmp/step.out" \
  && ok "ms-symlink: 外を指す issue.yaml の課題 $sl を読まず、飛ばした記録に読めない（symbolic link）と出す" \
  || fail "ms-symlink: 外を指す issue.yaml の中身を数えたか、飛ばした記録に読めない（symbolic link）と出さない"
trc=0; step "ms-symlink: 同じ課題 $sl を andon issue trace --json で読む" "$andon" issue trace "$sl" --json || trc=$?
[ "$trc" = 1 ] && grep -qF "課題 $sl の issue.yaml が読めない" "$tmp/step.out" && ! grep -qF "$run の外の中身" "$tmp/step.out" \
  && ok "ms-symlink: andon issue trace は外を指す issue.yaml の課題 $sl を読まず、読めない課題として終了コード 1 で終わる" \
  || fail "ms-symlink: andon issue trace が外を指す issue.yaml の中身で木を組んだか、読めない課題と言わない（終了コード $trc）"
rm -f "$slf" && mv "$tmp/symlink-own.yaml" "$slf" || fail "ms-symlink: 課題 $sl の issue.yaml を戻せない"

# ms-deep: kanban の CLI が読めない、alias なしで 32 段より深い issue.yaml・questions.yaml は、andon metrics show が飛ばした記録に
# 読めないと出して数えず、andon issue trace は深い issue.yaml の課題を読めない課題として終了コード 1 で終わり、深い issue.yaml の
# レビュアーの課題を木に入れず、深い questions.yaml の問いを段にしない。深いのは足した行 deep: だけで、その行を消せばどれも読める
deep=$(printf '%.0s[' $(seq 40))x$(printf '%.0s]' $(seq 40))
msi=$("$kanban" add "$run の深い issue.yaml の課題" --profile claude)
msq=$("$kanban" add "$run の深い questions.yaml の課題" --profile claude)
msk=$tmp/project/kanban/issues
# 深い問いを置く前の、問いが開いていた数。深い問いを数えなければ、置いたあとも同じ
qc0=$("$andon" metrics show --json 2>/dev/null | jq '.flow.question_open.count')
"$kanban" done "$msi" >/dev/null && echo "deep: $deep" >>"$msk/$msi/issue.yaml" \
  && printf -- '- n: 1\n  text: 進めるか\n  kind: users\n  status: open\n  asked: "%s"\n  deep: %s\n' "$(date -u -d '-1 min' +%Y-%m-%dT%H:%M:%SZ)" "$deep" >"$msk/$msq/questions.yaml" \
  && mkdir -p "$msk/$msq-r1" \
  && printf 'id: %s-r1\ntitle: %s のレビュー（1 回目）\nstatus: done\nparent: %s\nprofile: claude-review\ncreated: "%s"\ndeep: %s\n' \
    "$msq" "$msq" "$msq" "$(date -u -d '-1 min' +%Y-%m-%dT%H:%M:%SZ)" "$deep" >"$msk/$msq-r1/issue.yaml" \
  || fail "ms-deep: 深い issue.yaml と questions.yaml の課題を作れない"
step "ms-deep: 深い issue.yaml の課題 $msi と深い questions.yaml の課題 $msq のある kanban で andon metrics show --json を打つ" "$andon" metrics show --json
jq -c --arg i "$msi" --arg q "$msq" '[.skipped[] | select(.source | contains($i) or contains($q))]' "$tmp/step.out" 2>/dev/null | sed 's/^/  skipped: /'
jq -e --arg s "kanban/issues/$msi/issue.yaml" --arg i "$msi" 'any(.skipped[]; .source == $s and .reason == "issue.yaml が YAML でない") and all(.issues[]; .issue != $i)' "$tmp/step.out" >/dev/null \
  && ok "ms-deep: 深い issue.yaml の課題 $msi を数えず、飛ばした記録に issue.yaml が YAML でないと出す" \
  || fail "ms-deep: 深い issue.yaml の課題を数えたか、飛ばした記録に出さない"
[[ "$qc0" =~ ^[0123456789]+$ ]] && jq -e --arg s "kanban/issues/$msq/questions.yaml" --argjson c "$qc0" 'any(.skipped[]; .source == $s and .reason == "questions.yaml を読めない") and .flow.question_open.count == $c' "$tmp/step.out" >/dev/null \
  && ok "ms-deep: 深い questions.yaml の課題 $msq の問いを数えず（問いが開いていた数は $qc0 のまま）、飛ばした記録に questions.yaml を読めないと出す" \
  || fail "ms-deep: 深い questions.yaml の問いを読んだか、飛ばした記録に questions.yaml を読めないと出さない（問いが開いていた数は置く前 ${qc0:-?}）"
trc=0; step "ms-deep: 深い issue.yaml の課題 $msi を andon issue trace --json で読む" "$andon" issue trace "$msi" --json || trc=$?
[ "$trc" = 1 ] && grep -qF "課題 $msi の issue.yaml が読めない" "$tmp/step.out" \
  && ok "ms-deep: andon issue trace は深い issue.yaml の課題 $msi を読めない課題として終了コード 1 で終わる" \
  || fail "ms-deep: andon issue trace が深い issue.yaml の課題で木を組んだか、読めない課題と言わない（終了コード $trc）"
trc=0; step "ms-deep: 深い questions.yaml と深い issue.yaml のレビュアーの課題 $msq-r1 を持つ課題 $msq を andon issue trace --json で読む" "$andon" issue trace "$msq" --json || trc=$?
[ "$trc" = 0 ] && jq -e '[.tree.children[]? | select(.kind == "review")] | length == 0' "$tmp/step.out" >/dev/null \
  && ok "ms-deep: andon issue trace は深い issue.yaml のレビュアーの課題 $msq-r1 を、レビューの段として木に入れない" \
  || fail "ms-deep: andon issue trace が深い issue.yaml のレビュアーの課題を木に入れた（終了コード $trc）"
[ "$trc" = 0 ] && jq -e --arg f "kanban/issues/$msq/questions.yaml" '([.tree.children[]? | select(.kind == "question")] | length == 0) and any(.skipped[]; .file == $f)' "$tmp/step.out" >/dev/null \
  && ok "ms-deep: andon issue trace は深い questions.yaml の問いを段にせず、飛ばした記録に名指す" \
  || fail "ms-deep: andon issue trace が深い questions.yaml の問いを段にしたか、飛ばした記録に名指さない（終了コード $trc）"
sed -i '/^ *deep: \[/d' "$msk/$msi/issue.yaml" && rm -rf "$msk/$msq-r1" && rm -f "$msk/$msq/questions.yaml" && "$kanban" done "$msq" >/dev/null \
  || fail "ms-deep: 課題 $msi・$msq を戻せない"

# repo の無い課題の worktree は、担当が旗を付けずに打った kanban start が書いたセルの repo の根で、課題の worktree でない。
# Codex の課題のトークンは cwd が課題の cwd の rollout から数えるので、repo の無い課題はその根の rollout（根で動いたほかのセッション）を
# 数えない。repo のある課題は worktree の rollout を数える（比べの前提）
mn=$(HC_TERMINAL_ID=tc "$kanban" add "$run の repo の無い Codex の課題" --profile codex)
my=$(HC_TERMINAL_ID=tc "$kanban" add "$run の repo のある Codex の課題" --profile codex)
mnwt=$tmp/cell-root mywt=$tmp/wt-norepo-pair
mkdir -p "$mnwt" "$mywt" "$HOME/.codex/sessions/2026/12/01"
HC_TERMINAL_ID=tc "$kanban" set "$mn" status=doing "worktree=$mnwt" branch=main >/dev/null
HC_TERMINAL_ID=tc "$kanban" set "$my" status=doing "worktree=$mywt" repo=github.com/example/sample-site branch=verify/pair >/dev/null
for w in "$mnwt" "$mywt"; do
  printf '%s\n' "{\"type\":\"session_meta\",\"payload\":{\"id\":\"s-${w##*/}\",\"cwd\":\"$w\"}}" \
    '{"type":"event_msg","payload":{"type":"token_count","info":{"total_token_usage":{"input_tokens":70,"cached_input_tokens":0,"cache_write_input_tokens":0,"output_tokens":8}}}}' \
    >"$HOME/.codex/sessions/2026/12/01/rollout-${w##*/}.jsonl"
done
step "ms-norepo-tokens: repo の無い Codex の課題 $mn と repo のある Codex の課題 $my で andon metrics show --json を打つ" "$andon" metrics show --json
jq -c --arg n "$mn" --arg y "$my" '.tokens[] | select(.issue == $n or .issue == $y)' "$tmp/step.out" 2>/dev/null | sed 's/^/  tokens: /'
if ! jq -e --arg n "$mn" --arg y "$my" 'any(.tokens[]; .issue == $n) and any(.tokens[]; .issue == $y)' "$tmp/step.out" >/dev/null; then
  fail "ms-norepo-tokens: 出力が読めないか、課題 $mn・$my の行が無い"
elif ! jq -e --arg n "$mn" 'any(.tokens[]; .issue == $n and .usage == null)' "$tmp/step.out" >/dev/null; then
  fail "ms-norepo-tokens: repo の無い課題が、kanban の worktree（セルの repo の根）の rollout を数えた"
elif ! jq -e --arg y "$my" 'any(.tokens[]; .issue == $y and .usage != null and .usage.output == 8)' "$tmp/step.out" >/dev/null; then
  fail "ms-norepo-tokens: repo のある課題が、kanban の worktree の rollout を数えない"
else
  ok "ms-norepo-tokens: repo の無い Codex の課題は kanban の worktree の rollout を数えず（null）、repo のある課題は worktree の rollout を数える"
fi

touch "$tmp/hc.calls" "$tmp/gh.calls"
echo "偽の hc への呼び出し: $(wc -l <"$tmp/hc.calls") 件。偽の gh への呼び出し: $(wc -l <"$tmp/gh.calls") 件"
sed 's/^/  /' "$tmp/hc.calls" "$tmp/gh.calls"
[ "$fails" = 0 ]
