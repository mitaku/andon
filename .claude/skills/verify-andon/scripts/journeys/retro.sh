#!/usr/bin/env bash
# 振り返り（features/retro.md）。切り離した kanban で、振り返りの担当の端末 tw が andon retro patterns で一覧を書き、
# Chief of Staff の端末 tc が andon retro apply を打つ。この kanban の repos に Andon が無いので、Andon の直しは
# 「Andon へ伝えるか」のオーナーの課題になる。その課題が印 later を持ち、andon waiting list --json で置いてある行になるかを読む。
# 前のバージョンの apply が who: person だけ書いて落ちた課題に、打ち直しで印を書くかと、Chief of Staff でない端末を断るかも見る。
set -uo pipefail
. "$(dirname "$0")/../sandbox.sh"

ledger_init V
export HC_TERMINAL_ID=tc
echo '{"labels":{"role":"chief-of-staff"}}' >"$tmp/hc/tc.json"
# 根拠になる、片付いた担当の課題 2 つ
e1=$("$kanban" add "$run の担当の課題 1" --profile claude) e2=$("$kanban" add "$run の担当の課題 2" --profile claude)
"$kanban" done "$e1" >/dev/null && "$kanban" done "$e2" >/dev/null
# rt-redact: e1 のタイトルの2行目に、改行の直後のトークンと、入れ子の JSON の引用符つきの値を置く（トークンは組み立てる）
tok="gh""p_$(printf 'Ab1%.0s' {1..12})" nested='{"tool_parameters":"{\"api_key\":\"hunter2xyz\"}"}'
"$kanban" set "$e1" "title=$run の担当の課題 1
$tok $nested" >/dev/null
# 振り返りの課題。担当の端末 tw が動かしている
r=$("$kanban" add "$run の振り返り" --profile claude)
"$kanban" set "$r" routine=retro >/dev/null
HC_TERMINAL_ID=tw "$kanban" start "$r" >/dev/null
lib=$tmp/project/kanban/issues/$r/library
s1="$run 見送りの理由が報告に無く、検収で戻した" s2="$run 依頼書の完了条件が二通りに読めた"
why='振り返りの直しの提案で、答えを待って止まる仕事が無い'
pat() { # pat <id> <summary> <decision>: Andon の直しのパターン1つ
  jq -cn --arg id "$1" --arg s "$2" --arg d "$3" --arg e1 "$e1" --arg e2 "$e2" '{id: $id, summary: $s, evidence: [$e1, $e2], level: "test", action: "add",
    target: {kind: "andon", paths: ["tests/report-shape.sh"]}, effect: "同じ抜けが CI で落ちる", risk: "誤検知", decision: $d, reason: "検査で止められる"}'
}
jq -n --argjson p1 "$(pat p1 "$s1" fix)" --argjson p2 "$(pat p2 "$s2" fix)" --argjson p3 "$(pat p3 "$run 見込みより長くかかった" drop)" \
  '{patterns: [$p1, $p2, $p3], fixes: []}' >"$tmp/patterns.json"

# rt-patterns: 振り返りの担当が一覧を書く
step "rt-patterns: 担当の端末 tw が andon retro patterns を打つ" env HC_TERMINAL_ID=tw "$andon" retro patterns "$r" - <"$tmp/patterns.json"
[ -f "$lib/retro.json" ] && jq -e --arg r "$r" '.retro == $r and ([.patterns[] | [.id, .decision]] == [["p1", "fix"], ["p2", "fix"], ["p3", "drop"]]) and .chief_of_staff == {"days": 0, "tokens": null}' "$lib/retro.json" >/dev/null \
  && ok "rt-patterns: $r/library/retro.json に、fix 2 件と drop 1 件のパターンの一覧と、Chief of Staff のトークン（記録が無いので 0 日）が置かれる" \
  || fail "rt-patterns: retro.json が無いか、形が違う"

# 読めなければ毎回違う値を返し、「課題の数が変わらない」の比べが素通りしない
count() { "$kanban" list --all --json | jq -e length 2>/dev/null || echo "読めない-$RANDOM"; }
# rt-not-cos: オーナーの課題を足す apply は、Chief of Staff でない端末では何も書かずに断る
n0=$(count)
step "rt-not-cos: 担当の端末 tw が andon retro apply を打つ" env HC_TERMINAL_ID=tw "$andon" retro apply "$r" \
  && fail "rt-not-cos: 担当の端末の apply が通った" \
  || { grep -qF '置いておく印を書くのは Chief of Staff の端末だけ' "$tmp/step.out" && [ "$(count)" = "$n0" ] && [ ! -e "$lib/retro-applied.json" ] \
    && ok "rt-not-cos: 担当の端末の apply は、Chief of Staff の端末だけと言って断り、課題も当てた記録も増やさない" \
    || fail "rt-not-cos: 断った理由が違うか、断ったのに課題か当てた記録が増えた"; }

# 前のバージョンの apply が p2 の課題を足し、who: person だけ書いて、問いを置く前に落ちた形を作る
old=$("$kanban" add "Andon へ伝えるか: $s2" --parent "$r")
"$kanban" set "$old" who=person >/dev/null
step "rt-old-owner: 打ち直しの前に andon waiting list --json を打つ" "$andon" waiting list --json >/dev/null
row() { jq -c --arg id "$1" '.items[] | select(.id == $id) | {id, kind, call, later}' "$tmp/step.out" 2>/dev/null; }
echo "  waiting: $(row "$old")"
jq -e --arg id "$old" '[.items[] | select(.id == $id)] | length == 1 and .[0].call == true' "$tmp/step.out" >/dev/null \
  && ok "rt-old-owner: 打ち直しの前、前のバージョンが who: person だけ書いた課題 $old は呼ぶ行（call: true）" \
  || fail "rt-old-owner: 打ち直しの前の課題 $old が呼ぶ行でない（前のバージョンの形を作れていない）"

# rt-later・rt-old-owner: Chief of Staff の端末で当てる
n0=$(count)
step "rt-later: Chief of Staff（tc）が andon retro apply を打つ" "$andon" retro apply "$r"
made() { jq -r --arg p "$1" '.issues[] | select(.pattern == $p) | .issue' "$lib/retro-applied.json" 2>/dev/null; }
i1=$(made p1) i2=$(made p2)
for i in $i1 $i2; do echo "  | $i: $("$kanban" show "$i" --json | jq -c '{issue: (.issue | {id, title, parent, who, later}), questions: [.questions[] | {status, kind}]}')"; done
step "rt-later: 当てたあとに andon waiting list --json を打つ" "$andon" waiting list --json >/dev/null
echo "  waiting: $(row "$i1") $(row "$i2")"
[ -n "$i1" ] && [ "$i1" != "$old" ] && "$kanban" show "$i1" --json | jq -e --arg r "$r" --arg w "$why" '.issue.who == "person" and .issue.parent == $r and .issue.later == $w and (.questions | length == 1)' >/dev/null \
  && jq -e --arg id "$i1" --arg w "$why" '[.items[] | select(.id == $id)] | length == 1 and .[0].kind == "decision" and .[0].call == false and .[0].later == $w' "$tmp/step.out" >/dev/null \
  && ok "rt-later: p1 の「Andon へ伝えるか」の課題 $i1 は、決まった理由の印 later と問いを持ち、置いてある行（call: false）になる" \
  || fail "rt-later: p1 のオーナーの課題が印を持たないか、置いてある行にならない"
[ "$i2" = "$old" ] && [ "$(count)" = $((n0 + 1)) ] && "$kanban" show "$old" --json | jq -e --arg w "$why" '.issue.who == "person" and .issue.later == $w and (.questions | length == 1)' >/dev/null \
  && jq -e --arg id "$old" --arg w "$why" '[.items[] | select(.id == $id)] | length == 1 and .[0].call == false and .[0].later == $w' "$tmp/step.out" >/dev/null \
  && ok "rt-old-owner: 前のバージョンが who: person だけ書いた課題 $old を足し直さずに使い、印 later と問いを書いて置いてある行にする" \
  || fail "rt-old-owner: 前のバージョンの課題に印が無いか、課題を足し直した（p2: ${i2:-無い}・前の課題: $old）"

# rt-collect: 全文の束に結果の記録の内訳が写り（形の違う内訳は null と飛ばした記録）、期間の Chief of Staff のトークンが
# 数えた日数と一緒に出る。振り返りの課題 r を親に持つ直しの、マージの前後の数字が、後が 9 件なら出ず、10 件で出る
bd='{"role": "worker", "coverage": {"sessions": 1, "traced": 1}, "interactions": 1, "llm_ms": 10, "tool_ms": 0, "blocked_ms": 0,
 "tokens": {"input": 11, "output": 0, "cache_read": 0, "cache_write": 0}, "errors": {"llm": 0, "tool": 0}, "tools": [],
 "waits": {"question_ms": 0, "review_ms": 0, "ci_ms": 0, "gone_ms": 0},
 "knowledge": {"index_reads": 1, "pages": [{"path": "topics/tool-quirks.md", "reads": 2}]}}'
mkdir -p "$tmp/project/kanban/issues/$e1/library" "$tmp/project/kanban/issues/$e2/library"
echo "{\"result\": \"none\", \"worked_minutes\": 3, \"breakdown\": $bd}" >"$tmp/project/kanban/issues/$e1/library/outcome.json"
echo '{"result": "none", "worked_minutes": 4, "breakdown": {"role": "worker"}}' >"$tmp/project/kanban/issues/$e2/library/outcome.json"
# rt-redact: e1 の内訳の読んだページに、パスに token= を持つページを足す（伏せると値が .md まで伸びる）
jq '.breakdown.knowledge.pages += [{"path": "topics/token=journey1.md", "reads": 1}]' "$tmp/project/kanban/issues/$e1/library/outcome.json" >"$tmp/outcome-e1.json" \
  && mv "$tmp/outcome-e1.json" "$tmp/project/kanban/issues/$e1/library/outcome.json"
echo "  rt-redact の足したページ: $(jq -c '[.breakdown.knowledge.pages[].path]' "$tmp/project/kanban/issues/$e1/library/outcome.json" 2>/dev/null)"
otel=$HOME/.local/state/andon/otel/project/roles/chief-of-staff
mkdir -p "$otel"
{ echo '{"resourceSpans":[{"resource":{"attributes":[]},"scopeSpans":[{"spans":[{"traceId":"v","spanId":"1","name":"claude_code.llm_request","attributes":[{"key":"input_tokens","value":{"intValue":"5"}},{"key":"output_tokens","value":{"intValue":"6"}}]}]}]}]}'
  echo '{壊れた行'; } >"$otel/$(date -u +%F).traces.jsonl"
workers() { # workers <数>: 片付いた担当の課題を足す
  local i x
  for ((i = 0; i < $1; i++)); do x=$("$kanban" add "$run の担当の課題 $i" --profile claude) && "$kanban" done "$x" >/dev/null; done
}
workers 8   # マージの前は e1・e2 と合わせて 10 件
sleep 1; merged=$(date -u +%FT%TZ); sleep 1
fx=$("$kanban" add "$run の直し" --profile claude --parent "$r")
"$kanban" done "$fx" >/dev/null
mkdir -p "$tmp/project/kanban/issues/$fx/library"
echo "{\"result\": \"merged\", \"pr\": \"https://github.com/example/sample-site/pull/1\", \"merged_at\": \"$merged\"}" >"$tmp/project/kanban/issues/$fx/library/outcome.json"
workers 9
step "rt-collect: 担当の端末 tw が andon retro collect を打つ（マージの後が 9 件）" env HC_TERMINAL_ID=tw "$andon" retro collect
cp "$tmp/step.out" "$tmp/collect-9.json"
jq -c --arg e1 "$e1" --arg e2 "$e2" --arg fx "$fx" '{e1: (.issues[] | select(.id == $e1) | .breakdown | {role, tokens}), e2: (.issues[] | select(.id == $e2) | .breakdown),
  chief_of_staff, before_after: (.fixes[] | select(.issue == $fx) | .before_after), skipped: [.skipped[] | select(.source | test("otel|outcome"))]}' "$tmp/collect-9.json" 2>/dev/null | sed 's/^/  collect: /'
workers 1
step "rt-collect: 担当の端末 tw が andon retro collect を打つ（マージの後が 10 件）" env HC_TERMINAL_ID=tw "$andon" retro collect
jq -c --arg fx "$fx" '.fixes[] | select(.issue == $fx) | .before_after' "$tmp/step.out" 2>/dev/null | sed 's/^/  collect: /'
jq -e --arg e1 "$e1" --arg e2 "$e2" --arg fx "$fx" '(.issues[] | select(.id == $e1) | .breakdown | .role == "worker" and .tokens.input == 11 and .knowledge.pages[0].path == "topics/tool-quirks.md")
  and (.issues[] | select(.id == $e2) | .breakdown == null)
  and ([.skipped[] | select((.source | endswith($e2 + "/library/outcome.json")) and (.reason | test("breakdown が schema")))] | length == 1)
  and .chief_of_staff == {"days": 1, "tokens": {"input": 5, "output": 6, "cache_read": 0, "cache_write": 0}}
  and ([.skipped[] | select(.source | test("^otel/roles/chief-of-staff/.*:2$"))] | length == 1)
  and (.fixes[] | select(.issue == $fx) | .before_after | .before.issues == 10 and .after.issues == 9 and .before.numbers == null and .after.numbers == null and (.short | test("後が 9 件")))' \
  "$tmp/collect-9.json" >/dev/null \
  && jq -e --arg fx "$fx" '.fixes[] | select(.issue == $fx) | .before_after | .short == null and .before.issues == 10 and .after.issues == 10
    and .before.numbers.tokens == {"count": 1, "median": 11} and .before.numbers.worked_minutes == {"count": 2, "median": 3.5} and .after.numbers.worked_minutes.count == 0' "$tmp/step.out" >/dev/null \
  && ok "rt-collect: 課題 $e1 の束に内訳が wiki の読みごと写り、形の違う $e2 の内訳は null と飛ばした記録、Chief of Staff のトークンが 1 日分。直し $fx の前後の数字は、後が 9 件で出ず、10 件で出る" \
  || fail "rt-collect: 束の内訳、Chief of Staff のトークン、前後の数字のどれかが違う"
# rt-redact: andon retro collect の出力で、e1 のタイトルの改行の直後のトークンと、入れ子の JSON の引用符つきの値が伏せられる
title=$(jq -r --arg e1 "$e1" '.issues[] | select(.id == $e1) | .title' "$tmp/collect-9.json" 2>/dev/null)
echo "  rt-redact の title: $(printf %s "$title" | jq -Rs .)"
if [ -s "$tmp/collect-9.json" ] && ! grep -qF "$tok" "$tmp/collect-9.json" && [[ "$title" == *"[REDACTED:github]"* ]]; then
  ok "rt-redact: collect の出力で、課題 $e1 のタイトルの改行の直後のトークンが伏せられる"
else
  fail "rt-redact: collect の出力に改行の直後のトークンが残るか、伏せた印が無い"
fi
if [ -s "$tmp/collect-9.json" ] && ! grep -qF hunter2xyz "$tmp/collect-9.json" && [[ "$title" == *"[REDACTED:assignment]"* ]]; then
  ok "rt-redact: collect の出力で、課題 $e1 のタイトルの入れ子の JSON の引用符つきの値が伏せられる"
else
  fail "rt-redact: collect の出力に入れ子の JSON の引用符つきの値が残るか、伏せた印が無い"
fi
# rt-redact: 読んだ wiki のページのパスの token= の値は、.md まで伏せても collect を落とさず、伏せたまま .md を付け直したパスで出る
pages=$(jq -c --arg e1 "$e1" '[.issues[] | select(.id == $e1) | .breakdown.knowledge.pages[] | .path]' "$tmp/collect-9.json" 2>/dev/null)
echo "  rt-redact の pages: $pages"
if [ -s "$tmp/collect-9.json" ] && ! grep -qF journey1 "$tmp/collect-9.json" && [[ "$pages" == *'"topics/token=[REDACTED:assignment].md"'* ]]; then
  ok "rt-redact: collect の出力で、課題 $e1 の読んだページのパスの token= の値が伏せられ、パスは .md で終わる"
else
  fail "rt-redact: collect の出力に読んだページのパスの token= の値が残るか、伏せたパスが .md で終わらない"
fi

# rt-behind: 前の PR 待ち（behind）の記録が残った課題を含む期間でも andon retro collect が通り（出力が schema に合う）、直しの後の側の
# 差し戻しの率は、behind の記録と載せ替えを頼む直し（restack: true の fix）の記録を数えず、印の無い fix は数える（ADR-0067 受け入れ条件 15）。
# 取り込みの形の head で前の判定を引き継いだ記録（carried_from）も数えない（ADR-0068 決めたこと 8）。
# マージの後に片付いた担当の課題を 1 つ足し、通した記録を置いてから 1 つずつ足して集め直し、1 つ前の数と比べる
bh=$("$kanban" add "$run の前の PR 待ちを経た課題" --profile claude) && "$kanban" done "$bh" >/dev/null
bdir=$tmp/project/kanban/issues/$bh/library/gate
mkdir -p "$bdir"
bput() { # bput <head の 1 字> <decision> [<足す欄の JSON>]: 足した課題に、今の時刻の gate の記録を 1 つ置く（restack・carried_from の印を足せる）
  local h; h=$(printf "$1%.0s" {1..40})
  jq -n --arg h "$h" --arg at "$(date -u +%FT%TZ)" --arg d "$2" --argjson x "${3:-{\}}" \
    '{head: $h, at: $at, tier: "B", decision: $d, reasons: ["verify"], merged: false} + $x' >"$bdir/$h.json"
}
after() { # after <見出し>: andon retro collect を打ち、直し fx の後の側の gate の数を 1 行の JSON で出す（打てなければ空）。出力は $tmp/behind.json に残す
  step "rt-behind: $1" env HC_TERMINAL_ID=tw "$andon" retro collect >"$tmp/behind.log" || { cat "$tmp/behind.log" >&2; return 0; }
  sed -n '1,2p;$p' "$tmp/behind.log" >&2 # 見出しと打った command と終了コードを残す（出力の全文は長いので残さない）
  cp "$tmp/step.out" "$tmp/behind.json"
  jq -c --arg fx "$fx" '[.fixes[] | select(.issue == $fx) | .before_after.after.numbers.gate] | first // empty' "$tmp/step.out" 2>/dev/null || true
}
same() { [ -n "$1" ] && [ "$1" = "$2" ]; }
bput a approve
a0=$(after "通した記録 1 件で andon retro collect を打つ")
bput b behind
a1=$(after "前の PR 待ち（behind）の記録を足して打つ")
[ -n "$a1" ] && seen=$(jq -c --arg bh "$bh" '[.issues[] | select(.id == $bh) | .gates[].decision]' "$tmp/behind.json" 2>/dev/null) || seen=
bput c fix '{"restack": true}'
a2=$(after "載せ替えを頼む直し（restack の fix）を足して打つ")
bput d fix
a3=$(after "印の無い fix を足して打つ")
bput e fix "{\"carried_from\": \"$(printf 'd%.0s' {1..40})\"}"
a4=$(after "取り込みの形の head で引き継いだ fix（carried_from）を足して打つ")
echo "  $bh の束の gate の判定（behind を足した回）: ${seen:-読めない}"
for a in "$a0" "$a1" "$a2" "$a3" "$a4"; do echo "  後の側の gate: ${a:-打てないか数字が無い}"; done
[ -n "$a0" ] && jq -e '.records == 1 and .fix == 0' <<<"$a0" >/dev/null \
  && ok "rt-behind: 直し $fx の後の側に、通した記録 1 件を数える（比べの前提）" \
  || fail "rt-behind: 直しの後の側に通した記録 1 件を数えない（比べの前提が無い）"
[ -n "$a1" ] && [ "$seen" = '["approve","behind"]' ] \
  && ok "rt-behind: behind の記録を持つ課題 $bh を含む期間でも collect が通り、束に behind の記録が写る" \
  || fail "rt-behind: 前の PR 待ちの記録を持つ課題を含む期間で collect が通らないか、束に behind の記録が無い"
same "$a0" "$a1" && ok "rt-behind: 後の側の差し戻しの率は、前の PR 待ち（behind）の記録を数えない" \
  || fail "rt-behind: 後の側の差し戻しの率が、前の PR 待ち（behind）の記録を数える"
same "$a1" "$a2" && ok "rt-behind: 後の側の差し戻しの率は、載せ替えを頼む直し（restack の fix）を数えない" \
  || fail "rt-behind: 後の側の差し戻しの率が、載せ替えを頼む直し（restack の fix）を数える"
[ -n "$a2" ] && [ -n "$a3" ] && jq -e --argjson p "$a2" '.records == $p.records + 1 and .fix == $p.fix + 1' <<<"$a3" >/dev/null \
  && ok "rt-behind: 後の側の差し戻しの率は、印の無い fix を記録と fix に 1 件ずつ数える" \
  || fail "rt-behind: 後の側の差し戻しの率が、印の無い fix を数えない"
same "$a3" "$a4" && ok "rt-behind: 後の側の差し戻しの率は、前の判定を引き継いだ記録（carried_from）を数えない" \
  || fail "rt-behind: 後の側の差し戻しの率が、前の判定を引き継いだ記録（carried_from）を数える"

# rt-fix-copies: repos に Andon を持つ別の kanban で、直す先が Andon の hook だけのパターン（paths に約束の §9 も登録の置き場も無い）を書き、
# andon retro apply --dry-run の直す課題の依頼書を読む。直す先に同じ決まりを写した所が並び、守ることに、並べた所を直してよいことと、
# 直し方は担当が決めることが入る
mkdir -p "$tmp/copies" && "$kanban" init --root "$tmp/copies" --prefix C --repo github.com/example/andon >/dev/null
ck() { env KANBAN_ROOT="$tmp/copies" "$@"; }
c1=$(ck "$kanban" add "$run の担当の課題 C1" --profile claude) c2=$(ck "$kanban" add "$run の担当の課題 C2" --profile claude)
ck "$kanban" done "$c1" >/dev/null && ck "$kanban" done "$c2" >/dev/null
cr=$(ck "$kanban" add "$run の振り返り C" --profile claude)
ck "$kanban" set "$cr" routine=retro >/dev/null
ck env HC_TERMINAL_ID=tw "$kanban" start "$cr" >/dev/null
jq -n --arg e1 "$c1" --arg e2 "$c2" --arg s "$run hook の直しで約束の節を直し忘れた" '{patterns: [{id: "p1", summary: $s, evidence: [$e1, $e2], level: "check", action: "change",
  target: {kind: "andon", repo: "github.com/example/andon", paths: ["package/hooks/stop"]}, effect: "同じ抜けが hook で止まる", risk: "誤検知", decision: "fix", reason: "hook で止められる"}], fixes: []}' >"$tmp/copies.json"
step "rt-fix-copies: 担当の端末 tw が andon retro patterns を打つ" ck env HC_TERMINAL_ID=tw "$andon" retro patterns "$cr" - <"$tmp/copies.json"
step "rt-fix-copies: andon retro apply --dry-run を打つ" ck "$andon" retro apply "$cr" --dry-run
brief=$(jq -r '.issues[] | select(.pattern == "p1" and .who == "worker") | .brief' "$tmp/step.out" 2>/dev/null)
where=$(sed -n '/^直す先: /p' <<<"$brief") keep=$(sed -n '/^守ること: /p' <<<"$brief")
echo "  $where"
if [[ "$where" == *"package/hooks/stop。同じ決まりを写した所"* && "$where" == *"docs/contract.md（フックの一覧を持つ §9）"* && "$where" == *"package/settings.json（フックを登録する置き場）"* ]]; then
  ok "rt-fix-copies: hook だけを挙げた直しの依頼書の直す先に、約束の §9 とフックを登録する置き場が、同じ決まりを写した所として並ぶ"
else
  fail "rt-fix-copies: 直す先に同じ決まりを写した所が並ばない"
fi
if [[ "$keep" == *"直す先に並べた同じ決まりを写した所は、paths に無くても同じ PR で直してよい"* && "$keep" == *"直し方は担当が直す先の段の中で決める"* ]]; then
  ok "rt-fix-copies: 守ることに、並べた所を同じ PR で直してよいことと、直し方は担当が決めることが入る"
else
  fail "rt-fix-copies: 守ることに、並べた所を直してよいことか、直し方は担当が決めることが無い"
fi

# rt-fix-merge: 同じ kanban で apply を当てる。委譲に merge があるセルの repo で当てた直す課題は、履歴の最初の merge と依頼書の Settings が
# auto。同じ一覧を別の振り返り（cr2）に置き、委譲の無いセルの repo で当てた直す課題は person（ADR-0075 決めたこと 7）
rmw=$tmp/rm-ws
mkdir -p "$tmp/rm-none" && git init -q "$rmw" && printf 'owner = "owner@example.com"\n' >"$rmw/andon.toml" && mkdir -p "$rmw/projects/copies" \
  && echo '{"version": 1, "project": {"title": "Copies", "prefix": "C"}, "repos": [], "delegation": {"version": 1, "project": "copies", "preset": "work", "grants": []}}' >"$rmw/projects/copies/project.json" \
  && git -C "$rmw" add andon.toml projects && GIT_AUTHOR_EMAIL=owner@example.com GIT_COMMITTER_EMAIL=owner@example.com git -C "$rmw" commit -qm plant \
  || fail "rt-fix-merge: 委譲を持つセルの repo を作れない"
rmfirst() { jq -r --arg id "$1" 'select(.id == $id and (.change | has("merge"))) | .change.merge' "$tmp/copies/kanban/log.jsonl" 2>/dev/null | sed -n 1p; }
rmmade() { jq -r '.issues[] | select(.who == "worker") | .issue' "$tmp/copies/kanban/issues/$1/library/retro-applied.json" 2>/dev/null; }
step "rt-fix-merge: 委譲に merge があるセルの repo で、Chief of Staff（tc）が andon retro apply を打つ" ck env ANDON_WORKSPACE="$rmw" "$andon" retro apply "$cr"
rma=$(rmmade "$cr")
echo "  | 直す課題 ${rma:-無し}: 最初の merge $(rmfirst "$rma")・依頼書 $(grep -s '^- Merge:' "$tmp/copies/kanban/issues/$rma/brief.md")"
[ -n "$rma" ] && [ "$(rmfirst "$rma")" = auto ] && grep -qx -- '- Merge: auto ★' "$tmp/copies/kanban/issues/$rma/brief.md" \
  && ok "rt-fix-merge: 委譲に merge があれば、直す課題 $rma は最初の書き込みから merge=auto で、依頼書の Settings も auto" \
  || fail "rt-fix-merge: 委譲に merge があるのに、直す課題の最初の merge か依頼書の Settings が auto でない"
cr2=$(ck "$kanban" add "$run の振り返り C2" --profile claude)
ck "$kanban" set "$cr2" routine=retro >/dev/null
ck env HC_TERMINAL_ID=tw "$kanban" start "$cr2" >/dev/null
step "rt-fix-merge: 担当の端末 tw が、振り返り C2 に同じ一覧を書く" ck env HC_TERMINAL_ID=tw "$andon" retro patterns "$cr2" - <"$tmp/copies.json"
step "rt-fix-merge: 委譲の無いセルの repo で、Chief of Staff（tc）が andon retro apply を打つ" ck env ANDON_WORKSPACE="$tmp/rm-none" "$andon" retro apply "$cr2"
rmn=$(rmmade "$cr2")
echo "  | 直す課題 ${rmn:-無し}: 最初の merge $(rmfirst "$rmn")・依頼書 $(grep -s '^- Merge:' "$tmp/copies/kanban/issues/$rmn/brief.md")"
[ -n "$rmn" ] && [ "$(rmfirst "$rmn")" = person ] && grep -qx -- '- Merge: person' "$tmp/copies/kanban/issues/$rmn/brief.md" \
  && ok "rt-fix-merge: 委譲が無ければ、直す課題 $rmn は merge=person で、依頼書の Settings も person" \
  || fail "rt-fix-merge: 委譲が無いのに、直す課題の最初の merge か依頼書の Settings が person でない"
# rm-zero は、オーナーの commit の委譲が preset work を merge=none の許しで絞ったセルの repo。3 つ目の振り返り（cr3）に同じ一覧を置いて当てる
rmz=$tmp/rm-zero
git init -q "$rmz" && printf 'owner = "owner@example.com"\n' >"$rmz/andon.toml" && mkdir -p "$rmz/projects/copies" \
  && echo '{"version": 1, "project": {"title": "Copies", "prefix": "C"}, "repos": [], "delegation": {"version": 1, "project": "copies", "preset": "work", "grants": [{"id": "d1", "scope": "merge", "value": "none", "by": "owner", "at": "2026-11-05", "until": null, "evidence": "絞る", "revoked": null}]}}' >"$rmz/projects/copies/project.json" \
  && git -C "$rmz" add andon.toml projects && GIT_AUTHOR_EMAIL=owner@example.com GIT_COMMITTER_EMAIL=owner@example.com git -C "$rmz" commit -qm plant \
  || fail "rt-fix-merge: merge=none の委譲を持つセルの repo を作れない"
cr3=$(ck "$kanban" add "$run の振り返り C3" --profile claude)
ck "$kanban" set "$cr3" routine=retro >/dev/null
ck env HC_TERMINAL_ID=tw "$kanban" start "$cr3" >/dev/null
step "rt-fix-merge: 担当の端末 tw が、振り返り C3 に同じ一覧を書く" ck env HC_TERMINAL_ID=tw "$andon" retro patterns "$cr3" - <"$tmp/copies.json"
step "rt-fix-merge: 委譲の merge を none に絞ったセルの repo で、Chief of Staff（tc）が andon retro apply を打つ" ck env ANDON_WORKSPACE="$rmz" "$andon" retro apply "$cr3"
rmzi=$(rmmade "$cr3")
echo "  | 直す課題 ${rmzi:-無し}: 最初の merge $(rmfirst "$rmzi")・依頼書 $(grep -s '^- Merge:' "$tmp/copies/kanban/issues/$rmzi/brief.md")"
[ -n "$rmzi" ] && [ "$(rmfirst "$rmzi")" = person ] && grep -qx -- '- Merge: person' "$tmp/copies/kanban/issues/$rmzi/brief.md" \
  && ok "rt-fix-merge: 委譲が merge を none に絞っていれば、直す課題 $rmzi は merge=person で、依頼書の Settings も person" \
  || fail "rt-fix-merge: 委譲が merge を none に絞ったのに、直す課題の最初の merge か依頼書の Settings が person でない"

# rt-symlink: issue.yaml が kanban の外を指す symlink の課題は、andon retro collect が中身を読まず、飛ばした記録に名指して束ねない
sl=$("$kanban" add "$run の外を指す issue.yaml の課題" --profile claude)
"$kanban" done "$sl" >/dev/null
slf=$tmp/project/kanban/issues/$sl/issue.yaml
printf 'id: %s\ntitle: %s の外の中身\nstatus: done\nprofile: claude\n' "$sl" "$run" >"$tmp/outside-issue.yaml"
mv "$slf" "$tmp/symlink-own.yaml" && ln -s "$tmp/outside-issue.yaml" "$slf"
step "rt-symlink: issue.yaml が外を指す課題 $sl のある kanban で、担当の端末 tw が andon retro collect を打つ" env HC_TERMINAL_ID=tw "$andon" retro collect
jq -c --arg s "$sl" '[.skipped[] | select(.source | contains($s))]' "$tmp/step.out" 2>/dev/null | sed 's/^/  skipped: /'
jq -e --arg s "kanban/issues/$sl/issue.yaml" 'any(.skipped[]; .source == $s) and all(.issues[]; .id != ($s | split("/")[2]))' "$tmp/step.out" >/dev/null \
  && ! grep -qF "$run の外の中身" "$tmp/step.out" \
  && ok "rt-symlink: 外を指す issue.yaml の課題 $sl を読まず、飛ばした記録に名指して束ねない" \
  || fail "rt-symlink: 外を指す issue.yaml の中身を束ねたか、飛ばした記録に名指さない"
rm -f "$slf" && mv "$tmp/symlink-own.yaml" "$slf" || fail "rt-symlink: 課題 $sl の issue.yaml を戻せない"

# rt-deep: kanban の CLI が読めない、alias なしで 32 段より深い issue.yaml・questions.yaml は、andon retro collect が中身を読まず、
# 飛ばした記録に名指して束ねず、問いに入れない。深いのは足した行 deep: だけで、その行を消せば、片付いた課題は束に、期間に聞いた
# Chief of Staff の問いは questions に入る
deep=$(printf '%.0s[' $(seq 40))x$(printf '%.0s]' $(seq 40))
rti=$("$kanban" add "$run の深い issue.yaml の課題" --profile claude)
rtq=$("$kanban" add "$run の深い questions.yaml の課題" --profile claude)
rtk=$tmp/project/kanban/issues
"$kanban" done "$rti" >/dev/null && "$kanban" done "$rtq" >/dev/null && echo "deep: $deep" >>"$rtk/$rti/issue.yaml" \
  && printf -- '- n: 1\n  text: 問い\n  asked: "%s"\n  askedBy: terminal:tc\n  status: received\n  answer: %s の深い答え\n  deep: %s\n' \
    "$(date -u -d '-1 hour' +%Y-%m-%dT%H:%M:%SZ)" "$run" "$deep" >"$rtk/$rtq/questions.yaml" \
  && mkdir -p "$rtk/$rtq/library/questions" \
  && echo '{"kind": "users", "question": "書き出しの形をどうするか", "options": [{"label": "CSV だけ", "pick": true}, {"label": "CSV と Excel"}], "from": "chief-of-staff"}' >"$rtk/$rtq/library/questions/1.json" \
  || fail "rt-deep: 深い issue.yaml と questions.yaml の課題を作れない"
step "rt-deep: 深い issue.yaml の課題 $rti と深い questions.yaml の課題 $rtq のある kanban で、担当の端末 tw が andon retro collect を打つ" env HC_TERMINAL_ID=tw "$andon" retro collect
jq -c --arg i "$rti" --arg q "$rtq" '[.skipped[] | select(.source | contains($i) or contains($q))]' "$tmp/step.out" 2>/dev/null | sed 's/^/  skipped: /'
jq -e --arg s "kanban/issues/$rti/issue.yaml" --arg i "$rti" 'any(.skipped[]; .source == $s) and all(.issues[]; .id != $i)' "$tmp/step.out" >/dev/null \
  && ok "rt-deep: 深い issue.yaml の片付いた課題 $rti を読まず、飛ばした記録に名指して束ねない" \
  || fail "rt-deep: 深い issue.yaml の課題を束ねたか、飛ばした記録に名指さない"
jq -e --arg s "kanban/issues/$rtq/questions.yaml" --arg q "$rtq" 'any(.skipped[]; .source == $s) and all(.questions[]; .issue != $q)' "$tmp/step.out" >/dev/null \
  && ok "rt-deep: 深い questions.yaml の課題 $rtq の問いを入れず、飛ばした記録に名指す" \
  || fail "rt-deep: 深い questions.yaml の問いを入れたか、飛ばした記録に名指さない"
sed -i '/^ *deep: \[/d' "$rtk/$rti/issue.yaml" && rm -rf "$rtk/$rtq/questions.yaml" "$rtk/$rtq/library/questions" \
  || fail "rt-deep: 課題 $rti・$rtq を戻せない"

# repo の無い課題の worktree は、担当が旗を付けずに打った kanban start が書いたセルの repo の根で、課題の worktree でない。
# andon retro collect は、その根を cwd に持つセッションのオーナーの文を、repo の無い課題のものと数えない。repo のある課題は
# worktree を cwd に持つセッションの文をその課題のものと数える（比べの前提）
tn=$("$kanban" add "$run の repo の無い課題（オーナーの文）" --profile claude)
ty=$("$kanban" add "$run の repo のある課題（オーナーの文）" --profile claude)
tnwt=$tmp/cell-root tywt=$tmp/wt-norepo-pair
mkdir -p "$tnwt" "$tywt" "$HOME/.claude/projects/verify-typed"
"$kanban" set "$tn" status=doing "worktree=$tnwt" branch=main >/dev/null
"$kanban" set "$ty" status=doing "worktree=$tywt" repo=github.com/example/sample-site branch=verify/pair >/dev/null
tat=$(date -u -d '-1 hour' +%FT%TZ)
for w in "$tnwt" "$tywt"; do # 最初のオーナーの文（起動の最初のメッセージ）は抜かないので、2つ目の文を見る
  for u in 1 2; do
    jq -cn --arg c "$w" --arg at "$tat" --arg u "u-${w##*/}-$u" --arg t "$run の ${w##*/} で打った文 $u" \
      '{type: "user", uuid: $u, timestamp: $at, cwd: $c, origin: {kind: "human"}, promptSource: "typed", message: {role: "user", content: $t}}'
  done >"$HOME/.claude/projects/verify-typed/$(cat /proc/sys/kernel/random/uuid).jsonl"
done
step "rt-norepo-typed: repo の無い課題 $tn と repo のある課題 $ty のある kanban で、担当の端末 tw が andon retro collect を打つ" env HC_TERMINAL_ID=tw "$andon" retro collect
jq -c --arg r "$run" '.typed[] | select(.text | startswith($r)) | {issue, role, text}' "$tmp/step.out" 2>/dev/null | sed 's/^/  typed: /'
if ! jq -e '.typed | type == "array"' "$tmp/step.out" >/dev/null; then
  fail "rt-norepo-typed: 出力が読めないか、オーナーの文の並び（typed）が無い"
elif jq -e --arg t "$run の cell-root で打った文 2" 'any(.typed[]; .text == $t)' "$tmp/step.out" >/dev/null; then
  fail "rt-norepo-typed: kanban の worktree（セルの repo の根）を cwd に持つ文を、repo の無い課題 $tn のものと数えた"
elif ! jq -e --arg t "$run の wt-norepo-pair で打った文 2" --arg y "$ty" 'any(.typed[]; .text == $t and .issue == $y)' "$tmp/step.out" >/dev/null; then
  fail "rt-norepo-typed: repo のある課題 $ty の worktree を cwd に持つ文を、その課題のものと数えない"
else
  ok "rt-norepo-typed: repo の無い課題の kanban の worktree を cwd に持つ文を数えず、repo のある課題の worktree を cwd に持つ文はその課題のものと数える"
fi

touch "$tmp/hc.calls" "$tmp/gh.calls"
echo "偽の hc への呼び出し: $(wc -l <"$tmp/hc.calls") 件。偽の gh への呼び出し: $(wc -l <"$tmp/gh.calls") 件"
sed 's/^/  /' "$tmp/hc.calls" "$tmp/gh.calls"
[ "$fails" = 0 ]
