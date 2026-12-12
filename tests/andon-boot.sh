#!/usr/bin/env bash
# tests/andon-boot.sh — andon boot を偽の HOME・偽のセル・偽のパッケージで2回打つ。
# 生成（managed settings・プロファイル・CLAUDE.md の3行・~/.agents/skills の symlink・同梱の skill の symlink・信頼）と
# 外の skill（偽の gh で gh skill install／置き場ごとに --dir と一覧の名前を渡した update --all）が揃い、2回目で何も変わらないこと。
# PATH には andon の置き場と偽の gh だけを置く（hc・portless・sshd を起動しない。本物の HOME と /workspace・/opt/andon-tools に触らない）。
set -u
tmp=$(mktemp -d)
trap 'rm -rf "$tmp"' EXIT
. "$(dirname "$0")/lib/andon.sh"

fails=0
pass() { echo "ok   $1"; }
fail() { echo "FAIL $1" >&2; fails=$((fails + 1)); }

pkg=$tmp/opt/andon ws=$tmp/workspace home=$tmp/home managed=$tmp/etc/claude-code/managed-settings.json
mkdir -p "$pkg/templates" "$pkg/skills/worker" "$ws/templates.local" "$home" "$tmp/path"
echo '{"permissions":{"deny":["Bash(gh pr merge:*)"]}}' >"$pkg/settings.json"
cp "$(dirname "$0")/../package/codex.rules" "$pkg/codex.rules"
printf -- '---\nname: claude\n---\nパッケージ\n' >"$pkg/templates/claude.md"
for p in codex codex-review; do
  cp "$(dirname "$0")/../package/templates/$p.md" "$pkg/templates/$p.md"
done
printf -- '---\nname: claude\n---\nセル\n' >"$ws/templates.local/claude.md"
echo worker >"$pkg/skills/worker/SKILL.md"
echo '# 環境' >"$pkg/environment.md"
echo '用語集は `/opt/andon/skills/glossary/SKILL.md`' >"$pkg/writing.md"
echo '# 案件' >"$ws/AGENTS.local.md"
mkdir -p "$home/.claude/skills"
ln -s "$pkg/skills/worker" "$home/.claude/skills/andon-worker" # 前の置き場（外れること）
ln -s "$tmp/mine" "$home/.claude/skills/mine"                   # 利用者の skill（残ること）
mkdir -p "$home/.agents/skills"
ln -s "$tmp/mine" "$home/.agents/skills/andon-mine"             # 利用者が andon- の名前で置いた skill（残ること）
mkdir -p "$ws/.ghq/github.com/example/sample-site/.git" "$ws/.ghq/github.com/example/unlisted/.git" "$ws/projects/demo/kanban"
printf 'version: 3\nrepos:\n  - github.com/example/sample-site\n' >"$ws/projects/demo/kanban/config.yaml" # kanban に載った repo だけが信頼の根
cp "$andon" "$tmp/path/andon"
# 同梱の skill（ADR-0018 決めたこと 5）: 備品の置き場の実体と、boot が前に張った古いリンク（外れること）
tools=$tmp/opt/andon-tools bundled=$tmp/opt/andon-tools/lib/node_modules/playwright/node_modules/playwright-core/lib/tools/skills/playwright-cli
mkdir -p "$bundled" && echo playwright-cli >"$bundled/SKILL.md"
ln -s "$tools/lib/gone" "$home/.agents/skills/gone-tool"
# 外の skill: 偽の gh（ログイン済み。呼ばれた引数を控え、skill install で置き場にディレクトリを作る）とセルの一覧
cat >"$tmp/path/gh" <<EOF
#!/bin/sh
echo "\$*" >>"$tmp/gh-calls"
if [ "\$1 \$2" = "skill install" ]; then
  case "\$6" in claude-code) d="\$CLAUDE_CONFIG_DIR/skills" ;; codex) d="\$HOME/.agents/skills" ;; *) exit 2 ;; esac
  PATH=/usr/bin:/bin mkdir -p "\$d/\$4"
  printf -- '---\nmetadata:\n    github-repo: https://github.com/%s\n---\n' "\$3" >"\$d/\$4/SKILL.md"
fi
exit 0
EOF
chmod +x "$tmp/path/gh"
mkdir -p "$ws/local" && printf '# 注\nexample/skills alpha\n' >"$ws/local/gh-skills.txt"

boot() {
  env -i PATH="$tmp/path" HOME="$home" CLAUDE_CONFIG_DIR="$home/.claude" ANDON_TOOLS="$tools" \
    ANDON_HOME="$pkg" ANDON_WORKSPACE="$ws" ANDON_MANAGED_SETTINGS="$managed" GHQ_ROOT="$ws/.ghq" \
    andon boot >"$tmp/out" 2>"$tmp/err"
}
snap() { (cd "$tmp" && find etc home -printf '%y %p %l %m %T@\n' | sort && find etc home -type f -exec cat {} +); }

boot; r=$?
[ "$r" = 0 ] && grep -q 'ready' "$tmp/out" && [ ! -s "$tmp/err" ] && pass "andon boot は rc 0 で ready" || fail "boot: rc=$r $(cat "$tmp/out" "$tmp/err")"
grep -q 'gh pr merge' "$managed" && pass "managed settings を生成する" || fail "managed settings: $(cat "$managed" 2>&1)"
grep -q 'セル' "$home/.config/herdr-core/templates/claude.md" && pass "プロファイルを生成する（セルの templates.local が勝つ）" || fail "プロファイル"
[ "$(cat "$home/.claude/CLAUDE.md")" = "@$pkg/environment.md
@$pkg/writing.md
@$ws/AGENTS.local.md" ] && pass "CLAUDE.md は3行" || fail "CLAUDE.md: $(cat "$home/.claude/CLAUDE.md")"
[ "$(cat "$home/.codex/AGENTS.md")" = "$(printf '# 環境\n\n用語集は `%s/skills/glossary/SKILL.md`\n\n# 案件' "$pkg")" ] \
  && pass "Codex の AGENTS.md は3本の連結（writing.md の /opt/andon を ANDON_HOME に置き換える）" || fail "Codex の AGENTS.md: $(cat "$home/.codex/AGENTS.md")"
[ "$(readlink "$home/.agents/skills/andon-worker")" = "$pkg/skills/worker" ] && pass "skill の symlink（~/.agents/skills）" || fail "skill"
[ ! -L "$home/.claude/skills/andon-worker" ] && [ -L "$home/.claude/skills/mine" ] && [ "$(readlink "$home/.agents/skills/andon-mine")" = "$tmp/mine" ] && pass "boot が張った andon-* だけ外す" || fail "~/.claude/skills: $(ls -l "$home/.claude/skills")"
[ "$(readlink "$home/.agents/skills/playwright-cli")" = "$bundled" ] && [ "$(readlink "$home/.claude/skills/playwright-cli")" = "$bundled" ] \
  && [ ! -L "$home/.agents/skills/gone-tool" ] && pass "同梱の skill の symlink（<claude>/skills と ~/.agents/skills。備品の置き場を指す古いリンクは外す）" \
  || fail "同梱の skill: $(ls -l "$home/.agents/skills" "$home/.claude/skills")"
[ -d "$home/.claude/skills/alpha" ] && [ -d "$home/.agents/skills/alpha" ] && grep -qxF "skill update --all --dir $home/.claude/skills alpha" "$tmp/gh-calls" \
  && grep -qxF "skill update --all --dir $home/.agents/skills alpha" "$tmp/gh-calls" \
  && pass "外の skill を gh skill install（エージェントごと）で入れ、置き場ごとに --dir と一覧の名前だけを渡して update --all を打つ（一覧の外の mine は渡さない）" || fail "外の skill: $(cat "$tmp/gh-calls")"
grep -qF "\`$pkg/skills/worker/SKILL.md\`" "$home/.config/herdr-core/templates/codex.md" && pass "プロファイルの /opt/andon を ANDON_HOME に置き換える" || fail "置換: $(cat "$home/.config/herdr-core/templates/codex.md")"
# 配布した起動・再開の引数は、信頼した repo の .codex/config.toml より強い層で記憶を止める（ADR-0020 決めたこと 7）。
for p in codex codex-review codex-resume codex-review-resume; do
  value=$(sed -n 's/^command: //p' "$home/.config/herdr-core/templates/$p.md")
  for key in features.memories memories.generate_memories memories.use_memories analytics.enabled; do
    case " $value " in
      *" -c $key=false "*) pass "生成した $p が $key を無効化する" ;;
      *) fail "生成した $p に -c $key=false が無い" ;;
    esac
  done
done
# Codex の承認・sandbox の既定は config.toml の先頭の塊（最初の空行まで）。信頼の表はその後ろに続く
grep -qxF 'features = { memories = false }' "$home/.codex/config.toml" && grep -qxF 'memories = { generate_memories = false, use_memories = false }' "$home/.codex/config.toml" && grep -qxF 'analytics = { enabled = false }' "$home/.codex/config.toml" && [ "$(sed -n '5,6p' "$home/.codex/config.toml")" = 'approval_policy = "never"
sandbox_mode = "danger-full-access"' ] && cmp -s "$pkg/codex.rules" "$home/.codex/rules/andon.rules" \
  && pass "Codex の承認・sandbox の既定と rules を置く" || fail "Codex の既定: $(cat "$home/.codex/config.toml")"
repo=$ws/.ghq/github.com/example/sample-site
jq -e --arg w "$ws" --arg r "$repo" '.projects[$w].hasTrustDialogAccepted == true and .projects[$r].hasTrustDialogAccepted == true and (.projects | length) == 2' "$home/.claude/.claude.json" >/dev/null \
  && [ "$(sed '1,/^$/d' "$home/.codex/config.toml")" = "[projects.\"$ws\"]
trust_level = \"trusted\"

[projects.\"$repo\"]
trust_level = \"trusted\"" ] && pass "セルの repo と ghq の repo を Claude Code・Codex で信頼済みにする" || fail "信頼: $(cat "$home/.claude/.claude.json" "$home/.codex/config.toml" 2>&1)"

snap >"$tmp/snap1"
boot; r=$?
snap >"$tmp/snap2"
[ "$r" = 0 ] && cmp -s "$tmp/snap1" "$tmp/snap2" && pass "2回打っても同じ（冪等）" || fail "2回目: rc=$r $(diff "$tmp/snap1" "$tmp/snap2")"
grep -qE '生成:|リンク:|外した:|信頼を足した|入れた:' "$tmp/out" && fail "2回目に書いた: $(cat "$tmp/out")" || pass "2回目は何も書かない"
[ "$(grep -c '^skill install' "$tmp/gh-calls")" = 2 ] && [ "$(grep -c '^skill update --all --dir .* alpha$' "$tmp/gh-calls")" = 4 ] \
  && pass "2回目は入っている skill を入れ直さず update --all だけ" || fail "gh の呼び出し: $(cat "$tmp/gh-calls")"

# 2本同時に打てば後の方は boot.lock を待つ（dispatcher.md §7.2 #13・#14）
lock=$home/.local/state/andon/boot.lock
exec 9>"$lock"; flock 9
boot & bg=$!
sleep 1
kill -0 "$bg" 2>/dev/null && ! grep -q ready "$tmp/out" && waited=1 || waited=0
flock -u 9; exec 9>&-
wait "$bg"; r=$?
[ "$waited" = 1 ] && [ "$r" = 0 ] && grep -q ready "$tmp/out" && pass "boot.lock を持たれている間は待ち、外れたら済ませる" || fail "boot.lock: waited=$waited rc=$r $(cat "$tmp/out" "$tmp/err")"

"$andon" boot --extra >/dev/null 2>"$tmp/err"; r=$?
[ "$r" = 2 ] && grep -q '^usage: andon boot' "$tmp/err" && pass "引数を取らない（usage で rc 2）" || fail "boot --extra: rc=$r"
# boot は子の葉を持たないので、2語目も引数として usage で断る
"$andon" boot extra >/dev/null 2>"$tmp/err"; r=$?
[ "$r" = 2 ] && grep -q '^usage: andon boot' "$tmp/err" && pass "2語目も引数として usage で rc 2" || fail "boot extra: rc=$r $(cat "$tmp/err")"

mkdir -p "$tmp/sp ace" && cp -r "$pkg" "$tmp/sp ace/"
env -i PATH="$tmp/path" HOME="$home" CLAUDE_CONFIG_DIR="$home/.claude" \
  ANDON_HOME="$tmp/sp ace/andon" ANDON_WORKSPACE="$ws" ANDON_MANAGED_SETTINGS="$managed" \
  andon boot >"$tmp/out" 2>"$tmp/err"; r=$?
[ "$r" = 1 ] && grep -q 'command で割れる' "$tmp/err" && grep -qF "\`$pkg/skills/worker/SKILL.md\`" "$home/.config/herdr-core/templates/codex.md" \
  && pass "空白を含む ANDON_HOME は置換せず rc 1（プロファイルを残す）" || fail "空白: rc=$r $(cat "$tmp/err")"

[ "$fails" = 0 ] && echo "all passed" || { echo "$fails failed" >&2; exit 1; }
