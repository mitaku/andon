# tests/package/49-root-claude-rules.sh — tests/package.sh が名前の順に source する節。単独では走らない（pass・fail・tmp は入口が置く）。
#  49. セルの根の .claude/rules/ に置いた文は .worktrees の下の担当とレビュアーにも届くので、package/settings.json の deny が
#      Edit(//workspace/.claude/rules/**) で塞ぐ。根の .claude/skills/ と .claude/agents/ はセル専用の置き場で、
#      Chief of Staff とオーナーが書くので、どの deny の行も塞がない（ADR-0069 決めたこと 7・受け入れ条件 7）。
#      行を消した写しと、根の .claude/ を丸ごと塞ぐ行を足した写しで落ちることも確かめる。
# === 49. 根の .claude/rules/ を deny で塞ぎ、skills と agents は塞がない ===
# Edit(//<path>) の規則を gitignore の形（** は / をまたぐ・* はまたがない・名指したフォルダは中身も）で読み、
# パスかその親のどれかに当たれば塞ぐと見る
root_rules_hits() {
  local path=$1 settings=$2 rule pat re p
  while IFS= read -r rule; do
    pat=${rule#Edit(/}; pat=${pat%)}
    re=$(sed -e 's/[.[\^$+?(){}|]/\\&/g' -e 's/\*\*/\x01/g' -e 's/\*/[^\/]*/g' -e 's/\x01/.*/g' <<<"$pat")
    p=$path
    while [ -n "$p" ] && [ "$p" != / ]; do
      if [[ "$p" =~ ^${re}/?$ ]]; then echo "$rule"; break; fi
      p=${p%/*}
    done
  done < <(jq -r '.permissions.deny[] | select(startswith("Edit(//"))' "$settings")
}
root_rules_miss() {
  local m='' f
  jq -e '.permissions.deny | index("Edit(//workspace/.claude/rules/**)")' "$1" >/dev/null || m="$m [deny に Edit(//workspace/.claude/rules/**) が無い]"
  for f in /workspace/.claude/rules/x.md /workspace/.claude/rules/a/b.md; do
    [ -n "$(root_rules_hits "$f" "$1")" ] || m="$m [$f を塞ぐ行が無い]"
  done
  for f in /workspace/.claude/skills/x/SKILL.md /workspace/.claude/agents/x.md /workspace/projects/p/.claude/x.md; do
    [ -z "$(root_rules_hits "$f" "$1")" ] || m="$m [$f を塞ぐ: $(root_rules_hits "$f" "$1" | tr '\n' ' ')]"
  done
  echo "$m"
}
miss=$(root_rules_miss package/settings.json)
[ -z "$miss" ] && pass "settings は根の /workspace/.claude/rules/ の書き込みを deny し、根の .claude/skills・.claude/agents と projects の .claude は塞がない" \
  || fail "根の .claude の deny:$miss"
# 検査が当たる場合があること: rules の行を消した写し・根の .claude を丸ごと塞ぐ行を足した写しで落ちる
jq '.permissions.deny -= ["Edit(//workspace/.claude/rules/**)"]' package/settings.json >"$tmp/root-rules-del.json"
[ "$(jq '.permissions.deny | length' "$tmp/root-rules-del.json")" -lt "$(jq '.permissions.deny | length' package/settings.json)" ] || fail "49 の写し（rules の行を消す）が作れていない"
grep -qF '[deny に Edit(//workspace/.claude/rules/**) が無い]' <<<"$(root_rules_miss "$tmp/root-rules-del.json")" \
  && pass "49 は rules の deny の行を消した写しで落ちる" || fail "49 が rules の deny の行を消した写しを通す"
for wide in 'Edit(//workspace/.claude/**)' 'Edit(//workspace/.claude)' 'Edit(//workspace/*/skills/**)'; do
  jq --arg r "$wide" '.permissions.deny += [$r]' package/settings.json >"$tmp/root-rules-wide.json"
  grep -qF "[/workspace/.claude/skills/x/SKILL.md を塞ぐ: $wide" <<<"$(root_rules_miss "$tmp/root-rules-wide.json")" \
    && pass "49 は根の skills を塞ぐ行 $wide を足した写しで落ちる" || fail "49 が根の skills を塞ぐ行 $wide を足した写しを通す"
done
