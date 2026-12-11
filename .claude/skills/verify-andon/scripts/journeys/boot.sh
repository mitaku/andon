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
# symlink か無いなら boot が、写しと種（aqua の herdr-core）のうち --version が新しいほうへ繋ぐ（同じ・無い・読めなければ種）。写しは消さない。
# 前半は、当てたパッケージの andon boot を一時の HOME で打って入力を作る（偽の種・偽の写し・偽の App の実ファイル。本物の HOME に触らない）。後半は今のセルの状態を読む
hfails=$fails
hver() { [ -f "$1" ] && [ -x "$1" ] || return 1; local o; o=$("$1" --version 2>/dev/null) || return 1; [[ "$o" =~ ([0123456789]+\.[0123456789]+\.[0123456789]+) ]] || return 1; echo "${BASH_REMATCH[1]}"; }
hfake() { # hfake <パス> <バージョン。broken なら --version が 1 で終わる>
  mkdir -p "$(dirname "$1")" || return 1
  if [ "$2" = broken ]; then printf '#!/bin/sh\nexit 1\n' >"$1"; else printf '#!/bin/sh\necho "hc %s"\n' "$2" >"$1"; fi
  chmod 755 "$1"
}
hbox=$(mktemp -d "${VERIFY_TMP:-${TMPDIR:-/tmp}}/bt-herdr-core.XXXXXX")
# hboot <名前> <前の ~/.local/bin/herdr-core: seed か app か brokenapp か stranded（前の boot が退けたまま落ちた App の実ファイル）か none> <写しのバージョン。- なら無い>: 一時の HOME で andon boot を打ち、繋ぎ先を出す
hboot() {
  local d=$hbox/$1 h=$hbox/$1/home
  mkdir -p "$h/.local/bin" "$d/path" "$d/ws" "$d/tools"
  hfake "$d/seed/herdr-core" 0.1.17
  printf '#!/bin/sh\necho %s\n' "$d/seed/herdr-core" >"$d/path/aqua" && chmod 755 "$d/path/aqua"
  ln -s "$pkg/bin/andon" "$d/path/andon"
  case $2 in seed) ln -s "$d/seed/herdr-core" "$h/.local/bin/herdr-core" ;; app) hfake "$h/.local/bin/herdr-core" 0.1.30 ;; brokenapp) hfake "$h/.local/bin/herdr-core" broken ;; stranded) hfake "$h/.local/bin/.herdr-core.old.1" 0.1.30 ;; esac
  [ "$3" = - ] || hfake "$h/.local/state/andon/herdr-core/herdr-core" "$3"
  env -i PATH="$d/path:/usr/bin:/bin" HOME="$h" CLAUDE_CONFIG_DIR="$h/.claude" ANDON_TOOLS="$d/tools" ANDON_HOME="$pkg" \
    ANDON_WORKSPACE="$d/ws" ANDON_MANAGED_SETTINGS="$d/managed-settings.json" "$pkg/bin/andon" boot >"$d/out" 2>&1
  echo "  | $1: 終了コード $?・$(grep -m1 -o 'herdr-core: 写し[^"]*' "$d/out" || echo 'どちらへ繋いだかの行が無い')"
}
hcheck() { # hcheck <名前> <want: copy か seed か app>
  local h=$hbox/$1/home core cp
  core=$h/.local/bin/herdr-core cp=$h/.local/state/andon/herdr-core/herdr-core
  case $2 in
    copy) [ "$(readlink "$core")" = "$cp" ] && [ "$(hver "$cp")" ] || fail "bt-herdr-core: $1 で写しへ繋がない（$(readlink "$core" || echo 実ファイルか無い)）" ;;
    seed) [ "$(readlink "$core")" = "$hbox/$1/seed/herdr-core" ] || fail "bt-herdr-core: $1 で種へ繋がない（$(readlink "$core" || echo 実ファイルか無い)）" ;;
    app) [ -f "$core" ] && [ ! -L "$core" ] && cmp -s "$core" "$cp" || fail "bt-herdr-core: $1 で App の実ファイルを残して写しへ同じ中身を置かない" ;;
  esac
}
if [ -x "$pkg/bin/andon" ]; then
  echo "-- bt-herdr-core: 一時の HOME で $pkg/bin/andon boot を打つ（種 0.1.17）"
  hboot newer seed 0.1.23; hcheck newer copy
  hboot older seed 0.1.9; hcheck older seed
  [ "$(hver "$hbox/older/home/.local/state/andon/herdr-core/herdr-core")" = 0.1.9 ] || fail "bt-herdr-core: 種へ繋ぐときに写しを消した"
  hboot same seed 0.1.17; hcheck same seed
  hboot none none -; hcheck none seed
  hboot brokencopy seed broken; hcheck brokencopy seed
  [ -f "$hbox/brokencopy/home/.local/state/andon/herdr-core/herdr-core" ] || fail "bt-herdr-core: 読めない写しを消した"
  hboot brokenapp brokenapp -; [ -e "$hbox/brokenapp/home/.local/state/andon/herdr-core/herdr-core" ] && fail "bt-herdr-core: --version が通らない App の実ファイルを写した"
  grep -q 'herdr-core を写せない' "$hbox/brokenapp/out" || fail "bt-herdr-core: --version が通らない App の実ファイルで、写せない理由を出さない"
  [ -f "$hbox/brokenapp/home/.local/bin/herdr-core" ] && [ ! -L "$hbox/brokenapp/home/.local/bin/herdr-core" ] || fail "bt-herdr-core: --version が通らない App の実ファイルを書き換えた"
  hboot app app -; hcheck app app
  hboot stranded stranded -; hcheck stranded app
  [ -e "$hbox/stranded/home/.local/bin/.herdr-core.old.1" ] && fail "bt-herdr-core: 前の boot が退けた名前が残った"
else
  fail "bt-herdr-core: $pkg/bin/andon が無い"
fi
rm -rf "$hbox"
hcore=$HOME/.local/bin/herdr-core
hcopy=$HOME/.local/state/andon/herdr-core/herdr-core
cv=$(hver "$hcopy") || cv=
if [ -L "$hcore" ]; then
  htarget=$(readlink "$hcore")
  hseed=$(aqua which herdr-core 2>/dev/null) || hseed=
  sv=$(hver "$hseed") || sv=
  hwant=$hseed
  if [ -n "$cv" ] && [ -n "$sv" ] && [ "$cv" != "$sv" ] && [ "$(printf '%s\n' "$sv" "$cv" | sort -V | tail -n1)" = "$cv" ]; then hwant=$hcopy; fi
  echo "-- bt-herdr-core: 今のセルは symlink → $htarget・写し ${cv:-無いか読めない}・種 ${sv:-読めない}（$hseed）"
  [ -n "$hseed" ] && [ "$htarget" = "$hwant" ] || fail "bt-herdr-core: 今のセルの herdr-core が $htarget を指す。写しと種の新しいほう（${hwant:-種が引けない}）でない"
elif [ -f "$hcore" ]; then
  hage=$(($(date +%s) - $(stat -c %Y "$hcore" 2>/dev/null || echo 0)))
  echo "-- bt-herdr-core: 今のセルは App が置いた実ファイル（$(hver "$hcore" || echo 読めない)・$hage 秒前に置いた）・写し ${cv:-無いか読めない}"
  if ! cmp -s "$hcore" "$hcopy"; then
    if [ "$hage" -lt 120 ]; then echo "note bt-herdr-core: App が 2 分以内に置いたので、見回りがまだ写していないことがある。1 分おいて打ち直す"
    else fail "bt-herdr-core: 今のセルの App が置いた herdr-core の写しが $hcopy に無いか、中身が違う"; fi
  fi
else
  fail "bt-herdr-core: 今のセルの $hcore が無い"
fi
[ "$fails" = "$hfails" ] && ok "bt-herdr-core: 一時の HOME の 8 つの場合で boot が写しと種の新しいほうへ繋ぎ、App の実ファイルを写し、今のセルも同じ形"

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

# bt-aqua-links: boot が jq と gh を ~/.local/bin から aqua which の本物へ張った（ADR-0079 決めたこと 3。aqua の proxy を通さない）。
# aqua が無い・~/.local/bin/<道具> が symlink でない実ファイルなら、boot は張らないので note。aqua which が実行できるファイルを答えないなら、
# boot は前の回のリンクを外すので、symlink が残れば落とし、無ければ note
afails=$fails anote=
if ! aq=$(command -v aqua 2>/dev/null); then
  anote=" aqua が無い"
else
  for t in jq gh; do
    l=$HOME/.local/bin/$t
    w=$("$aq" which "$t" 2>/dev/null) || w=
    to=$(readlink "$l" 2>/dev/null) || to=
    echo "  | $t: ${to:-リンクが無い}（aqua which ${w:-答えない}）"
    if [ -z "$w" ] || [ ! -f "$w" ] || [ ! -x "$w" ]; then
      # boot は張らずに前の回のリンクを外す（aqua の proxy に任せる）。symlink が残っていれば落とす
      if [ -L "$l" ]; then fail "bt-aqua-links: $t は aqua which が実行できるファイルを答えないのに、リンクが残る（$to）"
      else anote="$anote $t は aqua which の答えが実行できるファイルでない。"; fi
    elif [ -e "$l" ] && [ ! -L "$l" ]; then anote="$anote $t は $l が symlink でない実ファイル。"
    elif [ ! -L "$l" ]; then fail "bt-aqua-links: $t のリンクが無い（aqua which は $w と答える）"
    elif [ "$to" != "$w" ]; then fail "bt-aqua-links: $t のリンクの先が aqua which の答えと違う（$to / $w）"
    fi
  done
fi
if [ -n "$anote" ]; then echo "note bt-aqua-links: 確かめていない道具がある:$anote"
elif [ "$fails" = "$afails" ]; then ok "bt-aqua-links: jq と gh の ~/.local/bin のリンクが aqua which の答えを指す"
fi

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
