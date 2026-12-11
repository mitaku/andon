#!/usr/bin/env bash
# CI の go・tests の job と手元の tests/run が使う道具（tests/lib/image-scope.sh・docs-scope.sh・scope.sh・run-tests.sh）と tests/run の振る舞い。
set -euo pipefail
cd "$(dirname "$0")/.."
die() { echo "FAIL ci: $*" >&2; exit 1; }
ok() { echo "ok   $*"; }

# 1. image-scope: image に入らず tests/image.sh も読まない変更だけなら false。知らないパスは true
scope() { printf '%s\n' "$@" | bash tests/lib/image-scope.sh; }
[ "$(scope docs/image.md README.md README.ja.md CHANGELOG.md AGENTS.md REVIEW.md SECURITY.md LICENSE)" = false ] || die "人用の文書だけで true"
[ "$(scope README.ja.md)" = false ] || die "README.ja.md だけで true"
[ "$(scope tests/andon-issue.sh tests/kanban/test-deck.mjs workflow_test.go internal/issue/issue_test.go)" = false ] || die "ほかの tests・Go のテストだけで true"
[ "$(scope CHANGELOG.md)" = false ] || die "CHANGELOG.md だけで true"
[ "$(scope model/IssueLife.tla model/IssueRules.tla model/expected.txt model/broken/BrokenReady.tla model/package-lock.json model/README.md)" = false ] || die "モデルだけで true"
[ "$(scope)" = false ] || die "変更が無いのに true"
[ "$(scope image/apply-main.sh tests/apply-main.sh)" = false ] || die "image に入らない image/apply-main.sh で true"
# repo の中の skill の置き場（ADR-0035 受け入れ条件 9）: 文と補助のスクリプトだけの変更で image を焼かない。ほかの .claude/ は知らないパス
skill='.claude/skills/verify-andon'
[ "$(scope $skill/SKILL.md $skill/features/gate.md $skill/scripts/drive.sh .agents/skills/verify-andon)" = false ] || die "検証の skill の文だけで true"
# この repo の Claude Code のフックだけの PR（フックとそれを呼ぶ .claude/settings.json）: image に入らないので image を焼かない。
# ほかの .claude/ と名前の似た置き場は知らないパス
[ "$(scope .claude/hooks/test-shell-edit .claude/hooks/tests-run-edit .claude/hooks/new-hook .claude/settings.json tests/shell-edit-hook.sh)" = false ] || die "フックだけの PR で true"
[ "$(scope .claude/settings.json)" = false ] || die ".claude/settings.json だけで true"
for p in .claude/settings.local.json .claude/agents/x.md .claude/hooksx/a .claude/x; do
  [ "$(scope "$p")" = true ] || die "$p（.claude/ の skill・フックでないもの）で false"
done
grep -q '\.claude' .dockerignore && die ".claude/ を image に入れるなら image-scope.sh も直す"
# 写し元に repo の .claude/ がある COPY・ADD だけを拾う（写し先の /opt/andon-home/.claude は repo の .claude/ と別のもの）
claude_src='^(COPY|ADD)[[:space:]].*[[:space:]](\./)?\.claude(/|[[:space:]]|$)'
grep -qE "$claude_src" image/Dockerfile && die ".claude/ を image に写すなら image-scope.sh も直す"
grep -qE "$claude_src" <<<'COPY --chown=andon:andon .claude/settings.json /opt/andon-home/.claude/settings.json' \
  || die "COPY .claude/ の否定が何も見ていない"
! grep -qE "$claude_src" <<<'COPY image/claude/settings.json /opt/andon-home/.claude/settings.json' \
  || die "COPY の写し先の .claude を写し元と読む"
# yomiyasu の許可の一覧: image に入らないので一覧だけの変更で image を焼かない。名前の似た別の置き場は知らないパス
[ "$(scope .yomiyasu-words/allow.txt)" = false ] || die ".yomiyasu-words/ の一覧だけで true"
[ "$(scope .yomiyasu-wordsx/allow.txt)" = true ] || die ".yomiyasu-words/ でない名前の似た置き場で false"
grep -q 'yomiyasu-words' .dockerignore && die ".yomiyasu-words/ を image に入れるなら image-scope.sh も直す"
grep -q '^!package/$' .dockerignore || die ".dockerignore の !package/ の行が読めない（上の否定が何も見ていない）"
grep -q 'COPY .*image/apply-main' image/Dockerfile && die "image/apply-main.sh を image に入れるなら image-scope.sh も直す"
grep -q 'COPY .*image/' image/Dockerfile || die "Dockerfile の COPY image/ の行が読めない（上の否定が何も見ていない）"
# tray（ADR-0064）: image の段 tray が tray/ をビルドして焼くので、tray/ の変更で image を焼く。検査（tray/test/）だけなら焼かない
[ "$(scope tray/test/upload.test.ts)" = false ] || die "tray/test/ だけで true"
[ "$(scope tray/src/list.ts)" = true ] || die "tray/src/ で false"
[ "$(scope tray/bun.lock)" = true ] || die "tray/bun.lock で false"
[ "$(scope tray/testx/a)" = true ] || die "tray/test/ でない名前の似た置き場で false"
grep -q '^COPY --from=tray ' image/Dockerfile || die "Dockerfile が段 tray を焼かない（tray/ の変更で image を焼く理由が無い）"
# 段 tray が写すものに tray/test/ が入るなら、tray/test/ の変更でも焼く
copy=$(grep -E 'cp -R dist ' image/Dockerfile) || die "段 tray の cp の行が読めない（下の否定が何も見ていない）"
grep -qwE 'test|\.' <<<"$copy" && die "段 tray が tray/test/ を写すなら image-scope.sh も直す"
grep -q 'package' image/Dockerfile || die "Dockerfile が読めない（上の否定が何も見ていない）"
for p in image/Dockerfile image/build.sh package/skills/x/SKILL.md schema/report.schema.json cmd/andon/main.go \
  internal/issue/issue.go init/x go.mod go.sum embed.go .dockerignore mise.toml .github/workflows/tests.yml \
  package/lib/andon/x_test.go init/x_test.go image/x_test.go \
  tests/image.sh tests/lib/pty-probe.py tests/lib/run-tests.sh tests/lib/image-scope.sh docs-new/x NEW.md; do
  [ "$(scope docs/image.md "$p")" = true ] || die "$p を含むのに false"
done
ok "image-scope: 文書・ほかの tests だけなら飛ばし、image に入るもの・知らないパスでは走らせる"

# 1a. docs-scope: 変更が全部 docs/ の下か root の人用の文書なら true。コード・tests・知らないパスが1つでも混ざれば、空でも false
docs() { printf '%s\n' "$@" | bash tests/lib/docs-scope.sh; }
[ "$(docs docs/adr/0023-x.md docs/decisions/2026-11-12-x.md)" = true ] || die "ADR と決定の記録だけで false（PR #218 の形）"
[ "$(docs docs/assets/logo/x.svg README.md README.ja.md CHANGELOG.md AGENTS.md REVIEW.md SECURITY.md LICENSE)" = true ] || die "人用の文書だけで false"
[ "$(docs README.ja.md)" = true ] || die "README.ja.md だけで false（日本語の README も文書だけ。ADR-0046）"
[ "$(docs)" = false ] || die "変更が無いのに true"
for p in internal/issue/issue.go workflow_test.go tests/README.md tests/lib/docs-scope.sh .github/workflows/go.yml \
  package/skills/worker/SKILL.md schema/report.schema.json go.mod docs-new/x NEW.md; do
  [ "$(docs docs/image.md "$p")" = false ] || die "$p を含むのに true"
done
# 判定の付いたあとも入力を終わりまで読む（CI は pipefail で git diff から渡す）
( set -o pipefail; { echo internal/x.go; seq 100000 | sed 's|^|docs/|'; } | bash tests/lib/docs-scope.sh >/dev/null ) || die "途中で抜けて前のコマンドが落ちる"
ok "docs-scope: 文書だけなら true、コード・tests・知らないパスが混ざるか空なら false"

# 1b. scope（手元の tests/run --changed）: 文書だけならいつもの分、触った test とそれが読む文書の分を足す。コードでは
#     重い検査を除く全部と、変えたパスを見る重い検査。知らないパスでは全部。image.sh は image-scope と同じとき
pick() { printf '%s\n' "$@" | bash tests/lib/scope.sh | tr '\n' ' '; }
has() { grep -qw -- "$2" <<<"$1"; }
always='tests/agents-md.sh tests/ci.sh tests/public-selftest.sh tests/public.sh tests/readme.sh tests/shell-and.sh tests/shell-sigpipe.sh tests/smoke.sh tests/verify-andon.sh tests/words-selftest.sh tests/words.sh '
# with <検査>…: いつもの分に検査を足し、scope.sh と同じ並び（名前の順）で出す
with() { printf '%s\n' $always "$@" | sort | tr '\n' ' '; }
heavy='tests/andon-dispatcher.sh tests/schema.sh tests/apply-main.sh tests/andon-issue.sh tests/andon-gate.sh'
emitters=$(bash tests/schema.sh --emitters | tr '\n' ' ')
[ "$(pick docs/image.md)" = "$always" ] || die "文書だけ: $(pick docs/image.md)"
[ "$(pick README.md)" = "$always" ] || die "README.md だけ（adr-index.sh は読まない。ADR-0055）: $(pick README.md)"
[ "$(pick README.ja.md)" = "$always" ] || die "README.ja.md だけ: $(pick README.ja.md)"
# readme.sh はいつもの分（ADR-0046 受け入れ条件 3）。README に触れない文書だけの PR でも、README が指す文書を消す・動かす PR でも走る
for p in docs/image.md docs/no-such-doc.md internal/measure/x.go; do
  has "$(pick "$p")" tests/readme.sh || die "$p だけで readme.sh が無い: $(pick "$p")"
done
[ "$(pick docs/adr/README.md)" = "$(with tests/adr-index.sh tests/package.sh)" ] || die "ADR の一覧で adr-index.sh・package.sh が無い: $(pick docs/adr/README.md)"
[ "$(pick docs/adr/0033-adr-inventory-and-slimming.md)" = "$(with tests/adr-index.sh tests/package.sh)" ] || die "ADR で adr-index.sh・package.sh が無い: $(pick docs/adr/0033-adr-inventory-and-slimming.md)"
for p in docs/decisions.md docs/decisions/2026-11-21-adr-0041-delegation-cap-out-of-command.md; do
  [ "$(pick "$p")" = "$(with tests/adr-index.sh)" ] || die "決定の記録で adr-index.sh だけを足さない: $(pick "$p")"
done
[ "$(pick tests/adr-new)" = "$(with tests/adr-new.sh)" ] || die "ADR の番号を取る command で adr-new.sh だけを足さない（ADR-0055）: $(pick tests/adr-new)"
[ "$(pick CHANGELOG.md)" = "$(with tests/adr-index.sh)" ] || die "CHANGELOG.md で adr-index.sh だけを足さない（一覧の作り直し忘れ。ADR-0055）: $(pick CHANGELOG.md)"
# design.md に日付つきのオーナーの決定を足し、記録を足し忘れた PR は design.md だけに触る。adr-index.sh が記録を見る
[ "$(pick docs/design.md)" = "$(with tests/adr-index.sh tests/package.sh)" ] || die "design.md で adr-index.sh・package.sh が無い（日付つきのオーナーの決定の記録）: $(pick docs/design.md)"
# AGENTS.md だけの PR でも、表の形を見る agents-md.sh が走る（ADR-0035 受け入れ条件 10）。CI の文書だけの PR も同じ scope.sh で選ぶ
[ "$(printf '%s\n' AGENTS.md | bash tests/lib/docs-scope.sh)" = true ] || die "AGENTS.md だけが文書だけにならない"
has "$(pick AGENTS.md)" tests/agents-md.sh || die "AGENTS.md だけで agents-md.sh が無い: $(pick AGENTS.md)"
[ "$(pick AGENTS.md)" = "$always" ] || die "AGENTS.md だけ: $(pick AGENTS.md)"
# REVIEW.md だけの PR（文書だけ）でも、項目の文と番号を見る package.sh の節 29 が走る
[ "$(printf '%s\n' REVIEW.md | bash tests/lib/docs-scope.sh)" = true ] || die "REVIEW.md だけが文書だけにならない"
[ "$(pick REVIEW.md)" = "$(with tests/package.sh)" ] || die "REVIEW.md で package.sh だけを足さない: $(pick REVIEW.md)"
# tray/ は tests/*.sh が読まず、job tray が回す（ADR-0064）。いつもの分と、image に焼くので image.sh。検査（tray/test/）だけならいつもの分だけ
[ "$(pick tray/src/list.ts tray/bun.lock)" = "${always/tests\/ci.sh /tests/ci.sh tests/image.sh }" ] || die "tray/ だけ: $(pick tray/src/list.ts tray/bun.lock)"
[ "$(pick tray/test/upload.test.ts)" = "$always" ] || die "tray/test/ だけ: $(pick tray/test/upload.test.ts)"
# contract.md は schema.sh・package.sh。schema.sh を選んだら、読ませる emitters も並べる（schema.sh が1本ずつ回し直さない）
got=$(pick docs/contract.md)
for t in tests/package.sh tests/schema.sh $emitters; do has "$got" "$t" || die "contract.md で $t が無い: $got"; done
[ "$(wc -w <<<"$got")" -eq $(($(wc -w <<<"$always $emitters") + 2)) ] || die "contract.md でほかの検査まで足す: $got"
[ "$(pick docs/no-such-doc.md)" = "$(with tests/kanban.sh)" ] || die "消した文書で kanban.sh が無い: $(pick docs/no-such-doc.md)"
[ "$(pick tests/andon-gate.sh)" = "$(with tests/andon-gate.sh)" ] || die "触った test が無い"
[ "$(pick tests/host/mod.mjs)" = "$(with tests/host.sh)" ] || die "tests/host/ で host.sh が無い: $(pick tests/host/mod.mjs)"
[ "$(pick tests/package/01-names.sh)" = "$(with tests/package.sh)" ] || die "tests/package/ で package.sh が無い: $(pick tests/package/01-names.sh)"
# tests/isolation は、写し終えると写しの中の台本へ移ることを、書き込みを断るフックの検査が回して見る。
# 回し終えたときにその回の一時の置き場を持つプロセスを残さないことは isolation-reap.sh が回して見る
[ "$(pick tests/isolation)" = "$(with tests/isolation-reap.sh tests/tests-run-edit-hook.sh)" ] || die "tests/isolation で tests-run-edit-hook.sh と isolation-reap.sh だけを足さない: $(pick tests/isolation)"
[ "$(pick tests/run)" = "$(with tests/tests-run-edit-hook.sh)" ] || die "tests/run で tests-run-edit-hook.sh だけを足さない: $(pick tests/run)"
# yomiyasu の許可の一覧だけ: 正と突き合わせる package.sh を足すだけ。image.sh と重い検査は選ばない
got=$(pick .yomiyasu-words/allow.txt)
[ "$got" = "$(with tests/package.sh)" ] || die ".yomiyasu-words/ の一覧だけで package.sh だけを足さない: $got"
for t in tests/image.sh $heavy; do has "$got" "$t" && die ".yomiyasu-words/ の一覧だけで $t: $got"; done
[ "$(wc -w <<<"$(pick .yomiyasu-wordsx/allow.txt)")" -eq "$(ls tests/*.sh | wc -l)" ] || die ".yomiyasu-words/ でない名前の似た置き場で全部にならない"
grep -q tests/process.sh <<<"$(pick process/states/gate.yaml)" && ! grep -q tests/andon-issue.sh <<<"$(pick process/states/gate.yaml)" || die "埋め込まない状態の定義で process.sh を足すだけにならない: $(pick process/states/gate.yaml)"
[ "$(pick schema/process/state.schema.json)" = "$(with tests/image.sh tests/process.sh)" ] || die "schema/process/ で schema.sh まで足す: $(pick schema/process/state.schema.json)"
[ "$(pick internal/issue/issue_test.go)" = "$always" ] || die "Go のテストだけ: $(pick internal/issue/issue_test.go)"
[ "$(pick workflow_test.go cmd/kanban/main_test.go)" = "$always" ] || die "image に入らない Go のテストだけ: $(pick workflow_test.go)"
grep -q tests/image.sh <<<"$(pick package/lib/andon/x_test.go)" || die "package/ の下の _test.go で image.sh が無い"
n_all=$(ls tests/*.sh | wc -l)
for p in NEW go.mod mise.toml .github/workflows/tests.yml; do
  got=$(pick "$p")
  [ "$(wc -w <<<"$got")" -eq "$n_all" ] || die "$p（知らないパス・全部に効くもの）で全部にならない: $got"
done
[ "$(wc -w <<<"$(pick tests/lib/kanban.sh)")" -eq $((n_all - 1)) ] || die "tests/lib/kanban.sh で image.sh 以外の全部にならない"
grep -q tests/image.sh <<<"$(pick tests/lib/kanban.sh)" && die "image に関係しない tests/lib で image.sh"
grep -q tests/image.sh <<<"$(pick tests/lib/pty-probe.py)" || die "pty-probe.py で image.sh が無い"
[ "$(pick tests/lib/scope.sh tests/lib/docs-scope.sh)" = "$always" ] || die "判定の道具で ci.sh のほかを足す: $(pick tests/lib/scope.sh)"
[ "$(pick image/apply-main.sh)" = "$(with tests/apply-main.sh)" ] || die "image/apply-main.sh で apply-main.sh だけを足さない: $(pick image/apply-main.sh)"
# 検証の skill の文と補助のスクリプトだけ（ADR-0035 受け入れ条件 9）: いつもの分だけ。語の検査と skill の形の検査を選び、image と重い検査は選ばない
got=$(pick $skill/SKILL.md $skill/features/gate.md $skill/scripts/journeys/gate.sh .agents/skills/verify-andon)
[ "$got" = "$always" ] || die "検証の skill の文だけ: $got"
for t in tests/words.sh tests/verify-andon.sh; do has "$got" "$t" || die "検証の skill の文だけで $t が無い: $got"; done
for t in tests/image.sh $heavy; do has "$got" "$t" && die "検証の skill の文だけで $t: $got"; done
# .claude/settings.json は scope.sh では知らないパス（全部）だが、image には入らないので image.sh は選ばない。フックだけの PR も同じ
got=$(pick .claude/settings.json)
[ "$(wc -w <<<"$got")" -eq $((n_all - 1)) ] || die ".claude/settings.json で image.sh 以外の全部にならない: $got"
has "$got" tests/image.sh && die ".claude/settings.json で image.sh: $got"
got=$(pick .claude/hooks/test-shell-edit .claude/hooks/tests-run-edit .claude/settings.json)
has "$got" tests/shell-edit-hook.sh || die "フックだけの PR で shell-edit-hook.sh が無い: $got"
has "$got" tests/image.sh && die "フックだけの PR で image.sh: $got"
got=$(pick .claude/x)
[ "$(wc -w <<<"$got")" -eq "$n_all" ] || die ".claude/ の skill・フックでないもので全部にならない: $got"
has "$got" tests/image.sh || die ".claude/ の skill・フックでないもので image.sh が無い（上の否定が何も見ていない）: $got"
ok "scope: 検証の skill の置き場（.claude/skills/・.agents/skills/）の文だけなら、image の build と重い検査を選ばず、語の検査と skill の形の検査を選ぶ"
ok "scope: 文書だけならいつもの分、触ったものに関係する分を足し、知らないパスでは全部（image.sh は image に関係するとき）"

# 1c. scope の重い検査（ADR-0032 決めたこと 4）: コードでは軽い検査を全部と、変えたパスを見る重い検査だけ
[ "$(bash tests/lib/scope.sh --heavy | cut -d' ' -f1 | sort -u | tr '\n' ' ')" = "$(tr ' ' '\n' <<<"$heavy" | sort | tr '\n' ' ')" ] \
  || die "scope.sh の重い検査が $heavy でない: $(bash tests/lib/scope.sh --heavy | cut -d' ' -f1 | sort -u | tr '\n' ' ')"
got=$(pick internal/measure/measure.go)
for t in tests/andon-dispatcher.sh tests/schema.sh tests/apply-main.sh tests/andon-issue.sh tests/andon-gate.sh; do has "$got" "$t" && die "internal/measure/measure.go で $t: $got"; done
has "$got" tests/andon-measure.sh || die "internal/measure/measure.go で andon-measure.sh が無い: $got"
[ "$(wc -w <<<"$got")" -eq $((n_all - 5)) ] || die "internal/measure/measure.go で重い検査を除く全部にならない: $got"
for t in tests/andon-dispatcher.sh tests/andon-issue.sh tests/andon-gate.sh; do has "$(pick internal/dispatcher/loop.go)" "$t" || die "internal/dispatcher/loop.go で $t が無い"; done
has "$(pick internal/dispatcher/loop.go)" tests/apply-main.sh && die "internal/dispatcher/loop.go で apply-main.sh"
got=$(pick package/skills/worker/SKILL.md)
for t in $heavy; do has "$got" "$t" && die "skill の文で $t: $got"; done
has "$(pick package/gate.json)" tests/andon-gate.sh && has "$(pick package/gate.json)" tests/andon-dispatcher.sh || die "package/gate.json で gate・dispatcher の検査が無い"
has "$(pick package/lib/andon/schema_check.py)" tests/schema.sh || die "schema_check.py で schema.sh が無い"
for p in internal/schema/schema.go internal/contract/schema.go; do has "$(pick "$p")" tests/schema.sh || die "$p（andon schema の検査器）で schema.sh が無い"; done
has "$(pick schema/report.schema.json)" tests/schema.sh || die "schema/ で schema.sh が無い"
has "$(pick internal/pkgversion/pkgversion.go)" tests/apply-main.sh || die "internal/pkgversion で apply-main.sh が無い"
for p in internal/cli/cli.go process/states/issue.yaml embed.go init/x schema/report.schema.json; do
  for t in tests/andon-dispatcher.sh tests/andon-issue.sh tests/andon-gate.sh; do has "$(pick "$p")" "$t" || die "$p（andon issue が使う）で $t が無い"; done
done
# 知らないパスは重い検査を含む（安全な側に倒す）
for t in $heavy; do has "$(pick NEW)" "$t" || die "知らないパスで $t が無い"; done
# 見る部分の Go の package は import で閉じている（cmd/andon・internal/cli は全部の入口なので除く）。
# 重い検査が打つ package が import する package を変えても、その検査が選ばれる
gobin=$(command -v go || mise which go 2>/dev/null || true)
if [ -n "$gobin" ]; then
  mod=$("$gobin" list -m)
  while read -r t; do
    parts=" $(bash tests/lib/scope.sh --heavy | awk -v t="$t" '$1 == t { print $2 }' | tr '\n' ' ')"
    pkgs=$(tr ' ' '\n' <<<"$parts" | grep -E '^(cmd|internal)/[^/]+/$|^embed\.go$' | grep -vxE 'cmd/andon/|internal/cli/' \
      | sed -e "s|^embed\.go\$|$mod|" -e "s|^|./|" -e "s|^\./$mod\$|.|" -e 's|/$||' || true)
    [ -n "$pkgs" ] || continue
    for d in $(cd . && "$gobin" list -deps $pkgs | grep -E "^$mod(/|\$)"); do
      case "$d" in "$mod") part=embed.go ;; *) part=${d#"$mod"/}/ ;; esac
      [[ "$parts" == *" $part "* ]] || die "$t の見る部分が $part を欠く（import している）"
    done
  done < <(bash tests/lib/scope.sh --heavy | cut -d' ' -f1 | sort -u)
  # 否定の確かめ（die しない）が何も見ていないことを避ける: dispatcher の検査は triage を import で辿っている
  deps=$("$gobin" list -deps ./internal/dispatcher) && grep -qx "$mod/internal/triage" <<<"$deps" || die "go list -deps が import を出さない"
  ok "scope: 重い検査の見る部分の Go の package は import で閉じている"
elif [ "${CI:-false}" = true ]; then die "CI に go が無い"
else echo "skip scope の import の確かめ（go が無い）"; fi
ok "scope: 重い検査は見る部分を変えたときだけ（retro は dispatcher・schema・apply-main を外す）。知らないパスは重い検査を含む"

# 1d. scope --isolation（CI の job isolation が tests/isolation に渡す検査）: 検査の土台では image.sh を除く全部、
#     tests/ の検査と置き場ではその検査、Go では smoke.sh（go test は tests/isolation が毎回回す）。ほかは空で、job は回さない
iso() { printf '%s\n' "$@" | bash tests/lib/scope.sh --isolation | tr '\n' ' '; }
for p in tests/lib/isolate.sh tests/lib/kanban.sh tests/lib/andon.sh tests/lib/andon-refs.sh tests/lib/run-tests.sh tests/isolation .github/workflows/tests.yml; do
  got=$(iso "$p")
  [ "$(wc -w <<<"$got")" -eq $((n_all - 1)) ] || die "検査の土台 $p で image.sh を除く全部にならない: $got"
  has "$got" tests/image.sh && die "検査の土台 $p で image.sh（docker が要る）: $got"
done
# 検査が読む置き場で、隔離の漏れが main に入った形（tests/host/ の検査がセルの kanban を読んだ）
[ "$(iso tests/host/screen.mjs)" = "tests/host.sh " ] || die "tests/host/ で host.sh だけにならない: $(iso tests/host/screen.mjs)"
[ "$(iso package/host/kanban-board/index.js)" = "tests/host.sh " ] || die "host.sh が見る plugin のコードで host.sh だけにならない: $(iso package/host/kanban-board/index.js)"
[ "$(iso tests/kanban/test-deck.mjs)" = "tests/kanban.sh " ] || die "tests/kanban/ で kanban.sh だけにならない: $(iso tests/kanban/test-deck.mjs)"
[ "$(iso tests/package/01-names.sh)" = "tests/package.sh " ] || die "tests/package/ で package.sh だけにならない: $(iso tests/package/01-names.sh)"
[ "$(iso tests/andon-gate.sh)" = "tests/andon-gate.sh " ] || die "触った検査だけにならない: $(iso tests/andon-gate.sh)"
got=$(iso tests/schema.sh)
for t in tests/schema.sh $emitters; do has "$got" "$t" || die "schema.sh で $t が無い（emitters を並べる）: $got"; done
for p in internal/issue/issue.go cmd/andon/main.go internal/issue/issue_test.go internal/issue/testdata/x.json workflow_test.go embed.go go.mod go.sum; do
  [ "$(iso "$p")" = "tests/smoke.sh " ] || die "Go の $p で smoke.sh だけにならない: $(iso "$p")"
done
for p in docs/image.md README.md README.ja.md AGENTS.md tests/README.md package/skills/worker/SKILL.md schema/report.schema.json image/Dockerfile \
  model/IssueLife.tla tray/src/list.ts mise.toml tests/lib/scope.sh tests/lib/docs-scope.sh tests/lib/image-scope.sh tests/lib/pty-probe.py tests/image.sh tests/no-such.sh; do
  [ -z "$(iso "$p")" ] || die "$p で偽のセルの検査を選ぶ: $(iso "$p")"
done
[ -z "$(iso)" ] || die "変更が無いのに偽のセルの検査を選ぶ"
( set -o pipefail; { echo tests/isolation; seq 100000 | sed 's|^|docs/|'; } | bash tests/lib/scope.sh --isolation >/dev/null ) || die "--isolation が途中で抜けて前のコマンドが落ちる"
# --isolation-verify: 検査の土台（--isolation が全部を選ぶパス）では all（verify-andon.sh の全部の場面）、ほかは changed（tests の job と同じ選び方）
isov() { printf '%s\n' "$@" | bash tests/lib/scope.sh --isolation-verify; }
for p in tests/lib/isolate.sh tests/lib/kanban.sh tests/lib/andon.sh tests/lib/andon-refs.sh tests/lib/run-tests.sh tests/isolation .github/workflows/tests.yml; do
  [ "$(isov "$p")" = all ] || die "検査の土台 $p で verify-andon.sh の全部の場面にならない: $(isov "$p")"
  [ "$(isov docs/image.md "$p" tests/verify-andon.sh)" = all ] || die "検査の土台 $p をほかと混ぜると全部の場面にならない: $(isov docs/image.md "$p" tests/verify-andon.sh)"
done
for p in tests/verify-andon.sh .claude/skills/verify-andon/features/waiting.md internal/issue/issue.go tests/andon-gate.sh tests/host/screen.mjs docs/image.md \
  tests/lib/scope.sh tests/lib/docs-scope.sh tests/lib/image-scope.sh tests/lib/pty-probe.py; do
  [ "$(isov "$p")" = changed ] || die "$p で verify-andon.sh を変えたものに関係する場面だけにしない: $(isov "$p")"
done
[ "$(isov)" = changed ] || die "変更が無いのに verify-andon.sh を changed にしない: $(isov)"
# 全部の場面になる変更は、--isolation が全部の検査を選ぶ変更と同じ
for p in tests/lib/isolate.sh tests/isolation tests/lib/scope.sh tests/verify-andon.sh internal/issue/issue.go docs/image.md; do
  if [ "$(wc -w <<<"$(iso "$p")")" -eq $((n_all - 1)) ]; then want=all; else want=changed; fi
  [ "$(isov "$p")" = "$want" ] || die "$p で --isolation-verify（$(isov "$p")）が --isolation の全部の選び方と食い違う"
done
( set -o pipefail; { echo tests/isolation; seq 100000 | sed 's|^|docs/|'; } | bash tests/lib/scope.sh --isolation-verify >/dev/null ) || die "--isolation-verify が途中で抜けて前のコマンドが落ちる"
# job isolation が PR で、選んだ検査を tests/isolation に渡す
# 行ごと比べる（注釈にした行・|| true を付けた行・step の if は当たらない）
job=$(sed -n '/^  isolation:$/,/^  [a-z][a-z-]*:$/p' .github/workflows/tests.yml)
[ -n "$job" ] || die "tests.yml に job isolation が無い"
grep -qxF "    if: github.event_name == 'pull_request'" <<<"$job" || die "job isolation が PR で動かない"
grep -qxF '          git diff --name-only --no-renames HEAD^1 HEAD | bash tests/lib/scope.sh --isolation | tee "$RUNNER_TEMP/isolation"' <<<"$job" \
  || die "job isolation が PR の変更を scope.sh --isolation で選ばない"
grep -qxF '          tests/isolation "${tests[@]}"' <<<"$job" || die "job isolation が選んだ検査を tests/isolation に渡さない"
# 落ちても成功にしない・選んだのに飛ばさない: job に continue-on-error が無く、tests/isolation を打つ step は選んだときだけ動き、
# tests/isolation の行で終わる（後ろに true などを足して終了コードを消さない）。選ぶ step は一覧が空でないとき run=true を出す
grep -qE '^[[:space:]]*continue-on-error:' <<<"$job" && die "job isolation に continue-on-error がある（落ちても成功になる）"
step='' cur=''
while IFS= read -r l; do
  [[ "$l" == '      - '* ]] && cur=''
  cur+="$l"$'\n'
  [ "$l" = '          tests/isolation "${tests[@]}"' ] && step=$cur
done <<<"$job"
[ -n "$step" ] || die "job isolation に tests/isolation を打つ step が無い"
[ "$(grep -cE '^[[:space:]]*if:' <<<"$step")" = 1 ] && grep -qxF "        if: steps.scope.outputs.run == 'true'" <<<"$step" \
  || die "tests/isolation を打つ step の if が選んだときだけ（steps.scope.outputs.run == 'true'）でない: $(grep -E '^[[:space:]]*if:' <<<"$step")"
after=$(sed -n '/^          tests\/isolation "\${tests\[@\]}"$/,/^      - /p' <<<"$job" | sed '1d' | grep -vE '^      - |^  [a-z][a-z-]*:$|^[[:space:]]*(#|$)' || true)
[ -z "$after" ] || die "tests/isolation を打つ行の後ろに行がある（終了コードを消しうる）: $after"
grep -qxF '        id: scope' <<<"$job" && grep -qxF '          if [ -s "$RUNNER_TEMP/isolation" ]; then' <<<"$job" \
  && grep -qxF '            echo "run=true" >>"$GITHUB_OUTPUT"' <<<"$job" || die "選ぶ step が、一覧が空でないとき run=true を出さない"
# verify-andon.sh の場面: 選ぶ step が --isolation-verify の答えが changed のときだけ、tests の job と同じ base と ANDON_VERIFY_CHANGED=1 を渡す。
#   3c が base から PR の commit の本文を読むので、履歴を全部取る
grep -qxF '          fetch-depth: 0' <<<"$job" || die "job isolation が履歴を全部取らない（verify-andon.sh の 3c が PR の commit を読めない）"
grep -qE '^[[:space:]]*fetch-depth: [1-9]' <<<'          fetch-depth: 2' || die "浅く取る形を見る grep が、浅く取る行に当たらない"
grep -qE '^[[:space:]]*fetch-depth: [1-9]' <<<"$job" && die "job isolation が浅く取る: $(grep -E 'fetch-depth' <<<"$job")"
grep -qxF '          verify=$(git diff --name-only --no-renames HEAD^1 HEAD | bash tests/lib/scope.sh --isolation-verify)' <<<"$job" \
  || die "job isolation が verify-andon.sh の場面を scope.sh --isolation-verify で決めない"
[ "$(grep -cE '^[[:space:]]*verify=' <<<"$job")" = 1 ] || die "job isolation が verify を2度以上書く（--isolation-verify の答えを上書きしうる）: $(grep -E '^[[:space:]]*verify=' <<<"$job")"
[ "$(grep -cE '^[[:space:]]*verify=' <<<$'          verify=$(x)\n          verify=changed')" = 2 ] || die "verify を書く行を数える grep が、上書きの行に当たらない"
# job の外（workflow の頭の env など）で ANDON_VERIFY_CHANGED を渡すと、job isolation の全部に効く。渡すのは tests の job と isolation の分岐の2か所だけ
[ "$(grep -c 'ANDON_VERIFY_CHANGED=1' .github/workflows/tests.yml)" = 2 ] && [ "$(grep -c 'ANDON_VERIFY_CHANGED' .github/workflows/tests.yml)" = 2 ] \
  || die "tests.yml が ANDON_VERIFY_CHANGED を tests の job と isolation の分岐の2か所の外でも渡す: $(grep -n 'ANDON_VERIFY_CHANGED' .github/workflows/tests.yml)"
vblk=$(sed -n '/^          if \[ "\$verify" = changed \]; then$/,/^          fi$/p' <<<"$job")
[ "$(grep -c . <<<"$vblk")" -ge 4 ] || die "job isolation に verify が changed のときの分岐が無い"
grep -qxF '            echo "ANDON_VERIFY_BASE=$(git rev-parse HEAD^1)" >>"$GITHUB_ENV"' <<<"$vblk" \
  && grep -qxF '            echo "ANDON_VERIFY_CHANGED=1" >>"$GITHUB_ENV"' <<<"$vblk" \
  || die "job isolation が changed のとき ANDON_VERIFY_BASE と ANDON_VERIFY_CHANGED=1 を渡さない: $vblk"
# 分岐の外（土台を変えた回）で ANDON_VERIFY_CHANGED を渡すと、土台を変えても場面を絞る
[ "$(grep -c 'ANDON_VERIFY_CHANGED' <<<"$job")" = "$(grep -c 'ANDON_VERIFY_CHANGED' <<<"$vblk")" ] || die "job isolation が changed の分岐の外で ANDON_VERIFY_CHANGED を渡す"
grep -qE '^[[:space:]]*(env:|ANDON_VERIFY)' <<<$'      - name: tests/isolation\n        env:\n          ANDON_VERIFY_CHANGED: 1' || die "step が自分で渡す形を見る grep が、その形に当たらない"
grep -qE '^[[:space:]]*(env:|ANDON_VERIFY)' <<<"$(sed -n '/^      - name: tests\/isolation$/,$p' <<<"$job")" && die "tests/isolation を打つ step が ANDON_VERIFY_* を自分で渡す"
ok "scope --isolation: 検査の土台では全部、tests/ の検査と置き場ではその検査、Go では smoke.sh を、job isolation が tests/isolation で回す"
ok "scope --isolation-verify: job isolation は、検査の土台では verify-andon.sh の全部の場面を、ほかは tests の job と同じ base で変えたものに関係する場面だけを回す"

# 1e. scope --verify（tests/run --changed が verify-andon.sh を地図の形だけで回すか。ADR-0078 決めたこと 11）: 地図の側
#     （検証の skill の置き場・verify-andon.sh・tests/lib/）が1つでも混ざれば full、ほかは製品のコード・文書・ほかの検査・知らないパスでも shape
depth() { printf '%s\n' "$@" | bash tests/lib/scope.sh --verify; }
# 製品の Go のファイル1つだけの回が、地図の深い段まで回して待った形（受け入れ条件 7）
[ "$(depth internal/issue/issue.go)" = shape ] || die "製品の Go のファイル1つだけで地図の深い段まで回す: $(depth internal/issue/issue.go)"
[ "$(depth AGENTS.md)" = shape ] || die "AGENTS.md だけで地図の深い段まで回す: $(depth AGENTS.md)"
[ "$(depth docs/adr/0053-command-system.md)" = shape ] || die "ADR だけで地図の深い段まで回す: $(depth docs/adr/0053-command-system.md)"
[ "$(depth internal/issue/issue_test.go cmd/kanban/main_test.go workflow_test.go docs/image.md)" = shape ] || die "Go のテストと文書だけで full"
[ "$(depth)" = shape ] || die "変更が無いのに full"
# 地図が見るファイル（gate.json・gate.go・tray）も、地図の側でなければ形だけ。似た名前の外のパスも地図の側に数えない
[ "$(depth internal/issue/issue.go cmd/andon/main.go internal/issue/testdata/x.json embed.go go.mod mise.toml package/hooks/stop package/gate.json \
  internal/gate/gate.go tray/src/lib/upload-api.ts package/skills/x tests/andon-gate.sh tests/run tests/package/01-names.sh .github/workflows/tests.yml \
  .claude/settings.json .claude/skills/verify-andon-old/x tests/verify-andon-x.sh tests/libx/a docs-new/x NEW.md NEW)" = shape ] ||
  die "地図の側を含まない変えたもので全部を回す"
for p in $skill $skill/SKILL.md $skill/features/gate.md $skill/features/README.md $skill/scripts/drive.sh $skill/scripts/journeys/gate.sh \
  .agents/skills/verify-andon .agents/skills/verify-andon/SKILL.md tests/verify-andon.sh tests/lib/andon.sh tests/lib/kanban.sh tests/lib/isolate.sh \
  tests/lib/andon-refs.sh tests/lib/cpus.sh tests/lib/scope.sh; do
  [ "$(depth internal/issue/issue.go "$p" docs/image.md)" = full ] || die "地図の側 $p を含むのに地図の形だけにする"
done
# 判定の付いたあとも入力を終わりまで読む
( set -o pipefail; { echo tests/verify-andon.sh; seq 100000 | sed 's|^|docs/|'; } | bash tests/lib/scope.sh --verify >/dev/null ) || die "--verify が途中で抜けて前のコマンドが落ちる"
ok "scope --verify: 地図の側を変えていなければ（製品の Go のファイル1つだけでも）verify-andon.sh は地図の形だけ、地図の側が混ざれば全部"

# 2. run-tests: 1本ごとに出力をまとめ（混ざらない）、表を出し、落ちたものがあれば 1。skip は走らせない
tmp=$(mktemp -d)
trap 'rm -rf "$tmp"' EXIT
for n in a b; do printf 'for i in 1 2 3; do echo %s$i; sleep 0.1; done\n' "$n" >"$tmp/$n.sh"; done
printf 'echo bad; exit 3\n' >"$tmp/c.sh"
printf 'touch %q/ran\n' "$tmp" >"$tmp/d.sh"
set +e
out=$(ANDON_TEST_JOBS=3 ANDON_TEST_SKIP="$tmp/d.sh" GITHUB_ACTIONS=false GITHUB_STEP_SUMMARY="$tmp/summary" \
  bash tests/lib/run-tests.sh "$tmp/a.sh" "$tmp/b.sh" "$tmp/c.sh" "$tmp/d.sh")
st=$?
set -e
[ "$st" = 1 ] || die "落ちたものがあるのに exit $st"
grep -A3 "^== $tmp/a.sh" <<<"$out" | tail -3 | tr '\n' ' ' | grep -qx 'a1 a2 a3 ' || die "a.sh の出力がまとまっていない: $out"
grep -A3 "^== $tmp/b.sh" <<<"$out" | tail -3 | tr '\n' ' ' | grep -qx 'b1 b2 b3 ' || die "b.sh の出力がまとまっていない: $out"
grep -q "^== $tmp/c.sh（FAIL exit 3" <<<"$out" || die "c.sh の FAIL が出ていない"
grep -qx "| $tmp/d.sh | skip | - |" <<<"$out" || die "d.sh が skip と出ていない"
[ ! -e "$tmp/ran" ] || die "skip した d.sh が走った"
grep -q "| $tmp/c.sh | FAIL(3) |" "$tmp/summary" || die "GITHUB_STEP_SUMMARY に表が無い"
# 流す指定（ANDON_TEST_STREAM）: 溜めずに「[パス] 」付きで流し、終わったときは見出しだけ。落ちたときの exit も伝わる
printf 'echo s1; sleep 0.2; echo s2; exit 4\n' >"$tmp/s.sh"
set +e
out=$(ANDON_TEST_STREAM="$tmp/s.sh" bash tests/lib/run-tests.sh "$tmp/s.sh" "$tmp/a.sh")
st=$?
set -e
[ "$st" = 1 ] || die "流す s.sh が落ちたのに exit $st"
grep -qx "\[$tmp/s.sh\] s1" <<<"$out" || die "s.sh の出力が流れていない: $out"
grep -q "^== $tmp/s.sh（FAIL exit 4" <<<"$out" || die "s.sh の exit 4 が伝わっていない"
grep -qx 's1' <<<"$out" && die "流した出力が見出しの下に重ねて出た"
grep -qx 'a1' <<<"$out" || die "流さない a.sh がまとまって出ていない"
ok "run-tests: ANDON_TEST_STREAM は溜めずに印付きで流し、exit を伝える"
# command の出力を読む検査（ANDON_TEST_EMIT_READER）: 同じ回の emitters に ANDON_EMIT_DIR を渡し、終わってから読み手を
# ANDON_EMITTED で起動する。読み手は emitters の1度目の実行が写したものと終了コード・出力を読める。渡していない emitter の結果は無い
em="$tmp/em"; mkdir "$em"
q=$(printf %q "$em")
printf 'if [ "${1:-}" = --emitters ]; then printf "%%s\\n" %s/e1.sh %s/e2.sh %s/e3.sh; exit 0; fi\n' "$q" "$q" "$q" >"$em/r.sh"
cat >>"$em/r.sh" <<'EOF'
echo "emitted=${ANDON_EMITTED:+set}"
[ -n "${ANDON_EMITTED:-}" ] || exit 0
echo "out1=$(cat "$ANDON_EMITTED/out/e1.json")"
echo "st1=$(cat "$ANDON_EMITTED/e1.status") st2=$(cat "$ANDON_EMITTED/e2.status")"
echo "log1=$(cat "$ANDON_EMITTED/e1.log")"
[ -e "$ANDON_EMITTED/e3.status" ] && echo "e3=ran" || echo "e3=none"
EOF
printf 'echo e1-log; sleep 0.3; echo e1-out >"$ANDON_EMIT_DIR/e1.json"\n' >"$em/e1.sh"
printf 'echo e2-log; exit 5\n' >"$em/e2.sh"
printf 'touch %s/e3-ran\n' "$q" >"$em/e3.sh"
printf 'echo "a-emit=${ANDON_EMIT_DIR:-none}"\n' >"$em/a.sh"
set +e
out=$(ANDON_TEST_JOBS=4 ANDON_TEST_EMIT_READER="$em/r.sh" GITHUB_ACTIONS=false \
  bash tests/lib/run-tests.sh "$em/r.sh" "$em/e1.sh" "$em/e2.sh" "$em/a.sh")
st=$?
set -e
[ "$st" = 1 ] || die "落ちた e2.sh があるのに exit $st"
grep -qx 'emitted=set' <<<"$out" || die "読み手に ANDON_EMITTED が渡らない: $out"
grep -qx 'out1=e1-out' <<<"$out" || die "読み手が e1.sh の写したものを読めない（e1.sh を待たずに起動した）: $out"
grep -qx 'st1=0 st2=5' <<<"$out" || die "emitters の終了コードが置かれていない: $out"
grep -qx 'log1=e1-log' <<<"$out" || die "emitters の出力が置かれていない: $out"
grep -qx 'e3=none' <<<"$out" || die "渡していない e3.sh の結果がある: $out"
[ ! -e "$em/e3-ran" ] || die "渡していない e3.sh を run-tests が走らせた"
grep -qx 'a-emit=none' <<<"$out" || die "emitters でない a.sh に ANDON_EMIT_DIR が渡った: $out"
[ "$(grep -n "^== $em/e1.sh" <<<"$out" | cut -d: -f1)" -lt "$(grep -n "^== $em/r.sh" <<<"$out" | cut -d: -f1)" ] || die "読み手が e1.sh より先に終わった: $out"
grep -q "^| $em/r.sh | ok |" <<<"$out" || die "読み手が表に ok と出ない: $out"
# emitters を1本も渡さない回は、読み手に ANDON_EMITTED を渡さない（読み手が自分で走らせる）
out=$(ANDON_TEST_EMIT_READER="$em/r.sh" GITHUB_ACTIONS=false bash tests/lib/run-tests.sh "$em/r.sh" "$em/a.sh")
grep -qx 'emitted=' <<<"$out" || die "emitters が無い回に ANDON_EMITTED が渡った: $out"
# 既定の読み手は tests/schema.sh で、emitters の並びをそこから読む
[ "$(bash tests/schema.sh --emitters | grep -c '^tests/andon-.*\.sh$')" -ge 9 ] || die "tests/schema.sh --emitters が emitters を出さない"
while IFS= read -r e; do [ -f "$e" ] || die "tests/schema.sh --emitters の $e が無い"; grep -q 'ANDON_EMIT_DIR' "$e" || die "$e が ANDON_EMIT_DIR に写さない"; done < <(bash tests/schema.sh --emitters)
ok "run-tests: 読み手（tests/schema.sh）は同じ回の emitters が写したものを読み、回し直さない。emitters を待ってから起動する"
ok "run-tests: 出力を1本ずつまとめ、所要時間の表・skip・落ちたときの exit 1"

# 2b. cpus: 並べる数の既定は cgroup v2 の cpu.max（quota ÷ period の切り上げ、1 以上）。無い・読めない・max なら nproc
np=$(nproc)
cpus() { ANDON_CPU_MAX="$1" bash tests/lib/cpus.sh; }
printf '800000 100000\n' >"$tmp/cpu8"; [ "$(cpus "$tmp/cpu8")" = 8 ] || die "cpu.max 800000 100000 で 8 にならない: $(cpus "$tmp/cpu8")"
printf '150000 100000\n' >"$tmp/cpu2"; [ "$(cpus "$tmp/cpu2")" = 2 ] || die "cpu.max 150000 100000 で 2（切り上げ）にならない: $(cpus "$tmp/cpu2")"
printf '120000 100000\n' >"$tmp/cpu12"; [ "$(cpus "$tmp/cpu12")" = 2 ] || die "cpu.max 120000 100000 で 2（四捨五入でなく切り上げ）にならない: $(cpus "$tmp/cpu12")"
printf '1000 100000\n' >"$tmp/cpu1"; [ "$(cpus "$tmp/cpu1")" = 1 ] || die "cpu.max 1000 100000 で 1 にならない: $(cpus "$tmp/cpu1")"
printf 'max 100000\n' >"$tmp/cpumax"; [ "$(cpus "$tmp/cpumax")" = "$np" ] || die "cpu.max max で nproc（$np）にならない: $(cpus "$tmp/cpumax")"
[ "$(cpus "$tmp/no-such")" = "$np" ] || die "cpu.max が無いとき nproc（$np）にならない: $(cpus "$tmp/no-such")"
mkdir "$tmp/cpudir"; [ "$(cpus "$tmp/cpudir")" = "$np" ] || die "cpu.max が読めないとき nproc（$np）にならない: $(cpus "$tmp/cpudir")"
# run-tests は ANDON_TEST_JOBS が無ければ cpus.sh の数、あればそちら。schema.sh も同じ決め方を使う
printf 'exit 0\n' >"$tmp/e.sh"
printf '300000 100000\n' >"$tmp/cpu3"
env -u ANDON_TEST_JOBS ANDON_CPU_MAX="$tmp/cpu3" GITHUB_ACTIONS=false GITHUB_STEP_SUMMARY="$tmp/sum3" bash tests/lib/run-tests.sh "$tmp/e.sh" >/dev/null
grep -q '（並べる数 3）' "$tmp/sum3" || die "ANDON_TEST_JOBS が無いのに cpu.max の数で並べない: $(cat "$tmp/sum3")"
ANDON_TEST_JOBS=5 ANDON_CPU_MAX="$tmp/cpu3" GITHUB_ACTIONS=false GITHUB_STEP_SUMMARY="$tmp/sum5" bash tests/lib/run-tests.sh "$tmp/e.sh" >/dev/null
grep -q '（並べる数 5）' "$tmp/sum5" || die "ANDON_TEST_JOBS が cpu.max に勝たない: $(cat "$tmp/sum5")"
grep -q 'bash tests/lib/cpus.sh' tests/schema.sh || die "tests/schema.sh が tests/lib/cpus.sh で並べる数を決めない"
grep -q 'nproc' tests/lib/cpus.sh || die "下の否定の grep が何も見ていない（cpus.sh に nproc が無い）"
code=$(grep -hvE '^[[:space:]]*#' tests/schema.sh tests/lib/run-tests.sh)
grep -q 'cpus.sh' <<<"$code" || die "下の否定の grep が何も見ていない（注釈を外した schema.sh・run-tests.sh に cpus.sh が無い）"
grep -q 'nproc' <<<"$code" && die "tests/schema.sh か run-tests.sh が nproc を直に打つ（決め方は tests/lib/cpus.sh の1か所）"
ok "cpus: 並べる数の既定は cpu.max から（8・2・1、max・無い・読めないは nproc）。ANDON_TEST_JOBS が勝ち、schema.sh も同じ決め方"

# 3. run: 同時に走るのは1本だけ。2本目は鍵（flock）が外れるまで理由を1行出して待ち、1本目が終わってから走る。
#    鍵を持つのは検査を待つ runner（tests/run が exec した run-tests.sh）で、親だけが落ちて鍵が外れることは無い。
#    runner は鍵を検査に渡さないので、検査が裏に残したプロセスが生きていても次の回は走る。写しで本物の run-tests.sh に偽の検査を走らせる
r="$tmp/run"
mkdir -p "$r/tests/lib"
cp tests/run "$r/tests/run"
cp tests/lib/run-tests.sh tests/lib/cpus.sh "$r/tests/lib/"
cat >"$r/tests/x.sh" <<'EOF'
d=$RUN_DIR
echo "start $RUN_ID" >>"$d/log"
echo "$PPID" >"$d/runner-$RUN_ID"
sleep 30 </dev/null >/dev/null 2>&1 &
echo $! >"$d/daemon-$RUN_ID"
for _ in $(seq 600); do [ -e "$d/release-$RUN_ID" ] && break; sleep 0.05; done
echo "end $RUN_ID" >>"$d/log"
exit "${RUN_EXIT:-0}"
EOF
trap 'kill $(cat "$r"/daemon-* 2>/dev/null) 2>/dev/null; rm -rf "$tmp"' EXIT
waitfor() { local _; for _ in $(seq 200); do "$@" && return 0; sleep 0.05; done; return 1; } # 10 秒まで
b_waits_or_runs() { grep -qs '走っている。終わるまで待つ' "$r/b.out" || grep -qsx 'start b' "$r/log"; }
# ANDON_BIN: run-tests が並べる前に mise install を打たないように
run=(env ANDON_TEST_LOCK="$r/lock" RUN_DIR="$r" ANDON_BIN=unused GITHUB_ACTIONS=false bash "$r/tests/run")
RUN_ID=a "${run[@]}" >"$r/a.out" 2>&1 &
pa=$!
waitfor grep -qsx 'start a' "$r/log" || die "run: 1本目が検査を起動しない: $(cat "$r/a.out")"
[ "$(cat "$r/runner-a")" = "$pa" ] || die "run: 検査を待つ runner（pid $(cat "$r/runner-a")）が tests/run（pid $pa）でない（親だけが落ちると鍵が外れる）"
[ "$(cat "$r/lock")" = "pid $pa $r" ] || die "run: 鍵のファイルに鍵を持つ回の控えが無い: $(cat "$r/lock")"
RUN_ID=b RUN_EXIT=3 "${run[@]}" >"$r/b.out" 2>&1 &
pb=$!
waitfor b_waits_or_runs || die "run: 2本目が待ちも走りもしない: $(cat "$r/b.out")"
sleep 0.3
! grep -qx 'start b' "$r/log" || die "run: 1本目が走っている間に2本目が走った（鍵を取っていない）: $(cat "$r/log")"
[ "$(grep -c . "$r/b.out")" = 1 ] || die "run: 待つときの理由が1行でない: $(cat "$r/b.out")"
grep -qF "tests/run: ほかの tests/run（pid $pa " "$r/b.out" || die "run: 待つ理由に鍵を持つ回の pid が無い: $(cat "$r/b.out")"
touch "$r/release-a"
wait "$pa" || die "run: 1本目が 0 で終わらない: $(cat "$r/a.out")"
kill -0 "$(cat "$r/daemon-a")" || die "run: 前提が崩れた: 1本目の検査が裏に残したプロセスが生きていない（鍵を渡さないことを確かめられない）"
waitfor grep -qx 'start b' "$r/log" || die "run: 1本目が終わっても（裏のプロセスが生きていると）2本目が走らない: $(cat "$r/log")"
[ "$(cat "$r/log")" = "$(printf 'start a\nend a\nstart b')" ] || die "run: 1本目が終わる前に2本目が走った: $(cat "$r/log")"
touch "$r/release-b"
set +e
wait "$pb"
st=$?
set -e
[ "$st" = 1 ] || die "run: 検査が落ちたのに run-tests の終了コード 1 を伝えない（exit $st）"
grep -qF '| tests/x.sh | FAIL(3) |' "$r/b.out" || die "run: 2本目の表に検査の FAIL(3) が無い: $(cat "$r/b.out")"
ok "run: 2本目は理由を1行出して1本目が終わるまで待つ。鍵は検査を待つ runner が持ち、検査に渡さない。終了コードは run-tests のまま"

# 3c. run <tests/x.sh>...: 渡した検査だけを、ほかの回と同じ鍵を取り、標準入力を閉じて走らせ、表を出す。検査の名前を渡して使い方で
#     断られた形、--changed のあとにファイルを渡して base と読まれた形、端末の標準入力のまま直に回して止まった形を写す。
#     上の 3 と同じ写しに、受けた標準入力を書く検査 y.sh を足す（x.sh は走らないことを見る）。パスは打った所から読むので、写しの根で打つ
cat >"$r/tests/y.sh" <<'EOF'
echo "start y" >>"$RUN_DIR/log"
echo "stdin=[$(cat)]" >"$RUN_DIR/stdin"
EOF
: >"$r/log"
# 鍵を検査の側から持つ（ほかの回が走っている形）。裏に起動する tests/run には持った fd を渡さない（渡すと閉じても鍵が外れない）
exec {held}>>"$r/lock"
flock -n "$held" || die "run <file>: 前提が崩れた: 写しの鍵を取れない"
echo "pid $$ $r" >"$r/lock"
(exec {held}>&- && cd "$r" && exec "${run[@]}" tests/y.sh) >"$r/c.out" 2>&1 <<<"keyboard" &
pc=$!
waitfor grep -qs '走っている。終わるまで待つ' "$r/c.out" || die "run <file>: ほかの回が鍵を持つのに待つ理由を出さない（鍵を取っていない）: $(cat "$r/c.out")"
sleep 0.3
! grep -qx 'start y' "$r/log" || die "run <file>: ほかの回が鍵を持つ間に検査が走った（鍵を取っていない）: $(cat "$r/log")"
exec {held}>&-
wait "$pc" || die "run <file>: 渡した検査が通るのに 0 で終わらない: $(cat "$r/c.out")"
[ "$(cat "$r/log")" = 'start y' ] || die "run <file>: 渡した検査だけが1回走っていない（x.sh も走ったか、走らない）: $(cat "$r/log")"
[ "$(cat "$r/stdin")" = 'stdin=[]' ] || die "run <file>: 検査の標準入力が閉じていない（端末の入力を読む）: $(cat "$r/stdin")"
grep -qF '| tests/y.sh | ok |' "$r/c.out" || die "run <file>: 1本ごとの表に渡した検査の行が無い: $(cat "$r/c.out")"
grep -qF '| tests/x.sh |' "$r/c.out" && die "run <file>: 表に渡していない検査の行がある: $(cat "$r/c.out")"
grep -qF '| tests/y.sh |' "$r/c.out" || die "上の否定の grep が何も見ていない（表に渡した検査の行が無い）"
# 打った所から読む。tests/ の中から名前だけで渡しても、外から絶対パスで渡しても同じ検査。重ねて渡しても1回
: >"$r/log"
(cd "$r/tests" && env ANDON_TEST_LOCK="$r/lock" RUN_DIR="$r" ANDON_BIN=unused GITHUB_ACTIONS=false bash ./run y.sh "$r/tests/y.sh" ../tests/y.sh) \
  >"$r/d.out" 2>&1 </dev/null || die "run <file>: tests/ の中から名前で渡した検査が走らない: $(cat "$r/d.out")"
[ "$(cat "$r/log")" = 'start y' ] || die "run <file>: 同じ検査を重ねて渡すと1回でない: $(cat "$r/log")"
# 断る形: 終了コード 2 と理由の1行。鍵を取る前に断る（ほかの回を待たない。鍵を持ったまま打ち、待てば timeout で落ちる）
refused() { # refused <理由の断片> <引数>...
  local want=$1 out st
  shift
  set +e
  out=$(cd "$r" && timeout 10 "${run[@]}" "$@" 2>&1 </dev/null {held}>&-)
  st=$?
  set -e
  [ "$st" = 2 ] || die "run $*: 終了コード 2 で断らない（exit $st）: $out"
  grep -qF "$want" <<<"$out" || die "run $*: 断る理由に「$want」が無い: $out"
}
exec {held}>>"$r/lock"
flock -n "$held" || die "run <file>: 前提が崩れた: 写しの鍵を取れない"
: >"$r/log"
refused 'tests/run: --changed のあとの tests/y.sh は base（commit）として読む。検査を1本だけ回すなら --changed を付けずに tests/run tests/y.sh と渡す' --changed tests/y.sh
refused 'tests/run: --changed のあとの nope が commit でない' --changed nope
refused 'tests/run: --changed のあとに渡せるのは <base> の1つだけ' --changed HEAD tests/y.sh
refused 'tests/run: tests/nope.sh が無い' tests/nope.sh
# 空の引数は全部の回にも --changed にも読まない（前は先頭の空の引数で、渡した検査を捨てて全部を回した）
refused 'tests/run: 空の引数は渡せない' ''
refused 'tests/run: 空の引数は渡せない' '' tests/y.sh
refused 'tests/run: 空の引数は渡せない' tests/y.sh ''
refused 'tests/run: tests/lib/cpus.sh は検査でない' tests/lib/cpus.sh
refused 'tests/run: tests/run は検査でない' tests/run
refused 'tests/run: 検査のファイルと --changed は混ぜて渡せない' tests/y.sh --changed
refused 'tests/run: 検査のファイルと --only は混ぜて渡せない' tests/y.sh --only z
refused 'tests/run [--changed [<base>] | <tests/x.sh>...]' --help
exec {held}>&-
[ ! -s "$r/log" ] || die "run: 断った形で検査が走った: $(cat "$r/log")"
# 理由の照らしが合わないと落ちること（refused が何も見ていなくても通らない）
(refused 'この文は出ない' tests/nope.sh) 2>/dev/null && die "上の refused が断る理由を照らしていない"
ok "run <file>: 渡した検査だけを同じ鍵で待って走らせ、標準入力を閉じ、表を出す。--changed のあとのファイル・検査でないもの・混ぜた引数は理由を1行出して 2 で断る"

# 3b. run --changed: 地図の側を変えていなければ（文書だけ・製品の Go のファイル1つだけ）verify-andon.sh に ANDON_VERIFY_SHAPE=1 を渡し、
#     地図の側が混ざれば代わりに ANDON_VERIFY_CHANGED=1 と ANDON_VERIFY_NOSELF=1 を渡す（関係する場面だけを回し、自分の確かめは回さない。ADR-0078 決めたこと 11）。
#     外から渡った値は打ち消す（全部の回と名指した回を軽くしない）。写しの repo で、受けた値を書く偽の verify-andon.sh を走らせる
v="$tmp/vrun" vo="$tmp/vrun-out" # 鍵と出力は写しの repo の外に置く（中に置くと未追跡の変えたものに数えられる）
mkdir -p "$v/tests/lib" "$vo"
cp tests/run "$v/tests/run"
cp tests/lib/run-tests.sh tests/lib/cpus.sh tests/lib/scope.sh tests/lib/image-scope.sh "$v/tests/lib/"
printf '%s\n' 'echo "shape=${ANDON_VERIFY_SHAPE:-}" >"$VRUN_OUT"' 'echo "changed=${ANDON_VERIFY_CHANGED:-} noself=${ANDON_VERIFY_NOSELF:-}" >"$VRUN_OUT.env"' >"$v/tests/verify-andon.sh"
# 前からある道のスクリプト（ADR-0078 受け入れ条件 7 の「道のスクリプトを 1 つ変えた木」で変える）
mkdir -p "$v/.claude/skills/verify-andon/scripts/journeys" && echo ': gate' >"$v/.claude/skills/verify-andon/scripts/journeys/gate.sh"
git -C "$v" init -q
git -C "$v" -c user.name=t -c user.email=t@example.com add -A
git -C "$v" -c user.name=t -c user.email=t@example.com commit -qm base
git -C "$v" update-ref refs/remotes/origin/main HEAD # verify-andon.sh が比べる base（origin/main との分かれ目）
# CI は ANDON_VERIFY_BASE に PR の base を入れる。写しの repo には無い commit なので、場面ごとに渡すときだけ渡す
# venv: 偽の verify-andon.sh が受けた ANDON_VERIFY_CHANGED と ANDON_VERIFY_NOSELF（走らなければ空）
venv() { cat "$vo/got.env" 2>/dev/null || true; }
vrun() { rm -f "$vo/got.env"; env -u ANDON_VERIFY_BASE ANDON_TEST_LOCK="$vo/lock" VRUN_OUT="$vo/got" ANDON_BIN=unused GITHUB_ACTIONS=false "$@" >"$vo/out" 2>&1 || die "run --changed が落ちた: $(cat "$vo/out")"; }
echo doc >"$v/AGENTS.md"
# 外から場面を絞る値と自分の確かめを飛ばす値を渡しても、地図の側を変えていない回は地図の形だけを渡し、ほかの2つは渡さない
rm -f "$vo/got"; vrun env ANDON_VERIFY_CHANGED=1 ANDON_VERIFY_NOSELF=1 bash "$v/tests/run" --changed HEAD
[ "$(cat "$vo/got" 2>/dev/null)" = shape=1 ] || die "run --changed: AGENTS.md だけで verify-andon.sh に地図の形だけを渡さない: $(cat "$vo/got" 2>/dev/null) $(cat "$vo/out")"
[ "$(venv)" = 'changed= noself=' ] || die "run --changed: AGENTS.md だけの回に、外から渡った ANDON_VERIFY_CHANGED・ANDON_VERIFY_NOSELF を渡す: $(venv)"
grep -qF 'verify-andon.sh は地図の形だけ（--shape）' "$vo/out" || die "run --changed: 地図の形だけにした理由の行が無い: $(cat "$vo/out")"
grep -qF ': 1 個 → 走らせる: tests/verify-andon.sh' "$vo/out" || die "run --changed: 前提が崩れた: 変えたものが AGENTS.md の1個でない: $(cat "$vo/out")"
rm "$v/AGENTS.md"
# 製品の Go のファイル1つだけの木（ADR-0078 受け入れ条件 7）
mkdir -p "$v/internal/x" && echo 'package x' >"$v/internal/x/x.go"
rm -f "$vo/got"; vrun bash "$v/tests/run" --changed HEAD
grep -qF '変えたもの（' "$vo/out" && grep -qF '）: 1 個 → 走らせる: ' "$vo/out" || die "run --changed: 前提が崩れた: 変えたものが internal/x/x.go の1個でない: $(cat "$vo/out")"
[ "$(cat "$vo/got" 2>/dev/null)" = shape=1 ] || die "run --changed: 製品の Go のファイル1つだけで verify-andon.sh に地図の形だけを渡さない: $(cat "$vo/got" 2>/dev/null) $(cat "$vo/out")"
grep -qF 'から地図の側を変えていない' "$vo/out" || die "run --changed: 製品の Go のファイル1つだけの回に、地図の形だけにした理由の行が無い: $(cat "$vo/out")"
[ "$(venv)" = 'changed= noself=' ] || die "run --changed: 製品の Go のファイル1つだけの回に、場面を絞る値か自分の確かめを飛ばす値を渡す: $(venv)"
rm "$v/internal/x/x.go"
# 道のスクリプトを 1 つ変えた木（ADR-0078 受け入れ条件 7）: 地図の形だけにせず、変えたものに関係する場面だけを回させ（ANDON_VERIFY_CHANGED=1。
# PR の CI と同じ選び方）、検査の自分の確かめは回させない（ANDON_VERIFY_NOSELF=1）
echo ': x' >>"$v/.claude/skills/verify-andon/scripts/journeys/gate.sh"
rm -f "$vo/got"; vrun bash "$v/tests/run" --changed HEAD
grep -qF ': 1 個 → 走らせる: ' "$vo/out" || die "run --changed: 前提が崩れた: 変えたものが道のスクリプト1個でない: $(cat "$vo/out")"
[ "$(cat "$vo/got" 2>/dev/null)" = shape= ] || die "run --changed: 道のスクリプトを1つ変えた木で地図の形だけにする: $(cat "$vo/got" 2>/dev/null) $(cat "$vo/out")"
[ "$(venv)" = 'changed=1 noself=1' ] || die "run --changed: 道のスクリプトを1つ変えた木で、関係する場面だけ（ANDON_VERIFY_CHANGED=1）と自分の確かめを回さない（ANDON_VERIFY_NOSELF=1）を渡さない: $(venv) $(cat "$vo/out")"
grep -qF 'verify-andon.sh は変えたものに関係する場面だけを回し、自分の確かめは回さない' "$vo/out" || die "run --changed: 道のスクリプトを1つ変えた木に、場面を絞った理由の行が無い: $(cat "$vo/out")"
git -C "$v" checkout -q -- .claude/skills/verify-andon/scripts/journeys/gate.sh
# 地図の側（ここでは verify-andon.sh）が混ざれば、外から値を渡しても地図の形だけにせず、関係する場面を自分の確かめなしで回させる
echo '# x' >>"$v/tests/verify-andon.sh"
rm -f "$vo/got"; vrun env ANDON_VERIFY_SHAPE=1 bash "$v/tests/run" --changed HEAD
[ "$(cat "$vo/got" 2>/dev/null)" = shape= ] || die "run --changed: 地図の側が混ざっても（外から値を渡すと）地図の形だけにする: $(cat "$vo/got" 2>/dev/null) $(cat "$vo/out")"
grep -qF 'verify-andon.sh は地図の形だけ' "$vo/out" && die "run --changed: 地図の側が混ざるのに地図の形だけの行を出す: $(cat "$vo/out")"
[ "$(venv)" = 'changed=1 noself=1' ] || die "run --changed: verify-andon.sh を変えた回に、関係する場面だけと自分の確かめを回さないを渡さない: $(venv)"
# 全部の回と名指した回は、外から渡った値で軽くしない（全部を回したいときは名指す。ADR-0078 決めたこと 11）
rm -f "$vo/got"; vrun env ANDON_VERIFY_SHAPE=1 ANDON_VERIFY_CHANGED=1 ANDON_VERIFY_NOSELF=1 bash "$v/tests/run"
[ "$(cat "$vo/got" 2>/dev/null)" = shape= ] || die "run（全部）: 外から渡った値で地図の形だけにする: $(cat "$vo/got" 2>/dev/null)"
[ "$(venv)" = 'changed= noself=' ] || die "run（全部）: 外から渡った値で場面を絞るか自分の確かめを飛ばす: $(venv)"
rm -f "$vo/got"; vrun env ANDON_VERIFY_SHAPE=1 ANDON_VERIFY_CHANGED=1 ANDON_VERIFY_NOSELF=1 bash "$v/tests/run" "$v/tests/verify-andon.sh"
[ "$(cat "$vo/got" 2>/dev/null)" = shape= ] && [ "$(venv)" = 'changed= noself=' ] \
  || die "run tests/verify-andon.sh（名指し）: 外から渡った値で軽くする: $(cat "$vo/got" 2>/dev/null) $(venv) $(cat "$vo/out")"
# 確かめの読み方が受けた値を見分けること（venv が何も読まずに空の形で通らない）
printf '%s\n' 'changed=1 noself=1' >"$vo/got.env"
[ "$(venv)" = 'changed=1 noself=1' ] || die "venv が偽の verify-andon.sh の書いた値を読まない"
# ASCII の外の字を含む地図の側のパス（git が引用符で包む形）も地図の側に数える。commit した変更と未追跡のファイルの両方で見る
gv0() { git -C "$v" -c user.name=t -c user.email=t@example.com "$@"; }
gv0 checkout -q -- tests/verify-andon.sh
echo '# x' >"$v/tests/lib/日.sh"
rm -f "$vo/got"; vrun bash "$v/tests/run" --changed HEAD
[ "$(cat "$vo/got" 2>/dev/null)" = shape= ] || die "run --changed: 未追跡の tests/lib/日.sh を地図の側と読まずに地図の形だけにする: $(cat "$vo/got" 2>/dev/null) $(cat "$vo/out")"
gv0 add tests/lib/日.sh && gv0 commit -qm lib
rm -f "$vo/got"; vrun bash "$v/tests/run" --changed HEAD
[ "$(cat "$vo/got" 2>/dev/null)" = shape= ] || die "run --changed: commit した tests/lib/日.sh を地図の側と読まずに地図の形だけにする: $(cat "$vo/got" 2>/dev/null) $(cat "$vo/out")"
gv0 reset -q --hard HEAD~1
echo '# x' >>"$v/tests/verify-andon.sh"
# 判定は verify-andon.sh が比べる base（ANDON_VERIFY_BASE か origin/main との分かれ目）からの変えたもので決める。
# <base> を狭めて渡しても（枝で地図の側を commit したあと、文書だけを直して --changed HEAD）、深い段を飛ばさない
gv() { git -C "$v" -c user.name=t -c user.email=t@example.com "$@"; }
gv add -A && gv commit -qm map
echo doc2 >"$v/AGENTS.md"
rm -f "$vo/got"; vrun bash "$v/tests/run" --changed HEAD
grep -qF ': 1 個 → 走らせる: tests/verify-andon.sh' "$vo/out" || die "run --changed HEAD: 前提が崩れた: 渡した base からの変えたものが AGENTS.md の1個でない: $(cat "$vo/out")"
[ "$(cat "$vo/got" 2>/dev/null)" = shape= ] || die "run --changed HEAD: 枝に地図の側の commit があるのに、渡した base からの文書だけで地図の形だけにする: $(cat "$vo/got" 2>/dev/null)"
rm -f "$vo/got"; vrun bash "$v/tests/run" --changed HEAD~1
[ "$(cat "$vo/got" 2>/dev/null)" = shape= ] || die "run --changed HEAD~1: 地図の側の commit を含む範囲で地図の形だけにする: $(cat "$vo/got" 2>/dev/null)"
rm -f "$vo/got"; vrun env ANDON_VERIFY_BASE="$(gv rev-parse HEAD)" bash "$v/tests/run" --changed HEAD
[ "$(cat "$vo/got" 2>/dev/null)" = shape=1 ] || die "run --changed: verify-andon.sh の base（ANDON_VERIFY_BASE）からは文書だけなのに全部を回す: $(cat "$vo/got" 2>/dev/null) $(cat "$vo/out")"
# verify-andon.sh の base が読めない（写しに無い commit）なら、差分を取れないので全部を回す（未追跡のファイルだけで決めない）
rm -f "$vo/got"; vrun env ANDON_VERIFY_BASE=0123456789abcdef0123456789abcdef01234567 bash "$v/tests/run" --changed HEAD
[ "$(cat "$vo/got" 2>/dev/null)" = shape= ] || die "run --changed: verify-andon.sh の base が読めないのに地図の形だけにする: $(cat "$vo/got" 2>/dev/null)"
gv update-ref -d refs/remotes/origin/main
rm -f "$vo/got"; vrun bash "$v/tests/run" --changed HEAD
[ "$(cat "$vo/got" 2>/dev/null)" = shape= ] || die "run --changed: origin/main が無く verify-andon.sh の base を決められないのに地図の形だけにする: $(cat "$vo/got" 2>/dev/null)"
ok "run --changed: 文書だけの木と製品の Go のファイル1つだけの木では verify-andon.sh に地図の形だけ（ANDON_VERIFY_SHAPE=1）を渡し、道のスクリプトを1つ変えた木と地図の側が混ざる回には関係する場面だけ（ANDON_VERIFY_CHANGED=1）と自分の確かめを回さない（ANDON_VERIFY_NOSELF=1）を渡し、全部の回と名指した回では外から渡った値を打ち消す"

# 4. isolation: 番兵に数千のファイルを書かれても、出力はフォルダごとの件数のまとめで1画面に収まり、全部の差分はファイルに残る。
#    まとめに隠れずに、別の置き場への小さな書き込みと読んだファイルも出る。go test を偽の go に替えて、tests/isolation を回す。
#    偽の go は、mise の shim が番兵の HOME へ go を入れ直した形（2000 のファイル）・60 のフォルダへの書き込み・
#    mise と同じ上のフォルダ（XDG_DATA_HOME）の別の置き場への1ファイル・セルの repo の根の1ファイルの書き換え・番兵の1ファイルの読みをする。
#    偽の mise は go の場所だけを答え、偽の kanban は何もしない。
#    CI の形（GITHUB_ACTIONS=true）で回す: 一時の置き場は job と一緒に消えるので、全部の差分を畳んだ group でログにも出す。
#    GITHUB_STEP_SUMMARY は外す（入れ子の run-tests.sh が、在りもしない検査の表を job の summary に足さないように）
iso=$tmp/iso
mkdir -p "$iso/bin" "$iso/tmp"
cat >"$iso/bin/go" <<'EOF'
#!/usr/bin/env bash
case "$1" in
  env) echo /nonexistent ;;
  test)
    d=$HOME/.local/share/mise/installs/go/9.9.9/src
    mkdir -p "$d" && (cd "$d" && seq 2000 | sed 's/$/.go/' | xargs touch)
    for i in $(seq 60); do mkdir -p "$HOME/.cache/many/d$i" && : >"$HOME/.cache/many/d$i/f"; done
    mkdir -p "$XDG_DATA_HOME/andon" && echo '{}' >"$XDG_DATA_HOME/andon/state.json"
    echo x >>"$ANDON_WORKSPACE/AGENTS.local.md"
    cat "$HOME/.claude/CLAUDE.md" >/dev/null ;;
esac
EOF
printf '#!/usr/bin/env bash\n[ "$1 $2" = "which go" ] || exit 1\necho "$(dirname "$0")/go"\n' >"$iso/bin/mise"
printf '#!/usr/bin/env bash\nexit 0\n' >"$iso/bin/kanban"
chmod +x "$iso/bin/go" "$iso/bin/mise" "$iso/bin/kanban"
set +e
env -u GITHUB_STEP_SUMMARY PATH="$iso/bin:$PATH" TMPDIR="$iso/tmp" GITHUB_ACTIONS=true \
  bash tests/isolation tests/no-such-test.sh >"$iso/out" 2>&1
st=$?
set -e
# seen は畳んだ group の外（ログを開いて目に入る行）。まとめの確かめは seen だけを見る（group の中の全部の差分に当てない）。
# die で出すのは seen だけで、入れ子の run-tests.sh の ::error の行も外す（ci.sh が落ちたときに、在りもしない検査の注記を CI に出さない）
awk '/^::group::/ { g = 1; next } /^::endgroup::/ { g = 0; next } !g' "$iso/out" >"$iso/seen"
outside() { local s; s=$(grep -v '^::' "$iso/seen") || true; printf '%s' "${s:0:3000}"; }
inside() { awk '/^::group::全部の差分/ { g = 1; next } /^::endgroup::/ { g = 0 } g' "$iso/out"; }
if grep -q 'atime が動かない' "$iso/seen"; then
  echo "skip isolation のまとめ（一時の置き場の atime が動かない。$(grep 'atime が動かない' "$iso/seen")）"
else
  [ "$st" = 1 ] || die "isolation: 番兵に書いても 1 で終わらない（exit $st）: $(outside)"
  lines=$(wc -l <"$iso/seen")
  [ "$lines" -le 60 ] || die "isolation: 番兵に 2000 のファイルを書かれた出力が、畳んだ group の外に $lines 行（60 行を超え、どこに書いたかが1画面で分からない）: $(outside)"
  grep -qF 'FAIL 検査が番兵（セルの本物の代わり）に書いた: ' "$iso/seen" || die "isolation: 書いたことの見出しが無い: $(outside)"
  # 60 のフォルダは 40 か所を超えるので、そのフォルダだけを1つ上（./home/.cache/many）にまとめる。
  # ほかの置き場は細かいまま出す（mise と同じ上のフォルダの andon の1ファイルが、mise の塊に溶けない）。「ほか」にも隠さない
  grep -q '\./home/\.cache/many/d[0-9]' "$iso/seen" && die "isolation: か所の多いフォルダを1つ上にまとめない: $(outside)"
  grep -q 'ほか .* か所' "$iso/seen" && die "isolation: まとめれば出せるか所を「ほか」に隠した: $(outside)"
  n=$(sed -nE 's|^  増えた +([0-9]+) .*  \./home/\.local/share/mise$|\1|p' "$iso/seen")
  [ -n "$n" ] && [ "$n" -ge 2000 ] || die "isolation: mise の置き場（./home/.local/share/mise）に増えた数が出ない（$n）: $(outside)"
  n=$(sed -nE 's|^  増えた +([0-9]+) .*  \./home/\.cache/many$|\1|p' "$iso/seen")
  [ -n "$n" ] && [ "$n" -ge 120 ] || die "isolation: 60 のフォルダ（./home/.cache/many）に増えた数が出ない（$n）: $(outside)"
  grep -qE '^  増えた +2  消えた +0  変わった +0  \./home/\.local/share/andon$' "$iso/seen" || die "isolation: mise と同じ上のフォルダの別の置き場への1ファイル（./home/.local/share/andon）が、mise の塊に溶けた: $(outside)"
  grep -qE '^  増えた +0  消えた +0  変わった +1  \./AGENTS\.local\.md$' "$iso/seen" || die "isolation: 1ファイルの書き換え（./AGENTS.local.md）がまとめに隠れた: $(outside)"
  grep -qxF '  ./home/.claude/CLAUDE.md' "$iso/seen" || die "isolation: 読んだファイルが出ない: $(outside)"
  keep=$(sed -n 's/^  全部の差分: //p' "$iso/seen")
  [ -n "$keep" ] && [ -s "$keep" ] || die "isolation: 全部の差分を残したファイルのパスが出ないか、ファイルが無い（$keep）: $(outside)"
  [ "$(sed -n 's/^  全部: //p' "$iso/seen")" = "$keep" ] || die "isolation: 読んだファイルの全部を、差分と同じファイルに残さない: $(outside)"
  [ "$(grep -cE '^> .*/installs/go/9\.9\.9/src/[0-9]+\.go( |$)' "$keep")" -ge 4000 ] || die "isolation: 残したファイルに全部の差分（2000 のファイルの stat と sha256）が無い: $(head -c 2000 "$keep")"
  grep -qxF './home/.claude/CLAUDE.md' "$keep" || die "isolation: 残したファイルに読んだファイルが無い"
  # CI では一時の置き場が job と一緒に消えるので、全部を畳んだ group でログにも出す。まとめは group の後ろ（ログの終わり）に出す
  [ "$(inside | grep -cE '^> .*/installs/go/9\.9\.9/src/[0-9]+\.go( |$)')" -ge 4000 ] && ins=$(inside) && grep -qxF './home/.claude/CLAUDE.md' <<<"$ins" \
    || die "isolation: CI（GITHUB_ACTIONS=true）で、全部の差分と読んだファイルを畳んだ group でログに出さない: $(outside)"
  [ "$(grep -n '^::endgroup::' "$iso/out" | tail -1 | cut -d: -f1)" -lt "$(grep -n '^FAIL 検査が番兵（セルの本物の代わり）に書いた: ' "$iso/out" | cut -d: -f1)" ] \
    || die "isolation: CI で、まとめが全部の差分の group より前にある（ログの終わりに出ない）: $(outside)"
  ok "isolation: 番兵に数千のファイルを書かれても、フォルダごとの件数のまとめは $lines 行。小さな書き込みと読んだファイルも出し、全部の差分はファイル（CI では畳んだ group にも）に残す"
fi

# 5. andon.sh の ANDON_BIN の名前: dispatcher は自分の実体の名前が andon のときだけ見回る（internal/otel の IsAndon）。
#    確かめ用に andon-check の名前で焼いて渡した形と、andon の名前の symlink が andon でない実体を指す形は、場面を回す前に
#    理由の1行で落ちる。andon の名前のファイル・andon の実体を指す andon の名前の symlink・ANDON_BIN の無い回（偽の go が焼く）は
#    今までどおり $andon を決める
ab=$tmp/andon-bin
mkdir -p "$ab/check" "$ab/ok" "$ab/link" "$ab/okl" "$ab/go" "$ab/t"
printf '#!/bin/sh\nexit 0\n' >"$ab/check/andon-check"
cp "$ab/check/andon-check" "$ab/ok/andon"
chmod +x "$ab/check/andon-check" "$ab/ok/andon"
ln -s "$ab/check/andon-check" "$ab/link/andon"
ln -s "$ab/ok/andon" "$ab/okl/andon"
mkdir -p "$ab/okl2" "$ab/rel"
ln -s "$ab/okl/andon" "$ab/okl2/andon" # symlink の symlink
ln -s ../ok/andon "$ab/rel/andon"      # 行き先を相対で書いた symlink
cat >"$ab/go/go" <<'EOF'
#!/bin/sh
# 偽の go: go build -o <out> ./cmd/andon の <out> に実行できるファイルを置く
while [ $# -gt 0 ]; do
  if [ "$1" = -o ]; then mkdir -p "$(dirname "$2")" && printf '#!/bin/sh\n' >"$2" && chmod +x "$2"; fi
  shift
done
EOF
chmod +x "$ab/go/go"
lib() { # lib <env の引数>...: その環境で tests/lib/andon.sh を読み、決まった $andon を出す。出力は $ab/out、終了コードは $ab/st
  set +e
  env "$@" bash -c 'tmp=$1; . "$2"; echo "andon=$andon"' _ "$ab/t" "$PWD/tests/lib/andon.sh" >"$ab/out" 2>&1 </dev/null
  echo "$?" >"$ab/st"
  set -e
}
reason='FAIL ANDON_BIN のファイルの名前が andon でない: '
lib ANDON_BIN="$ab/check/andon-check"
[ "$(cat "$ab/st")" = 1 ] || die "andon.sh: 名前が andon-check のファイルを ANDON_BIN に渡しても 1 で落ちない（exit $(cat "$ab/st")）: $(cat "$ab/out")"
grep -qF "$reason$ab/check/andon-check（実体 " "$ab/out" || die "andon.sh: 名前が andon でない理由の1行が無い: $(cat "$ab/out")"
grep -q '^andon=' "$ab/out" && die "andon.sh: 名前が andon でないのに \$andon を決めて先へ進む: $(cat "$ab/out")"
lib ANDON_BIN="$ab/link/andon"
[ "$(cat "$ab/st")" = 1 ] || die "andon.sh: andon の名前の symlink が andon-check の実体を指すのに 1 で落ちない（exit $(cat "$ab/st")）: $(cat "$ab/out")"
grep -qF "$reason$ab/link/andon（実体 $(readlink -f "$ab/check/andon-check")）" "$ab/out" || die "andon.sh: symlink の実体の名前が andon でない理由の1行が無い: $(cat "$ab/out")"
# $andon は symlink を辿った実体のパスにする。dispatcher は自分を実体のパスで起動し直すので、symlink のパスのままだと
# 起動の形を $andon と比べる場面（andon-dispatcher.sh の「シェルに替わった dispatcher を片付けて起動し直さない」）が狙いと別の理由で落ちる
real_ok=$(readlink -f "$ab/ok/andon")
for bin in "$ab/ok/andon" "$ab/okl/andon" "$ab/okl2/andon" "$ab/rel/andon"; do
  lib ANDON_BIN="$bin"
  [ "$(cat "$ab/st")" = 0 ] || die "andon.sh: 名前が andon の $bin を渡すと落ちる（exit $(cat "$ab/st")）: $(cat "$ab/out")"
  grep -qxF "andon=$real_ok" "$ab/out" || die "andon.sh: 名前が andon の $bin で、\$andon が実体のパス $real_ok でない: $(cat "$ab/out")"
  grep -qF "$reason" "$ab/out" && die "andon.sh: 名前が andon の $bin に名前の理由を出す: $(cat "$ab/out")"
done
lib -u ANDON_BIN PATH="$ab/go:$PATH"
[ "$(cat "$ab/st")" = 0 ] || die "andon.sh: ANDON_BIN の無い回が落ちる（exit $(cat "$ab/st")）: $(cat "$ab/out")"
grep -qxF "andon=$ab/t/andon-bin/andon" "$ab/out" || die "andon.sh: ANDON_BIN の無い回が焼いた andon を \$andon にしない: $(cat "$ab/out")"
grep -qF "$reason" "$ab/out" && die "andon.sh: ANDON_BIN の無い回に名前の理由を出す: $(cat "$ab/out")"
ok "andon.sh: 名前（と symlink の実体の名前）が andon でない ANDON_BIN は理由の1行で落ち、andon の名前のものと ANDON_BIN の無い回は今までどおり"
