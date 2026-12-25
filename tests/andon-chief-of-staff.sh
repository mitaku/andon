#!/usr/bin/env bash
# `andon open`（docs/design.md §1.8 の Chief of Staff を起動する。slug を省くと今いるプロジェクト）。本物の kanban の CLI・一時の kanban・偽の hc で回す。
# 起動する・動いていれば起動しない（二重に起動しない）・起き直したら chief_of_staff が直る・2人なら止まる・最初のメッセージが届かないときの案内。
# 本物の hc には触らない。
set -euo pipefail
for c in jq; do command -v "$c" >/dev/null || { echo "skip: $c が無い"; exit 0; }; done
tmp=$(mktemp -d)
trap 'chmod -R u+w "$tmp" 2>/dev/null; rm -rf "$tmp"' EXIT   # Go が落とす toolchain は読むだけで置かれる
# go の shim（mise）は道具を HOME の下から引く。HOME を一時に向ける前に go の実体を PATH の先に置き、一時の HOME に go を取り直させない
if goroot=$(cd "$(dirname "$0")/.." && { go env GOROOT || mise exec -- go env GOROOT; } 2>/dev/null); then PATH="$goroot/bin:$PATH"; fi
# helper の go build が本物の HOME の Go のキャッシュに書かないように、helper を読む前に一時の HOME とキャッシュへ向ける
export HOME="$tmp/home" XDG_CONFIG_HOME="$tmp/config" GOCACHE="$tmp/gocache" GOMODCACHE="$tmp/gomodcache" GOFLAGS="${GOFLAGS:+$GOFLAGS }-modcacherw"
mkdir -p "$HOME"
. "$(dirname "$0")/lib/andon.sh"
. "$(dirname "$0")/lib/kanban.sh"
# helper が go build したなら、キャッシュは一時ディレクトリにある
if [ -z "${ANDON_BIN:-}" ] && [ -z "${KANBAN_BIN:-}" ]; then
  [ -n "$(ls -A "$tmp/gocache" 2>/dev/null)" ] || { echo "FAIL go のキャッシュが一時ディレクトリに無い" >&2; exit 1; }
  echo "ok   go build のキャッシュは一時ディレクトリ（$tmp/gocache）"
  [ ! -e "$HOME/.local/share/mise" ] || { echo "FAIL 一時の HOME に mise が道具を入れた: $(ls "$HOME/.local/share/mise/installs" 2>&1)" >&2; exit 1; }
  echo "ok   go の道具を一時の HOME に取り直さない"
fi
unset KANBAN_ROOT HC_TERMINAL_ID
mkdir -p "$HOME" "$tmp/bin" "$tmp/hc" "$tmp/projects/demo"

# 偽の hc: 生きている端末は $tmp/hc/live（1行に address name cwd role project）。run は t42, t43 … を返す。
# 打ったものは $tmp/hc/log に。$tmp/hc/first があれば run の first_message はその中身（false なら届かない）
cat > "$tmp/bin/hc" <<EOF
#!/usr/bin/env bash
d=$tmp/hc
printf '%s\n' "\$*" >>\$d/log
touch \$d/live
case \$1 in
  ls)  role= project=
       while [ \$# -gt 0 ]; do case \$1 in --label) case \$2 in role=*) role=\${2#role=};; project=*) project=\${2#project=};; esac; shift;; esac; shift; done
       awk -v r="\$role" -v p="\$project" '(r == "" || \$4 == r) && (p == "" || \$5 == p) {print \$1, \$2}' \$d/live \\
         | jq -Rn '{terminals: [inputs | split(" ") | {address: .[0], name: .[1]}]}' ;;
  get) fg='"argv":["sh","-c","claude"],"status":{"app":"claude-code"},"foreground":{"name":"sh","argv":["sh","-c","claude"]}'
       # \$d/shells にある address は作り直しで戻った端末（argv ごと素のシェル・agent 無し）
       if [ -f \$d/shells ] && grep -qx "\$2" \$d/shells; then fg='"argv":["/bin/bash"],"status":null,"foreground":{"name":"bash","argv":["/bin/bash"]}'; fi
       awk -v a="\$2" '\$1 == a {print \$1, \$2, \$3, \$6, \$7}' \$d/live \\
         | jq -Rn --argjson fg "{\$fg}" '[inputs | split(" ") | (\$fg + {address: .[0], name: .[1], cwd: .[2], labels: ({"herdr.space": .[3], "herdr.tab": .[4]} | with_entries(select(.value != null and .value != "")))})] | .[0] // error("no")' ;;
  keep|kill) ;;
  rm) awk -v a="\$2" '\$1 != a' \$d/live > \$d/live.new && mv \$d/live.new \$d/live ;;
  templates) cat \$d/templates.json ;;
  run) n=\$(( \$(cat \$d/next 2>/dev/null || echo 42) )); echo \$((n + 1)) > \$d/next
       name= cwd= role= project= space= tab=
       while [ \$# -gt 0 ]; do case \$1 in
         --name) name=\$2; shift;; --cwd) cwd=\$2; shift;;
         --label) case \$2 in role=*) role=\${2#role=};; project=*) project=\${2#project=};; herdr.space=*) space=\${2#herdr.space=};; herdr.tab=*) tab=\${2#herdr.tab=};; esac; shift;;
       esac; shift; done
       echo "t\$n \$name \$cwd \$role \$project \$space \$tab" >> \$d/live
       sent=\$(cat \$d/first 2>/dev/null || echo true)
       echo "{\"address\":\"t\$n\",\"first_message\":{\"sent\":\$sent,\"reason\":\"trust prompt\"}}" ;;
  attach) echo "attach \$2" >> \$d/attached ;;  # 打てば印が残る（andon open は打たない。ADR-0002 決めたこと 14）
  *) echo "unexpected hc \$1" >&2; exit 9 ;;
esac
EOF
chmod +x "$tmp/bin/hc"
export PATH="$tmp/bin:$PATH"
# hc templates はパッケージの template の command を返す（ラベル session を読んで --session-id に渡す形）
cos_cmd=$(sed -n 's/^command: //p' "$(dirname "$0")/../package/templates/chief-of-staff.md")
[[ "$cos_cmd" == *'andon issue session'* ]] || { echo "FAIL chief-of-staff の template の command が読めない: $cos_cmd" >&2; exit 1; }
jq -n --arg c "$cos_cmd" '{templates: [{name: "claude"}, {name: "chief-of-staff", command: $c}]}' > "$tmp/hc/templates.json"

pass=0
ok() { echo "ok   $1"; pass=$((pass + 1)); }
die() { echo "FAIL $1" >&2; exit 1; }
emit() { [ -z "${ANDON_EMIT_DIR:-}" ] || cp "$1" "$ANDON_EMIT_DIR/$2"; }   # tests/schema.sh が schema に通す
runs() { cat "$tmp/hc/log" 2>/dev/null | grep -c '^run' || true; }
cos() { sed -n 's/^chief_of_staff: *//p' kanban/config.yaml; }

# kanban の外で slug を省くと、今いるプロジェクトが無いので起動しない
cd "$tmp"
rc=0; ANDON_WORKSPACE="$tmp" "$andon" open >/dev/null 2>"$tmp/err" || rc=$?
[ "$rc" = 1 ] && grep -q 'kanban のあるプロジェクトが無い' "$tmp/err" && [ "$(runs)" = 0 ] || die "kanban の外で: rc=$rc $(cat "$tmp/err")"
ok 'kanban の外では起動せずに止まる'

cd "$tmp/projects/demo"
kanban init --prefix D >/dev/null
root=$PWD

# 1. 起動する
"$andon" open >"$tmp/out"
[ "$(runs)" = 1 ] || die "hc run の回数: $(runs)"
grep -q "^run --json --bg --outlive-parent --no-notify --keep --name demo-cos --label role=chief-of-staff --label project=demo --label herdr.space=andon-demo --label herdr.tab=andon-demo-cos --label session=[0-9a-f-]\{36\} --cwd $root chief-of-staff プロジェクト \`demo\` の Chief of Staff。" "$tmp/hc/log" \
  || die "hc run の形が違う: $(cat "$tmp/hc/log")"
! grep -q 'SKILL.md\|先に' "$tmp/hc/log" || die '最初のメッセージに skill を読ませる行が残る（ADR-0001）'
[ "$(cos)" = t42 ] || die "chief_of_staff: $(cos)"
jq -e 'select(.config) | .config.chief_of_staff == "t42"' kanban/log.jsonl >/dev/null || die 'log.jsonl に config の行が無い'
grep -q 'demo の Chief of Staff は t42（demo-cos・起動した）' "$tmp/out" && [ ! -e "$tmp/hc/attached" ] || die "out: $(cat "$tmp/out")"
[ "$(tail -n 1 "$tmp/out")" = 'andon open: 出た場所 demo / CoS（t42）' ] || die "出た場所が最後に無い: $(cat "$tmp/out")"
# 出た場所の手前に次の1手の行（ADR-0053 決めたこと 14・受け入れ条件 A12）
[ "$(tail -n 2 "$tmp/out" | sed -n 1p)" = 'andon open: 次: 出た場所の端末で Chief of Staff に話す。オーナー待ちは andon waiting list --project demo で出す' ] \
  || die "open が次の1手（andon waiting list）を出さない: $(cat "$tmp/out")"
ok '起動する: hc run（ラベル role=chief-of-staff project=demo herdr.space=andon-demo herdr.tab=andon-demo-cos・cwd は kanban の root）・config.yaml の chief_of_staff・hc attach を打たず出た場所「demo / CoS」を出す'

# 起動の記録（contract.md §18。ADR-0028 決めたこと 7）: Chief of Staff は課題を持たないので kanban の chief-of-staff/launches.jsonl に1件
crec=kanban/chief-of-staff/launches.jsonl
# session はラベル session= と同じ id（template が andon issue session で読んで --session-id に渡す）。日ごとの使用量をセッションの記録から引く
label=$(sed -n 's/^run .* --label session=\([0-9a-f-]*\) .*/\1/p' "$tmp/hc/log")
[ -n "$label" ] || die "hc run にラベル session が無い: $(cat "$tmp/hc/log")"
[ "$(wc -l < "$crec")" = 1 ] && jq -e --arg s "$label" '.role == "chief-of-staff" and .launch == "start" and .issue == null and .repo == null and .session == $s
  and .profile == "chief-of-staff" and .terminal == "t42" and .harness.name == "claude"' "$crec" >/dev/null || die "Chief of Staff の起動の記録: $(cat "$crec" 2>/dev/null)"
kanban list >/dev/null || die '起動の記録の置き場があると kanban の CLI が読めない'
emit "$crec" launch-chief-of-staff.json
ok '起動する: kanban の chief-of-staff/launches.jsonl に起動の記録が1件（課題・repo は null、session はラベル session= と同じ id）。kanban の CLI はそのまま読める'

# 2. 動いていれば起動しない（Chief of Staff 自身が起動したときに打つ形）
lines=$(wc -l < kanban/log.jsonl)
"$andon" open >"$tmp/out"
[ "$(runs)" = 1 ] || die '二重に起動した'
[ "$(wc -l < "$crec")" = 1 ] || die '起動していないのに起動の記録を足した'
[ "$(wc -l < kanban/log.jsonl)" = "$lines" ] || die 'chief_of_staff が合っているのに kanban を書いた'
grep -q 't42（demo-cos・動いているものを使う）' "$tmp/out" && grep -q '出た場所 demo / CoS（t42）' "$tmp/out" || die "out: $(cat "$tmp/out")"
ok '動いていれば起動しない（二重に起動しない）。chief_of_staff が合っていれば kanban を書かない'

# 3. 起き直した（端末が変わった）: chief_of_staff が直る
sed -i 's/^t42 /t50 /' "$tmp/hc/live"
"$andon" open >/dev/null
[ "$(runs)" = 1 ] && [ "$(cos)" = t50 ] || die "chief_of_staff が直らない: $(cos) runs=$(runs)"
ok '起き直して address が変わったら chief_of_staff を直す'

# 4. 名前か cwd が合わない端末は使わない
cp "$tmp/hc/live" "$tmp/live.bak"
sed -i "s| $root | /elsewhere |" "$tmp/hc/live"
rc=0; "$andon" open >/dev/null 2>"$tmp/err" || rc=$?
[ "$rc" = 1 ] && grep -q 'cwd（/elsewhere）が合わない' "$tmp/err" && [ "$(cos)" = t50 ] || die "合わない端末: rc=$rc $(cat "$tmp/err")"
cp "$tmp/live.bak" "$tmp/hc/live"
ok 'ラベルが合っても名前か cwd が違う端末は使わない（kanban を書かない）'

# 5. 2人なら止まる（1 プロジェクトに 1 人。ADR-0069 決めたこと 1）
echo "t51 demo-cos2 $root chief-of-staff demo" >> "$tmp/hc/live"
rc=0; "$andon" open >/dev/null 2>"$tmp/err" || rc=$?
[ "$rc" = 1 ] && grep -q 'Chief of Staff が 2 人いる: t50 t51' "$tmp/err" && [ "$(runs)" = 1 ] || die "2人: rc=$rc $(cat "$tmp/err")"
cp "$tmp/live.bak" "$tmp/hc/live"
ok '2人いれば止まる（1プロジェクトに1人）'

# 6. 最初のメッセージが届かない（信頼の画面など）
: > "$tmp/hc/live"
echo false > "$tmp/hc/first"
rc=0; "$andon" open >/dev/null 2>"$tmp/err" || rc=$?
[ "$rc" = 3 ] || die "rc=$rc $(cat "$tmp/err")"
grep -q "最初のメッセージが届いていない: trust prompt。App の demo / CoS で答えてから、次を送る: hc send t43 'プロジェクト \`demo\` の Chief of Staff。" "$tmp/err" || die "案内: $(cat "$tmp/err")"
[ "$(cos)" = t43 ] || die "届かなくても kanban に載せる: $(cos)"
rm "$tmp/hc/first"
[ ! -e "$tmp/hc/attached" ] || die "hc attach を打った: $(cat "$tmp/hc/attached")"
ok '最初のメッセージが届かなければ終了コード 3・送り直す hc send を案内（kanban には載せる）'

# 7. 作り直しで戻った端末（ラベルと名前はそのまま、中身が素のシェル）: 使わずに片付けて起動し直し、chief_of_staff を合わせる
echo t43 > "$tmp/hc/shells"
"$andon" open >"$tmp/out"
[ "$(runs)" = 3 ] && [ "$(cos)" = t44 ] || die "戻った端末: runs=$(runs) chief_of_staff=$(cos) $(cat "$tmp/out")"
grep -qx 'keep t43 --off' "$tmp/hc/log" && grep -qx 'kill t43' "$tmp/hc/log" && grep -qx 'rm t43' "$tmp/hc/log" || die "片付けていない: $(cat "$tmp/hc/log")"
grep -q 't43 は Chief of Staff のラベルのまま中身がシェルに替わっていた' "$tmp/out" && grep -q 't44（demo-cos・起動した）' "$tmp/out" || die "out: $(cat "$tmp/out")"
rm "$tmp/hc/shells"
ok '中身がシェルに替わって戻った端末は使わず、keep を外して kill・rm し、起動し直して chief_of_staff を合わせる'

# 8. --no-attach は消した（ADR-0002 決めたこと 14）
rc=0; "$andon" open --no-attach >/dev/null 2>"$tmp/err" || rc=$?
[ "$rc" = 2 ] && grep -q '^usage: andon open' "$tmp/err" || die "--no-attach: rc=$rc $(cat "$tmp/err")"
ok '--no-attach は使い方の誤り（attach をやめたので要らない）'

# 9. Remote Control（ADR-0095 決めたこと 6・7・8）: パッケージの template の command と resume の行を、本物の andon と偽の hc・claude で走らせ、
#    claude に渡る引数の頭を見る。本物の claude は起動しない（外へつながり、オーナーのアカウントに記録が残る）
rc_ws=$tmp/rc-ws rc_bin=$tmp/rc-bin rc_sid=11111111-2222-4333-8444-555555555555
mkdir -p "$rc_ws/projects/demo" "$rc_bin"
printf '%s\n' '#!/bin/sh' '[ "$1" = get ] || exit 9' \
  "echo '{\"state\":\"live\",\"labels\":{\"role\":\"chief-of-staff\",\"project\":\"demo\",\"session\":\"$rc_sid\"}}'" >"$rc_bin/hc"
printf '%s\n' '#!/bin/sh' 'printf "%s\n" "$@" >"$RC_ARGS"' >"$rc_bin/claude"
chmod +x "$rc_bin/hc" "$rc_bin/claude"
printf 'owner = "owner@example.com"\n' >"$rc_ws/andon.toml"
git -C "$rc_ws" init -q
rc_project() { # rc_project <remote_control の値>: オーナーの commit で置く（受け口を起動しないよう otel は切る）
  jq -n --argjson v "$1" '{version: 1, project: {title: "D", prefix: "D"}, repos: [], otel: {enabled: false}, chief_of_staff: {remote_control: $v}}' \
    >"$rc_ws/projects/demo/project.json"
  git -C "$rc_ws" add -A
  git -C "$rc_ws" -c user.name=o -c user.email=owner@example.com commit -qm p
}
rc_args() { # rc_args <command か resume>: その行を走らせ、claude が受けた引数を 1 行に並べる
  local line
  line=$(sed -n "s/^$1: //p" "$andon_root/package/templates/chief-of-staff.md")
  [ -n "$line" ] || die "chief-of-staff の template の $1 の行が読めない"
  rm -f "$tmp/rc-args"
  env -u OSC7577_TOKEN PATH="$rc_bin:$(dirname "$andon"):$PATH" HC_TERMINAL_ID=t90 ANDON_WORKSPACE="$rc_ws" RC_ARGS="$tmp/rc-args" \
    sh -c "$line" 2>"$tmp/err" || die "$1 の行が落ちた: $(cat "$tmp/err")"
  tr '\n' ' ' <"$tmp/rc-args"
}
rc_name=$(hostname | tr 'A-Z' 'a-z' | tr -c 'a-z0-9_\n-' '-')-demo-cos
rc_project true
for f in command resume; do
  got=$(rc_args "$f")
  [[ "$got" == "--remote-control $rc_name --model opus "*"$rc_sid "* ]] || die "選んだプロジェクトの $f の行の引数: $got"
done
rc_project false
for f in command resume; do
  got=$(rc_args "$f")
  [[ "$got" == "--model opus "*"$rc_sid "* && "$got" != *--remote-control* ]] || die "選んでいないプロジェクトの $f の行の引数: $got"
done
ok 'Remote Control: 選んだプロジェクトでだけ、template の command と resume の行が claude に --remote-control <セルの名前>-demo-cos を渡す（選ばなければ引数は前のまま）'

echo "all passed ($pass)"
