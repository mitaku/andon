#!/usr/bin/env bash
# 報告と ready（features/report-ready.md）。切り離した kanban で、担当が打つ道（record → report → submit）をそのまま通す。
set -uo pipefail
. "$(dirname "$0")/../sandbox.sh"

# 担当の worktree（repo の課題の形）と、PR の head
git init -q "$tmp/wt" && echo one >"$tmp/wt/f" && git -C "$tmp/wt" add f && git -C "$tmp/wt" commit -qm one
head=$(git -C "$tmp/wt" rev-parse HEAD)
pr=https://github.com/example/sample-site/pull/7
echo "$head" >"$tmp/gh/head"
# PR の branch（report --pr が課題の branch と照らす）。初めはほかの課題の branch にして、rr-report が断られることを見る
branch=verify/$run
echo other/branch >"$tmp/gh/branch"
# PR のファイルと差分（ready が gate と同じ関数でレビューが要るかを決めるのに読む）。文書1行だけのレベル A にして、review: off で通す
echo '[[{"filename":"docs/verify.md","additions":1,"deletions":0}]]' >"$tmp/gh/files"
printf '%s\n' 'diff --git a/docs/verify.md b/docs/verify.md' 'new file mode 100644' '--- /dev/null' '+++ b/docs/verify.md' '@@ -0,0 +1 @@' '+verify' >"$tmp/gh/diff"

ledger_init V
id=$(HC_TERMINAL_ID=tc "$kanban" add "$run の報告と ready" --profile claude)
HC_TERMINAL_ID=tc "$kanban" set "$id" status=doing review=off must_fix=major merge=person \
  "worktree=$tmp/wt" repo=github.com/example/sample-site "branch=$branch" >/dev/null
lib=$tmp/project/kanban/issues/$id/library
export HC_TERMINAL_ID=tw
echo "{\"labels\":{\"issue\":\"$id\"}}" >"$tmp/hc/tw.json"

# rr-record: 走らせた記録が残る
step "rr-record: 証拠の command を記録で撮る" "$andon" issue record "$id" -- git -C "$tmp/wt" log -1 --format=%H \
  && jq -e --arg c "$head" '.id == 1 and .exit_code == 0 and .expect == "pass" and .commit == $c and .dirty == false' "$lib/runs/1.json" >/dev/null \
  && grep -qx "$head" "$lib/runs/1.log" \
  && ok "rr-record: runs/1.json（終了コード 0・commit が HEAD・dirty false）と runs/1.log（出力）が残る" \
  || fail "rr-record: 記録か出力が無い・形が違う"
jq -c . "$lib/runs/1.json" 2>/dev/null | sed 's/^/  runs\/1.json: /'

# repo の無い課題の worktree は、担当が旗を付けずに打った kanban start が書いたセルの repo の根で、課題の worktree でない。
# andon issue record は、その根でなく打った所（repo の無い課題の作業フォルダ issues/<id>）で command を走らせる。
# repo のある課題は、打った所でなく kanban の worktree で走らせる（比べの前提）
nr=$(HC_TERMINAL_ID=tc "$kanban" add "$run の repo の無い課題" --profile claude)
nrwt=$tmp/cell-root nrok=$tmp/wt-norepo-pair
for w in "$nrwt" "$nrok"; do git init -q "$w" && git -C "$w" commit -q --allow-empty -m one; done
HC_TERMINAL_ID=tc "$kanban" set "$nr" status=doing "worktree=$nrwt" branch=main >/dev/null
ny=$(HC_TERMINAL_ID=tc "$kanban" add "$run の repo のある課題（record の比べ）" --profile claude)
HC_TERMINAL_ID=tc "$kanban" set "$ny" status=doing "worktree=$nrok" repo=github.com/example/sample-site "branch=$branch-pair" >/dev/null
nrdir=$tmp/project/kanban/issues/$nr
nrin() { (cd "$1" && shift && "$@"); } # nrin <dir> <command…>: dir で打つ
nrrc=0; step "rr-norepo-record: repo の無い課題 $nr の作業フォルダで pwd を記録で撮る" nrin "$nrdir" "$andon" issue record "$nr" -- pwd || nrrc=$?
nrgot=$(sed -n 1p "$nrdir/library/runs/1.log" 2>/dev/null)
nyrc=0; step "rr-norepo-record: repo のある課題 $ny をその作業フォルダで pwd を記録で撮る" nrin "$tmp/project/kanban/issues/$ny" "$andon" issue record "$ny" -- pwd || nyrc=$?
nygot=$(sed -n 1p "$tmp/project/kanban/issues/$ny/library/runs/1.log" 2>/dev/null)
echo "  | repo の無い課題 $nr: 終了コード $nrrc・走った所 ${nrgot:-無い}（worktree $nrwt）"
echo "  | repo のある課題 $ny: 終了コード $nyrc・走った所 ${nygot:-無い}（worktree $nrok）"
if [ "$nrrc" != 0 ]; then
  fail "rr-norepo-record: repo の無い課題の記録を撮れない（終了コード $nrrc）"
elif [ "$nrgot" = "$(cd "$nrwt" && pwd -P)" ]; then
  fail "rr-norepo-record: repo の無い課題の command が、kanban の worktree（セルの repo の根）で走った"
elif [ "$nrgot" != "$(cd "$nrdir" && pwd -P)" ]; then
  fail "rr-norepo-record: repo の無い課題の command が、打った所（issues/<id>）で走らない（$nrgot）"
elif [ "$nyrc" != 0 ] || [ "$nygot" != "$(cd "$nrok" && pwd -P)" ]; then
  fail "rr-norepo-record: repo のある課題の command が、kanban の worktree で走らない（終了コード $nyrc・走った所 ${nygot:-無い}）"
else
  ok "rr-norepo-record: repo の無い課題の command は打った所（issues/<id>）で走り、kanban の worktree を読まない。repo のある課題は worktree で走る"
fi

# rr-ready-refuse: 報告の前の ready は断られ、kanban は動かない
step "rr-ready-refuse: 報告の前に submit を打つ" "$andon" issue submit "$id" \
  && fail "rr-ready-refuse: 報告が無いのに submit が通った" \
  || { grep -q 'library/report.json が無い' "$tmp/step.out" && [ "$("$kanban" show "$id" --json | jq -r .issue.status)" = doing ] \
    && ok "rr-ready-refuse: 報告が無ければ report.json が無いと言って断り、課題は doing のまま" \
    || fail "rr-ready-refuse: 断る理由が report.json が無いことでないか、status が動いた"; }

# rr-report: PR の branch が課題の branch と違えば（ほかの課題の PR）、report --pr は書かずに断る。課題の branch の PR なら書く
step "rr-report: ほかの branch の PR を報告に書く" "$andon" issue report "$id" --pr "$pr" <<<"## Report" \
  && fail "rr-report: PR の branch（other/branch）が課題の branch（$branch）と違うのに report --pr が通った" \
  || { grep -q 'この課題の PR でない' "$tmp/step.out" && [ ! -e "$lib/report.json" ] \
    && ok "rr-report: PR の branch が課題の branch と違えば、report.json を書かずに断る" \
    || fail "rr-report: 断る理由が「この課題の PR でない」でないか、report.json を書いた"; }
# rr-report: 前の report.json の pr がほかの課題の PR（この直しより前に書かれたもの）なら、--pr を付けずに書き直すと引き継がずに外す
step "rr-report: 報告を書く（pr 無し）" "$andon" issue report "$id" <<<"## Report" >/dev/null
# rr-ready-report: 報告の課題（Chief of Staff が deliverable=report を書いた）で pr の無い報告の ready は、kanban review で返すと案内して
# 断り（--pr を案内しない）、手で打った gate も回さずに終了コード 3 で記録を書かない（ADR-0066 決めたこと 8）。PR の課題に戻して続ける
HC_TERMINAL_ID=tc "$kanban" set "$id" deliverable=report >/dev/null
step "rr-ready-report: 報告の課題で pr の無い報告の submit を打つ" "$andon" issue submit "$id" \
  && fail "rr-ready-report: 報告の課題で pr が無いのに submit が通った" \
  || { grep -q "deliverable: report の課題で PR が無いときは kanban review $id で返す" "$tmp/step.out" \
    && ! grep -q -- '--pr' "$tmp/step.out" \
    && [ "$("$kanban" show "$id" --json | jq -r .issue.status)" = doing ] \
    && ok "rr-ready-report: 報告の課題で pr が無ければ、submit は kanban review で返すと案内して断り（--pr を案内しない）、課題は doing のまま" \
    || fail "rr-ready-report: 断る理由が kanban review の案内でないか、--pr を案内したか、status が動いた"; }
grc=0; step "rr-ready-report: 報告の課題で pr の無い報告に gate を打つ" "$andon" issue gate "$id" || grc=$?
[ "$grc" = 3 ] && grep -q 'deliverable: report の課題で PR が無い。gate を回すものが無い' "$tmp/step.out" && [ ! -e "$lib/gate" ] \
  && ok "rr-ready-report: 報告の課題で pr が無ければ、手で打った gate は回さずに終了コード 3 で、記録を書かない" \
  || fail "rr-ready-report: 報告の課題で pr が無いのに、gate が終了コード 3 でないか、理由が違うか、記録を書いた"
# 上の「--pr を案内しない」の確かめが何も見ない形でないこと: 担当が書いた report は PR の課題として --pr を案内する
"$kanban" set "$id" deliverable=report >/dev/null
step "rr-ready-report: 担当が書いた report で pr の無い報告の submit を打つ" "$andon" issue submit "$id" \
  && fail "rr-ready-report: 担当が report を書いた課題で pr が無いのに submit が通った" \
  || { grep -q -- '--pr' "$tmp/step.out" && grep -q 'Chief of Staff でない' "$tmp/step.out" \
    && ok "rr-ready-report: 担当が書いた report は PR の課題として --pr を案内し、外れた理由を添える" \
    || fail "rr-ready-report: 担当が書いた report の submit が --pr を案内しないか、外れた理由を添えない"; }
step "rr-ready-report: 担当が書いた report で pr の無い報告に gate を打つ" "$andon" issue gate "$id" \
  && fail "rr-ready-report: 担当が report を書いた課題で pr が無いのに gate が通った" \
  || { grep -q 'report.json に pr が無い' "$tmp/step.out" && grep -q 'Chief of Staff でない' "$tmp/step.out" && [ ! -e "$lib/gate" ] \
    && ok "rr-ready-report: 担当が書いた report は、手で打った gate も PR の課題として pr を求める fix を返し、外れた理由を添える（記録は書かない）" \
    || fail "rr-ready-report: 担当が書いた report の gate が pr を求めないか、外れた理由を添えないか、記録を書いた"; }
# この先は Chief of Staff が書いた報告の課題のまま、pr のある報告で rr-ready を通す（pr があれば PR の課題と同じ確かめ）
HC_TERMINAL_ID=tc "$kanban" set "$id" deliverable=report >/dev/null
jq --arg pr "$pr" '.pr = $pr' "$lib/report.json" >"$tmp/rep.new" && mv "$tmp/rep.new" "$lib/report.json"
step "rr-report: ほかの課題の PR が入った報告を、--pr を付けずに書き直す" "$andon" issue report "$id" <<<"## Report" \
  && grep -q 'この課題の PR でないので引き継がない' "$tmp/step.out" && jq -e '(.pr // "") == ""' "$lib/report.json" >/dev/null \
  && ok "rr-report: 前の報告のほかの課題の PR は、書き直すと引き継がずに外す" \
  || fail "rr-report: 前の報告のほかの課題の PR を引き継いだか、外したことを書かない"
echo "$branch" >"$tmp/gh/branch"
# rr-report: 見出し「## Report」の行の無い報告（本文が消えて PR の行だけが残ったもの）は、書かずに断る
cp "$lib/report.json" "$tmp/rep.before"
step "rr-report: 見出しの無い報告を書く" "$andon" issue report "$id" --pr "$pr" <<<"PR: $pr" \
  && fail "rr-report: 見出し「## Report」の行が無いのに report が通った" \
  || { grep -q '見出し「## Report」の行が無い' "$tmp/step.out" && cmp -s "$tmp/rep.before" "$lib/report.json" \
    && ok "rr-report: 見出し「## Report」の行が無ければ、report.json を書かずに断る" \
    || fail "rr-report: 断る理由が「見出しの行が無い」でないか、report.json を書いた"; }
# rr-report: review-request が stdin なしで引き継ぐ前の報告（report.md）に見出しが無くても、書かずに断る
printf 'PR: %s\n' "$pr" >"$tmp/project/kanban/issues/$id/report.md"
step "rr-report: 見出しの無い前の報告で review-request を打つ" "$andon" issue review-request "$id" </dev/null \
  && fail "rr-report: 前の報告に見出し「## Report」の行が無いのに review-request が通った" \
  || { grep -q '見出し「## Report」の行が無い' "$tmp/step.out" && cmp -s "$tmp/rep.before" "$lib/report.json" \
    && ok "rr-report: 前の報告に見出し「## Report」の行が無ければ、review-request は書かずに断る" \
    || fail "rr-report: review-request の断る理由が「見出しの行が無い」でないか、report.json を書いた"; }
# rr-report: 報告が report.json と report.md になる
data='{"acceptance":[{"id":"A1","result":"pass","evidence":"git log -1（記録 runs/1.json）","run":1}],"next":[{"to":"chief-of-staff","text":"検証の跡を片付ける"}]}'
step "rr-report: 報告を書く" "$andon" issue report "$id" --pr "$pr" --data "$data" <<<"## Report
$run の検証の報告" \
  && jq -e --arg c "$head" --arg pr "$pr" '.commit == $c and .pr == $pr and .acceptance[0].run == 1' "$lib/report.json" >/dev/null \
  && grep -q "$run の検証の報告" "$tmp/project/kanban/issues/$id/report.md" \
  && ok "rr-report: report.json（commit は HEAD・pr・acceptance の run）と report.md が書かれる" \
  || fail "rr-report: report.json か report.md が無い・形が違う"
jq -c '{commit, pr, acceptance}' "$lib/report.json" 2>/dev/null | sed 's/^/  report.json: /'
# rr-carry: --pr だけで打ち直しても、--data に無いキー（acceptance・next）は前の report.json から引き継ぎ、引き継いだキーを1行で出す
step "rr-carry: --pr だけで報告を打ち直す" "$andon" issue report "$id" --pr "$pr" <<<"## Report
$run の検証の報告"; src=$?
[ "$src" = 0 ] && jq -e '.acceptance[0].run == 1 and .next[0].to == "chief-of-staff"' "$lib/report.json" >/dev/null \
  && ok "rr-carry: --pr だけの打ち直しで、前の acceptance・next を引き継ぐ" \
  || fail "rr-carry: --pr だけの打ち直しで、前の acceptance か next が消えた"
[ "$src" = 0 ] && grep -q '^前の report.json から引き継いだキー: acceptance・next（' "$tmp/step.out" \
  && ok "rr-carry: 引き継いだキーの名前を1行で出す" \
  || fail "rr-carry: 引き継いだキーの名前を1行で出さない"
# rr-carry: 空の配列で渡したキーは取り下げ、次の打ち直しでも戻らない
step "rr-carry: next を空の配列で取り下げる" "$andon" issue report "$id" --data '{"next":[]}' <<<"## Report
$run の検証の報告" \
  && step "rr-carry: 取り下げたあとに --data を省いて打ち直す" "$andon" issue report "$id" <<<"## Report
$run の検証の報告" \
  && jq -e '(has("next") | not) and .acceptance[0].run == 1' "$lib/report.json" >/dev/null \
  && ok "rr-carry: 空の配列で取り下げた next は、次の打ち直しでも戻らない（acceptance は残る）" \
  || fail "rr-carry: 空の配列で取り下げた next が、打ち直しで戻った"
# rr-carry: 前の report.json が読めなければ、引き継ぐはずのキーを全部渡すまで書かずに断る
cp "$lib/report.json" "$tmp/rep.good"; echo '{' >"$lib/report.json"
step "rr-carry: 壊れた前の報告を --pr だけで打ち直す" "$andon" issue report "$id" --pr "$pr" <<<"## Report"; src=$?
[ "$src" = 1 ] && grep -q '前の report.json を引き継げないので、--pr か --data に .*acceptance・' "$tmp/step.out" && [ "$(cat "$lib/report.json")" = '{' ] \
  && ok "rr-carry: 前の report.json が読めなければ、渡すキーを名指して書かずに断る" \
  || fail "rr-carry: 前の report.json が読めないのに、渡すキーを名指して断らない"
all='{"estimate":{"size":"small","reason":"x"},"plan":[],"waived":[],"acceptance":[],"risk":{"one_way":false},"next":[],"remember":[],"agents_md":[],"gaps":[]}'
step "rr-carry: 壊れた前の報告を、引き継ぐはずのキーを全部渡して打ち直す" "$andon" issue report "$id" --pr "$pr" --data "$all" <<<"## Report" \
  && grep -q '前の report.json が読めないので、何も引き継がずに書く' "$tmp/step.out" && jq -e --arg pr "$pr" '.pr == $pr' "$lib/report.json" >/dev/null \
  && ok "rr-carry: 前の report.json が読めなくても、キーを全部渡せば書き、引き継がなかったことを1行で出す" \
  || fail "rr-carry: 前の report.json が読めないとき、キーを全部渡しても書けないか、引き継がなかったことを出さない"
cp "$tmp/rep.good" "$lib/report.json"
# rr-carry: andon issue report の help も、--data に無いキーをどれも引き継ぐと言う
step "rr-carry: andon issue report の help を読む" "$andon" issue report --help \
  && grep -q -- '--data に無いキーはどれも前の report.json から引き継ぐ' "$tmp/step.out" \
  && ok "rr-carry: help が、--data に無いキーをどれも前の report.json から引き継ぐと言う" \
  || fail "rr-carry: help が、--data に無いキーの引き継ぎを言わない"

# rr-report-url: 報告が tray に届けば、報告の URL を出力の1行（tray に送った: <URL>）に出す。届かなければ、URL の行を出さずに理由を出す。
# 偽のローカルの tray（PUT に答えるだけの python の HTTP の口）を 127.0.0.1 の空いた番号に立て、控え（serve.json）でそこを指す。
# 偽の tray は、宛先（127.0.0.1）と違うオリジンの URL（tans）で答える。出す URL が答えと同じかを見て、答えを使わずに宛先から
# URL を組み立てる andon を落とす
# 切り離した道は tray へ送るのを切ってあるので（ANDON_TRAY_OFF）、この段の report だけ送りを入れる
tctl=$HOME/.local/state/andon/tray/serve.json
mkdir -p "${tctl%/*}"
python3 -c '
import http.server, json, sys
class H(http.server.BaseHTTPRequestHandler):
    def do_PUT(self):
        self.rfile.read(int(self.headers.get("Content-Length") or 0))
        b = json.dumps({"url": "https://list.example.com/r/%s" % ("a" * 32), "version": 1, "bumped": True}).encode()
        self.send_response(200)
        self.send_header("Content-Type", "application/json")
        self.send_header("Content-Length", str(len(b)))
        self.end_headers()
        self.wfile.write(b)
    def log_message(self, *a):
        pass
s = http.server.HTTPServer(("127.0.0.1", 0), H)
open(sys.argv[1] + ".tmp", "w").write(str(s.server_port))
__import__("os").rename(sys.argv[1] + ".tmp", sys.argv[1])
s.serve_forever()
' "$tmp/tray.port" &
tpid=$!
for _ in $(seq 50); do [ -s "$tmp/tray.port" ] && break; sleep 0.1; done
tport=$(cat "$tmp/tray.port" 2>/dev/null)
printf '{"list":"http://127.0.0.1:%s","upload":"http://127.0.0.1:%s"}\n' "$tport" "$tport" >"$tctl"
step "rr-report-url: tray が受ける間に報告を打ち直す" env ANDON_TRAY_OFF=0 "$andon" issue report "$id" <<<"## Report
$run の検証の報告"; src=$?
turl=$(sed -n 's/^tray に送った: //p' "$tmp/step.out")
tans="https://list.example.com/r/$(printf 'a%.0s' {1..32})"
if [ "$src" = 0 ] && [ -n "$tport" ] && [ -n "$turl" ]; then
  ok "rr-report-url: tray に届けば、報告の URL を出力の1行に出す"
else
  fail "rr-report-url: 送り先に届いたのに、報告の URL の行を出さない"
fi
if [ -n "$turl" ]; then
  if [[ "$turl" == "$tans" ]]; then
    ok "rr-report-url: 出す URL は、送り先の答えの URL そのもの"
  else
    fail "rr-report-url: 送り先の答えと違う URL を出す（$turl。答えは $tans）"
  fi
fi
kill "$tpid" 2>/dev/null; wait "$tpid" 2>/dev/null
step "rr-report-url: tray が止まったあとに報告を打ち直す" env ANDON_TRAY_OFF=0 "$andon" issue report "$id" <<<"## Report
$run の検証の報告"; src=$?
if [ "$src" = 0 ] && grep -q 'ローカルの tray に送れない' "$tmp/step.out" && ! grep -q '^tray に送った' "$tmp/step.out"; then
  ok "rr-report-url: tray に届かなければ、URL の行を出さずに理由を出す（報告は書く）"
else
  fail "rr-report-url: 送り先に届かないのに、報告の URL の行を出したか、理由を出さない"
fi
rm -f "$tctl"

# rr-rebuttal: review: off でも差分がレベル B なら gate はレビューを求める。その1回目の review-request は、手元の差分が線（条件表の
# size_review_lines）以上か数えられないとき、報告の ## Report に反論の段の行（「反論: …。疑い N 件」）が無ければ書かずに断る。線に届かなければ
# 行が無くても頼める（ADR-0088 決めたこと 2・3）。行が ## Report の節の外（## Remember）にあっても数えない。
# この worktree には origin/HEAD が無いので、初めの2回は行数を数えられない形になる。
# report.json に pr がある所（rr-report のあと）で打つ。偽の PR を一時だけ internal/issue/issue.go の1行（レベル B）に替え、rr-ready のために文書1行（レベル A）へ戻す
cp "$lib/report.json" "$tmp/rep.rebut"; cp "$tmp/gh/files" "$tmp/gh/files.a"; cp "$tmp/gh/diff" "$tmp/gh/diff.a"
echo '[[{"filename":"internal/issue/issue.go","additions":1,"deletions":0}]]' >"$tmp/gh/files"
printf '%s\n' 'diff --git a/internal/issue/issue.go b/internal/issue/issue.go' 'new file mode 100644' '--- /dev/null' '+++ b/internal/issue/issue.go' '@@ -0,0 +1 @@' '+package issue' >"$tmp/gh/diff"
for md in $'## Report\n直した。' $'## Report\n直した。\n## Remember\n反論: 自分で。疑い 0 件。'; do
  step "rr-rebuttal: 行数を数えられない worktree で、反論の段の行の無い報告で、レベル B の差分の1回目の review-request を打つ" "$andon" issue review-request "$id" <<<"$md" \
    && fail "rr-rebuttal: 行数を数えられず、報告の ## Report に反論の段の行が無いのに review-request が通った" \
    || { grep -q '1回目のレビューは反論の段（worker skill §4）を通してから頼む。手元の差分の行数を数えられず' "$tmp/step.out" && cmp -s "$tmp/rep.rebut" "$lib/report.json" \
      && ok "rr-rebuttal: review: off でも差分がレベル B の1回目は、行数を数えられず、報告の ## Report に反論の段の行が無ければ、review-request は書かずに断る" \
      || fail "rr-rebuttal: review-request の断る理由が「反論の段を通してから頼む。行数を数えられず」でないか、report.json を書いた"; }
done
# 線の両側: 分かれ目（refs/remotes/origin/HEAD）を持つ別の worktree で、線ちょうどの差分は行が無ければ断り、1行少ない差分は行が無くても頼める。
# 線は、動かす andon と同じ条件表（パッケージの gate.json。切り離した道はセルの上書きを読まない）から読む
lim=$(jq -r '.size_review_lines // 500' /opt/andon/gate.json)
[[ "$lim" =~ ^[123456789][0123456789]*$ ]] || { fail "rr-rebuttal: 条件表の size_review_lines を読めない（$lim）"; lim=500; }
# based_repo <dir>: 空の commit を分かれ目に持つ repo を作る。lines_commit <dir> <行数>: big.go がその行数の commit を積み、偽の PR の head にする
based_repo() { git init -q "$1" && git -C "$1" commit -q --allow-empty -m base && git -C "$1" update-ref refs/remotes/origin/HEAD HEAD; }
lines_commit() {
  mkdir -p "$1/internal/issue" && seq "$2" >"$1/internal/issue/big.go" && git -C "$1" add -A && git -C "$1" commit -qm "$2 行" \
    && git -C "$1" rev-parse HEAD >"$tmp/gh/head"
}
wl=$tmp/wt-lines
based_repo "$wl" && lines_commit "$wl" "$lim" || fail "rr-rebuttal: 線ちょうどの差分の commit を作れない"
lid=$(HC_TERMINAL_ID=tc "$kanban" add "$run の行数の線の課題" --profile claude)
HC_TERMINAL_ID=tc "$kanban" set "$lid" status=doing review=off must_fix=major merge=person "worktree=$wl" repo=github.com/example/sample-site >/dev/null
echo "{\"labels\":{\"issue\":\"$lid\"}}" >"$tmp/hc/tw.json"
llib=$tmp/project/kanban/issues/$lid/library
"$andon" issue report "$lid" --pr "$pr" <<<$'## Report\n直した。' >/dev/null
cp "$llib/report.json" "$tmp/rep.lines"
step "rr-rebuttal: $lim 行の差分で、反論の段の行の無い報告で1回目の review-request を打つ" "$andon" issue review-request "$lid" <<<$'## Report\n直した。' \
  && fail "rr-rebuttal: 線ちょうどの差分で、反論の段の行が無いのに review-request が通った" \
  || { grep -q "1回目のレビューは反論の段（worker skill §4）を通してから頼む。.*は $lim 行で、線の $lim 行以上" "$tmp/step.out" && cmp -s "$tmp/rep.lines" "$llib/report.json" \
    && ok "rr-rebuttal: 線ちょうど（$lim 行）の差分は、反論の段の行が無ければ、行数と線を添えて書かずに断る" \
    || fail "rr-rebuttal: 断る理由が行数（$lim 行）と線を言わないか、report.json を書いた"; }
lines_commit "$wl" "$((lim - 1))" || fail "rr-rebuttal: 線に1行届かない差分の commit を作れない"
step "rr-rebuttal: $((lim - 1)) 行の差分で、反論の段の行の無い報告で1回目の review-request を打つ" "$andon" issue review-request "$lid" <<<$'## Report\n直した。' \
  && jq -e --arg c "$(git -C "$wl" rev-parse HEAD)" '.review_request.round == 1 and .review_request.commit == $c' "$llib/report.json" >/dev/null \
  && ok "rr-rebuttal: 線に届かない（$((lim - 1)) 行）差分は、反論の段の行が無くても1回目を頼める（review_request の回は 1）" \
  || fail "rr-rebuttal: 線に届かない差分なのに、反論の段の行を求めて断ったか、review_request を書かなかった"
HC_TERMINAL_ID=tc "$kanban" done "$lid" >/dev/null
echo "$head" >"$tmp/gh/head"
echo "{\"labels\":{\"issue\":\"$id\"}}" >"$tmp/hc/tw.json"
# 断るだけの andon でも ok にならないよう、## Report の小見出し（### 確認）の下に書式どおりの行を置いた報告は、1回目として頼めることも見る
step "rr-rebuttal: 小見出しの下に反論の段の行を置いた報告で、1回目の review-request を打つ" "$andon" issue review-request "$id" <<<$'## Report\n直した。\n### 確認\n反論: 自分で。疑いは major 以上 0 件。' \
  && jq -e --arg c "$head" '.review_request.round == 1 and .review_request.commit == $c' "$lib/report.json" >/dev/null \
  && ok "rr-rebuttal: ## Report の小見出しの下に反論の段の行があれば、1回目の review-request は頼める（review_request の回は 1）" \
  || fail "rr-rebuttal: 反論の段の行がある報告なのに、review-request が断ったか、review_request を書かなかった"

# rr-request-help: review-request の help は、報告の ## Report に求める行（1回目の反論・頼み直しの変種）を言い、検証の道の行は言わない。
# 行は字のまま丸ごと照らす（いつ求めるか・前の回の課題の名指しが崩れても落ちるように）。usage の Go の検査が command の判定と突き合わせる
step "rr-request-help: andon issue review-request の help を読む" "$andon" issue review-request --help; hrc=$?
[ "$hrc" = 0 ] && grep -qxF '1回目は、報告の ## Report に反論の段の行（「反論: …。疑い N 件 …」。件数は数字）が無く、手元の差分（commit 済みの HEAD まで）が tests/ の下を除いて size_review_lines 以上か、数えられなければ断る（worker skill §4）。' "$tmp/step.out" \
  && ok "rr-request-help: help が、1回目は反論の段の行が無く、手元の差分が size_review_lines 以上か数えられなければ断ると言う" \
  || fail "rr-request-help: help が、1回目の反論の段の行と、それを求める線を言わない"
# 否定の grep が当たる場合があることの確かめ: 検証の道の行を言う help の写しには当たる
grep -q '検証の道' <<<'検証の地図を持つ repo の1回目は、「検証の道: 足した分岐 N 件」の行も求める。' \
  || fail "rr-request-help: 検証の道の語の grep が、語のある行に当たらない"
[ "$hrc" = 0 ] && grep -q '反論の段の行' "$tmp/step.out" && ! grep -q '検証の道' "$tmp/step.out" \
  && ok "rr-request-help: help が、検証の道の行を求めると言わない" \
  || fail "rr-request-help: help が読めないか、検証の道の行を求めると言う"
[ "$hrc" = 0 ] && grep -qxF '前の回のレビューに Must fix 以上の critical・major が返った頼み直しは、「変種: <前の回の課題> の指摘のうち直した N 件。当てた変種 V 件（記録 R）」の行を求める。' "$tmp/step.out" \
  && grep -qxF '当てた変種ごとに、前の回のレビューが見た commit の木で落ちた記録（andon issue record --expect fail。そのレビュアーの課題ができたあとに撮ったもの）を「記録 R」で指し、同じ command を今の HEAD の変更の無い木で通した記録も撮っておく。' "$tmp/step.out" \
  && ok "rr-request-help: help が、critical・major が返った頼み直しは変種の行と、前の回のレビューが見た木で落ちた変種ごとの記録を求めると言う" \
  || fail "rr-request-help: help が、頼み直しの変種の行か変種ごとの記録を言わない"

# rr-variants: 前の回のレビューに Must fix 以上の major が返ったあとの頼み直しは、報告の ## Report に前の回のレビューの課題を名指す
# 「変種:」の行（直した数以上の変種）が無ければ書かずに断り、行があれば頼む。前の回のレビューは、Chief of Staff の端末が足して
# 返したレビュアーの課題（1 回目）が、HEAD と別の commit（直す前の木）に major を1件返した形で写す。
# 直す前の木は、worktree を HEAD から切り離し、ファイル f を seen に書き換えた commit で、担当はその木で変種ごとに落ちる記録を撮ってから
# 直す（worker skill §4 の 4）。変種の検査は、直す前の木で落ち、HEAD（f が one）で通る grep にする。撮り終えたら元の branch（HEAD）へ戻る
rid=$(HC_TERMINAL_ID=tc "$kanban" add "$id のレビュー（1 回目）" --parent "$id" --profile codex-review --round 1)
git -C "$tmp/wt" switch -q --detach && echo seen >"$tmp/wt/f" && git -C "$tmp/wt" commit -qam seen || fail "rr-variants: 直す前の木の commit を作れない"
seen=$(git -C "$tmp/wt" rev-parse HEAD)
vruns=
for v in -qx -q; do
  "$andon" issue record "$id" --expect fail -- grep "$v" one f >"$tmp/vrec.out" 2>&1 || fail "rr-variants: 直す前の木で変種 grep $v の記録を撮れない"
  vruns+="${vruns:+・}$(grep -o 'runs/[0-9]*\.json' "$tmp/vrec.out" | sed 's/[^0-9]//g')"
done
git -C "$tmp/wt" switch -q - || fail "rr-variants: 元の branch へ戻れない"
[ "$(git -C "$tmp/wt" rev-parse HEAD)" = "$head" ] || fail "rr-variants: 戻った worktree の HEAD が PR の head でない"
mkdir -p "$tmp/project/kanban/issues/$rid/library"
echo "{\"commit\": \"$seen\", \"findings\": [{\"severity\": \"major\", \"file\": \"internal/issue/issue.go\", \"line\": 1}]}" \
  >"$tmp/project/kanban/issues/$rid/library/findings.json"
HC_TERMINAL_ID=tr "$kanban" start "$rid" >/dev/null && HC_TERMINAL_ID=tr "$kanban" report "$rid" <<<'レビューした。' >/dev/null && HC_TERMINAL_ID=tr "$kanban" review "$rid" >/dev/null \
  || fail "rr-variants: レビュアーの課題 $rid に報告を書いて返せない"
cp "$lib/report.json" "$tmp/rep.variant"
step "rr-variants: 前の回に major が返ったあと、変種の行の無い報告で review-request を打つ" "$andon" issue review-request "$id" <<<$'## Report\n直した。\n反論: 自分で。疑い 0 件。' \
  && fail "rr-variants: 前の回に major が返ったのに、変種の行の無い頼み直しが通った" \
  || { grep -q "前の回のレビュー $rid に critical・major が返った" "$tmp/step.out" && cmp -s "$tmp/rep.variant" "$lib/report.json" \
    && ok "rr-variants: 前の回に major が返ったあとは、報告の ## Report に変種の行が無ければ、review-request は書かずに断る" \
    || fail "rr-variants: review-request の断る理由が「前の回のレビューに critical・major が返った」でないか、report.json を書いた"; }
# 当てた変種が直した指摘の数に届かない行（指摘ごとに1件以上でない）も、書かずに断る
step "rr-variants: 当てた変種が直した数に届かない行の報告で review-request を打つ" "$andon" issue review-request "$id" <<<$'## Report\n直した。\n変種: '"$rid"$' の指摘のうち直した 2 件。当てた変種 1 件。' \
  && fail "rr-variants: 当てた変種が直した数に届かない頼み直しが通った" \
  || { grep -q "当てた変種（1 件）が、$rid の指摘のうち直した数（2 件）より少ない" "$tmp/step.out" && cmp -s "$tmp/rep.variant" "$lib/report.json" \
    && ok "rr-variants: 当てた変種が直した指摘の数に届かなければ、review-request は書かずに断る" \
    || fail "rr-variants: review-request の断る理由が「当てた変種が直した数より少ない」でないか、report.json を書いた"; }
# 件数が int に収まらない行も、書かずに断る（2^64+1 は、桁あふれで直した 1 件と読まれて通っていた）
step "rr-variants: 直した数が int に収まらない行の報告で review-request を打つ" "$andon" issue review-request "$id" <<<$'## Report\n直した。\n変種: '"$rid"$' の指摘のうち直した 18446744073709551617 件。当てた変種 1 件。' \
  && fail "rr-variants: 直した数が int に収まらない頼み直しが通った" \
  || { grep -q "変種:」の行の件数 18446744073709551617 は多すぎる" "$tmp/step.out" && cmp -s "$tmp/rep.variant" "$lib/report.json" \
    && ok "rr-variants: 変種の行の件数が int に収まらなければ、review-request は書かずに断る" \
    || fail "rr-variants: review-request の断る理由が「変種の行の件数が多すぎる」でないか、report.json を書いた"; }
# 変種の行を求めるのは、前の回の指摘が Must fix 以上のときだけ（worker skill §4 の 4 の残し方）。Must fix が critical なら、前の回の
# major だけでは変種の行を求めない。Chief of Staff の端末が must_fix を critical に書き、変種の行の無い報告で頼めることを見てから戻す
HC_TERMINAL_ID=tc "$kanban" set "$id" must_fix=critical >/dev/null
step "rr-variants: Must fix が critical で前の回が major だけのとき、変種の行の無い報告で review-request を打つ" "$andon" issue review-request "$id" <<<$'## Report\n直した。\n反論: 自分で。疑い 0 件。' \
  && jq -e --arg c "$head" '.review_request.round == 2 and .review_request.commit == $c' "$lib/report.json" >/dev/null \
  && ok "rr-variants: Must fix が critical なら、前の回が major だけでも変種の行を求めずに頼み直せる（review_request の回は 2）" \
  || fail "rr-variants: Must fix が critical で前の回が major だけなのに、変種の行の無い頼み直しを断ったか、review_request の回が 2 でない"
HC_TERMINAL_ID=tc "$kanban" set "$id" must_fix=major >/dev/null
# 断るだけの andon でも ok にならないよう、前の回のレビューの課題を名指す行があれば頼めることも見る。報告に「当て直し:」の行は置かない
# （command は当て直しの行を見ない。worker skill §4 の 4 の残し方）
# 直しの形に寄せた変種を検査の名前だけで並べ、記録を指さない行は、行の数が足りていても書かずに断る
# （Must fix が critical の頼み直しが report.json を書いたので、断る道が書かないことは、ここで控え直した写しと比べる）
cp "$lib/report.json" "$tmp/rep.variant"
step "rr-variants: 変種の行が記録を指さない報告で review-request を打つ" "$andon" issue review-request "$id" <<<$'## Report\n直した。\n変種: '"$rid"$' の指摘のうち直した 1 件。当てた変種 2 件（TestA・TestB）、うち落ちて直した 0 件。' \
  && fail "rr-variants: 変種の行が記録を指さないのに頼み直しが通った" \
  || { grep -qF "当てた変種（2 件）のうち、$rid が見た commit ${seen:0:12} の木で落ちた記録は 0 件（行が記録を指していない）" "$tmp/step.out" && cmp -s "$tmp/rep.variant" "$lib/report.json" \
    && ok "rr-variants: 変種の行が前の回の木で落ちた記録を指さなければ、review-request は書かずに断る" \
    || fail "rr-variants: review-request の断る理由が「前の回の木で落ちた記録が 0 件」でないか、report.json を書いた"; }
# 直したあとの木（HEAD）で撮った記録を指す行も断る（直しを戻した木で落ちることを見ただけの変種は、前の回の木に当てていない）
"$andon" issue record "$id" --expect fail -- false >"$tmp/vrec.out" 2>&1 || fail "rr-variants: HEAD で記録を撮れない"
hrun=$(grep -o 'runs/[0-9]*\.json' "$tmp/vrec.out" | sed 's/[^0-9]//g')
step "rr-variants: 直したあとの木で撮った記録を指す報告で review-request を打つ" "$andon" issue review-request "$id" <<<$'## Report\n直した。\n変種: '"$rid"$' の指摘のうち直した 1 件。当てた変種 1 件（記録 '"$hrun"$'）。' \
  && fail "rr-variants: 直したあとの木の記録を指す頼み直しが通った" \
  || { grep -qF "記録 $hrun は commit ${head:0:12} で撮った（$rid が見た commit ${seen:0:12} でない）" "$tmp/step.out" && cmp -s "$tmp/rep.variant" "$lib/report.json" \
    && ok "rr-variants: 直したあとの木で撮った記録は数えず、review-request は書かずに断る" \
    || fail "rr-variants: review-request の断る理由が「前の回が見た commit でない」でないか、report.json を書いた"; }
# 前の回の木で落ちた記録だけでは足りない。同じ command を HEAD の変更の無い木で通した記録が無ければ断る（false のように直しても
# 通らない記録を、変種の証拠に数えない）
step "rr-variants: 前の回の木で落ちた記録だけを指し、HEAD で通した記録の無い報告で review-request を打つ" "$andon" issue review-request "$id" <<<$'## Report\n直した。\n変種: '"$rid"$' の指摘のうち直した 1 件。当てた変種 2 件（記録 '"$vruns"$'）。' \
  && fail "rr-variants: HEAD で通した記録が無いのに頼み直しが通った" \
  || { grep -qF "と同じ command を今の HEAD ${head:0:12} の木（commit していない変更なし）で通した記録が無い" "$tmp/step.out" && cmp -s "$tmp/rep.variant" "$lib/report.json" \
    && ok "rr-variants: 前の回の木で落ちた記録と同じ command を HEAD で通した記録が無ければ、review-request は書かずに断る" \
    || fail "rr-variants: review-request の断る理由が「HEAD で通した記録が無い」でないか、report.json を書いた"; }
for v in -qx -q; do
  "$andon" issue record "$id" -- grep "$v" one f >"$tmp/vrec.out" 2>&1 || fail "rr-variants: HEAD で変種 grep $v の検査が通らない"
done
step "rr-variants: 前の回のレビューの課題を名指し、前の回の木で落ちた記録を指す変種の行を置いた報告で review-request を打つ" "$andon" issue review-request "$id" <<<$'## Report\n直した。\n変種: '"$rid"$' の指摘のうち直した 1 件。当てた変種 2 件（記録 '"$vruns"$'。TestA・TestB）、うち落ちて直した 0 件。' \
  && jq -e --arg c "$head" '.review_request.round == 2 and .review_request.commit == $c' "$lib/report.json" >/dev/null \
  && ok "rr-variants: 前の回のレビューの課題を名指す変種の行があれば、頼み直せる（review_request の回は 2）" \
  || fail "rr-variants: 変種の行がある報告なのに、review-request が断ったか、review_request の回が 2 でない"
# 前の回（2 回目）のレビューが minor だけを返したあとの頼み直しは、変種の行を求めない
rid2=$(HC_TERMINAL_ID=tc "$kanban" add "$id のレビュー（2 回目）" --parent "$id" --profile codex-review --round 2)
mkdir -p "$tmp/project/kanban/issues/$rid2/library"
echo '{"commit": "0000000000000000000000000000000000000002", "findings": [{"severity": "minor", "file": "internal/issue/issue.go", "line": 2}]}' \
  >"$tmp/project/kanban/issues/$rid2/library/findings.json"
HC_TERMINAL_ID=tr "$kanban" start "$rid2" >/dev/null && HC_TERMINAL_ID=tr "$kanban" report "$rid2" <<<'レビューした。' >/dev/null && HC_TERMINAL_ID=tr "$kanban" review "$rid2" >/dev/null \
  || fail "rr-variants: レビュアーの課題 $rid2 に報告を書いて返せない"
# 古い回（1 回目）に kanban set を打ち、updated を 2 回目より新しくする（時刻は DECK_NOW で先へ進める）。前回の commit は回の番号で選ぶので、
# 3 回目の review_request.previous は 2 回目の commit のまま。updated で選ぶと 1 回目の commit にずれる
DECK_NOW=2099-01-01T00:00:00Z HC_TERMINAL_ID=tc "$kanban" set "$rid" note=touched >/dev/null
step "rr-variants: 前の回が minor だけのあと、変種の行の無い報告で review-request を打つ" "$andon" issue review-request "$id" <<<$'## Report\n直した。\n反論: 自分で。疑い 0 件。' \
  && jq -e '.review_request.round == 3' "$lib/report.json" >/dev/null \
  && ok "rr-variants: 前の回が minor だけなら、変種の行が無くても頼み直せる（review_request の回は 3）" \
  || fail "rr-variants: 前の回が minor だけなのに、変種の行の無い頼み直しを断ったか、回が 3 でない"
jq -e --arg u "$(HC_TERMINAL_ID=tc "$kanban" show "$rid" --json | jq -r '.issue.updated')" \
  '.review_request.round == 3 and .review_request.previous == "0000000000000000000000000000000000000002" and $u == "2099-01-01T00:00:00Z"' "$lib/report.json" >/dev/null \
  && ok "rr-variants: 古い回に kanban set を打って updated が新しくなっても、前回の commit は回の番号の大きい 2 回目のもの" \
  || fail "rr-variants: 古い回に kanban set を打つと、前回の commit が 2 回目のものでない（回の番号でなく updated で選んだ）"
# 在るのに読めないレビュアーの findings.json は、どの回のものでも、黙って飛ばさず課題を名指して頼む（回の前回と前の回のレビューには
# 数えない）。頼み直しは断らない: dispatcher は読めない findings.json を結果を残さずに返ったと数え、担当の頼み直しでレビュアーを
# 起動し直す。読めない形は ReadFindings の誤りの種類ごとに作る（壊れた JSON・形が違う・フォルダ・行き先の無い symlink・読む権限が無い。
# root は権限が無くても読めるので、root で回すときは読む権限が無い形を飛ばして skip の行を出す）。
# 無い findings.json（結果を残さずに返ったレビュアー）は今までどおり名指さずに飛ばす
rid3=$(HC_TERMINAL_ID=tc "$kanban" add "$id のレビュー（3 回目）" --parent "$id" --profile codex-review --round 3)
lib3=$tmp/project/kanban/issues/$rid3/library
mkdir -p "$lib3"
HC_TERMINAL_ID=tr "$kanban" start "$rid3" >/dev/null && HC_TERMINAL_ID=tr "$kanban" report "$rid3" <<<'レビューした。' >/dev/null && HC_TERMINAL_ID=tr "$kanban" review "$rid3" >/dev/null \
  || fail "rr-variants: レビュアーの課題 $rid3 に報告を書いて返せない"
rmd=$tmp/project/kanban/issues/$id/report.md
for form in 壊れた-JSON 形が違う フォルダ 行き先の無い-symlink 読む権限が無い; do
  rm -rf "$lib3/findings.json"
  if [ "$form" = 読む権限が無い ] && [ "$(id -u)" = 0 ]; then echo "skip rr-variants: root は読む権限が無くても読めるので、読む権限が無い形は打たない"; continue; fi
  case $form in
    壊れた-JSON) echo '{"commit": "0000000000000000000000000000000000000003", "findings": [' >"$lib3/findings.json" ;;
    形が違う) echo '{"commit": "abc", "findings": []}' >"$lib3/findings.json" ;;
    フォルダ) mkdir "$lib3/findings.json" ;;
    行き先の無い-symlink) ln -s "$lib3/missing.json" "$lib3/findings.json" ;;
    読む権限が無い) echo '{"commit": "0000000000000000000000000000000000000003", "findings": []}' >"$lib3/findings.json" && chmod 000 "$lib3/findings.json" ;;
  esac
  step "rr-variants: 3 回目のレビュアーの findings.json が読めない（$form）まま review-request を打つ" "$andon" issue review-request "$id" <<<$'## Report\n直した。\n反論: 自分で。疑い 0 件。' \
    && grep -q "レビュアーの課題の library/findings.json が読めない: $rid3（" "$tmp/step.out" \
    && grep -q "findings.json が読めない $rid3 は数えない" "$rmd" \
    && jq -e '.review_request.round == 4 and .review_request.previous == "0000000000000000000000000000000000000002"' "$lib/report.json" >/dev/null \
    && ok "rr-variants: 最も新しい回の findings.json が読めない（$form）と、課題を名指して頼み直せる（回は 4、前回は 2 回目の commit）" \
    || fail "rr-variants: 最も新しい回の findings.json が読めない（$form）のに、課題を名指さないか、頼み直しを断ったか、回か前回が違う"
done
# 形が違うときは理由も名指す
rm -rf "$lib3/findings.json"; echo '{"commit": "abc", "findings": []}' >"$lib3/findings.json"
step "rr-variants: 3 回目のレビュアーの findings.json の commit が40桁でないまま review-request を打つ" "$andon" issue review-request "$id" <<<$'## Report\n直した。\n反論: 自分で。疑い 0 件。' \
  && grep -q "読めない: $rid3（commit が40桁・小文字でない）" "$tmp/step.out" \
  && ok "rr-variants: 読めない findings.json は、課題とともに読めない理由も名指す" \
  || fail "rr-variants: 読めない findings.json の理由（commit が40桁・小文字でない）を名指さない"
# 古い回（1 回目）の findings.json が読めなくても名指す。前回は読める最も新しい回（2 回目）のまま
rm -rf "$lib3/findings.json"
cp "$tmp/project/kanban/issues/$rid/library/findings.json" "$tmp/findings.r1"
echo '{' >"$tmp/project/kanban/issues/$rid/library/findings.json"
step "rr-variants: 1 回目のレビュアーの findings.json が壊れたまま review-request を打つ" "$andon" issue review-request "$id" <<<$'## Report\n直した。\n反論: 自分で。疑い 0 件。' \
  && grep -q "レビュアーの課題の library/findings.json が読めない: $rid（" "$tmp/step.out" \
  && jq -e '.review_request.round == 4 and .review_request.previous == "0000000000000000000000000000000000000002"' "$lib/report.json" >/dev/null \
  && ok "rr-variants: 古い回の findings.json が読めなくても、課題を名指して頼み直せる（前回は 2 回目の commit）" \
  || fail "rr-variants: 古い回の findings.json が読めないのに、課題を名指さないか、頼み直しを断ったか、前回が 2 回目の commit でない"
cp "$tmp/findings.r1" "$tmp/project/kanban/issues/$rid/library/findings.json"
# 無い findings.json（結果を残さずに返ったレビュアー）は名指さずに頼める
step "rr-variants: 3 回目のレビュアーが findings.json を残さずに返ったあと review-request を打つ" "$andon" issue review-request "$id" <<<$'## Report\n直した。\n反論: 自分で。疑い 0 件。' \
  && ! grep -q "findings.json が読めない" "$tmp/step.out" \
  && jq -e '.review_request.round == 4 and .review_request.previous == "0000000000000000000000000000000000000002"' "$lib/report.json" >/dev/null \
  && ok "rr-variants: findings.json の無いレビュアーの課題は名指さずに飛ばして頼み直せる（回は 4、前回は 2 回目の commit）" \
  || fail "rr-variants: findings.json の無いレビュアーの課題を読めないと名指したか、頼み直しを断ったか、回か前回が違う"
# 当たる場合があることの確かめ: 名指しの文の grep は、名指しのある出力に当たる
grep -q "findings.json が読めない" <<<"レビュアーの課題の library/findings.json が読めない: x（y）" \
  || fail "rr-variants: 名指しの文の grep が、名指しのある出力に当たらない"

# rr-paths: 検証の地図を commit に持つ repo の1回目の review-request は、報告に「検証の道:」の行を求めない。反論の段の行は、
# 地図を持たない repo と同じ線（size_review_lines）で求める。地図は別の worktree に commit し、偽の PR の head を一時だけその commit に替える（偽の PR はレベル B のまま）
wm=$tmp/wt-map
based_repo "$wm" && mkdir -p "$wm/.claude/skills/verify-andon/features"
printf '# 地図\n' >"$wm/.claude/skills/verify-andon/features/README.md"
printf '# 検証\n\n## 細かい機能\n\n- `vp-one` 一つ目。\n' >"$wm/.claude/skills/verify-andon/features/vp.md"
git -C "$wm" add -A && git -C "$wm" commit -qm map
git -C "$wm" rev-parse HEAD >"$tmp/gh/head"
pid=$(HC_TERMINAL_ID=tc "$kanban" add "$run の地図を持つ repo の課題" --profile claude)
HC_TERMINAL_ID=tc "$kanban" set "$pid" status=doing review=on must_fix=major merge=person "worktree=$wm" repo=github.com/example/sample-site >/dev/null
echo "{\"labels\":{\"issue\":\"$pid\"}}" >"$tmp/hc/tw.json"
plib=$tmp/project/kanban/issues/$pid/library
"$andon" issue report "$pid" --pr "$pr" <<<$'## Report\n直した。' >/dev/null
step "rr-paths: 地図を持つ repo で、線に届かない差分で、反論の行も検証の道の行も無い報告で1回目の review-request を打つ" "$andon" issue review-request "$pid" <<<$'## Report\n直した。' \
  && jq -e --arg c "$(git -C "$wm" rev-parse HEAD)" '.review_request.round == 1 and .review_request.commit == $c' "$plib/report.json" >/dev/null \
  && ok "rr-paths: 地図を持つ repo の1回目も、線に届かない差分なら、反論の行も検証の道の行も無くても頼める" \
  || fail "rr-paths: 地図を持つ repo で、線に届かない差分なのに、報告の行を求めて断ったか、review_request を書かなかった"
lines_commit "$wm" "$lim" || fail "rr-paths: 線以上の差分の commit を作れない"
cp "$plib/report.json" "$tmp/rep.paths"
step "rr-paths: 地図を持つ repo で、線以上の差分で、反論の行の無い報告で1回目の review-request を打つ" "$andon" issue review-request "$pid" <<<$'## Report\n直した。' \
  && fail "rr-paths: 地図を持つ repo で、線以上の差分で反論の行が無いのに1回目の review-request が通った" \
  || { grep -q '1回目のレビューは反論の段（worker skill §4）を通してから頼む' "$tmp/step.out" && cmp -s "$tmp/rep.paths" "$plib/report.json" \
    && ok "rr-paths: 地図を持つ repo の1回目も、線以上の差分で反論の行が無ければ、review-request は書かずに断る" \
    || fail "rr-paths: review-request の断る理由が「反論の段を通してから頼む」でないか、report.json を書いた"; }
step "rr-paths: 地図を持つ repo で、反論の行だけ（検証の道の行の無い）の報告で1回目の review-request を打つ" "$andon" issue review-request "$pid" <<<$'## Report\n反論: 自分で。疑い 0 件。' \
  && jq -e --arg c "$(git -C "$wm" rev-parse HEAD)" '.review_request.round == 1 and .review_request.commit == $c' "$plib/report.json" >/dev/null \
  && ok "rr-paths: 地図を持つ repo の1回目は、線以上の差分でも、反論の行があれば検証の道の行が無くても頼める（終了コード 0、review_request の回は 1）" \
  || fail "rr-paths: 地図を持つ repo で、検証の道の行を求めて断ったか、review_request を書かなかった"
HC_TERMINAL_ID=tc "$kanban" done "$pid" >/dev/null
echo "$head" >"$tmp/gh/head"
echo "{\"labels\":{\"issue\":\"$id\"}}" >"$tmp/hc/tw.json"
mv "$tmp/gh/files.a" "$tmp/gh/files"; mv "$tmp/gh/diff.a" "$tmp/gh/diff"

# rr-acceptance: 予約キー acceptance は数字だけで書く（Chief Engineer の文書の振り方）。報告の行は A1 のまま。
# 行の無い番号（2）だけを名指して断り、A1 の行は番号 1 に数える。断ったあとキーを 1 にすると、rr-ready が A1 の行で通す
HC_TERMINAL_ID=tc "$kanban" set "$id" acceptance=1,2 >/dev/null
step "rr-acceptance: 予約キー acceptance=1,2 で submit を打つ（報告の行は A1 だけ）" "$andon" issue submit "$id" \
  && fail "rr-acceptance: 番号 2 の行が無いのに submit が通った" \
  || { grep -q '無いので review にしない: 2。' "$tmp/step.out" \
    && [ "$("$kanban" show "$id" --json | jq -r .issue.status)" = doing ] \
    && ok "rr-acceptance: 行の無い番号 2 だけを名指して断り（A1 の行は番号 1 に数える）、課題は doing のまま" \
    || fail "rr-acceptance: 断る理由が番号 2 だけでないか、status が動いた"; }
HC_TERMINAL_ID=tc "$kanban" set "$id" acceptance=1 >/dev/null

# rr-ready: submit で review へ進む。課題は Chief of Staff が deliverable=report を書いた報告の課題で、pr があるので PR の課題と同じ確かめを通る
step "rr-ready: submit を打つ" "$andon" issue submit "$id" \
  && [ "$("$kanban" show "$id" --json | jq -r .issue.status)" = review ] \
  && ok "rr-ready: submit が通り、課題が review に入る" \
  || fail "rr-ready: submit が通らないか、status が review でない"
"$kanban" show "$id" --json | jq -c '.issue | {id, status, review, merge, acceptance, deliverable}' | sed 's/^/  kanban show: /'
jq -c --arg id "$id" 'select(.id == $id and .change.status) | {by, change}' "$tmp/project/kanban/log.jsonl" | sed 's/^/  log.jsonl: /'

# rr-stacked: 積んだ課題（ADR-0067 決めたこと 5）。Chief of Staff の端末（tc）が書いた stacked_on・stacked_base の課題は、after の前の課題が
# review のままでも kanban start で doing に入る（after は残る）。担当の端末（tw）が自分で書いたキーは信じず、今までどおり断る
sbase=$(git -C "$tmp/wt" rev-parse HEAD)
sprev=$(HC_TERMINAL_ID=tc "$kanban" add "$run の前の課題" --profile claude)
"$kanban" start "$sprev" >/dev/null && "$kanban" review "$sprev" >/dev/null
smine=$(HC_TERMINAL_ID=tc "$kanban" add "$run の担当が積んだと書いた課題" --profile claude --after "$sprev")
"$kanban" set "$smine" stacked_on="$sprev" stacked_base="$sbase" >/dev/null
step "rr-stacked: 担当の端末が書いた stacked_on の課題を kanban start する" "$kanban" start "$smine" \
  && fail "rr-stacked: 担当の端末が書いた stacked_on で、前の課題が review のまま kanban start が通った" \
  || { grep -q "waits for $sprev" "$tmp/step.out" && [ "$("$kanban" show "$smine" --json | jq -r .issue.status)" = queued ] \
    && ok "rr-stacked: 担当の端末が書いた stacked_on は信じず、前の課題を待つ相手に数えて断り、課題は queued のまま" \
    || fail "rr-stacked: 断る理由が前の課題を待つことでないか、status が動いた"; }
sid=$(HC_TERMINAL_ID=tc "$kanban" add "$run の積んだ課題" --profile claude --after "$sprev")
HC_TERMINAL_ID=tc "$kanban" set "$sid" stacked_on="$sprev" stacked_base="$sbase" >/dev/null
step "rr-stacked: Chief of Staff の端末が書いた stacked_on の課題を kanban start する" "$kanban" start "$sid" \
  && [ "$("$kanban" show "$sid" --json | jq -r '.issue | [.status] + .after | join(" ")')" = "doing $sprev" ] \
  && ok "rr-stacked: Chief of Staff の端末が書いた stacked_on の課題は、前の課題が review のままでも doing に入り、after は残る" \
  || fail "rr-stacked: kanban start が断ったか、status が doing でないか、after が消えた"
jq -c --arg id "$sid" 'select(.id == $id and (.change.stacked_on or .change.status)) | {by, change}' "$tmp/project/kanban/log.jsonl" | sed 's/^/  log.jsonl: /'

# rr-unreadable: kanban の外を指す issue.yaml と、alias を開くと膨らむ issue.yaml と、alias なしで 32 段より深く入れ子にした issue.yaml は、
# list --json --all と lint が読めない課題として
# 並べ（空や 0 件と取り違えない）、ほかの課題は読む。show は symlink の report.md を断り、alias を開くと膨らむ questions.yaml を
# questionsBroken に出す。mapping でない要素を持つ questions.yaml は、読めた問いを出したまま questionsBroken にその要素を名指す
issues=$tmp/project/kanban/issues
bomb() { # bomb <字下げ>: alias を 5 段重ねた数百バイトの YAML（開くと 9^6 個の値）
  printf '%sl0: &l0 [x, x, x, x, x, x, x, x, x]\n' "$1"
  for i in 1 2 3 4 5; do
    p="*l$((i - 1))"
    printf '%sl%d: &l%d [%s' "$1" "$i" "$i" "$p"
    for _ in 1 2 3 4 5 6 7 8; do printf ', %s' "$p"; done
    printf ']\n'
  done
}
ulink=$(HC_TERMINAL_ID=tc "$kanban" add "$run の外を指す課題" --profile claude)
ugone=$(HC_TERMINAL_ID=tc "$kanban" add "$run の指す先の無い課題" --profile claude)
ubomb=$(HC_TERMINAL_ID=tc "$kanban" add "$run の alias を重ねた課題" --profile claude)
ushow=$(HC_TERMINAL_ID=tc "$kanban" add "$run の report.md が外を指す課題" --profile claude)
ubrief=$(HC_TERMINAL_ID=tc "$kanban" add "$run の brief.md が外を指す課題" --profile claude)
uq=$(HC_TERMINAL_ID=tc "$kanban" add "$run の questions.yaml が膨らむ課題" --profile claude)
uqm=$(HC_TERMINAL_ID=tc "$kanban" add "$run の questions.yaml に mapping でない要素がある課題" --profile claude)
udeep=$(HC_TERMINAL_ID=tc "$kanban" add "$run の issue.yaml が深い課題" --profile claude)
uqd=$(HC_TERMINAL_ID=tc "$kanban" add "$run の questions.yaml が深い課題" --profile claude)
printf 'title: outside\nstatus: todo\n' >"$tmp/outside.yaml"
printf 'outside-report\n' >"$tmp/outside.md"
rm -f "$issues/$ulink/issue.yaml" "$issues/$ugone/issue.yaml" "$issues/$ushow/report.md" "$issues/$ubrief/brief.md"
ln -s "$tmp/outside.yaml" "$issues/$ulink/issue.yaml"
ln -s "$tmp/gone.yaml" "$issues/$ugone/issue.yaml"
ln -s "$tmp/outside.md" "$issues/$ushow/report.md"
ln -s "$tmp/outside.md" "$issues/$ubrief/brief.md"
{ printf 'title: bomb\nstatus: todo\n'; bomb ''; } >"$issues/$ubomb/issue.yaml"
{ printf -- '- n: 1\n  text: q\n  status: open\n  kind: users\n  asked: 2026-12-01T00:00:00Z\n  askedBy: tw\n'; bomb '  '; } >"$issues/$uq/questions.yaml"
printf -- '- n: 1\n  text: q\n  status: open\n  kind: users\n  asked: 2026-12-01T00:00:00Z\n  askedBy: tw\n- just a string\n' >"$issues/$uqm/questions.yaml"
# alias の無い 40 段の入れ子（d の値が 2 段目なので、x は 42 段目）
{ printf 'title: deep\nstatus: todo\ndeep: '; printf '[%.0s' {1..40}; printf x; printf ']%.0s' {1..40}; printf '\n'; } >"$issues/$udeep/issue.yaml"
# 問いの notes に alias の無い 40 段の入れ子（notes の値が 3 段目なので、x は 43 段目）
{ printf -- '- n: 1\n  text: q\n  status: open\n  kind: users\n  asked: 2026-12-01T00:00:00Z\n  askedBy: tw\n  deep: '; printf '[%.0s' {1..40}; printf x; printf ']%.0s' {1..40}; printf '\n'; } >"$issues/$uqd/questions.yaml"
urc=0; ulist=$("$kanban" list --json --all 2>&1) || urc=$?
echo "-- rr-unreadable: kanban list --json --all → 終了コード $urc・$(printf %s "$ulist" | wc -c) バイト"
jq -c --arg a "$ulink" --arg b "$ubomb" --arg c "$ugone" --arg d "$udeep" '.[] | select(.id == $a or .id == $b or .id == $c or .id == $d)' <<<"$ulist" 2>/dev/null | cut -c1-200 | sed 's/^/  | /'
ulrc=0; ulint=$("$kanban" lint 2>&1) || ulrc=$?
echo "-- rr-unreadable: kanban lint → 終了コード $ulrc"
grep -e "$ulink" -e "$ubomb" -e "$ugone" -e "$udeep" <<<"$ulint" | cut -c1-200 | sed 's/^/  | /'
unread() { # unread <id> <理由の語>: list --json --all がその課題を理由つきの読めない課題として並べ、タイトルを出さず、lint も並べる
  [ "$urc" = 0 ] && [ "$ulrc" = 1 ] \
    && jq -e --arg u "$1" --arg w "$2" 'any(.[]; .id == $u and (.broken // "" | contains($w)) and .title == null)' <<<"$ulist" >/dev/null 2>&1 \
    && grep -q "^$1: .*$2" <<<"$ulint"
}
jq -e --arg id "$id" 'any(.[]; .id == $id and .broken == null and .title != null)' <<<"$ulist" >/dev/null 2>&1 \
  || fail "rr-unreadable: 読めない課題のほかの課題 $id を list --json --all が読まない"
if unread "$ulink" "symbolic link"; then
  ok "rr-unreadable: kanban の外を指す issue.yaml の課題を、list --json --all と lint が読めない課題として並べる"
else
  fail "rr-unreadable: kanban の外を指す issue.yaml を読んだか、読めない課題として並べない"
fi
if unread "$ugone" "symbolic link"; then
  ok "rr-unreadable: 指す先の無い symlink の issue.yaml の課題も、無い課題でなく読めない課題として並べる"
else
  fail "rr-unreadable: 指す先の無い symlink の issue.yaml の課題を、読めない課題として並べない"
fi
if unread "$ubomb" "aliases"; then
  ok "rr-unreadable: alias を開くと膨らむ issue.yaml の課題を、list --json --all と lint が読めない課題として並べる"
else
  fail "rr-unreadable: alias を開くと膨らむ issue.yaml を開いたか、読めない課題として並べない"
fi
if unread "$udeep" "deeper than"; then
  ok "rr-unreadable: alias なしで深く入れ子にした issue.yaml の課題を、list --json --all と lint が読めない課題として並べる"
else
  fail "rr-unreadable: alias なしで深く入れ子にした issue.yaml を開いたか、読めない課題として並べない"
fi
for u in "report.md $ushow" "brief.md $ubrief"; do
  set -- $u
  step "rr-unreadable: $1 が外を指す課題を kanban show する" "$kanban" show "$2" \
    && fail "rr-unreadable: $1 が外を指す課題の show が通った" \
    || { grep -q "$2/$1 is a symbolic link" "$tmp/step.out" && ! grep -q outside-report "$tmp/step.out" \
      && ok "rr-unreadable: $1 が外を指す課題の show は、外の中身を出さずに断る" \
      || fail "rr-unreadable: $1 が外を指す課題の show が、symlink と言って断らないか、外の中身を出した"; }
done
uqrc=0; uqout=$("$kanban" show "$uq" --json 2>&1) || uqrc=$?
echo "-- rr-unreadable: kanban show $uq --json → 終了コード $uqrc・$(printf %s "$uqout" | wc -c) バイト"
jq -c '{questions, questionsBroken}' <<<"$uqout" 2>/dev/null | cut -c1-200 | sed 's/^/  | /'
if [ "$uqrc" = 0 ] && jq -e '.questions == null and (.questionsBroken // "" | contains("aliases"))' <<<"$uqout" >/dev/null 2>&1; then
  ok "rr-unreadable: alias を開くと膨らむ questions.yaml を、show --json が questionsBroken に出す"
else
  fail "rr-unreadable: alias を開くと膨らむ questions.yaml を、show --json が開いたか questionsBroken に出さない"
fi
uqdrc=0; uqdout=$("$kanban" show "$uqd" --json 2>&1) || uqdrc=$?
echo "-- rr-unreadable: kanban show $uqd --json → 終了コード $uqdrc・$(printf %s "$uqdout" | wc -c) バイト"
jq -c '{questions, questionsBroken}' <<<"$uqdout" 2>/dev/null | cut -c1-200 | sed 's/^/  | /'
if [ "$uqdrc" = 0 ] && jq -e '.questions == null and (.questionsBroken // "" | contains("deeper than"))' <<<"$uqdout" >/dev/null 2>&1; then
  ok "rr-unreadable: alias なしで深く入れ子にした questions.yaml を、show --json が questionsBroken に出す"
else
  fail "rr-unreadable: alias なしで深く入れ子にした questions.yaml を、show --json が開いたか questionsBroken に出さない"
fi
uqmrc=0; uqmout=$("$kanban" show "$uqm" --json 2>&1) || uqmrc=$?
echo "-- rr-unreadable: kanban show $uqm --json → 終了コード $uqmrc"
jq -c '{questions: (.questions | if type == "array" then length else . end), questionsBroken}' <<<"$uqmout" 2>/dev/null | cut -c1-200 | sed 's/^/  | /'
if [ "$uqmrc" = 0 ] && jq -e --arg w "$uqm/questions.yaml entry 2 is not a mapping" '(.questions | length) == 1 and .questionsBroken == $w' <<<"$uqmout" >/dev/null 2>&1; then
  ok "rr-unreadable: mapping でない要素を持つ questions.yaml を、show --json が読めた問いを出したまま questionsBroken に名指す"
else
  fail "rr-unreadable: mapping でない要素を持つ questions.yaml を、show --json が読めた問いと questionsBroken で出さない"
fi
uqmtext=$("$kanban" show "$uqm" 2>&1) || true
grep -F -- '--- questions:' <<<"$uqmtext" | cut -c1-200 | sed 's/^/  | /'
if grep -qxF -- "--- questions: 1 open, 0 answered, 0 received; unreadable ($uqm/questions.yaml entry 2 is not a mapping)" <<<"$uqmtext"; then
  ok "rr-unreadable: mapping でない要素を持つ questions.yaml を、show の文の出力が問いの数の行に unreadable で名指す"
else
  fail "rr-unreadable: mapping でない要素を持つ questions.yaml を、show の文の出力が問いの数の行で名指さない"
fi

# rr-start-worktree: kanban start <id> --worktree <dir> は、dir の外で打っても dir の checkout から branch と worktree を書く。dir が git の
# checkout でなければ、終了コード 1 と理由1行で断り、issue.yaml と log.jsonl を変えない（dispatcher がレビュアーの kanban start に使う口）。
# 置き場は $tmp の下で、git が $tmp より上を探さないようにして打つ（$tmp の上の checkout を拾わない）
sid=$(HC_TERMINAL_ID=tc "$kanban" add "$run の start --worktree" --profile claude)
git init -q -b "verify/$run-start" "$tmp/swt" && git -C "$tmp/swt" commit -q --allow-empty -m one
mkdir -p "$tmp/plain"
kb=$tmp/project/kanban
snap() { cat "$kb/issues/$sid/issue.yaml" "$kb/log.jsonl"; }
# 断るのは、checkout でない置き場と、無い置き場の両方
swbad=
for d in "$tmp/plain" "$tmp/gone"; do
  before=$(snap)
  if step "rr-start-worktree: checkout でない置き場（$d）を --worktree で渡して start する" \
    env -C "$tmp/plain" GIT_CEILING_DIRECTORIES="$tmp" "$kanban" start "$sid" --worktree "$d"; then
    fail "rr-start-worktree: checkout でない置き場を --worktree で渡したのに start が通った（$d）"; swbad=1
  elif ! grep -qF -- "--worktree $d is not a git checkout" "$tmp/step.out"; then
    fail "rr-start-worktree: 断る理由が「--worktree <dir> is not a git checkout」でない（$d）"; swbad=1
  elif [ "$(snap)" != "$before" ]; then
    fail "rr-start-worktree: 断ったのに issue.yaml か log.jsonl を書いた（$d）"; swbad=1
  fi
done
[ -n "$swbad" ] || ok "rr-start-worktree: checkout でない置き場と無い置き場の --worktree は、理由1行で断り、issue.yaml と log.jsonl を変えない"
step "rr-start-worktree: checkout でない所で、checkout を --worktree で渡して start する" \
  env -C "$tmp/plain" GIT_CEILING_DIRECTORIES="$tmp" "$kanban" start "$sid" --worktree "$tmp/swt" >/dev/null
sj=$("$kanban" show "$sid" --json 2>/dev/null)
jq -c '.issue | {status, branch, worktree}' <<<"$sj" 2>/dev/null | sed 's/^/  | /'
if jq -e --arg b "verify/$run-start" '.issue.status == "doing" and .issue.branch == $b and (.issue.worktree // "" | endswith("/swt"))' <<<"$sj" >/dev/null 2>&1; then
  ok "rr-start-worktree: checkout でない所で打っても、--worktree の checkout から branch と worktree を書く"
else
  fail "rr-start-worktree: --worktree の checkout の branch と worktree を書かない（打った所を読んだ）"
fi

# rr-phase: kanban phase add / set / rm が config.yaml の phases を1行ずつ書き、phases に無い id を課題に書くことを断る
# （ADR-0075 決めたこと 14）。上の段が読めない課題を置いた kanban では phase rm が断るので、別の切り離した kanban で打つ。
# 行は「id|title」の並びで読む
pk=$tmp/phase
mkdir -p "$pk" && "$kanban" init --root "$pk" --prefix PH >/dev/null
pkb() { env KANBAN_ROOT="$pk" "$kanban" "$@"; }
cfg=$pk/kanban/config.yaml
prows() { sed -n '/^phases:/,/^[^ ]/{s/^  - id: //p;s/^    title: /|/p;}' "$cfg" | paste -sd ' ' | sed 's/ |/|/g; s/ /,/g'; }
pkb phase add pz "前からある行" >/dev/null
pkb phase add pa "t" >/dev/null
echo "-- rr-phase: phase add pz・pa のあとの phases: $(prows)"
if step "rr-phase: 同じ id で phase add をもう1回打つ" pkb phase add pa "t"; then
  fail "rr-phase: 同じ id の phase add が通った"
elif ! grep -qF 'phase pa is already' "$tmp/step.out"; then
  fail "rr-phase: 同じ id の phase add の理由の1行が id を名指さない"
else
  ok "rr-phase: 同じ id の phase add は、id を名指す1行で断る"
fi
step "rr-phase: phase set pz の title を直す" pkb phase set pz title="u" >/dev/null
if [ "$(prows)" = "pz|u,pa|t" ]; then
  ok "rr-phase: phase set は title を直し、並びを変えない"
else
  fail "rr-phase: phase set のあと、title が直らないか並びが変わった（$(prows)）"
fi
pid=$(pkb add "$run の phase" --phase pa 2>/dev/null)
if step "rr-phase: phases に無い id で kanban add --phase を打つ" pkb add "$run の無い phase" --phase nope; then
  fail "rr-phase: phases に無い id の kanban add --phase が通った"
elif ! grep -qF 'phase nope is not in config.yaml phases' "$tmp/step.out"; then
  fail "rr-phase: kanban add --phase nope の理由が phases に無いことでない"
else
  ok "rr-phase: phases に無い id の kanban add --phase は、理由1行で断る"
fi
if step "rr-phase: phases に無い id で kanban set phase= を打つ" pkb set "$pid" phase=nope; then
  fail "rr-phase: phases に無い id の kanban set phase= が通った"
else
  ok "rr-phase: phases に無い id の kanban set phase= は断る"
fi
pkb done "$pid" >/dev/null
if step "rr-phase: 片付いた課題が phase: pa を持つ間に phase rm pa を打つ" pkb phase rm pa; then
  fail "rr-phase: 片付いた課題が phase: pa を持つのに phase rm pa が通った"
elif ! grep -qF 'phase pa is the phase of 1 issue ' "$tmp/step.out"; then
  fail "rr-phase: phase rm pa の理由の1行が課題の数を言わない"
else
  ok "rr-phase: phase rm は、その id を持つ課題が片付いていても、課題の数を言う1行で断る"
fi
if step "rr-phase: phases に無い id で phase set を打つ" pkb phase set nope title="x"; then
  fail "rr-phase: phases に無い id の phase set が通った"
elif ! grep -qF 'phase nope is not in config.yaml phases' "$tmp/step.out"; then
  fail "rr-phase: phase set nope の理由が phases に無いことでない"
else
  ok "rr-phase: phases に無い id の phase set は、phases に無いことを言う1行で断る"
fi
pj=$(pkb phase add pb "b" --json 2>/dev/null)
echo "-- rr-phase: phase add pb --json の出力: $pj"
if jq -e '.id == "pb" and .title == "b"' <<<"$pj" >/dev/null 2>&1; then
  ok "rr-phase: phase add --json は id と title を出す"
else
  fail "rr-phase: phase add --json が id と title を出さない（$pj）"
fi
step "rr-phase: 課題の無い行 pb に phase rm を打つ" pkb phase rm pb >/dev/null
if [ "$(prows)" = "pz|u,pa|t" ]; then
  ok "rr-phase: 課題の無い行の phase rm は行を消し、ほかの行の並びは残す"
else
  fail "rr-phase: phase rm pb のあと、行が残るかほかの行が動いた（$(prows)）"
fi
# kanban/issues をフォルダでなくファイルに替えて読めなくし、終わったら戻す
mv "$pk/kanban/issues" "$pk/kanban/issues.keep" && printf 'x\n' >"$pk/kanban/issues"
if step "rr-phase: kanban/issues が読めない間に phase rm pz を打つ" pkb phase rm pz; then
  fail "rr-phase: kanban/issues が読めないのに phase rm pz が通った"
elif ! grep -qF "kanban/issues can't be read" "$tmp/step.out"; then
  fail "rr-phase: phase rm pz の理由が kanban/issues を読めないことでない"
else
  ok "rr-phase: kanban/issues が読めないと、phase rm は読めないことを言う1行で断る"
fi
rm -f "$pk/kanban/issues" && mv "$pk/kanban/issues.keep" "$pk/kanban/issues"
# pz の title に anchor を付け、ほかのキーの alias から指す。title を書き換えると alias の行き先が消える
cp "$cfg" "$tmp/phase-cfg"
sed -i 's/^    title: u$/    title: \&pzt u/' "$cfg" && printf 'note: *pzt\n' >>"$cfg" && cp "$cfg" "$tmp/phase-alias"
if step "rr-phase: alias が指す title の行に phase set pz を打つ" pkb phase set pz title="v"; then
  fail "rr-phase: alias が指す行の phase set が通った"
elif ! grep -qF 'would leave config.yaml unreadable' "$tmp/step.out"; then
  fail "rr-phase: alias が指す行の phase set の理由が、config.yaml が読めなくなることでない"
elif ! cmp -s "$cfg" "$tmp/phase-alias"; then
  fail "rr-phase: 断った phase set が config.yaml を書き換えた"
else
  ok "rr-phase: 書くと config.yaml が読めなくなる phase set は、理由1行で断って書かない"
fi
cp "$tmp/phase-cfg" "$cfg"

# rr-root-unread: KANBAN_ROOT なしで repo の checkout から打つ kanban は、projects/ の下で repos がその repo を持つプロジェクトに書く。
# 隣のプロジェクトの config.yaml が読めない（32 段より深い・YAML でない・kanban/ を探索できない）なら、隣を外して残りを唯一と取り違えず、読めない config.yaml を
# 名指して断り、何も書かない。対照として、隣が読めてほかの repo を持つ間は、checkout から打った add がプロジェクト a に書く
ry=$tmp/rootyard app=$tmp/rootyard/.ghq/github.com/example/root-app
mkdir -p "$app" && git init -q "$app" \
  && "$kanban" init --root "$ry/projects/a" --prefix RA --repo github.com/example/root-app >/dev/null \
  && "$kanban" init --root "$ry/projects/b" --prefix RB --repo github.com/example/other-app >/dev/null \
  || fail "rr-root-unread: 2 つのプロジェクトと repo の checkout を作れない"
rka() { (cd "$app" && env -u KANBAN_ROOT "$kanban" "$@"); }
rcount() { find "$ry/projects/$1/kanban/issues" -name issue.yaml 2>/dev/null | wc -l; }
step "rr-root-unread: 隣が読めるとき、KANBAN_ROOT なしで checkout から kanban add を打つ" rka add "$run の対照"
[ "$(rcount a)" = 1 ] && [ "$(rcount b)" = 0 ] || fail "rr-root-unread: 隣が読める対照で、add がプロジェクト a に書かない（root 探しを通っていない）"
rdeep=$(printf '%.0s[' $(seq 40))x$(printf '%.0s]' $(seq 40))
for rcase in deep broken locked; do
  case $rcase in
    deep) printf 'version: 3\nprefix: RB\nrepos: [github.com/example/root-app]\ndeep: %s\n' "$rdeep" >"$ry/projects/b/kanban/config.yaml"; rwhy='deeper than 32' ;;
    broken) printf 'version: 3\nprefix: RB\nrepos: [github.com/example/root-app\n' >"$ry/projects/b/kanban/config.yaml"; rwhy='cannot be read' ;;
    # 探索できない kanban/（root でない利用者だけで止まる。root は権限を越えて読むので、その回は飛ばす）
    locked) [ "$(id -u)" != 0 ] || { echo "note rr-root-unread: root で走っているので、探索できない kanban/ の段は未確認"; continue; }
      printf 'version: 3\nprefix: RB\nrepos: [github.com/example/root-app]\n' >"$ry/projects/b/kanban/config.yaml"; chmod 000 "$ry/projects/b/kanban"; rwhy='permission denied' ;;
  esac
  na=$(rcount a)
  rstep=0; step "rr-root-unread: 隣の config.yaml が読めない（$rcase）とき、KANBAN_ROOT なしで checkout から kanban add を打つ" rka add "$run の取り違え" || rstep=$?
  [ "$rcase" != locked ] || chmod 755 "$ry/projects/b/kanban"
  if [ "$rstep" = 0 ]; then
    fail "rr-root-unread: 隣の config.yaml が読めない（$rcase）のに add が通った"
  elif ! grep -qF 'projects/b/kanban/config.yaml' "$tmp/step.out" || ! grep -qF "$rwhy" "$tmp/step.out" || ! grep -qF KANBAN_ROOT "$tmp/step.out"; then
    fail "rr-root-unread: 断った理由が、読めない隣の config.yaml（$rcase）を名指さない"
  elif [ "$(rcount a)" != "$na" ] || [ "$(rcount b)" != 0 ]; then
    fail "rr-root-unread: 断った add が課題を書いた（$rcase）"
  else
    ok "rr-root-unread: 隣の config.yaml が読めない（$rcase）なら、add は隣を外して a に書かず、読めない config.yaml を名指して断る"
  fi
done

# rr-checks: andon issue checks は、report.json の pr の PR の checks が全部終わるまで返らず、結果を 1 行と終了コードで返す。
# この段だけ、checks の読み（pr view <url> --json state,headRefOid,statusCheckRollup）を答える偽の gh を前に置く。
# 答えは $tmp/ck/<場面>/view-<n>.json を読んだ順に返す（尽きたら最後）。場面は環境変数 CK で選ぶ。ほかの呼び出しは sandbox の gh へ渡す
ckf=$((fails))
cd "$tmp/project" || exit 1
ckwt=$tmp/wt-checks; git init -q "$ckwt" && git -C "$ckwt" commit -q --allow-empty -m one
ckh=$(git -C "$ckwt" rev-parse HEAD)
ck=$(HC_TERMINAL_ID=tc "$kanban" add "$run の checks の待ち" --profile claude)
HC_TERMINAL_ID=tc "$kanban" set "$ck" status=doing "worktree=$ckwt" repo=github.com/example/sample-site "branch=$branch-checks" >/dev/null
cklib=$tmp/project/kanban/issues/$ck/library; mkdir -p "$cklib" "$tmp/ckbin"
printf '{"commit": "%s", "pr": "%s"}\n' "$ckh" "$pr" >"$cklib/report.json"
cat >"$tmp/ckbin/gh" <<EOF
#!/bin/sh
case "\$*" in
  "pr view $pr --json state,headRefOid,statusCheckRollup") ;;
  *) PATH="$tmp/bin:\$PATH" exec gh "\$@" ;;
esac
echo "gh \$*" >>"$tmp/gh.calls"
d="$tmp/ck/\$CK"; n=\$(cat "\$d/n" 2>/dev/null || echo 1); echo x >>"\$d/reads"
if [ -f "\$d/view-\$((n + 1)).json" ]; then echo \$((n + 1)) >"\$d/n"; fi
if [ "\$(cat "\$d/view-\$n.json")" = ERR ]; then echo "偽の gh: 読めない" >&2; exit 1; fi
cat "\$d/view-\$n.json"
EOF
chmod +x "$tmp/ckbin/gh"
ckview() { # ckview <場面> <n> <state> <head> <statusCheckRollup の JSON>
  mkdir -p "$tmp/ck/$1"; jq -n --arg s "$3" --arg h "$4" --argjson r "$5" '{state: $s, headRefOid: $h, statusCheckRollup: $r}' >"$tmp/ck/$1/view-$2.json"
}
ckrun() { local s=$1; shift; CK=$s PATH="$tmp/ckbin:$PATH" "$andon" issue checks "${ckid:-$ck}" "$@"; } # ckrun <場面> [旗…]
okrun='[{"__typename":"CheckRun","name":"go","status":"COMPLETED","conclusion":"SUCCESS"}]'
ckview fail 1 OPEN "$ckh" '[{"__typename":"CheckRun","name":"go","status":"IN_PROGRESS","conclusion":""},{"__typename":"CheckRun","name":"tests","status":"COMPLETED","conclusion":"FAILURE"}]'
ckview closed 1 CLOSED "$ckh" '[]'
# PR を出した直後: checks がまだ出ず、先に go だけが出て通り、あとから tests が出て、どちらも通る。go だけで通ったと言えば
# 1 行が「通った（go）」になって落ちる（待ち始めから 90 秒は通ったと言わない、を見る）。
# checks の無い repo: 待っても 1 つも出ない（gate の印だけは数えない）。90 秒の間に 15 秒ごとに読み直すので、読みは 7 回以上
ckview late 1 OPEN "$ckh" '[]'
ckview late 2 OPEN "$ckh" "$okrun"
ckview late 3 OPEN "$ckh" '[{"__typename":"CheckRun","name":"go","status":"COMPLETED","conclusion":"SUCCESS"},{"__typename":"CheckRun","name":"tests","status":"QUEUED","conclusion":""}]'
ckview late 4 OPEN "$ckh" '[{"__typename":"CheckRun","name":"go","status":"COMPLETED","conclusion":"SUCCESS"},{"__typename":"CheckRun","name":"tests","status":"COMPLETED","conclusion":"SUCCESS"}]'
ckview none 1 OPEN "$ckh" '[{"__typename":"StatusContext","context":"andon/gate","state":"PENDING"}]'
# PR の head が HEAD に追いつかない（push していない）。読めない返事が続く。--timeout 1 で、通る PR と終わらない checks
ckview lag 1 OPEN 0000000000000000000000000000000000000001 "$okrun"
mkdir -p "$tmp/ck/err"; echo ERR >"$tmp/ck/err/view-1.json"
# PR の head が 75 秒まで古く、90 秒目に追いついた直後は go だけが通り、次に tests が落ちる。待ち始めから 90 秒を数えると、
# 追いついた直後に「通った（go）」で返って落ちる（追いついてから 90 秒は通ったと言わない、を見る）
for n in 1 2 3 4 5 6; do ckview caught $n OPEN 0000000000000000000000000000000000000001 '[]'; done
ckview caught 7 OPEN "$ckh" "$okrun"
ckview caught 8 OPEN "$ckh" '[{"__typename":"CheckRun","name":"go","status":"COMPLETED","conclusion":"SUCCESS"},{"__typename":"CheckRun","name":"tests","status":"COMPLETED","conclusion":"FAILURE"}]'
ckview short 1 OPEN "$ckh" "$okrun"
ckview slow 1 OPEN "$ckh" '[{"__typename":"CheckRun","name":"go","status":"IN_PROGRESS","conclusion":""}]'
ckview unknown 1 OPEN "$ckh" '[{"__typename":"CheckRun","name":"go","status":"COMPLETED","conclusion":"ACTION_REQUIRED"}]'
ckview nostate 1 "" "$ckh" "$okrun"
# 待ちは 60〜90 秒かかるので、裏で並べて回し、その間にすぐ返る場面を見る
for s in late none lag err caught; do (ckrun $s >"$tmp/ck/$s.out" 2>&1; echo $? >"$tmp/ck/$s.rc") & done
for s in short slow; do (ckrun $s --timeout 1 >"$tmp/ck/$s.out" 2>&1; echo $? >"$tmp/ck/$s.rc") & done
ckrc=0; step "rr-checks: checks が 1 つ落ちたら、ほかの終わりを待たずに返す" ckrun fail || ckrc=$?
[ "$ckrc" = 1 ] && grep -qxF "$ck checks: 落ちた（tests）。commit ${ckh:0:12}" "$tmp/step.out" \
  && ok "rr-checks: 落ちた checks を名指す 1 行と終了コード 1 で返る" || fail "rr-checks: 落ちたを 1 行と終了コード 1 で返さない（$ckrc）"
ckrc=0; step "rr-checks: 閉じた PR は待たない" ckrun closed || ckrc=$?
[ "$ckrc" = 5 ] && grep -qF 'PR は CLOSED で、開いていない' "$tmp/step.out" \
  && ok "rr-checks: 閉じた PR は理由の 1 行と終了コード 5 で返る" || fail "rr-checks: 閉じた PR を終了コード 5 で返さない（$ckrc）"
ckrc=0; step "rr-checks: 結論の決まらない checks（action_required）" ckrun unknown || ckrc=$?
[ "$ckrc" = 1 ] && grep -qF "$ck checks: 通ったと言えない状態の checks がある（go）" "$tmp/step.out" \
  && ok "rr-checks: 結論の決まらない checks は通ったと言わず、終了コード 1 で返る" || fail "rr-checks: 結論の決まらない checks を終了コード 1 で返さない（$ckrc）"
ckrc=0; step "rr-checks: PR の state が空" ckrun nostate || ckrc=$?
[ "$ckrc" = 5 ] && grep -qF 'PR の state が読めない' "$tmp/step.out" \
  && ok "rr-checks: PR の state が読めなければ終了コード 5 で返る" || fail "rr-checks: state の空を終了コード 5 で返さない（$ckrc）"
ckrc=0; step "rr-checks: --timeout の形が違う" ckrun short --timeout 0 || ckrc=$?
[ "$ckrc" = 2 ] && grep -qF 'usage: andon issue checks' "$tmp/step.out" \
  && ok "rr-checks: --timeout の形が違えば使い方を出して終了コード 2 で返る" || fail "rr-checks: --timeout 0 を使い方の誤りで断らない（$ckrc）"
ckn2=$(HC_TERMINAL_ID=tc "$kanban" add "$run の checks の待ち（pr の無い報告）" --profile claude)
HC_TERMINAL_ID=tc "$kanban" set "$ckn2" status=doing "worktree=$ckwt" repo=github.com/example/sample-site "branch=$branch-checks2" >/dev/null
mkdir -p "$tmp/project/kanban/issues/$ckn2/library"; printf '{"commit": "%s"}\n' "$ckh" >"$tmp/project/kanban/issues/$ckn2/library/report.json"
ckrc=0; ckid=$ckn2 step "rr-checks: report.json に pr が無い課題 $ckn2" ckrun short || ckrc=$?
[ "$ckrc" = 5 ] && grep -qF 'report.json に pr が無い' "$tmp/step.out" \
  && ok "rr-checks: report.json に pr が無ければ、gh を読まずに理由と終了コード 5 で返る" || fail "rr-checks: pr の無い報告を終了コード 5 で返さない（$ckrc）"
wait
for s in late none lag err caught short slow; do echo "-- rr-checks: 場面 $s（終了コード $(cat "$tmp/ck/$s.rc")）"; sed 's/^/  | /' "$tmp/ck/$s.out"; done
[ "$(cat "$tmp/ck/late.rc")" = 0 ] && grep -qxF "$ck checks: 通った（go・tests）。commit ${ckh:0:12}" "$tmp/ck/late.out" \
  && ok "rr-checks: PR を出した直後で checks がまだ出ない間と、先の checks だけが通った間は返らず、出揃って終わってから通ったと返る" \
  || fail "rr-checks: checks が出揃う前に返ったか、通ったを返さない"
ckn=$(grep -c . "$tmp/ck/none/reads" 2>/dev/null || true)
[ "$(cat "$tmp/ck/none.rc")" = 3 ] && grep -qF "$ck checks: checks が無い" "$tmp/ck/none.out" && [ "${ckn:-0}" -ge 7 ] \
  && ok "rr-checks: checks の無い repo は、待っても出なければ checks が無いと終了コード 3 で返る（andon/gate の印は数えない）" \
  || fail "rr-checks: checks の無い repo を、90 秒読み直してから終了コード 3 で返さない（読み ${ckn:-0} 回）"
[ "$(cat "$tmp/ck/lag.rc")" = 5 ] && grep -qF '追いつかない' "$tmp/ck/lag.out" && ! grep -qF '通った' "$tmp/ck/lag.out" \
  && ok "rr-checks: PR の head が HEAD に追いつかなければ、古い head の checks で通ったと言わずに終了コード 5 で返る" \
  || fail "rr-checks: PR の head が追いつかない場面を終了コード 5 で返さない"
[ "$(cat "$tmp/ck/caught.rc")" = 1 ] && grep -qF "$ck checks: 落ちた（tests）" "$tmp/ck/caught.out" \
  && ok "rr-checks: PR の head が遅れて追いついた直後は、先の checks だけで通ったと言わず、あとから落ちた checks で終了コード 1 を返す" \
  || fail "rr-checks: PR の head が追いついた直後に、出揃う前の checks で返った"
[ "$(cat "$tmp/ck/err.rc")" = 5 ] && grep -qF '5 回続けて' "$tmp/ck/err.out" \
  && ok "rr-checks: gh が続けて読めなければ、5 回読み直してから終了コード 5 で返る" || fail "rr-checks: 続けて読めない場面を終了コード 5 で返さない"
[ "$(cat "$tmp/ck/short.rc")" = 0 ] && grep -qF "$ck checks: 通った（go）" "$tmp/ck/short.out" \
  && ok "rr-checks: --timeout 1 は出揃いの待ちを上限で切り、通った PR を上限を過ぎたでなく通ったで返す" || fail "rr-checks: --timeout 1 で通った PR を通ったで返さない"
[ "$(cat "$tmp/ck/slow.rc")" = 4 ] && grep -qF 'まだ終わらない（go）' "$tmp/ck/slow.out" \
  && ok "rr-checks: 上限を過ぎても終わらなければ、終わっていない checks を名指して終了コード 4 で返る" || fail "rr-checks: 上限を過ぎた場面を終了コード 4 で返さない"
[ "$fails" = "$ckf" ] || echo "note rr-checks: 上の FAIL の行を読む"

touch "$tmp/hc.calls" "$tmp/gh.calls"
echo "偽の hc への呼び出し: $(wc -l <"$tmp/hc.calls") 件。偽の gh への呼び出し: $(wc -l <"$tmp/gh.calls") 件"
sed 's/^/  /' "$tmp/hc.calls" "$tmp/gh.calls"
[ "$fails" = 0 ]
