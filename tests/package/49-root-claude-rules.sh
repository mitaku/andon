# tests/package/49-root-claude-rules.sh — tests/package.sh が名前の順に source する節。単独では走らない（pass・fail・tmp は入口が置く）。
#  49. セルの根の .claude/rules/ に置いた文は .worktrees の下の担当とレビュアーにも届くので、package/settings.json の deny が
#      Edit(//workspace/.claude/rules/**) で塞ぐ。根の .claude/skills/ と .claude/agents/ はセル専用の置き場で、
#      Chief of Staff とオーナーが書くので、どの deny の行も塞がない（ADR-0069 決めたこと 7・受け入れ条件 7）。
#      行を消した写しと、根の skills を塞ぐ書き方（丸ごと・末尾の /・/**/・?・[…]・相対・裸の Edit）の行を足した写しで落ち、
#      skills を塞がない似た行では落ちないことも確かめる。
# === 49. 根の .claude/rules/ を deny で塞ぎ、skills と agents は塞がない ===
# root_rules_hits <settings> <path>… — パスごとに、塞ぐ deny の Edit の行を「<path>\t<行>」で出す。
# Edit(//<path>) は gitignore の形で読む: ** は / をまたぎ、/**/ は 0 段にも当たり、* と ? は / をまたがず、[…] は字の組、
# 末尾の / はフォルダを指し、当たったフォルダは中身も塞ぐ。// で始まらない Edit の行（cwd からの相対・裸の Edit）は、
# 何を塞ぐかを cwd によらず決められないので、どのパスも塞ぐと見る
root_rules_hits() {
  python3 - "$@" <<'PY'
import json, re, sys
def rx(p):
    p = p.rstrip("/")
    out, i = "", 0
    while i < len(p):
        if p.startswith("/**/", i): out += "(?:/.*)?/"; i += 4
        elif p.startswith("/**", i) and i + 3 == len(p): out += "(?:/.*)?"; i += 3
        elif p.startswith("**", i): out += ".*"; i += 2
        elif p[i] == "*": out += "[^/]*"; i += 1
        elif p[i] == "?": out += "[^/]"; i += 1
        elif p[i] == "[" and "]" in p[i + 2:]:
            j = p.index("]", i + 2); body = p[i + 1:j]
            if body[0] in "!^": body = "^" + body[1:]
            out += "[" + body.replace("\\", "\\\\") + "]"; i = j + 1
        else: out += re.escape(p[i]); i += 1
    return re.compile(out + "(?:/.*)?")
deny = json.load(open(sys.argv[1]))["permissions"]["deny"]
for path in sys.argv[2:]:
    for r in deny:
        if not r.startswith("Edit"): continue
        if not r.startswith("Edit(//") or not r.endswith(")") or rx(r[6:-1]).fullmatch(path):
            print(path + "\t" + r)
PY
}
root_rules_miss() {
  local m='' hits f
  hits=$(root_rules_hits "$1" /workspace/.claude/rules/x.md /workspace/.claude/rules/a/b.md \
    /workspace/.claude/skills/x/SKILL.md /workspace/.claude/agents/x.md /workspace/projects/p/.claude/x.md) || { echo " [$1 が読めない]"; return; }
  jq -e '.permissions.deny | index("Edit(//workspace/.claude/rules/**)")' "$1" >/dev/null || m="$m [deny に Edit(//workspace/.claude/rules/**) が無い]"
  for f in /workspace/.claude/rules/x.md /workspace/.claude/rules/a/b.md; do
    grep -qF "$f	" <<<"$hits" || m="$m [$f を塞ぐ行が無い]"
  done
  for f in /workspace/.claude/skills/x/SKILL.md /workspace/.claude/agents/x.md /workspace/projects/p/.claude/x.md; do
    if grep -qF "$f	" <<<"$hits"; then m="$m [$f を塞ぐ: $(grep -F "$f	" <<<"$hits" | cut -f2 | tr '\n' ' ')]"; fi
  done
  echo "$m"
}
miss=$(root_rules_miss package/settings.json)
[ -z "$miss" ] && pass "settings は根の /workspace/.claude/rules/ の書き込みを deny し、根の .claude/skills・.claude/agents と projects の .claude は塞がない" \
  || fail "根の .claude の deny:$miss"
# 検査が当たる場合があること: rules の行を消した写し・根の skills を塞ぐ行を足した写しで落ち、塞がない似た行を足した写しでは落ちない
jq '.permissions.deny -= ["Edit(//workspace/.claude/rules/**)"]' package/settings.json >"$tmp/root-rules-del.json"
[ "$(jq '.permissions.deny | length' "$tmp/root-rules-del.json")" -lt "$(jq '.permissions.deny | length' package/settings.json)" ] || fail "49 の写し（rules の行を消す）が作れていない"
grep -qF '[deny に Edit(//workspace/.claude/rules/**) が無い]' <<<"$(root_rules_miss "$tmp/root-rules-del.json")" \
  && pass "49 は rules の deny の行を消した写しで落ちる" || fail "49 が rules の deny の行を消した写しを通す"
for wide in 'Edit(//workspace/.claude/**)' 'Edit(//workspace/.claude)' 'Edit(//workspace/.claude/)' 'Edit(//workspace/.claude/skills/)' \
  'Edit(//workspace/*/skills/**)' 'Edit(//workspace/**/.claude/skills/**)' 'Edit(//workspace/.claude/skill?/**)' \
  'Edit(//workspace/.claude/[as]*/**)' 'Edit(//workspace/.claude/[!r]*/**)' 'Edit(//workspace/**)' 'Edit(.claude/**)' 'Edit'; do
  jq --arg r "$wide" '.permissions.deny += [$r]' package/settings.json >"$tmp/root-rules-wide.json"
  grep -qF "[/workspace/.claude/skills/x/SKILL.md を塞ぐ: $wide " <<<"$(root_rules_miss "$tmp/root-rules-wide.json")" \
    && pass "49 は根の skills を塞ぐ行 $wide を足した写しで落ちる" || fail "49 が根の skills を塞ぐ行 $wide を足した写しを通す"
done
for near in 'Edit(//workspace/.claude/skill)' 'Edit(//workspace/.claude/skillsx/**)' 'Edit(//workspace/.claude/[!sa]*/**)' 'Edit(//workspace/x/**/.claude/skills/**)'; do
  jq --arg r "$near" '.permissions.deny += [$r]' package/settings.json >"$tmp/root-rules-near.json"
  [ -z "$(root_rules_miss "$tmp/root-rules-near.json")" ] \
    && pass "49 は根の skills を塞がない行 $near を足した写しを通す" || fail "49 が根の skills を塞がない行 $near を足した写しで落ちる: $(root_rules_miss "$tmp/root-rules-near.json")"
done
