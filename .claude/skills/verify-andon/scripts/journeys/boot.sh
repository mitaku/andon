#!/usr/bin/env bash
# boot（features/boot.md）。当てたあと apply-main.sh が打ち直した andon boot の生成物を読む。読むだけ。
set -uo pipefail
. "$(dirname "$0")/../cell.sh"
state=${XDG_STATE_HOME:-$HOME/.local/state}/andon
managed=${ANDON_MANAGED_SETTINGS:-/etc/claude-code/managed-settings.json}

# bt-ran: apply-main.sh は dispatcher の端末を片付けてから andon boot を打ち直し、boot が dispatcher を起動する。
# dispatcher の端末が最後に当てたあとに起動していれば（今の状態なので、検証する commit でなく最後に当てた時刻と比べる）、boot は当てたあとに走った（boot.json は中身が変わらなければ書き直さないので、時刻は見ない）
d=$(hc get dispatcher --json 2>/dev/null) || d=
ms=$(jq -r '.created_ms // 0' <<<"$d" 2>/dev/null || echo 0)
echo "-- bt-ran: dispatcher の端末の起動 $( [ "$ms" -gt 0 ] && date -u -d "@$((ms / 1000))" +%Y-%m-%dT%H:%M:%SZ || echo 無し)"
[ "$ms" -ge "$now_ms" ] && ok "bt-ran: boot が最後に当てたあとに走り、dispatcher を起動した" \
  || fail "bt-ran: dispatcher が当てる前から動いている（apply-main.sh の boot の打ち直しが通っていない）"

# bt-herdr-core: App が置いた herdr-core（実ファイル）は、boot と dispatcher の見回りが volume の写しの置き場へ写す。
# symlink なら boot が繋いだもので、写しと種（aqua の herdr-core）のうち --version が新しいほうを指す（同じ・無い・読めなければ種）。今の状態を読む
hcore=$HOME/.local/bin/herdr-core
hcopy=$HOME/.local/state/andon/herdr-core/herdr-core
hver() { [ -f "$1" ] && [ -x "$1" ] || return 1; local o; o=$("$1" --version 2>/dev/null) || return 1; [[ "$o" =~ ([0123456789]+\.[0123456789]+\.[0123456789]+) ]] || return 1; echo "${BASH_REMATCH[1]}"; }
cv=$(hver "$hcopy") || cv=
if [ -L "$hcore" ]; then
  htarget=$(readlink "$hcore")
  hseed=$(aqua which herdr-core 2>/dev/null) || hseed=
  sv=$(hver "$hseed") || sv=
  hwant=$hseed
  if [ -n "$cv" ] && [ -n "$sv" ] && [ "$cv" != "$sv" ] && [ "$(printf '%s\n' "$sv" "$cv" | sort -V | tail -n1)" = "$cv" ]; then hwant=$hcopy; fi
  echo "-- bt-herdr-core: symlink → $htarget・写し ${cv:-無いか読めない}・種 ${sv:-読めない}（$hseed）"
  if [ -n "$hseed" ] && [ "$htarget" = "$hwant" ]; then ok "bt-herdr-core: herdr-core は写しと種のうち新しいほう（$hwant）を指す"
  else fail "bt-herdr-core: herdr-core が $htarget を指す。写しと種の新しいほう（${hwant:-種が引けない}）でない"; fi
elif [ -f "$hcore" ]; then
  hage=$(($(date +%s) - $(stat -c %Y "$hcore" 2>/dev/null || echo 0)))
  echo "-- bt-herdr-core: App が置いた実ファイル（$(hver "$hcore" || echo 読めない)・$hage 秒前に置いた）・写し ${cv:-無いか読めない}"
  if cmp -s "$hcore" "$hcopy"; then ok "bt-herdr-core: App が置いた herdr-core と同じ中身の写しが $hcopy にある"
  elif [ "$hage" -lt 120 ]; then echo "note bt-herdr-core: App が 2 分以内に置いたので、見回りがまだ写していないことがある。1 分おいて打ち直す"
  else fail "bt-herdr-core: App が置いた herdr-core の写しが $hcopy に無いか、中身が違う"; fi
else
  fail "bt-herdr-core: $hcore が無い"
fi

# bt-tray: ローカルの tray（andon tray serve）の控えの pid が、当てたパッケージの serve で、最後に当てた時刻より後に起動し、一覧の面が答える。
# パッケージに tray が無ければ（Node かビルドした tray の無いイメージ）boot は起動しないので、note にして確かめない
if [ ! -f "$pkg/tray/scripts/serve.mjs" ]; then
  echo "note bt-tray: $pkg/tray が無い（tray を入れていないパッケージ）。ローカルの tray は確かめていない"
else
  ctl=$state/tray/serve.json
  tpid=$(jq -r '.pid // empty' "$ctl" 2>/dev/null) || tpid=
  tlist=$(jq -r '.list // empty' "$ctl" 2>/dev/null) || tlist=
  # 一覧の面は名指したホスト名のほかの Host を断る（421）。控えの list_origin のホスト名を Host に付けて打つ
  thost=$(jq -r '.list_origin // empty' "$ctl" 2>/dev/null) || thost=
  thost=${thost#*://}; thost=${thost%%[:/]*}
  targv=
  [ -n "$tpid" ] && mapfile -d '' -t targv 2>/dev/null <"/proc/$tpid/cmdline"
  tstarted=0
  if [ -n "$tpid" ] && st=$(cat "/proc/$tpid/stat" 2>/dev/null); then
    read -ra f <<<"${st##*) }"
    tstarted=$(($(awk '/^btime /{print $2}' /proc/stat) * 1000 + ${f[19]:-0} * 1000 / $(getconf CLK_TCK)))
  fi
  code=$([ -n "$tlist" ] && [ -n "$thost" ] && curl -s -m 5 -o /dev/null -w '%{http_code}' -H "Host: $thost" "$tlist/" 2>/dev/null) || code=
  echo "-- bt-tray: 控え ${tpid:+pid $tpid・}${tlist:-無い}・argv ${targv[*]:-読めない}・起動 $( [ "$tstarted" -gt 0 ] && date -u -d "@$((tstarted / 1000))" +%Y-%m-%dT%H:%M:%SZ || echo ?)・GET / ${code:-答えない}"
  if [ "${#targv[@]}" = 3 ] && [ "${targv[0]}" = "$pkg/bin/andon" ] && [ "${targv[1]} ${targv[2]}" = "tray serve" ] && [ "$tstarted" -ge "$now_ms" ] && [ "$code" = 200 ]; then
    ok "bt-tray: ローカルの tray が当てたパッケージで、最後に当てた時刻より後に起動し、一覧の面が答える"
  else
    fail "bt-tray: 控えが無いか、控えの pid が当てたパッケージの serve でないか、当てる前から動いているか、一覧の面が 200 を返さない"
  fi
fi

# bt-generated: boot が書いたファイルが、控えの sha256 のまま在る（生成物が揃い、あとから書き換わっていない）
n=0 diff=0
while IFS=$'\t' read -r path sum; do
  n=$((n + 1))
  got=$(sha256sum "$path" 2>/dev/null | cut -d' ' -f1)
  [ "$got" = "$sum" ] || { echo "  | 控えと違う: $path"; diff=$((diff + 1)); }
done < <(jq -r 'to_entries[] | select(.value | type == "string" and test("^[0-9a-f]{64}$")) | [.key, .value] | @tsv' "$state/boot.json")
echo "-- bt-generated: 控えにあるファイル $n 個、控えと違うもの $diff 個"
[ "$n" -gt 0 ] && [ "$diff" = 0 ] && ok "bt-generated: boot が書いたファイル $n 個が控えのまま在る" \
  || fail "bt-generated: 控えが空か、控えと違うファイルがある"

# bt-codex-rules: boot が写した Codex の rules（~/.codex/rules/andon.rules）を Codex 自身の execpolicy で引く（モデルは呼ばない）。
# Claude Code が断る頭（settings の deny の gh pr merge・フックの pgrep -f・pkill -f）は forbidden で、-f の無い pgrep は当たらない。codex が無ければ note
rf=$HOME/.codex/rules/andon.rules
if ! command -v codex >/dev/null 2>&1; then
  echo "note bt-codex-rules: codex が無い。Codex の rules は確かめていない"
else
  bad=
  for c in "gh pr merge 1" "pgrep -f x" "pkill -f x" "env pkill --full x"; do
    # shellcheck disable=SC2086 # argv に割って渡す
    dec=$(codex execpolicy check --resolve-host-executables -r "$rf" $c 2>/dev/null | jq -r '.decision // "当たらない"' 2>/dev/null)
    echo "  | $c → ${dec:-読めない}"
    [ "$dec" = forbidden ] || bad="$bad [$c]"
  done
  dec=$(codex execpolicy check --resolve-host-executables -r "$rf" pgrep -x hc 2>/dev/null | jq -c .matchedRules 2>/dev/null)
  echo "  | pgrep -x hc → ${dec:-読めない}"
  [ "$dec" = "[]" ] || bad="$bad [pgrep -x hc が当たる]"
  if [ -z "$bad" ]; then ok "bt-codex-rules: Codex の rules が gh pr merge・pgrep -f・pkill -f を拒み、pgrep -x は通す"
  else fail "bt-codex-rules: Codex の rules が拒まないか、通すはずの形に当たる:$bad"; fi
fi

# bt-managed: managed settings が当てたパッケージの hook を指し、deny が当てたパッケージの settings.json と同じで、
# セルの根の .claude/rules/ を断る行を持ち、env がエラー報告の送信を止め、機能のフラグの取得は止めない（ADR-0069 決めたこと 7・ADR-0022）。どちらかが読めなければ落とす
bad=
jq -e --arg h "$pkg/hooks/" '[.hooks[][].hooks[]?.command] | length > 0 and all(startswith($h))' "$managed" >/dev/null 2>&1 || bad="$bad [hook が $pkg/hooks を指さない]"
jq -e -n --slurpfile m "$managed" --slurpfile p "$pkg/settings.json" '($p[0].permissions.deny | type) == "array" and $m[0].permissions.deny == $p[0].permissions.deny' >/dev/null 2>&1 \
  || bad="$bad [deny が $pkg/settings.json と違うか読めない]"
jq -e '.permissions.deny | index("Edit(//workspace/.claude/rules/**)") != null' "$managed" >/dev/null 2>&1 || bad="$bad [deny に根の .claude/rules/ を断る行が無い]"
# Claude Code のエラー報告を外へ送らない。env の DISABLE_ERROR_REPORTING が文字列の "1" でなければ落とす
jq -e '.env.DISABLE_ERROR_REPORTING == "1"' "$managed" >/dev/null 2>&1 || bad="$bad [env の DISABLE_ERROR_REPORTING が 1 でない]"
# 機能のフラグの取得を止める env（利用の統計を止める DISABLE_TELEMETRY を含む）があれば、Chief of Staff の advisor が黙って効かなくなるので落とす。読めなくても落とす
jq -e '(.env // {}) | [has("DISABLE_TELEMETRY", "DO_NOT_TRACK", "CLAUDE_CODE_DISABLE_NONESSENTIAL_TRAFFIC", "CLAUDE_CODE_DISABLE_FEATURE_FLAGS", "DISABLE_GROWTHBOOK")] | any | not' "$managed" >/dev/null 2>&1 \
  || bad="$bad [env が機能のフラグの取得を止める]"
echo "-- bt-managed: managed settings の deny $(jq '.permissions.deny | length' "$managed" 2>/dev/null || echo 読めない) 行、env $(jq -c '.env' "$managed" 2>/dev/null || echo 読めない)"
if [ -z "$bad" ]; then ok "bt-managed: managed settings の hook は全部 $pkg/hooks を指し、deny は当てたパッケージと同じで根の .claude/rules/ を断り、env がエラー報告を止めて機能のフラグは止めない"
else fail "bt-managed: managed settings が当てたパッケージと合わない:$bad"; fi

# bt-skills: パッケージの skill（<pkg>/skills/<名>/SKILL.md）ごとに、~/.agents/skills/andon-<名> の symlink がその置き場を指す。
# 余分な andon-* の symlink がパッケージの外を指していても落とす
kfails=$fails # ほかの細かい機能の失敗を bt-skills の判定に数えない（ok を出さずに黙ると、未確認の行に理由が添わない）
want=$(find "$pkg/skills" -mindepth 2 -maxdepth 2 -name SKILL.md -printf '%h\n' 2>/dev/null | sort)
echo "-- bt-skills: パッケージの skill $(grep -c . <<<"$want" || true) 本"
[ -n "$want" ] || fail "bt-skills: $pkg/skills に SKILL.md を持つ skill が無い"
while IFS= read -r dir; do
  [ -n "$dir" ] || continue
  l=$HOME/.agents/skills/andon-$(basename "$dir")
  t=$(readlink -f "$l" 2>/dev/null) || t=
  echo "  | $(basename "$l") → ${t:-無い}"
  [ -L "$l" ] && [ "$t" = "$(readlink -f "$dir")" ] || fail "bt-skills: $l が $dir を指す symlink でない"
done <<<"$want"
while IFS= read -r l; do
  [ -n "$l" ] || continue
  case "$(readlink -f "$l")" in "$(readlink -f "$pkg/skills")"/*) ;; *) fail "bt-skills: $l がパッケージの外（$(readlink "$l")）を指す" ;; esac
done < <(find "$HOME/.agents/skills" -maxdepth 1 -name 'andon-*' -type l 2>/dev/null)
[ "$fails" = "$kfails" ] && ok "bt-skills: パッケージの skill ごとに andon-<名> の symlink が置き場を指す"
[ "$fails" = 0 ]
