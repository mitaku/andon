#!/usr/bin/env bash
# 止まった担当の知らせ（features/stalled.md）。本物の andon dispatcher run --once を、偽のセルの repo のプロジェクトで回し、
# 担当 tw が idle のまま 20 分（status_ms が 20 分前）のとき、親の課題に通知 stalled が積まれるかを、子の課題の形ごとに見る。
# dispatcher は最初の巡で見た状態を知らせずに控えるので、場面ごとに、最初の巡は担当を working（今の status_ms）で見せ、
# 2 巡目に idle（20 分前の status_ms）へ替えて回す。積まれた通知は控え（<slug>.json の pending）で読む。
# 偽の hc は get だけを答える（sandbox.sh）。偽の gh は使わない（repo の無いプロジェクトなので dispatcher は gh を打たない）。
set -uo pipefail
. "$(dirname "$0")/../sandbox.sh"

ws=${ANDON_WORKSPACE:?}
git init -q "$ws" && printf 'owner = "owner@example.com"\n' >"$ws/andon.toml"
dstate=${XDG_STATE_HOME:-$HOME/.local/state}/andon/dispatcher
term() { # term <address> <state> <status_ms>: 偽の hc get <address> --json の答え
  jq -n --arg a "$1" --arg s "$2" --argjson ms "$3" '{address: $a, state: "live", argv: ["claude"], status: {state: $s}, status_ms: $ms, labels: {}}' >"$tmp/hc/$1.json"
}
# scene <slug> <子の profile>: プロジェクト <slug> を作り、Chief of Staff tc が親の課題を切り、担当 tw が受け持ち、子の課題（parent が親）を足す。
# 前提が崩れたら 1 を返す。子の課題の id は $child、親は $parent。巡は呼び手が rounds で回す
scene() {
  local slug=$1 prof=$2
  mkdir -p "$ws/projects/$slug"
  jq -n --arg s "$slug" '{version: 1, project: {title: "Stalled", prefix: "W"}, repos: [], delegation: {version: 1, project: $s, preset: "work"}}' >"$ws/projects/$slug/project.json"
  git -C "$ws" add -A && GIT_AUTHOR_EMAIL=owner@example.com GIT_COMMITTER_EMAIL=owner@example.com git -C "$ws" commit -qm "$slug" || return 1
  export KANBAN_ROOT=$ws/projects/$slug
  "$kanban" init --prefix W >/dev/null || return 1
  HC_TERMINAL_ID=tc "$kanban" config set chief_of_staff=tc >/dev/null || return 1
  jq -n --arg s "$slug" '{address: "tc", state: "live", status: {state: "working"}, labels: {role: "chief-of-staff", project: $s}}' >"$tmp/hc/tc.json"
  parent=$(HC_TERMINAL_ID=tc "$kanban" add "$run の親" --profile claude-medium) && [ -n "$parent" ] || return 1
  HC_TERMINAL_ID=tw "$kanban" start "$parent" --force >/dev/null || return 1
  child=$(HC_TERMINAL_ID=tc "$kanban" add "$run の子" --parent "$parent" --profile "$prof") && [ -n "$child" ]
}
# rounds <slug>: 最初の巡は担当を working で、2 巡目は idle のまま 20 分で見せる。積まれた通知 stalled の数を $got に書く
rounds() {
  term tw working "$(($(date +%s) * 1000))"
  "$andon" dispatcher run --once --project "$1" >/dev/null 2>"$tmp/$1.d1.log" || return 1
  idle "$1"
}
# idle <slug>: 担当を idle のまま 20 分で見せて 1 巡を回し、積まれた通知 stalled の数を $got に書く
idle() {
  term tw idle "$((($(date +%s) - 20 * 60) * 1000))"
  "$andon" dispatcher run --once --project "$1" >/dev/null 2>"$tmp/$1.d2.log" || return 1
  got=$(jq -e --arg i "$parent" '[.pending[]? | select(.issue == $i and .kind == "stalled")] | length' "$dstate/$1.json") || return 1
  jq -c --arg i "$parent" '.pending[]? | select(.issue == $i) | {issue, kind, detail}' "$dstate/$1.json" | sed 's/^/  | pending: /'
}

# st-worker-child: 担当の子の課題（profile が -review で終わらない）が todo の間も、止まった親の担当を知らせる
echo "-- st-worker-child: 担当の子の課題が todo の間に、親の担当が idle のまま 20 分"
if ! scene st1 claude-medium || ! rounds st1; then
  fail "st-worker-child: 前提（プロジェクト・課題・巡）を作れない"
else
  echo "  | 子の課題 $child: $("$kanban" show "$child" --json | jq -c '{status: .issue.status, parent: .issue.parent, profile: .issue.profile}')"
  [ "$got" = 1 ] && ok "st-worker-child: 担当の子の課題 $child が todo の間に、親 $parent の通知 stalled が積まれた" \
    || fail "st-worker-child: 担当の子の課題が todo の間に、親の通知 stalled が $got 件（want 1）"
fi

# st-worker-child-doing: 担当の子の課題が doing の間も同じ
echo "-- st-worker-child-doing: 担当の子の課題が doing の間に、親の担当が idle のまま 20 分"
if ! scene st2 claude-medium || ! HC_TERMINAL_ID=tx "$kanban" start "$child" --force >/dev/null || ! rounds st2; then
  fail "st-worker-child-doing: 前提（プロジェクト・課題・巡）を作れない"
else
  echo "  | 子の課題 $child: $("$kanban" show "$child" --json | jq -c '{status: .issue.status, agent: .issue.agent}')"
  [ "$got" = 1 ] && ok "st-worker-child-doing: 担当の子の課題 $child が doing の間に、親 $parent の通知 stalled が積まれた" \
    || fail "st-worker-child-doing: 担当の子の課題が doing の間に、親の通知 stalled が $got 件（want 1）"
fi

# st-reviewer-child: レビュアーの子の課題が doing の間は知らせない（レビュー待ち）。返したあとの巡で知らせる（上の確かめが何も見ていないことの対照）
echo "-- st-reviewer-child: レビュアーの子の課題が doing の間に、親の担当が idle のまま 20 分"
if ! scene st3 codex-review || ! HC_TERMINAL_ID=tr "$kanban" start "$child" --force >/dev/null || ! rounds st3; then
  fail "st-reviewer-child: 前提（プロジェクト・課題・巡）を作れない"
else
  held=$got
  if ! HC_TERMINAL_ID=tr "$kanban" report "$child" <<<'レビューした。' >/dev/null || ! HC_TERMINAL_ID=tr "$kanban" review "$child" >/dev/null || ! idle st3; then
    fail "st-reviewer-child: レビュアーの子の課題に報告を書いて返し、巡を回すことができない"
  else
    echo "  | レビュアーの子の課題 $child が doing の間 $held 件・返したあと $got 件"
    [ "$held" = 0 ] && [ "$got" = 1 ] && ok "st-reviewer-child: レビュアーの子の課題が doing の間は親 $parent の stalled を積まず、返したあとの巡で積んだ" \
      || fail "st-reviewer-child: レビュアーの子の課題が doing の間 $held 件（want 0）・返したあと $got 件（want 1）"
  fi
fi

# st-first-timeout: 最初のメッセージの送り直しで hc send が返らない。オーナーの下書きを待ち切って打った直後に止めたときと同じく、届いたか分からない。
# dispatcher は 2 分で hc を止め、次の巡で送り直さずにラベルだけ外す（二重に送らない）。返らない hc send は、この場面だけ PATH の先頭に置く
echo "-- st-first-timeout: 最初のメッセージの hc send が返らない（2 分待つ）"
mkdir -p "$tmp/hang"
printf '#!/bin/sh\nif [ "$1" = send ]; then echo "hc $*" >>"%s"; exec sleep 600; fi\nexec "%s" "$@"\n' "$tmp/hc.calls" "$tmp/bin/hc" >"$tmp/hang/hc"
chmod +x "$tmp/hang/hc"
# first <slug> [hang]: 担当 tw を最初のメッセージのラベル付きの idle で見せて 1 巡を回す。hang なら hc send が返らない
first() {
  jq -n '{address: "tw", state: "live", argv: ["claude"], status: {state: "idle"}, status_ms: (now * 1000 | floor), labels: {"first_message.sent": "false"}}' >"$tmp/hc/tw.json"
  if [ "${2:-}" = hang ]; then
    PATH="$tmp/hang:$PATH" "$andon" dispatcher run --once --project "$1" >/dev/null 2>>"$tmp/$1.first.log"
  else
    "$andon" dispatcher run --once --project "$1" >/dev/null 2>>"$tmp/$1.first.log"
  fi
}
sends() { grep -c '^hc send tw ' "$tmp/hc.calls"; }
if ! scene st4 claude-medium || ! first st4; then
  fail "st-first-timeout: 前提（プロジェクト・課題・最初の巡）を作れない"
else
  : >"$tmp/hc.calls"
  t0=$(date +%s)
  first st4 hang
  waited=$(($(date +%s) - t0)) sent=$(sends)
  : >"$tmp/hc.calls"
  first st4
  again=$(sends) unlabel=$(grep -c '^hc label tw first_message.sent=$' "$tmp/hc.calls")
  echo "  | 返らない巡: hc send $sent 回・${waited} 秒で戻った。次の巡: hc send $again 回・ラベルを外す $unlabel 回"
  grep -F '届いたか分からないので送り直さない' "$tmp/st4.first.log" | sed 's/^/  | log: /'
  if [ "$sent" = 1 ] && [ "$waited" -ge 110 ] && [ "$again" = 0 ] && [ "$unlabel" = 1 ] && grep -qF '届いたか分からないので送り直さない' "$tmp/st4.first.log"; then
    ok "st-first-timeout: 返らなかった hc send を送り直さず、次の巡でラベルだけ外した"
  else
    fail "st-first-timeout: 返らない巡の hc send $sent 回（want 1）・${waited} 秒（want 110 以上）・次の巡の hc send $again 回（want 0）・ラベルを外す $unlabel 回（want 1）・ログの行"
  fi
fi

# st-first-draft-wait: 待つ長さは hc の設定の draft_wait に 1 分を足した長さ。draft_wait = 30 の設定を置くと、返らない hc send を 90 秒で止める
# （設定を読まなければ 2 分）。設定はこの場面の終わりで消す
echo "-- st-first-draft-wait: hc の設定の draft_wait = 30 で、返らない hc send を 90 秒で止める"
hcconf=${XDG_CONFIG_HOME:-$HOME/.config}/herdr-core/config.toml
mkdir -p "${hcconf%/*}" && printf 'draft_wait = 30\n' >"$hcconf"
if ! scene st5 claude-medium || ! first st5; then
  fail "st-first-draft-wait: 前提（プロジェクト・課題・最初の巡）を作れない"
else
  : >"$tmp/hc.calls"
  t0=$(date +%s)
  first st5 hang
  waited=$(($(date +%s) - t0)) sent=$(sends)
  echo "  | 返らない巡: hc send $sent 回・${waited} 秒で戻った"
  grep -F '届いたか分からないので送り直さない' "$tmp/st5.first.log" | sed 's/^/  | log: /'
  if [ "$sent" = 1 ] && [ "$waited" -ge 85 ] && [ "$waited" -lt 110 ] && grep -qF 'が 1m30s で返らなかった' "$tmp/st5.first.log"; then
    ok "st-first-draft-wait: draft_wait = 30 の設定で、返らない hc send を 90 秒で止めた"
  else
    fail "st-first-draft-wait: hc send $sent 回（want 1）・${waited} 秒（want 85 以上 110 未満）・ログの「1m30s で返らなかった」"
  fi
fi
rm -f "$hcconf"
[ "$fails" = 0 ] || exit 1
