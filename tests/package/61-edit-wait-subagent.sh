# tests/package/61-edit-wait-subagent.sh — tests/package.sh が名前の順に source する節。単独では走らない（pass・fail・tmp・andon は入口が置く）。
#  61. 裏のサブエージェントの結果が届く前の worktree への書き込みを断る PreToolUse のフック（docs/contract.md §9・worker skill §4）:
#      settings が Edit|Write|MultiEdit|NotebookEdit と Bash の PreToolUse で package/hooks/pre-tool-use を指し、フックが andon issue edit-check に渡す。
#      根拠の形（反論役を裏で起動し、結果が届く前に同じ worktree のファイルを Edit・Write や Bash の python の heredoc で書き換えた）を、
#      偽の hc・kanban と Claude Code の形を写したトランスクリプトで打ち、4つの道具と Bash の書き込みを deny して理由の1行を返すことと、
#      結果が届いたあと・worktree の外・読むだけの Bash は通すことを見る。判定の細かい場合は go test ./internal/issue の TestEditCheck* が見る。
# === 61. 裏のサブエージェントの結果が届く前の worktree への書き込みを断るフック ===
ew=$tmp/ew61
h=package/hooks/pre-tool-use
mkdir -p "$ew/bin" "$ew/proj/kanban" "$ew/wt/docs"
: >"$ew/proj/kanban/config.yaml"
ln -sf "$andon" "$ew/bin/andon"
created=$(($(date +%s) * 1000 - 3600000))
jq -n --argjson c "$created" '{address: "t1", state: "live", created_ms: $c, labels: {issue: "T-0001", project: "proj"}}' >"$ew/hc-t1.json"
jq -n --arg wt "$ew/wt" '{issue: {id: "T-0001", status: "doing", repo: "github.com/example/app", worktree: $wt}}' >"$ew/show.json"
cat >"$ew/bin/hc" <<'EOF'
#!/bin/sh
d=$(dirname "$0")/..
case $1 in get) cat "$d/hc-$2.json" 2>/dev/null || exit 3 ;; *) exit 99 ;; esac
EOF
cat >"$ew/bin/kanban" <<'EOF'
#!/bin/sh
d=$(dirname "$0")/..
case $1 in root) echo "$KANBAN_ROOT" ;; show) cat "$d/show.json" ;; *) exit 99 ;; esac
EOF
chmod +x "$ew/bin/hc" "$ew/bin/kanban"
at=$(date -u +%Y-%m-%dT%H:%M:%S.000Z)
agent=ad71e3cb2bf9345c2
# Claude Code が書く形を写した行: 裏のサブエージェントの起動と、結果の知らせを渡した user の行
jq -cn --arg at "$at" --arg id "$agent" '{type: "user", timestamp: $at, isSidechain: false,
  message: {role: "user", content: [{tool_use_id: ("toolu_" + $id), type: "tool_result", content: [{type: "text", text: "Async agent launched successfully."}]}]},
  toolUseResult: {isAsync: true, status: "async_launched", agentId: $id, description: "差分を壊す反論の段"}}' >"$ew/launched.jsonl"
cp "$ew/launched.jsonl" "$ew/done.jsonl"
jq -cn --arg id "$agent" '{type: "user", timestamp: "2026-12-02T21:36:24.474Z", origin: {kind: "task-notification"},
  message: {role: "user", content: ("<task-notification>\n<task-id>" + $id + "</task-id>\n<status>completed</status>\n<summary>Agent completed</summary>\n</task-notification>")}}' >>"$ew/done.jsonl"
ew_hook() { # ew_hook <道具> <パス> <トランスクリプト>
  local key=file_path
  [ "$1" = NotebookEdit ] && key=notebook_path
  jq -n --arg t "$1" --arg k "$key" --arg p "$2" --arg tr "$3" --arg cwd "$ew/wt" \
    '{hook_event_name: "PreToolUse", tool_name: $t, tool_input: {($k): $p, content: "x", command: "ls"}, transcript_path: $tr, cwd: $cwd}' \
    | (cd "$ew/wt" && PATH="$ew/bin:$PATH" HC_TERMINAL_ID=t1 KANBAN_ROOT="$ew/proj" sh "$OLDPWD/$h" 2>/dev/null)
}
ew_denied() {
  jq -e --arg id "$agent" '.hookSpecificOutput | .hookEventName == "PreToolUse" and .permissionDecision == "deny"
    and (.permissionDecisionReason | contains($id) and contains("worktree") and (contains("\n") | not))' >/dev/null 2>&1
}

jq -e '.hooks.PreToolUse | any(.[]; (.matcher | split("|") | sort) == ["Edit", "MultiEdit", "NotebookEdit", "Write"]
  and any(.hooks[]; .type == "command" and .command == "/opt/andon/hooks/pre-tool-use"))' package/settings.json >/dev/null \
  && pass "PreToolUse（matcher Edit|Write|MultiEdit|NotebookEdit）のフックは package/hooks/pre-tool-use を指す" \
  || fail "settings に Edit・Write・MultiEdit・NotebookEdit の PreToolUse のフック（package/hooks/pre-tool-use）が無い"

miss=
for tool in Edit Write MultiEdit NotebookEdit; do
  ew_hook "$tool" "$ew/wt/docs/a.md" "$ew/launched.jsonl" | ew_denied || miss="$miss [$tool]"
done
ew_hook Write docs/new.md "$ew/launched.jsonl" | ew_denied || miss="$miss [相対パス]"
[ -z "$miss" ] && pass "裏のサブエージェントの結果が届く前の worktree への書き込みを、フックが deny して理由の1行を返す" \
  || fail "結果が届く前のサブエージェントがあるのに worktree への書き込みを断らない:$miss"

extra=
out=$(ew_hook Edit "$ew/wt/docs/a.md" "$ew/done.jsonl"); [ -z "$out" ] || extra="$extra [結果が届いたあと]"
out=$(ew_hook Write "$ew/proj/kanban/issues/T-0001/library/journal.md" "$ew/launched.jsonl"); [ -z "$out" ] || extra="$extra [worktree の外]"
out=$(ew_hook Bash "$ew/wt/docs/a.md" "$ew/launched.jsonl"); [ -z "$out" ] || extra="$extra [読むだけの Bash]"
out=$(ew_hook Edit "$ew/wt/docs/a.md" "$ew/nonexistent.jsonl"); [ -z "$out" ] || extra="$extra [トランスクリプトが無い]"
[ -z "$extra" ] && pass "結果が届いたあと・worktree の外・読むだけの Bash・読めないトランスクリプトはフックが通す" \
  || fail "フックが通すはずの書き込みを断る:$extra"

# Bash の道具: command の字面に worktree の中へ書く形があれば、Edit・Write と同じに断る（根拠の形は python の heredoc）
jq -e '.hooks.PreToolUse | any(.[]; .matcher == "Bash" and any(.hooks[]; .type == "command" and .command == "/opt/andon/hooks/pre-tool-use"))' \
  package/settings.json >/dev/null \
  && pass "PreToolUse（matcher Bash）のフックは package/hooks/pre-tool-use を指す" \
  || fail "settings に Bash の PreToolUse のフック（package/hooks/pre-tool-use）が無い"
ew_bash() { # ew_bash <command> <トランスクリプト>
  jq -n --arg c "$1" --arg tr "$2" --arg cwd "$ew/wt" \
    '{hook_event_name: "PreToolUse", tool_name: "Bash", tool_input: {command: $c}, transcript_path: $tr, cwd: $cwd}' \
    | (cd "$ew/wt" && PATH="$ew/bin:$PATH" HC_TERMINAL_ID=t1 KANBAN_ROOT="$ew/proj" sh "$OLDPWD/$h" 2>/dev/null)
}
ew_py=$(printf "python3 - <<'PY'\np='docs/a.md'\nopen(p,'w').write(open(p).read())\nPY")
miss=
ew_bash "$ew_py" "$ew/launched.jsonl" | ew_denied || miss="$miss [python の heredoc]"
ew_bash "sed -i 's/a/b/' docs/a.md" "$ew/launched.jsonl" | ew_denied || miss="$miss [sed -i]"
ew_bash "echo x >> $ew/wt/docs/a.md" "$ew/launched.jsonl" | ew_denied || miss="$miss [リダイレクト]"
[ -z "$miss" ] && pass "裏のサブエージェントの結果が届く前の、Bash の worktree への書き込みを、フックが deny して理由の1行を返す" \
  || fail "結果が届く前のサブエージェントがあるのに Bash の worktree への書き込みを断らない:$miss"
extra=
out=$(ew_bash "$ew_py" "$ew/done.jsonl"); [ -z "$out" ] || extra="$extra [結果が届いたあと]"
out=$(ew_bash "echo x >> $ew/proj/kanban/issues/T-0001/library/journal.md" "$ew/launched.jsonl"); [ -z "$out" ] || extra="$extra [kanban の library]"
out=$(ew_bash "echo x > $ew/out.txt" "$ew/launched.jsonl"); [ -z "$out" ] || extra="$extra [一時の置き場]"
out=$(ew_bash "grep -n '>' docs/a.md; git diff" "$ew/launched.jsonl"); [ -z "$out" ] || extra="$extra [読むだけ]"
[ -z "$extra" ] && pass "結果が届いたあと・worktree の外・読むだけの Bash の呼び出しはフックが通す" \
  || fail "フックが通すはずの Bash の呼び出しを断る:$extra"
# pgrep -f は今までどおり、edit-check より前に断る
ew_bash "pgrep -f x" "$ew/nonexistent.jsonl" | jq -e '.hookSpecificOutput.permissionDecisionReason | contains("pgrep -f")' >/dev/null 2>&1 \
  && pass "Bash の pgrep -f はフックが今までどおり断る" || fail "Bash の pgrep -f をフックが断らない"
