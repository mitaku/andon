# tests/package/04-gate-settings.sh — tests/package.sh が名前の順に source する節。単独では走らない（pass・fail・fm・tmp は入口が置き、前の節が置いた変数も使う）。
#   4. gate.json が schema/gate.schema.json の条件表に合う。settings.json が JSON で、statusLine が package の statusline を指す。全フックの command が package に在るファイルだけを指す。
#      package/hooks/ の全部のフックの最初の実行行が「andon が無ければ通す」の行（ADR-0034 受け入れ条件 3）。
#      Codex の rules（package/codex.rules）の forbidden が、settings の deny（コマンドの頭で引く線）とフック（package/hooks/pre-tool-use）の断る頭と同じ。
#      settings の deny がオーナーのファイル（ADR-0005 決めたこと 4 の (c)。ADR-0005 決めたこと 6）の書き換えを Edit(//workspace/…) で拒む。
#      settings の deny が force-with-lease で main に当たる形を断り、自分の branch への形は allow のまま（当たる・当たらないの例）。
#  12. auto memory（ADR-0020 受け入れ条件 2・6。4 と 6 の節の中）: settings が入れる向き・環境メモの書き方・chief-of-staff の規約9・トリアージ・wiki の手引き。
# === 4. gate.json・settings.json ===
if "$andon" schema check gate package/gate.json >"$tmp/why" 2>&1; then
  pass "package/gate.json は gate.schema.json に合う"
else fail "package/gate.json: $(head -1 "$tmp/why")"; fi
jq -e 'has("repos") | not' package/gate.json >/dev/null && pass "package/gate.json に repos が無い（セルの gate.local.json へ）" || fail "package/gate.json に repos がある"
# ラインの変更はレベル C。語の決まりの正の writing.md も入る（ADR-0013 決めたこと 15）。Andon を開発するセルで B に下げるのは
# セルの条件表の上書きで、パッケージの既定は変えない（ADR-0039 決めたこと 10・ADR-0041 決めたこと 11）
for p in package/skills/ package/templates/ package/gate.json package/settings.json package/codex.rules package/agy-settings.json package/writing.md; do
  jq -e --arg p "${p%/}" '.tier_c_paths | map(rtrimstr("/**")) | index($p)' package/gate.json >/dev/null \
    && pass "ラインの変更 $p はレベル C" || fail "$p が tier_c_paths に無い"
done
# オーナーだけが書くファイル（author 照合の対象）は、PR に入ればレベル C（contract.md §11・§7）
for p in 'projects/*/project.json' gate.local.json andon.toml '**/AGENTS.local.md' '**/AGENTS.worker.md'; do
  jq -e --arg p "$p" '.tier_c_paths | index($p)' package/gate.json >/dev/null \
    && pass "オーナーのファイル $p はレベル C" || fail "$p が tier_c_paths に無い"
done
if jq -e . package/settings.json >/dev/null 2>&1; then pass "package/settings.json は JSON"; else fail "package/settings.json が JSON でない"; fi
jq -e '.permissions.deny | index("Bash(gh pr merge:*)")' package/settings.json >/dev/null && pass "settings は gh pr merge を deny" || fail "settings の deny に gh pr merge が無い"
# PR の会話欄に書く頭も断る（ADR-0058 決めたこと 4・受け入れ条件 1）。rules の一覧が deny と同じことは下の突き合わせが見る
for h in "gh pr comment" "gh pr review"; do
  jq -e --arg r "Bash($h:*)" '.permissions.deny | index($r)' package/settings.json >/dev/null \
    && pass "settings は $h を deny（PR の会話欄に書かない。ADR-0058）" || fail "settings の deny に $h が無い（ADR-0058）"
done
# commit と PR の帰属を消すのは attribution（includeCoAuthoredBy は v2.0.62 から非推奨。false は v2.1.281 から。A-0204）
jq -e '.attribution == false and (has("includeCoAuthoredBy") | not)' package/settings.json >/dev/null \
  && pass "settings は attribution: false で帰属を消す（includeCoAuthoredBy を使わない）" || fail "settings の帰属の消し方が attribution: false でない"
# ENABLE_TOOL_SEARCH は managed settings の env の1か所（Claude Code の起動のしかたによらず届く。A-0204）
jq -e '.env.ENABLE_TOOL_SEARCH == "auto"' package/settings.json >/dev/null && ! grep -q ENABLE_TOOL_SEARCH image/Dockerfile image/sshd_config.d/andon.conf \
  && pass "ENABLE_TOOL_SEARCH は settings の env だけに置く" || fail "ENABLE_TOOL_SEARCH が settings の env に無いか、image の ENV・sshd の SetEnv に残る"
# Claude Code のエラー報告を外へ送らない。managed settings の env に置くと、起動のしかたによらず届く。
# 値は文字列の "1"。数の 1 や "true" は Claude Code の文書の書き方でないので通さない
jq -e '.env.DISABLE_ERROR_REPORTING == "1"' package/settings.json >/dev/null \
  && pass "settings の env が DISABLE_ERROR_REPORTING=1 で Claude Code のエラー報告を止める" || fail "settings の env に DISABLE_ERROR_REPORTING が \"1\" で無い（Claude Code がエラー報告を送る既定のまま）"
# 機能のフラグの取得を止める env は置かない。止めると Chief of Staff の advisor（ADR-0022）が黙って効かなくなる（Claude Code の文書の advisor の Requirements）。
# 利用の統計を止める DISABLE_TELEMETRY も取得を止めるので、ここに入る。DISABLE_GROWTHBOOK は CLAUDE_CODE_DISABLE_FEATURE_FLAGS の旧名で、今も効く。
# 値によらず、名前があれば落とす（docs/decisions/2026-12-08-claude-code-error-reporting-off.md）
flag_vars=(DISABLE_TELEMETRY DO_NOT_TRACK CLAUDE_CODE_DISABLE_NONESSENTIAL_TRAFFIC CLAUDE_CODE_DISABLE_FEATURE_FLAGS DISABLE_GROWTHBOOK)
flag_off='(.env // {}) as $e | $ARGS.positional | any(. as $v | $e | has($v))'
# 役の端末に env を渡すほかの置き場: image の ENV・sshd の SetEnv・compose の environment・プロファイルの起動の行・andon otel env の出力
flag_files=(image/Dockerfile image/sshd_config.d/andon.conf package/compose.yaml package/templates/*.md internal/otel/env.go)
flag_re="(^|[^A-Za-z0-9_])($(IFS='|'; echo "${flag_vars[*]}"))([^A-Za-z0-9_]|\$)"
for v in "${flag_vars[@]}"; do
  jq --arg v "$v" '.env[$v] = "0"' package/settings.json >"$tmp/flag-off.json"
  jq -e "$flag_off" "$tmp/flag-off.json" --args "${flag_vars[@]}" >/dev/null \
    && pass "自己確認: env に $v を足した settings の写しを、機能のフラグを止める形と見分ける" || fail "自己確認: env に $v を足した settings の写しを見分けない（下の検査が何も見ない）"
  { cat image/Dockerfile; echo "ENV $v=1"; } >"$tmp/flag-off.Dockerfile"
  grep -qE "$flag_re" "$tmp/flag-off.Dockerfile" \
    && pass "自己確認: ENV $v=1 を足した Dockerfile の写しに当たる" || fail "自己確認: ENV $v=1 を足した Dockerfile の写しに当たらない（下の検査が何も見ない）"
done
jq -e "$flag_off | not" package/settings.json --args "${flag_vars[@]}" >/dev/null \
  && pass "settings の env が機能のフラグの取得を止めない（advisor が効く。ADR-0022）" || fail "settings の env が機能のフラグの取得を止める（DISABLE_TELEMETRY など。Chief of Staff の advisor が効かなくなる）"
# grep は当たれば 0、当たらなければ 1、置き場が無いか読めなければ 2。2 を「当たらない」と読まない
flag_rc=0; hits=$(grep -nE "$flag_re" "${flag_files[@]}" 2>&1) || flag_rc=$?
case $flag_rc in
  1) pass "image の ENV・sshd の SetEnv・compose・プロファイル・andon otel env が機能のフラグの取得を止める env を渡さない" ;;
  0) fail "役の端末に env を渡す置き場が機能のフラグの取得を止める（Chief of Staff の advisor が効かなくなる）: $hits" ;;
  *) fail "機能のフラグを止める env を探す置き場を読めない（${flag_files[*]}）: $hits" ;;
esac
# ADR-0020 受け入れ条件 2（ADR-0020 決めたこと 1・2・9）: auto memory を入れ、置き場は /workspace/memory。env で止めない。
# 置き場の .md は Claude Code が自分で書き込みを許すので、allow に足さない（A-0144 の実測 (c)）
jq -e '.autoMemoryEnabled == true and .autoMemoryDirectory == "/workspace/memory" and ((.env // {}) | has("CLAUDE_CODE_DISABLE_AUTO_MEMORY") | not)' package/settings.json >/dev/null \
  && ! jq -r '.permissions.allow[]' package/settings.json | grep -q '/workspace/memory' \
  && pass "settings が auto memory を入れ、置き場は /workspace/memory（env で止めない・allow に足さない。ADR-0020）" || fail "settings の auto memory が ADR-0020 の形でない"
# Codex の rules（package/codex.rules）の forbidden は、Claude Code が断るコマンドの頭と同じ一覧。Claude Code が断る頭は2か所にある:
# settings の deny のうちコマンドの頭で引く線（Bash(<語…>:*)）と、PreToolUse のフック（package/hooks/pre-tool-use）が断るコマンド（cmds）の -f・--full。
# それ以外の deny（Bash(git diff *--output*) など）は allow の穴を塞ぐもので、allow の無い Codex（承認は never）には要らない。
# その印として、頭の線でない deny は allow のどれかと同じコマンドで始まること（新しい種類の deny を足したら、ここで止まって決める）
deny_heads=$(jq -r '.permissions.deny[] | select(test("^Bash\\([^*]*:\\*\\)$")) | sub("^Bash\\("; "") | sub(":\\*\\)$"; "")' package/settings.json | sort)
hook_cmds=$(sed -n "s/^cmds='\([a-z|]*\)'\$/\1/p" package/hooks/pre-tool-use | tr '|' ' ')
# フックは -f を含むどの束ね方も断るが、rules は token の一致なので、よく使う形（-f・--full と、-f にもう1文字を束ねた形）を頭にする
hook_opts="-f --full -af -fa -fl -lf -fc -cf -fx -xf -fn -nf -fo -of"
# -f の前に引数を取らない option を1つ置く形（pkill -9 -f・pgrep -c -f）も頭にする。引数を取る option（-s KILL・-u <名前>）を置く形は拒めない
hook_pre="-1 -2 -3 -9 -15 -HUP -INT -QUIT -KILL -TERM -USR1 -USR2 -SIGHUP -SIGINT -SIGKILL -SIGTERM -a -c -e -i -l -n -o -x"
hook_heads=$({ for c in $hook_cmds; do
  for o in $hook_opts; do printf '%s %s\n' "$c" "$o"; done
  for p in $hook_pre; do printf '%s %s -f\n%s %s --full\n' "$c" "$p" "$c" "$p"; done
done; } | sort)
# 読めていることの確かめ: フックの cmds の行から pgrep と pkill を読む（読めなければ下の突き合わせはフックの分を見ない）
[[ " $hook_cmds " == *" pgrep "* && " $hook_cmds " == *" pkill "* ]] \
  && pass "フックが断るコマンドを cmds の行から読める（$hook_cmds）" || fail "package/hooks/pre-tool-use の cmds の行から断るコマンドを読めない: '$hook_cmds'"
# フックが断るコマンドは cmds の行だけで決まる: 名前を照らす正規表現は cmds の1か所を使い、-f を付けた候補のコマンドは cmds にあるものだけを断る
hook_only_cmds() { # hook_only_cmds <フック>: cmds の外のコマンド名を照らす形と、cmds にあるのに断らない・cmds に無いのに断る候補を1行ずつ
  local c in_cmds
  grep -E '^name=' "$1" | grep -qvF '(${cmds})' && echo "name の行が cmds の外のコマンドを照らす: $(grep -E '^name=' "$1")"
  [ "$(grep -cE '^name=' "$1")" = 1 ] || echo "name の行が1つでない"
  for c in pgrep pkill pidwait killall pidof; do
    in_cmds=no; [[ " $hook_cmds " == *" $c "* ]] && in_cmds=yes
    if jq -n --arg c "$c -f x" '{hook_event_name: "PreToolUse", tool_name: "Bash", tool_input: {command: $c}}' \
      | PATH="$tmp/rules-bin:$PATH" KANBAN_ROOT="$tmp/rules-proj" sh "$1" 2>/dev/null | jq -e '.hookSpecificOutput.permissionDecision == "deny"' >/dev/null 2>&1; then
      [ "$in_cmds" = yes ] || echo "cmds に無いのに断る: $c -f"
    else
      [ "$in_cmds" = no ] || echo "cmds にあるのに断らない: $c -f"
    fi
  done
}
# rules の forbidden を、直接の形（["gh", "pr", "merge"]）と wrapper の形（[[wrapper…], "gh", "pr", "merge"]）に分けて頭に開く。
# 語の位置の選択肢（["pgrep", "pkill"] など）は全部の組み合わせに開く。wrapper の形は先頭が下の WRAP と同じ一覧のもの
rule_heads() { # rule_heads <rules> [full]: 「direct|wrapped<TAB>頭」を1行ずつ。full なら wrapper の形を wrapper の語ごとに「<wrapper> <頭>」に開く
  python3 - "$@" <<'EOF'
import ast, itertools, re, sys
WRAP = ["env", "command", "exec", "nohup", "nice", "sudo", "xargs"]
text = open(sys.argv[1], encoding="utf-8").read()
for m in re.finditer(r'prefix_rule\((.*?)\n\)', text, re.S):
    body = m.group(1)
    pat = re.search(r'pattern\s*=\s*(\[.*?\])\s*,\s*\n', body, re.S)
    dec = re.search(r'decision\s*=\s*"([a-z]+)"', body)
    if not (pat and dec and dec.group(1) == "forbidden"):
        continue
    p = ast.literal_eval(pat.group(1))
    kind = "wrapped" if p[0] == WRAP else "direct"
    rest = p[1:] if kind == "wrapped" else p
    for head in itertools.product(*[x if isinstance(x, list) else [x] for x in rest]):
        if kind == "wrapped" and len(sys.argv) > 2 and sys.argv[2] == "full":
            for w in WRAP:
                print(kind + "\t" + w + " " + " ".join(head))
        else:
            print(kind + "\t" + " ".join(head))
EOF
}
# 断らない Bash の呼び出しはフックが andon issue edit-check に渡し、edit-check はプロジェクトの kanban を読むので、一時の kanban に向ける
mkdir -p "$tmp/rules-bin" "$tmp/rules-proj/kanban"; ln -sf "$andon" "$tmp/rules-bin/andon"; : >"$tmp/rules-proj/kanban/config.yaml"
hook_denies() { # hook_denies <頭>: フックが「<頭> x」の Bash の呼び出しを deny する
  jq -n --arg c "$1 x" '{hook_event_name: "PreToolUse", tool_name: "Bash", tool_input: {command: $c}}' \
    | PATH="$tmp/rules-bin:$PATH" KANBAN_ROOT="$tmp/rules-proj" sh package/hooks/pre-tool-use 2>/dev/null | jq -e '.hookSpecificOutput.permissionDecision == "deny"' >/dev/null 2>&1
}
rules_gap() { # rules_gap <rules>: Claude Code が断るのに rules に無い頭と、Claude Code が断らないのに rules にある頭を1行ずつ
  local heads kind h
  heads=$(rule_heads "$1")
  for kind in direct wrapped; do
    while IFS= read -r h; do
      [ -n "$h" ] || continue
      grep -qxF "$kind"$'\t'"$h" <<<"$heads" || echo "rules に無い（$kind）: $h"
    done <<<"$(printf '%s\n%s\n' "$deny_heads" "$hook_heads")"
  done
  while IFS=$'\t' read -r kind h; do
    [ -n "$h" ] || continue
    grep -qxF "$h" <<<"$deny_heads" || hook_denies "$h" || echo "Claude Code が断らない（$kind）: $h"
  done <<<"$heads"
  # 直接の形と wrapper の形は同じ頭の一覧（片方だけに足していない）
  [ "$(sed -n 's/^direct\t//p' <<<"$heads" | sort)" = "$(sed -n 's/^wrapped\t//p' <<<"$heads" | sort)" ] || echo "直接の形と wrapper の形で頭の一覧が違う"
}
gap=$(rules_gap package/codex.rules)
[ -n "$deny_heads" ] && [ -z "$gap" ] \
  && pass "package/codex.rules の forbidden（直接と wrapper の形）が Claude Code の断る頭と同じ（settings の deny: $(tr '\n' ',' <<<"$deny_heads" | sed 's/,$//')・フック: $(tr '\n' ',' <<<"$hook_heads" | sed 's/,$//')）" \
  || fail "package/codex.rules と Claude Code の断る頭がずれる: $(tr '\n' ';' <<<"$gap")"
# 検査が見ていることの確かめ: pgrep・pkill の行を外した写しは「rules に無い」で、Claude Code が断らない頭（pgrep -x）を足した写しは「断らない」で、名前つきで当たる
python3 - package/codex.rules >"$tmp/rules-no-pgrep" <<'EOF'
import sys
parts = open(sys.argv[1], encoding="utf-8").read().split("prefix_rule(\n")
sys.stdout.write("prefix_rule(\n".join(p for i, p in enumerate(parts) if i == 0 or '"pgrep"' not in p))
EOF
gap=$(rules_gap "$tmp/rules-no-pgrep")
grep -qxF 'rules に無い（direct）: pgrep -f' <<<"$gap" && grep -qxF 'rules に無い（wrapped）: pkill --full' <<<"$gap" \
  && pass "pgrep・pkill の行を外した rules は、突き合わせに名前つきで当たる（検査が見ている）" || fail "pgrep・pkill の行を外した rules が突き合わせに当たらない: $(tr '\n' ';' <<<"$gap")"
{ cat package/codex.rules; printf 'prefix_rule(\n    pattern = ["pgrep", "-x"],\n    decision = "forbidden",\n)\n'; } >"$tmp/rules-extra"
gap=$(rules_gap "$tmp/rules-extra")
grep -qxF 'Claude Code が断らない（direct）: pgrep -x' <<<"$gap" \
  && pass "Claude Code が断らない頭（pgrep -x）を足した rules は、突き合わせに名前つきで当たる（検査が見ている）" || fail "Claude Code が断らない頭を足した rules が突き合わせに当たらない: $(tr '\n' ';' <<<"$gap")"
# agy の deny（package/agy-settings.json の permissions.deny。boot が ~/.gemini/antigravity-cli/settings.json に足す）も、
# Claude Code が断る頭と、Codex の rules と同じ組（ADR-0070 決めたこと 13・受け入れ条件 12）。agy の規則は command(<頭>) の形で、
# 引数が付いても断る（agy 1.5.21 で測った）。Codex の rules の wrapper の形（env gh pr merge など）も、wrapper の語ごとに 1 行で持つ
# （agy で効くかは測っていない。当たらなくても害は無い）。
# 3 か所を突き合わせる: Claude Code（settings の deny とフック）と Codex の rules の突き合わせは上、agy の一覧はここで、
# Codex の rules を wrapper の語ごとに開いた組と比べ、直接の形は Claude Code の断る頭とも比べる
agy_gap() { # agy_gap <agy の設定> [<rules>]: Codex の rules にあるのに agy に無い頭・agy にだけある頭・形の違う行を1行ずつ
  local heads want h base re='^command\([A-Za-z0123456789 -]+\)$' wre='^(env|command|exec|nohup|nice|sudo|xargs) (.*)$'
  if ! heads=$(jq -r '.permissions.deny[]' "$1" 2>/dev/null); then echo "permissions.deny を読めない"; return; fi
  [ -n "$heads" ] || { echo "permissions.deny が空"; return; }
  want=$(rule_heads "${2:-package/codex.rules}" full | cut -f2 | sort -u)
  [ -n "$want" ] || { echo "Codex の rules の頭を読めない"; return; }
  while IFS= read -r h; do
    [[ "$h" =~ $re ]] || echo "command(<頭>) の形でない: $h"
  done <<<"$heads"
  heads=$(sed -E 's/^command\((.*)\)$/\1/' <<<"$heads" | sort)
  while IFS= read -r h; do
    [ -n "$h" ] || continue
    grep -qxF "$h" <<<"$heads" || echo "agy に無い: $h"
  done <<<"$(printf '%s\n%s\n%s\n' "$deny_heads" "$hook_heads" "$want")"
  while IFS= read -r h; do
    [ -n "$h" ] || continue
    grep -qxF "$h" <<<"$want" && continue
    base=$h
    if [[ "$h" =~ $wre ]]; then base=${BASH_REMATCH[2]}; fi
    if grep -qxF "$base" <<<"$deny_heads" || hook_denies "$base"; then echo "Codex の rules に無い: $h"; else echo "Claude Code が断らない: $h"; fi
  done <<<"$heads"
  [ "$(uniq -d <<<"$heads")" = "" ] || echo "同じ頭が2回ある: $(uniq -d <<<"$heads" | tr '\n' ' ')"
}
gap=$(agy_gap package/agy-settings.json)
[ -n "$deny_heads" ] && [ -z "$gap" ] \
  && pass "package/agy-settings.json の deny が Claude Code の断る頭と、Codex の rules（直接と wrapper の形）と同じ組（$(jq '.permissions.deny | length' package/agy-settings.json) 行）" \
  || fail "package/agy-settings.json と Claude Code の断る頭がずれる: $(tr '\n' ';' <<<"$gap")"
# 検査が見ていることの確かめ: agy の一覧から gh pr merge の行を 1 行消した写しは「agy に無い」で、Claude Code が断らない頭（pgrep -x）を
# 足した写しは「断らない」で、名前つきで当たる
jq '.permissions.deny -= ["command(gh pr merge)"]' package/agy-settings.json >"$tmp/agy-no-merge"
gap=$(agy_gap "$tmp/agy-no-merge")
grep -qxF 'agy に無い: gh pr merge' <<<"$gap" \
  && pass "agy の一覧から gh pr merge の行を消した写しは、突き合わせに名前つきで当たる（検査が見ている）" || fail "agy の一覧から 1 行消した写しが突き合わせに当たらない: $(tr '\n' ';' <<<"$gap")"
jq '.permissions.deny -= ["command(xargs gh pr merge)"]' package/agy-settings.json >"$tmp/agy-no-wrap"
gap=$(agy_gap "$tmp/agy-no-wrap")
grep -qxF 'agy に無い: xargs gh pr merge' <<<"$gap" \
  && pass "agy の一覧から wrapper の形（xargs gh pr merge）を消した写しは、突き合わせに名前つきで当たる（検査が見ている）" || fail "agy の一覧から wrapper の形を消した写しが突き合わせに当たらない: $(tr '\n' ';' <<<"$gap")"
jq '.permissions.deny += ["command(timeout gh pr merge)"]' package/agy-settings.json >"$tmp/agy-other-wrap"
gap=$(agy_gap "$tmp/agy-other-wrap")
grep -qxF 'Claude Code が断らない: timeout gh pr merge' <<<"$gap" \
  && pass "Codex の rules にも Claude Code のフックにも無い形（timeout gh pr merge）を足した agy の一覧は、突き合わせに名前つきで当たる（検査が見ている）" || fail "Codex の rules に無い形を足した agy の一覧が突き合わせに当たらない: $(tr '\n' ';' <<<"$gap")"
python3 - package/codex.rules >"$tmp/rules-no-pgrep-wrap" <<'EOF'
import sys
parts = open(sys.argv[1], encoding="utf-8").read().split("prefix_rule(\n")
sys.stdout.write("prefix_rule(\n".join(p for i, p in enumerate(parts) if i == 0 or not ('"pgrep"' in p and '"xargs"' in p)))
EOF
gap=$(agy_gap package/agy-settings.json "$tmp/rules-no-pgrep-wrap")
grep -qxF 'Codex の rules に無い: xargs pgrep -f' <<<"$gap" \
  && pass "Codex の rules から pgrep の wrapper の形を外すと、agy の一覧の同じ形が名前つきで当たる（agy の一覧を rules と比べている）" || fail "rules から外した形が agy の突き合わせに当たらない: $(tr '\n' ';' <<<"$gap")"
jq '.permissions.deny += ["command(pgrep -x)"]' package/agy-settings.json >"$tmp/agy-extra"
gap=$(agy_gap "$tmp/agy-extra")
grep -qxF 'Claude Code が断らない: pgrep -x' <<<"$gap" \
  && pass "Claude Code が断らない頭（pgrep -x）を足した agy の一覧は、突き合わせに名前つきで当たる（検査が見ている）" || fail "Claude Code が断らない頭を足した agy の一覧が突き合わせに当たらない: $(tr '\n' ';' <<<"$gap")"
jq '.permissions.deny += ["Bash(gh pr merge:*)"]' package/agy-settings.json >"$tmp/agy-shape"
gap=$(agy_gap "$tmp/agy-shape")
grep -qxF 'command(<頭>) の形でない: Bash(gh pr merge:*)' <<<"$gap" \
  && pass "command(<頭>) の形でない行を足した agy の一覧は、名前つきで当たる（検査が見ている）" || fail "形の違う行を足した agy の一覧が当たらない: $(tr '\n' ';' <<<"$gap")"
only=$(hook_only_cmds package/hooks/pre-tool-use)
[ -z "$only" ] && pass "フックが断るコマンドは cmds の行だけで決まる（name の行が cmds を使い、候補の pgrep・pkill・pidwait・killall・pidof の -f は cmds にあるものだけを断る）" \
  || fail "フックが断るコマンドが cmds の行とずれる（rules の突き合わせが見ない）: $(tr '\n' ';' <<<"$only")"
# 検査が見ていることの確かめ: name の行で cmds の外に pidwait を足したフックは、名前つきで当たる
sed 's/(\${cmds})/(${cmds}|pidwait)/' package/hooks/pre-tool-use >"$tmp/hook-pidwait"
only=$(hook_only_cmds "$tmp/hook-pidwait")
grep -qF 'cmds に無いのに断る: pidwait -f' <<<"$only" && grep -qF 'name の行が cmds の外のコマンドを照らす' <<<"$only" \
  && pass "cmds の外に pidwait を足したフックは、cmds とのずれに名前つきで当たる（検査が見ている）" || fail "cmds の外に pidwait を足したフックが当たらない: $(tr '\n' ';' <<<"$only")"
bad=
while IFS= read -r d; do
  [ -z "$d" ] && continue
  cmd=$(sed -E 's/^Bash\(([a-z-]+ [a-z-]+).*/\1/' <<<"$d")
  jq -e --arg c "$cmd" '.permissions.allow | any(startswith("Bash(" + $c + " ") or startswith("Bash(" + $c + ")") or startswith("Bash(" + $c + ":"))' package/settings.json >/dev/null || bad="$bad [$d]"
done < <(jq -r '.permissions.deny[] | select(startswith("Bash(")) | select(test("^Bash\\([^*]*:\\*\\)$") | not)' package/settings.json)
[ -z "$bad" ] && pass "頭の線でない deny は allow の穴を塞ぐものだけ（Codex の rules に要らない）" || fail "頭の線でも allow の穴塞ぎでもない deny（Codex の rules にどう引くか決める）:$bad"
# force-with-lease は自分の課題の branch だけに通し、main に当たる形は deny で断る（docs/decisions/2026-11-10-force-with-lease-own-branch-only.md）。
# Claude Code の当て方を写す: 規則は命令の全体に当て、* は空を含む任意の文字列。末尾の「 *」が唯一の * なら、空白の無い素の命令にも当たる（:* も同じ）
# 末尾の :* は「 *」と読まれるので、refspec の「:<ref>」で終わる形は末尾を :** と書く（* が2つ続いても任意の文字列）
out=$(python3 - package/settings.json <<'EOF'
import json, re, sys
perm = json.load(open(sys.argv[1], encoding="utf-8"))["permissions"]
def rules(kind):
    return [r[5:-1] for r in perm[kind] if r.startswith("Bash(") and r.endswith(")")]
def hit(rule, cmd):
    if rule.endswith(":*"):
        rule = rule[:-2] + " *"
    if rule.endswith(" *") and rule.count("*") == 1 and cmd == rule[:-2]:
        return True
    return re.fullmatch(".*".join(re.escape(p) for p in rule.split("*")), cmd, re.S) is not None
def verdict(cmd):
    if any(hit(r, cmd) for r in rules("deny")):
        return "deny"
    return "allow" if any(hit(r, cmd) for r in rules("allow")) else "ask"
cases = {
    "allow": ["git push --force-with-lease", "git push --force-with-lease origin HEAD",
              "git push --force-with-lease origin andon/A-0001-fix-main-page",
              "git push --force-with-lease origin HEAD:andon/A-0001-maintenance",
              "git push --force-with-lease origin andon/A-0001-delete-tags"],
    "deny": ["git push --force-with-lease origin main", "git push origin main --force-with-lease",
             "git push --force-with-lease origin HEAD:main", "git push origin HEAD:main --force-with-lease",
             "git push --force-with-lease origin andon/A-0001-x:main", "git push --force-with-lease origin +HEAD:main",
             "git push --force-with-lease origin +main", "git push --force-with-lease origin refs/heads/main",
             "git push --force-with-lease origin HEAD:refs/heads/main", "git push origin HEAD:refs/heads/main --force-with-lease",
             "git push --force-with-lease=main:abc123 origin HEAD:main", "git push --force-with-lease origin main andon/A-0001-x",
             "git push --force-with-lease --all origin", "git push --all --force-with-lease", "git push --mirror --force-with-lease origin",
             # --force は許さない・消す形と tag の形も通さない（A-0200）
             "git push --force-with-lease --force", "git push --force-with-lease --force origin HEAD", "git push --force-with-lease origin HEAD --force",
             "git push --force-with-lease -f origin HEAD", "git push --force-with-lease origin HEAD -f",
             "git push --force-with-lease --delete origin andon/A-0001-x", "git push --force-with-lease origin --delete andon/A-0001-x",
             "git push --force-with-lease -d origin andon/A-0001-x", "git push --force-with-lease origin :andon/A-0001-x",
             "git push --force-with-lease origin +:andon/A-0001-x", "git push --force-with-lease --prune origin HEAD",
             "git push --force-with-lease --tags", "git push --force-with-lease origin --tags", "git push --force-with-lease --follow-tags origin HEAD",
             "git push --force-with-lease origin tag v1.0.0", "git push --force-with-lease origin refs/tags/v1.0.0",
             "git push --force-with-lease origin HEAD:refs/tags/v1.0.0",
             # allow は「git push --force-with-lease」と「git push --force-with-lease origin <1語>」だけ。1語は旗でも + でもない（A-0200 のレビュー）
             "git push --force-with-lease origin -fu",
             "git push --force-with-lease origin -uf HEAD", "git push --force-with-lease origin HEAD -vf",
             "git push --force-with-lease origin +v1.0", "git push --force-with-lease origin +HEAD:andon/A-0001-x",
             "git push --force-with-lease origin HEAD andon/A-0001-x"],
    # origin より前に旗を置く形は allow に当たらず、オーナーに聞く（-fu も --force-if-includes も）
    "ask": ["git push --force-with-lease upstream HEAD", "git push --force-with-lease -u origin HEAD",
            "git push --force-with-lease -fu origin HEAD:refs/heads/andon/review", "git push --force-with-lease --force-if-includes origin HEAD"],
}
for want, cmds in cases.items():
    for c in cmds:
        got = verdict(c)
        print(("ok   " if got == want else "FAIL ") + f"force-with-lease の許可ルール: {c} → {got}（期待 {want}）")
# * の無い規則が、同じ側の別の規則（末尾の「 *」は素の命令にも当たる）に含まれていない（A-0204）
for kind in ("allow", "deny"):
    rs = rules(kind)
    dup = [f"{r} ⊂ {s}" for r in rs if "*" not in r for s in rs if s != r and hit(s, r)]
    print(("FAIL " if dup else "ok   ") + f"settings の {kind} に別の規則で済む行が無い" + (f": {dup}" if dup else ""))
# 末尾の「 *」が素の命令にも当たる例（この検査が重なりを見ていることの確かめ）
print(("ok   " if verdict("git diff") == "allow" and verdict("git status") == "allow" else "FAIL ") + "素の git diff・git status は「 *」の規則で allow")
EOF
)
while IFS= read -r l; do
  case "$l" in "ok   "*) pass "${l#ok   }" ;; *) fail "${l#FAIL }" ;; esac
done <<<"$out"
# オーナーのファイル（ADR-0005 決めたこと 4 の (c)）への書き換えを deny する。今の Claude Code は Write・NotebookEdit・MultiEdit を Edit(path) の規則で引き、
# Write(path) の規則は受け付けても当たらない。絶対パスは //（単独の / は設定の置き場からの相対）。Codex には同じ線を引けない（docs/image.md）
for f in andon.toml AGENTS.md AGENTS.worker.md gate.local.json 'templates.local/**' 'local/**' 'bin/**' 'projects/*/project.json'; do
  jq -e --arg r "Edit(//workspace/$f)" '.permissions.deny | index($r)' package/settings.json >/dev/null \
    && pass "settings はオーナーのファイル /workspace/$f の書き換えを deny" || fail "settings の deny に Edit(//workspace/$f) が無い"
done
# 根の CLAUDE.md・.claude/CLAUDE.md は .worktrees の下の担当にも届き、repo の AGENTS.md が読まれなくなる。書き込みを deny する
for f in CLAUDE.md .claude/CLAUDE.md; do
  jq -e --arg r "Edit(//workspace/$f)" '.permissions.deny | index($r)' package/settings.json >/dev/null \
    && pass "settings は根の /workspace/$f の書き込みを deny" || fail "settings の deny に Edit(//workspace/$f) が無い"
done
# 移す前の委譲のファイルは読まない（contract.md §11）ので deny しない（project.json の deny が受け持つ）
! jq -e '.permissions.deny | any(test("delegation\\.(json|md)"))' package/settings.json >/dev/null \
  && pass "settings の deny に delegation.json・delegation.md が残っていない" || fail "settings の deny に delegation.json・delegation.md が残る"
bad=$(jq -r '.permissions.deny[] | select(startswith("Bash(") or startswith("Edit(//workspace/") | not)' package/settings.json)
[ -z "$bad" ] && pass "deny は Bash(…) と Edit(//workspace/…) だけ（Write(…) は当たらないので書かない）" || fail "知らない形の deny: $(tr '\n' ' ' <<<"$bad")"
sl=$(jq -r '.statusLine.command' package/settings.json)
[ "$sl" = /opt/andon/lib/andon/statusline ] && [ -x package/lib/andon/statusline ] \
  && pass "statusLine は package/lib/andon/statusline を指す" || fail "statusLine: $sl"
for ev in Stop:stop UserPromptSubmit:user-prompt-submit SessionStart:session-start; do
  jq -e --arg e "${ev%%:*}" --arg c "/opt/andon/hooks/${ev#*:}" '.hooks[$e] | any(.[].hooks[]; .command == $c)' package/settings.json >/dev/null \
    && [ -x "package/hooks/${ev#*:}" ] && sh -n "package/hooks/${ev#*:}" \
    && pass "${ev%%:*} フックは package/hooks/${ev#*:} を指す" || fail "${ev%%:*} フック: package/hooks/${ev#*:}"
done
# SessionStart のフックは matcher を持たない（startup・resume・clear・compact の全部で走る。/clear で替わった id を拾うため）
ss_unmatched() { jq -e '.hooks.SessionStart | length > 0 and all(.[]; has("matcher") | not)' "$1" >/dev/null; }
ss_unmatched package/settings.json && pass "SessionStart のフックは matcher を持たない（/clear のあとにも走る）" || fail "SessionStart のフックに matcher がある（/clear のあとに走らないことがある）"
jq '.hooks.SessionStart[0].matcher = "startup"' package/settings.json >"$tmp/ss-settings.json"
ss_unmatched "$tmp/ss-settings.json" && fail "matcher を付けた SessionStart のフックが matcher の検査に当たらない" || pass "matcher を付けた SessionStart のフックは matcher の検査に当たる（検査が見ている）"
# SessionStart のフック（ADR-0082 決めたこと 11・受け入れ条件 10）: 入力をそのまま andon terminal session に渡し、標準出力に何も出さず
# （SessionStart の標準出力はコンテキストに入る）、andon が落ちても 0 で通す。Chief of Staff の端末かは葉が見る（go test の internal/terminal）
ss_hook() { # ss_hook <フック> <偽の andon の終了コード>: 偽の andon が受けた引数と入力を $tmp/ss-got に、フックの標準出力を $tmp/ss-out に書き、フックの終了コードを返す
  mkdir -p "$tmp/ss-bin"
  printf '#!/bin/sh\n{ echo "args: $*"; cat; } >"%s"\necho noise\nexit %s\n' "$tmp/ss-got" "$2" >"$tmp/ss-bin/andon"
  chmod +x "$tmp/ss-bin/andon"
  rm -f "$tmp/ss-got"
  printf '{"session_id":"11111111-2222-4333-8444-555555555555"}' | PATH="$tmp/ss-bin:$PATH" sh "$1" >"$tmp/ss-out" 2>/dev/null
}
for rc in 0 1; do
  if ss_hook package/hooks/session-start "$rc"; then
    grep -qxF 'args: terminal session' "$tmp/ss-got" && grep -qF '"session_id":"11111111-2222-4333-8444-555555555555"' "$tmp/ss-got" && [ ! -s "$tmp/ss-out" ] \
      && pass "SessionStart のフックは入力を andon terminal session に渡し、何も出さない（andon の終了コード $rc でも 0）" \
      || fail "SessionStart のフックが入力を andon terminal session に渡さないか、標準出力に出した（andon の終了コード $rc）"
  else
    fail "SessionStart のフックが 0 で終わらない（andon の終了コード $rc）"
  fi
done
# 検査が当たる場合があること: andon の出力を捨てない写しは、標準出力の検査に当たる
sed 's|^andon terminal session >/dev/null 2>&1$|andon terminal session|' package/hooks/session-start >"$tmp/ss-leaky"
if ! grep -qxF 'andon terminal session' "$tmp/ss-leaky"; then
  fail "SessionStart のフックの写しを作れない（andon terminal session の行の形が変わった）"
elif ss_hook "$tmp/ss-leaky" 0 && [ -s "$tmp/ss-out" ]; then
  pass "andon の出力を捨てない SessionStart のフックは標準出力の検査に当たる（検査が見ている）"
else
  fail "andon の出力を捨てない SessionStart のフックが標準出力の検査に当たらない"
fi
# 待ち役（ADR-0019 決めたこと 1・9）: Stop に asyncRewake のフックが timeout つきで在り、待ち役に渡す --timeout がその timeout と同じ
wt=$(jq -r '[.hooks.Stop[].hooks[] | select(.command == "/opt/andon/hooks/stop-wait" and .asyncRewake == true and (.timeout | type) == "number")][0].timeout // empty' package/settings.json)
[ -n "$wt" ] && [ -x package/hooks/stop-wait ] && sh -n package/hooks/stop-wait && grep -q "andon dispatcher wait --timeout $wt\$" package/hooks/stop-wait \
  && pass "Stop の待ち役は asyncRewake のフック（timeout $wt 秒。--timeout も同じ）" || fail "Stop に asyncRewake の待ち役のフックが無い・timeout が待ち役の --timeout と違う"
# プロバイダに切られた Chief of Staff を起動する（ADR-0019 決めたこと 10）: StopFailure に asyncRewake のフックが、最後の待ち（8 分）より長い timeout つきで在る
ft=$(jq -r '[.hooks.StopFailure[].hooks[] | select(.command == "/opt/andon/hooks/stop-failure" and .asyncRewake == true and (.timeout | type) == "number")][0].timeout // empty' package/settings.json)
[ -n "$ft" ] && [ "$ft" -gt 480 ] && [ -x package/hooks/stop-failure ] && sh -n package/hooks/stop-failure && grep -q '^exec andon dispatcher rewake$' package/hooks/stop-failure \
  && pass "StopFailure は asyncRewake のフック（timeout $ft 秒。8 分の待ちより長い）で andon dispatcher rewake を打つ" || fail "StopFailure に asyncRewake の rewake のフックが無い・timeout が 8 分以下"
# フックの 1 行目（ADR-0034 決めたこと 8・受け入れ条件 3）: package/hooks/ の全部のフックで、最初の実行行が「andon が無ければ通す」の行。
# どこかにあることではなく、最初の実行行であること。1 行目の #!・コメントの行・空行は飛ばす。フックの名前は書かない（足したフックも見る）
guard='command -v andon >/dev/null 2>&1 || exit 0'
first_exec() { awk 'NR == 1 && /^#!/ {next} /^[[:space:]]*(#|$)/ {next} {print; exit}' "$1"; }
n=0
for h in package/hooks/*; do
  [ -f "$h" ] || continue
  n=$((n + 1))
  got=$(first_exec "$h")
  [ "$got" = "$guard" ] && pass "$h の最初の実行行は「$guard」" || fail "$h の最初の実行行が「$guard」でない: $got"
done
[ "$n" -gt 0 ] && pass "package/hooks/ のフック $n 本の最初の実行行を見た" || fail "package/hooks/ にフックが無い"
# 検査が見ていることの確かめ: 守りの行の前に別の実行行を足した写しは当たらず、守りの行が後ろにあるだけでは通らない
awk -v g="$guard" '$0 == g {print "in=$(cat)"} {print}' package/hooks/stop > "$tmp/hook-moved"
grep -qxF "$guard" "$tmp/hook-moved" && [ "$(first_exec "$tmp/hook-moved")" != "$guard" ] \
  && pass "守りの行の前に実行行を足したフックは、最初の実行行の検査に当たらない（検査が見ている）" || fail "フックの最初の実行行の検査が、前に足した実行行を見ていない"

# 全フックの command が、セルに在るファイルだけを指す（/opt/andon/ は package/ の写し。$HOME 配下は image に無い）
cmds=$(jq -r '[.hooks[][].hooks[].command] | .[]' package/settings.json)
bad=
while IFS= read -r c; do
  [ -z "$c" ] && continue
  case $c in
    /opt/andon/*) [ -e "package/${c#/opt/andon/}" ] || bad="$bad [$c]" ;;
    *) bad="$bad [$c]" ;;
  esac
done <<<"$cmds"
[ -z "$bad" ] && pass "settings のフックは package に在る /opt/andon/ のファイルだけを指す" || fail "settings のフックがセルに無いファイルを指す:$bad"
