#!/usr/bin/env bash
# `andon issue show/report/review-request/ready/ask/start`。本物の kanban の CLI・一時の kanban と git・偽の gh・偽の hc で回す。
# start は bare な origin とその clone（GHQ_ROOT）に worktree を切り、偽の hc で起動し、finish で片付くまで。本物の hc・kanban には触らない。
# ANDON_EMIT_DIR があれば、command が書いた JSON をそこに写す（tests/schema.sh が schema に通す）。
set -euo pipefail
for c in git jq; do command -v "$c" >/dev/null || { echo "skip: $c が無い"; exit 0; }; done
tmp=$(mktemp -d)
trap 'chmod -R u+w "$tmp" 2>/dev/null; rm -rf "$tmp"' EXIT   # Go が落とす toolchain は読むだけで置かれる
# go の shim（mise）は道具を HOME の下から引く。HOME を一時に向ける前に go の実体を PATH の先に置き、一時の HOME に go を取り直させない
if goroot=$(cd "$(dirname "$0")/.." && { go env GOROOT || mise exec -- go env GOROOT; } 2>/dev/null); then PATH="$goroot/bin:$PATH"; fi
# helper の go build が本物の HOME の Go のキャッシュに書かないように、helper を読む前に一時の HOME とキャッシュへ向ける
export HOME="$tmp/home" XDG_CONFIG_HOME="$tmp/config" GOCACHE="$tmp/gocache" GOMODCACHE="$tmp/gomodcache" GOFLAGS="${GOFLAGS:+$GOFLAGS }-modcacherw"
mkdir -p "$HOME"
. "$(dirname "$0")/lib/andon.sh"
. "$(dirname "$0")/lib/kanban.sh"
src=$(cd "$(dirname "$0")/.." && pwd)   # この repo（起動の記録の検査がパッケージの置き場を写す元）
# helper が go build したなら、キャッシュは一時ディレクトリにある
if [ -z "${ANDON_BIN:-}" ] && [ -z "${KANBAN_BIN:-}" ]; then
  [ -n "$(ls -A "$tmp/gocache" 2>/dev/null)" ] || { echo "FAIL go のキャッシュが一時ディレクトリに無い" >&2; exit 1; }
  echo "ok   go build のキャッシュは一時ディレクトリ（$tmp/gocache）"
  [ ! -e "$HOME/.local/share/mise" ] || { echo "FAIL 一時の HOME に mise が道具を入れた: $(ls "$HOME/.local/share/mise/installs" 2>&1)" >&2; exit 1; }
  echo "ok   go の道具を一時の HOME に取り直さない"
fi
export GIT_CONFIG_GLOBAL="$tmp/gitconfig" GIT_CONFIG_NOSYSTEM=1
export GIT_AUTHOR_NAME=t GIT_AUTHOR_EMAIL=t@example.com GIT_COMMITTER_NAME=t GIT_COMMITTER_EMAIL=t@example.com
unset KANBAN_ROOT
mkdir -p "$HOME" "$tmp/demo" "$tmp/bin"
# 偽の gh: pr view <url> --json … -q … は欄 headRefOid を $tmp/prhead、欄 state を $tmp/prstate から答える（求めた欄のファイルが無ければ落ちる）。
# pr view は --json の欄と -q の式を並びに依らずに読み、求めた欄だけを切って返す（読みに欄を足しても偽の gh を直さない。元に無い欄は null）。
# 読みは、その読みが持つ欄で見分ける（ほかの欄は足してよい）。知っているのは、URL を -q で読み欄 headRefOid か state を求めるものと、
# --repo example/app を -q なしで読み欄 autoMergeRequest を求めるものだけ。
# issue comment <url> --body <本文> は $tmp/gh-issue に「comment <url>」の行、本文を $tmp/gh-body に足す（外へ出さない）。
# PR のファイル（api --paginate --slurp …/files）は $tmp/prfiles、差分（pr diff）は空（review: off の課題のレベルを決めるのに読む）
cat > "$tmp/bin/gh" <<EOF
#!/bin/sh
if [ "\$1 \$2" = "pr view" ]; then
  f= q= p=
  for a; do case \$p in --json) f=\$a ;; -q|--jq) q=\$a ;; esac; p=\$a; done
  case "\$4 \$5:,\$f,:\$q" in
    "--repo example/app:"*,autoMergeRequest,*:) k=reserve ;;   # finish が PR の予約を読む（無い）
    "--json "*,headRefOid,*:?*|"--json "*,state,*:?*) k=url ;;   # URL では -q で欄を読むだけ
    *) echo "\$1 \$2 \$3" >> "$tmp/gh-issue"; echo "unexpected gh \$*" >&2; exit 99 ;;   # 知らない読み（ほかの呼び出しと同じに控える）
  esac
  if [ \$k = reserve ]; then v='{"autoMergeRequest": null}'
  else
    case ",\$f," in *,headRefOid,*) h=\$(cat "$tmp/prhead") || exit 1 ;; esac
    case ",\$f," in *,state,*) s=\$(cat "$tmp/prstate") || exit 1 ;; esac
    v=\$(jq -n --arg h "\${h:-}" --arg s "\${s:-}" '{headRefOid: \$h, state: \$s}')
  fi
  o=\$(printf '%s\n' "\$v" | jq -c --arg f "\$f" '. as \$v | reduce (\$f | split(","))[] as \$k ({}; .[\$k] = \$v[\$k])') || exit 1
  if [ -n "\$q" ]; then printf '%s\n' "\$o" | jq -r "\$q"; else printf '%s\n' "\$o"; fi
  exit
fi
case "\$1 \$2 \$4 \$5" in
  "api --paginate "*) cat "$tmp/prfiles" ;;
  "pr diff --repo "*) ;;
  "issue comment --body "*) [ "\$4" = --body ] && [ \$# = 5 ] || { echo "unexpected gh \$*" >&2; exit 99; }
    echo "comment \$3" >> "$tmp/gh-issue"; printf '%s\n' "\$5" >> "$tmp/gh-body" ;;
  *) echo "\$1 \$2 \$3" >> "$tmp/gh-issue"; echo "unexpected gh \$*" >&2; exit 99 ;;
esac
EOF
chmod +x "$tmp/bin/gh"
export PATH="$tmp/bin:$PATH"
prfiles() { jq -n --arg p "$1" '[[{filename: $p, additions: 3, deletions: 0}]]' > "$tmp/prfiles"; }   # PR が変えたファイル
prfiles docs/a.md
# 場面は偽の gh（$tmp/bin/gh）とその答え（$tmp/prfiles・$tmp/prstate）を共有する。場面が gh を作り直すか答えを書き換えたまま終わると、
# 後ろに足した場面が前の場面の残りを踏んで、原因の分からない落ち方をする。そこで ok（場面の終わり）のたびに、初めの形（上の gh・
# prfiles が docs/a.md・prstate が無い）に戻っているかを照らし、戻っていなければ場面の名前で落とす。PR の head（$tmp/prhead）は場面ごとに書くので照らさない。
# gh を作り直すか答えを書き換えたまま次の ok へ渡す場面は、gh_scene <名前> で始め、gh_restore で終える。その間の ok は照らさない
cp "$tmp/bin/gh" "$tmp/gh0"; cp "$tmp/prfiles" "$tmp/prfiles0"
gh_open=   # 偽の gh を替えている場面の名前（gh_scene が書き、gh_restore が消す）
gh_scene() { [ -z "$gh_open" ] || die "場面「$gh_open」が gh_restore で終わる前に、場面「$1」を始めた"; gh_open=$1; }
gh_restore() { cp "$tmp/gh0" "$tmp/bin/gh"; cp "$tmp/prfiles0" "$tmp/prfiles"; rm -f "$tmp/prstate"; gh_open=; }
gh_left() { # 初めの形と違うものを 1 つずつ 1 行で出す
    cmp -s "$tmp/gh0" "$tmp/bin/gh" || echo "偽の gh（$tmp/bin/gh）が作り直されたまま"
    [ "$(command -v gh)" = "$tmp/bin/gh" ] || echo "PATH の前に別の gh がある: $(command -v gh)"
    cmp -s "$tmp/prfiles0" "$tmp/prfiles" || echo "prfiles: $(cat "$tmp/prfiles" 2>/dev/null || echo '無い')"
    if [ -e "$tmp/prstate" ]; then echo "prstate: $(cat "$tmp/prstate")"; fi
}
gh_settled() { # gh_settled <場面の名前>
    local left
    [ -z "$gh_open" ] || return 0
    left=$(gh_left)
    [ -z "$left" ] || die "場面「$1」が共有の偽の gh を初めの形に戻さずに終えた（後ろの場面が残りを踏む。ok の前に戻すか、次の場面へ渡すなら gh_scene で始めて gh_restore で終える）: $left"
}
# review: off の課題のレベルは repo の package/gate.json で決める（gate と同じ条件表。start の場面はあとで写しの置き場に向け直す）
export ANDON_HOME="$src/package"

pass=0
ok() { gh_settled "$1"; echo "ok   $1"; pass=$((pass + 1)); }
die() {
    echo "FAIL $1" >&2
    [ -z "${gh_open:-}" ] || echo "--- 偽の gh は、場面「$gh_open」が作り直したまま（gh_restore の前）" >&2
    exit 1
}
# expect_fail <理由に含む語> <command…>: 終了コード 1 で、stderr に語がある
expect_fail() {
    local want=$1; shift
    local rc=0; "$@" >"$tmp/out" 2>"$tmp/err" || rc=$?
    [ "$rc" = 1 ] && grep -q -- "$want" "$tmp/err" || { cat "$tmp/err" >&2; die "want rc 1 with '$want', got rc $rc: $*"; }
}
emit() { [ -z "${ANDON_EMIT_DIR:-}" ] || cp "$1" "$ANDON_EMIT_DIR/$2"; }
# 反論の段を通した報告（gate がレビューを求める課題の1回目の review-request は、報告の ## Report に「反論:」の行を求める）
rq=$'## Report\n反論: 自分で。疑い 0 件。'
# 照らし（gh_left）が当たる場合があることを、場面の前に変種ごとに見る（当たらない照らしは何も見ずに通る）。変種ごとに 1 か所だけ壊して
# 照らしが 1 行出すこと、gh_restore で戻せば何も出さないことを見る
path0=$PATH; missed=; kept=
for v in script noscript prfiles noprfiles prstate path; do
    case $v in
        script) echo '# 場面が足した口' >> "$tmp/bin/gh" ;;
        noscript) rm "$tmp/bin/gh" ;;
        prfiles) prfiles model/issue-map.txt ;;
        noprfiles) rm "$tmp/prfiles" ;;
        prstate) echo MERGED > "$tmp/prstate" ;;
        path) mkdir -p "$tmp/shadow"; cp "$tmp/bin/gh" "$tmp/shadow/gh"; PATH="$tmp/shadow:$PATH" ;;
    esac
    [ -n "$(gh_left)" ] || missed="$missed $v"
    PATH=$path0; gh_restore
    [ -z "$(gh_left)" ] || kept="$kept $v"
done
rm -rf "$tmp/shadow"
[ -z "$missed" ] || die "照らしが変種（場面が偽の gh を替えたまま終える形）を見ない:$missed"
[ -z "$kept" ] || die "gh_restore が変種を初めの形に戻さない:$kept"
ok '照らしは、偽の gh の台本が替わる・消える・答え（prfiles・prstate）が替わる・別の gh が前に置かれる、のどれでも場面の名前で落とし、gh_restore で戻る'

# 担当の worktree
git init -q "$tmp/wt"
commit() { echo "$1" > "$tmp/wt/f"; git -C "$tmp/wt" add f; git -C "$tmp/wt" commit -qm "$1"; git -C "$tmp/wt" rev-parse HEAD; }
c1=$(commit one)
echo "$c1" > "$tmp/prhead"

cd "$tmp/demo"
kanban init --prefix T >/dev/null
export KANBAN_ROOT=$PWD
kanban config set chief_of_staff=t5 >/dev/null
as() { HC_TERMINAL_ID=$1 "${@:2}"; }   # kanban の by を選ぶ（t5 が Chief of Staff、t7 が担当）
# kanban review は報告の無いレビュアーの課題を断るので、レビュアーの課題を返す前に報告を書く（端末, 課題）
rev_report() { as "$1" kanban report "$2" <<<"Commit: $2" >/dev/null; }
id=$(as t5 kanban add 'andon issue を足す' --profile claude)
expect_fail "$id は todo（andon issue submit は doing の課題にだけ打てる" "$andon" issue submit "$id"
ok 'ready: 定義（process/states/issue.yaml）に無い移り方（todo から ready）は断る（ADR-0017 受け入れ条件 11）'
as t5 kanban set "$id" status=doing review=on must_fix=major "worktree=$tmp/wt" repo=github.com/example/app >/dev/null
lib=kanban/issues/$id/library
pr=https://github.com/example/app/pull/7
export HC_TERMINAL_ID=t7

# report
expect_fail 'Markdown' "$andon" issue report "$id" --pr "$pr" </dev/null
ok 'report: 人用の報告が無ければ止まる'
expect_fail 'commit・review_request' "$andon" issue report "$id" --data '{"commit":"x"}' <<<'## Report'
expect_fail '--data が読めない' "$andon" issue report "$id" --data '{"title":"x"}' <<<'## Report'
expect_fail 'next は' "$andon" issue report "$id" --data '{"next":[{"to":"human","text":"x"}]}' <<<'## Report'
[ ! -e "$lib/report.json" ] || die 'report.json が書かれた'
ok 'report: --data の知らないキー・command のキー・知らない宛先は書く前に止まる'
expect_fail 'estimate は' "$andon" issue report "$id" --data '{"estimate":{"size":"中","reason":"x"}}' <<<'## Report'
[ ! -e "$lib/report.json" ] || die 'report.json が書かれた'
ok 'report: estimate の段が small・medium・large でなければ書く前に止まる'
expect_fail 'plan' "$andon" issue report "$id" --data '{"plan":[{"id":"p1","text":"x"}]}' <<<'## Report'
[ ! -e "$lib/report.json" ] || die 'report.json が書かれた'
ok 'report: plan[] に done が無ければ書く前に止まる'
"$andon" issue report "$id" --pr "$pr" --data '{"estimate":{"size":"large","reason":"直す所が3つの package にまたがる"},"plan":[{"id":"p1","text":"schema に足す。終了条件: tests/schema.sh が通る","done":true},{"id":"p2","text":"引き継ぐ。終了条件: tests/andon-issue.sh が通る","done":false}],"next":[{"to":"chief-of-staff","text":"マージ後に片付ける"}],"remember":["x"]}' <<<'## Report' >/dev/null
jq -e --arg c "$c1" --arg pr "$pr" '.commit == $c and .pr == $pr and .estimate.size == "large" and .next[0].to == "chief-of-staff" and (has("review_request") | not)' "$lib/report.json" >/dev/null
grep -q '## Report' "kanban/issues/$id/report.md"
emit "$lib/report.json" report-1.json
ok 'report: commit は HEAD、pr と --data を書き、kanban に報告する'
"$andon" issue report "$id" <<<'## Report' >"$tmp/out"
jq -e --arg pr "$pr" '.pr == $pr and .estimate.size == "large" and ([.plan[] | select(.done)] | length) == 1 and .next[0].to == "chief-of-staff" and .remember == ["x"]' "$lib/report.json" >/dev/null \
  || die "--data を省いた打ち直しで前のキーが消えた: $(jq -c . "$lib/report.json")"
grep -q '^前の report.json から引き継いだキー: pr・estimate・plan・next・remember（' "$tmp/out" || die "引き継いだキーを出さない: $(cat "$tmp/out")"
ok 'report: --pr と --data を省くと、前の report.json のキーを全部引き継ぎ、引き継いだキーを1行で出す（ADR-0014 決めたこと 11 の 3・ADR-0017 決めたこと 10）'
"$andon" issue report "$id" --data '{"plan":[{"id":"p1","text":"schema に足す","done":true},{"id":"p2","text":"引き継ぐ","done":true}]}' <<<'## Report' >/dev/null
jq -e '([.plan[] | select(.done)] | length) == 2 and .estimate.size == "large" and .next[0].to == "chief-of-staff"' "$lib/report.json" >/dev/null
ok 'report: --data の plan は前の plan を置き換え、渡していない next は引き継ぐ（進み具合は done の数）'
"$andon" issue report "$id" --data '{"next":[],"remember":[]}' <<<'## Report' >/dev/null
"$andon" issue report "$id" <<<'## Report' >/dev/null
jq -e '(has("next") | not) and (has("remember") | not) and .estimate.size == "large"' "$lib/report.json" >/dev/null \
  || die "空の配列で取り下げたキーが打ち直しで戻った: $(jq -c . "$lib/report.json")"
ok 'report: --data の空の配列で next・remember を取り下げ、次の打ち直しでも戻らない'

# review-request（1 回目）
"$andon" issue review-request "$id" <<<"$rq" >/dev/null
jq -e --arg c "$c1" '.review_request == {round: 1, limit: 2, commit: $c, previous: null, reviewer: "codex-review", extra: false}' "$lib/report.json" >/dev/null
head -2 "kanban/issues/$id/report.md" | grep -q "^1 回目／上限 2。commit $c1"
emit "$lib/report.json" report-review-request.json
ok 'review-request: 1 回目・前回 null・reviewer は実装と別ブランド・人用の行を先頭に'
cp "$lib/report.json" "$tmp/rr1.json"
"$andon" issue report "$id" --data '{"remember":["推敲した"]}' <<<$'## Report\n推敲した' >/dev/null
jq -e --slurpfile was "$tmp/rr1.json" '.review_request == $was[0].review_request and .remember == ["推敲した"]' "$lib/report.json" >/dev/null || die "HEAD が同じ報告の打ち直しで review_request が消えた: $(jq -c .review_request "$lib/report.json")"
ok 'report: HEAD が前の report.json の commit と同じなら、打ち直しても review_request を引き継ぐ'

# ready の負: レビューが無い
expect_fail 'レビューが missing' "$andon" issue submit "$id"
ok 'ready: レビューが無ければ止まる'

# レビュアー（Chief of Staff が足す）。commit c1 を見た
rev=$(as t5 kanban add "$id のレビュー" --parent "$id" --profile codex-review)
mkdir -p "kanban/issues/$rev/library"
jq -n --arg c "$c1" '{commit: $c, findings: [{severity: "minor", file: "f", line: 1}]}' > "kanban/issues/$rev/library/findings.json"
rev_report t5 "$rev"; as t5 kanban review "$rev" >/dev/null

# HEAD を進める（直した）。report.json の commit は古い
c2=$(commit two)
expect_fail 'report.json の commit' "$andon" issue submit "$id"
ok 'ready: report.json の commit が HEAD と違えば止まる（HEAD 不一致）'
"$andon" issue report "$id" <<<'## Report' >/dev/null
jq -e --arg c "$c2" '.commit == $c and (has("review_request") | not)' "$lib/report.json" >/dev/null || die "HEAD が進んだのに review_request を引き継いだ: $(jq -c .review_request "$lib/report.json")"
ok 'report: HEAD が前の report.json の commit と違えば、review_request を引き継がない'
expect_fail 'PR の head' "$andon" issue submit "$id"
ok 'ready: PR の head が HEAD と違えば止まる（push 前）'
echo "$c2" > "$tmp/prhead"
expect_fail 'レビューが stale' "$andon" issue submit "$id"
ok 'ready: レビューが古い commit を見ていれば止まる（stale）'

# review-request（2 回目）: 前回は c1
"$andon" issue review-request "$id" <<<'## Report' >/dev/null
jq -e --arg c "$c2" --arg p "$c1" '.review_request | .round == 2 and .commit == $c and .previous == $p and .extra == false' "$lib/report.json" >/dev/null
ok 'review-request: 2 回目・previous は前のレビューの commit'

# 担当が自分で足した子課題は数えない
fake=$(kanban add "$id の自作レビュー" --parent "$id" --profile codex-review)
mkdir -p "kanban/issues/$fake/library"
jq -n --arg c "$c2" '{commit: $c, findings: []}' > "kanban/issues/$fake/library/findings.json"
kanban report "$fake" <<<"Commit: $fake" >/dev/null; kanban review "$fake" >/dev/null
expect_fail 'レビューが stale' "$andon" issue submit "$id"
ok 'ready: Chief of Staff が足していないレビューは数えない'

# 形の壊れた findings.json は missing
rev2=$(as t5 kanban add "$id のレビュー 2" --parent "$id" --profile codex-review)
mkdir -p "kanban/issues/$rev2/library"
jq -n --arg c "$c2" '{commit: $c, findings: [{severity: "Major", file: "f", line: 1}]}' > "kanban/issues/$rev2/library/findings.json"
rev_report t5 "$rev2"; as t5 kanban review "$rev2" >/dev/null
expect_fail 'findings.json が無い・形が違う' "$andon" issue submit "$id"
ok 'ready: findings.json の形が違えば missing'
jq -n --arg c "$c2" '{commit: $c, findings: [{severity: "minor", file: "f", line: 2}]}' > "kanban/issues/$rev2/library/findings.json"

# HEAD のレビューがもうあれば頼まない
expect_fail 'レビューはもうある' "$andon" issue review-request "$id" <<<'## Report'
ok 'review-request: HEAD のレビューがあれば頼まない'

# 結果を残さずに返したレビュアーの課題があっても、次の依頼の回は被らない（id <id>-rN が空いている）。
# 動いている（todo・doing）レビュアーの課題があると review-request は断るので、返した形にする。足したのは Chief of Staff でない端末で、
# 照合には数えない（後続の show・ready が rev2 を読む）が、回の id は使えない
c3=$(commit three)
echo "$c3" > "$tmp/prhead"
dead=$(as t7 kanban add "$id のレビュー（結果なし）" --parent "$id" --profile codex-review --round 5)
as t9 kanban start "$dead" >/dev/null
rev_report t9 "$dead"; as t9 kanban review "$dead" >/dev/null
"$andon" issue report "$id" <<<'## Report' >/dev/null
"$andon" issue review-request "$id" <<<'## Report' >/dev/null
jq -e --arg p "$c2" '.review_request | .round == 6 and .previous == $p' "$lib/report.json" >/dev/null
ok 'review-request: 結果の無いレビュアーの課題の次の回になる（previous は結果のある回のまま）'
# 後続の検査は c2 の状態で続ける
git -C "$tmp/wt" reset -q --hard "$c2"
echo "$c2" > "$tmp/prhead"
"$andon" issue report "$id" <<<'## Report' >/dev/null

# report.json の形が壊れていれば止まる
cp "$lib/report.json" "$tmp/good"
jq '. + {"x_unknown": 1}' "$tmp/good" > "$lib/report.json"
expect_fail 'report.json の形が違う' "$andon" issue submit "$id"
jq '.commit = "abc"' "$tmp/good" > "$lib/report.json"
expect_fail 'report.json の形が違う' "$andon" issue submit "$id"
jq 'del(.pr)' "$tmp/good" > "$lib/report.json"
expect_fail 'pr が無い' "$andon" issue submit "$id"
ok 'ready: report.json の知らないキー・壊れた commit・pr 無しで止まる'
# 報告の課題（deliverable: report を Chief of Staff が書いた）で pr が無ければ、断って kanban review で返すと案内し、--pr を案内しない
# （ADR-0066 決めたこと 8・受け入れ条件 6）。担当が書いた report は PR の課題として --pr を案内し、外れた理由を添える
as t5 kanban set "$id" deliverable=report >/dev/null
expect_fail "deliverable: report の課題で PR が無いときは kanban review $id で返す" "$andon" issue submit "$id"
if grep -q -- '--pr' "$tmp/err"; then die "PR の無い報告の課題の ready が --pr を案内した: $(cat "$tmp/err")"; fi
as t7 kanban set "$id" deliverable=report >/dev/null
expect_fail 'deliverable: report を書いたのが Chief of Staff でない' "$andon" issue submit "$id"
grep -q -- '--pr' "$tmp/err" || die "照合が外れた report の ready が --pr を案内しない: $(cat "$tmp/err")"
as t5 kanban set "$id" deliverable=pr >/dev/null
ok 'ready: 報告の課題で pr が無ければ kanban review で返すと案内し（--pr を出さない）、担当が書いた report は PR の課題として --pr を案内する'
cp "$tmp/good" "$lib/report.json"

# show
"$andon" issue show "$id" > "$tmp/show"
jq -e --arg rev "$rev2" --arg c "$c2" '.settings == {review: "on", must_fix: "major", reviewer: "codex-review", review_rounds: "2", merge: "person", deliverable: "pr"}
  and .review == {state: "current", issue: $rev, commit: $c, must_fix_open: 0, waived: 0} and .report.commit == $c' "$tmp/show" >/dev/null
jq .settings "$tmp/show" > "$tmp/settings.json"; emit "$tmp/settings.json" issue-keys.json
ok 'show: 予約キー（既定で埋める）・report.json・レビューの照合'

# ready の正。pr のある報告の課題は PR の課題と同じ確かめを通る（ADR-0066 決めたこと 3・受け入れ条件 6）
as t5 kanban set "$id" deliverable=report >/dev/null
"$andon" issue submit "$id" >/dev/null
[ "$(kanban show "$id" --json | jq -r .issue.status)" = review ] || die 'pr のある報告の課題を ready が review にしない'
as t5 kanban set "$id" deliverable=pr >/dev/null
ok 'ready: HEAD ＝ report.json ＝ PR の head ＝ レビューの commit で review にする（pr のある報告の課題も同じ）'

# review: off なら照合しない。review が無ければ止まる
id2=$(as t5 kanban add 'レビュー無し' --profile codex)
as t5 kanban set "$id2" status=doing review=off "worktree=$tmp/wt" repo=github.com/example/app >/dev/null
"$andon" issue report "$id2" --pr "$pr" <<<'## Report' >/dev/null
expect_fail 'review が off で、差分はレベル A。gate はレビューを求めないので頼めない' "$andon" issue review-request "$id2" <<<'## Report'
# 受け取られていない問い（open・answered）があれば、ready は断って doing のまま（finish と kanban done と同じ確かめ）
kanban ask "$id2" 'どちらか' >/dev/null
expect_fail "受け取られていない問いがあるので review にしない: $id2#1（open）" "$andon" issue submit "$id2"
kanban answer "$id2#1" A >/dev/null
expect_fail "$id2#1（answered）" "$andon" issue submit "$id2"
[ "$(kanban show "$id2" --json | jq -r .issue.status)" = doing ] || die 'ready: 問いで断ったのに status が変わった'
kanban received "$id2#1" >/dev/null
ok 'ready: 受け取られていない問いがあれば断り、課題は doing のまま'
"$andon" issue submit "$id2" >/dev/null
ok 'ready: review: off で差分がレベル A ならレビューを照合しない。問いを受け取ったあとは通る。review-request は断る'

# review: off で始めたコードの課題でも、差分がレベル B・C なら gate はレビューを求める。ready は review に入る前に断り、
# review-request は Chief of Staff が review を書き直すのを待たずに受ける（review の値は off のまま）
id6=$(as t5 kanban add 'review: off のコードの課題' --profile claude)
as t5 kanban set "$id6" status=doing review=off must_fix=major "worktree=$tmp/wt" repo=github.com/example/app >/dev/null
"$andon" issue report "$id6" --pr "$pr" <<<'## Report' >/dev/null
prfiles internal/issue/start_test.go
expect_fail 'review は off だが、差分がレベル B（実行面 internal/issue/start_test.go' "$andon" issue submit "$id6"
[ "$(kanban show "$id6" --json | jq -r .issue.status)" = doing ] || die 'ready: review: off で差分がレベル B なのに review にした'
# 根拠の出来事: 依頼書にレビューの行が無い review: off の課題で、反論の段を通らずに1回目を頼む。報告に「反論:」の行が無ければ断り、
# report.json も報告も書かない。行の雛形のまま（件数が数字でない）・## Report の節の外の行も、段を通した行と読まない。
# この worktree は origin/HEAD を持たず、手元の差分を数えられないので、線（ADR-0088 決めたこと 2・3）によらず段を求める道で断る
# （線で分ける道は go test ./internal/issue/ の TestReviewRequestRebuttalByLines が見る）
cp "kanban/issues/$id6/library/report.json" "$tmp/report6.json"; cp "kanban/issues/$id6/report.md" "$tmp/report6.md"
# 4字下げのコードブロックの中の行と、行をまたぐ HTML の注釈の中の行も、画面に出ないので数えない
for md in '## Report' $'## Report\n反論: <自分で>。疑い N 件' $'## Report\n直した。\n## Remember\n反論: 自分で。疑い 0 件。' \
    $'## Report\n\n    反論: 自分で。疑い 0 件。' $'## Report\n<!--\n反論: 自分で。疑い 0 件。\n-->'; do
    expect_fail '1回目のレビューは反論の段（worker skill §4）を通してから頼む' "$andon" issue review-request "$id6" <<<"$md"
    [ "$(grep -c . "$tmp/err")" = 1 ] || die "review-request: 反論の行が無いときの理由が1行でない: $(cat "$tmp/err")"
    cmp -s "$tmp/report6.json" "kanban/issues/$id6/library/report.json" || die '反論の行が無いのに report.json を書いた'
    cmp -s "$tmp/report6.md" "kanban/issues/$id6/report.md" || die '反論の行が無いのに報告を書いた'
done
# stdin を省いたとき（前の報告を使う）も同じに見る
expect_fail '反論の段（worker skill §4）を通してから頼む' "$andon" issue review-request "$id6" </dev/null
"$andon" issue report "$id6" <<<"$rq" >/dev/null
"$andon" issue review-request "$id6" </dev/null >/dev/null || die 'review-request: review: off で差分がレベル B で、前の報告に反論の行があるのに断った'
jq -e --arg c "$(git -C "$tmp/wt" rev-parse HEAD)" '.review_request.round == 1 and .review_request.commit == $c' "kanban/issues/$id6/library/report.json" >/dev/null || die 'review-request: review_request を書いていない'
grep -q 'review は off だが、差分がレベル B' "kanban/issues/$id6/report.md" || die 'review-request: レビュー依頼の行に review: off で頼んだ理由が無い'
[ "$(kanban show "$id6" --json | jq -r .issue.review)" = off ] || die 'review-request: review の値を書き換えた'
prfiles model/issue-map.txt
expect_fail '差分がレベル C' "$andon" issue submit "$id6"
prfiles docs/a.md
as t5 kanban done "$id6" >/dev/null
ok 'review: off でも差分がレベル B・C なら、ready はレビューを求めて断り、review-request は反論の段の行が無い1回目を断り、行があれば受ける（review は off のまま）'
# 検証の地図を持つ repo の1回目の review-request は、報告に「検証の道:」の行を求めない（ADR-0080 決めたこと 10、ADR-0078 決めたこと 4）。反論の段の行は
# 今までどおり求める（この worktree も origin/HEAD を持たず、数えられない道で求める）。地図は別の worktree の commit に置く（ほかの場面の worktree は地図の無い repo のまま）。PR の head は場面の間だけ
# 地図の worktree の HEAD にし、終わりに戻す
wm=$tmp/wt-map; prhead0=$(cat "$tmp/prhead")
git init -q "$wm" && mkdir -p "$wm/.claude/skills/verify-andon/features"
printf '# 地図\n' > "$wm/.claude/skills/verify-andon/features/README.md"
printf '# x\n\n## 細かい機能\n\n- `xx-one` 一つ目。\n' > "$wm/.claude/skills/verify-andon/features/x.md"
git -C "$wm" add -A && git -C "$wm" commit -qm map || die '地図の worktree を作れない'
git -C "$wm" rev-parse HEAD > "$tmp/prhead"
idm=$(as t5 kanban add '検証の地図を持つ repo の課題' --profile claude)
as t5 kanban set "$idm" status=doing review=on must_fix=major "worktree=$wm" repo=github.com/example/app >/dev/null
"$andon" issue report "$idm" --pr "$pr" <<<$'## Report\n直した。' >/dev/null
cp "kanban/issues/$idm/library/report.json" "$tmp/reportm.json"; cp "kanban/issues/$idm/report.md" "$tmp/reportm.md"
# 反論の行の無い報告は、地図を持つ repo でも今までどおり断り、何も書かない
expect_fail '1回目のレビューは反論の段（worker skill §4）を通してから頼む' "$andon" issue review-request "$idm" </dev/null
[ "$(grep -c . "$tmp/err")" = 1 ] || die "review-request: 地図を持つ repo で反論の行が無いときの理由が1行でない: $(cat "$tmp/err")"
cmp -s "$tmp/reportm.json" "kanban/issues/$idm/library/report.json" || die '地図を持つ repo で反論の行が無いのに report.json を書いた'
cmp -s "$tmp/reportm.md" "kanban/issues/$idm/report.md" || die '地図を持つ repo で反論の行が無いのに報告を書いた'
# 反論の行があり、検証の道の行が無い報告は、終了コード 0 で通って1回目を頼む
rc=0; "$andon" issue review-request "$idm" <<<"$rq" >"$tmp/out" 2>"$tmp/err" || rc=$?
[ "$rc" = 0 ] || die "review-request: 地図を持つ repo で、検証の道の行が無い1回目を断った（rc $rc）: $(cat "$tmp/err")"
jq -e '.review_request.round == 1' "kanban/issues/$idm/library/report.json" >/dev/null || die 'review-request: 地図を持つ repo の1回目の review_request の回が 1 でない'
grep -q '^反論: 自分で。疑い 0 件。' "kanban/issues/$idm/report.md" || die 'review-request: 頼んだ報告に反論の行が無い'
if grep -q '検証の道' "kanban/issues/$idm/report.md"; then die 'review-request: 検証の道の行の無い報告で頼んだのに、報告に検証の道の語がある'; fi
echo "$prhead0" > "$tmp/prhead"
as t5 kanban done "$idm" >/dev/null
ok 'review-request: 検証の地図を持つ repo の1回目は、検証の道の行が無くても終了コード 0 で通り、反論の行が無ければ今までどおり書かずに断る'
# 前の回のレビューに critical・major が返ったあとの頼み直しは、直した指摘ごとに同じ照合を通る変種を当ててから頼む（worker skill §4 の 4）。
# 根拠の出来事: 指摘の入力だけを塞いで頼み直し、同じ照合の別の入力が次の回でまた major になる周回が重なった。報告の ## Report に
# 前の回のレビューの課題を名指す「変種:」の行（直した数と当てた変種の数は数字）が無ければ、report.json も報告も書かずに断る
id7=$(as t5 kanban add '前の回に major が返った課題' --profile claude)
as t5 kanban set "$id7" status=doing review=on must_fix=major "worktree=$tmp/wt" repo=github.com/example/app >/dev/null
"$andon" issue report "$id7" --pr "$pr" <<<'## Report' >/dev/null
"$andon" issue review-request "$id7" <<<"$rq" >/dev/null
r7=$(as t5 kanban add "$id7 のレビュー（1 回目）" --parent "$id7" --profile codex-review)
mkdir -p "kanban/issues/$r7/library"
jq -n --arg c "$(git -C "$tmp/wt" rev-parse HEAD)" '{commit: $c, findings: [{severity: "major", file: "f", line: 1}]}' > "kanban/issues/$r7/library/findings.json"
as t9 kanban start "$r7" >/dev/null; rev_report t9 "$r7"; as t9 kanban review "$r7" >/dev/null
# 変種ごとに、前の回のレビューが見た commit（今の HEAD）の木で落ちる記録を撮ってから直す（worker skill §4 の 4）
# （変種は別の入力なので、記録ごとに command を変える。同じ command の記録は1つしか数えない）。変種の検査は、直す前の木で落ち、
# 直したあとの木（ファイル f が seven になる commit）で通る grep にする（false は直しても通らないので、変種の証拠にならない）
"$andon" issue record "$id7" --expect fail -- grep -qx seven f >/dev/null 2>&1 || die 'record: 前の回の木で変種の記録を撮れない'
"$andon" issue record "$id7" --expect fail -- grep -q seven f >/dev/null 2>&1 || die 'record: 前の回の木で2つ目の変種の記録を撮れない'
c7=$(commit seven)
echo "$c7" > "$tmp/prhead"
"$andon" issue report "$id7" <<<"$rq" >/dev/null
cp "kanban/issues/$id7/library/report.json" "$tmp/report7.json"; cp "kanban/issues/$id7/report.md" "$tmp/report7.md"
# 行が無い・雛形のまま・前の回でない課題を名指す・節の外・コードフェンスの中。stdin を省いたとき（前の報告を使う）も同じに見る
for md in "$rq" $'## Report\n変種: <前の回のレビューの課題> の指摘のうち直した N 件。当てた変種 V 件' \
    $'## Report\n変種: T-0000 の指摘のうち直した 1 件。当てた変種 2 件。' \
    $'## Report\n直した。\n## Remember\n変種: '"$r7"' の指摘のうち直した 1 件。当てた変種 2 件。' \
    $'## Report\n```\n変種: '"$r7"' の指摘のうち直した 1 件。当てた変種 2 件。\n```' ''; do
    if [ -n "$md" ]; then
        expect_fail "前の回のレビュー $r7 に critical・major が返った" "$andon" issue review-request "$id7" <<<"$md"
    else
        expect_fail "前の回のレビュー $r7 に critical・major が返った" "$andon" issue review-request "$id7" </dev/null
    fi
    [ "$(grep -c . "$tmp/err")" = 1 ] || die "review-request: 変種の行が無いときの理由が1行でない: $(cat "$tmp/err")"
    cmp -s "$tmp/report7.json" "kanban/issues/$id7/library/report.json" || die '変種の行が無いのに report.json を書いた'
    cmp -s "$tmp/report7.md" "kanban/issues/$id7/report.md" || die '変種の行が無いのに報告を書いた'
done
# 当てた変種が直した指摘の数に届かない行も断る
expect_fail "当てた変種（1 件）が、$r7 の指摘のうち直した数（2 件）より少ない" "$andon" issue review-request "$id7" <<<$'## Report\n変種: '"$r7"' の指摘のうち直した 2 件。当てた変種 1 件。'
cmp -s "$tmp/report7.json" "kanban/issues/$id7/library/report.json" || die '変種が足りないのに report.json を書いた'
# 変種の行が記録を指さない（直しの形に寄せた変種を検査の名前だけで並べた根拠の出来事）・直したあとの木で撮った記録を指す行も断る
expect_fail "当てた変種（2 件）のうち、$r7 が見た commit " "$andon" issue review-request "$id7" <<<$'## Report\n変種: '"$r7"' の指摘のうち直した 1 件。当てた変種 2 件（TestA・TestB）、うち落ちて直した 1 件。'
grep -qF '落ちた記録は 0 件（行が記録を指していない）' "$tmp/err" || die "review-request: 記録を指さない変種の行を断る理由が違う: $(cat "$tmp/err")"
cmp -s "$tmp/report7.json" "kanban/issues/$id7/library/report.json" || die '変種の記録が無いのに report.json を書いた'
"$andon" issue record "$id7" --expect fail -- false >/dev/null 2>&1 || die 'record: 直したあとの木で記録を撮れない'
expect_fail "記録 3 は commit ${c7:0:12} で撮った" "$andon" issue review-request "$id7" <<<$'## Report\n変種: '"$r7"' の指摘のうち直した 1 件。当てた変種 1 件（記録 3）。'
cmp -s "$tmp/report7.json" "kanban/issues/$id7/library/report.json" || die '直したあとの木の記録で report.json を書いた'
# 前の回の木で落ちた記録だけでは足りない。同じ command を今の HEAD で通した記録が無ければ断る（false のように何でも落ちる記録を数えない）
expect_fail "記録 1 と同じ command を今の HEAD ${c7:0:12} の木" "$andon" issue review-request "$id7" <<<$'## Report\n変種: '"$r7"' の指摘のうち直した 1 件。当てた変種 2 件（記録 1・2）。'
cmp -s "$tmp/report7.json" "kanban/issues/$id7/library/report.json" || die '今の HEAD で通した記録が無いのに report.json を書いた'
"$andon" issue record "$id7" -- grep -qx seven f >/dev/null 2>&1 || die 'record: 今の HEAD で変種の検査が通らない'
"$andon" issue record "$id7" -- grep -q seven f >/dev/null 2>&1 || die 'record: 今の HEAD で2つ目の変種の検査が通らない'
"$andon" issue report "$id7" <<<"$rq"$'\n変種: '"$r7"' の指摘のうち直した 1 件。当てた変種 2 件（記録 1・2。TestA・TestB）、うち落ちて直した 1 件。' >/dev/null
"$andon" issue review-request "$id7" </dev/null >/dev/null || die "review-request: 前の回 $r7 を名指す変種の行があるのに断った"
jq -e --arg c "$c7" '.review_request.round == 2 and .review_request.commit == $c' "kanban/issues/$id7/library/report.json" >/dev/null || die 'review-request: 変種の行があるのに review_request を書いていない'
# 前の回に critical・major が無い頼み直し（minor だけ）は、行を求めない
r7b=$(as t5 kanban add "$id7 のレビュー（2 回目）" --parent "$id7" --profile codex-review)
mkdir -p "kanban/issues/$r7b/library"
jq -n --arg c "$c7" '{commit: $c, findings: [{severity: "minor", file: "f", line: 2}]}' > "kanban/issues/$r7b/library/findings.json"
as t9 kanban start "$r7b" >/dev/null; rev_report t9 "$r7b"; as t9 kanban review "$r7b" >/dev/null
c7b=$(commit seven-b)
echo "$c7b" > "$tmp/prhead"
"$andon" issue review-request "$id7" <<<'## Report' >/dev/null || die 'review-request: 前の回が minor だけなのに変種の行を求めた'
jq -e '.review_request.round == 3' "kanban/issues/$id7/library/report.json" >/dev/null || die 'review-request: 前の回が minor だけの頼み直しで回が 3 にならない'
as t5 kanban done "$id7" >/dev/null
ok 'review-request: 前の回に critical・major が返ったあとは、前の回のレビューの課題を名指す「変種:」の行（直した数以上の変種）が無ければ書かずに断り、行があれば頼む。前の回が minor だけなら求めない'
# ready は前の head についての gate の問いを数えずに review にするが、越えるのはその問いだけ。ready が問いを確かめてから
# kanban review を打つまでの間に kanban ask で足された問いがあれば、review にせず doing のまま残す。
# 間に問いを足すのは、kanban review の手前で kanban ask を打つ包み（PATH の先頭の kanban）で写す
id5=$(as t5 kanban add '前の head の gate の問いと、あとから足された問い' --profile codex)
as t5 kanban set "$id5" status=doing review=off "worktree=$tmp/wt" repo=github.com/example/app >/dev/null
"$andon" issue report "$id5" --pr "$pr" <<<'## Report' >/dev/null
HC_TERMINAL_ID=dispatcher kanban ask "$id5" 'マージするか' --kind line >/dev/null
mkdir -p "kanban/issues/$id5/library/questions"
# 事実の行は 2026-11-20 までの語で書いた古い問いの形（読む側は古い語も受ける。ADR-0040 決めたこと 7）
jq -n --arg r "ゲートの記録 $PWD/kanban/issues/$id5/library/gate/0000000000000000000000000000000000000001.json" \
    '{kind: "line", question: "マージするか", facts: [$r], options: [{label: "オーナーが PR を読んでマージする", pick: true}, {label: "担当に直させる"}], from: "gate"}' \
    > "kanban/issues/$id5/library/questions/1.json"
mkdir -p "$tmp/late-bin"
cat > "$tmp/late-bin/kanban" <<EOF
#!/bin/sh
[ "\$1" = review ] && "$kanban" ask "\$2" 'あとから足された問い' >/dev/null
exec "$kanban" "\$@"
EOF
chmod +x "$tmp/late-bin/kanban"
rc=0; PATH="$tmp/late-bin:$PATH" "$andon" issue submit "$id5" >"$tmp/out" 2>"$tmp/err" || rc=$?
[ "$rc" = 1 ] && grep -q "$id5#2 (open)" "$tmp/err" || { cat "$tmp/err" >&2; die "ready: 確かめのあとに足された問いを越えた（rc $rc）"; }
grep -q "$id5#1" "$tmp/err" && die 'ready: 前の head の gate の問いで断った'
[ "$(kanban show "$id5" --json | jq -r .issue.status)" = doing ] || die 'ready: 確かめのあとに足された問いがあるのに review にした'
ok 'ready: 前の head の gate の問いだけを越え、確かめのあとに足された問いがあれば review にせず doing のまま'
kanban answer "$id5#2" A >/dev/null; kanban received "$id5#2" >/dev/null
"$andon" issue submit "$id5" >/dev/null
[ "$(kanban show "$id5" --json | jq -r .issue.status)" = review ] || die 'ready: 前の head の gate の問いだけが残るのに review にしない'
jq -se --arg t "$id5" '[.[] | select(.id == $t and .change.status == "review")] | last | .change.forced == [1]' kanban/log.jsonl >/dev/null ||
    die 'ready: 越えた前の head の gate の問いの番号を log.jsonl に残していない'
ok 'ready: 足された問いを受け取ったあとは、前の head の gate の問いだけを越えて review にし、越えた番号を log に残す'
# ADR-0083 受け入れ条件 6・7（決めたこと 7）: submit は gate の問いを head に依らず数えない。今の head の gate の問いが open のまま残る
# 作業中の課題でも、dispatcher を回さずに通って review になり、越えた番号を log.jsonl の forced に残す。担当の問いは今までどおり数えて断る
id6=$(as t5 kanban add '今の head の gate の問い' --profile codex)
as t5 kanban set "$id6" status=doing review=off "worktree=$tmp/wt" repo=github.com/example/app >/dev/null
"$andon" issue report "$id6" --pr "$pr" <<<'## Report' >/dev/null
h6=$(git -C "$tmp/wt" rev-parse HEAD)
[ "$(cat "$tmp/prhead")" = "$h6" ] || die "前提: PR の head が今の HEAD でない: $(cat "$tmp/prhead") / $h6"
HC_TERMINAL_ID=dispatcher kanban ask "$id6" 'マージするか' --kind line >/dev/null
mkdir -p "kanban/issues/$id6/library/questions"
jq -n --arg r "gate の記録 $PWD/kanban/issues/$id6/library/gate/$h6.json" \
    '{kind: "line", question: "マージするか", facts: [$r], options: [{label: "オーナーが PR を読んでマージする", pick: true}, {label: "担当に直させる"}], from: "gate"}' \
    > "kanban/issues/$id6/library/questions/1.json"
as t7 kanban ask "$id6" '担当の問い' >/dev/null
jq -n '{kind: "users", question: "担当の問い", options: [{label: "A", pick: true}, {label: "B"}], from: "issue"}' > "kanban/issues/$id6/library/questions/2.json"
expect_fail "受け取られていない問いがあるので review にしない: $id6#2（open）。答えを受けて問いを received にしてから打ち直す" "$andon" issue submit "$id6"
! grep -q "$id6#1" "$tmp/err" || die "submit: 今の head の gate の問いを数えた: $(cat "$tmp/err")"
[ "$(kanban show "$id6" --json | jq -r .issue.status)" = doing ] || die 'submit: 担当の問いが開いているのに review にした'
ok 'ADR-0083 受け入れ条件 7: 担当の問いが open なら、今の head の gate の問いがあっても submit は理由の1行を出して断る'
kanban answer "$id6#2" A >/dev/null; as t7 kanban received "$id6#2" >/dev/null
"$andon" issue submit "$id6" >"$tmp/out" 2>"$tmp/err" || { cat "$tmp/err" >&2; die 'submit: 今の head の gate の問いだけが残るのに断った'; }
[ "$(kanban show "$id6" --json | jq -r .issue.status)" = review ] || die 'submit: 今の head の gate の問いだけが残るのに review にしない'
jq -se --arg t "$id6" '[.[] | select(.id == $t and .change.status == "review")] | last | .change.forced == [1]' kanban/log.jsonl >/dev/null ||
    die "submit: 越えた今の head の gate の問いの番号を log.jsonl に残していない: $(grep "$id6" kanban/log.jsonl | tail -1)"
grep -qF "$id6#1 は gate が今の head（${h6:0:12}）について出した問いだが、gate の問いは数えない" "$tmp/out" || die "submit: 今の head の gate の問いを数えないことを出さない: $(cat "$tmp/out")"
[ "$(kanban questions --json | jq -r --arg t "$id6" '.[] | select(.id == $t and .n == 1) | .status')" = open ] || die 'submit: gate の問いを閉じた（閉じるのは dispatcher）'
ok 'ADR-0083 受け入れ条件 6: 今の head の gate の問いが open のまま残る作業中の課題でも、submit は通って review にし、越えた番号を log.jsonl の forced に残す'
expect_fail "$id2 は review（andon issue review-request は doing の課題にだけ打てる" "$andon" issue review-request "$id2" <<<'## Report'
[ "$(kanban show "$id2" --json | jq -r .issue.status)" = review ] || die '断ったのに status が変わった'
ok 'review-request: review の課題には打てない（定義に無い移り方）'
id3=$(as t5 kanban add 'Settings 無し')
as t5 kanban set "$id3" status=doing "worktree=$tmp/wt" repo=github.com/example/app review_rounds=1 >/dev/null
"$andon" issue report "$id3" --pr "$pr" <<<'## Report' >/dev/null
expect_fail 'review が on/off でない' "$andon" issue submit "$id3"
ok 'ready: issue.yaml の review が無ければ止まる'
as t5 kanban set "$id3" review=on >/dev/null
r3=$(as t5 kanban add "$id3 のレビュー" --parent "$id3" --profile codex-review)
mkdir -p "kanban/issues/$r3/library"; jq -n --arg c "$c1" '{commit: $c, findings: []}' > "kanban/issues/$r3/library/findings.json"
as t9 kanban start "$r3" >/dev/null; rev_report t9 "$r3"; as t9 kanban review "$r3" >/dev/null
"$andon" issue review-request "$id3" <<<'## Report' >/dev/null
jq -e '.review_request | .round == 2 and .limit == 1 and .extra == true' "kanban/issues/$id3/library/report.json" >/dev/null
head -2 "kanban/issues/$id3/report.md" | grep -q '（追加）'
ok 'review-request: 上限を超えた回は extra'

# その commit を見ているレビュアーの課題がまだ動いている（todo・doing）間は、同じ commit で頼み直さない（回だけが進み、dispatcher は二重に起動しないので捨てる）
id4=$(as t5 kanban add '同じ commit の頼み直し')
as t5 kanban set "$id4" status=doing review=on "worktree=$tmp/wt" repo=github.com/example/app >/dev/null
"$andon" issue report "$id4" --pr "$pr" <<<'## Report' >/dev/null
"$andon" issue review-request "$id4" <<<"$rq" >/dev/null
head4=$(git -C "$tmp/wt" rev-parse HEAD)
r4=$(as t5 kanban add "$id4 のレビュー（1 回目）" --parent "$id4" --profile codex-review --round 1 --brief - <<<"対象: worktree \`x\`（detached）。commit $head4。差分は gh pr diff。")
cp "kanban/issues/$id4/report.md" "$tmp/report4.md"
expect_fail "commit ${head4:0:12} のレビューはもう頼んである（$r4 が todo）" "$andon" issue review-request "$id4" <<<'## Report'
as t9 kanban start "$r4" >/dev/null
expect_fail "もう頼んである（$r4 が doing）" "$andon" issue review-request "$id4" <<<'## Report'
jq -e '.review_request.round == 1' "kanban/issues/$id4/library/report.json" >/dev/null || die '断ったのに回が進んだ'
cmp -s "$tmp/report4.md" "kanban/issues/$id4/report.md" || die '断ったのに報告が書き直された'
ok 'review-request: その commit のレビュアーの課題が todo・doing の間は「もう頼んである」と断り、回も報告も変えない'
# 別の commit でも、レビュアーが動いている間は頼み直さない（レビュアーは 1 人ずつ。ADR-0032 決めたこと 8）
c4=$(commit four)
echo "$c4" > "$tmp/prhead"
cp "kanban/issues/$id4/library/report.json" "$tmp/report4.json"
expect_fail "レビュアー $r4 がまだ動いている（doing。commit ${head4:0:12} を見ている）" "$andon" issue review-request "$id4" <<<'## Report'
cmp -s "$tmp/report4.json" "kanban/issues/$id4/library/report.json" || die '断ったのに report.json が書き直された'
cmp -s "$tmp/report4.md" "kanban/issues/$id4/report.md" || die '断ったのに報告が書き直された'
ok 'review-request: 古い commit のレビュアーの課題が動いている間は、新しい commit でも断り、report.json も報告も変えない'
# レビュアーが結果を残さずに返したあとの頼み直しは、新しい commit で今までどおり次の回になる
rev_report t9 "$r4"; as t9 kanban review "$r4" >/dev/null
"$andon" issue review-request "$id4" <<<'## Report' >/dev/null
jq -e --arg c "$c4" '.review_request | .round == 2 and .commit == $c' "kanban/issues/$id4/library/report.json" >/dev/null
ok 'review-request: レビュアーが返したあと（結果なし）の頼み直しは断らない'
# 後続の検査は c2 の状態で続ける
git -C "$tmp/wt" reset -q --hard "$head4"
echo "$head4" > "$tmp/prhead"

# ask
q='{"kind":"users","question":"既定を変えるか","facts":["docs/design.md §1.10"],"options":[{"label":"変える","pick":true},{"label":"変えない"}],"remaining":1,"from":"issue"}'
asked=$("$andon" issue ask "$id" - <<<"$q")
grep -q "$id#1" <<<"$asked"
jq -e '.kind == "users" and .options[0].pick == true' "$lib/questions/1.json" >/dev/null
kanban show "$id" --json | jq -e '.questions[0] | .kind == "users" and (.text | contains("推奨案: 変える")) and (.text | contains("あと 1 問"))' >/dev/null
emit "$lib/questions/1.json" question.json
ok 'ask: 問いを kanban に置き、JSON を library/questions/<n>.json に'
"$andon" issue ask "$id" - <<<"$(jq -c '.kind = "line"' <<<"$q")" >/dev/null
kanban show "$id" --json | jq -e '.questions[1].kind == "line"' >/dev/null
jq -e '.kind == "line"' "$lib/questions/2.json" >/dev/null
ok 'ask: kind line も kanban に kind を付ける（`kanban ask --kind line`）'
for bad in '.options[1].pick = true' '.options = [.options[0]]' '.question = "a\nb"' '. + {"x": 1}' '.kind = "other"'; do
    expect_fail '問いの JSON の形が違う' "$andon" issue ask "$id" - <<<"$(jq -c "$bad" <<<"$q")"
done
[ "$(kanban show "$id" --json | jq '.questions | length')" = 2 ]
ok 'ask: 形の違う問いは kanban に書く前に止まる'

# ask --new: オーナーの課題と問いを 1 回で置く（ADR-0057 決めたこと 7。受け入れ条件 7・8・9）。Chief of Staff（t5）が打つ
count() { kanban list --all --json | jq length; }
nq=$(jq -nc '{kind: "promise", question: "外のメンテナーに約束の日を伝えるか", facts: ["T-0001（andon issue を足す）", "docs/a.md"],
  reason: "約束は外に出ると戻せない", options: [{label: "伝える", pick: true}, {label: "伝えない"}], from: "chief-of-staff"}')
n0=$(count)
out=$(as t5 "$andon" issue ask --new --now - <<<"$nq")
own=${out%#*}
[[ "$out" == "$own#1" ]] || die "ask --new: 出力が <id>#<n> でない: $out"
[ "$(count)" = $((n0 + 1)) ] || die 'ask --new: 課題が 1 つ増えていない'
kanban show "$own" --json | jq -e '.issue | .who == "person" and .status == "todo" and .title == "外のメンテナーに約束の日を伝えるか（オーナーの判断待ち）" and (has("profile") | not)' >/dev/null
kanban show "$own" --json | jq -e '.questions | length == 1 and .[0].status == "open" and .[0].kind == "promise"' >/dev/null
jq -e --argjson q "$nq" '. == $q' "kanban/issues/$own/library/questions/1.json" >/dev/null || die 'ask --new: questions/1.json が渡した JSON でない'
grep -qx 'kind: promise' "kanban/issues/$own/brief.md" && grep -qx '推奨案: 伝える' "kanban/issues/$own/brief.md" \
  && grep -q '^出どころ: T-0001（andon issue を足す） / docs/a.md$' "kanban/issues/$own/brief.md" || die "ask --new: 依頼書に種類・推奨案・出どころが無い: $(cat "kanban/issues/$own/brief.md")"
"$andon" waiting list --json | jq -e --arg id "$own" '[.items[] | select(.id == $id)] | length == 1 and .[0].kind == "decision" and .[0].question == ($id + "#1") and .[0].answerable == true' >/dev/null \
  || die "ask --new: 判断の行に出ない: $("$andon" waiting list --json)"
ok 'ask --new: 課題を 1 つ足し、who: person・タイトル・依頼書（種類・推奨案）・開いた問い・questions/1.json を置き、andon waiting list の判断の行に答えられる形で出る（受け入れ条件 7）'
for bad in '.options = [.options[0]]|options が2つ未満' '.kind = "other"|kind が' '.kind = "scope"|scope の問いはオーナーの課題に置かない'; do
    expect_fail "${bad#*|}" as t5 "$andon" issue ask --new --now - <<<"$(jq -c "${bad%|*}" <<<"$nq")"
done
expect_fail '問いの JSON の形が違う' as t5 "$andon" issue ask --new --now - <<<'オーナーに聞きたいことがある'
[ "$(count)" = $((n0 + 1)) ] || die 'ask --new: 形の違う問いで課題が増えた'
ok 'ask --new: 選択肢が 1 つ・知らない種類・scope・JSON でない文は、終了コード 1 で課題を足さない（受け入れ条件 8）'
# 途中で落ちたあとの打ち直し: kanban add のあと who: person を書く前に止まった課題（同じタイトルで、who も問いも無い）は、
# 同じ command を打ち直すと足し直さずに続きから置く。でき上がった課題に同じ問いをもう一度渡すと、2 つ目を足さずに断る
hq=$(jq -c '.question = "途中で止まった判断"' <<<"$nq")
half=$(as t5 kanban add '途中で止まった判断（オーナーの判断待ち）')
n1=$(count)
out=$(as t5 "$andon" issue ask --new --now - <<<"$hq")
[[ "$out" == "$half#1" ]] || die "ask --new: 途中で止まった課題 $half に続きから置いていない: $out"
[ "$(count)" = "$n1" ] || die 'ask --new: 打ち直しで課題が増えた'
kanban show "$half" --json | jq -e '.issue.who == "person" and (.questions | length == 1 and .[0].status == "open")' >/dev/null
expect_fail "同じ問いのオーナーの課題 $half がもうある" as t5 "$andon" issue ask --new --now - <<<"$hq"
[ "$(count)" = "$n1" ] && [ "$(kanban show "$half" --json | jq '.questions | length')" = 1 ] || die 'ask --new: 同じ問いで課題か問いが増えた'
ok 'ask --new: who を書く前に止まった課題には打ち直しで続きから置き、でき上がった課題には同じ問いを足さない'
pre=$(as t5 kanban add '前の課題' --profile claude)
out=$(as t5 "$andon" issue ask --new --now --after "$pre" --parent "$id" - <<<"$(jq -c '.question = "前の課題のあとで go を出すか" | .kind = "line"' <<<"$nq")")
own2=${out%#*}
kanban show "$own2" --json | jq -e --arg pre "$pre" --arg p "$id" '(.issue | .status == "queued" and .after == [$pre] and .parent == $p and .who == "person") and .questions[0].status == "open"' >/dev/null \
  || die "ask --new --after: queued・after・parent・開いた問いでない: $(kanban show "$own2" --json)"
"$andon" waiting list --json | jq -e --arg id "$own2" '[.items[] | select(.id == $id)] | length == 0' >/dev/null || die 'ask --new --after: 前の課題が片付く前に andon waiting list に出た'
as t5 kanban done "$pre" >/dev/null
"$andon" waiting list --json | jq -e --arg id "$own2" '[.items[] | select(.id == $id)] | length == 1 and .[0].kind == "decision" and .[0].question == ($id + "#1")' >/dev/null \
  || die 'ask --new --after: 前の課題が片付いても判断の行に出ない'
ok 'ask --new --after --parent: queued で after と parent を持ち、問いを置き、前の課題が片付くまで andon waiting list に出ず、片付くと判断の行に出る（受け入れ条件 9）'
# ask --new は呼ぶか置いておくかを言い切らせる（ADR-0062 決めたこと 10。受け入れ条件 9）
lq=$(jq -c '.question = "置いておける判断"' <<<"$nq")
out=$(as t5 "$andon" issue ask --new --later '急がない。答えを待つ仕事が無い' --until 2099-12-31 - <<<"$lq")
own3=${out%#*}
kanban show "$own3" --json | jq -e '.issue | .who == "person" and .later == "急がない。答えを待つ仕事が無い" and .later_until == "2099-12-31"' >/dev/null \
  || die "ask --new --later --until: later と later_until を書いていない: $(kanban show "$own3" --json)"
"$andon" waiting list --json | jq -e --arg id "$own3" '[.items[] | select(.id == $id)] | length == 1 and .[0].call == false and .[0].later == "急がない。答えを待つ仕事が無い"' >/dev/null \
  || die "ask --new --later: andon waiting list で置いてある行（call が false）にならない: $("$andon" waiting list --json)"
"$andon" waiting list --json | jq -e --arg id "$own" '[.items[] | select(.id == $id)] | length == 1 and .[0].call == true' >/dev/null \
  || die 'ask --new --now: 呼んでいる行（call が true）にならない'
kanban show "$own" --json | jq -e '.issue | (has("later") or has("later_until")) | not' >/dev/null || die 'ask --new --now: 課題に印がある'
ok 'ask --new: Chief of Staff の --later --until は later と later_until を書いて置いてある行になり、--now は印を書かず呼ぶ行になる（ADR-0062 受け入れ条件 9）'
refuse() {
    local want=$1; shift
    local rc=0; "$@" >"$tmp/out" 2>"$tmp/err" || rc=$?
    [ "$rc" != 0 ] && grep -q -- "$want" "$tmp/err" || { cat "$tmp/err" >&2; die "want rc != 0 with '$want', got rc $rc: $*"; }
}
n2=$(count)
rq=$(jq -c '.question = "断られる判断"' <<<"$nq")
refuse '呼ぶか置いておくかを言い切る' as t5 "$andon" issue ask --new - <<<"$rq"
refuse '呼ぶか置いておくかを言い切る' as t5 "$andon" issue ask --new --now --later '急がない' - <<<"$rq"
refuse '--until は --later と一緒のときだけ' as t5 "$andon" issue ask --new --until 2099-12-31 - <<<"$rq"
refuse '--until の日付は YYYY-MM-DD' as t5 "$andon" issue ask --new --later '急がない' --until 2099-13-01 - <<<"$rq"
# 印 later を付けるのは Chief of Staff だけ（ADR-0062 決めたこと 17）
refuse '--later で印を書くのは Chief of Staff の端末だけ' as t7 "$andon" issue ask --new --later '急がない' - <<<"$rq"
refuse '--later の値が無い（--now が続いた）' as t5 "$andon" issue ask --new --later --now - <<<"$rq"
[ "$(count)" = "$n2" ] || die "ask --new: 断った打ち方で課題が増えた（$n2 → $(count)）"
kanban list --all --json | jq -e '[.[] | select(.title | startswith("断られる判断"))] | length == 0' >/dev/null || die 'ask --new: 断った問いの課題がある'
ok 'ask --new: 旗が無い・両方ある・--until だけ・日付の形が違う・Chief of Staff でない端末の --later・値の無い --later は、0 でない終了コードで課題を足さない（ADR-0062 受け入れ条件 9）'
# 打ち直しで旗が前の回と違えば、前の回の印を残さない（問いを置く前に落ちた --later --until の回を、--now か --later だけで打ち直す）
for again in '--now|' '--later|今は急がない'; do
    flag=${again%|*} val=${again#*|}
    tq=$(jq -c --arg f "$flag" '.question = ("旗を変えて打ち直す判断 " + $f)' <<<"$nq")
    th=$(as t5 kanban add "$(jq -r .question <<<"$tq")（オーナーの判断待ち）")
    as t5 kanban set "$th" later='前の回の理由' later_until=2099-12-31 >/dev/null
    if [ -n "$val" ]; then out=$(as t5 "$andon" issue ask --new "$flag" "$val" - <<<"$tq"); else out=$(as t5 "$andon" issue ask --new "$flag" - <<<"$tq"); fi
    [[ "$out" == "$th#1" ]] || die "ask --new $flag: 途中で止まった課題 $th に続きから置いていない: $out"
    want=$(jq -nc --arg v "$val" 'if $v == "" then {} else {later: $v} end')
    kanban show "$th" --json | jq -e --argjson w "$want" '.issue | {later, later_until} | with_entries(select(.value != null)) == $w' >/dev/null \
      || die "ask --new $flag: 打ち直しで前の回の印が残る: $(kanban show "$th" --json | jq -c '.issue')"
done
"$andon" waiting list --json | jq -e '[.items[] | select(.title | startswith("旗を変えて打ち直す判断 --now")) | .call] == [true]' >/dev/null \
  || die "ask --new --now の打ち直し: 呼ぶ行にならない: $("$andon" waiting list --json)"
ok 'ask --new: 前の回と旗の違う打ち直しは、前の回の later・later_until を消し、--now なら呼ぶ行になる'
# kanban ask のあと控えを書く前に落ちた --later --until の回（問いはあり、questions/1.json が無い）を --now で打ち直しても、
# 控えを書き直す道で前の回の印を消し、呼ぶ行になる
cq=$(jq -c '.question = "控えを書く前に落ちた判断"' <<<"$nq")
out=$(as t5 "$andon" issue ask --new --later '前の回の理由' --until 2099-12-31 - <<<"$cq")
ch=${out%#*}
rm "kanban/issues/$ch/library/questions/1.json"
out=$(as t5 "$andon" issue ask --new --now - <<<"$cq")
[[ "$out" == "$ch#1" ]] || die "ask --new --now: 控えの無い課題 $ch に続きから置いていない: $out"
[ -f "kanban/issues/$ch/library/questions/1.json" ] || die 'ask --new --now: 控えを書き直していない'
kanban show "$ch" --json | jq -e '.issue | (has("later") or has("later_until")) | not' >/dev/null \
  || die "ask --new --now: 控えを書き直す打ち直しで前の回の印が残る: $(kanban show "$ch" --json | jq -c '.issue')"
"$andon" waiting list --json | jq -e --arg id "$ch" '[.items[] | select(.id == $id) | .call] == [true]' >/dev/null \
  || die 'ask --new --now: 控えを書き直す打ち直しのあと、呼ぶ行にならない'
ok 'ask --new: 控えを書く前に落ちた回を旗を変えて打ち直すと、控えを書き直し、前の回の印を消して呼ぶ行になる'
pre2=$(as t5 kanban add '前の課題 2' --profile claude)
wq=$(as t5 kanban add '前を待つ担当の課題' --profile claude --after "$pre2")
[ "$(kanban show "$wq" --json | jq -r .issue.status)" = queued ] || die '担当の課題が queued で作られていない'
expect_fail "$wq は queued（queued の課題に問いを置けるのはオーナーの課題" "$andon" issue ask "$wq" - <<<"$q"
[ "$(kanban show "$wq" --json | jq '.questions | length')" = 0 ] || die 'queued の担当の課題に問いが置かれた'
as t5 kanban done "$pre2" >/dev/null
as t5 kanban done "$wq" >/dev/null
ok 'ask: queued の担当の課題には今までどおり問いを置かない（受け入れ条件 9）'

# andon task: オーナーの手作業を作る・束に行を足す・束を呼ぶ・行を済みにする（ADR-0074 決めたこと 11・12・13。受け入れ条件 11・12・13）。
# Chief of Staff は t5。作った課題は場面の終わりで kanban done する（後ろの場面の数を変えない）
task_ids=()
tw() { "$andon" waiting list --json; }
# 11: 束でない手作業は who: person・only_owner・決めたこと 12 の型の依頼書で、waiting の手作業の行に出る
out=$(as t5 "$andon" task create '実機で表示を確かめる' --only-owner '実機はオーナーの手元にだけある' --now --from 'PR 210（表示の直し）' \
    --key 'pr-210' --steps 'operate.md の「表示を確かめる」' --check '無し' --due '今週')
[[ "$out" =~ ^T-[0123456789]+$ ]] || die "task create: 出力が課題の id でない: $out"
tk=$out; task_ids+=("$tk")
kanban show "$tk" --json | jq -e '.issue | .who == "person" and .only_owner == "実機はオーナーの手元にだけある" and .title == "実機で表示を確かめる" and (has("later") or has("batch") | not)' >/dev/null \
  || die "task create: who・only_owner・タイトルでないか、印がある: $(kanban show "$tk" --json | jq -c .issue)"
want=$'してほしいこと: 実機で表示を確かめる\nオーナーにしかできない理由: 実機はオーナーの手元にだけある\n出どころ: PR 210（表示の直し）\n出どころの鍵: pr-210\n期限の目安: 今週\n手順の正: operate.md の「表示を確かめる」\n済んだかの確かめ: 無し\n済んだら Chief of Staff に言う。'
[ "$(cat "kanban/issues/$tk/brief.md")" = "$want" ] || die "task create: 依頼書が決めたこと 12 の型の順でない: $(cat "kanban/issues/$tk/brief.md")"
tw | jq -e --arg id "$tk" '[.items[] | select(.id == $id)] | length == 1 and .[0].kind == "task" and .[0].call == true and .[0].reason == "実機はオーナーの手元にだけある"' >/dev/null \
  || die "task create: waiting の手作業の行に出ない: $(tw | jq -c .items)"
ok 'task create: 束でない手作業は who: person と only_owner を持ち、依頼書が決めたこと 12 の型の順で、waiting list の kind が task の行に出る（受け入れ条件 11）'
n3=$(count)
# 形の誤りは使い方の誤り（終了コード 2）、端末の誤りは終了コード 1
refuse '呼ぶか置いておくかを言い切る: --now か --later' as t5 "$andon" task create '断られる手作業 1' --only-owner '理由'
refuse '呼び戻す日（YYYY-MM-DD）が要る' as t5 "$andon" task create '断られる手作業 2' --only-owner '理由' --later '急がない'
[ "$(wc -l < "$tmp/err")" = 1 ] || die "task create: 断る理由が 1 行でない: $(cat "$tmp/err")"
expect_fail '--later を打てるのは Chief of Staff の端末だけ' as t7 "$andon" task create '断られる手作業 3' --only-owner '理由' --later '急がない' --until 2099-12-31
expect_fail '--batch を打てるのは Chief of Staff の端末だけ' as t7 "$andon" task create '断られる手作業 4' --only-owner '理由' --batch rebuild
expect_fail '--later を打てるのは Chief of Staff の端末だけ' env -u HC_TERMINAL_ID "$andon" task create '断られる手作業 5' --only-owner '理由' --later '急がない' --until 2099-12-31
[ "$(wc -l < "$tmp/err")" = 1 ] || die "task create: 断る理由が 1 行でない: $(cat "$tmp/err")"
[ "$(count)" = "$n3" ] || die "task create: 断った打ち方で課題が増えた（$n3 → $(count)）"
kanban list --all --json | jq -e '[.[] | select(.title | startswith("断られる手作業") or startswith("まとめて行う手作業"))] | length == 0' >/dev/null || die 'task create: 断った打ち方の課題か束がある'
ok 'task create: 束でないのに --now も --later も無い・--later に --until が無い・Chief of Staff でない端末（端末の外も）の --later と --batch は、理由を 1 行出して断り、課題の数が変わらない（受け入れ条件 11）'
# 断る理由の照らしが当たる場合: 別の理由で断られた打ち方（--until だけ）は、--later の理由の文で照らすと落ちる
rc=0; as t5 "$andon" task create '断られる手作業 6' --only-owner '理由' --until 2099-12-31 >"$tmp/out" 2>"$tmp/err" || rc=$?
[ "$rc" != 0 ] && grep -q -- '--until は --later と一緒のときだけ' "$tmp/err" || die "task create: --until だけが断られない: $(cat "$tmp/err")"
if grep -q -- '呼び戻す日（YYYY-MM-DD）が要る' "$tmp/err"; then die '断る理由の照らしが、別の理由の断りにも当たる'; fi
ok 'task create: 断る理由の照らしは、別の理由（--until だけ）の断りに当たらない'
# 12: 違う鍵で 2 回 → 束は 1 本・番号の付いた行 2 行・waiting の手作業の行は 1 つ増えて置いてある。同じ鍵では行が増えない
w0=$(tw | jq '[.items[] | select(.kind == "task")] | length')
r1=$(as t5 "$andon" task create 'Herdr App の部品を置き直して、待ちのパネルを見る' --only-owner '手元の画面はオーナーにだけ見える' --batch rebuild --see \
    --from 'PR 220（パネル）' --key pr-220 --steps 'operate.md の「新しいバージョンに置き直す」' --check '無し' --due '次の作り直し')
b1=${r1%#*}; task_ids+=("$b1")
[[ "$r1" == "$b1#1" ]] || die "task create --batch: 出力が <束>#1 でない: $r1"
r2=$(as t5 "$andon" task create 'Stream Deck のボタンを押して確かめる' --only-owner 'Stream Deck はオーナーの手元にだけある' --batch rebuild --key pr-221)
[[ "$r2" == "$b1#2" ]] || die "task create --batch: 2 行目が同じ束の行 2 でない: $r2"
[ "$(kanban list --all --json | jq '[.[] | select(.batch == "rebuild")] | length')" = 1 ] || die 'task create --batch: batch が rebuild の課題が 1 本でない'
kanban show "$b1" --json | jq -e '.issue | .who == "person" and .batch == "rebuild" and (.only_owner | length > 0) and .later == "セルを作り直したあとにまとめて行う"' >/dev/null \
  || die "task create --batch: 束の印が違う: $(kanban show "$b1" --json | jq -c .issue)"
grep -q '^1\. \[見る\] Herdr App の部品を置き直して、待ちのパネルを見る$' "kanban/issues/$b1/brief.md" && grep -q '^2\. \[する\] Stream Deck のボタンを押して確かめる$' "kanban/issues/$b1/brief.md" \
  || die "task create --batch: 依頼書に番号の付いた行が 2 行無い: $(cat "kanban/issues/$b1/brief.md")"
tw | jq -e --arg id "$b1" --argjson w0 "$w0" '([.items[] | select(.kind == "task")] | length == $w0 + 1) and ([.items[] | select(.id == $id)] | length == 1 and .[0].call == false)' >/dev/null \
  || die "task create --batch: waiting の手作業の行が 1 つ増えて置いてある、になっていない: $(tw | jq -c .items)"
r3=$(as t5 "$andon" task create 'Stream Deck のボタンを押す（言い直し）' --only-owner 'x' --batch rebuild --key pr-221 2>"$tmp/err")
[[ "$r3" == "$b1#2" ]] || die "task create --batch: 同じ鍵で別の行を足した: $r3"
grep -q '同じ出どころの鍵の行' "$tmp/err" || die "task create --batch: 同じ鍵のときの 1 行が無い: $(cat "$tmp/err")"
[ "$(grep -c '"event":"add"' "kanban/issues/$b1/library/batch.jsonl")" = 2 ] || die 'task create --batch: 同じ鍵で記録に行が増えた'
ok 'task create --batch: 違う鍵で 2 回打つと束は 1 本で依頼書に番号の付いた行が 2 行、waiting の手作業の行は 1 つ増えて置いてある。同じ鍵ではもう 1 回打っても行が増えない（受け入れ条件 12）'
# 13: call --carry 2 → 元の束は呼ぶ行で行 1 だけ、新しい束が行 2 を元の日時のまま持つ。そのあとの行は新しい束に足す。close 1 で元の束の開いた行が無い
at2=$(jq -r 'select(.event == "add" and .n == 2) | .at' "kanban/issues/$b1/library/batch.jsonl")
out=$(as t5 "$andon" task call "$b1" --carry 2)
b2=$(kanban list --all --json | jq -r --arg b "$b1" '[.[] | select(.batch == "rebuild" and .id != $b)] | .[0].id')
task_ids+=("$b2")
[[ "$out" == *"$b1 を呼んだ。持ち越した先: $b2"* ]] || die "task call: 出力が違う: $out"
kanban show "$b1" --json | jq -e '.issue | (has("later") or has("later_until")) | not' >/dev/null || die 'task call: 元の束に置いておく印が残る'
tw | jq -e --arg a "$b1" --arg b "$b2" '([.items[] | select(.id == $a) | .call] == [true]) and ([.items[] | select(.id == $b) | .call] == [false])' >/dev/null \
  || die "task call: 元の束が呼ぶ行・新しい束が置いてある行でない: $(tw | jq -c .items)"
grep -q '^1\. ' "kanban/issues/$b1/brief.md" && ! grep -q '^2\. ' "kanban/issues/$b1/brief.md" || die "task call: 元の束の依頼書が行 1 だけでない: $(cat "kanban/issues/$b1/brief.md")"
jq -se --arg at "$at2" --arg from "$b1#2" 'length == 1 and .[0].n == 1 and .[0].key == "pr-221" and .[0].at == $at and .[0].carried_from == $from' "kanban/issues/$b2/library/batch.jsonl" >/dev/null \
  || die "task call: 新しい束が行 2 を元の日時と鍵のまま持たない: $(cat "kanban/issues/$b2/library/batch.jsonl")"
r4=$(as t5 "$andon" task create 'plugin を置き直す' --only-owner 'x' --batch rebuild --key pr-230)
[[ "$r4" == "$b2#2" ]] || die "task create --batch: 呼んだあとの行が新しい束に足されない: $r4"
out=$("$andon" task close "$b1" 1)
[[ "$out" == '残りの行: 0' ]] || die "task close: 残りの行の数が違う: $out"
grep -q '^開いている行:$' "kanban/issues/$b1/brief.md" && grep -q '^無し$' <<<"$(grep -A1 '^開いている行:$' "kanban/issues/$b1/brief.md")" \
  || die "task close: 元の束の依頼書に開いている行が残る: $(cat "kanban/issues/$b1/brief.md")"
jq -se '[.[].event] == ["add", "add", "carry", "close"]' "kanban/issues/$b1/library/batch.jsonl" >/dev/null \
  || die "task close: 元の束の記録に足した・持ち越した・済んだの 3 種の行が無い: $(cat "kanban/issues/$b1/library/batch.jsonl")"
emit "kanban/issues/$b1/library/batch.jsonl" batch.jsonl
expect_fail 'task call を打てるのは Chief of Staff の端末だけ' as t7 "$andon" task call "$b2"
kanban show "$b2" --json | jq -e '.issue.later == "セルを作り直したあとにまとめて行う"' >/dev/null || die 'task call: Chief of Staff でない端末で印が外れた'
ok 'task call --carry 2: 元の束は呼ぶ行で行 1 だけ、新しい置いてある束が行 2 を元の日時のまま持ち、そのあとの行は新しい束に足る。close 1 で元の束の依頼書に開いた行が無く、記録に足した・持ち越した・済んだが残る。Chief of Staff でない端末の call は断る（受け入れ条件 13）'
for t in "${task_ids[@]}"; do as t5 kanban done "$t" >/dev/null; done

# 候補・範囲の問い・調べる課題の ready（ADR-0006 決めたこと 2・3・4・7。受け入れ条件 2）。worktree は別に切る
git init -q "$tmp/wt2"
commit2() { echo "$1" > "$tmp/wt2/f"; git -C "$tmp/wt2" add f; git -C "$tmp/wt2" commit -qm "$1"; git -C "$tmp/wt2" rev-parse HEAD; }
s1=$(commit2 one)
field0() { kanban show "$1" --json | jq -r --arg k "$2" '.issue[$k] // ""'; }
# 直す課題が範囲で止まる: candidates → ask（scope）→ stop-check は通す
fx=$(as t5 kanban add '誤字を1つ直す' --profile claude)
as t5 kanban set "$fx" review=off must_fix=major "worktree=$tmp/wt2" repo=github.com/example/app >/dev/null
kanban start "$fx" >/dev/null
lfx=kanban/issues/$fx/library
cands='{"candidates":[{"id":"c1","text":"docs/a.md:4 「依頼所」→「依頼書」","file":"docs/a.md","line":4,"in_scope":true},{"id":"c2","text":"README の段を書き直す","in_scope":false}]}'
for bad in '.candidates[1].id = "c1"|重なっている' 'del(.candidates[0].in_scope)|in_scope が無い' '.candidates[0] += {"tier": "A"}|知らないキー' \
           '.candidates[0].text = "a\nb"|2行以上' '.candidates[0].file = "/etc/x"|相対パス' '.candidates[0].line = 0|line が' '.candidates[0].id = "x1"|c1, c2' \
           '. + {"commit": "'"$s1"'"}|commit は書かない' 'del(.candidates)|candidates が無い'; do
    expect_fail "${bad#*|}" "$andon" issue candidates "$fx" - <<<"$(jq -c "${bad%|*}" <<<"$cands")"
    [ "$(wc -l < "$tmp/err")" = 1 ] || die "candidates: 理由が1行でない: $(cat "$tmp/err")"
done
[ ! -e "$lfx/candidates.json" ] || die 'candidates: 形の違う一覧を書いた'
ok 'candidates: 形が違えば書かずに終了コード 1 と理由1行（id の重複・in_scope 無し・知らないキー・commit を書く）'
cout=$("$andon" issue candidates "$fx" - <<<"$cands")
grep -q '候補 2 件、範囲の中 1 件' <<<"$cout"
jq -e --arg c "$s1" '.commit == $c and (.candidates | length) == 2 and .candidates[0].file == "docs/a.md" and .candidates[1].in_scope == false and (.candidates[1] | has("file") or has("line") | not)' "$lfx/candidates.json" >/dev/null
emit "$lfx/candidates.json" candidates.json
printf '%s' "$cands" > "$tmp/cands.json"; "$andon" issue candidates "$fx" "$tmp/cands.json" >/dev/null
ok 'candidates: 形を確かめて library/candidates.json に書く（commit は HEAD。ファイルからも）'
expect_fail '形が違う' "$andon" issue candidates "$fx" - <<<'{"candidates":[{"id":"c1","text":"x","in_scope":true},{"id":"c1","text":"y","in_scope":true}]}'
jq -e '(.candidates | length) == 2 and .candidates[1].id == "c2"' "$lfx/candidates.json" >/dev/null || die 'candidates: 形の違う一覧で前の一覧を壊した'
ok 'candidates: 形が違えば前の candidates.json はそのまま'
sq=$(jq -nc --arg f "$lfx/candidates.json" '{kind: "scope", question: "誤字は1つではなく2つ。どれを直すか", facts: [$f, "依頼書: 誤字を1つ直す"],
  options: [{label: "c1 と c2 を全部この PR で", pick: true}, {label: "c1 だけ。c2 は別の課題"}], from: "issue"}')
asked=$("$andon" issue ask "$fx" - <<<"$sq")
grep -q "$fx#1" <<<"$asked"
kanban show "$fx" --json | jq -e '.questions[0] | .kind == "scope" and .status == "open" and (.text | contains("（scope）"))' >/dev/null
jq -e '.kind == "scope"' "$lfx/questions/1.json" >/dev/null
emit "$lfx/questions/1.json" question-scope.json
ok 'ask: kind scope を受けて kanban ask --kind scope を打つ'
out=$("$andon" issue stop-check "$fx" <<<'{"stop_hook_active":false}' 2>/dev/null)
[ -z "$out" ] || die "stop-check: scope の問いが開いたままのターンを止めた: $out"
out=$("$andon" issue stop-check "$fx" <<<'{"stop_hook_active":false}' 2>/dev/null)
[ -z "$out" ] || die "stop-check: scope の問いの答えを待つターンを止めた: $out"
ok 'stop-check: scope の問いが開いたままのターンを通す'

# 調べる課題（deliverable: candidates）の ready: PR 無しで candidates.json を要る
sv=$(as t5 kanban add '調べる: 古い command 名' --profile claude)
as t5 kanban set "$sv" deliverable=candidates review=off "worktree=$tmp/wt2" repo=github.com/example/app >/dev/null
kanban start "$sv" >/dev/null
lsv=kanban/issues/$sv/library
"$andon" issue report "$sv" --data '{"next":[{"to":"chief-of-staff","text":"candidates.json から切る"}]}' <<<'## Report' >/dev/null
expect_fail 'candidates.json が無い' "$andon" issue submit "$sv"
ok 'ready（candidates）: candidates.json が無ければ止まる'
echo '{"candidates":[' > "$lsv/candidates.json"
expect_fail 'candidates.json の形が違う' "$andon" issue submit "$sv"
ok 'ready（candidates）: 手で壊した candidates.json で止まる'
"$andon" issue candidates "$sv" - <<<'{"candidates":[]}' >/dev/null
s2=$(commit2 two)
"$andon" issue report "$sv" <<<'## Report' >/dev/null
expect_fail 'candidates.json の commit' "$andon" issue submit "$sv"
ok 'ready（candidates）: candidates.json の commit が HEAD と違えば止まる'
"$andon" issue candidates "$sv" - <<<'{"candidates":[]}' >/dev/null
"$andon" issue show "$sv" > "$tmp/show-sv"
jq -e '.settings.deliverable == "candidates"' "$tmp/show-sv" >/dev/null
jq .settings "$tmp/show-sv" > "$tmp/settings-sv.json"; emit "$tmp/settings-sv.json" issue-keys-candidates.json
"$andon" issue submit "$sv" >/dev/null
[ "$(kanban show "$sv" --json | jq -r .issue.status)" = review ] || die 'ready（candidates）: review にならない'
ok 'ready（candidates）: PR 無しで、候補 0 件の candidates.json と HEAD が揃えば review にする（show の settings に deliverable）'
# Chief of Staff が起き直してアドレスが変わり、前の Chief of Staff が書いた deliverable の照合が外れても、書き直す前に PR を求めない
sv2=$(as t5 kanban add '調べる: Chief of Staff の起き直しをまたぐ' --profile claude)
as t5 kanban set "$sv2" review=off deliverable=candidates "worktree=$tmp/wt2" repo=github.com/example/app >/dev/null
kanban start "$sv2" >/dev/null
kanban config set chief_of_staff=t6 >/dev/null
"$andon" issue report "$sv2" <<<'## Report' >/dev/null
expect_fail 'candidates.json が無い' "$andon" issue submit "$sv2"
"$andon" issue candidates "$sv2" - <<<'{"candidates":[]}' >/dev/null
"$andon" issue report "$sv2" <<<'## Report' >/dev/null
"$andon" issue submit "$sv2" >/dev/null
[ "$(kanban show "$sv2" --json | jq -r .issue.status)" = review ] || die 'ready（照合が外れた candidates）: review にならない'
kanban config set chief_of_staff=t5 >/dev/null
ok 'ready: deliverable の照合が外れても（Chief of Staff の起き直しのあと）PR を求めず、candidates.json を確かめて review にする'
# repo の無い調べる課題: commit を書かず、HEAD を照合しない。cwd は git の外（start と同じ issues/<id>/）で、candidates → report → ready まで通る。
# `kanban start` を git の checkout の中で打つと worktree が入るが（kanban が checkout の中にあるとき）、repo が無ければ repo の無い課題として読む
nr=$(as t5 kanban add '調べる: repo 無し' --profile claude)
as t5 kanban set "$nr" deliverable=candidates review=off >/dev/null
(cd "$tmp/wt2" && kanban start "$nr" >/dev/null)
[ -n "$(field0 "$nr" worktree)" ] || die 'repo 無し: kanban start が worktree を書かない（前提が崩れた）'
pushd "kanban/issues/$nr" >/dev/null
! git rev-parse HEAD >/dev/null 2>&1 || die 'repo 無し: cwd が git の中'
"$andon" issue candidates "$nr" - <<<'{"candidates":[{"id":"c1","text":"x","in_scope":false}]}' >/dev/null
jq -e 'has("commit") | not' library/candidates.json >/dev/null
commit2 three >/dev/null   # worktree に入った checkout の HEAD が進んでも止まらない
"$andon" issue report "$nr" --data '{"next":[{"to":"chief-of-staff","text":"candidates.json から切る"}]}' <<<'## Report' >/dev/null
jq -e 'has("commit") | not' library/report.json >/dev/null
emit library/report.json report-norepo.json
"$andon" issue submit "$nr" >/dev/null
popd >/dev/null
emit "kanban/issues/$nr/library/candidates.json" candidates-norepo.json
[ "$(kanban show "$nr" --json | jq -r .issue.status)" = review ] || die 'repo 無し: ready で review にならない'
ok 'repo の無い調べる課題: commit を書かずに candidates → report → ready で review になる'
# ほかの端末からは、その課題の候補を書けない（書き換えない）
cp "$lfx/candidates.json" "$tmp/fx-before.json"
expect_fail '担当' env HC_TERMINAL_ID=t9 "$andon" issue candidates "$fx" - <<<'{"candidates":[]}'
expect_fail '担当' env -u HC_TERMINAL_ID "$andon" issue candidates "$fx" - <<<'{"candidates":[]}'
cmp -s "$tmp/fx-before.json" "$lfx/candidates.json" || die 'candidates: ほかの端末の書き込みで一覧が変わった'
ok 'candidates: その課題の担当（agent）でない端末からは書かずに終了コード 1'

# record: 走らせた記録（contract.md §24。ADR-0035 決めたこと 2・8・11）。fx は doing・repo あり・worktree は wt2
expect_fail 'pass を期待したが終了コード 3（記録 runs/1.json は書いた）' "$andon" issue record "$fx" -- sh -c 'echo 落ちた; exit 3'
jq -e '.id == 1 and .exit_code == 3 and .expect == "pass" and .dirty == false and .output == "runs/1.log"' "$lfx/runs/1.json" >/dev/null || die 'record: 落ちた記録が違う'
grep -qx '落ちた' "$lfx/runs/1.log" || die 'record: 出力を残さない'
"$andon" issue record "$fx" -- git rev-parse HEAD >"$tmp/out"
grep -q "$fx/library/runs/2.json written（期待 pass・終了コード 0・commit " "$tmp/out" || die "record: 書いた行が無い: $(cat "$tmp/out")"
jq -e --arg c "$(git -C "$tmp/wt2" rev-parse HEAD)" '.id == 2 and .exit_code == 0 and .commit == $c and .dirty == false and .command == ["git", "rev-parse", "HEAD"]' "$lfx/runs/2.json" >/dev/null || die 'record: 通った記録が違う'
grep -qx "$(git -C "$tmp/wt2" rev-parse HEAD)" "$lfx/runs/2.log" || die 'record: worktree で走らせていない'
emit "$lfx/runs/2.json" run.json
ok 'record: worktree で走らせ、通っても落ちても記録と出力を書く（落ちたら終了コード 1）'
echo mistake > "$tmp/wt2/mistake"
"$andon" issue record "$fx" --expect fail -- test ! -e mistake >/dev/null
jq -e '.id == 3 and .expect == "fail" and .exit_code == 1 and .dirty == true' "$lfx/runs/3.json" >/dev/null || die 'record: 落ちることを期待した記録が違う'
emit "$lfx/runs/3.json" run-fail.json
expect_fail 'fail を期待したが終了コード 0' "$andon" issue record "$fx" --expect fail -- test -e mistake
rm "$tmp/wt2/mistake"
expect_fail '起動できない' "$andon" issue record "$fx" -- no-such-command-andon
[ ! -e "$lfx/runs/5.json" ] && [ ! -e "$lfx/runs/5.log" ] || die 'record: 起動できない command の記録を書いた'
ok 'record: --expect fail は落ちて 0・通って 1。起動できない command は記録しない'
expect_fail "$sv は review（andon issue record は doing の課題にだけ打てる" "$andon" issue record "$sv" -- true
ok 'record: doing でない課題には打てない'
nrr=$(as t5 kanban add '記録: repo 無し' --profile claude)
kanban start "$nrr" >/dev/null
"$andon" issue record "$nrr" -- true >/dev/null
jq -e 'has("commit") or has("dirty") | not' "kanban/issues/$nrr/library/runs/1.json" >/dev/null || die 'record: repo の無い課題に commit・dirty を書いた'
emit "kanban/issues/$nrr/library/runs/1.json" run-norepo.json
ok 'record: repo の無い課題の記録は commit・dirty を持たない'

# start: Chief of Staff（t5）が担当を起動する。案件の repo は bare な origin とその clone
export GHQ_ROOT="$tmp/ghq"
# start は起動する前に信頼の設定を足す（boot と同じ手）。一時の HOME に書かせ、本物の CLAUDE_CONFIG_DIR・セルの repo に触らない
unset CLAUDE_CONFIG_DIR
export ANDON_WORKSPACE="$tmp/plant"
# セルの repo（オーナーのもの）: owner が commit した project.json が、書いてよい repo（app だけ）を持つ
git init -q "$tmp/plant"; mkdir -p "$tmp/plant/projects/demo"
printf 'owner = "owner@example.com"\n' > "$tmp/plant/andon.toml"
# signals 入りでも start が通る（ADR-0011 受け入れ条件 12。signals を知らないバージョンは project.json ごと弾いて起動できなくなる）
echo '{"version": 1, "project": {"title": "Demo", "prefix": "S"}, "repos": ["github.com/example/app"],
 "signals": [{"source": "github-ci", "repo": "github.com/example/app", "weight": "now"}, {"source": "github-issues", "weight": "later", "filter": "label:bug"}]}' > "$tmp/plant/projects/demo/project.json"
git -C "$tmp/plant" add -A; GIT_AUTHOR_EMAIL=owner@example.com git -C "$tmp/plant" commit -qm plant
git init -q --bare -b main "$tmp/origin.git"
git clone -q "$tmp/origin.git" "$GHQ_ROOT/github.com/example/app" 2>/dev/null
appdir=$GHQ_ROOT/github.com/example/app
git -C "$appdir" commit -q --allow-empty -m init
git -C "$appdir" push -q origin HEAD:main
# 偽の hc: 生きている端末は $tmp/hc/live（1行に address name issue）。run は t42, t43 … を返し、打ったものを $tmp/hc/log に。
# $tmp/hc/run-rc があれば run はその終了コードで落ちる。$tmp/hc/first があれば first_message.sent はその中身。
# get は $tmp/hc/get-<address> があればその中身、live にあれば動いている Claude Code、finished にあれば終わった端末、無ければ not_found。
# kill は端末を live から finished（終わった端末。ls --all にだけ出る）へ移し、rm は両方から消す
mkdir -p "$tmp/hc"; : > "$tmp/hc/live"; : > "$tmp/hc/finished"
cat > "$tmp/bin/hc" <<EOF
#!/usr/bin/env bash
d=$tmp/hc
printf '%s\n' "\$*" >>\$d/log
case \$1 in
  ls) issue= all=; for a in "\$@"; do case \$a in issue=*) issue=\${a#issue=};; --all) all=1;; esac; done
      { awk -v t="\$issue" 't == "" || \$3 == t {print \$1, \$2, "live"}' \$d/live
        [ -z "\$all" ] || awk -v t="\$issue" 't == "" || \$3 == t {print \$1, \$2, "finished"}' \$d/finished; } \
        | jq -Rn '{terminals: [inputs | split(" ") | {address: .[0], name: .[1], state: .[2]}]}' ;;
  templates) echo '{"templates":[{"name":"claude","command":"claude --model opus --effort high"},{"name":"codex"},{"name":"claude-resume","command":"claude --model opus --effort high --resume"},{"name":"codex-resume"},{"name":"chief-engineer"},{"name":"chief-engineer-resume"},{"name":"codex-review-resume"},{"name":"claude-review-resume"}]}' ;;
  get) if [ -e \$d/get-\$2 ]; then cat \$d/get-\$2
       elif grep -q "^\$2 " \$d/live; then echo '{"state":"live","argv":["sh","-c","claude"],"foreground":{"argv":["sh","-c","claude"]},"labels":{}}'
       elif grep -q "^\$2 " \$d/finished; then echo '{"state":"finished","argv":["sh","-c","claude"],"labels":{}}'
       else echo '{"error":{"kind":"not_found","message":"no terminal"}}' >&2; exit 3; fi ;;
  keep) ;;
  run) [ -e \$d/run-rc ] && { echo boom >&2; exit "\$(cat \$d/run-rc)"; }
       n=\$(cat \$d/next 2>/dev/null || echo 42); echo \$((n + 1)) > \$d/next
       name= issue=; while [ \$# -gt 0 ]; do case \$1 in --name) name=\$2; shift;; --label) case \$2 in issue=*) issue=\${2#issue=};; esac; shift;; esac; shift; done
       echo "t\$n \$name \$issue" >> \$d/live
       echo "{\"address\":\"t\$n\",\"first_message\":{\"sent\":\$(cat \$d/first 2>/dev/null || echo true),\"reason\":\"trust prompt\"}}" ;;
  kill) grep "^\$2 " \$d/live >> \$d/finished; sed -i "/^\$2 /d" \$d/live ;;
  rm) sed -i "/^\$2 /d" \$d/live \$d/finished ;;
  label) ;;
  *) echo "unexpected hc \$1" >&2; exit 9 ;;
esac
EOF
chmod +x "$tmp/bin/hc"
field() { kanban show "$1" --json | jq -r --arg k "$2" '.issue[$k] // ""'; }
# 起動の記録（contract.md §18。ADR-0028 受け入れ条件 1〜4。ADR-0028 決めたこと 3・7）の土台: ハーネスはバージョンを返し、パッケージの置き場は
# この repo の package/ を HEAD から写して、その commit で焼いた印（andon package stamp）を付ける。auto memory の目録はセルの repo の memory/（git の外）
printf '#!/bin/sh\necho "9.9.9 (Claude Code)"\n' > "$tmp/bin/claude"; printf '#!/bin/sh\necho "codex-cli 9.9.9"\n' > "$tmp/bin/codex"; chmod +x "$tmp/bin/claude" "$tmp/bin/codex"
pkgc=$(git -C "$src" rev-parse HEAD)
mkdir -p "$tmp/pkg" && git -C "$src" archive HEAD package | tar -x -C "$tmp/pkg" --strip-components=1
export ANDON_HOME=$tmp/pkg
"$andon" package stamp "$pkgc" >/dev/null
echo 'memory/' >> "$tmp/plant/.git/info/exclude"; mkdir -p "$tmp/plant/memory"; echo '- [a](a.md) — 目録の1行' > "$tmp/plant/memory/MEMORY.md"
launches() { echo "kanban/issues/$1/library/launches.jsonl"; }
nlaunch() { if [ -e "$(launches "$1")" ]; then wc -l < "$(launches "$1")"; else echo 0; fi; }
# kanban は repos に案件の repo を持つ別の kanban（slug は demo）
mkdir -p "$tmp/start/demo" && cd "$tmp/start/demo"
KANBAN_ROOT= kanban init --prefix S --repo github.com/example/app --repo github.com/example/lib >/dev/null
export KANBAN_ROOT=$PWD HC_TERMINAL_ID=t5
kanban config set chief_of_staff=t5 >/dev/null
# 予約キーは Chief of Staff（t5）が書く。andon issue start は揃っていない課題を起動しない（担当が review-request・ready で止まる）
keys() { HC_TERMINAL_ID=t5 kanban set "$1" review=off must_fix=major merge=person estimate=small >/dev/null; }
s1=$(kanban add 'Add the button' --repo github.com/example/app --profile claude --brief - <<<'# Add the button')
keys "$s1"
# 乾いた実行: 本物の kanban の CLI で、hc を呼ばず、何も作らず kanban も書かずに、起動するときに渡すものを出す
hcn=$(cat "$tmp/hc/log" 2>/dev/null | wc -l || true); before=$(wc -l < kanban/log.jsonl)
"$andon" issue start "$s1" --dry-run --json > "$tmp/dry" || die "dry-run が落ちた"
[ "$(cat "$tmp/hc/log" 2>/dev/null | wc -l || true)" = "$hcn" ] && [ "$(wc -l < kanban/log.jsonl)" = "$before" ] && [ "$(field "$s1" status)" = todo ] && [ ! -e "$ANDON_WORKSPACE/.worktrees/app/demo-$s1" ] \
  || die "dry-run が hc を呼んだか何かを作った: $(cat "$tmp/hc/log")"
jq -e --arg id "$s1" --arg wt "$ANDON_WORKSPACE/.worktrees/app/demo-$s1" '.dry_run and .terminal == ("demo-" + ($id | ascii_downcase)) and .worktree == $wt and .cwd == $wt
  and .branch == "demo/\($id)-add-the-button" and .profile == "claude" and (.brief | startswith("# Add the button"))
  and ([.checks[] | select(.result == "ok") | .name] | index("delegation") != null)' "$tmp/dry" >/dev/null || die "dry-run の中身: $(cat "$tmp/dry")"
ok 'start --dry-run: hc を呼ばず worktree・kanban に触れずに、端末の名前・worktree・branch・プロファイル・依頼書・確かめの結果を出す'
"$andon" issue start "$s1" > "$tmp/out"
[ "$(jq -r .first_message "$tmp/dry")" = "$(printf '課題 `demo/%s`。\n依頼書は `%s`。' "$s1" "$(jq -r .brief_path "$tmp/dry")")" ] || die "dry-run の最初のメッセージの形: $(jq .first_message "$tmp/dry")"
lc=$(tr A-Z a-z <<<"$s1")
wt=$ANDON_WORKSPACE/.worktrees/app/demo-$s1
br=demo/$s1-add-the-button
[ -d "$wt" ] && [ "$(git -C "$wt" rev-parse --abbrev-ref HEAD)" = "$br" ] || die "worktree か branch が無い: $(cat "$tmp/out")"
[ -z "$(git -C "$wt" rev-parse --abbrev-ref --symbolic-full-name '@{u}' 2>/dev/null)" ] || die 'branch に upstream がある'
[ "$(field "$s1" status)" = doing ] && [ "$(field "$s1" agent)" = t42 ] && [ "$(field "$s1" branch)" = "$br" ] && [ "$(field "$s1" worktree)" = "$wt" ] \
  || die "kanban: $(kanban show "$s1" --json | jq -c .issue)"
grep -q "^run --json --bg --outlive-parent --no-notify --name demo-$lc --label project=demo --label issue=$s1 --label title=Add the button --label herdr.space=andon-demo-$s1 --label herdr.tab=andon-demo-$s1 --label session=$(field "$s1" session) --cwd $wt claude 課題 \`demo/$s1\`。" "$tmp/hc/log" \
  || die "hc run の形が違う: $(grep ^run "$tmp/hc/log")"
! grep -q 'SKILL.md\|先に' "$tmp/hc/log" || die '最初のメッセージに skill を読ませる行が残る（ADR-0001）'
grep -q "$s1 を t42（demo-$lc・claude）で起動した。cwd $wt branch $br" "$tmp/out" || die "out: $(cat "$tmp/out")"
# 担当の端末は「<id> <タイトル> / <id>」の形で指す（ADR-0003 決めたこと 3）
[ "$(tail -n 1 "$tmp/out")" = "andon issue: 出た場所 $s1 Add the button / $s1（t42）" ] || die "出た場所が最後に無い: $(cat "$tmp/out")"
# 何をしたかの1行と、出た場所の手前に次の1手の行（ADR-0053 決めたこと 14・受け入れ条件 A12）
# 次の1手は読むだけの葉。止まった担当を起動し直すのは dispatcher で、Chief of Staff には resume を勧めない（docs/dispatcher.md §2.9）
[ "$(tail -n 2 "$tmp/out" | sed -n 1p)" = "andon issue: 次: 報告と問いは dispatcher が届ける（止まれば dispatcher が1回起動し直す）。流れは andon issue trace $s1 --project demo で見る" ] \
  || die "start が次の1手（andon issue trace）を出さない: $(cat "$tmp/out")"
jq -e --arg id "$s1" 'select(.id == $id and .change.status == "doing") | .by == "terminal:t42"' kanban/log.jsonl >/dev/null || die 'doing にしたのが担当の端末でない'
[ "$(cat "$ANDON_WORKSPACE/.worktrees/.gitignore")" = '*' ] && ! grep -q worktrees <<<"$(git -C "$ANDON_WORKSPACE" status --short)" \
  || die "置き場の .gitignore が * でないか、セルの repo の git status に出る: $(git -C "$ANDON_WORKSPACE" status --short)"
git -C "$ANDON_WORKSPACE" diff --quiet HEAD -- .gitignore && [ ! -e "$ANDON_WORKSPACE/.gitignore" ] || die 'セルの追跡される .gitignore に触った'
ok 'start: 置き場はセルの repo の .worktrees/<repo 名>/<slug>-<id>。中の .gitignore（*）で git status に出ない（ADR-0012 決めたこと 6）'
ok 'start: worktree と branch（upstream 無し）・hc run（名前・ラベル・herdr.space と herdr.tab・cwd・最初のメッセージ）・kanban start で doing と agent・出た場所'

# 起動の記録（ADR-0028 受け入れ条件 1）: 1件増え、欄が全部ある
rec=$(launches "$s1")
[ "$(nlaunch "$s1")" = 1 ] || die "起動の記録が1件でない: $(cat "$rec" 2>/dev/null)"
jq -e --arg id "$s1" --arg pc "$pkgc" --arg pk "$ANDON_HOME" --arg wc "$(git -C "$tmp/plant" rev-parse HEAD)" --arg ws "$tmp/plant" --arg ac "$(git -C "$appdir" rev-parse origin/main)" \
  --arg s "$(field "$s1" session)" --arg wt "$wt" '.role == "worker" and .launch == "start" and .issue == $id and .profile == "claude" and .template == "claude"
  and .command == "claude --model opus --effort high" and .terminal == "t42" and .session == $s and .harness == {name: "claude", version: "9.9.9 (Claude Code)"}
  and .package == {root: $pk, commit: $pc, source: "image", drift: false, reasons: []} and .workspace == {path: $ws, commit: $wc, dirty: false}
  and .repo == {name: "github.com/example/app", path: $wt, commit: $ac, dirty: false}
  and .external == [] and .drift == false and .drift_reasons == [] and .memory_index == "- [a](a.md) — 目録の1行\n"
  and (.at | test("^[0-9]{4}-[0-9]{2}-[0-9]{2}T[0-9]{2}:[0-9]{2}:[0-9]{2}Z$"))' "$rec" >/dev/null || die "起動の記録の中身: $(cat "$rec")"
emit "$rec" launch-start.json
ok 'start: 起動の記録（library/launches.jsonl）が1件増える。起動行・ハーネスのバージョン・パッケージ・セルの repo・案件の repo の commit・memory の目録の写しが入る（ADR-0028 受け入れ条件 1）'
# バージョンから当時の文を復元できる（受け入れ条件 3）: 記録の commit の skill と、プロファイルが読む置き場の skill が同じ
diff <(git -C "$src" show "$(jq -r .package.commit "$rec"):package/skills/worker/SKILL.md") "$(jq -r .package.root "$rec")/skills/worker/SKILL.md" >/dev/null \
  || die "記録の commit の worker skill と置き場の worker skill が違う（食い違いの印は $(jq .drift "$rec")）"
ok 'start: 食い違いの印が無いとき、記録のパッケージの commit の git show と置き場の skill の diff が空（ADR-0028 受け入れ条件 3）'


expect_fail "は doing" "$andon" issue start "$s1"
[ "$(grep -c '^run' "$tmp/hc/log")" = 1 ] || die '二度起動した'
ok 'start: 起動済み（doing）は起動しない'

s2=$(kanban add '依頼書の無い課題' --repo github.com/example/app --profile claude)
expect_fail '依頼書（brief.md）が無い' "$andon" issue start "$s2"
s3=$(kanban add 'プロファイルの無いもの' --repo github.com/example/app --profile fable --brief - <<<'# x')
expect_fail 'プロファイル fable の template が無い' "$andon" issue start "$s3"
[ ! -e "$ANDON_WORKSPACE/.worktrees/app/demo-$s2" ] && [ ! -e "$ANDON_WORKSPACE/.worktrees/app/demo-$s3" ] || die '止まる前に worktree を作った'
ok 'start: 依頼書が無い・template が無いなら何も作らずに止まる'

# kanban の repos に無い repo（clone はある）・未完了の after・origin にだけある同名の branch は、何も作らずに止まる
git clone -q "$tmp/origin.git" "$GHQ_ROOT/github.com/example/other" 2>/dev/null
s6=$(kanban add 'Other repo' --profile claude --brief - <<<'# x')
kanban set "$s6" repo=github.com/example/other >/dev/null
expect_fail 'kanban の config.yaml の repos に無い' "$andon" issue start "$s6"
s7=$(kanban add 'Later' --repo github.com/example/app --profile claude --brief - <<<'# x')
kanban set "$s7" "after=$s2" >/dev/null
[ "$(field "$s7" status)" = todo ] || die "after を足しても todo のはず: $(field "$s7" status)"
expect_fail "after（$s2）が済んでいない" "$andon" issue start "$s7"
s8=$(kanban add 'Taken name' --repo github.com/example/app --profile claude --brief - <<<'# x')
keys "$s8"   # origin の branch は予約キーの確かめのあと（worktree を作る直前）に見る
git -C "$appdir" push -q origin "HEAD:refs/heads/demo/$s8-taken-name"
git -C "$appdir" update-ref -d "refs/remotes/origin/demo/$s8-taken-name"
expect_fail "branch demo/$s8-taken-name が origin にもうある" "$andon" issue start "$s8"
# kanban の config.yaml の repos にはあるが、project.json の repos に無い repo（このプロジェクトが書いてよい repo でない）
git clone -q "$tmp/origin.git" "$GHQ_ROOT/github.com/example/lib" 2>/dev/null
s9=$(kanban add 'Lib' --repo github.com/example/lib --profile claude --brief - <<<'# x')
expect_fail 'repo github.com/example/lib が projects/demo/project.json の repos に無い' "$andon" issue start "$s9"
! git -C "$GHQ_ROOT/github.com/example/lib" show-ref --quiet "refs/heads/demo/$s9-lib" || die 'project.json の repos に無いのに branch を作った'
# project.json を最後に変えたのが owner でなければ、書いてよい repo は無い（安全側）
jq '.repos += ["github.com/example/lib"]' "$tmp/plant/projects/demo/project.json" > "$tmp/p.json" && cp "$tmp/p.json" "$tmp/plant/projects/demo/project.json"
GIT_AUTHOR_EMAIL=agent@example.com git -C "$tmp/plant" commit -qam 'agent が repos を足した'
expect_fail 'author（t <agent@example.com>）が owner でない' "$andon" issue start "$s9"
git -C "$tmp/plant" reset -q --hard HEAD~1
for x in "$s6" "$s7" "$s8" "$s9"; do
  [ ! -e "$ANDON_WORKSPACE/.worktrees/app/demo-$x" ] && [ ! -e "$ANDON_WORKSPACE/.worktrees/other/demo-$x" ] && [ "$(field "$x" status)" = todo ] && [ -z "$(field "$x" branch)$(field "$x" worktree)" ] \
    || die "$x: 止まる前に作った: $(kanban show "$x" --json | jq -c .issue)"
  ! grep -q "issue=$x " "$tmp/hc/log" || die "$x: hc run を打った"
done
! git -C "$GHQ_ROOT/github.com/example/other" show-ref --quiet "refs/heads/demo/$s6-other-repo" && ! git -C "$appdir" show-ref --quiet "refs/heads/demo/$s7-later" || die '止まる前に branch を作った'
ok 'start: kanban か project.json（owner の commit）の repos に無い repo・未完了の after・origin にある同名の branch では、worktree・branch・kanban の欄・hc run を作らずに止まる'

# 予約キーが揃っていない課題（無いキー・担当の端末が書いたキー）は何も作らずに止まり、直す kanban set の行を最後に出す。
# 値はコマンドが決めない（無いキーは選ぶ場所を残す）。Chief of Staff がその行を埋めて打てば起動できる
s12=$(kanban add 'No keys' --repo github.com/example/app --profile claude --brief - <<<'# x')
HC_TERMINAL_ID=t7 kanban set "$s12" review=off must_fix=major merge=person >/dev/null
expect_fail '最後に書いたのが今の Chief of Staff の端末（t5）でない: review・must_fix・merge。' "$andon" issue start "$s12"
fix=$(sed -n 's/.*Chief of Staff の端末で打つ（<…> は brief.md の表から値を選んで埋める）: //p' "$tmp/err")
[ "$fix" = "kanban set $s12 review=off must_fix=major merge=person 'estimate=<small|medium|large>'" ] && grep -q '無い・知らない値: estimate。' "$tmp/err" \
  || die "直す行: $(cat "$tmp/err")"
[ ! -e "$ANDON_WORKSPACE/.worktrees/app/demo-$s12" ] && [ "$(field "$s12" status)" = todo ] && [ -z "$(field "$s12" estimate)" ] && ! grep -q "issue=$s12 " "$tmp/hc/log" \
  || die "予約キーが揃っていないのに作ったか、キーを書いた: $(kanban show "$s12" --json | jq -c .issue)"
eval "HC_TERMINAL_ID=t5 ${fix/<small|medium|large>/small}" >/dev/null
"$andon" issue start "$s12" --dry-run --json | jq -e '[.checks[] | select(.name == "settings" and .result == "ok")] | length == 1' >/dev/null \
  || die "直す行を打っても起動できない: $("$andon" issue start "$s12" --dry-run 2>&1)"
ok 'start: 予約キーが無いか最後に書いたのが今の Chief of Staff の端末でなければ、何も作らず値も書かずに止まり、直す kanban set の行を出す。埋めて打てば起動できる'

# 成果が報告の課題（deliverable: report。ADR-0066 受け入れ条件 7）: 求める予約キーは PR の課題と同じで、--dry-run が出す
# 依頼書の写しは Deliverable: report のまま（値 report を知らない読み方では Deliverable: pr に書き直す）
s14=$(kanban add 'Report only' --repo github.com/example/app --profile claude --brief - <<<$'# Report only\n\n## Settings\n- Review: off\n- Deliverable: report\n- Estimate: 小')
HC_TERMINAL_ID=t5 kanban set "$s14" review=off deliverable=report estimate=small >/dev/null
expect_fail '無い・知らない値: must_fix・merge。' "$andon" issue start "$s14" --dry-run
HC_TERMINAL_ID=t5 kanban set "$s14" must_fix=major merge=person >/dev/null
"$andon" issue start "$s14" --dry-run --json > "$tmp/dry-report" || die "deliverable=report の課題の dry-run が落ちた: $(cat "$tmp/err" 2>/dev/null)"
jq -e '(.brief | contains("\n- Deliverable: report ★\n")) and (.brief | contains("Deliverable: pr") | not)' "$tmp/dry-report" >/dev/null \
  || die "依頼書の写しが Deliverable: report でない: $(jq -r .brief "$tmp/dry-report")"
ok 'start: deliverable=report の課題は PR の課題と同じ予約キーを求め、--dry-run の依頼書の写しが Deliverable: report になる'

# andon issue create（ADR-0053 受け入れ条件 A9・A10。ADR-0053 決めたこと 18）: 課題を足して予約キーを書き（書き手は打った端末）、依頼書の Settings 欄を
# 予約キーから書き、足した id と次に打つ andon issue start <id> を出す。予約キーでないキー・知らない値は、何も足さずに終了コード 1
n0=$(kanban list --all --json | jq length); l0=$(wc -l < kanban/log.jsonl)
expect_fail 'review=maybe' "$andon" issue create 'Bad value' --repo github.com/example/app --brief - review=maybe estimate=small <<<'# x'
expect_fail 'who は andon issue create が受ける予約キーでない' "$andon" issue create 'Bad key' --repo github.com/example/app review=off who=person
expect_fail 'estimate=huge' "$andon" issue create 'Bad estimate' review=off estimate=huge
expect_fail 'タイトルが無い（最初の語 review=maybe' "$andon" issue create review=maybe --repo github.com/example/app
expect_fail '依頼書（--brief -）が空' "$andon" issue create 'Empty brief' --repo github.com/example/app --profile claude --brief - review=off estimate=small </dev/null
expect_fail '渡していない予約キーの値がある（- Acceptance: 9,10・- Deliverable: candidates ★調べる）' "$andon" issue create 'Only in brief' \
  --repo github.com/example/app --profile claude --brief - review=off estimate=small <<<$'# x\n\n## Settings\n- Review: off\n- Acceptance: 9,10\n- Deliverable: candidates ★調べる\n- Estimate: 小'
"$andon" issue create 'Dry' --repo github.com/example/app --brief - review=on estimate=small --dry-run --json <<<'# Dry' > "$tmp/dry-create" || die 'create --dry-run が落ちた'
[ "$(kanban list --all --json | jq length)" = "$n0" ] && [ "$(wc -l < kanban/log.jsonl)" = "$l0" ] || die "断ったか --dry-run なのに課題を足した: $(kanban list --all --json | jq -c '.[-1]')"
jq -e '.dry_run and .keys == ["review=on", "estimate=small", "reviewer=codex-review"] and (.brief | endswith("\n## Settings\n- Review: on ★\n- Reviewer: codex-review\n- Estimate: 小\n"))' "$tmp/dry-create" >/dev/null \
  || die "create --dry-run の中身: $(cat "$tmp/dry-create")"
ok 'create: 知らない値（review=maybe・estimate=huge）・予約キーでないキー（who=person）・タイトルの抜け・空の依頼書・欄にだけある値は課題を足さずに終了コード 1。--dry-run は何も書かずに書く依頼書を出す（A9）'
"$andon" issue create 'Create in one' --repo github.com/example/app --profile claude --brief - review=off estimate=small must_fix=major merge=person \
  <<<$'# Create in one\n完了条件: 押せる\n' > "$tmp/out" 2>"$tmp/err" || die "create が落ちた: $(cat "$tmp/err")"
cr1=$(sed -n 's/^andon issue create: \([A-Z]*-[0-9]*\)（Create in one）を足した.*/\1/p' "$tmp/out")
[ -n "$cr1" ] && [ "$(tail -n 1 "$tmp/out")" = "andon issue create: 次: andon issue start $cr1 --project demo" ] || die "足した id と次の1手が出ない: $(cat "$tmp/out")"
[ "$(field "$cr1" review)$(field "$cr1" estimate)$(field "$cr1" must_fix)$(field "$cr1" merge)" = offsmallmajorperson ] \
  && jq -e --arg id "$cr1" 'select(.id == $id and .change.review == "off") | .by == "terminal:t5"' kanban/log.jsonl >/dev/null \
  || die "予約キーを打った端末で書いていない: $(kanban show "$cr1" --json | jq -c .issue)"
[ "$(cat "kanban/issues/$cr1/brief.md")" = $'# Create in one\n完了条件: 押せる\n\n## Settings\n- Review: off\n- Must fix: major\n- Merge: person\n- Estimate: 小' ] \
  || die "Settings 欄が予約キーの写しでない: $(cat "kanban/issues/$cr1/brief.md")"
"$andon" issue start "$cr1" --dry-run --json | jq -e '[.checks[] | select(.name == "settings" and .result == "ok")] | length == 1' >/dev/null \
  || die "create のあとの start --dry-run が予約キーの理由で断る: $("$andon" issue start "$cr1" --dry-run 2>&1)"
ok 'create: 課題を1件足し、予約キーを打った端末で書き、依頼書に Settings 欄を足し、id と andon issue start <id> を出す。続く start --dry-run は予約キーで断らない（A9）'
"$andon" issue create 'Settings copy' --repo github.com/example/app --profile claude --brief - --json \
  review=on reviewer=codex-review must_fix=major review_rounds=2 merge=auto estimate=medium --reason merge=委譲の範囲 \
  <<<$'# Settings copy\n\n## Settings\n- Review: off\n- Reviewer: codex-review\n- Must fix: major\n- Review rounds: 2\n- Merge: person\n- Estimate: 中\n\n頼まれていない稀なケースのために設計しない。' > "$tmp/create.json" \
  || die "create --json が落ちた: $(cat "$tmp/create.json")"
cr2=$(jq -r .id "$tmp/create.json")
jq -e --arg id "$cr2" '.next == "andon issue start \($id) --project demo" and .missing == []' "$tmp/create.json" >/dev/null || die "create --json: $(cat "$tmp/create.json")"
want=$'# Settings copy\n\n## Settings\n- Review: on ★\n- Reviewer: codex-review\n- Must fix: major\n- Review rounds: 2\n- Merge: auto ★委譲の範囲\n- Estimate: 中\n\n頼まれていない稀なケースのために設計しない。'
[ "$(cat "kanban/issues/$cr2/brief.md")" = "$want" ] || die "雛形の書き方の写しでない: $(cat "kanban/issues/$cr2/brief.md")"
HC_TERMINAL_ID=t5 kanban set "$cr2" estimate=large merge=person >/dev/null
"$andon" issue start "$cr2" >/dev/null || die "create した課題を起動できない: $(cat "$tmp/err" 2>/dev/null)"
[ "$(cat "kanban/issues/$cr2/brief.md")" = "${want/$'Merge: auto ★委譲の範囲\n- Estimate: 中'/$'Merge: person\n- Estimate: 大'}" ] \
  || die "kanban set のあとの start が欄を新しい値にしない: $(cat "kanban/issues/$cr2/brief.md")"
ok 'create: 依頼書の Settings 欄を雛形の書き方で写し（estimate=medium は Estimate: 中、既定から変えた行に ★ と理由）、kanban set のあとの start が新しい値に書き直す（A10）'
"$andon" issue create 'Needs keys' --repo github.com/example/app --profile claude --brief - review=on <<<'# x' > "$tmp/out" || die 'create が落ちた'
cr3=$(sed -n 's/^andon issue create: \([A-Z]*-[0-9]*\)（Needs keys）を足した.*/\1/p' "$tmp/out")
[ "$(tail -n 1 "$tmp/out")" = "andon issue create: 次: kanban set $cr3 'must_fix=<critical|major|minor|trivial>' 'review_rounds=<1 以上の数>' 'merge=<auto|person>' 'estimate=<small|medium|large>' を打ってから andon issue start $cr3 --project demo" ] \
  || die "足りない予約キーを書く行が出ない: $(cat "$tmp/out")"
# review=on で reviewer を渡さなければ、規則の値（並びが無ければ codex-review）を書く（ADR-0070 決めたこと 7）
[ "$(field "$cr3" reviewer)" = codex-review ] || die "create が規則の値の reviewer を書かない: $(kanban show "$cr3" --json | jq -c .issue)"
"$andon" issue create 'No profile' --brief - review=off estimate=small <<<'# x' > "$tmp/out" || die 'profile の無い create が落ちた'
cr4=$(sed -n 's/^andon issue create: \([A-Z]*-[0-9]*\)（No profile）を足した.*/\1/p' "$tmp/out")
[ "$(tail -n 1 "$tmp/out")" = "andon issue create: 次: kanban set $cr4 'profile=<名前>' を打ってから andon issue start $cr4 --project demo" ] || die "profile を書く行が出ない: $(cat "$tmp/out")"
ok 'create: andon issue start が求める予約キーか profile が足りなければ、次の1手にそれを書く kanban set の行を出す'
ce0=$'# CE brief\n完了条件: 文書\n'
ce2=$("$andon" issue create 'CE brief' --repo github.com/example/app --profile chief-engineer --brief - --json review=on estimate=small <<<"$ce0" | jq -r .id)
printf '%s\n' "$ce0" > "$tmp/ce-brief"
"$andon" issue start "$ce2" --dry-run --json > "$tmp/ce-dry" || die "Chief Engineer の課題の start --dry-run が落ちた: $(cat "$tmp/ce-dry")"
cmp -s "$tmp/ce-brief" "kanban/issues/$ce2/brief.md" && [ "$(jq -r .brief "$tmp/ce-dry")" = "$(cat "$tmp/ce-brief")" ] \
  || die "Chief Engineer の課題の依頼書を変えた: $(cat "kanban/issues/$ce2/brief.md")"
ok 'create・start: Chief Engineer の課題の依頼書は変えない（A10）'
# Chief Engineer の文書から切った課題は、文書の PR が main に入る（Chief Engineer の課題が done になる）まで起動しない。
# 根拠の形: parent も after も持たず、依頼書が「PR #<n>。まだ main に無ければその branch で読む」と文書の PR を指す課題
mkdir -p "kanban/issues/$ce2/library"
jq -n '{pr: "https://github.com/example/app/pull/956"}' > "kanban/issues/$ce2/library/report.json"
kanban set "$ce2" branch=demo/ce-doc >/dev/null
cut_doc() { # cut_doc <タイトル> <依頼書の1行> [create の旗…]: 起動できる予約キーをそろえて課題を足し、id を出す
    "$andon" issue create "$1" --repo github.com/example/app --profile claude --brief - --json "${@:3}" \
      review=off estimate=small must_fix=major merge=person <<<"# $1"$'\n'"$2" | jq -r .id
}
dn=$(cut_doc 'Cut by number' 'なぜ: ADR-0080（`docs/adr/0080-x.md`。PR #956。まだ main に無ければその branch で読む）の切る案の 1。')
du=$(cut_doc 'Cut by url' '手がかり: https://github.com/example/app/pull/956 の文書。')
dp=$(cut_doc 'Cut by parent' '手がかり: 文書の節。' --parent "$ce2")
db=$(cut_doc 'Cut by branch' '手がかり: 文書は demo/ce-doc の branch で読む。')
dx=$(cut_doc 'Not cut' '手がかり: #9561 と PR #95 と https://github.com/example/app/pull/9560 は別の PR。')
cepr=https://github.com/example/app/pull/956
expect_fail "$dn は Chief Engineer の課題 $ce2（CE brief）の文書から切った課題（依頼書か links が文書の PR $cepr を指す）。文書の PR $cepr が main に入る前は起動しない" \
  "$andon" issue start "$dn" --dry-run
expect_fail "依頼書か links が文書の PR $cepr を指す" "$andon" issue start "$du" --dry-run
expect_fail "parent が $ce2" "$andon" issue start "$dp" --dry-run
expect_fail "依頼書か links が文書の branch demo/ce-doc を指す" "$andon" issue start "$db" --dry-run
"$andon" issue start "$dx" --dry-run --json | jq -e '[.checks[] | select(.name == "design" and .result == "ok")] | length == 1' >/dev/null \
  || die "文書の PR を指さない課題を断った: $("$andon" issue start "$dx" --dry-run 2>&1)"
# links だけが文書の PR を指す課題と、after に Chief Engineer の課題を持つ課題も断る（after は queued から積む道も止める）
kanban set "$dx" "links=$cepr" >/dev/null
expect_fail "依頼書か links が文書の PR $cepr を指す" "$andon" issue start "$dx" --dry-run
kanban set "$dx" links= "after=$ce2" status=queued >/dev/null
expect_fail "after に $ce2 がある" "$andon" issue start "$dx" --dry-run
# PR の指し方の変種（https の無い URL・http・大文字・PR <番号>・<owner>/<repo>#<番号>）も断り、色や実体の #<番号> と、前の部分が同じ別の branch は断らない
design_ok() { "$andon" issue start "$1" --dry-run --json | jq -e '[.checks[] | select(.name == "design" and .result == "ok")] | length == 1' >/dev/null \
  || die "$2: $("$andon" issue start "$1" --dry-run 2>&1)"; }
dvs=()
for b in 'github.com/example/app/pull/956 を読む。' 'http://GitHub.com/Example/App/pull/956 を読む。' 'PR 956 の branch で読む。' 'Example/App#956 の文書。'; do
    d=$(cut_doc 'Cut variant' "手がかり: $b"); dvs+=("$d")
    expect_fail "依頼書か links が文書の PR $cepr を指す" "$andon" issue start "$d" --dry-run
done
dq=$(cut_doc 'Not cut either' '手がかり: 色は #956abc、実体は &#956; 、別の branch は demo/ce-doc-2。')
design_ok "$dq" '色・実体の #<番号> か、前の部分が同じ別の branch で断った'
# 孫（文書から切った課題を parent に持つ課題）も断る。parent の無いレビュアーのプロファイルの課題も見る。parent のあるレビュアーの課題はレビュアーの理由で断る
dg=$(cut_doc 'Grandchild' '手がかり: 親の続き。' --parent "$dp")
expect_fail "parent をたどると $ce2" "$andon" issue start "$dg" --dry-run
dr=$(kanban add 'Odd reviewer' --repo github.com/example/app --profile codex-review --brief - <<<$'# Odd reviewer\nPR #956 を読む。')
expect_fail "依頼書か links が文書の PR $cepr を指す" "$andon" issue start "$dr" --dry-run
drv=$(kanban add 'CE review' --repo github.com/example/app --profile codex-review --parent "$ce2" --brief - <<<'# CE review')
expect_fail "$ce2 のレビュアーの課題" "$andon" issue start "$drv" --dry-run
# 別の repo の課題は #<番号> だけでは断らず、<owner>/<repo>#<番号> なら断る
do1=$(kanban add 'Other short' --profile claude --brief - <<<$'# Other short\n#956 を読む。'); kanban set "$do1" repo=github.com/example/other >/dev/null
expect_fail 'kanban の config.yaml の repos に無い' "$andon" issue start "$do1" --dry-run
do2=$(kanban add 'Other long' --profile claude --brief - <<<$'# Other long\nexample/app#956 を読む。'); kanban set "$do2" repo=github.com/example/other >/dev/null
expect_fail "依頼書か links が文書の PR $cepr を指す" "$andon" issue start "$do2" --dry-run
# 読めない report.json と issue.yaml は、空と取り違えずに断る
cp "kanban/issues/$ce2/library/report.json" "$tmp/ce-report"; echo '{' > "kanban/issues/$ce2/library/report.json"
expect_fail "$ce2 の report.json が読めない" "$andon" issue start "$dq" --dry-run
cp "$tmp/ce-report" "kanban/issues/$ce2/library/report.json"
cp "kanban/issues/$dq/issue.yaml" "$tmp/dq-yaml"; echo ': [' > "kanban/issues/$dq/issue.yaml"
expect_fail "$dq の issue.yaml が読めない" "$andon" issue start "$dx" --dry-run
cp "$tmp/dq-yaml" "kanban/issues/$dq/issue.yaml"
# Chief Engineer の課題そのものは文書の理由で断らない（branch を書いたので、このあとの起動済みの確かめが断る）
expect_fail "$ce2 は起動済み" "$andon" issue start "$ce2" --dry-run
as t5 kanban done "$ce2" >/dev/null
# done は文書が main に入った印にならない（マージせずに andon issue finish で片付けられる）。結果の記録（outcome.json）か、無ければ GitHub の PR の状態で確かめる
gh_scene 'Chief Engineer の文書の PR のマージ'
echo OPEN > "$tmp/prstate"
expect_fail "$ce2 は片付いたが、文書の PR $cepr はマージされていない" "$andon" issue start "$dn" --dry-run
expect_fail "parent が $ce2）。$ce2 は片付いたが" "$andon" issue start "$dp" --dry-run
echo CLOSED > "$tmp/prstate"
expect_fail "はマージされていない" "$andon" issue start "$dg" --dry-run
echo MERGED > "$tmp/prstate"
design_ok "$dn" '文書の PR がマージされたのに断った'
# 結果の記録は片付けたときに1回だけ書くので、merged でない記録（open・none・closed・壊れた記録）のあとは GitHub の今の状態で決める
for o in '{"result": "open"}' '{"result": "none"}' '{"result": "closed"}' '{'; do
    printf '%s\n' "$o" > "kanban/issues/$ce2/library/outcome.json"
    echo OPEN > "$tmp/prstate"
    expect_fail "$ce2 は片付いたが、文書の PR $cepr はマージされていない" "$andon" issue start "$dp" --dry-run
    echo MERGED > "$tmp/prstate"
    design_ok "$dp" "結果の記録が $o のまま GitHub でマージされたのに断った"
done
rm "kanban/issues/$ce2/library/outcome.json"
# 片付いた Chief Engineer の課題でも、report.json が読めなければ、依頼書が番号か links だけで文書の PR を指すかを確かめられないので断る
cp "kanban/issues/$ce2/library/report.json" "$tmp/ce-report"; echo '{' > "kanban/issues/$ce2/library/report.json"
expect_fail "Chief Engineer の課題 $ce2 の report.json が読めない" "$andon" issue start "$dn" --dry-run
expect_fail "Chief Engineer の課題 $ce2 の report.json が読めない" "$andon" issue start "$dq" --dry-run
cp "$tmp/ce-report" "kanban/issues/$ce2/library/report.json"
gh_restore
expect_fail "$ce2 の文書の PR $cepr がマージされたか確かめられない" "$andon" issue start "$dn" --dry-run
echo '{' > "kanban/issues/$ce2/library/outcome.json"
expect_fail "$ce2 の文書の PR $cepr がマージされたか確かめられない" "$andon" issue start "$dn" --dry-run
design_ok "$dq" '文書を指さない課題を、片付いた Chief Engineer の課題で断った'
echo '{"result": "merged"}' > "kanban/issues/$ce2/library/outcome.json"
for d in "$dn" "$du" "$dp" "$db"; do
    "$andon" issue start "$d" --dry-run --json | jq -e '[.checks[] | select(.name == "design" and .result == "ok")] | length == 1' >/dev/null \
      || die "文書の PR が main に入った（Chief Engineer の課題が done）のに $d を断った: $("$andon" issue start "$d" --dry-run 2>&1)"
done
design_ok "$dg" '文書の PR が main に入ったのに孫を断った'
for d in "$dn" "$du" "$dp" "$db" "$dx" "${dvs[@]}" "$dq" "$dg" "$dr" "$drv" "$do1" "$do2"; do as t5 kanban done "$d" >/dev/null; done
ok 'start: Chief Engineer の課題が done でない間、その文書から切った課題（parent・after・依頼書か links が文書の PR の URL か #<番号> か branch を指す）は起動しない。done になっても、文書の PR がマージされた（outcome.json か GitHub）と確かめられるまで起動しない'

# ルーチンが足した課題（log.jsonl に by: routine:<名前>・fired の行）は、Chief of Staff の端末で打てば、無い予約キーを既定で書いてから起動する。
# --dry-run は書かない。ほかの端末で打てば今までどおり断る
mkdir -p kanban/routines
printf 'title: "Upkeep"\nprofile: claude\nbrief: |\n  # Upkeep\nschedule: "0 0 1 1 *"\n' > kanban/routines/upkeep.yaml
s13=$(kanban routine run upkeep | sed -n 's/^upkeep: added //p')
[ -n "$s13" ] && [ "$(field "$s13" routine)" = upkeep ] && [ -z "$(field "$s13" review)$(field "$s13" estimate)" ] || die "ルーチンが課題を足さない: $s13"
before=$(wc -l < kanban/log.jsonl)
"$andon" issue start "$s13" --dry-run --json | jq -e '.fill == ["review=off", "estimate=medium"]' >/dev/null \
  || die "dry-run が埋めるキー: $("$andon" issue start "$s13" --dry-run 2>&1)"
[ "$(wc -l < kanban/log.jsonl)" = "$before" ] || die 'dry-run が kanban を書いた'
HC_TERMINAL_ID=t7 expect_fail '無い・知らない値: review・estimate。' "$andon" issue start "$s13"
"$andon" issue start "$s13" >/dev/null || die "ルーチンが足した課題を起動できない: $(cat "$tmp/err" 2>/dev/null)"
[ "$(field "$s13" status)" = doing ] && [ "$(field "$s13" review)" = off ] && [ "$(field "$s13" estimate)" = medium ] \
  && jq -e --arg id "$s13" 'select(.id == $id and .change.review == "off" and .change.estimate == "medium") | .by == "terminal:t5"' kanban/log.jsonl >/dev/null \
  || die "既定を Chief of Staff の端末で書いていない: $(kanban show "$s13" --json | jq -c .issue)"
ok 'start: ルーチンが足した課題は、Chief of Staff の端末で打てば無い予約キーを既定で書いてから起動する（--dry-run は書かない。ほかの端末では断る）'

# hc run が落ちたら、作った worktree と branch を戻す
s4=$(kanban add 'Run fails' --repo github.com/example/app --profile codex --brief - <<<'# x')
keys "$s4"
echo 1 > "$tmp/hc/run-rc"
expect_fail 'hc run に失敗' "$andon" issue start "$s4"
rm "$tmp/hc/run-rc"
[ ! -e "$ANDON_WORKSPACE/.worktrees/app/demo-$s4" ] && ! git -C "$appdir" show-ref --quiet "refs/heads/demo/$s4-run-fails" \
  && [ "$(field "$s4" status)" = todo ] && [ -z "$(field "$s4" branch)$(field "$s4" worktree)" ] || die "戻していない: $(kanban show "$s4" --json | jq -c .issue)"
[ "$(nlaunch "$s4")" = 0 ] || die "起動できなかったのに起動の記録を書いた: $(cat "$(launches "$s4")")"
# パッケージの置き場の1ファイルを手で書き換えてから起動する（受け入れ条件 4）
echo '手で足した行' >> "$ANDON_HOME/skills/worker/SKILL.md"
"$andon" issue start "$s4" >/dev/null || die 'やり直せない'
git -C "$src" show "$pkgc:package/skills/worker/SKILL.md" > "$ANDON_HOME/skills/worker/SKILL.md"
[ "$(nlaunch "$s4")" = 1 ] || die "やり直した start の起動の記録が1件でない"
jq -e '.drift == true and .package.drift == true and (.drift_reasons | index("パッケージ: 中身が焼いたときと違う（手で書き換えた・足した・消した）") != null)
  and .harness == {name: "codex", version: "codex-cli 9.9.9"} and .session == null and .memory_index == null and .command == null' "$(launches "$s4")" >/dev/null \
  || die "置き場を書き換えた起動の記録: $(cat "$(launches "$s4")")"
emit "$(launches "$s4")" launch-drift.json
ok 'start: 起動できなかったら起動の記録を書かない。パッケージの置き場の1ファイルを書き換えて起動すると食い違いの印が立つ（ADR-0028 受け入れ条件 4）。Codex は session・memory の目録が null、読めない起動行も null'
grep -q "issue=$s4 " "$tmp/hc/log" || die 'やり直した start が hc run を打っていない'
! grep -q 'session=' <<<"$(grep "issue=$s4 " "$tmp/hc/log")" || die 'Codex 系の start がセッションの id を渡した（Codex は決める口が無い）'
ok 'start: hc run が落ちたら worktree・branch・kanban の欄を戻す（やり直せる）'

# 最初のメッセージが届かない（信頼の画面など）
s5=$(kanban add 'Trust prompt' --profile claude --brief - <<<'# x')   # repo の無い課題: issues/<id>/ で起動する
HC_TERMINAL_ID=t5 kanban set "$s5" review=off estimate=small >/dev/null   # PR を出さない課題は must_fix・merge を求めない
echo false > "$tmp/hc/first"
rc=0; "$andon" issue start "$s5" >"$tmp/out" 2>"$tmp/err" || rc=$?
rm "$tmp/hc/first"
[ "$rc" = 3 ] || die "rc=$rc $(cat "$tmp/err")"
addr=$(field "$s5" agent)
grep -q "に最初のメッセージが届いていない: trust prompt。kanban は doing・agent $addr のまま.*dispatcher が見回りで送り直す（.*急ぐときだけ手で: hc send $addr '課題 \`demo/$s5\`。" "$tmp/err" \
  && [ "$(field "$s5" status)" = doing ] || die "案内: $(cat "$tmp/err")"
grep -q "^label $addr first_message.sent=false\$" "$tmp/hc/log" || die 'dispatcher に預けるラベルを付けていない'
grep -q "^run .*--cwd $PWD/kanban/issues/$s5 claude " "$tmp/hc/log" || die 'repo の無い課題の cwd が issues/<id>/ でない'
ok 'start: 最初のメッセージが届かなければ終了コード 3・端末にラベル first_message.sent=false（dispatcher が送り直す）と急ぐとき用の hc send（kanban は doing・agent はその端末）。repo の無い課題は issues/<id>/ で'
jq -e --arg a "$addr" '.repo == null and .terminal == $a and .role == "worker"' "$(launches "$s5")" >/dev/null || die "repo の無い課題の起動の記録: $(cat "$(launches "$s5")")"
emit "$(launches "$s5")" launch-norepo.json
ok 'start: 最初のメッセージが届かなくても起きた端末の起動の記録は書く。repo の無い課題は repo が null'

# 受け取られていない問いがあれば、finish は何も消さずに止まる（片付けは全部か無し。A-0002・A-0001 の repro-b1）。
# 消してから kanban done に断られると、doing のまま端末が死に、dispatcher の resume がやめた課題で担当を起動し直す
s11=$(kanban add 'Cancel me' --repo github.com/example/app --profile claude --brief - <<<'# x')
keys "$s11"
"$andon" issue start "$s11" >/dev/null
wt11=$(field "$s11" worktree); br11=$(field "$s11" branch); a11=$(field "$s11" agent)
HC_TERMINAL_ID=$a11 "$andon" issue ask "$s11" - <<<'{"kind":"users","question":"どちらにするか","options":[{"label":"A","pick":true},{"label":"B"}],"from":"issue"}' >/dev/null
checked() { # checked <タイトル>: finish が断り、端末・worktree・branch・kanban がそのまま
    : > "$tmp/hc/log"
    expect_fail "$1" "$andon" issue finish "$s11"
    ! grep -q '^kill \|^rm ' "$tmp/hc/log" || die "断る finish が端末を消した: $(cat "$tmp/hc/log")"
    [ -d "$wt11" ] && git -C "$appdir" show-ref --quiet "refs/heads/$br11" && grep -q "^$a11 " "$tmp/hc/live" \
      && [ "$(field "$s11" status)" = doing ] && [ "$(field "$s11" agent)" = "$a11" ] && [ "$(field "$s11" worktree)" = "$wt11" ] \
      || die "断る finish が片付けかけを残した: $(kanban show "$s11" --json | jq -c .issue)"
}
checked "$s11#1（open）"
kanban answer "$s11#1" A >/dev/null
checked "$s11#1（answered）"
# `kanban done`（closing）も同じ問いで断る（確かめの形が食い違わない）
expect_fail 'questions not received' kanban done "$s11"
kanban received "$s11#1" >/dev/null
# レビュアーの子課題の問いでも、親の finish は何も消さない（子を片付けてから親で止まる、をしない）
r11=$(kanban add 'Review' --parent "$s11" --profile codex-review --brief - <<<'# x')
kanban ask "$r11" 'どちらか' >/dev/null
checked "$r11#1（open）"
[ "$(field "$r11" status)" != done ] || die '子課題を done にした'
kanban answer "$r11#1" x >/dev/null; kanban received "$r11#1" >/dev/null
"$andon" issue finish "$s11" >/dev/null || die '問いを受け取ったあとの finish が通らない'
[ ! -e "$wt11" ] && [ "$(field "$s11" status)" = done ] && [ "$(field "$r11" status)" = done ] && ! grep -q "^$a11 " "$tmp/hc/live" "$tmp/hc/finished" \
  || die "受け取ったあとに片付かない: $(kanban show "$s11" --json | jq -c .issue)"
ok 'finish: 課題かレビュアーの子課題に受け取られていない問い（open・answered）があれば、端末・worktree・branch・kanban に触らずに止まる（`kanban done` と同じ確かめ。受け取れば片付く）'

# start が作ったものを finish が片付ける
: > "$tmp/hc/log"
"$andon" issue finish "$s1" >/dev/null
# get は、端末を止める前に端末の印（HC_SCOPE）を読む1回、label はその印を端末に控える1回（端末が残したプロセスを止めるため）
# finish は端末を kill・rm するだけで、Space と tab は閉じない（空になって消えるのに任せる。ADR-0002 決めたこと 3）
[ -z "$(grep -v '^ls \|^get [^ ]* --json$\|^label [^ ]* scope=\|^kill \|^rm ' "$tmp/hc/log")" ] || die "finish が get・label・kill・rm（と ls）のほかに hc を打った: $(cat "$tmp/hc/log")"
[ ! -e "$wt" ] && ! git -C "$appdir" show-ref --quiet "refs/heads/$br" && [ "$(field "$s1" status)" = done ] && ! grep -q " $s1\$" "$tmp/hc/live" "$tmp/hc/finished" \
  || die "finish で片付かない: $(kanban show "$s1" --json | jq -c .issue)"
ok 'start が作った worktree・branch・端末を finish が片付ける（ラベルに触らない。hc は ls・kill・rm だけ）'

# 旧の置き場（~/.herdr/worktrees。ADR-0012 の前に起きた課題）の値の課題も finish が片付ける
s10=$(kanban add 'Old home' --repo github.com/example/app --profile claude --brief - <<<'# x')
owt=$HOME/.herdr/worktrees/app/demo-$s10
git -C "$appdir" worktree add -q -b "demo/$s10-old-home" "$owt" origin/main
kanban set "$s10" "branch=demo/$s10-old-home" "worktree=$owt" >/dev/null
(cd "$owt" && HC_TERMINAL_ID=t77 kanban start "$s10" >/dev/null)
"$andon" issue finish "$s10" >/dev/null || die "旧の置き場の課題を finish できない"
[ ! -e "$owt" ] && ! git -C "$appdir" show-ref --quiet "refs/heads/demo/$s10-old-home" && [ "$(field "$s10" status)" = done ] \
  || die "旧の置き場の worktree が片付かない: $(kanban show "$s10" --json | jq -c .issue)"
ok 'finish: 旧の置き場（~/.herdr/worktrees/<repo 名>/<slug>-<id>）の値の課題も片付ける'

# finish の書き戻し（ADR-0011 決めたこと 15・19、ADR-0026 決めたこと 9）: write_back: true の出所（github-issues。repo が無ければ repos の全部）の
# issue の URL を links に持つ課題の finish で、その issue に1コメント（結果と PR の URL。課題 id は書かない）を1回だけ書く。状態は変えない（gh は issue comment だけ）
setsignals() {
  jq --argjson s "$1" '.signals = $s' "$tmp/plant/projects/demo/project.json" > "$tmp/p.json" && cp "$tmp/p.json" "$tmp/plant/projects/demo/project.json"
  GIT_AUTHOR_EMAIL=owner@example.com git -C "$tmp/plant" commit -qam "signals: $1"
}
wbissue() {  # wbissue <タイトル> <links…>: links と report.json の pr を持つ、repo の無い課題
  local x; x=$(kanban add "$1" --profile claude); shift
  kanban set "$x" "links=$(IFS=,; echo "$*")" >/dev/null
  mkdir -p "kanban/issues/$x/library"; jq -n --arg pr "$pr" '{pr: $pr}' > "kanban/issues/$x/library/report.json"
  echo "$x"
}
rm -f "$tmp/gh-issue" "$tmp/gh-body"
setsignals '[{"source": "github-issues", "weight": "later", "write_back": true}]'
iss=https://github.com/example/app/issues/3
w1=$(wbissue 'Write back' "$iss" "$iss" https://github.com/example/other/issues/4 https://example.com/x)
gh_scene 'finish の書き戻し（PR の状態は $tmp/prstate）'
echo MERGED > "$tmp/prstate"
"$andon" issue finish "$w1" > "$tmp/out" || die "write_back の課題を finish できない"
[ "$(field "$w1" status)" = done ] && [ "$(cat "$tmp/gh-issue")" = "comment $iss" ] || die "1コメントでない・repos に無い repo にも書いた・状態に触れた: $(cat "$tmp/gh-issue")"
[ "$(cat "$tmp/gh-body")" = "$(printf 'この Issue に対応する変更がマージされた。\nPR: %s' "$pr")" ] || die "マージの本文が違う: $(cat "$tmp/gh-body")"
grep -q "$w1" "$tmp/out" && ! grep -qE '[A-Z]-[0-9]{4}|課題' "$tmp/gh-body" || die "外の Issue への本文に課題番号: $(cat "$tmp/gh-body")"
grep -q "$w1 の結果を $iss に書いた" "$tmp/out" || die "書いたことを出していない: $(cat "$tmp/out")"
expect_fail "$w1 は done" "$andon" issue finish "$w1"
[ "$(wc -l < "$tmp/gh-issue")" = 1 ] || die '2回目の finish で書いた'
ok 'finish: write_back: true の出所の issue に1コメント（マージされた・PR の URL。課題番号は書かない）を1回だけ書く（状態は変えない。repos に無い repo・トラッカーでない links には書かない。ADR-0011 受け入れ条件 13・ADR-0026 A7）'

: > "$tmp/gh-issue"; : > "$tmp/gh-body"
echo CLOSED > "$tmp/prstate"
setsignals '[{"source": "github-issues", "repo": "github.com/example/app", "weight": "later", "write_back": true}]'
w2=$(wbissue 'Closed' "$iss")
"$andon" issue finish "$w2" >/dev/null
[ "$(cat "$tmp/gh-issue")" = "comment $iss" ] && [ "$(cat "$tmp/gh-body")" = "$(printf 'この Issue に対応する変更は、マージされずに閉じられた。\nPR: %s' "$pr")" ] || die "閉じた PR の結果: $(cat "$tmp/gh-body")"
! grep -qE '[A-Z]-[0-9]{4}|課題' "$tmp/gh-body" || die "外の Issue への本文に課題番号: $(cat "$tmp/gh-body")"
ok 'finish: マージされずに閉じた PR は「閉じられた」と書く（出所の repo を書いたときはその repo の issue に。課題番号は書かない）'

: > "$tmp/gh-issue"; : > "$tmp/gh-body"
w6=$(wbissue 'No PR' "$iss")
echo '{}' > "kanban/issues/$w6/library/report.json"
"$andon" issue finish "$w6" >/dev/null
[ "$(cat "$tmp/gh-issue")" = "comment $iss" ] && [ "$(cat "$tmp/gh-body")" = 'この Issue に対応する作業は、変更（PR）を作らずに終えた。' ] || die "PR の無い課題の本文: $(cat "$tmp/gh-body")"
grep -q 'この Issue' "$tmp/gh-body" && ! grep -qE "$w6|課題" "$tmp/gh-body" || die "外の Issue への本文に課題番号: $(cat "$tmp/gh-body")"
ok 'finish: PR の無い課題は「変更を作らずに終えた」と書く（課題番号は書かない。ADR-0026 A7）'

for sig in '[{"source": "github-issues", "weight": "later", "write_back": false}]' \
           '[{"source": "github-issues", "weight": "later"}]' \
           '[{"source": "github-ci", "weight": "now", "write_back": true}]'; do
  : > "$tmp/gh-issue"
  setsignals "$sig"
  w3=$(wbissue 'No write back' "$iss")
  "$andon" issue finish "$w3" >/dev/null
  [ "$(field "$w3" status)" = done ] && [ ! -s "$tmp/gh-issue" ] || die "write_back が true の github-issues でないのに書いた（$sig）: $(cat "$tmp/gh-issue")"
done
ok 'finish: write_back が無い・false・github-issues でない出所なら書かない'

: > "$tmp/gh-issue"
setsignals '[{"source": "github-issues", "weight": "later", "write_back": true}]'
w5=$(wbissue 'PR still open' "$iss")
echo OPEN > "$tmp/prstate"
"$andon" issue finish "$w5" > "$tmp/out" 2>/dev/null || die 'PR が OPEN だと finish が落ちた'
[ "$(field "$w5" status)" = done ] && [ ! -s "$tmp/gh-issue" ] && grep -q "トラッカーへ書けなかった（PR が MERGED でも CLOSED でもない" "$tmp/out" || die "OPEN の PR で書いた・言わない: $(cat "$tmp/out")"
ok 'finish: PR が OPEN（MERGED でも CLOSED でもない）なら「閉じ」と書かずに1行出す（レビュー A-0030-r1）'
w4=$(wbissue 'PR unreadable' "$iss")
gh_restore   # 初めの形は prstate が無い（PR の状態を読めない）
"$andon" issue finish "$w4" > "$tmp/out" 2>/dev/null || die 'PR が読めないと finish が落ちた'
[ "$(field "$w4" status)" = done ] && [ ! -s "$tmp/gh-issue" ] && grep -q "トラッカーへ書けなかった（PR を読めない" "$tmp/out" || die "PR が読めないのに書いた・言わない: $(cat "$tmp/out")"
ok 'finish: PR の状態が読めなければ書かずに1行出す（結果を書き違えない。片付けは戻さない）'

# resume: 止まった担当を同じ worktree でセッションの続きから起動する（ADR-0012 決めたこと 1・3・7・11・13。受け入れ条件 1・2・3・5）
r1=$(kanban add 'Resume me' --repo github.com/example/app --profile claude --brief - <<<'# Resume me')
keys "$r1"
expect_fail "は todo" "$andon" issue resume "$r1" --dry-run
"$andon" issue start "$r1" >/dev/null
sess=$(field "$r1" session); a1=$(field "$r1" agent); rwt=$ANDON_WORKSPACE/.worktrees/app/demo-$r1; rbr=demo/$r1-resume-me
[[ $sess =~ ^[0123456789a-f]{8}-[0123456789a-f]{4}-4[0123456789a-f]{3}-[89ab][0123456789a-f]{3}-[0123456789a-f]{12}$ ]] && grep -q -- "--label session=$sess --cwd $rwt claude " <<<"$(grep "issue=$r1 " "$tmp/hc/log")" \
  || die "start が Claude 系にセッションの id を渡して kanban に書いていない: session=$sess $(grep "issue=$r1 " "$tmp/hc/log")"
ok 'start: Claude 系はセッションの id を決めてラベル session で渡し、kanban の session に書く（Codex 系は渡さない）'
r1first=$(head -n 1 "$(launches "$r1")")
expect_fail "端末 $a1 がもう動いている" "$andon" issue resume "$r1" --dry-run
ok 'resume --dry-run: todo・端末が動いている課題では理由を言って止まる'

# 起き直し: 端末は素のシェルで戻り、worktree は消えた（.git/worktrees の登録は残る）
# 起動のときに控えた印（ラベル scope）を持つ。印を読めない素のシェルは、resume が止めずに断る（go test の internal/issue が見る）
echo '{"state":"live","argv":["/bin/bash"],"foreground":{"argv":["/bin/bash"]},"labels":{"scope":"andon-test-a1"}}' > "$tmp/hc/get-$a1"
rm -rf "$rwt"
expect_fail "セッション $sess の記録が無い" "$andon" issue resume "$r1" --dry-run
expect_fail "の記録が無い" "$andon" issue resume "$r1"
[ "$(field "$r1" agent)" = "$a1" ] && [ ! -e "$rwt" ] && ! grep -q "^run .*issue=$r1 .*claude-resume" "$tmp/hc/log" || die '記録が無いのに起動したか kanban・worktree を変えた'
ok 'resume: Claude のセッションの記録が無ければ、起動せず kanban も worktree も変えずに非 0'
mkdir -p "$HOME/.claude/projects/-x" && : > "$HOME/.claude/projects/-x/$sess.jsonl"
hcn=$(wc -l < "$tmp/hc/log"); before=$(wc -l < kanban/log.jsonl)
"$andon" issue resume "$r1" --dry-run --json > "$tmp/dry" || die "resume --dry-run が落ちた"
! grep -qv '^get \|^ls ' < <(tail -n +"$((hcn + 1))" "$tmp/hc/log") &&[ "$(wc -l < kanban/log.jsonl)" = "$before" ] && [ ! -e "$rwt" ] \
  || die "resume --dry-run が読むほかに hc を打ったか何かを作った: $(tail -n +"$((hcn + 1))" "$tmp/hc/log")"
jq -e --arg wt "$rwt" --arg br "$rbr" --arg s "$sess" --arg a "$a1" '.dry_run and .template == "claude-resume" and .agent == $a and .agent_state == "bare_shell"
  and .worktree == $wt and .cwd == $wt and .branch == $br and .restore == "add" and .session == $s and (.labels | index("session=" + $s) != null)
  and (.first_message | test("^\\[resume\\] 課題 `[^`]*` の続き。セルが起き直した。worktree は同じ場所に戻した。`kanban list` と git で今の状態を確かめ、続きから。"))' "$tmp/dry" >/dev/null \
  || die "resume --dry-run の計画: $(cat "$tmp/dry")"
ok 'resume --dry-run: doing で素のシェルの課題は、worktree のパス・branch・起動する template・cwd・session・最初のメッセージの計画を出す（hc は読むだけ）'

: > "$tmp/hc/log"
HC_TERMINAL_ID=t5 kanban set "$r1" estimate=large >/dev/null   # 起動のあとに変えた値は、次に起動する resume が依頼書の欄に写す（ADR-0053 決めたこと 19）
"$andon" issue resume "$r1" > "$tmp/out" || die "resume が落ちた: $(cat "$tmp/out")"
grep -qx -- '- Estimate: 大' "kanban/issues/$r1/brief.md" && ! grep -q 'Estimate: 小' "kanban/issues/$r1/brief.md" \
  || die "resume が依頼書の Settings 欄を予約キーから書き直していない: $(cat "kanban/issues/$r1/brief.md")"
ok 'resume: 起き直す前に、依頼書の Settings 欄を予約キーから書き直す（ADR-0053 決めたこと 19）'
a2=$(field "$r1" agent)
[ -d "$rwt" ] && [ "$(git -C "$rwt" rev-parse --abbrev-ref HEAD)" = "$rbr" ] || die "worktree が戻っていない: $(cat "$tmp/out")"
[ "$a2" != "$a1" ] && [ "$(field "$r1" status)" = doing ] && [ "$(field "$r1" session)" = "$sess" ] && [ "$(field "$r1" worktree)" = "$rwt" ] \
  || die "kanban: $(kanban show "$r1" --json | jq -c .issue)"
order=$(grep -n "^keep $a1 --off\|^kill $a1\|^rm $a1\|^run " "$tmp/hc/log" | cut -d: -f2 | cut -d' ' -f1 | tr '\n' ' ')
# 素のシェルは止めるが消さない（finish が終わった端末として引き、控えた印で前の端末が残したプロセスを止める）
[ "$order" = "keep kill run " ] || die "素のシェルを止めてから起動していないか、消した: $(cat "$tmp/hc/log")"
grep -q "^run --json --bg --outlive-parent --no-notify --name demo-$(tr A-Z a-z <<<"$r1") --label project=demo --label issue=$r1 --label title=Resume me --label herdr.space=andon-demo-$r1 --label herdr.tab=andon-demo-$r1 --label session=$sess --cwd $rwt claude-resume \[resume\] 課題 \`demo/$r1\` の続き。" "$tmp/hc/log" \
  || die "hc run の形: $(grep ^run "$tmp/hc/log")"
jq -e --arg id "$r1" --arg a "$a2" 'select(.id == $id and .change.agent == $a) | .by == "terminal:t5"' kanban/log.jsonl >/dev/null || die 'kanban の agent を新しい端末にしていない'
# 何をしたかの1行のあとに次の1手の行（ADR-0053 決めたこと 14・受け入れ条件 A12）
grep -q "^andon issue: $r1 を $a2（.*）で続きから起動した。" "$tmp/out" \
  && [ "$(tail -n 1 "$tmp/out")" = "andon issue: 次: 報告と問いは dispatcher が届ける（止まれば dispatcher が1回起動し直す）。流れは andon issue trace $r1 --project demo で見る" ] \
  || die "resume が何をしたかと次の1手（andon issue trace）を出さない: $(cat "$tmp/out")"
ok 'resume: worktree を同じパスに branch で戻し、素のシェルを止め（消さない）、同じ名前・ラベルで <profile>-resume を起動し、届いてから kanban の agent を書く（doing のまま・session は同じ）'
r1rec=$(launches "$r1")
[ "$(nlaunch "$r1")" = 2 ] && [ "$(head -n 1 "$r1rec")" = "$r1first" ] || die "起動し直しで起動の記録が2件にならないか、1件目が変わった: $(cat "$r1rec")"
tail -n 1 "$r1rec" | jq -e --arg a "$a2" --arg s "$sess" '.launch == "resume" and .role == "worker" and .template == "claude-resume" and .command == "claude --model opus --effort high --resume"
  and .terminal == $a and .session == $s' >/dev/null || die "起動し直しの記録: $(tail -n 1 "$r1rec")"
tail -n 1 "$r1rec" > "$tmp/l.json"; emit "$tmp/l.json" launch-resume.json
ok 'resume: 起動の記録がもう1件増え（launch resume・template claude-resume）、前の1件は変わらない（ADR-0028 受け入れ条件 2）'

# 端末がまた消えた。worktree はあり、commit していない変更を置いた: 触らずに起動する
rm -f "$tmp/hc/get-$a1"; sed -i "/^$a2 /d" "$tmp/hc/live"
echo wip > "$rwt/wip.txt"
"$andon" issue resume "$r1" --dry-run --json | jq -e '.restore == "keep" and .agent_state == "not_found"' >/dev/null || die 'あれば keep の計画でない'
"$andon" issue resume "$r1" >/dev/null || die 'worktree があると resume できない'
[ "$(cat "$rwt/wip.txt")" = wip ] && [ "$(git -C "$rwt" status --porcelain)" = '?? wip.txt' ] || die 'commit していない変更に触った'
ok 'resume: worktree があれば（commit していない変更があっても）触らずに起動する。端末が無い（not_found）でも起動する'

# 最初のメッセージが届かない: 起動した端末を片付け、kanban を変えずに非 0
a3=$(field "$r1" agent); sed -i "/^$a3 /d" "$tmp/hc/live"
echo false > "$tmp/hc/first"
expect_fail "最初のメッセージが届かない" "$andon" issue resume "$r1"
rm "$tmp/hc/first"
bad=t$(( $(cat "$tmp/hc/next") - 1 ))   # 最後に起動した端末
[ "$(field "$r1" agent)" = "$a3" ] && grep -q "^kill $bad\$" "$tmp/hc/log" && grep -q "^rm $bad\$" "$tmp/hc/log" \
  || die "届かなかった端末を片付けていないか kanban を変えた: agent=$(field "$r1" agent) $(tail -5 "$tmp/hc/log")"
[ "$(nlaunch "$r1")" = 3 ] || die "片付けた起動（最初のメッセージが届かない）を記録した: $(nlaunch "$r1") 件"
ok 'resume: 最初のメッセージが届かなければ、起動した端末を片付けて kanban を変えずに非 0（起動の記録も足さない）'

# --fresh: 同じ worktree で新しいセッション。最初のメッセージに前の担当の報告を読む1行
: > "$tmp/hc/log"
"$andon" issue resume "$r1" --fresh > "$tmp/out" || die "--fresh が落ちた: $(cat "$tmp/out")"
s2=$(field "$r1" session)
[ "$s2" != "$sess" ] && [[ $s2 =~ ^[0123456789a-f-]{36}$ ]] && grep -q -- "--label session=$s2 --cwd $rwt claude 課題 \`demo/$r1\`。" "$tmp/hc/log" \
  && grep -q "前の担当の報告 \`$PWD/kanban/issues/$r1/report.md\`（あれば）を読み" "$tmp/hc/log" && [ "$(cat "$rwt/wip.txt")" = wip ] \
  || die "--fresh: session=$s2 $(cat "$tmp/hc/log")"
tail -n 1 "$(launches "$r1")" | jq -e --arg s "$s2" '.launch == "fresh" and .template == "claude" and .session == $s' >/dev/null || die "--fresh の起動の記録: $(tail -n 1 "$(launches "$r1")")"
ok 'resume --fresh: template の command（resume でない）・新しい session を kanban に・最初のメッセージに report.md を読む1行。起動の記録は launch fresh'

# Codex: 記録（sessions/**/rollout-*.jsonl の先頭行 session_meta）から cwd が同じ最新の id を引く
a4=$(field "$s4" agent); cwt=$(field "$s4" worktree); sed -i "/^$a4 /d" "$tmp/hc/live"
expect_fail "の Codex の記録が無い" "$andon" issue resume "$s4"
cs=$HOME/.codex/sessions/2026/11/10; mkdir -p "$cs"
meta() { jq -cn --arg id "$1" --arg cwd "$2" --arg at "$3" '{type: "session_meta", payload: {id: $id, cwd: $cwd, timestamp: $at, base_instructions: "x"}}'; }
old=11111111-1111-7111-8111-111111111111 new=22222222-2222-7222-8222-222222222222 other=33333333-3333-7333-8333-333333333333
{ meta "$old" "$cwt" 2026-11-10T01:00:00.000Z; echo '{"type":"x"}'; } > "$cs/rollout-a.jsonl"
meta "$new" "$cwt" 2026-11-10T02:00:00.000Z > "$cs/rollout-b.jsonl"
meta "$other" /elsewhere 2026-11-10T03:00:00.000Z > "$cs/rollout-c.jsonl"
: > "$tmp/hc/log"
"$andon" issue resume "$s4" >/dev/null || die 'Codex の resume が落ちた'
[ "$(field "$s4" session)" = "$new" ] && grep -q -- "--label session=$new --cwd $cwt codex-resume \[resume\] 課題 \`demo/$s4\` の続き。" "$tmp/hc/log" \
  || die "Codex の resume: session=$(field "$s4" session) $(cat "$tmp/hc/log")"
tail -n 1 "$(launches "$s4")" | jq -e --arg s "$new" '.launch == "resume" and .template == "codex-resume" and .session == $s' >/dev/null || die "Codex の起動し直しの記録: $(tail -n 1 "$(launches "$s4")")"
ok 'resume: Codex 系は記録の先頭行から cwd が同じ最新の id を引き、codex-resume で起動し、引けた id を kanban の session に書く。無ければ非 0。起動の記録の session は引けた id'

# 旧の置き場（~/.herdr/worktrees）の値でも、その値のまま戻す
r2=$(kanban add 'Old place' --repo github.com/example/app --profile claude --brief - <<<'# x')
owt=$HOME/.herdr/worktrees/app/demo-$r2; s3=44444444-4444-4444-8444-444444444444
git -C "$appdir" worktree add -q -b "demo/$r2-old-place" "$owt" origin/main
(cd "$owt" && HC_TERMINAL_ID=t88 kanban start "$r2" >/dev/null)
kanban set "$r2" "session=$s3" >/dev/null; : > "$HOME/.claude/projects/-x/$s3.jsonl"
rm -rf "$owt"
"$andon" issue resume "$r2" >/dev/null || die '旧の置き場の値の課題を resume できない'
[ "$(git -C "$owt" rev-parse --abbrev-ref HEAD)" = "demo/$r2-old-place" ] && [ "$(field "$r2" worktree)" = "~/.herdr/worktrees/app/demo-$r2" ] \
  || die "旧の置き場に戻っていない: $(kanban show "$r2" --json | jq -c .issue)"
ok 'resume: 旧の置き場（~/.herdr/worktrees/…）の値でも、kanban の値のまま同じパスに戻す'

# 置き場の外の worktree・machine のある課題・レビュアーは止まる
r3=$(kanban add 'Elsewhere' --repo github.com/example/app --profile claude --brief - <<<'# x')
kanban set "$r3" status=doing "worktree=$tmp/elsewhere" "branch=demo/$r3" >/dev/null
expect_fail '置き場' "$andon" issue resume "$r3" --dry-run
kanban set "$r3" machine=vps >/dev/null
expect_fail 'machine=vps' "$andon" issue resume "$r3" --dry-run
[ ! -e "$tmp/elsewhere" ] || die '置き場の外に worktree を作った'
ok 'resume: 置き場の外の worktree の値・machine のある課題は理由を言って止まる'

# レビュアー: detached worktree を依頼書の commit で同じパスに戻し、cwd issues/<rev>/ で <profile>-resume を起動する（ADR-0012 決めたこと 8・13 の 5）
git -C "$appdir" commit -q --allow-empty -m reviewed; rc=$(git -C "$appdir" rev-parse HEAD); prev=$(git -C "$appdir" rev-parse HEAD~1)
rv=$(kanban add "$r1 のレビュー（2 回目）" --repo github.com/example/app --parent "$r1" --profile codex-review --round 2 --brief - <<EOF
# $r1 のレビュー（2 回目）
再レビュー: 前の回の commit $prev。見るのは \`git diff $prev..$rc\` だけ。
対象: worktree \`x\`（detached）。commit $rc。差分は \`gh pr diff x\`。
EOF
)
rvwt=$ANDON_WORKSPACE/.worktrees/app/demo-$rv; rvcwd=$PWD/kanban/issues/$rv
git -C "$appdir" worktree add -q --detach "$rvwt" "$rc"
(cd "$rvwt" && HC_TERMINAL_ID=t90 kanban start "$rv" >/dev/null)
rm -rf "$rvwt"
expect_fail "cwd $rvcwd の Codex の記録が無い" "$andon" issue resume "$rv" --dry-run
rvs=55555555-5555-7555-8555-555555555555
meta "$rvs" "$rvcwd" 2026-11-10T05:00:00.000Z > "$cs/rollout-r.jsonl"
"$andon" issue resume "$rv" --dry-run --json > "$tmp/dry" || die "レビュアーの resume --dry-run が落ちた"
jq -e --arg wt "$rvwt" --arg cwd "$rvcwd" --arg c "$rc" --arg s "$rvs" --arg id "$rv" --arg p "$r1" '.reviewer and .template == "codex-review-resume"
  and .worktree == $wt and .cwd == $cwd and .commit == $c and .restore == "add" and .branch == null and .session == $s
  and .labels == ["project=demo", "issue=\($id)", "title=\($p) のレビュー（2 回目）", "herdr.space=andon-demo-\($p)", "herdr.tab=andon-demo-\($p)", "session=\($s)"]' "$tmp/dry" >/dev/null \
  || die "レビュアーの resume の計画: $(cat "$tmp/dry")"
[ ! -e "$rvwt" ] || die 'dry-run が worktree を作った'
: > "$tmp/hc/log"
HC_TERMINAL_ID=t5 kanban set "$rv" estimate=small >/dev/null # 予約キーがあれば欄を書くので、書かないことが見える
cp "kanban/issues/$rv/brief.md" "$tmp/rv-brief"
"$andon" issue resume "$rv" > "$tmp/out" || die "レビュアーの resume が落ちた: $(cat "$tmp/out")"
cmp -s "$tmp/rv-brief" "kanban/issues/$rv/brief.md" || die "resume がレビュアーの課題の依頼書を変えた: $(cat "kanban/issues/$rv/brief.md")"
[ "$(git -C "$rvwt" rev-parse HEAD)" = "$rc" ] && ! git -C "$rvwt" symbolic-ref -q HEAD >/dev/null || die "detached worktree が commit $rc に戻っていない: $(cat "$tmp/out")"
grep -qF -- "--label session=$rvs --cwd $rvcwd codex-review-resume [resume] 課題 \`demo/$rv\` の続き。" "$tmp/hc/log" || die "レビュアーの hc run: $(grep ^run "$tmp/hc/log")"
[ "$(field "$rv" agent)" != t90 ] && [ "$(field "$rv" status)" = doing ] && [ "$(field "$rv" session)" = "$rvs" ] && [ "$(field "$rv" worktree)" = "$rvwt" ] && [ -z "$(field "$rv" branch)" ] \
  || die "レビュアーの kanban: $(kanban show "$rv" --json | jq -c .issue)"
jq -e --arg c "$rc" --arg wt "$rvwt" '.role == "reviewer" and .launch == "resume" and .repo.commit == $c and .repo.path == $wt' "$(launches "$rv")" >/dev/null \
  || die "レビュアーの起動し直しの記録: $(cat "$(launches "$rv")")"
ok 'resume: レビュアーは detached worktree を依頼書の対象の commit（前の回の commit でなく）で同じパスに戻し、cwd issues/<rev>/ で codex-review-resume を起動する。起動の記録は役 reviewer・repo の commit は対象の commit'

# レビュアーの worktree があれば触らない。claude-review は kanban の session で claude-review-resume
sed -i "/^$(field "$rv" agent) /d" "$tmp/hc/live"; echo note > "$rvwt/note.txt"
rcs=66666666-6666-4666-8666-666666666666; : > "$HOME/.claude/projects/-x/$rcs.jsonl"
kanban set "$rv" profile=claude-review "session=$rcs" >/dev/null
"$andon" issue resume "$rv" --dry-run --json | jq -e --arg s "$rcs" '.restore == "keep" and .template == "claude-review-resume" and .session == $s' >/dev/null \
  || die "claude-review の resume の計画: $("$andon" issue resume "$rv" --dry-run --json)"
"$andon" issue resume "$rv" >/dev/null && [ "$(cat "$rvwt/note.txt")" = note ] || die 'レビュアーの worktree があると resume できないか、触った'
ok 'resume: レビュアーの worktree があれば触らずに起動する。claude-review は kanban の session で claude-review-resume'

# 依頼書に対象の commit が無い・parent が無いレビュアーは止まる
r4=$(kanban add "$r1 のレビュー" --repo github.com/example/app --parent "$r1" --profile codex-review --brief - <<<'# x')
kanban set "$r4" status=doing "worktree=$ANDON_WORKSPACE/.worktrees/app/demo-$r4" >/dev/null
expect_fail '対象の commit' "$andon" issue resume "$r4" --dry-run
r6=$(kanban add 'orphan' --repo github.com/example/app --profile codex-review --brief - <<<'# x')
kanban set "$r6" status=doing >/dev/null
expect_fail 'parent が無い' "$andon" issue resume "$r6" --dry-run
ok 'resume: 依頼書に対象の commit が無い・parent の無いレビュアーは理由を言って止まる'

# Chief Engineer: ラベルは指揮側の Space（role=chief-engineer・herdr.space=andon-<slug>。ADR-0012 決めたこと 9・14）
r5=$(kanban add 'CE topic' --repo github.com/example/app --profile chief-engineer --brief - <<<'# x')
"$andon" issue start "$r5" >/dev/null
sed -i "/^$(field "$r5" agent) /d" "$tmp/hc/live"; : > "$HOME/.claude/projects/-x/$(field "$r5" session).jsonl"
"$andon" issue resume "$r5" --dry-run --json | jq -e --arg id "$r5" '.template == "chief-engineer-resume"
  and .labels[0:6] == ["role=chief-engineer", "project=demo", "issue=\($id)", "title=CE topic", "herdr.space=andon-demo", "herdr.tab=andon-demo-\($id)"]' >/dev/null \
  || die "Chief Engineer の resume の計画: $("$andon" issue resume "$r5" --dry-run --json)"
"$andon" issue resume "$r5" >/dev/null || die 'Chief Engineer の resume が落ちた'
[ "$(nlaunch "$r5")" = 2 ] && jq -s -e '[.[].role] == ["chief-engineer", "chief-engineer"] and [.[].launch] == ["start", "resume"]' "$(launches "$r5")" >/dev/null \
  || die "Chief Engineer の起動の記録: $(cat "$(launches "$r5")")"
ok 'resume: Chief Engineer は chief-engineer-resume で、指揮側の Space のラベル（role=chief-engineer）で起動する。起動の記録の役は chief-engineer'

# 鍵の場面（resume・hold・unhold）は、命令が鍵を待ったかを経った時間で決めない。前に sleep と経った時間で見ていたものを、どれも印で待つ:
#   1. 鍵を持つ側（flock）が起動して鍵を取るまでの遅れ。鍵を取ったら印を置かせ、印を待つ（hold_lock）
#   2. 鍵を持つ長さの決め打ち。放す合図を置くまで持たせる（命令が鍵に着くのが遅れても、着く前に放さない。release_lock）
#   3. 命令の起動（exec）と、鍵に着くまでの遅れ。/proc/locks に、命令が鍵を待って止まる行が出るまで待つ（lock_waited）
#   4. 経った時間で待ったかを見る判定（鍵を待たない命令も、遅ければ通る）。/proc/locks の待ちの行で見て、命令が待ちの行を
#      出さずに終われば待たなかったと落とす
#   5. 鍵を持つ側の終了コード。放したあとに wait で見る（鍵を取れずに抜けた・上限で抜けたのを見逃さない）
# 待ちの行を一度見ただけでは足りない。子（goroutine・子プロセス）に待たせて自分は先へ進む命令、少しだけ待って諦める命令、
# 先に書いてから鍵を待つ命令も、待ちの行は出す。そこで放す前に、待ちの行をさらに 10 回見るまで（0.1 秒おき。負荷の下では延びる）、
# 命令が生きていて、命令の仕事（場面ごとに渡す pending）がまだ済んでいないことを見る（still_waiting）。放したあとは仕事が
# 済んだことを見る。10 回は鍵を持つ最短の長さで、正しく待つ命令はいつまでも待つので、負荷で延びても落ちない
# （短く諦める命令を落とす向きにだけ効く）
# hold_lock <鍵のファイル>: 裏で鍵を取らせ（pid は lp）、取った印を待つ（上限 30 秒）。鍵を持つ側は放す合図まで持つ（上限 300 秒で 1 で抜ける）
hold_lock() {
    rm -f "$tmp/lock.held" "$tmp/lock.release"
    flock "$1" sh -c ': >"$1"; i=0; while [ ! -e "$2" ]; do i=$((i + 1)); [ "$i" -le 3000 ] || exit 1; sleep 0.1; done' \
        _ "$tmp/lock.held" "$tmp/lock.release" &
    lp=$!
    for _ in $(seq 300); do
        [ ! -e "$tmp/lock.held" ] || return 0
        alive "$lp" || break
        sleep 0.1
    done
    kill "$lp" 2>/dev/null || true
    die "鍵を持つ側が $1 の鍵を取らない"
}
# release_lock: 放す合図を置き、鍵を持つ側が合図で抜けた（上限で抜けていない）ことを見る
release_lock() {
    : >"$tmp/lock.release"
    wait "$lp" || die '鍵を持つ側が、放す合図の前に上限で抜けた'
}
alive() { local s; s=$(cat "/proc/$1/stat" 2>/dev/null) || return 1; s=${s##*) }; [ "${s%% *}" != Z ]; }
# descends <pid> <祖先の pid>: pid が祖先そのものか、その子孫か（as で裏に回すと subshell が挟まる。$andon が包みのスクリプトでもよい）
descends() {
    local p=$1 s
    while [ -n "$p" ] && [ "$p" -gt 1 ]; do
        [ "$p" != "$2" ] || return 0
        s=$(cat "/proc/$p/stat" 2>/dev/null) || return 1
        s=${s##*) }; s=${s#* }; p=${s%% *}
    done
    return 1
}
# waiting_now <inode> <pid>: いま /proc/locks に、inode を待って止まっている FLOCK の行（「->」の行）があり、その pid が pid
# そのものかその子孫か。プロセスの名前や開いた fd では見ない（鍵を一度だけ試して放したプロセスも同じ名前と fd を持てる）
waiting_now() {
    local arrow kind pid id
    while read -r _ arrow kind _ _ pid id _; do
        if [ "$arrow $kind" = '-> FLOCK' ] && [ "${id##*:}" = "$1" ] && descends "$pid" "$2"; then return 0; fi
    done </proc/locks
    return 1
}
# lock_waited <inode> <pid>: pid の命令が inode の鍵を待って止まるまで待つ（上限 60 秒）。命令が待ちの行を出さずに終われば、
# 上限を待たずに 1（待たなかった）
lock_waited() {
    for _ in $(seq 600); do
        waiting_now "$1" "$2" && return 0
        alive "$2" || return 1
        sleep 0.1
    done
    return 1
}
# still_waiting <inode> <pid> <pending>: 待ちの行を 10 回見るまで、命令が生きていて、pending が 0 を返し続けるか。待ちの行は、
# 正しく待つ命令でも一瞬消える（待ちの途中でシグナルを受けると、カーネルが待ちを外してから入れ直す）。そこで消えた回は数えず、
# 続けて 50 回消えたときだけ、鍵の前から離れたと読む。外れたら、何が外れたかを1行出して 1
still_waiting() {
    local seen=0 gone=0
    while [ "$seen" -lt 10 ]; do
        alive "$2" || { echo "命令が鍵を待ったまま終わった（待ちの行を $seen 回見たあと）"; return 1; }
        "$3" || { echo "命令が鍵を待っている間に仕事を済ませた（待ちの行を $seen 回見たあと）"; return 1; }
        if waiting_now "$1" "$2"; then
            seen=$((seen + 1)) gone=0
        else
            gone=$((gone + 1))
            [ "$gone" -lt 50 ] || { echo "命令が鍵の前から離れた（待ちの行が続けて 50 回無い）"; return 1; }
        fi
        sleep 0.1
    done
}
# lock_wait_run <鍵のファイル> <待たなかったときの文> <pending> <command…>: 鍵を持った間に command を裏で起動し、command が
# 鍵を待って止まり続けていて、仕事がまだ済んでいない（pending が 0）のを見てから放す。そのあと command が 0 で終わり、
# 仕事が済んだ（pending が 0 でない）ことを見る。出力は $tmp/out。局所の変数は lw_ で始める（pending が読む場面の変数を隠さない）
lock_wait_run() {
    local lw_file=$1 lw_msg=$2 lw_pending=$3 lw_pid lw_ino lw_miss=; shift 3
    "$lw_pending" || die "前提が崩れた: $* を打つ前に仕事が済んでいる（$lw_pending が 0 でない）"
    hold_lock "$lw_file"
    lw_ino=$(stat -c %i "$lw_file") || { release_lock; die "鍵のファイル $lw_file の inode を読めない"; }
    "$@" >"$tmp/out" 2>&1 & lw_pid=$!
    if ! lock_waited "$lw_ino" "$lw_pid"; then
        lw_miss='待ちの行が出ないまま命令が終わった'
    elif ! lw_miss=$(still_waiting "$lw_ino" "$lw_pid" "$lw_pending"); then
        :
    fi
    if [ -n "$lw_miss" ]; then
        pkill -P "$lw_pid" 2>/dev/null || true
        kill "$lw_pid" 2>/dev/null || true
        release_lock
        die "$lw_msg（$lw_miss）: $(cat "$tmp/out")"
    fi
    release_lock
    wait "$lw_pid" || die "鍵が放されたあと $* が落ちた: $(cat "$tmp/out")"
    ! "$lw_pending" || die "鍵が放されたあと $* が仕事を済ませていない: $(cat "$tmp/out")"
}

# lock: start・finish・resume は同じ lock を待つ（dispatcher の控えの lock とは別）
lk=$HOME/.local/state/andon/dispatcher/demo.issue.lock
sed -i "/^$(field "$r1" agent) /d" "$tmp/hc/live"; : > "$HOME/.claude/projects/-x/$(field "$r1" session).jsonl"
n0=$(nlaunch "$r1")
resume_pending() { [ "$(nlaunch "$r1")" = "$n0" ]; }   # resume の仕事は起動の記録を1件足すこと
lock_wait_run "$lk" 'resume が lock を待たなかった' resume_pending "$andon" issue resume "$r1"
flock -n "$HOME/.local/state/andon/dispatcher/demo.json.lock" true || die 'dispatcher の控えの lock を持ったまま'
ok 'resume: kanban の issue lock を命令の間持つ（finish・start と同じ。dispatcher の控えの lock は取らない）'

# resume が止めて残した前の端末（素のシェルだった $a1。終わった端末）は、finish が終わった端末として引いて消す
# （その端末が控えた印で、前の世代の端末が残したプロセスを止める。印の読みと止め方は go test の internal/issue が見る）
grep -q "^$a1 " "$tmp/hc/finished" || die "resume が前の端末 $a1 を終わった端末として残していない: $(cat "$tmp/hc/finished")"
rm -f "$rwt/wip.txt"   # 上の場面が置いた commit していない変更（finish はあると止まる）
: > "$tmp/hc/log"
"$andon" issue finish "$r1" > "$tmp/out" 2>&1 || die "resume した課題を finish できない: $(cat "$tmp/out")"
grep -q "^ls --all --json --label project=demo --label issue=$r1\$" "$tmp/hc/log" && grep -q "^get $a1 --json\$" "$tmp/hc/log" && grep -q "^rm $a1\$" "$tmp/hc/log" \
  && ! grep -q " $r1\$" "$tmp/hc/live" "$tmp/hc/finished" || die "finish が前の世代の端末を引いて消さない: $(cat "$tmp/hc/log")"
ok 'finish: resume が替えて残した前の世代の端末も、終わった端末として引き（印を読み）、消す'

# andon design start（ADR-0028 受け入れ条件 2）: Chief Engineer の課題に起動の記録が1件
"$andon" design start --repo github.com/example/app 'Design topic' > "$tmp/out" || die "andon design start が落ちた: $(cat "$tmp/out")"
ce=$(kanban list --json | jq -r '.[] | select(.title == "Design topic") | .id')
[ -n "$ce" ] && [ "$(nlaunch "$ce")" = 1 ] && jq -e --arg id "$ce" --arg s "$(field "$ce" session)" --arg wt "$(field "$ce" worktree)" \
  '.role == "chief-engineer" and .launch == "start" and .issue == $id and .profile == "chief-engineer" and .session == $s and .repo.path == $wt and .repo.commit != null' "$(launches "$ce")" >/dev/null \
  || die "andon design start の起動の記録: $(cat "$(launches "$ce")" 2>/dev/null) $(cat "$tmp/out")"
emit "$(launches "$ce")" launch-chief-engineer.json
ok 'andon design start: Chief Engineer の課題に起動の記録が1件（役 chief-engineer・session・worktree の commit。ADR-0028 受け入れ条件 2）'

# 止める口（ADR-0056 決めたこと 7・8。受け入れ条件 A5）: andon issue hold・unhold。偽の gh を止めの場面のものに替える:
# settle の pr view 7 --repo … --json …（欄に statusCheckRollup と mergeCommit を持つ読み。欄の並びと足した欄に依らない）は
# $tmp/hold-view から求めた欄だけを切って返し（元に無い欄は null）、
# api -X POST …/statuses/<sha> は引数を $tmp/hold-gh に1行で足す（$tmp/hold-fail があれば落ちる）
gh_scene '止める口（hold・unhold）'
cat > "$tmp/bin/gh" <<EOF
#!/bin/sh
case "\$1 \$2" in
  "pr view") f= p=; for a; do [ "\$p" != --json ] || f=\$a; p=\$a; done   # --json の欄
    case ",\$f," in *,statusCheckRollup,*) case ",\$f," in *,mergeCommit,*) ;; *) f= ;; esac ;; *) f= ;; esac
    [ -n "\$f" ] || { echo "unexpected gh \$*" >&2; exit 99; }
    jq -c --arg f "\$f" '. as \$v | reduce (\$f | split(","))[] as \$k ({}; .[\$k] = \$v[\$k])' "$tmp/hold-view" ;;
  "api -X") echo "\$*" >> "$tmp/hold-gh"; [ ! -e "$tmp/hold-fail" ] || { echo "HTTP 502" >&2; exit 1; } ;;
  *) echo "unexpected gh \$*" >&2; exit 99 ;;
esac
EOF
hh=$(git -C "$tmp/wt" rev-parse HEAD)
view() { jq -n --arg h "$hh" --arg s "$1" --arg st "${2:-OPEN}" '{state: $st, headRefOid: $h, mergeCommit: null, autoMergeRequest: null,
  statusCheckRollup: (if $s == "" then [] else [{__typename: "StatusContext", context: "andon/gate", state: $s}] end)}' > "$tmp/hold-view"; }
held=$(as t5 kanban add '止める PR' --repo github.com/example/app --profile claude)
why=$(as t5 kanban add 'オーナーの答えを待つ問い' --repo github.com/example/app)
as t5 kanban set "$held" status=review >/dev/null
mkdir -p "kanban/issues/$held/library"
jq -n --arg c "$hh" --arg pr "$pr" '{commit: $c, pr: $pr}' > "kanban/issues/$held/library/report.json"
: > "$tmp/hold-gh"
view SUCCESS
as t5 "$andon" issue hold "$held" "$why" > "$tmp/out" || die "hold が落ちた: $(cat "$tmp/out")"
[ "$(field "$held" hold)" = "$why" ] && grep -q "\"by\":\"terminal:t5\",\"id\":\"$held\",\"change\":{\"hold\":\"$why\"}" kanban/log.jsonl \
  && grep -q "^api -X POST repos/example/app/statuses/$hh -f context=andon/gate -f state=pending -f description=andon gate: メンテナーの確認を待っています$" "$tmp/hold-gh" \
  || die "hold が hold を書き、渡している commit に黄を書いていない: $(cat "$tmp/hold-gh") $(field "$held" hold)"
ok 'hold: 予約キー hold に理由の課題を書き、印が緑（渡している）の commit に state=pending を書いて 0 で終わる'
: > "$tmp/hold-gh"
as t5 "$andon" issue unhold "$held" > "$tmp/out" || die "unhold が落ちた: $(cat "$tmp/out")"
[ "$(field "$held" hold)" = "" ] && [ ! -s "$tmp/hold-gh" ] || die "unhold が hold を消さない・印を書いた: $(cat "$tmp/hold-gh")"
ok 'unhold: hold を消し、印は書かない（gh を呼ばない）'
touch "$tmp/hold-fail"
expect_fail '黄にできない' as t5 "$andon" issue hold "$held" "$why"
[ "$(field "$held" hold)" = "$why" ] || die '印を書けなかった hold で hold が残っていない'
rm "$tmp/hold-fail"; as t5 "$andon" issue unhold "$held" >/dev/null
ok 'hold: 印の書き込みに失敗すると 0 以外で終わり、hold は書いたまま（dispatcher が揃える）'
: > "$tmp/hold-gh"
view ''
as t5 "$andon" issue hold "$held" "$why" > "$tmp/out" || die "渡していない commit の hold が落ちた: $(cat "$tmp/out")"
[ ! -s "$tmp/hold-gh" ] && grep -q 'まだ渡していない' "$tmp/out" || die "渡していない commit に印を書いた: $(cat "$tmp/hold-gh")"
as t5 "$andon" issue unhold "$held" >/dev/null
ok 'hold: 渡していない（印が無く、gate の判定も無い）commit には印を書かない'
expect_fail 'T-9999 が無い' as t5 "$andon" issue hold "$held" T-9999
[ "$(field "$held" hold)" = "" ] || die '無い課題を理由にした hold が hold を書いた'
ok 'hold: 無い課題を理由に渡すと何も書かずに断る'
cp "kanban/issues/$held/library/report.json" "$tmp/hold-report"; echo '{' > "kanban/issues/$held/library/report.json"
view SUCCESS; : > "$tmp/hold-gh"
expect_fail 'report.json' as t5 "$andon" issue hold "$held" "$why"
[ "$(field "$held" hold)" = "$why" ] && [ ! -s "$tmp/hold-gh" ] || die '壊れた report.json で hold を書かないか、印を書いた'
cp "$tmp/hold-report" "kanban/issues/$held/library/report.json"; as t5 "$andon" issue unhold "$held" >/dev/null
ok 'hold: report.json を読めないと、PR が無いのと分けて 0 以外で終わる（印が緑のまま成功と言わない）'
view SUCCESS MERGED; : > "$tmp/hold-gh"
expect_fail 'MERGED' as t5 "$andon" issue hold "$held" "$why"
[ ! -s "$tmp/hold-gh" ] || die 'マージ済みの PR に印を書いた'
as t5 "$andon" issue unhold "$held" >/dev/null
ok 'hold: PR がもうマージされていれば 0 以外で終わる（止められていないのに成功と言わない）'
view SUCCESS; : > "$tmp/hold-gh"
hold_pending() { [ "$(field "$held" hold)" = "" ] && [ ! -s "$tmp/hold-gh" ]; }   # hold の仕事は hold を書き、印を黄にすること
unhold_pending() { [ "$(field "$held" hold)" = "$why" ]; }                       # unhold の仕事は hold を消すこと
lock_wait_run "$lk" 'hold がマージの鍵（issue lock）を待たなかった' hold_pending as t5 "$andon" issue hold "$held" "$why"
[ "$(field "$held" hold)" = "$why" ] && [ -s "$tmp/hold-gh" ] || die "鍵を待ったあとの hold が hold を書かないか、印を黄にしない: $(cat "$tmp/hold-gh")"
lock_wait_run "kanban/issues/$held/library/.gate.lock" 'unhold が gate の鍵を待たなかった' unhold_pending as t5 "$andon" issue unhold "$held"
gh_restore
ok 'hold・unhold: 別のプロセスがマージの鍵か gate の鍵を持っている間は、放されるまで待つ'

# 列と予約の守り（ADR-0068 決めたこと 6・7・11・13。受け入れ条件 4・5・11・12・14・15）: andon issue settle の 1 分に 1 回の PR の読みが、
# 生きていてはいけない予約を外し、同じ repo の列のうち遅れていて順が一番前の 1 本にだけ取り込み（update-branch）を打ち、予約の控えを書く。
# 偽の gh は PR ごとの答えを $q/<番号>.head（head）・.auto（予約の時刻）・.conflict（衝突）、遅れを $q/behind-<head>、既定の branch の
# 先頭の必須の checks の落ちを $q/mainfail で持ち、呼び出しを 1 行ずつ $q/calls に足す
gh_scene '列と予約の守り'
q=$tmp/q; mkdir -p "$q"; : > "$q/calls"
jq -n '[{type: "required_status_checks", parameters: {strict_required_status_checks_policy: true,
  required_status_checks: [{context: "go"}, {context: "andon/gate"}]}}]' > "$q/rules.json"
cat > "$tmp/bin/gh" <<EOF
#!/bin/sh
echo "\$*" >> "$q/calls"
# pr view は --json の欄を並びに依らずに読み、求めた欄だけを切って返す（元に無い欄は null）。読みは持つ欄で見分ける（ほかの欄は
# 足してよい）: 欄 statusCheckRollup と mergeCommit を持てば settle の読み、ほかで autoMergeRequest を持てば予約の読み、ほかは 99
if [ "\$1 \$2 \$4 \$5" = "pr view --repo example/app" ]; then
  f= p=; for a; do [ "\$p" != --json ] || f=\$a; p=\$a; done
  case ",\$f," in
    *,statusCheckRollup,*) case ",\$f," in *,mergeCommit,*) s=settle ;; *) s= ;; esac ;;
    *,autoMergeRequest,*) s=reserve ;;
    *) s= ;;
  esac
  case \$s in
    settle)
      a=\$(if [ -f "$q/\$3.auto" ]; then jq -n --arg t "\$(cat "$q/\$3.auto")" '{enabledAt: \$t}'; else echo null; fi)
      m=\$(if [ -f "$q/\$3.conflict" ]; then echo CONFLICTING; else echo MERGEABLE; fi)
      v=\$(jq -n --arg h "\$(cat "$q/\$3.head")" --argjson a "\$a" --arg m "\$m" '{state: "OPEN", mergeCommit: null, headRefOid: \$h, statusCheckRollup: [],
        headRefName: "x", isCrossRepository: false, baseRefName: "main", autoMergeRequest: \$a, mergeable: \$m}') || exit 1 ;;
    reserve)
      [ ! -f "$q/\$3.viewfail" ] || { echo "HTTP 502" >&2; exit 1; }
      if [ -f "$q/\$3.auto" ]; then v=\$(jq -n --arg t "\$(cat "$q/\$3.auto")" '{autoMergeRequest: {enabledAt: \$t}}'); else v='{"autoMergeRequest": null}'; fi ;;
    *) echo "unexpected gh \$*" >&2; exit 99 ;;
  esac
  o=\$(printf '%s\n' "\$v" | jq -c --arg f "\$f" '. as \$v | reduce (\$f | split(","))[] as \$k ({}; .[\$k] = \$v[\$k])') || exit 1
  [ "\$s" != reserve ] || [ ! -f "$q/\$3.nofield" ] || o=\$(printf '%s\n' "\$o" | jq -c 'del(.autoMergeRequest)')   # 予約の欄の無い答え
  printf '%s\n' "\$o"
  exit
fi
case "\$*" in
  "pr merge "*" --repo example/app --disable-auto") rm -f "$q/\$3.auto" ;;
  "pr list --repo example/app --state open --limit 200 --json number,autoMergeRequest")   # 取り込みの前に、まだ読んでいない先の予約を照らす
    for f in "$q"/*.auto; do [ -f "\$f" ] || continue; n=\${f##*/}; jq -n --argjson n "\${n%.auto}" --arg t "\$(cat "\$f")" '{number: \$n, autoMergeRequest: {enabledAt: \$t}}'; done | jq -s . ;;
  "api repos/example/app/compare/"*) h=\${2#repos/example/app/compare/}; h=\${h%%...*}
    if [ -f "$q/behind-\$h" ]; then echo '{"ahead_by": 2}'; else echo '{"ahead_by": 0}'; fi ;;
  "api repos/example/app/rules/branches/main?per_page=100")   # rulesfail があれば、その文を stderr に出して落ちる
    [ ! -f "$q/rulesfail" ] || { cat "$q/rulesfail" >&2; exit 1; }
    cat "$q/rules.json" ;;
  "api repos/example/app/commits/main/check-runs?per_page=100 "*)
    if [ -f "$q/mainfail" ]; then c=failure; else c=success; fi
    jq -n --arg c "\$c" '{check_runs: [{id: 1, name: "go", status: "completed", conclusion: \$c}]}' ;;
  "api repos/example/app/commits/main/status "*) echo '{"statuses": []}' ;;
  "api -X PUT repos/example/app/pulls/"*"/update-branch -f expected_head_sha="*) ;;
  "api -X POST repos/example/app/statuses/"*) ;;
  *) echo "unexpected gh \$*" >&2; exit 99 ;;
esac
EOF
qmerge=${XDG_STATE_HOME:-$HOME/.local/state}/andon/dispatcher/demo.merge.json
qsettled=${XDG_STATE_HOME:-$HOME/.local/state}/andon/dispatcher/demo.settle.json
mkdir -p "$(dirname "$qmerge")"; [ -f "$qmerge" ] || echo '{}' > "$qmerge"
qissue() { # qissue <タイトル> <PR の番号> [<profile>]: review の課題を作り、PR の head と report.json を置いて id を返す
    local i h
    i=$(as t5 kanban add "$1" --repo github.com/example/app --profile "${3:-claude}")
    as t5 kanban set "$i" status=review >/dev/null
    h=$(printf 'pr-%s' "$2" | sha1sum | cut -c1-40); echo "$h" > "$q/$2.head"
    mkdir -p "kanban/issues/$i/library"
    jq -n --arg c "$h" --arg p "https://github.com/example/app/pull/$2" '{commit: $c, pr: $p}' > "kanban/issues/$i/library/report.json"
    echo "$i"
}
qpass() { # qpass <id> <PR の番号> [<判定>]: dispatcher の merge の記録に、今の review の回で gate がその head を判定したと書く
    local row
    row=$(jq -s --arg t "$1" '[to_entries[] | select(.value.id == $t and .value.change.status == "review")] | last | .key + 1' kanban/log.jsonl)
    jq --arg t "$1" --argjson r "$row" --arg h "$(cat "$q/$2.head")" --arg d "${3:-approve}" '.[$t] = {row: $r, sha: $h, decision: $d}' "$qmerge" > "$qmerge.new" && mv "$qmerge.new" "$qmerge"
}
qpass1() { # qpass1 <id…>: 1 分の読みの間をとばして、課題を 1 つずつ settle する（dispatcher の 1 巡）。とばすのは読む課題の間だけで、
    # ほかの課題の最後の読みの時刻（取り込みの前に、先に予約した PR を読んだかを照らす）は動かさない
    local i
    for i in "$@"; do
        if [ -f "$qsettled" ]; then jq --arg t "$i" 'if has($t) then .[$t].at = "2000-01-01T00:00:00Z" else . end' "$qsettled" > "$qsettled.new" && mv "$qsettled.new" "$qsettled"; fi
        "$andon" issue settle "$i" >> "$q/out" 2>> "$q/err" || die "settle $i が落ちた: $(tail -n 3 "$q/err")"
    done
}
nupd() { grep -c "update-branch" "$q/calls" || true; }
waiting_of() { jq -r '.waiting // ""' "kanban/issues/$1/library/reserved.json" 2>/dev/null || echo none; }
# 受け入れ条件 4・5・11: 予約のある遅れた PR が 2 本（21 を先に予約・22）。ほかに、予約の無い遅れた PR（26）と、gate がまだ通していない
# head に予約のある PR（27）。1 巡目は列を知るだけで打たず、2 巡目に先に予約した 21 にだけ、今の head を expected_head_sha に渡して打つ
q21=$(qissue '先に予約した PR' 21); q22=$(qissue '後に予約した PR' 22); q26=$(qissue '予約の無い PR' 26); q27=$(qissue 'gate の前に予約した PR' 27)
echo 2026-12-01T01:00:00Z > "$q/21.auto"; echo 2026-12-01T01:10:00Z > "$q/22.auto"; echo 2026-12-01T01:05:00Z > "$q/27.auto"
for n in 21 22 26 27; do touch "$q/behind-$(cat "$q/$n.head")"; done
qpass "$q21" 21; qpass "$q22" 22; qpass "$q26" 26
qpass1 "$q22" "$q26" "$q27" "$q21"
[ "$(nupd)" = 0 ] || die "列に初めて見えた読みで取り込みを打った: $(grep update-branch "$q/calls")"
grep -qx "pr merge 27 --repo example/app --disable-auto" "$q/calls" && [ ! -e "$q/27.auto" ] && [ ! -e "kanban/issues/$q27/library/reserved.json" ] ||
    die "gate がまだ通していない head の予約を外していない: $(grep -- '--disable-auto' "$q/calls")"
qpass1 "$q22" "$q26" "$q27" "$q21"
[ "$(nupd)" = 1 ] && grep -qx "api -X PUT repos/example/app/pulls/21/update-branch -f expected_head_sha=$(cat "$q/21.head")" "$q/calls" ||
    die "先に予約した 1 本だけに今の head で取り込みを打っていない: $(grep update-branch "$q/calls")"
jq -e '.at == "2026-12-01T01:00:00Z" and .waiting == "checks"' "kanban/issues/$q21/library/reserved.json" >/dev/null && [ "$(waiting_of "$q22")" = order ] && [ ! -e "kanban/issues/$q26/library/reserved.json" ] ||
    die "予約の控えが違う: 21 $(cat "kanban/issues/$q21/library/reserved.json" 2>&1) 22 $(waiting_of "$q22") 26 $(waiting_of "$q26")"
! grep -q "pr merge 2[126] --repo example/app --disable-auto" "$q/calls" || die "生きている予約か予約の無い PR に外す呼び出しを打った"
qpass1 "$q22" "$q21"
[ "$(nupd)" = 1 ] || die "取り込んだ 1 本目の検査を待たずに 2 本目に打った: $(grep update-branch "$q/calls")"
ok 'settle: 予約のある遅れた PR のうち先に予約した 1 本だけに、今の head を expected_head_sha に渡して取り込みを打つ。予約の無い PR には打たず、gate がまだ通していない head の予約は外す（受け入れ条件 4・5・11）'
# 受け入れ条件 5: 取り込んだ 1 本目の検査が待つ上限（30 分）を過ぎても終わらなければ、2 本目に打つ。1 本目がマージされたら、次の 1 本に打つ
jq --arg t "$q21" '.[$t].queue.updated = "2000-01-01T00:00:00Z"' "$qsettled" > "$qsettled.new" && mv "$qsettled.new" "$qsettled"
qpass1 "$q22"
[ "$(nupd)" = 2 ] && grep -qx "api -X PUT repos/example/app/pulls/22/update-branch -f expected_head_sha=$(cat "$q/22.head")" "$q/calls" ||
    die "1 本目が待つ上限を過ぎても 2 本目に打たない: $(grep update-branch "$q/calls")"
q23=$(qissue '3 本目に予約した PR' 23); echo 2026-12-01T01:20:00Z > "$q/23.auto"; touch "$q/behind-$(cat "$q/23.head")"; qpass "$q23" 23
qpass1 "$q23" "$q22" "$q23"
[ "$(nupd)" = 2 ] || die "2 本目の検査を待たずに 3 本目に打った: $(grep update-branch "$q/calls")"
as t5 kanban done "$q22" >/dev/null   # 2 本目がマージされて片付いた
qpass1 "$q23"
[ "$(nupd)" = 3 ] && grep -qx "api -X PUT repos/example/app/pulls/23/update-branch -f expected_head_sha=$(cat "$q/23.head")" "$q/calls" ||
    die "前の 1 本がマージされたあと次の 1 本に打たない: $(grep update-branch "$q/calls")"
for i in "$q21" "$q23" "$q26" "$q27"; do as t5 kanban done "$i" >/dev/null; done
ok 'settle: 取り込んだ 1 本の検査が待つ上限を過ぎるか、その 1 本がマージされたら、次の 1 本に打つ（受け入れ条件 5）'
# 受け入れ条件 14: 既定の branch の先頭の必須の checks が落ちている間は打たず、予約の控えに main の検査を待っていると書く
q41=$(qissue 'main が落ちている間の PR' 41); echo 2026-12-01T02:00:00Z > "$q/41.auto"; touch "$q/behind-$(cat "$q/41.head")"; qpass "$q41" 41
touch "$q/mainfail"; n=$(nupd)
qpass1 "$q41" "$q41" "$q41"
[ "$(nupd)" = "$n" ] && [ "$(waiting_of "$q41")" = main ] || die "main の検査が落ちている間に打った・控えに書いていない: $(waiting_of "$q41")"
grep -q "既定の branch の先頭で必須の checks が落ちている" "$q/out" || die "main の検査で待つことをログに書いていない"
rm "$q/mainfail"; qpass1 "$q41"
[ "$(nupd)" = $((n + 1)) ] && [ "$(waiting_of "$q41")" = checks ] || die "main の検査が直ったあと打たない: $(waiting_of "$q41")"
as t5 kanban done "$q41" >/dev/null
ok 'settle: 既定の branch の先頭の必須の checks が落ちている間は取り込みを打たず、予約の控えに main を書く。直ったら打つ（受け入れ条件 14）'
# 受け入れ条件 15（ADR-0068 決めたこと 1・7）: 列の中の順が前の PR が衝突していると、飛ばして次の PR に打つ
q51=$(qissue '衝突している PR' 51); q52=$(qissue '衝突していない PR' 52)
echo 2026-12-01T03:00:00Z > "$q/51.auto"; echo 2026-12-01T03:10:00Z > "$q/52.auto"; touch "$q/51.conflict"
for n in 51 52; do touch "$q/behind-$(cat "$q/$n.head")"; done
qpass "$q51" 51; qpass "$q52" 52; n=$(nupd)
qpass1 "$q51" "$q52" "$q51" "$q52"
[ "$(nupd)" = $((n + 1)) ] && grep -qx "api -X PUT repos/example/app/pulls/52/update-branch -f expected_head_sha=$(cat "$q/52.head")" "$q/calls" && [ "$(waiting_of "$q51")" = conflict ] ||
    die "衝突している前の PR を飛ばして次に打たない: $(grep update-branch "$q/calls") $(waiting_of "$q51")"
for i in "$q51" "$q52"; do as t5 kanban done "$i" >/dev/null; done
ok 'settle: 順が前の PR が衝突していると飛ばし、次の PR に取り込みを打つ。控えに conflict（受け入れ条件 15）'
# 受け入れ条件 5: 課題ごとの読みの時刻はずれる。55 は読んだあとに 56 より先に予約された（最後の読みが予約より前）。56 の読みは、
# 55 を読み直すまで取り込みを打たず、読み直したら先に予約した 55 に打つ
q55=$(qissue '読んだあと先に予約された PR' 55); q56=$(qissue '後に予約した PR' 56)
for n in 55 56; do touch "$q/behind-$(cat "$q/$n.head")"; done
qpass "$q55" 55; qpass "$q56" 56; n=$(nupd)
qpass1 "$q55"
echo 2026-12-01T03:20:00Z > "$q/55.auto"; echo 2026-12-01T03:30:00Z > "$q/56.auto"
jq --arg t "$q55" '.[$t].at = "2026-12-01T03:00:00Z"' "$qsettled" > "$qsettled.new" && mv "$qsettled.new" "$qsettled"
qpass1 "$q56" "$q56"
[ "$(nupd)" = "$n" ] && grep -q "$q56 の PR より先に $q55 の PR が列に入ったが、まだ読んでいない" "$q/out" ||
    die "先に予約した PR を読む前に後に予約した PR に取り込みを打った: $(grep update-branch "$q/calls")"
qpass1 "$q55" "$q56" "$q55"
[ "$(nupd)" = $((n + 1)) ] && grep -qx "api -X PUT repos/example/app/pulls/55/update-branch -f expected_head_sha=$(cat "$q/55.head")" "$q/calls" ||
    die "読み直したあと先に予約した PR に打たない: $(grep update-branch "$q/calls")"
for i in "$q55" "$q56"; do as t5 kanban done "$i" >/dev/null; done
ok 'settle: 先に予約した PR を予約のあとまだ読んでいなければ、後に予約した PR に取り込みを打たず、読み直してから先の PR に打つ（受け入れ条件 5）'
# 受け入れ条件 11: doing に戻った課題・止めている課題・gate が差し戻した課題の PR の予約は、次の PR の読みで外す
q61=$(qissue 'doing に戻る PR' 61); q62=$(qissue '止める PR' 62); q63=$(qissue '差し戻された PR' 63)
for n in 61 62 63; do echo 2026-12-01T04:00:00Z > "$q/$n.auto"; done
qpass "$q61" 61; qpass "$q62" 62; qpass "$q63" 63 fix
q62why=$(as t5 kanban add '止めた理由' --repo github.com/example/app)
as t5 kanban set "$q61" status=doing >/dev/null; as t5 kanban set "$q62" "hold=$q62why" >/dev/null
qpass1 "$q61" "$q62" "$q63"
for n in 61 62 63; do grep -qx "pr merge $n --repo example/app --disable-auto" "$q/calls" && [ ! -e "$q/$n.auto" ] || die "PR $n の予約を外していない: $(grep -- '--disable-auto' "$q/calls")"; done
for i in "$q61" "$q62" "$q63"; do [ ! -e "kanban/issues/$i/library/reserved.json" ] || die "$i の予約の控えが残る"; done
grep -q "$q63 の PR の予約を外した（gate が今の head で fix を決めた" "$q/out" || die "外した理由をログに書いていない: $(grep "$q63" "$q/out")"
for i in "$q61" "$q62" "$q63" "$q62why"; do as t5 kanban done "$i" --force >/dev/null; done
ok 'settle: doing に戻った課題・止めている課題・gate が差し戻した課題の PR の予約を、次の読みで外す（受け入れ条件 11）'
# 受け入れ条件 12: Chief Engineer の文書の PR は、review に入る前に入った予約を外し、review に入ったあとの予約なら取り込みを打つ
q71=$(qissue '前から予約された文書の PR' 71 chief-engineer); q72=$(qissue 'review のあと予約された文書の PR' 72 chief-engineer)
echo 2000-01-01T00:00:00Z > "$q/71.auto"; echo 2999-01-01T00:00:00Z > "$q/72.auto"
for n in 71 72; do touch "$q/behind-$(cat "$q/$n.head")"; done
n=$(nupd)
qpass1 "$q71" "$q72" "$q71" "$q72"
grep -qx "pr merge 71 --repo example/app --disable-auto" "$q/calls" && ! grep -qx "pr merge 72 --repo example/app --disable-auto" "$q/calls" ||
    die "文書の PR の予約の外し方が違う: $(grep -- '--disable-auto' "$q/calls")"
[ "$(nupd)" = $((n + 1)) ] && grep -qx "api -X PUT repos/example/app/pulls/72/update-branch -f expected_head_sha=$(cat "$q/72.head")" "$q/calls" ||
    die "review のあと予約された文書の PR に取り込みを打たない: $(grep update-branch "$q/calls")"
for i in "$q71" "$q72"; do as t5 kanban done "$i" >/dev/null; done
ok 'settle: Chief Engineer の文書の PR は、review に入る前の予約を外し、review に入ったあとの予約なら取り込みを打つ（受け入れ条件 12）'
# 決めたこと 7: dispatcher が自分でマージする approve（merge の記録の approved が立ち、decision はマージの間は空）の PR も列に入る。
# 予約より先に approve した PR に先に打ち、後に予約した PR は順を待つ（settle の記録の queue.waiting が order。受け入れ条件 16 の通知の止め）
q91=$(qissue 'dispatcher がマージする PR' 91); q92=$(qissue '後に予約した PR' 92)
echo 2026-12-01T06:10:00Z > "$q/92.auto"
for n in 91 92; do touch "$q/behind-$(cat "$q/$n.head")"; done
row=$(jq -s --arg t "$q91" '[to_entries[] | select(.value.id == $t and .value.change.status == "review")] | last | .key + 1' kanban/log.jsonl)
jq --arg t "$q91" --argjson r "$row" --arg h "$(cat "$q/91.head")" '.[$t] = {row: $r, sha: $h, approved: "2026-12-01T06:00:00Z"}' "$qmerge" > "$qmerge.new" && mv "$qmerge.new" "$qmerge"
qpass "$q92" 92; n=$(nupd)
qpass1 "$q92" "$q91" "$q92" "$q91"
[ "$(nupd)" = $((n + 1)) ] && grep -qx "api -X PUT repos/example/app/pulls/91/update-branch -f expected_head_sha=$(cat "$q/91.head")" "$q/calls" ||
    die "dispatcher がマージする approve の PR に取り込みを打たない: $(grep update-branch "$q/calls")"
jq -e --arg a "$q91" --arg b "$q92" '.[$a].queue.waiting == "checks" and .[$b].queue.waiting == "order"' "$qsettled" >/dev/null && [ "$(waiting_of "$q92")" = order ] ||
    die "列の待ちが違う: $(jq -c --arg a "$q91" --arg b "$q92" '[.[$a].queue, .[$b].queue]' "$qsettled")"
for i in "$q91" "$q92"; do as t5 kanban done "$i" >/dev/null; done
ok 'settle: dispatcher が自分でマージする approve の PR も列に入り、先に approve した PR に取り込みを打ち、後に予約した PR は順を待つ（決めたこと 7・受け入れ条件 16）'
# 仕組みが働かない repo（ruleset が base の最新を求めず、印 andon/gate は必須）: GitHub は遅れた PR も順を待たずにマージするので、
# 予約した遅れた PR が 2 本あっても取り込みを打たず、予約の控えにも settle の記録にも列の待ちを書かない。同じ 2 本を、ruleset が
# base の最新を求める形に戻すと、今までどおり先に予約した 1 本に打ち、控えに checks と order を書く
jq '.[0].parameters.strict_required_status_checks_policy = false' "$q/rules.json" > "$q/rules.new" && mv "$q/rules.new" "$q/rules.json"
jq -e '.[0].parameters | (.strict_required_status_checks_policy == false) and (any(.required_status_checks[]; .context == "andon/gate"))' "$q/rules.json" >/dev/null ||
    die "働かない repo の ruleset の形が違う: $(cat "$q/rules.json")"
q101=$(qissue '働かない repo で先に予約した PR' 101); q102=$(qissue '働かない repo で後に予約した PR' 102)
echo 2026-12-01T07:00:00Z > "$q/101.auto"; echo 2026-12-01T07:10:00Z > "$q/102.auto"
for n in 101 102; do touch "$q/behind-$(cat "$q/$n.head")"; done
qpass "$q101" 101; qpass "$q102" 102; n=$(nupd); nr=$(grep -c "rules/branches" "$q/calls" || true)
qpass1 "$q102" "$q101" "$q102" "$q101"
[ "$(nupd)" = "$n" ] || die "働かない repo の予約した遅れた PR に取り込みを打った: $(grep update-branch "$q/calls")"
# ruleset は、同じ repo の列の 4 回の読みで 1 回だけ読む（ほかの読みは settle の記録の rules を使い回す）
[ "$(grep -c "rules/branches" "$q/calls" || true)" = $((nr + 1)) ] ||
    die "同じ repo の列の読みが ruleset を使い回さない: $((nr + 1)) 回のはずが $(grep -c "rules/branches" "$q/calls")"
for i in "$q101" "$q102"; do
    jq -e '.at and (has("waiting") | not)' "kanban/issues/$i/library/reserved.json" >/dev/null ||
        die "働かない repo の予約の控えに列の待ちがある・控えが無い: $i $(cat "kanban/issues/$i/library/reserved.json" 2>&1)"
done
jq -e --arg a "$q101" --arg b "$q102" '[.[$a].queue, .[$b].queue] | all(. != null and (has("waiting") | not) and .rules == "none")' "$qsettled" >/dev/null ||
    die "働かない repo の settle の記録に列の待ちがある・rules が none でない: $(jq -c --arg a "$q101" --arg b "$q102" '[.[$a].queue, .[$b].queue]' "$qsettled")"
qstale() { # 使い回す ruleset の読みを古くして、次の読みで ruleset を読み直させる
    jq 'map_values(if .queue then .queue.rules_at = "2000-01-01T00:00:00Z" else . end)' "$qsettled" > "$qsettled.new" && mv "$qsettled.new" "$qsettled"
}
jq '.[0].parameters.strict_required_status_checks_policy = true' "$q/rules.json" > "$q/rules.new" && mv "$q/rules.new" "$q/rules.json"
cp "$q/rules.json" "$q/rules.keep"
qfail() { # qfail <502|limit|broken>: ruleset の読みを一時的に読めなくする
    rm -f "$q/rulesfail"; cp "$q/rules.keep" "$q/rules.json"
    case $1 in
        502) echo 'HTTP 502: Bad Gateway' > "$q/rulesfail" ;;
        limit) echo 'API rate limit exceeded for user' > "$q/rulesfail" ;;
        broken) echo '{' > "$q/rules.json" ;;
    esac
}
# ruleset が一時的に読めない（GitHub の 502・gh の上限・壊れた答え）読みは、働く・働かないを決めない。取り込みは打たず、前の読みの
# 待ちをそのまま残す（働かない repo として待ちが無かった 2 本は、無いまま）
for how in 502 limit broken; do
    qfail "$how"; qstale
    qpass1 "$q102" "$q101"
    [ "$(nupd)" = "$n" ] || die "ruleset が読めない読み（$how）で取り込みを打った: $(grep update-branch "$q/calls")"
    [ "$(waiting_of "$q101")" = "" ] && [ "$(waiting_of "$q102")" = "" ] ||
        die "ruleset が読めない読み（$how）で前の読みの待ちを変えた: $(waiting_of "$q101") $(waiting_of "$q102")"
done
rm -f "$q/rulesfail"; cp "$q/rules.keep" "$q/rules.json"; qstale
qpass1 "$q102" "$q101"
[ "$(nupd)" = $((n + 1)) ] && grep -qx "api -X PUT repos/example/app/pulls/101/update-branch -f expected_head_sha=$(cat "$q/101.head")" "$q/calls" ||
    die "働く repo に戻したあと先に予約した PR に取り込みを打たない: $(grep update-branch "$q/calls")"
[ "$(waiting_of "$q101")" = checks ] && [ "$(waiting_of "$q102")" = order ] ||
    die "働く repo に戻したあとの予約の控えが違う: $(waiting_of "$q101") $(waiting_of "$q102")"
# 働く repo で待ちを書いたあとに ruleset が一時的に読めなくなっても、待ちを消さず（approve の通知の止めを外さない）、打ち直さない
for how in 502 limit broken; do
    qfail "$how"; qstale
    qpass1 "$q102" "$q101"
    [ "$(nupd)" = $((n + 1)) ] || die "働く repo で ruleset が読めない読み（$how）で取り込みを打った: $(grep update-branch "$q/calls")"
    [ "$(waiting_of "$q101")" = checks ] && [ "$(waiting_of "$q102")" = order ] ||
        die "働く repo で ruleset が読めない読み（$how）で列の待ちを消した: $(waiting_of "$q101") $(waiting_of "$q102")"
done
rm -f "$q/rulesfail"; mv "$q/rules.keep" "$q/rules.json"
for i in "$q101" "$q102"; do as t5 kanban done "$i" >/dev/null; done
ok 'settle: base の最新を求めず印は必須の repo では、予約した遅れた PR に取り込みを打たず、列の待ちを書かない。base の最新を求める形では今までどおり打って待ちを書く'
# 受け入れ条件 11: マージせずにやめる andon issue finish は、PR の予約を外す呼び出しを打ち、予約の控えを消す
q81=$(qissue 'やめる PR' 81); echo 2026-12-01T05:00:00Z > "$q/81.auto"; echo '{"at": "2026-12-01T05:00:00Z"}' > "kanban/issues/$q81/library/reserved.json"
"$andon" issue finish "$q81" > "$q/finish" || die "予約のある課題を finish できない: $(cat "$q/finish")"
grep -qx "pr merge 81 --repo example/app --disable-auto" "$q/calls" && [ ! -e "kanban/issues/$q81/library/reserved.json" ] && grep -q "予約を外した" "$q/finish" ||
    die "finish が予約を外さない・控えが残る: $(cat "$q/finish")"
# 予約を確かめられなければ（GitHub が答えない）片付けずに止まる。done にすると settle が PR を読まなくなり、やめた変更が予約でマージされる
q82=$(qissue '予約を確かめられない PR' 82); echo 2026-12-01T05:00:00Z > "$q/82.auto"; touch "$q/82.viewfail"
! "$andon" issue finish "$q82" > "$q/finish" 2>&1 && grep -q "PR https://github.com/example/app/pull/82 の予約を確かめられない" "$q/finish" ||
    die "予約を確かめられないのに finish が片付けた・理由を出さない: $(cat "$q/finish")"
[ "$(kanban show "$q82" --json | jq -r .issue.status)" = review ] || die "予約を確かめられないのに done にした"
rm "$q/82.viewfail"; touch "$q/82.nofield"   # 答えに予約の欄が無ければ、予約が無いと読まずに止まる
! "$andon" issue finish "$q82" > "$q/finish" 2>&1 && grep -q "PR の予約（autoMergeRequest）が答えに無い" "$q/finish" ||
    die "答えに予約の欄が無いのに finish が片付けた・理由を出さない: $(cat "$q/finish")"
[ "$(kanban show "$q82" --json | jq -r .issue.status)" = review ] || die "答えに予約の欄が無いのに done にした"
rm "$q/82.nofield"
"$andon" issue finish "$q82" > "$q/finish" || die "確かめられるようになっても finish できない: $(cat "$q/finish")"
grep -qx "pr merge 82 --repo example/app --disable-auto" "$q/calls" || die "打ち直した finish が予約を外さない"
gh_restore
ok 'finish: マージせずにやめる課題の PR の予約を外し、予約の控えを消す。予約を確かめられなければ片付けずに止まる（受け入れ条件 11）'

# andon issue board・history（ADR-0059 決めたこと 9。受け入れ条件 5）: 切り離した kanban に本物の kanban でいろいろなキーを持つ課題を作り、
# 全部の課題より前の --since の board の issues が kanban list --json --all と同じであることを見る（2 つを jq -S で比べる）
bk="$tmp/board"; mkdir -p "$bk"
bkan() { (cd "$bk" && KANBAN_ROOT="$bk" HC_TERMINAL_ID=t5 kanban "$@"); }
bkan init --prefix B --repo github.com/example/app >/dev/null
b1=$(bkan add '親の課題' --repo github.com/example/app --profile claude)
b2=$(bkan add '子の課題' --repo github.com/example/app --profile codex --parent "$b1")
b3=$(bkan add '後ろで待つ課題' --repo github.com/example/app --after "$b2" --status queued)
b4=$(bkan add 'レビュアーの子課題' --repo github.com/example/app --profile codex-review --parent "$b2" --round 1)
bkan set "$b1" review=on must_fix=major review_rounds=2 merge=auto estimate=large links=https://example.com/a,https://example.com/b >/dev/null
bkan set "$b2" status=doing agent=t9 branch=andon/b-2 not_before=2026-12-01 >/dev/null
bkan set "$b4" status=done >/dev/null
bkan set "$b1" status=done --force >/dev/null
bkan list --json --all > "$tmp/board-list.json"
[ "$(jq length "$tmp/board-list.json")" = 4 ] || die "board の見本の課題が 4 件でない: $(cat "$tmp/board-list.json")"
(cd "$bk" && KANBAN_ROOT="$bk" "$andon" issue board --json --since 2000-01-01T00:00:00Z) > "$tmp/board-out.json" || die 'andon issue board が落ちた'
jq -S '.issues | sort_by(.id)' "$tmp/board-out.json" > "$tmp/board-a.json"
jq -S 'sort_by(.id)' "$tmp/board-list.json" > "$tmp/board-b.json"
cmp -s "$tmp/board-a.json" "$tmp/board-b.json" || { diff "$tmp/board-a.json" "$tmp/board-b.json" >&2; die 'andon issue board の issues が kanban list --json --all と違う'; }
[ "$(jq -c '[.version, .older, .done, .project]' "$tmp/board-out.json")" = '[1,0,"done","board"]' ] || die "board の頭が違う: $(cat "$tmp/board-out.json")"
ok 'issue board: 全部の課題より前の --since で、issues が kanban list --json --all と同じ（ADR-0059 受け入れ条件 5）'
emit "$tmp/board-out.json" issue-board.json
(cd "$bk" && KANBAN_ROOT="$bk" "$andon" issue history --json --limit 1) > "$tmp/history-out.json" || die 'andon issue history が落ちた'
[ "$(jq -c '[.issues[].status, .more]' "$tmp/history-out.json")" = '["done",1]' ] || die "history の出力が違う: $(cat "$tmp/history-out.json")"
ok 'issue history: 片付いた課題を limit 件、more に残りの数'
emit "$tmp/history-out.json" issue-history.json

# 積んだ課題のレビューの引き継ぎ（ADR-0067 決めたこと 9・受け入れ条件 10）: 前の課題の PR の上に積んでいた間のレビュー（起点は分かれ目。
# dispatcher がレビュアーの課題に控えた review_base）は、前の課題が main に入ったあとの衝突の無い載せ替えで、新しい head に引き継がれ、
# review-request が頼み直しを求めない。squash で入ったときと、マージ commit で入ったときの両方で見る。担当の端末が書いた review_base は信じない
# （載せ替えの口 andon issue restack はまだ無いので、git rebase --onto で載せ替え、担当の端末でキーを消す）
# 偽の gh は初めの形のまま（PR の head は $tmp/prhead）
restacked() { # restacked <squash|merge> <review_base を書く端末>: 積んで、レビューして、載せ替えた課題の id を返す
    local how=$1 by=$2 g="$tmp/stk-$1-$2" fork s prv sid rv
    git init -q -b main "$g"
    printf 'func A() {\n\tx\n\tx\n\tx\n\tx\n\ty\n}\n' > "$g/a.txt"; echo p > "$g/p.txt"
    git -C "$g" add -A; git -C "$g" commit -qm base
    git -C "$g" switch -qc prev; echo P >> "$g/p.txt"; git -C "$g" commit -qam 'prev change'; fork=$(git -C "$g" rev-parse HEAD)
    git -C "$g" switch -qc stk; sed -i 's/^\ty$/\tY/' "$g/a.txt"; git -C "$g" commit -qam 'stacked change'; s=$(git -C "$g" rev-parse HEAD)
    prv=$(as t5 kanban add '前の課題' --profile claude)
    sid=$(as t5 kanban add '積んだ課題' --profile claude --after "$prv")
    as t5 kanban set "$sid" status=doing review=on must_fix=major reviewer=codex-review review_rounds=2 "worktree=$g" repo=github.com/example/app \
        stacked_on="$prv" stacked_base="$fork" >/dev/null
    echo "$s" > "$tmp/prhead"
    as t7 "$andon" issue report "$sid" --pr "$pr" <<<'## Report' >/dev/null
    rv=$(as dispatcher kanban add "$sid のレビュー（1 回目）" --parent "$sid" --profile codex-review --round 1)
    as "$by" kanban set "$rv" review_base="$fork" >/dev/null
    mkdir -p "kanban/issues/$rv/library"
    jq -n --arg c "$s" '{commit: $c, findings: []}' > "kanban/issues/$rv/library/findings.json"
    as dispatcher kanban start "$rv" >/dev/null; rev_report dispatcher "$rv"; as dispatcher kanban review "$rv" >/dev/null
    git -C "$g" switch -q main
    if [ "$how" = squash ]; then git -C "$g" merge -q --squash prev >/dev/null; git -C "$g" commit -qm 'prev (squash)'; else git -C "$g" merge -q --no-ff -m 'prev (merge)' prev >/dev/null; fi
    git -C "$g" update-ref refs/remotes/origin/main main; git -C "$g" symbolic-ref refs/remotes/origin/HEAD refs/remotes/origin/main
    git -C "$g" switch -q stk; git -C "$g" rebase -q --onto origin/main "$fork"
    [ "$(git -C "$g" rev-parse HEAD)" != "$s" ] || die "載せ替えで head が変わっていない（$how）"
    as t7 kanban set "$sid" stacked_on= stacked_base= >/dev/null
    git -C "$g" rev-parse HEAD > "$tmp/prhead"
    as t7 "$andon" issue report "$sid" <<<'## Report' >/dev/null
    echo "$sid"
}
for how in squash merge; do
    sid=$(restacked "$how" dispatcher)
    expect_fail 'そのレビューを引き継ぐので頼まない' as t7 "$andon" issue review-request "$sid" <<<'## Report'
done
ok 'review-request: 積んでいた間のレビュー（review_base から数えた差分）は、前の課題が squash・マージ commit のどちらで入っても、衝突の無い載せ替えのあとの head に引き継がれ、頼み直しを求めない'
sid=$(restacked squash t7)
as t7 "$andon" issue review-request "$sid" <<<'## Report' >/dev/null || { cat "$tmp/err" >&2; die '担当の端末が書いた review_base のレビューを引き継いだ'; }
jq -e '.review_request.round == 2' "kanban/issues/$sid/library/report.json" >/dev/null || die "担当の端末が書いた review_base で 2 回目を頼まない: $(jq -c .review_request "kanban/issues/$sid/library/report.json")"
ok 'review-request: 担当の端末が書いた review_base は信じず、既定の branch との merge-base から数えて、載せ替えのあとに頼み直す'

# 載せ替えの口 andon issue restack（ADR-0067 決めたこと 13・受け入れ条件 9。担当の口のままにするのは ADR-0068 決めたこと 15）。bare な origin と担当の clone で、前の課題の branch の上に
# 積んだ branch を作り、前の課題を main に入れてから打つ。偽の gh は呼び出しを $tmp/rs-log に 1 行ずつ足し（pr view は $tmp/rs-view を返す。
# pr edit --base と pr ready は $tmp/rs-view を書き換える）、origin の pre-receive は push を同じ記録に足す（$tmp/rs-pushfail があれば 1 回落ちる）
gh_scene '載せ替えの口（restack）'
cat > "$tmp/bin/gh" <<EOF
#!/bin/sh
echo "gh \$*" >> "$tmp/rs-log"
case "\$1 \$2 \$4 \$5" in
  "pr view --json "*)   # 求めた欄だけを切る（並びと足した欄に依らない）。欄 baseRefName と isDraft を持たなければ（restack の読みでなければ）99
    case ",\$5," in *,baseRefName,*) case ",\$5," in *,isDraft,*) ;; *) echo "unexpected gh \$*" >&2; exit 99 ;; esac ;; *) echo "unexpected gh \$*" >&2; exit 99 ;; esac
    jq -c --arg f "\$5" '. as \$v | reduce (\$f | split(","))[] as \$k ({}; .[\$k] = \$v[\$k])' "$tmp/rs-view" ;;
  "pr edit --base "*) jq --arg b "\$5" '.baseRefName = \$b' "$tmp/rs-view" > "$tmp/rs-view.new" && mv "$tmp/rs-view.new" "$tmp/rs-view" ;;
  "pr ready  ") jq '.isDraft = false' "$tmp/rs-view" > "$tmp/rs-view.new" && mv "$tmp/rs-view.new" "$tmp/rs-view" ;;
  "pr list example/app --head") cat "$tmp/rs-list" ;;   # branch から引いた PR の URL（--jq で 1 つ目の url を出した形。無ければ空）
  *) echo "unexpected gh \$*" >&2; exit 99 ;;
esac
EOF
stacked() { # stacked <名前> <squash|merge>: 積んだ課題を作り、id を $rs、worktree を $rg、分かれ目を $rf、積んだ commit を $rc に置く。前の課題 $rp は todo
    local o="$tmp/rs-$1.git"
    rg="$tmp/rs-$1"
    git init -q --bare -b main "$o"
    printf '#!/bin/sh\nif [ -e "%s" ]; then rm -f "%s"; echo "偽の push の失敗" >&2; exit 1; fi\necho push >> "%s"\n' "$tmp/rs-pushfail" "$tmp/rs-pushfail" "$tmp/rs-log" > "$o/hooks/pre-receive"
    chmod +x "$o/hooks/pre-receive"
    git clone -q "$o" "$rg" 2>/dev/null; git -C "$rg" symbolic-ref HEAD refs/heads/main
    printf 'a1\na2\na3\na4\na5\n' > "$rg/a.txt"; printf 'p1\n' > "$rg/p.txt"; printf 'm1\n' > "$rg/m.txt"
    git -C "$rg" add -A; git -C "$rg" commit -qm base; git -C "$rg" push -q origin main 2>/dev/null || die "$1: 見本の origin へ push できない"
    git -C "$rg" switch -qc prev; echo p2 >> "$rg/p.txt"; git -C "$rg" commit -qam 'prev change'; rf=$(git -C "$rg" rev-parse HEAD)
    git -C "$rg" push -q origin prev 2>/dev/null
    git -C "$rg" switch -qc stk; sed -i 's/^a5$/A5/' "$rg/a.txt"; git -C "$rg" commit -qam 'stacked change'; rc=$(git -C "$rg" rev-parse HEAD)
    git -C "$rg" push -q origin stk 2>/dev/null
    rp=$(as t5 kanban add "前の課題（$1）" --profile claude)
    rs=$(as t5 kanban add "積んだ課題（$1）" --profile claude --after "$rp")
    as t5 kanban set "$rs" status=doing review=on must_fix=major "worktree=$rg" branch=stk repo=github.com/example/app stacked_on="$rp" stacked_base="$rf" >/dev/null
    mkdir -p "kanban/issues/$rs/library"
    jq -n --arg c "$rc" --arg pr "$pr" '{commit: $c, pr: $pr}' > "kanban/issues/$rs/library/report.json"
    echo '{"state": "OPEN", "baseRefName": "prev", "isDraft": true}' > "$tmp/rs-view"
    # 前の課題を origin の main に入れる（別の clone から。担当の clone の origin/main は古いまま）
    git clone -q "$o" "$rg-m" 2>/dev/null; git -C "$rg-m" fetch -q origin prev
    if [ "$2" = squash ]; then git -C "$rg-m" merge -q --squash origin/prev >/dev/null; git -C "$rg-m" commit -qm 'prev (squash)'
    else git -C "$rg-m" merge -q --no-ff -m 'prev (merge)' origin/prev >/dev/null; fi
    git -C "$rg-m" push -q origin main 2>/dev/null || die "$1: 前の課題を origin の main へ入れられない"
    : > "$tmp/rs-log"
}
rkey() { kanban show "$rs" --json | jq -r '[.issue.stacked_on // "", .issue.stacked_base // "", .issue.restack_onto // ""] | join(",")'; }
restacked_ok() { # restacked_ok <場面>: 載せ替えが済んだ形（main の先・差分は自分の変更だけ・付け替えが push より先・draft が外れた・キーが消えた）
    git -C "$rg" fetch -q origin
    [ "$(git -C "$rg" merge-base HEAD origin/main)" = "$(git -C "$rg" rev-parse origin/main)" ] || die "$1: 既定の branch の先に載っていない: $(git -C "$rg" log --oneline -5)"
    [ "$(git -C "$rg" diff --name-only origin/main HEAD)" = a.txt ] || die "$1: 既定の branch との差分が自分の変更だけでない: $(git -C "$rg" diff --name-only origin/main HEAD)"
    [ "$(git -C "$rg" rev-parse origin/stk)" = "$(git -C "$rg" rev-parse HEAD)" ] || die "$1: 載せ替えた branch を push していない"
    grep -n -e '^gh pr edit' -e '^push$' -e '^gh pr ready' "$tmp/rs-log" | tail -3 | cut -d: -f2- | tr '\n' '|' > "$tmp/rs-order"
    [ "$(cat "$tmp/rs-order")" = "gh pr edit $pr --base main|push|gh pr ready $pr|" ] || die "$1: 付け替え・push・draft の順が違う: $(cat "$tmp/rs-log")"
    jq -e '.baseRefName == "main" and .isDraft == false' "$tmp/rs-view" >/dev/null || die "$1: 向き先が main でない・draft のまま: $(cat "$tmp/rs-view")"
    [ "$(rkey)" = ,, ] || die "$1: stacked_on・stacked_base・restack_onto が残った: $(rkey)"
}
stacked squash squash
as t7 "$andon" issue restack "$rs" > "$tmp/out" || die "前の課題が done でないのに restack が 0 で終わらない: $(cat "$tmp/out")"
grep -q 'まだ done でない' "$tmp/out" && [ "$(git -C "$rg" rev-parse HEAD)" = "$rc" ] && [ ! -s "$tmp/rs-log" ] && [ "$(rkey)" = "$rp,$rf," ] ||
    die "前の課題が done でないのに何か変えた: $(cat "$tmp/out") $(cat "$tmp/rs-log") $(rkey)"
ok 'restack: 前の課題がまだ done でなければ、何も変えずに 1 行出して 0 で終わる'
as t5 kanban set "$rp" status=done --force >/dev/null
expect_fail "前の課題 $rp が done になった。先に andon issue restack $rs" as t7 "$andon" issue submit "$rs"
ok 'ready: 積んだ課題の前の課題が done になったら、載せ替えるまで review にしない'
as t7 "$andon" issue restack "$rs" > "$tmp/out" || die "squash の前の課題のあとの restack が落ちた: $(cat "$tmp/out")"
restacked_ok squash
grep -q 'ふつうの課題になった' "$tmp/out" || die "載せ替えた 1 行を出さない: $(cat "$tmp/out")"
stacked merge merge
as t5 kanban set "$rp" status=done --force >/dev/null
as t7 "$andon" issue restack "$rs" > "$tmp/out" || die "マージ commit の前の課題のあとの restack が落ちた: $(cat "$tmp/out")"
restacked_ok merge
ok 'restack: 前の課題が squash でもマージ commit でも入ったあと、既定の branch の先へ載せ、差分は自分の変更だけ、付け替えを push より先に打ち、draft を外し、キーを消す'
as t7 "$andon" issue restack "$rs" > "$tmp/out" || die "済んだあとの restack が落ちた: $(cat "$tmp/out")"
grep -q '積んでいない' "$tmp/out" || die "済んだあとの restack が積んでいないと言わない: $(cat "$tmp/out")"
# PR を出したが報告に pr をまだ書いていない: branch から PR を引いて、付け替えと draft を外すことを飛ばさない
stacked nopr squash
jq -n --arg c "$rc" '{commit: $c}' > "kanban/issues/$rs/library/report.json"
echo "$pr" > "$tmp/rs-list"
as t5 kanban set "$rp" status=done --force >/dev/null
as t7 "$andon" issue restack "$rs" > "$tmp/out" || die "報告に pr の無い restack が落ちた: $(cat "$tmp/out")"
grep -q '^gh pr list --repo example/app --head stk ' "$tmp/rs-log" || die "報告に pr が無いのに branch から PR を引かない: $(cat "$tmp/rs-log")"
restacked_ok nopr
rm -f "$tmp/rs-list"
ok 'restack: 報告に pr がまだ無くても、branch から PR を引いて向き先の付け替えと draft を外すことを飛ばさない'
# 変種: branch から引いても PR が無い（まだ出していない）: push とキーを消すことだけをし、PR には触らない
stacked nopr-none squash
jq -n --arg c "$rc" '{commit: $c}' > "kanban/issues/$rs/library/report.json"
: > "$tmp/rs-list"
as t5 kanban set "$rp" status=done --force >/dev/null
as t7 "$andon" issue restack "$rs" > "$tmp/out" || die "PR の無い restack が落ちた: $(cat "$tmp/out")"
git -C "$rg" fetch -q origin
[ "$(git -C "$rg" diff --name-only origin/main HEAD)" = a.txt ] && [ "$(git -C "$rg" rev-parse origin/stk)" = "$(git -C "$rg" rev-parse HEAD)" ] && [ "$(rkey)" = ,, ] ||
    die "PR の無い restack が載せ替え・push・キーを消すことをしない: $(rkey) $(cat "$tmp/rs-log")"
if grep -q -e '^gh pr edit' -e '^gh pr ready' -e '^gh pr view' "$tmp/rs-log"; then die "PR が無いのに PR に触った: $(cat "$tmp/rs-log")"; fi
grep -q '^gh pr list --repo example/app --head stk ' "$tmp/rs-log" || die '前提: branch から PR を引いていない'
grep -q -e '^gh pr edit' <<<"gh pr edit $pr --base main" || die '上の否定の grep が、記録の付け替えの行に当たらない'
rm -f "$tmp/rs-list"
ok 'restack: branch から引いても PR が無ければ、載せ替えて push しキーを消すだけで、PR には触らない'

# 衝突: 前の課題のあとの main が、積んだ課題と同じ行を変えている。1 で止まり、解いて git rebase --continue のあと打ち直すと済む
stacked conflict squash
sed -i 's/^a5$/B5/' "$rg-m/a.txt"; git -C "$rg-m" commit -qam 'main changes a5'; git -C "$rg-m" push -q origin main 2>/dev/null; : > "$tmp/rs-log"
as t5 kanban set "$rp" status=done --force >/dev/null
expect_fail '衝突を解いて git rebase --continue' as t7 "$andon" issue restack "$rs"
[ "$(kanban show "$rs" --json | jq -r '.issue.stacked_on')" = "$rp" ] && ! grep -q '^push$' "$tmp/rs-log" || die "衝突したのにキーを消した・push した: $(rkey) $(cat "$tmp/rs-log")"
expect_fail 'rebase の途中' as t7 "$andon" issue restack "$rs"
sed -i 's/^<<<<<<<.*$//; s/^=======$//; s/^>>>>>>>.*$//; s/^B5$//' "$rg/a.txt"; sed -i '/^$/d' "$rg/a.txt"
git -C "$rg" add a.txt; GIT_EDITOR=true git -C "$rg" rebase --continue >/dev/null 2>&1 || die "衝突を解いた rebase が続かない: $(git -C "$rg" status --short)"
as t7 "$andon" issue restack "$rs" > "$tmp/out" || die "衝突を解いたあとの restack が落ちた: $(cat "$tmp/out") $(cat "$tmp/err" 2>/dev/null)"
restacked_ok conflict
ok 'restack: 衝突したら rebase の途中で 1 で止まり（途中で打ち直しても止まる）、解いて git rebase --continue のあと打ち直すと済む'

# push の失敗のあとの打ち直し: 分かれ目より後の main に、同じ行を 2 回変えた commit の並びが在る。済んだ rebase を打ち直すと main の
# commit を積み直して偽の衝突で止まるので、打ち直しは rebase をせずに続きから進む（事実 17）
stacked retry squash   # 場面の名前は置き場の名前になる（$tmp/rs-pushfail は push を落とす印なので使わない）
sed -i 's/^m1$/m2/' "$rg-m/m.txt"; git -C "$rg-m" commit -qam 'm to m2'
sed -i 's/^m2$/m3/' "$rg-m/m.txt"; git -C "$rg-m" commit -qam 'm to m3'; git -C "$rg-m" push -q origin main 2>/dev/null; : > "$tmp/rs-log"
as t5 kanban set "$rp" status=done --force >/dev/null
touch "$tmp/rs-pushfail"
expect_fail 'push できない' as t7 "$andon" issue restack "$rs"
[ "$(kanban show "$rs" --json | jq -r '.issue.restack_onto')" = "$(git -C "$rg" rev-parse origin/main)" ] || die "push の失敗のあと restack_onto が移す先でない: $(rkey)"
mid=$(git -C "$rg" rev-parse HEAD)
as t7 "$andon" issue restack "$rs" > "$tmp/out" || die "push の失敗のあとの打ち直しが落ちた: $(cat "$tmp/out")"
[ "$(git -C "$rg" rev-parse HEAD)" = "$mid" ] || die '打ち直しで rebase をやり直した（HEAD が変わった）'
restacked_ok retry
# 対照: 済んだ rebase を同じ分かれ目から打ち直すと、この origin では済まない（打ち直しが rebase をしないことに意味がある）
git -C "$rg" switch -q --detach "$mid"
if git -C "$rg" rebase -q --onto "$(git -C "$rg" rev-parse origin/main)" "$rf" >/dev/null 2>&1; then
    die '対照: 済んだ rebase を同じ分かれ目から打ち直しても衝突しない（この origin が事実 17 の形でない）'
fi
git -C "$rg" rebase --abort
gh_restore
ok 'restack: rebase のあとの push を 1 回失敗させてから打ち直すと、rebase をやり直さずに続きから済む（main に同じ行を 2 回変えた commit の並びがあっても）'

# 積んで起動する（ADR-0067 決めたこと 1・4・5・受け入れ条件 1・2）: 前の課題が review にいて、その PR の今の head に今の review の回の
# gate の記録（approve）があるとき、after でそれを待つ queued の課題に andon issue start を打つと、前の課題の PR の head から branch を切り、
# stacked_on・stacked_base を Chief of Staff の端末で書いて doing にする。条件を 1 つずつ欠くと、理由を 1 行出して断り、何も残さない。
# 偽の gh は前の課題の PR を $tmp/st-view で返す。案件の repo は start の場面の bare な origin とその clone（$appdir）
gh_scene '積んで起動する（start）'
cat > "$tmp/bin/gh" <<EOF
#!/bin/sh
case "\$1 \$2 \$4 \$5" in
  "pr view --json "*)   # 求めた欄だけを切る（並びと足した欄に依らない）。欄 headRefOid と headRefName を持たなければ（start の読みでなければ）99
    case ",\$5," in *,headRefOid,*) case ",\$5," in *,headRefName,*) ;; *) echo "unexpected gh \$*" >&2; exit 99 ;; esac ;; *) echo "unexpected gh \$*" >&2; exit 99 ;; esac
    jq -c --arg f "\$5" '. as \$v | reduce (\$f | split(","))[] as \$k ({}; .[\$k] = \$v[\$k])' "$tmp/st-view" ;;
  *) echo "unexpected gh \$*" >&2; exit 99 ;;
esac
EOF
git -C "$appdir" fetch -q origin main; git -C "$appdir" switch -qc stack-prev origin/main
echo prev > "$appdir/prev.txt"; git -C "$appdir" add prev.txt; git -C "$appdir" commit -qm 'prev change'
sp=$(git -C "$appdir" rev-parse HEAD); git -C "$appdir" push -q origin stack-prev 2>/dev/null; git -C "$appdir" switch -q --detach origin/main
pv() { jq -n --arg h "${2:-$sp}" --arg s "${1:-OPEN}" '{state: $s, headRefOid: $h, headRefName: "stack-prev"}' > "$tmp/st-view"; }
pv
gateat() { jq -n --arg h "$2" --arg at "$3" --arg d "${4:-approve}" '{at: $at, decision: $d, head: $h}' > "kanban/issues/$1/library/gate/$2.json"; }
prevof() { # prevof <タイトル>: review にいる前の課題（PR の head は $sp、今の回の gate の記録は approve）を作り、id を返す
    local p
    p=$(kanban add "$1" --repo github.com/example/app --profile claude --brief - <<<'# prev')
    keys "$p"; kanban start "$p" >/dev/null; kanban review "$p" >/dev/null
    mkdir -p "kanban/issues/$p/library/gate"
    jq -n --arg c "$sp" --arg pr "$pr" '{commit: $c, pr: $pr}' > "kanban/issues/$p/library/report.json"
    gateat "$p" "$sp" "$(date -u +%Y-%m-%dT%H:%M:%SZ)"
    echo "$p"
}
nextof() { # nextof <タイトル> <after…>: after で待つ queued の課題を作り、id を返す
    local n t=$1; shift
    n=$(kanban add "$t" --repo github.com/example/app --profile claude --after "$(IFS=,; echo "$*")" --brief - <<<'# next')
    keys "$n"; echo "$n"
}
sp1=$(prevof 'Stack prev')
sn1=$(nextof 'Stack next' "$sp1")
[ "$(field "$sn1" status)" = queued ] || die "前提: 後ろの課題が queued でない: $(field "$sn1" status)"
"$andon" waiting list --json > "$tmp/st-wait" || die "andon waiting list が落ちた"
jq -e --arg n "$sn1" --arg p "$sp1" '.stackable == [{id: $n, on: $p}]' "$tmp/st-wait" >/dev/null || die "stackable に出ない: $(jq -c .stackable "$tmp/st-wait")"
"$andon" issue start "$sn1" --dry-run --json > "$tmp/st-dry" || die "積む start の dry-run が落ちた: $(cat "$tmp/st-dry")"
jq -e --arg p "$sp1" --arg s "$sp" --arg n "$sn1" '.stacked_on == $p and .stacked_base == $s and .stack_branch == "stack-prev"
  and .branch == "demo/\($n)-stack-next" and (.worktree | endswith("/demo-\($n)"))
  and ([.checks[] | select(.name == "after" and .result == "ok")] | length) == 1' "$tmp/st-dry" >/dev/null || die "dry-run が積むことを出さない: $(cat "$tmp/st-dry")"
[ "$(field "$sn1" status)" = queued ] && [ -z "$(field "$sn1" stacked_on)" ] || die 'dry-run が kanban を書いた'
"$andon" issue start "$sn1" > "$tmp/out" || die "積む start が落ちた: $(cat "$tmp/err" 2>/dev/null) $(cat "$tmp/out")"
swt=$ANDON_WORKSPACE/.worktrees/app/demo-$sn1
[ "$(git -C "$swt" merge-base HEAD "$sp")" = "$sp" ] && [ "$(git -C "$swt" rev-parse HEAD)" = "$sp" ] || die "branch の根元が前の課題の PR の head でない: $(git -C "$swt" log --oneline -3)"
[ "$(git -C "$swt" rev-parse --abbrev-ref HEAD)" = "demo/$sn1-stack-next" ] || die "branch の名前: $(git -C "$swt" rev-parse --abbrev-ref HEAD)"
[ "$(field "$sn1" status)" = doing ] && [ "$(field "$sn1" stacked_on)" = "$sp1" ] && [ "$(field "$sn1" stacked_base)" = "$sp" ] || die "kanban: $(kanban show "$sn1" --json | jq -c .issue)"
jq -se --arg n "$sn1" '[.[] | select(.id == $n and (.change | has("stacked_on")))] | length == 1 and .[0].by == "terminal:t5"' kanban/log.jsonl >/dev/null || die '積んだ印を書いたのが Chief of Staff の端末でない'
grep -q "前の課題 \`$sp1\` の PR の branch \`stack-prev\`" "$tmp/hc/log" && grep -q -- "gh pr create --draft --base stack-prev" "$tmp/hc/log" || die "最初のメッセージに積んだことと PR の出し方が無い: $(tail -5 "$tmp/hc/log")"
ok 'start: 積める queued の課題は、前の課題の PR の head から branch を切り、stacked_on・stacked_base を Chief of Staff の端末で書いて doing にし、最初のメッセージに draft の PR の出し方を足す（受け入れ条件 1）'
"$andon" waiting list --json > "$tmp/st-wait"
jq -e '.stackable == []' "$tmp/st-wait" >/dev/null || die "起動した課題が stackable に残る: $(jq -c .stackable "$tmp/st-wait")"
ok 'waiting list: 起動した積んだ課題は stackable から外れる'

# 受け入れ条件 2: 条件を 1 つずつ欠いた課題。断ったあと、worktree も branch もキーも残さない
nothing_left() { # nothing_left <id> <タイトルの英字の短い形>
    [ ! -e "$ANDON_WORKSPACE/.worktrees/app/demo-$1" ] && [ -z "$(git -C "$appdir" branch --list "demo/$1-$2")" ] \
      && [ -z "$(git -C "$appdir" ls-remote --heads origin "demo/$1-$2")" ] && [ "$(field "$1" status)" = queued ] \
      && [ -z "$(field "$1" stacked_on)$(field "$1" stacked_base)$(field "$1" branch)$(field "$1" worktree)" ] || die "$1: 断ったのに何か残った: $(kanban show "$1" --json | jq -c .issue)"
}
sp2=$(prevof 'Stack prev two')
sq2=$(kanban add 'Other todo' --repo github.com/example/app --profile claude --brief - <<<'# x')
sn2=$(nextof 'Stack two' "$sp2" "$sq2")
expect_fail "の待つ相手が 2 つ残る" "$andon" issue start "$sn2"
nothing_left "$sn2" stack-two
sp3=$(kanban add 'Stack prev doing' --repo github.com/example/app --profile claude --brief - <<<'# x'); keys "$sp3"; kanban start "$sp3" >/dev/null
sn3=$(nextof 'Stack doing' "$sp3")
expect_fail "前の課題 $sp3 が review でない（doing）" "$andon" issue start "$sn3"
nothing_left "$sn3" stack-doing
sp4=$(prevof 'Stack prev held')
sn4=$(nextof 'Stack held' "$sp4")
kanban set "$sp4" "hold=$sq2" >/dev/null
expect_fail "前の課題 $sp4 が止められている" "$andon" issue start "$sn4"
nothing_left "$sn4" stack-held
kanban set "$sp4" hold= >/dev/null
sp5=$(prevof 'Stack prev nogate')
sn5=$(nextof 'Stack nogate' "$sp5")
rm "kanban/issues/$sp5/library/gate/$sp.json"
expect_fail "前の課題 $sp5 の今の head（${sp:0:12}）に、今の review の回の gate の記録が無い" "$andon" issue start "$sn5"
nothing_left "$sn5" stack-nogate
gateat "$sp5" "$sp" "2000-01-01T00:00:00Z"   # 前の review の回の記録は数えない
expect_fail "今の review の回の gate の記録が無い" "$andon" issue start "$sn5"
nothing_left "$sn5" stack-nogate
sp6=$(prevof 'Stack prev lib')
sn6=$(kanban add 'Stack lib' --repo github.com/example/lib --profile claude --after "$sp6" --brief - <<<'# x'); keys "$sn6"
expect_fail "前の課題 $sp6 の repo（github.com/example/app）が $sn6 の repo（github.com/example/lib）と違う" "$andon" issue start "$sn6"
[ -z "$(field "$sn6" stacked_on)$(field "$sn6" worktree)" ] && [ "$(field "$sn6" status)" = queued ] || die "repo の違う課題で何か残った"
ok 'start: 待つ相手が 2 つ残る・前の課題が doing・前の課題が止められている・前の課題の今の head に今の回の gate の記録が無い・repo が違う課題は、理由を 1 行出して断り、worktree も branch もキーも残さない（受け入れ条件 2）'
# Chief of Staff でない端末（別の端末・端末の外）で打つと、書いた積んだ印を kanban が信じず kanban start が落ちるので、作る前に断る
sp8=$(prevof 'Stack prev cos')
sn8=$(nextof 'Stack cos' "$sp8")
expect_fail "積んで起動できるのは Chief of Staff の端末（t5）だけ" env HC_TERMINAL_ID=t9 "$andon" issue start "$sn8"
nothing_left "$sn8" stack-cos
expect_fail "積んで起動できるのは Chief of Staff の端末（t5）だけ" env -u HC_TERMINAL_ID "$andon" issue start "$sn8"
nothing_left "$sn8" stack-cos
"$andon" waiting list --json > "$tmp/st-wait"
jq -e --arg n "$sn8" '[.stackable[] | select(.id == $n)] | length == 1' "$tmp/st-wait" >/dev/null || die "前提: $sn8 が積める課題でない: $(jq -c .stackable "$tmp/st-wait")"
ok 'start: 積む起動を Chief of Staff でない端末や端末の外で打つと、何も作らずに断る（積める課題のままにする）'
# GitHub と origin で確かめる所: PR が open でない・PR の今の head が gate の通した commit と違う・origin の branch の先が違う
sp7=$(prevof 'Stack prev gh')
sn7=$(nextof 'Stack gh' "$sp7")
pv MERGED
expect_fail "前の課題 $sp7 の PR が open でない（MERGED）" "$andon" issue start "$sn7"
nothing_left "$sn7" stack-gh
pv OPEN "$c1"
expect_fail "前の課題 $sp7 の PR の今の head（${c1:0:12}）が gate の通した commit（${sp:0:12}）と違う" "$andon" issue start "$sn7"
nothing_left "$sn7" stack-gh
pv
git -C "$appdir" switch -q stack-prev; echo more >> "$appdir/prev.txt"; git -C "$appdir" commit -qam 'prev moved'; git -C "$appdir" push -q origin stack-prev 2>/dev/null
git -C "$appdir" switch -q --detach origin/main; git -C "$appdir" update-ref refs/remotes/origin/stack-prev "$sp"
expect_fail "前の課題の branch origin/stack-prev の先（" "$andon" issue start "$sn7"
nothing_left "$sn7" stack-gh
gh_restore
ok 'start: 前の課題の PR が open でない・PR の今の head が gate の通した commit と違う・origin の branch の先が違う（取り直して見る）ときも断り、何も残さない'
# ADR-0075 受け入れ条件 7: トリアージの apply が課題を足したあと、予約キーを書く前に止まった（予約キーの kanban set が落ちる）。
# そのあと別の端末の Chief of Staff（t8）が andon issue start を打つと、断られずに起動し、委譲に merge があれば merge=auto で埋める
jq '.delegation = {version: 1, project: "demo", preset: "work", grants: []}' "$tmp/plant/projects/demo/project.json" > "$tmp/p.json" && cp "$tmp/p.json" "$tmp/plant/projects/demo/project.json"
GIT_AUTHOR_EMAIL=owner@example.com git -C "$tmp/plant" commit -qam 'delegation: merge B'
tsrc=$(kanban add '止まる直しの元' --repo github.com/example/app)
printf '## オーナーに聞くこと\n- 止まる直しの問い\n' | kanban report "$tsrc" >/dev/null
kanban done "$tsrc" >/dev/null
ttr=$(kanban add 'トリアージ: 止まる')
mkdir -p "kanban/issues/$ttr/library"
"$andon" triage collect --limit 1000 > "kanban/issues/$ttr/library/items.json"
jq '{goal:"止まる",collected:"2026-11-20T00:00:00Z",items:[.items[]|select(.kind=="question" and .text=="- 止まる直しの問い")
  |{key,commit,decision:"fix",reason:"直す",issue:{title:"Delegated stop",repo:"github.com/example/app",profile:"claude",review:"off",brief:"# Delegated stop"}}]}' \
  "kanban/issues/$ttr/library/items.json" > "kanban/issues/$ttr/library/decisions.json"
jq -e '.items|length==1' "kanban/issues/$ttr/library/decisions.json" >/dev/null || die "止まる直しの決定を作れない: $(jq -c '[.items[]|select(.kind=="question")]' "kanban/issues/$ttr/library/items.json")"
mkdir -p "$tmp/failset"
printf '#!/bin/sh\ncase "$1 $3" in "set review="*) echo "予約キーを書けない" >&2; exit 1 ;; esac\nexec %s "$@"\n' "$kanban" > "$tmp/failset/kanban"
chmod +x "$tmp/failset/kanban"
expect_fail '予約キーを書けない' env PATH="$tmp/failset:$PATH" HC_TERMINAL_ID=t5 "$andon" triage apply "$ttr"
tmade=$(jq -r '.items[0].created_issue // empty' kanban/library/triage/*-"$ttr".json)
[ -n "$tmade" ] && [ -z "$(field "$tmade" merge)$(field "$tmade" review)" ] || die "止まった直しの課題が記録に無いか、予約キーを持つ: $tmade"
kanban config set chief_of_staff=t8 >/dev/null
HC_TERMINAL_ID=t8 "$andon" issue start "$tmade" > "$tmp/out" 2>&1 || die "別の端末の Chief of Staff が止まった直しの課題を起動できない: $(cat "$tmp/out")"
[ "$(field "$tmade" status)" = doing ] && [ "$(field "$tmade" merge)" = auto ] || die "止まった直しの課題の merge が auto でない: $(kanban show "$tmade" --json | jq -c .issue)"
jq -e --arg id "$tmade" 'select(.id == $id and (.change | has("merge"))) | .change.merge == "auto" and .by == "terminal:t8"' kanban/log.jsonl >/dev/null \
  || die "止まった直しの課題の merge を書いたのが t8 の auto でない: $(jq -c --arg id "$tmade" 'select(.id == $id)' kanban/log.jsonl)"
kanban config set chief_of_staff=t5 >/dev/null
ok 'start: 予約キーを書く前に止まったトリアージの直しの課題を、別の端末の Chief of Staff が起動すると、委譲に merge があれば merge=auto で埋める（ADR-0075 受け入れ条件 7）'
# トリアージの apply が足す直しの課題の依頼書の Settings 欄は、andon issue create と同じに既定から変えた行に ★ を付けるので、
# andon issue start --dry-run は欄を書き直さない（依頼書のまま渡す）
tsrc=$(kanban add '印の直しの元' --repo github.com/example/app)
printf '## オーナーに聞くこと\n- 印の直しの問い\n' | kanban report "$tsrc" >/dev/null
kanban done "$tsrc" >/dev/null
ttr=$(kanban add 'トリアージ: 印')
mkdir -p "kanban/issues/$ttr/library"
"$andon" triage collect --limit 1000 > "kanban/issues/$ttr/library/items.json"
jq '{goal:"印",collected:"2026-11-20T00:00:00Z",items:[.items[]|select(.kind=="question" and .text=="- 印の直しの問い")
  |{key,commit,decision:"fix",reason:"直す",issue:{title:"Delegated mark",repo:"github.com/example/app",profile:"claude",review:"on",brief:"# Delegated mark"}}]}' \
  "kanban/issues/$ttr/library/items.json" > "kanban/issues/$ttr/library/decisions.json"
HC_TERMINAL_ID=t5 "$andon" triage apply "$ttr" > "$tmp/out" 2>&1 || die "印の直しのトリアージを当てられない: $(cat "$tmp/out")"
tmade=$(jq -r '.items[0].created_issue // empty' kanban/library/triage/*-"$ttr".json)
[ -n "$tmade" ] && [ "$(field "$tmade" merge)" = auto ] && [ "$(field "$tmade" review)" = on ] || die "印の直しの課題が無いか、merge=auto・review=on でない: $tmade"
grep -qx -- '- Merge: auto ★' "kanban/issues/$tmade/brief.md" && grep -qx -- '- Review: on ★' "kanban/issues/$tmade/brief.md" \
  || die "直しの課題 $tmade の依頼書の Settings に ★ が無い: $(cat "kanban/issues/$tmade/brief.md")"
HC_TERMINAL_ID=t5 "$andon" issue start "$tmade" --dry-run --json > "$tmp/dry" 2>"$tmp/err" || die "印の直しの課題の dry-run が落ちた: $(cat "$tmp/err")"
jq -e --rawfile b "kanban/issues/$tmade/brief.md" '.brief == $b and ([.checks[] | select(.name == "copy") | .detail] == ["依頼書の ## Settings の写しは予約キーと合っている"])' "$tmp/dry" >/dev/null \
  || die "start --dry-run がトリアージの直しの課題の欄を書き直す: $(jq -c '{brief, checks: [.checks[] | select(.name == "copy")]}' "$tmp/dry")"
ok 'start: トリアージの apply が足した直しの課題の依頼書は、既定から変えた行に ★ があり、start --dry-run が欄を書き直さない'

# publish（ADR-0085 受け入れ条件 5。ADR-0085 決めたこと 3・5）: project.json の pr_artifacts が false か、project.json が読めないとき、PUT は届かない。
# gate の記録が無い課題で手で打つと断る。--dry-run はファイルを作らず送らない。通るときは判定した head に結び付けて「検証」を出す
gh_scene publish
cat > "$tmp/bin/gh" <<EOF
#!/bin/sh
case "\$1 \$2 \$3 \$4" in
  "api -X PUT repos/example/app/pulls/7/artifacts/"*) echo "\$4" >> "$tmp/gh-put"; cat >> "$tmp/gh-put-body"; echo >> "$tmp/gh-put-body"; exit 0 ;;
esac
exec "$tmp/gh0" "\$@"
EOF
chmod +x "$tmp/bin/gh"; rm -f "$tmp/gh-put" "$tmp/gh-put-body"
puts() { if [ -f "$tmp/gh-put" ]; then wc -l < "$tmp/gh-put" | tr -d ' '; else echo 0; fi; }
pb=$(git -C "$appdir" rev-parse HEAD)
pa=$(kanban add 'Artifact を出す' --repo github.com/example/app)
pl=kanban/issues/$pa/library; mkdir -p "$pl/gate" "$pl/runs"
as t9 kanban start "$pa" >/dev/null; as t9 kanban review "$pa" >/dev/null   # 出すのは review か done の課題（手で打つ回も）
# report.json の pr は判定のあとに別の PR（8）へ書き換わった形。送り先は判定した PR（gate の記録の pr の 7）で、8 へは送らない
jq -n --arg c "$pb" '{commit: $c, pr: "https://github.com/example/app/pull/8", acceptance: [{id: "1", result: "pass", evidence: "go test の出力 library/runs/1.log", run: 1, text: "判定が同じ。"}]}' > "$pl/report.json"
jq -n --arg c "$pb" '{id: 1, command: ["go", "test", "./..."], expect: "pass", exit_code: 0, commit: $c, dirty: false, started_at: "2026-12-16T05:00:00Z", finished_at: "2026-12-16T05:00:01Z", output: "runs/1.log", output_bytes: 9, truncated: false}' > "$pl/runs/1.json"
echo 'secret-output-line' > "$pl/runs/1.log"
pn=$(kanban add 'gate の記録が無い' --repo github.com/example/app)
rc=0; "$andon" issue publish "$pn" > "$tmp/out" 2>"$tmp/err" || rc=$?
[ "$rc" = 3 ] && grep -q 'gate の記録が無い' "$tmp/err" && [ "$(puts)" = 0 ] || die "gate の記録が無い課題で手で打っても断らない: rc=$rc $(cat "$tmp/err")"
jq -n --arg h "$pb" --arg at "$(date -u +%Y-%m-%dT%H:%M:%SZ)" '{at: $at, id: "x", pr: "https://github.com/example/app/pull/7", head: $h, decision: "needs_human", reasons: []}' > "$pl/gate/$pb.json"
"$andon" issue publish "$pa" --dry-run > "$tmp/out" 2>"$tmp/err" || die "--dry-run が落ちた: $(cat "$tmp/err")"
grep -q '^# 検証' "$tmp/out" && grep -q '判定が同じ。' "$tmp/out" && ! grep -q 'secret-output-line' "$tmp/out" && [ "$(puts)" = 0 ] && [ ! -e "$pl/artifacts" ] \
  || die "--dry-run が本文を出さないか、送るかファイルを作った: $(cat "$tmp/out"; ls "$pl")"
jq '.pr_artifacts = false' "$tmp/plant/projects/demo/project.json" > "$tmp/p.json" && cp "$tmp/p.json" "$tmp/plant/projects/demo/project.json"
GIT_AUTHOR_EMAIL=owner@example.com git -C "$tmp/plant" commit -qam 'pr_artifacts: false'
rc=0; "$andon" issue publish "$pa" > "$tmp/out" 2>"$tmp/err" || rc=$?
[ "$rc" = 4 ] && grep -q 'pr_artifacts が false' "$tmp/err" && [ "$(puts)" = 0 ] && [ ! -e "$pl/artifacts" ] || die "pr_artifacts が false でも出す: rc=$rc $(cat "$tmp/err")"
jq 'del(.pr_artifacts)' "$tmp/plant/projects/demo/project.json" > "$tmp/p.json" && cp "$tmp/p.json" "$tmp/plant/projects/demo/project.json"
git -C "$tmp/plant" commit -qam 'オーナーでない者が書いた project.json'
rc=0; "$andon" issue publish "$pa" > "$tmp/out" 2>"$tmp/err" || rc=$?
[ "$rc" = 4 ] && grep -q 'project.json が読めない' "$tmp/err" && [ "$(puts)" = 0 ] && [ ! -e "$pl/artifacts" ] || die "project.json が読めないのに出す: rc=$rc $(cat "$tmp/err")"
jq '.pr_artifacts = true' "$tmp/plant/projects/demo/project.json" > "$tmp/p.json" && cp "$tmp/p.json" "$tmp/plant/projects/demo/project.json"
GIT_AUTHOR_EMAIL=owner@example.com git -C "$tmp/plant" commit -qam 'pr_artifacts: true'
"$andon" issue publish "$pa" > "$tmp/out" 2>"$tmp/err" || die "読める project.json で出せない: $(cat "$tmp/err")"
[ "$(cat "$tmp/gh-put")" = 'repos/example/app/pulls/7/artifacts/%E6%A4%9C%E8%A8%BC' ] && jq -e --arg h "$pb" '.type == "generic" and .commit_oid == $h and (.body | test("判定が同じ。")) and (.body | test("secret-output-line") | not)' "$tmp/gh-put-body" >/dev/null \
  || die "「検証」を判定した head に結び付けて 1 回だけ送らない: $(cat "$tmp/gh-put" "$tmp/gh-put-body")"
jq -e --arg h "$pb" '.issue != null and (.heads | length) == 1 and .heads[0].head == $h and .heads[0].ok and .heads[0].attempts == 1 and ([.heads[0].artifacts[].name] == ["検証"])' "$pl/artifacts/published.json" >/dev/null \
  || die "published.json が出したことを書かない: $(cat "$pl/artifacts/published.json")"
emit "$pl/artifacts/published.json" published.json
# セルで 1 つ: ほかの publish がセルの lock を持つ間は、手で打った publish も送らずに 5 で断る。同じ課題の lock を持つ間も 5
slotlock=${XDG_STATE_HOME:-$HOME/.local/state}/andon/dispatcher/.publish.lock; mkdir -p "${slotlock%/*}"
rm -f "$tmp/gh-put"
( exec 9>"$slotlock"; flock -n 9; r=0; "$andon" issue publish "$pa" > /dev/null 2>"$tmp/err" || r=$?; echo $r > "$tmp/rc" )
rc=$(cat "$tmp/rc")
[ "$rc" = 5 ] && grep -q 'ほかの andon issue publish が動いている' "$tmp/err" && [ "$(puts)" = 0 ] || die "ほかの publish がセルの lock を持つのに、手で打った publish が送る: rc=$rc $(cat "$tmp/err")"
( exec 9>"$pl/artifacts/.publish.lock"; flock -n 9; r=0; "$andon" issue publish "$pa" > /dev/null 2>"$tmp/err" || r=$?; echo $r > "$tmp/rc" )
rc=$(cat "$tmp/rc")
[ "$rc" = 5 ] && grep -q '同じ課題の andon issue publish が動いている' "$tmp/err" && [ "$(puts)" = 0 ] || die "同じ課題の publish が動いているのに送る: rc=$rc $(cat "$tmp/err")"
# --due（dispatcher が打つ形）は、拾ってから起動するまでに判定が差し戻しに変わっていれば、送らずに 0
pf=$(printf 'f%.0s' $(seq 40))
jq -n --arg h "$pf" --arg at "$(date -u -d '+1 minute' +%Y-%m-%dT%H:%M:%SZ)" '{at: $at, id: "x", pr: "https://github.com/example/app/pull/7", head: $h, decision: "fix", reasons: []}' > "$pl/gate/$pf.json"
rc=0; "$andon" issue publish "$pa" --due > "$tmp/out" 2>"$tmp/err" || rc=$?
[ "$rc" = 0 ] && grep -q '出す時でない' "$tmp/out" && [ "$(puts)" = 0 ] && ! jq -e --arg h "$pf" '.heads[] | select(.head == $h)' "$pl/artifacts/published.json" >/dev/null \
  || die "--due が差し戻しの head に出すか、数える: rc=$rc $(cat "$tmp/out" "$tmp/err")"
rm -f "$pl/gate/$pf.json"
# 作り終えた本文に残った語（全角の課題番号は省けない）があれば、その Artifact は送らずに出せなかったと書く
[ "${pa%%-*}" = S ] || die "前提: この kanban の課題番号の頭が S でない: $pa"
jq '.acceptance[0].evidence = "Ｓ－００１２ の go test の出力"' "$pl/report.json" > "$tmp/r.json" && cp "$tmp/r.json" "$pl/report.json"
rc=0; "$andon" issue publish "$pa" > "$tmp/out" 2>"$tmp/err" || rc=$?
[ "$rc" = 1 ] && [ "$(puts)" = 0 ] && grep -q 'セルの中の語' "$tmp/err" \
  && jq -e --arg h "$pb" '.heads[] | select(.head == $h) | (.ok | not) and .attempts == 2 and (.artifacts[0].ok | not) and (.artifacts[0].error | test("セルの中の語"))' "$pl/artifacts/published.json" >/dev/null \
  || die "本文に残った語があるのに送るか、出せなかったと書かない: rc=$rc $(cat "$tmp/err"; cat "$pl/artifacts/published.json")"
# 全部の上限: project.json を読む git が返らなくても、上限（ここでは 2 秒）を過ぎれば止まり、送らない
mkdir -p "$tmp/hang"; printf '#!/bin/sh\ncase "$*" in *project.json*) exec sleep 30 ;; esac\nexec %s "$@"\n' "$(command -v git)" > "$tmp/hang/git"; chmod +x "$tmp/hang/git"
start=$(date +%s); rc=0
PATH="$tmp/hang:$PATH" ANDON_PUBLISH_TIMEOUT=2 "$andon" issue publish "$pa" > /dev/null 2>"$tmp/err" || rc=$?
took=$(( $(date +%s) - start ))
[ "$rc" = 1 ] && [ "$took" -lt 10 ] && grep -q '上限を過ぎたので止めた' "$tmp/err" && [ "$(puts)" = 0 ] || die "返らない git を待ち続ける: rc=$rc ${took}s $(cat "$tmp/err")"
rm -f "$tmp/gh-put" "$tmp/gh-put-body"; gh_restore
ok 'publish: pr_artifacts が false か project.json が読めなければ送らず、gate の記録が無ければ断り、--dry-run は何も作らない。出すときは判定した head と判定した PR に結び付ける。セルで 1 つ・課題で 1 つ・--due は判定を見直す・残った語は送らない・全部の上限で止まる（ADR-0085 受け入れ条件 5）'

# attach（ADR-0085 受け入れ条件 9・10。ADR-0085 決めたこと 8（言及）・10・11）: PR がまだ無い間、手元の差分が tests を除いて 500 行以上で
# 案内が無ければ、andon issue report が「変更の案内を書く見込み」を 1 行出す（tests だけの 600 行では出さず、案内を渡したあとも出さない）。
# 外へ出る文（acceptance[].evidence）にセルの中の語があれば 1 行で知らせる（断らない）。案内と画面を渡したあとに commit を足して
# 判定に進むと、publish は案内と画面を commit に結び付けず、先頭に渡した時の commit を書く。「検証」は判定した head に結び付ける
gh_scene attach
cat > "$tmp/bin/gh" <<EOF
#!/bin/sh
case "\$1 \$2 \$3 \$4" in
  "api -X PUT repos/example/app/pulls/7/artifacts/"*) echo "\$4" >> "$tmp/gh-put"; cat >> "$tmp/gh-put-body"; echo >> "$tmp/gh-put-body"; exit 0 ;;
esac
exec "$tmp/gh0" "\$@"
EOF
chmod +x "$tmp/bin/gh"; rm -f "$tmp/gh-put" "$tmp/gh-put-body"
git -C "$appdir" fetch -q origin && git -C "$appdir" remote set-head origin main
aw=$tmp/wt-attach; git -C "$appdir" worktree add -q -b attach-guide "$aw" origin/main
aa=$(kanban add 'Artifact を渡す' --repo github.com/example/app)
as t5 kanban set "$aa" "worktree=$aw" branch=attach-guide >/dev/null; as t9 kanban start "$aa" >/dev/null
al=kanban/issues/$aa/library
acommit() { git -C "$aw" add -A && git -C "$aw" -c user.name=a -c user.email=a@example.com commit -qm "$1"; }
mkdir -p "$aw/tests" "$aw/src"; seq 600 > "$aw/tests/big.txt"; acommit 'tests だけ 600 行'
"$andon" issue report "$aa" <<<'## Report' > "$tmp/out" 2>"$tmp/err" || die "report が落ちた: $(cat "$tmp/err")"
if grep -q '変更の案内を書く見込み' "$tmp/out"; then die "tests だけの 600 行で変更の案内の見込みを出す: $(cat "$tmp/out")"; fi
seq 600 > "$aw/src/big.txt"; acommit 'src に 600 行'
"$andon" issue report "$aa" --data '{"acceptance": [{"id": "1", "result": "pass", "evidence": "/workspace/x/out.log を見た"}]}' <<<'## Report' > "$tmp/out" 2>"$tmp/err" || die "report が落ちた: $(cat "$tmp/err")"
grep -q "は 600 行で 500 行以上なので、変更の案内を書く見込み。.*andon issue attach $aa --guide" "$tmp/out" || die "500 行以上で案内が無いのに見込みを出さない: $(cat "$tmp/out" "$tmp/err")"
grep -q 'report.json の acceptance\[0\].evidence にセルの中の語' "$tmp/out" || die "evidence のセルのパスを知らせない: $(cat "$tmp/out")"
# 案内と画面を渡す（セルの中の語のある案内は行の番号を出して断り、何も書かない）
printf '# 変更の案内\n\n読む順は src/big.txt から。\n' > "$tmp/guide.md"
printf '# 変更の案内\n\n記録は /workspace/x にある。\n' > "$tmp/guide-bad.md"
rc=0; "$andon" issue attach "$aa" --guide "$tmp/guide-bad.md" > "$tmp/out" 2>"$tmp/err" || rc=$?
[ "$rc" = 1 ] && grep -q '行 3: セルのパス' "$tmp/err" && [ ! -e "$al/artifacts/attached.json" ] || die "セルのパスのある案内を断らない: rc=$rc $(cat "$tmp/err")"
"$andon" issue attach "$aa" --guide "$tmp/guide.md" > "$tmp/out" 2>"$tmp/err" || die "案内を受け取らない: $(cat "$tmp/err")"
printf 'iVBORw0KGgoAAAANSUhEUgAAAAEAAAABCAYAAAAfFcSJAAAADUlEQVR42mNkYPhfDwAChwGA60e6kgAAAABJRU5ErkJggg==' | base64 -d > "$tmp/one.png"
"$andon" issue attach "$aa" --screen '設定の画面' "$tmp/one.png" "$tmp/one.png" > "$tmp/out" 2>"$tmp/err" || die "画面の組を受け取らない: $(cat "$tmp/err")"
ac1=$(git -C "$aw" rev-parse HEAD)
jq -e --arg c "$ac1" '.guide.commit == $c and (.screens | length) == 1 and .screens[0].commit == $c' "$al/artifacts/attached.json" >/dev/null || die "attached.json に渡した時の commit が無い: $(cat "$al/artifacts/attached.json")"
emit "$al/artifacts/attached.json" attached.json
"$andon" issue report "$aa" <<<'## Report' > "$tmp/out" 2>"$tmp/err" || die "report が落ちた: $(cat "$tmp/err")"
if grep -q '変更の案内を書く見込み' "$tmp/out"; then die "案内を渡したあとも見込みを出す: $(cat "$tmp/out")"; fi
# commit を足して判定に進む
echo more >> "$aw/src/big.txt"; acommit '直し'
ac2=$(git -C "$aw" rev-parse HEAD)
"$andon" issue report "$aa" <<<'## Report' >/dev/null 2>&1 || die "report が落ちた"
as t9 kanban review "$aa" >/dev/null
mkdir -p "$al/gate"
jq -n --arg h "$ac2" --arg at "$(date -u +%Y-%m-%dT%H:%M:%SZ)" '{at: $at, id: "x", pr: "https://github.com/example/app/pull/7", head: $h, decision: "approve", reasons: []}' > "$al/gate/$ac2.json"
"$andon" issue publish "$aa" > "$tmp/out" 2>"$tmp/err" || die "publish が落ちた: $(cat "$tmp/err")"
[ "$(sort "$tmp/gh-put" | tr '\n' ' ')" = "repos/example/app/pulls/7/artifacts/%E5%A4%89%E6%9B%B4%E3%81%AE%E6%A1%88%E5%86%85 repos/example/app/pulls/7/artifacts/%E6%A4%9C%E8%A8%BC repos/example/app/pulls/7/artifacts/%E7%94%BB%E9%9D%A2%E3%81%AE%E5%89%8D%E5%BE%8C " ] \
  || die "「検証」「変更の案内」「画面の前後」を 1 回ずつ送らない: $(cat "$tmp/gh-put")"
jq -s -e --arg h "$ac2" --arg c1 "${ac1:0:12}" '
  ([.[] | select(.body | startswith("# 検証"))] | length == 1 and (.[0].commit_oid == $h))
  and ([.[] | select(.body | contains("読む順は src/big.txt から"))] | length == 1 and (.[0] | has("commit_oid") | not) and (.[0].type == "generic") and (.[0].body | startswith("> この案内は commit `" + $c1 + "`")))
  and ([.[] | select(.type == "embedded_html")] | length == 1 and (.[0] | has("commit_oid") | not) and (.[0].body | contains("commit " + $c1 + " の時に撮った")) and (.[0].body | contains("<script") | not))' "$tmp/gh-put-body" >/dev/null \
  || die "案内と画面を判定した head に結び付けるか、先頭に渡した時の commit を書かない: $(head -c 3000 "$tmp/gh-put-body")"
jq -e --arg h "$ac2" '.heads[] | select(.head == $h) | .ok and ([.artifacts[].name] | sort == (["検証", "変更の案内", "画面の前後"] | sort))' "$al/artifacts/published.json" >/dev/null \
  || die "published.json に案内と画面を書かない: $(cat "$al/artifacts/published.json")"
# doing でない課題には渡せない
rc=0; "$andon" issue attach "$aa" --guide "$tmp/guide.md" > /dev/null 2>"$tmp/err" || rc=$?
[ "$rc" = 3 ] && grep -q 'doing の間' "$tmp/err" || die "review の課題に案内を渡せる: rc=$rc $(cat "$tmp/err")"
git -C "$appdir" worktree remove --force "$aw"
rm -f "$tmp/gh-put" "$tmp/gh-put-body"; gh_restore
ok 'attach: 500 行以上で案内が無ければ report が見込みを 1 行出し、外へ出る文のセルの中の語を知らせる。案内はセルの中の語を断り、渡したあとに commit を足して判定に進むと、案内と画面は結び付けずに渡した時の commit を先頭に書く（ADR-0085 受け入れ条件 9・10）'

[ -z "$gh_open" ] || die "場面「$gh_open」が gh_restore で終わらないまま検査が終わった（偽の gh を初めの形に戻していない）"
echo "all passed ($pass)"
