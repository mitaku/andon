#!/usr/bin/env bash
# `andon retro patterns`・`andon retro apply` とルーチン retro の例。一時の kanban（`kanban init` のあと課題のファイルを直に置く）・偽の gh・
# 一時の Claude Code のセッションログで回す。hc の端末は使わない（HC_TERMINAL_ID を担当の名前にするだけ）。
# 規則の細部は internal/retro/patterns_test.go。ここはバイナリの入口・ADR-0028 の受け入れ条件 11〜17・20・ADR-0039 の受け入れ条件 1・2・13・断ったら何も書かないことを見る。
# 振り返りの流れは集める・判定を書く・当てるの 3 段で、根拠の数などは command が断る（ADR-0028 決めたこと 8）。
# ANDON_EMIT_DIR があれば retro.json を写す（tests/schema.sh が schema に通す）。
set -euo pipefail
command -v jq >/dev/null || { echo "skip: jq が無い"; exit 0; }
date -u -d '1 day ago' +%s >/dev/null 2>&1 || { echo "skip: GNU date が無い"; exit 0; }
tmp=$(mktemp -d)
trap 'rm -rf "$tmp"' EXIT
. "$(dirname "$0")/lib/andon.sh"
. "$(dirname "$0")/lib/kanban.sh"
here=$(cd "$(dirname "$0")/.." && pwd)
emit() { [ -z "${ANDON_EMIT_DIR:-}" ] || cp "$1" "$ANDON_EMIT_DIR/$2"; }
unset HC_TERMINAL_ID HC_TERMINAL_SOCKET
ago() { date -u -d "$1 ago" +%Y-%m-%dT%H:%M:%SZ; }
die() { echo "FAIL $*" >&2; exit 1; }
pr=https://github.com/example/sample-site/pull

# 偽の gh: マージされた PR の一覧（#12 だけ）。check-runs は無い（読まれれば落とす）
mkdir -p "$tmp/bin"
cat >"$tmp/bin/gh" <<EOF
#!/bin/sh
case "\$*" in
"pr list --repo example/sample-site --state merged --limit 1000 --json number,url,title,body,mergedAt,mergeCommit")
  echo '[{"number": 12, "url": "$pr/12", "title": "x", "body": "", "mergedAt": "$(ago '1 day')", "mergeCommit": null}]' ;;
*) echo "unexpected: \$*" >&2; exit 9 ;;
esac
EOF
chmod +x "$tmp/bin/gh"
export PATH="$tmp/bin:$PATH"
export ANDON_HOME=$tmp/pkg CLAUDE_CONFIG_DIR=$tmp/claude CODEX_HOME=$tmp/codex
export XDG_STATE_HOME=$tmp/state   # patterns が読む Chief of Staff の生の記録（otel の置き場）をセルの本物から読まない
mkdir -p "$ANDON_HOME"

# kanban: S-0010 は前の振り返り（2日前に片付いた）。S-0011 はその前、S-0012・S-0013 は後に片付いた担当の課題。S-0020 が今回の振り返り
root=$tmp/sample-site
mkdir -p "$root"
(cd "$root" && kanban init --prefix S --repo github.com/example/sample-site >/dev/null)
export KANBAN_ROOT=$root
k=$root/kanban
yaml() { local id=$1; shift; mkdir -p "$k/issues/$id/library"; printf 'id: %s\ntitle: %s のタイトル\n%b' "$id" "$id" "$*" >"$k/issues/$id/issue.yaml"; }
yaml S-0010 'status: done\nprofile: claude\nroutine: retro\n'
yaml S-0011 'status: done\nprofile: claude\nrepo: github.com/example/sample-site\n'
yaml S-0012 'status: done\nprofile: claude\nrepo: github.com/example/sample-site\n'
printf '{"pr": "%s/12"}\n' "$pr" >"$k/issues/S-0012/library/report.json"
printf '担当の報告の本文\n' >"$k/issues/S-0012/report.md" # 依頼書の根拠の行が、本文を写さずにパスを指す
yaml S-0013 'status: done\nprofile: claude\nrepo: github.com/example/sample-site\n'
yaml S-0020 'status: doing\nprofile: claude\nroutine: retro\nagent: t9\n'
for x in "S-0010 2 days" "S-0011 3 days" "S-0012 1 day" "S-0013 1 day"; do
  set -- $x
  printf '{"at":"%s","by":"terminal:t1","id":"%s","change":{"status":"done"}}\n' "$(ago "$2 $3")" "$1"
done >>"$k/log.jsonl"

# セッションログ: Chief of Staff の2セッション（cwd がプロジェクトの根）。最初の文は起動の文なので抜かれない
mkdir -p "$CLAUDE_CONFIG_DIR/projects/-sample-site"
hum() { jq -cn --arg u "$1" --arg at "$2" --arg cwd "$root" --arg text "$3" \
  '{type: "user", uuid: $u, timestamp: $at, cwd: $cwd, origin: {kind: "human"}, promptSource: "typed", message: {role: "user", content: $text}}'; }
{ hum a0 "$(ago '4 days')" '起動'; hum a1 "$(ago '3 days')" 'タイトルに番号を書かないで'; hum a2 "$(ago '1 day')" 'またタイトルに番号が入っている'; } \
  >"$CLAUDE_CONFIG_DIR/projects/-sample-site/c0c0c0c0-0000-4000-8000-000000000001.jsonl"
{ hum b0 "$(ago '5 days')" '起動'; hum b1 "$(ago '4 days')" '前にも言ったがタイトルに番号'; } \
  >"$CLAUDE_CONFIG_DIR/projects/-sample-site/c0c0c0c0-0000-4000-8000-000000000002.jsonl"

# Chief of Staff の生の記録: 今日の 1 日分（入力 5・出力 6）。patterns が retro.json に残す
cos=$XDG_STATE_HOME/andon/otel/sample-site/roles/chief-of-staff
mkdir -p "$cos"
echo '{"resourceSpans":[{"scopeSpans":[{"spans":[{"traceId":"t","spanId":"s","name":"claude_code.llm_request","attributes":[{"key":"input_tokens","value":{"intValue":"5"}},{"key":"output_tokens","value":{"intValue":"6"}}]}]}]}]}' \
  >"$cos/$(date -u +%F).traces.jsonl"

KANBAN_ROOT=$root "$andon" retro collect >"$tmp/in.json"
jq -e '[.typed[].id] == ["h-b1", "h-a1", "h-a2"] and .previous_retro.issue == "S-0010"' "$tmp/in.json" >/dev/null \
  || die "検査の前提: 入力 $(jq -c '{typed: [.typed[].id], previous_retro}' "$tmp/in.json")"

# p <evidence の JSON の配列> [jq の式]: パターン1つの入力
p() {
  jq -cn --argjson ev "$1" '{patterns: [{id: "p1", summary: "PR のタイトルに課題番号が入り、オーナーが直した", evidence: $ev, level: "test", action: "add",
    target: {kind: "project", repo: "github.com/example/sample-site", paths: ["tests/pr-title.sh"]},
    effect: "タイトルに課題番号が入った PR が CI で落ちる", risk: "誤検知", decision: "fix", reason: "テストで止められる"}], fixes: []}' | jq -c "${2:-.}"
}
out=$k/issues/S-0020/library/retro.json
refuse() { # refuse <説明> <理由の語> <入力>: 断り（終了コード 1・理由の行）、retro.json を書かない
  local rc=0
  HC_TERMINAL_ID=t9 "$andon" retro patterns S-0020 - <<<"$3" >/dev/null 2>"$tmp/err" || rc=$?
  [ "$rc" = 1 ] || die "$1: 断らなかった（rc=$rc）"
  grep -q "$2" "$tmp/err" || die "$1: 理由に「$2」が無い: $(cat "$tmp/err")"
  [ ! -e "$out" ] || die "$1: 断ったのに retro.json がある"
}
accept() {
  HC_TERMINAL_ID=t9 "$andon" retro patterns S-0020 - <<<"$2" >"$tmp/ok" 2>"$tmp/err" || die "$1: 断った: $(cat "$tmp/err")"
  [ -e "$out" ] || die "$1: retro.json が無い"
  rm -f "$out"
}

# 11: 1回しか起きていないパターンは通らない
refuse "根拠が1件" "別々の2件に満たない" "$(p '["S-0012"]')"
refuse "同じ課題を2回" "別々の2件に満たない" "$(p '["S-0012", "S-0012"]')"
refuse "同じセッションの文を2つ" "別々の2件に満たない" "$(p '["h-a1", "h-a2"]')"
refuse "入力に無い id" "集めた入力" "$(p '["S-0012", "S-0099"]')"
accept "別々の課題2件" "$(p '["S-0012", "S-0013"]')"
accept "課題1件とオーナーの文1件" "$(p '["S-0013", "h-a2"]')"
echo 'ok 11: 根拠が別々の2件に満たないパターンは断る（課題2件・課題とオーナーの文なら通る）'

# 12: 新しい出来事が無ければ出せない
refuse "根拠が全部前の振り返りより前" "前の振り返り S-0010" "$(p '["S-0011", "h-b1"]')"
accept "1件だけ後" "$(p '["S-0011", "S-0012"]')"
echo 'ok 12: 根拠のどれも前の振り返りより後でなければ断る（1件後なら通る）'

# 13: skill か文面を直す先にするなら、上の段で止められない理由が要る
refuse "skill の段に理由が無い" "上の段で止められない理由" "$(p '["S-0012", "S-0013"]' '.patterns[0].level = "skill"')"
refuse "文面の段に理由が無い" "上の段で止められない理由" "$(p '["S-0012", "S-0013"]' '.patterns[0].level = "text"')"
echo 'ok 13: skill と文面の段は、上の段で止められない理由が無ければ断る'

# 14: 振り返り自身も直す先にできる（ADR-0039 決めたこと 12）。skill の段の理由の決まりは同じに効く
refuse "skill retro に理由が無い" "上の段で止められない理由" "$(p '["S-0012", "S-0013"]' '.patterns[0].level = "skill" | .patterns[0].target = {kind: "andon", paths: ["package/skills/retro/SKILL.md"]}')"
accept "skill retro" "$(p '["S-0012", "S-0013"]' '.patterns[0].level = "skill" | .patterns[0].not_upstream = "手順の抜けで、機械が確かめる値が無い" | .patterns[0].target = {kind: "andon", paths: ["package/skills/retro/SKILL.md"]}')"
accept "andon retro" "$(p '["S-0012", "S-0013"]' '.patterns[0].target = {kind: "andon", paths: ["internal/retro/apply.go"]}')"
echo 'ok 14: 振り返り自身（skill retro・andon retro）も直す先にできる（skill の段は理由が無ければ断る）'

# 担当の端末でない・doing でない
rc=0; HC_TERMINAL_ID=t1 "$andon" retro patterns S-0020 - <<<"$(p '["S-0012", "S-0013"]')" >/dev/null 2>"$tmp/err" || rc=$?
[ "$rc" = 1 ] && grep -q '担当' "$tmp/err" && [ ! -e "$out" ] || die "ほかの端末から書けた（rc=$rc）: $(cat "$tmp/err")"
echo 'ok パターンの一覧は、その課題の担当の端末からだけ書ける'

# 15・16・17: 当てる。p1 は案件の repo のテスト（直す課題）、p2 は Andon のパッケージ（この kanban の repos に Andon が無いのでオーナーの課題。ADR-0028 決めたこと 2）、p3 は捨てる。
# p4〜p6 も直す課題で、fix は 5 件（ADR-0039 受け入れ条件 1: 上限は無く、全部が一覧の順に課題になる）
good=$(p '["S-0012", "h-a2"]' '.patterns += [
  (.patterns[0] + {id: "p2", summary: "見送りの理由が報告に無く、検収で戻した", evidence: ["S-0012", "S-0013"], level: "skill", action: "change",
    target: {kind: "andon", repo: "github.com/example/andon", paths: ["package/skills/worker/SKILL.md"]}, not_upstream: "見送りの理由は文で、機械が確かめる値が無い"}),
  (.patterns[0] + {id: "p3", summary: "見込みより長くかかった", evidence: ["S-0012", "S-0013"], decision: "drop", reason: "外の障害で、繰り返しではない"}),
  (.patterns[0] + {id: "p4", summary: "テストの名前が古いまま残り、2回直した", evidence: ["S-0012", "S-0013"], target: {kind: "project", repo: "github.com/example/sample-site", paths: ["tests/names.sh"]}}),
  (.patterns[0] + {id: "p5", summary: "リンクの切れが残り、2回直した", evidence: ["S-0012", "S-0013"], target: {kind: "project", repo: "github.com/example/sample-site", paths: ["tests/links.sh"]}}),
  (.patterns[0] + {id: "p6", summary: "lint の指摘が残り、2回直した", evidence: ["S-0012", "S-0013"], target: {kind: "project", repo: "github.com/example/sample-site", paths: ["tests/lint.sh"]}})]')
HC_TERMINAL_ID=t9 "$andon" retro patterns S-0020 - <<<"$good" >"$tmp/ok" 2>"$tmp/err" || die "正しい一覧を断った: $(cat "$tmp/err")"
emit "$out" patterns.json
jq -e '.retro == "S-0020" and .days == 7 and .previous_retro.issue == "S-0010" and ([.patterns[].id] == ["p1", "p2", "p3", "p4", "p5", "p6"]) and .chief_of_staff == {days: 1, tokens: {input: 5, output: 6, cache_read: 0, cache_write: 0}}' "$out" >/dev/null || die "retro.json: $(jq -c . "$out")"
grep -q 'パターン 6 件、fix 5 件・drop 1 件' "$tmp/ok" || die "書いた行: $(cat "$tmp/ok")"
cp "$out" "$tmp/good.json"

issues() { kanban list --all --json | jq -r '.[].id' | sort | tr '\n' ' '; }
before=$(issues)
# 判定の無いパターン・根拠の足りないパターン（手で書き換えた retro.json）は、当てずに断る。kanban は変わらない（ADR-0039 受け入れ条件 2）
jq 'del(.patterns[2].decision)' "$tmp/good.json" >"$out"
rc=0; "$andon" retro apply S-0020 >/dev/null 2>"$tmp/err" || rc=$?
[ "$rc" = 1 ] && grep -q '判定が無い' "$tmp/err" || die "判定の無い一覧を当てた（rc=$rc）: $(cat "$tmp/err")"
jq '.patterns[0].evidence = ["S-0012"]' "$tmp/good.json" >"$out"
rc=0; "$andon" retro apply S-0020 >/dev/null 2>"$tmp/err" || rc=$?
[ "$rc" = 1 ] && grep -q '別々の2件に満たない' "$tmp/err" || die "根拠1件の一覧を当てた（rc=$rc）: $(cat "$tmp/err")"
[ "$(issues)" = "$before" ] && [ ! -e "$k/issues/S-0020/library/retro-applied.json" ] || die "断ったのに kanban が変わった: $(issues)"
echo 'ok 15: 判定の無いパターン・根拠の足りないパターンは当てずに断る（kanban は変わらない）'

cp "$tmp/good.json" "$out"
# 案件の repo の clone（origin の既定の branch に tests/pr-title.sh と tests/links.sh だけがある）。apply は直す先の paths を
# 既定の branch で確かめ、無いパスの事実の行を直す課題の依頼書に載せる（トリアージの apply と同じ行）
g() { git -c user.name=t -c user.email=t@example.com "$@"; }
g init -q --bare -b main "$tmp/origin.git"
g clone -q "$tmp/origin.git" "$GHQ_ROOT/github.com/example/sample-site" 2>/dev/null
(cd "$GHQ_ROOT/github.com/example/sample-site" && mkdir -p tests && touch tests/pr-title.sh tests/links.sh && g add . && g commit -q -m はじめ && g push -q origin HEAD:main)
main=$(git -C "$tmp/origin.git" rev-parse main)
facts_head="apply が github.com/example/sample-site の既定の branch（${main:0:12}）で確かめた、依頼の文が名指すパス（着手の前に実物と照らす）:"
"$andon" retro apply S-0020 --dry-run >"$tmp/dry.json" || die "--dry-run が落ちた"
jq -e '[.issues[] | [.pattern, .who]] == [["p1", "worker"], ["p2", "person"], ["p4", "worker"], ["p5", "worker"], ["p6", "worker"]] and .dropped == [{pattern: "p3", reason: "外の障害で、繰り返しではない"}]' "$tmp/dry.json" >/dev/null \
  || die "--dry-run: $(jq -c . "$tmp/dry.json")"
dry_brief() { jq -r --arg p "$1" '.issues[] | select(.pattern == $p) | .brief' "$tmp/dry.json"; }
for x in p4:tests/names.sh p6:tests/lint.sh; do
  grep -qxF -- "$facts_head" <<<"$(dry_brief "${x%%:*}")" && grep -qxF -- "- 無い: ${x#*:}" <<<"$(dry_brief "${x%%:*}")" \
    || die "--dry-run: 無いパスを名指す直す課題 ${x%%:*} の依頼書に事実の行が無い: $(dry_brief "${x%%:*}")"
done
for x in p1 p5 p2; do # 名指すパスが在る直す課題と、オーナーの課題には、事実の行も確かめられなかった理由の行も足さない
  ! grep -qE -- '^apply (が|は)' <<<"$(dry_brief "$x")" || die "--dry-run: $x の依頼書に事実の行か理由の行を足した: $(dry_brief "$x")"
done
echo 'ok 振り返りが切る直す課題の依頼書（--dry-run）に、既定の branch に無いパスの事実の行が載る'
[ "$(issues)" = "$before" ] && [ ! -e "$k/issues/S-0020/library/retro-applied.json" ] || die "--dry-run が kanban に書いた"

# オーナーの課題に置いておく印を書くので、当てるのは Chief of Staff の端末だけ。ほかの端末は何も書かずに断る（ADR-0062 決めたこと 10）
kanban config set chief_of_staff=t50 >/dev/null
rc=0; HC_TERMINAL_ID=t9 "$andon" retro apply S-0020 >/dev/null 2>"$tmp/err" || rc=$?
[ "$rc" = 1 ] && grep -q '置いておく印を書くのは Chief of Staff の端末だけ' "$tmp/err" || die "Chief of Staff でない端末の apply を断らない（rc=$rc）: $(cat "$tmp/err")"
[ "$(issues)" = "$before" ] && [ ! -e "$k/issues/S-0020/library/retro-applied.json" ] || die "断ったのに kanban が変わった: $(issues)"
echo 'ok ADR-0062 決めたこと 10: オーナーの課題を足す apply は、Chief of Staff でない端末では何も書かずに断る'
HC_TERMINAL_ID=t50 "$andon" retro apply S-0020 >"$tmp/apply.out" 2>"$tmp/err" || die "当てられない: $(cat "$tmp/err")"
rec=$k/issues/S-0020/library/retro-applied.json
jq -e '.complete == true and ([.issues[] | [.pattern, .who]] == [["p1", "worker"], ["p2", "person"], ["p4", "worker"], ["p5", "worker"], ["p6", "worker"]]) and .dropped == [{pattern: "p3", reason: "外の障害で、繰り返しではない"}]' "$rec" >/dev/null \
  || die "記録: $(jq -c . "$rec")"
fix=$(jq -r '.issues[0].issue' "$rec") person=$(jq -r '.issues[1].issue' "$rec")
kanban show "$fix" --json >"$tmp/fix.json"
jq -e '.issue.parent == "S-0020" and .issue.repo == "github.com/example/sample-site" and .issue.title == "PR のタイトルに課題番号が入り、オーナーが直した" and (.issue.who // "") != "person"' "$tmp/fix.json" >/dev/null \
  || die "直す課題: $(jq -c .issue "$tmp/fix.json")"
brief=$(jq -r .brief "$tmp/fix.json")
for want in '解決すべき問題: PR のタイトルに課題番号が入り、オーナーが直した' '直す先: テスト・lint の段で足す' 'tests/pr-title.sh' '期待する効果: タイトルに課題番号が入った PR が CI で落ちる' \
  'リスク: 誤検知' '- S-0012: S-0012 のタイトル' '- h-a2: オーナーが打った文' "PR の本文に書いてよい根拠の PR: $pr/12" 'S-0020 の library/retro.json のパターン p1'; do
  grep -qF -- "$want" <<<"$brief" || die "直す課題の依頼書に「$want」が無い: $brief"
done
! grep -q 'またタイトルに番号が入っている' <<<"$brief" || die "依頼書にオーナーの文の本文が入った"
p4=$(jq -r '.issues[] | select(.pattern == "p4") | .issue' "$rec")
grep -qxF -- "$facts_head" "$k/issues/$p4/brief.md" && grep -qxF -- '- 無い: tests/names.sh' "$k/issues/$p4/brief.md" \
  || die "無いパスを名指す直す課題 $p4 の依頼書に事実の行が無い: $(cat "$k/issues/$p4/brief.md")"
! grep -qE -- '^apply (が|は)' <<<"$brief" || die "名指すパスが在る直す課題の依頼書に事実の行か理由の行を足した: $brief"
# 根拠の課題の下に、在る記録のパスを1行で書く（直す担当が日報や指摘を探し直さない）。無い記録のパスと本文は書かない
grep -qxF -- "  中身の置き場（本文は写さない）: $k/issues/S-0012/report.md" <<<"$brief" || die "依頼書の根拠に S-0012 の報告のパスが無い: $brief"
! grep -q '担当の報告の本文' <<<"$brief" || die "依頼書に報告の本文が入った"
grep -q '担当の報告の本文' "$k/issues/S-0012/report.md" || die "検査の前提: 報告の本文がファイルにある"
grep -q 'またタイトルに番号が入っている' "$CLAUDE_CONFIG_DIR/projects/-sample-site/c0c0c0c0-0000-4000-8000-000000000001.jsonl" || die "検査の前提: オーナーの文がログにある"
[ "$(kanban list --all --json | jq '[.[] | select(.parent == "S-0020")] | length')" = 5 ] || die "足した課題が5件でない: $(issues)"
# 足した順（課題の番号の順）が一覧の順と同じ（ADR-0039 決めたこと 3）
order=$(jq -r '[.issues[].issue] | join(" ")' "$rec")
[ "$order" = "$(jq -r '[.issues[].issue] | sort | join(" ")' "$rec")" ] || die "足した順が一覧の順でない: $order"
[ "$(kanban list --all --json | jq -r '[.[] | select(.parent == "S-0020") | .title] | join("|")')" = \
  "$(jq -r '[.patterns[] | select(.decision == "fix") | if .target.kind == "andon" then "Andon へ伝えるか: " + .summary else .summary end] | join("|")' "$tmp/good.json")" ] \
  || die "足した課題のタイトルの並びが一覧の順でない: $(kanban list --all --json | jq -c '[.[] | select(.parent == "S-0020") | [.id, .title]]')"
f2=$(jq -r '[.issues[] | select(.who == "worker") | .issue] | join("・")' "$rec")
grep -q "直す課題 4 件（$f2）・オーナーの課題 1 件（$person）・捨てた 1 件" "$tmp/apply.out" || die "当てた行: $(cat "$tmp/apply.out")"
! grep -q '上限' "$tmp/ok" "$tmp/apply.out" || die "上限の理由の行が出た: $(cat "$tmp/ok" "$tmp/apply.out")"
echo 'ok 16: fix ごとに直す課題が1件足され（fix 5 件なら 5 件、一覧の順に）、依頼書に要約・根拠・直す先・期待する効果・リスク。drop は理由つきで記録に残る'
# 委譲の無いプロジェクトでは、直す課題の履歴の最初の merge と依頼書の Settings は person（ADR-0075 受け入れ条件 6）
for w in $(jq -r '.issues[] | select(.who == "worker") | .issue' "$rec"); do
  first=$(jq -r --arg id "$w" 'select(.id == $id and (.change | has("merge"))) | .change.merge' "$k/log.jsonl" | sed -n 1p)
  [ "$first" = person ] && grep -qx -- '- Merge: person' "$k/issues/$w/brief.md" || die "委譲の無いプロジェクトで直す課題 $w の最初の merge か依頼書が person でない: $first"
done
echo 'ok ADR-0075 受け入れ条件 6: 委譲の無いプロジェクトでは、直す課題の merge は person'

kanban show "$person" --json >"$tmp/person.json"
jq -e '.issue.who == "person" and .issue.parent == "S-0020" and (.issue.repo // "") == "" and (.issue.title | startswith("Andon へ伝えるか: "))' "$tmp/person.json" >/dev/null \
  || die "オーナーの課題: $(jq -c .issue "$tmp/person.json")"
echo 'ok 17: Andon の repo を持たないプロジェクトでは、パッケージの直しはオーナーの課題（who=person）'
# 「Andon へ伝えるか」の課題は、決まった理由の印 later を持ち、andon waiting list で置いてある行（call が偽）になる（ADR-0062 受け入れ条件 13）
jq -e '.issue.later == "振り返りの直しの提案で、答えを待って止まる仕事が無い"' "$tmp/person.json" >/dev/null || die "オーナーの課題に印 later が無い: $(jq -c .issue "$tmp/person.json")"
"$andon" waiting list --json >"$tmp/waiting.json" || die "andon waiting list が落ちた"
jq -e --arg id "$person" '[.items[] | select(.id == $id)] | length == 1 and .[0].kind == "decision" and .[0].call == false and .[0].later == "振り返りの直しの提案で、答えを待って止まる仕事が無い"' "$tmp/waiting.json" >/dev/null \
  || die "「Andon へ伝えるか」の課題が置いてある行にならない: $(jq -c . "$tmp/waiting.json")"
echo 'ok ADR-0062 受け入れ条件 13: 「Andon へ伝えるか」の課題は印 later を持ち、andon waiting list で置いてある行になる'

# 当て済みの一覧は当て直さない
rc=0; "$andon" retro apply S-0020 >/dev/null 2>"$tmp/err" || rc=$?
[ "$rc" = 1 ] && grep -q '当て済み' "$tmp/err" && [ "$(kanban list --all --json | jq '[.[] | select(.parent == "S-0020")] | length')" = 5 ] \
  || die "当て直した（rc=$rc）: $(cat "$tmp/err")"
echo 'ok 当て済みの振り返りは当て直さない'

# ADR-0075 受け入れ条件 6（振り返りの直す課題も特別扱いせずラインの決まりでマージする。ADR-0028 決めたこと 15）: 委譲に merge があるプロジェクトでは、直す課題（担当の課題）の履歴の最初の merge と依頼書の Settings が auto。
# オーナーの課題は merge を持たないまま。同じ一覧を別の振り返り S-0021 に置き、委譲を持つ別のセルの repo を、この apply だけに渡す
dws=$tmp/ws-merge
mkdir -p "$dws/projects/sample-site"
git -C "$dws" init -q
printf 'owner = "owner@example.com"\n' >"$dws/andon.toml"
printf '{"version": 1, "project": {"title": "Sample site", "prefix": "S"}, "repos": [], "delegation": {"version": 1, "project": "sample-site", "preset": "work", "grants": []}}\n' >"$dws/projects/sample-site/project.json"
git -C "$dws" add -A
git -C "$dws" -c user.name=o -c user.email=owner@example.com commit -q -m project
yaml S-0021 'status: doing\nprofile: claude\nroutine: retro\nagent: t9\n'
jq '.retro = "S-0021"' "$tmp/good.json" >"$k/issues/S-0021/library/retro.json"
ANDON_WORKSPACE=$dws HC_TERMINAL_ID=t50 "$andon" retro apply S-0021 >/dev/null 2>"$tmp/err" || die "委譲のあるプロジェクトで当てられない: $(cat "$tmp/err")"
drec=$k/issues/S-0021/library/retro-applied.json
dw=$(jq -r '[.issues[] | select(.who == "worker") | .issue] | join(" ")' "$drec")
dp=$(jq -r '.issues[] | select(.who == "person") | .issue' "$drec")
[ "$(wc -w <<<"$dw")" = 4 ] && [ -n "$dp" ] || die "委譲の場面の課題を記録から辿れない: $(jq -c .issues "$drec")"
for w in $dw; do
  first=$(jq -r --arg id "$w" 'select(.id == $id and (.change | has("merge"))) | .change.merge' "$k/log.jsonl" | sed -n 1p)
  [ "$first" = auto ] || die "委譲に merge があるのに、直す課題 $w の履歴の最初の merge が auto でない: $first"
  grep -qx -- '- Merge: auto ★' "$k/issues/$w/brief.md" || die "直す課題 $w の依頼書の Settings が Merge: auto ★ でない: $(grep Merge "$k/issues/$w/brief.md")"
done
# 依頼書の Settings 欄は andon issue create と同じに既定から変えた行に ★ を付けるので、andon issue start --dry-run は欄を書き直さない。
# 起動の確かめを通すため、Chief of Staff（t50）がプロファイルを書き、セルの repo の repos に案件の repo を足し、その clone を置く
w1=$(sed -n 1p <<<"${dw// /$'\n'}")
HC_TERMINAL_ID=t50 kanban set "$w1" profile=claude >/dev/null
jq '.repos = ["github.com/example/sample-site"]' "$dws/projects/sample-site/project.json" >"$tmp/p.json" && cp "$tmp/p.json" "$dws/projects/sample-site/project.json"
git -C "$dws" -c user.name=o -c user.email=owner@example.com commit -qam repos
git init -q "$tmp/ghq/github.com/example/sample-site"
git -C "$tmp/ghq/github.com/example/sample-site" -c user.name=o -c user.email=owner@example.com commit -q --allow-empty -m はじめ
[ "$(kanban show "$w1" --json | jq -r .issue.repo)" = github.com/example/sample-site ] || die "直す課題 $w1 の repo が案件の repo でない: $(kanban show "$w1" --json | jq -c .issue)"
GHQ_ROOT=$tmp/ghq ANDON_WORKSPACE=$dws HC_TERMINAL_ID=t50 "$andon" issue start "$w1" --dry-run --json >"$tmp/dry" 2>"$tmp/err" || die "直す課題 $w1 の dry-run が落ちた: $(cat "$tmp/err")"
jq -e --rawfile b "$k/issues/$w1/brief.md" '.brief == $b and ([.checks[] | select(.name == "copy") | .detail] == ["依頼書の ## Settings の写しは予約キーと合っている"])' "$tmp/dry" >/dev/null \
  || die "start --dry-run が振り返りの直す課題の欄を書き直す: $(jq -c '{brief, checks: [.checks[] | select(.name == "copy")]}' "$tmp/dry")"
kanban show "$dp" --json | jq -e '.issue.who == "person" and (.issue | has("merge") | not)' >/dev/null || die "オーナーの課題 $dp の merge が変わった: $(kanban show "$dp" --json | jq -c .issue)"
echo 'ok ADR-0075 受け入れ条件 6: 委譲に merge があるプロジェクトでは、直す課題の merge は auto で、オーナーの課題は merge を持たない'

# 20: ルーチンの例は kanban の形式に通り、毎日撃たれ、手で撃て、paused で止まる（振り返りはルーチンが足す課題。ADR-0028 決めたこと 1）
ex=$here/package/skills/retro/assets/retro.yaml
grep -qE '^schedule: "[0-9]+ [0-9]+ \* \* \*"$' "$ex" || die "ルーチンの例が毎日でない: $(grep schedule "$ex")"
for paused in false true; do
  r=$tmp/routine-$paused
  mkdir -p "$r" && KANBAN_ROOT=$r kanban init --root "$r" --prefix R >/dev/null
  mkdir -p "$r/kanban/routines"
  cp "$ex" "$r/kanban/routines/retro.yaml"
  [ "$paused" = false ] || echo 'paused: true' >>"$r/kanban/routines/retro.yaml"
  KANBAN_ROOT=$r kanban lint >"$tmp/lint" 2>&1 || die "ルーチンの例が kanban lint に通らない: $(cat "$tmp/lint")"
  KANBAN_ROOT=$r kanban routine run retro >"$tmp/run" 2>&1 || die "kanban routine run retro が落ちた: $(cat "$tmp/run")"
  n=$(KANBAN_ROOT=$r kanban list --all --json | jq '[.[] | select(.routine == "retro")] | length')
  if [ "$paused" = false ]; then [ "$n" = 1 ] || die "手で撃って足されない: $(cat "$tmp/run")"
  else [ "$n" = 0 ] && grep -q 'paused' "$tmp/run" || die "paused なのに足された: $(cat "$tmp/run")"; fi
done
echo 'ok 20: ルーチンの例は kanban lint に通り、毎日撃たれ、手で撃つと routine: retro の課題が1件足され、paused で足されない'
