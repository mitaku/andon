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
#     重い検査を除く全部と、変えたパスを見る重い検査。知らないパスでは全部（網は外さない: ADR-0032 決めたこと 2）。image.sh は image-scope と同じとき
pick() { printf '%s\n' "$@" | bash tests/lib/scope.sh | tr '\n' ' '; }
has() { grep -qw -- "$2" <<<"$1"; }
always='tests/agents-md.sh tests/ci.sh tests/public-selftest.sh tests/public.sh tests/readme.sh tests/shell-and.sh tests/shell-lint.sh tests/shell-sigpipe.sh tests/smoke.sh tests/tracked-elf.sh tests/verify-andon.sh tests/words-selftest.sh tests/words.sh '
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
[ "$(pick tests/adr-new)" = "$(with tests/adr-index.sh tests/adr-new.sh)" ] || die "ADR の番号を取る command で adr-new.sh だけを足さない（ADR-0055）: $(pick tests/adr-new)"
[ "$(pick CHANGELOG.md)" = "$(with tests/adr-index.sh)" ] || die "CHANGELOG.md で adr-index.sh だけを足さない（一覧の作り直し忘れ。ADR-0055）: $(pick CHANGELOG.md)"
# design.md に日付つきのオーナーの決定を足し、記録を足し忘れた PR は design.md だけに触る。adr-index.sh が記録を見る
[ "$(pick docs/design.md)" = "$(with tests/adr-index.sh tests/package.sh)" ] || die "design.md で adr-index.sh・package.sh が無い（日付つきのオーナーの決定の記録）: $(pick docs/design.md)"
# AGENTS.md だけの PR でも、表の形を見る agents-md.sh が走る（ADR-0035 受け入れ条件 10）。CI の文書だけの PR も同じ scope.sh で選ぶ
[ "$(printf '%s\n' AGENTS.md | bash tests/lib/docs-scope.sh)" = true ] || die "AGENTS.md だけが文書だけにならない"
has "$(pick AGENTS.md)" tests/agents-md.sh || die "AGENTS.md だけで agents-md.sh が無い: $(pick AGENTS.md)"
[ "$(pick AGENTS.md)" = "$(with tests/package.sh)" ] || die "AGENTS.md だけで、表の行を決めた文と比べる package.sh（節 18）だけを足さない: $(pick AGENTS.md)"
# REVIEW.md だけの PR（文書だけ）でも、地図の決まりの語を見る package.sh の節 60 が走る
[ "$(printf '%s\n' REVIEW.md | bash tests/lib/docs-scope.sh)" = true ] || die "REVIEW.md だけが文書だけにならない"
[ "$(pick REVIEW.md)" = "$(with tests/package.sh)" ] || die "REVIEW.md で package.sh だけを足さない: $(pick REVIEW.md)"
# tray/ は tests/*.sh が読まず、job tray が回す（ADR-0064）。いつもの分と、image に焼くので image.sh。検査（tray/test/）だけならいつもの分と、検査の置き場なので adr-index.sh
[ "$(pick tray/src/list.ts tray/bun.lock)" = "${always/tests\/ci.sh /tests/ci.sh tests/image.sh }" ] || die "tray/ だけ: $(pick tray/src/list.ts tray/bun.lock)"
[ "$(pick tray/test/upload.test.ts)" = "$(with tests/adr-index.sh)" ] || die "tray/test/ だけ: $(pick tray/test/upload.test.ts)"
# contract.md は schema.sh・package.sh。schema.sh を選んだら、読ませる emitters も並べる（schema.sh が1本ずつ回し直さない）
got=$(pick docs/contract.md)
for t in tests/package.sh tests/schema.sh $emitters; do has "$got" "$t" || die "contract.md で $t が無い: $got"; done
[ "$(wc -w <<<"$got")" -eq $(($(wc -w <<<"$always $emitters") + 2)) ] || die "contract.md でほかの検査まで足す: $got"
[ "$(pick docs/no-such-doc.md)" = "$(with tests/kanban.sh)" ] || die "消した文書で kanban.sh が無い: $(pick docs/no-such-doc.md)"
[ "$(pick tests/andon-gate.sh)" = "$(with tests/adr-index.sh tests/andon-gate.sh)" ] || die "触った test が無いか、ほかの検査まで足す: $(pick tests/andon-gate.sh)"
# 節 67 が読む tests/package/ の下・tests/package.sh・tests/lib/ の下を変えた PR だけが、節 67 のために package.sh を選ぶ（ADR-0093 決めたこと 3）。
# tests/ のほかの検査（シェルと、画面の検査などの台本）・Markdown・実行ファイルの adr-new は読まない
for p in tests/package.sh tests/package/01-names.sh tests/package/no-such.sh tests/package/x.py tests/package/x.mjs \
  tests/lib/andon.sh tests/lib/scope.sh tests/lib/image-scope.sh tests/lib/pty-probe.py tests/lib/no-such.sh; do
  has "$(pick $p)" tests/package.sh || die "節 67 が読む $p で package.sh を選ばない: $(pick $p)"
done
for p in tests/andon-gate.sh tests/host/screen.mjs tests/kanban/x.sh tests/process/x.sh tests/x.sh tests/x.py tests/host/x.ts tests/host/x.js tests/host/x.cjs \
  tests/README.md tests/adr-new tests/host/README.md; do
  has "$(pick $p)" tests/package.sh && die "節 67 が読まない $p で package.sh を選ぶ: $(pick $p)"
done
[ "$(pick tests/host/screen.mjs)" = "$(with tests/adr-index.sh tests/host.sh)" ] || die "tests/host/ で host.sh と adr-index.sh だけを足さない: $(pick tests/host/screen.mjs)"
[ "$(pick tests/package/01-names.sh)" = "$(with tests/adr-index.sh tests/package.sh)" ] || die "tests/package/ で package.sh が無い: $(pick tests/package/01-names.sh)"
# tests/isolation は、写し終えると写しの中の台本へ移ることを、書き込みを断るフックの検査が回して見る。
# 回し終えたときにその回の一時の置き場を持つプロセスを残さないことは isolation-reap.sh が回して見る
[ "$(pick tests/isolation)" = "$(with tests/adr-index.sh tests/isolation-reap.sh tests/tests-run-edit-hook.sh)" ] || die "tests/isolation で tests-run-edit-hook.sh と isolation-reap.sh と adr-index.sh だけを足さない: $(pick tests/isolation)"
[ "$(pick tests/run)" = "$(with tests/adr-index.sh tests/tests-run-edit-hook.sh)" ] || die "tests/run で tests-run-edit-hook.sh と adr-index.sh だけを足さない: $(pick tests/run)"
# yomiyasu の許可の一覧だけ: 正と突き合わせる package.sh を足すだけ。image.sh と重い検査は選ばない
got=$(pick .yomiyasu-words/allow.txt)
[ "$got" = "$(with tests/package.sh)" ] || die ".yomiyasu-words/ の一覧だけで package.sh だけを足さない: $got"
for t in tests/image.sh $heavy; do has "$got" "$t" && die ".yomiyasu-words/ の一覧だけで $t: $got"; done
[ "$(wc -w <<<"$(pick .yomiyasu-wordsx/allow.txt)")" -eq "$(ls tests/*.sh | wc -l)" ] || die ".yomiyasu-words/ でない名前の似た置き場で全部にならない"
grep -q tests/process.sh <<<"$(pick process/states/gate.yaml)" && ! grep -q tests/andon-issue.sh <<<"$(pick process/states/gate.yaml)" || die "埋め込まない状態の定義で process.sh を足すだけにならない: $(pick process/states/gate.yaml)"
[ "$(pick schema/process/state.schema.json)" = "$(with tests/image.sh tests/process.sh)" ] || die "schema/process/ で schema.sh まで足す: $(pick schema/process/state.schema.json)"
[ "$(pick internal/issue/issue_test.go)" = "$(with tests/adr-index.sh)" ] || die "Go のテストだけ: $(pick internal/issue/issue_test.go)"
[ "$(pick workflow_test.go cmd/kanban/main_test.go)" = "$(with tests/adr-index.sh)" ] || die "image に入らない Go のテストだけ: $(pick workflow_test.go)"
grep -q tests/image.sh <<<"$(pick package/lib/andon/x_test.go)" || die "package/ の下の _test.go で image.sh が無い"
n_all=$(ls tests/*.sh | wc -l)
for p in NEW go.mod mise.toml .github/workflows/tests.yml; do
  got=$(pick "$p")
  [ "$(wc -w <<<"$got")" -eq "$n_all" ] || die "$p（知らないパス・全部に効くもの）で全部にならない: $got"
done
[ "$(wc -w <<<"$(pick tests/lib/kanban.sh)")" -eq $((n_all - 1)) ] || die "tests/lib/kanban.sh で image.sh 以外の全部にならない"
grep -q tests/image.sh <<<"$(pick tests/lib/kanban.sh)" && die "image に関係しない tests/lib で image.sh"
grep -q tests/image.sh <<<"$(pick tests/lib/pty-probe.py)" || die "pty-probe.py で image.sh が無い"
[ "$(pick tests/lib/scope.sh tests/lib/docs-scope.sh)" = "$(with tests/adr-index.sh tests/package.sh)" ] || die "判定の道具で ci.sh と adr-index.sh と package.sh（節 67 が読む）のほかを足す: $(pick tests/lib/scope.sh)"
[ "$(pick image/apply-main.sh)" = "$(with tests/apply-main.sh)" ] || die "image/apply-main.sh で apply-main.sh だけを足さない: $(pick image/apply-main.sh)"
# 検証の skill の文と補助のスクリプトだけ（ADR-0035 受け入れ条件 9）: いつもの分と adr-index.sh だけ。語の検査と skill の形の検査を選び、image と重い検査は選ばない。
# adr-index.sh は、索引の「今の正」が skill の文を名指し、補助のスクリプトは検査の置き場なので足す（下の 1b の終わり）
got=$(pick $skill/SKILL.md $skill/features/gate.md $skill/scripts/journeys/gate.sh .agents/skills/verify-andon)
[ "$got" = "$(with tests/adr-index.sh)" ] || die "検証の skill の文と補助のスクリプトだけ: $got"
for t in tests/words.sh tests/verify-andon.sh; do has "$got" "$t" || die "検証の skill の文だけで $t が無い: $got"; done
for t in tests/image.sh $heavy; do has "$got" "$t" && die "検証の skill の文だけで $t: $got"; done
[ "$(pick .agents/skills/verify-andon)" = "$always" ] || die ".agents/skills/ だけ: $(pick .agents/skills/verify-andon)"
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
# 検査の置き場（gate.go の CheckPlaces に model/ を足したもの）の Markdown でないファイルだけを変えた回でも adr-index.sh を選ぶ。
# adr-index.sh は置き場の「ADR-NNNN 決めたこと N」を索引の行と照らすので、注釈だけを変える PR が手元で通って CI で落ちないように。
# glob は gate.go から読み、glob ごとに当たるパスを作って確かめる（CheckPlaces に足した glob を scope.sh が知らなければ落ちる）
places=$(sed -n '/^var CheckPlaces = \[\]string{/,/}/p' internal/gate/gate.go | grep -o '"[^"]*"' | tr -d '"')
[ "$(wc -l <<<"$places")" -ge 5 ] || die "internal/gate/gate.go の CheckPlaces から glob を読めない: $places"
# adr-index.sh が CheckPlaces に足す glob は model/** だけ（足す glob を変えたら、ここも直す）
grep -qF 'globs + ["model/**"]' tests/adr-index.sh || die "tests/adr-index.sh が CheckPlaces に足す glob が model/** だけでない"
while IFS= read -r g; do
  # **/ は 1 段の下（internal/x/）と、0 段（root）の両方を作る
  for p in "${g//\*\*\//internal/x/}" "${g//\*\*\//}"; do
    p=${p//\*\*/x.sh}
    p=${p//\*/x}
    has "$(pick "$p")" tests/adr-index.sh || die "検査の置き場 $g に当たる $p だけで adr-index.sh が無い: $(pick "$p")"
  done
done < <(printf '%s\n' "$places" 'model/**')
for p in tests/x.sh internal/x/x_test.go x_test.go workflow_test.go $skill/scripts/x.sh; do
  [ "$(pick "$p")" = "$(with tests/adr-index.sh)" ] || die "検査の置き場の $p だけで、いつもの分と adr-index.sh にならない: $(pick "$p")"
done
[ "$(pick tray/test/x.ts)" = "$(with tests/adr-index.sh)" ] || die "検査の置き場の tray/test/x.ts だけで、いつもの分と adr-index.sh にならない: $(pick tray/test/x.ts)"
# tests/ と .claude/skills/ の下は Markdown も足す。索引の「今の正」がそこの文書を名指し、消すか動かすだけでも adr-index.sh が落ちうる
for p in tests/README.md $skill/SKILL.md $skill/features/x.md .claude/skills/x/SKILL.md .claude/skills/x/run.sh; do
  [ "$(pick "$p")" = "$(with tests/adr-index.sh)" ] || die "tests/ か .claude/skills/ の下の $p だけで、いつもの分と adr-index.sh にならない: $(pick "$p")"
done
[ "$(pick tests/host/README.md)" = "$(with tests/adr-index.sh tests/host.sh)" ] || die "tests/host/README.md だけで、いつもの分と host.sh と adr-index.sh にならない: $(pick tests/host/README.md)"
# ほかの置き場の Markdown は adr-index.sh が読まない。置き場の外のコードと文書も選ばない
for p in tray/test/x.md tray/browser/x.md docs/image.md tray/src/list.ts .agents/skills/x/SKILL.md; do
  has "$(pick "$p")" tests/adr-index.sh && die "tests/ と .claude/skills/ の外の Markdown か置き場の外の $p で adr-index.sh: $(pick "$p")"
done
ok "scope: 検査の置き場の Markdown でないファイルと、tests/ と .claude/skills/ の下の全部で adr-index.sh を足し、ほかの Markdown と置き場の外では足さない"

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
# 知らない引数（消した --isolation-verify・空・2つ以上）は、終了コード 2 で断り、何も選ばない
for a in --isolation-verify '' --isolation=1 -h; do
  set +e; out=$(bash tests/lib/scope.sh "$a" <<<docs/image.md 2>/dev/null); rc=$?; set -e
  [ "$rc" = 2 ] && [ -z "$out" ] || die "scope.sh が知らない引数「$a」を断らない（$rc）: $out"
done
set +e; out=$(bash tests/lib/scope.sh --isolation --heavy <<<docs/image.md 2>/dev/null); rc=$?; set -e
[ "$rc" = 2 ] && [ -z "$out" ] || die "scope.sh が引数 2 つを断らない（$rc）: $out"
ok "scope: --heavy・--isolation・無しのほかの引数（消した --isolation-verify も）は、終了コード 2 で断り、何も選ばない"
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
# 選ぶ step は base（HEAD^1）との差分を読むので、履歴を全部取る
grep -qxF '          fetch-depth: 0' <<<"$job" || die "job isolation が履歴を全部取らない（base との差分を読めない）"
grep -qE '^[[:space:]]*fetch-depth: [1-9]' <<<'          fetch-depth: 2' || die "浅く取る形を見る grep が、浅く取る行に当たらない"
grep -qE '^[[:space:]]*fetch-depth: [1-9]' <<<"$job" && die "job isolation が浅く取る: $(grep -E 'fetch-depth' <<<"$job")"
# verify-andon.sh は回し方の切り替えを持たない（ADR-0080 決めたこと 6・8）。workflow は、どの job でも、注釈でも、
#   前の切り替えの環境の値（ANDON_VERIFY_*）と、消した scope.sh --isolation-verify の呼び出しを書かない
nouse='ANDON_VERIFY|isolation-verify'
for l in '            echo "ANDON_VERIFY_BASE=$(git rev-parse HEAD^1)" >>"$GITHUB_ENV"' '          ANDON_VERIFY_CHANGED: 1' \
  'env: { ANDON_VERIFY_SHAPE: 1 }' '          verify=$(git diff --name-only --no-renames HEAD^1 HEAD | bash tests/lib/scope.sh --isolation-verify)'; do
  grep -qE "$nouse" <<<"$l" || die "使わない値を探す grep が、その値を渡す行に当たらない: $l"
done
grep -nE "$nouse" .github/workflows/tests.yml && die "tests.yml が使わなくなった ANDON_VERIFY_* か --isolation-verify を書く"
ok "scope --isolation: 検査の土台では全部、tests/ の検査と置き場ではその検査、Go では smoke.sh を、job isolation が tests/isolation で回す"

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
# wait -n の空振り: bash の wait -n は、残りの子がちょうど終わると、子を返さずに 127 で帰ることがある（pid も置かない）。
# BASH_ENV で runner の wait を包み、1回おきに空振りさせる。runner は打ち直して、どの検査の結果も落とさない。
# 打ち直しても返らないとき（WAIT_MISS=all）は、終わりの無い待ちにせず、理由を1行出して 2 で終わる
cat >"$tmp/wait-miss" <<'EOF'
wait_calls=0
wait() {
  [ "${1:-} ${2:-}" = '-n -p' ] || { builtin wait "$@"; return; }
  wait_calls=$((wait_calls + 1))
  if [ "$WAIT_MISS" = all ] || [ $((wait_calls % 2)) = 1 ]; then
    echo miss >>"$WAIT_LOG"
    printf -v "$3" '' # 関数の中の unset は runner の局所の pid を外して前の値を見せるので、空にする
    return 127
  fi
  builtin wait "$@"
}
EOF
for m in odd all; do
  set +e
  out=$(BASH_ENV="$tmp/wait-miss" WAIT_MISS=$m WAIT_LOG="$tmp/wait-$m" ANDON_TEST_JOBS=2 GITHUB_ACTIONS=false GITHUB_STEP_SUMMARY='' \
    timeout 60 bash tests/lib/run-tests.sh "$tmp/a.sh" "$tmp/b.sh" "$tmp/c.sh" 2>&1)
  st=$?
  set -e
  [ -s "$tmp/wait-$m" ] || die "前提が崩れた: runner の wait -n -p を空振りさせていない（$m）: $out"
  if [ "$m" = odd ]; then
    [ "$st" = 1 ] && [ "$(grep -cE "^\| $tmp/([ab]\.sh \| ok|c\.sh \| FAIL\(3\)) \|" <<<"$out")" = 3 ] \
      || die "wait -n が空で帰ると、runner が検査の結果を落とす（exit $st）: $out"
  else
    [ "$st" = 2 ] && grep -q '^tests/run: 走っているはずの検査 2 本の終わりを wait が返さない' <<<"$out" \
      || die "wait -n が子を返さないままのとき、runner が理由を出して 2 で終わらない（exit $st）: $out"
  fi
done
ok "run-tests: wait -n が子を返さずに 127 で帰っても、打ち直して結果を落とさない。返らないままなら理由を出して 2 で終わる"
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
# --headroom（run-tests.sh の既定）: cpu.max の数から 4 分の 1（切り捨て）を引く。上限が無ければ nproc のまま（CI の並べる数を変えない）
hr() { ANDON_CPU_MAX="$1" bash tests/lib/cpus.sh --headroom; }
printf '400000 100000\n' >"$tmp/cpu4"
[ "$(hr "$tmp/cpu8")" = 6 ] || die "cpu.max 8 の --headroom が 6 にならない: $(hr "$tmp/cpu8")"
[ "$(hr "$tmp/cpu4")" = 3 ] || die "cpu.max 4 の --headroom が 3 にならない: $(hr "$tmp/cpu4")"
[ "$(hr "$tmp/cpu1")" = 1 ] || die "cpu.max 1 の --headroom が 1 にならない: $(hr "$tmp/cpu1")"
[ "$(hr "$tmp/cpumax")" = "$np" ] || die "cpu.max max の --headroom が nproc（$np）にならない: $(hr "$tmp/cpumax")"
[ "$(hr "$tmp/no-such")" = "$np" ] || die "cpu.max が無いときの --headroom が nproc（$np）にならない: $(hr "$tmp/no-such")"
# run-tests は ANDON_TEST_JOBS が無ければ cpus.sh の数、あればそちら。schema.sh も同じ決め方を使う
printf 'exit 0\n' >"$tmp/e.sh"
printf '300000 100000\n' >"$tmp/cpu3"
env -u ANDON_TEST_JOBS ANDON_CPU_MAX="$tmp/cpu3" GITHUB_ACTIONS=false GITHUB_STEP_SUMMARY="$tmp/sum3" bash tests/lib/run-tests.sh "$tmp/e.sh" >/dev/null
grep -q '（並べる数 3）' "$tmp/sum3" || die "ANDON_TEST_JOBS が無いのに cpu.max の数で並べない: $(cat "$tmp/sum3")"
env -u ANDON_TEST_JOBS ANDON_CPU_MAX="$tmp/cpu8" GITHUB_ACTIONS=false GITHUB_STEP_SUMMARY="$tmp/sum8" bash tests/lib/run-tests.sh "$tmp/e.sh" >/dev/null
grep -q '（並べる数 6）' "$tmp/sum8" || die "ANDON_TEST_JOBS が無いのに cpu.max 8 から 4 分の 1 を引いた 6 で並べない: $(cat "$tmp/sum8")"
ANDON_TEST_JOBS=5 ANDON_CPU_MAX="$tmp/cpu3" GITHUB_ACTIONS=false GITHUB_STEP_SUMMARY="$tmp/sum5" bash tests/lib/run-tests.sh "$tmp/e.sh" >/dev/null
grep -q '（並べる数 5）' "$tmp/sum5" || die "ANDON_TEST_JOBS が cpu.max に勝たない: $(cat "$tmp/sum5")"
grep -q 'bash tests/lib/cpus.sh' tests/schema.sh || die "tests/schema.sh が tests/lib/cpus.sh で並べる数を決めない"
grep -q 'nproc' tests/lib/cpus.sh || die "下の否定の grep が何も見ていない（cpus.sh に nproc が無い）"
code=$(grep -hvE '^[[:space:]]*#' tests/schema.sh tests/lib/run-tests.sh)
grep -q 'cpus.sh' <<<"$code" || die "下の否定の grep が何も見ていない（注釈を外した schema.sh・run-tests.sh に cpus.sh が無い）"
grep -q 'nproc' <<<"$code" && die "tests/schema.sh か run-tests.sh が nproc を直に打つ（決め方は tests/lib/cpus.sh の1か所）"
ok "cpus: 並べる数の既定は cpu.max から（8・2・1、max・無い・読めないは nproc）。run-tests.sh は 4 分の 1 を引く（8 → 6）。ANDON_TEST_JOBS が勝ち、schema.sh も同じ決め方"

# 3. run: 同じ鍵の回は1本だけ。2本目は鍵（flock）が外れるまで理由を1行出して待ち、1本目が終わってから走る。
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
# || true: 先に終わったプロセスがあると kill が失敗し、set -e の下の trap がそこで止まって終了コードを 1 に変え、一時フォルダも残す
trap 'kill $(cat "$r"/daemon-* 2>/dev/null) 2>/dev/null || true; rm -rf "$tmp"' EXIT
waitfor() { local _; for _ in $(seq 200); do "$@" && return 0; sleep 0.05; done; return 1; } # 10 秒まで
b_waits_or_runs() { grep -qs '走っている。終わるまで待つ' "$r/b.out" || grep -qsx 'start b' "$r/log"; }
# ANDON_BIN: run-tests が並べる前に mise install を打たないように。ANDON_TEST_SLOTS: セルの本物の検査の枠を取らないように
run=(env ANDON_TEST_LOCK="$r/lock" ANDON_TEST_SLOTS="$r/slots" RUN_DIR="$r" ANDON_BIN=unused GITHUB_ACTIONS=false bash "$r/tests/run")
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
(cd "$r/tests" && env ANDON_TEST_LOCK="$r/lock" ANDON_TEST_SLOTS="$r/slots" RUN_DIR="$r" ANDON_BIN=unused GITHUB_ACTIONS=false bash ./run y.sh "$r/tests/y.sh" ../tests/y.sh) \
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

# 3b. run --changed: verify-andon.sh は、どの変えたものでも同じ1つの回し方で走る（ADR-0080 決めたこと 8、ADR-0078 決めたこと 11）。写しの repo で、
#     走ったことを書く偽の verify-andon.sh を走らせ、製品の Go のファイル1つだけの木と地図の側を変えた木の両方で選んで走らせ、
#     回し方の印を出さないことを見る
v="$tmp/vrun" vo="$tmp/vrun-out" # 鍵と出力は写しの repo の外に置く（中に置くと未追跡の変えたものに数えられる）
mkdir -p "$v/tests/lib" "$vo"
cp tests/run "$v/tests/run"
cp tests/lib/run-tests.sh tests/lib/cpus.sh tests/lib/scope.sh tests/lib/image-scope.sh "$v/tests/lib/"
printf '%s\n' 'echo ran >"$VRUN_OUT"' >"$v/tests/verify-andon.sh"
mkdir -p "$v/.claude/skills/verify-andon/scripts/journeys" && echo ': gate' >"$v/.claude/skills/verify-andon/scripts/journeys/gate.sh"
git -C "$v" init -q
git -C "$v" -c user.name=t -c user.email=t@example.com add -A
git -C "$v" -c user.name=t -c user.email=t@example.com commit -qm base
git -C "$v" update-ref refs/remotes/origin/main HEAD
# 偽の go: 写しの repo には go.mod が無いので、tests/run --changed が打つ root の go test を偽物に替える。打たれた引数・作業フォルダ・
# GOFLAGS・標準入力・鍵の fd 9 を受け継いだか・鍵が持たれているかを1行に控え、VGO_EXIT で終える
mkdir -p "$vo/bin" "$vo/tmp"
cat >"$vo/bin/go" <<'GO'
#!/usr/bin/env bash
if [ -e /proc/self/fd/9 ]; then fd9=yes; else fd9=no; fi
if flock -n "$ANDON_TEST_LOCK" true; then lock=free; else lock=held; fi
echo "args=[$*] pwd=[$PWD] goflags=[${GOFLAGS:-}] stdin=[$(cat)] fd9=$fd9 lock=$lock" >>"$VRUN_GO"
[ "${VGO_EXIT:-0}" = 0 ] || echo "偽の go test が落ちた"
exit "${VGO_EXIT:-0}"
GO
chmod +x "$vo/bin/go"
venv=(env ANDON_TEST_LOCK="$vo/lock" ANDON_TEST_SLOTS="$vo/slots" VRUN_OUT="$vo/got" VRUN_GO="$vo/go.log" TMPDIR="$vo/tmp" GOFLAGS='-run=^$ -v' ANDON_BIN=unused GITHUB_ACTIONS=false)
vrun() { "${venv[@]}" PATH="$vo/bin:$PATH" "$@" >"$vo/out" 2>&1 <<<keyboard || die "run --changed が落ちた: $(cat "$vo/out")"; }
# 製品の Go のファイル1つだけの木（ADR-0080 受け入れ条件 2）と、道のスクリプトを1つ変えた木で、どちらも verify-andon.sh を選んで走らせる
mkdir -p "$v/internal/x" && echo 'package x' >"$v/internal/x/x.go"
rm -f "$vo/got"; vrun bash "$v/tests/run" --changed HEAD
grep -qF '変えたもの（' "$vo/out" && grep -qF '）: 1 個 → 走らせる: ' "$vo/out" || die "run --changed: 前提が崩れた: 変えたものが internal/x/x.go の1個でない: $(cat "$vo/out")"
[ "$(cat "$vo/got" 2>/dev/null)" = ran ] || die "run --changed: 製品の Go のファイル1つだけの木で verify-andon.sh を走らせない: $(cat "$vo/out")"
rm "$v/internal/x/x.go"
echo ': x' >>"$v/.claude/skills/verify-andon/scripts/journeys/gate.sh"
rm -f "$vo/got"; vrun bash "$v/tests/run" --changed HEAD
grep -qF ': 1 個 → 走らせる: ' "$vo/out" || die "run --changed: 前提が崩れた: 変えたものが道のスクリプト1個でない: $(cat "$vo/out")"
[ "$(cat "$vo/got" 2>/dev/null)" = ran ] || die "run --changed: 道のスクリプトを1つ変えた木で verify-andon.sh を走らせない: $(cat "$vo/out")"
# 回し方の印（地図の形だけ・関係する場面だけ）の行を出さない。照らす grep が、その行に当たる場合があることも見る
grep -qE 'verify-andon\.sh は(地図の形だけ|変えたものに関係する場面)' <<<'verify-andon.sh は地図の形だけ（--shape）' || die "回し方の印の行を見る grep が、その行に当たらない"
if grep -qE 'verify-andon\.sh は(地図の形だけ|変えたものに関係する場面)' "$vo/out"; then die "run --changed: verify-andon.sh の回し方の印の行を出す: $(cat "$vo/out")"; fi
git -C "$v" checkout -q -- .claude/skills/verify-andon/scripts/journeys/gate.sh
ok "run --changed: 製品の Go のファイル1つだけの木でも道のスクリプトを1つ変えた木でも、verify-andon.sh を同じ回し方で選んで走らせる"

# 3d. run --changed: 選んだ tests/*.sh に、root の package の Go のテスト（go test .）を、変えたものによらず1本足して並べる。root の
#     テスト（workflow_test.go など）は tests/ の下の Go でないファイルも読み、tests/ の下の文書だけを変えた差分でも落ちる。前は
#     --changed が root の go test を打たず、手元が通って CI の go の job で初めて落ちた。その形（tests/ の下の文書だけを変えた木）と、
#     docs/ の下だけ・知らないパスだけ・tests/ の検査の台本だけ・何も変えていない木で、go test . を repo の根で1回、ほかの検査と同じに
#     （受け継いだ GOFLAGS を空白で上書きし、標準入力を閉じ、鍵の fd を渡さず、鍵を持ったまま）打ち、表に行を出し、一時の台本を
#     残さないことを見る。GOFLAGS は、テストを1本も走らせずに ok と出す形（-run=^$）を渡しておき、go に届かないことを見る。
#     go test が落ちたら表に FAIL の行を出して 1 で終わり、ほかの検査は走らせる。go が PATH に無ければ mise で打ち、mise も無ければ
#     理由を出して落ちる。上の 3b の写しの repo と偽の go を使う
want_go="args=[test .] pwd=[$v] goflags=[ ] stdin=[] fd9=no lock=held"
vgo() { # vgo <説明>: 今の木で tests/run --changed を打ち、go test . が1回、決めた形で打たれ、表に ok の行が出たことを見る
  rm -f "$vo/go.log" "$vo/got"
  vrun bash "$v/tests/run" --changed HEAD
  [ "$(cat "$vo/go.log" 2>/dev/null)" = "$want_go" ] || die "run --changed: $1 で root の go test . を決めた形で1回打たない: $(cat "$vo/go.log" 2>/dev/null)／$(cat "$vo/out")"
  grep -qE '^\| [^ ]*/go-test-root\.sh \| ok \|' "$vo/out" || die "run --changed: $1 で表に go test . の ok の行が無い: $(cat "$vo/out")"
  grep -qF '→ 走らせる: go test . ' "$vo/out" || die "run --changed: $1 で走らせるものの行に go test . が無い: $(cat "$vo/out")"
  [ "$(cat "$vo/got" 2>/dev/null)" = ran ] || die "run --changed: $1 で tests/*.sh を走らせない: $(cat "$vo/out")"
  if compgen -G "$vo/tmp/tests-run-go.*" >/dev/null; then die "run --changed: $1 で一時の台本の置き場が残った: $(ls "$vo/tmp")"; fi
}
vgo '何も変えていない木'
mkdir -p "$v/docs" && echo '# x' >"$v/tests/README.md"
vgo 'tests/ の下の文書だけを変えた木'
grep -qF ': 1 個 → 走らせる: ' "$vo/out" || die "run --changed: 前提が崩れた: 変えたものが tests/README.md の1個でない: $(cat "$vo/out")"
rm "$v/tests/README.md"
echo '# x' >"$v/docs/x.md"
vgo 'docs/ の下だけを変えた木'
rm "$v/docs/x.md"
echo x >"$v/NEW-unknown"
vgo '知らないパスだけを変えた木'
rm "$v/NEW-unknown"
echo '# x' >>"$v/tests/verify-andon.sh"
vgo 'tests/ の検査の台本だけを変えた木'
git -C "$v" checkout -q -- tests/verify-andon.sh
# 照らしが当たる場合があること: 打った形が1つ違う控えは want_go と合わない
[ "${want_go/fd9=no/fd9=yes}" != "$want_go" ] && [ "${want_go/lock=held/lock=free}" != "$want_go" ] && [ "${want_go/stdin=[]/stdin=[keyboard]}" != "$want_go" ] \
  || die "上の want_go の照らしが何も見ていない"
# go test . が落ちたら: 表に FAIL の行と偽の go の出力を出し、ほかの検査は走らせ、1 で終わる（落ちた go test を ok の表で隠さない）
vfail() { # vfail <説明> <PATH>: 落ちる回を打ち、終了コードと表と後片付けを見る。出力は $vo/out に置く
  rm -f "$vo/go.log" "$vo/got"
  set +e
  "${venv[@]}" VGO_EXIT=1 PATH="$2" bash "$v/tests/run" --changed HEAD >"$vo/out" 2>&1 </dev/null
  st=$?
  set -e
  [ "$st" = 1 ] || die "run --changed: $1 で 1 で終わらない（exit $st）: $(cat "$vo/out")"
  grep -qE '^\| [^ ]*/go-test-root\.sh \| FAIL\(1\) \|' "$vo/out" || die "run --changed: $1 で表に go test . の FAIL の行が無い: $(cat "$vo/out")"
  grep -qF '| tests/verify-andon.sh | ok |' "$vo/out" || die "run --changed: $1 でほかの検査の行が無い: $(cat "$vo/out")"
  [ "$(cat "$vo/got" 2>/dev/null)" = ran ] || die "run --changed: $1 でほかの検査を走らせない: $(cat "$vo/out")"
  if compgen -G "$vo/tmp/tests-run-go.*" >/dev/null; then die "run --changed: $1 で一時の台本の置き場が残った: $(ls "$vo/tmp")"; fi
}
vfail 'root の go test . が落ちた回' "$vo/bin:$PATH"
grep -qF '偽の go test が落ちた' "$vo/out" || die "run --changed: 落ちた go test . の出力を出さない: $(cat "$vo/out")"
# go test . が通り、tests/*.sh が落ちた回も 1 で終わる（go test . を足した道で、検査の落ちを呑まない）
printf '%s\n' 'echo ran >"$VRUN_OUT"; exit 3' >"$v/tests/verify-andon.sh"
set +e
"${venv[@]}" PATH="$vo/bin:$PATH" bash "$v/tests/run" --changed HEAD >"$vo/out" 2>&1 </dev/null
st=$?
set -e
[ "$st" = 1 ] || die "run --changed: go test . が通り tests/*.sh が落ちた回に 1 で終わらない（exit $st）: $(cat "$vo/out")"
grep -qF '| tests/verify-andon.sh | FAIL(3) |' "$vo/out" || die "run --changed: 落ちた tests/*.sh の FAIL の行が無い: $(cat "$vo/out")"
git -C "$v" checkout -q -- tests/verify-andon.sh
# go が PATH に無い: mise があれば mise exec -- go test . で打ち、mise も無ければ理由を出して落ちる。go か mise を持つ PATH の置き場は、
# その2つを除いて写した置き場に替える
nogo=$vo/nogo
mkdir -p "$nogo/mise-bin"
p2=
IFS=: read -r -a pdirs <<<"$PATH"
for d in "${pdirs[@]}"; do
  if [ -x "$d/go" ] || [ -x "$d/mise" ]; then
    s=$nogo/$((${#p2} + 1))
    mkdir -p "$s"
    for e in "$d"/*; do case ${e##*/} in go | mise) ;; *) [ ! -x "$e" ] || ln -sf "$e" "$s/" ;; esac; done
    d=$s
  fi
  p2=${p2:+$p2:}$d
done
printf '%s\n' '#!/usr/bin/env bash' 'echo "mise $*" >>"$VRUN_GO"' 'exit "${VGO_EXIT:-0}"' >"$nogo/mise-bin/mise"
chmod +x "$nogo/mise-bin/mise"
if PATH=$p2 command -v go >/dev/null; then die "前提が崩れた: go を除いた PATH に go がある"; fi
rm -f "$vo/go.log" "$vo/got"
"${venv[@]}" PATH="$nogo/mise-bin:$p2" bash "$v/tests/run" --changed HEAD >"$vo/out" 2>&1 </dev/null || die "run --changed: go が無く mise がある回が落ちた: $(cat "$vo/out")"
[ "$(cat "$vo/go.log" 2>/dev/null)" = 'mise exec -- go test .' ] || die "run --changed: go が無いとき mise で go test . を打たない: $(cat "$vo/go.log" 2>/dev/null)"
vfail 'go も mise も無い回' "$p2"
grep -qF 'FAIL go が PATH に無く、mise も無い。root の go test . を回せない' "$vo/out" || die "run --changed: go も mise も無い理由を出さない: $(cat "$vo/out")"
ok "run --changed: 選んだ tests/*.sh に root の go test . を、変えたものによらず1本足し、ほかの検査と同じに並べて表に出す。落ちたら 1 で終わる"

# 3e. 検査の枠（ADR-0089 受け入れ条件 1〜10）: 回どうしは同じ worktree の中だけで鍵を待ち、セルの全体では検査 1 本ごとに検査の枠
#     （ANDON_TEST_SLOTS の slot.<n> の flock）を取る。git init した写しの worktree を 3 つ作り、本物の tests/run と run-tests.sh に
#     偽の検査を走らせる。偽の検査は、同時に走っている数とその最大を数え、始めと終わりを控える。枠の置き場は一時のものを渡す
sl="$tmp/slots-scene"
mkdir -p "$sl/slots"
cat >"$sl/probe" <<'EOF'
d=$SL_DIR n=${0##*/}
exec 8>>"$d/count.lock"
flock 8
c=$(($(cat "$d/count" 2>/dev/null || echo 0) + 1))
echo "$c" >"$d/count"
[ "$c" -le "$(cat "$d/max" 2>/dev/null || echo 0)" ] || echo "$c" >"$d/max"
echo "start $SL_ID $n" >>"$d/log"
flock -u 8
if [ -n "${SL_DAEMON:-}" ]; then
  sleep 30 </dev/null >/dev/null 2>&1 &
  echo $! >>"$d/daemons"
fi
if [ -n "${SL_HOLD:-}" ]; then
  for _ in $(seq 600); do [ -e "$d/release-$SL_ID" ] && break; sleep 0.05; done
else
  sleep "${SL_SLEEP:-0}"
fi
flock 8
echo $(($(cat "$d/count") - 1)) >"$d/count"
echo "end $SL_ID $n" >>"$d/log"
flock -u 8
exit "${SL_EXIT:-0}"
EOF
slw() { # slw <名前>: 写しの worktree（git init した repo）を作る
  mkdir -p "$sl/$1/tests/lib"
  cp tests/run "$sl/$1/tests/run"
  cp tests/lib/run-tests.sh tests/lib/cpus.sh "$sl/$1/tests/lib/"
  local n
  for n in p q r; do cp "$sl/probe" "$sl/$1/tests/$n.sh"; done
  git init -q "$sl/$1"
}
slw w1
slw w2
slw w3
w1=$sl/w1 w2=$sl/w2 w3=$sl/w3
slbg=()
trap 'kill $(cat "$r"/daemon-* "$sl/daemons" 2>/dev/null) "${slbg[@]}" 2>/dev/null || true; rm -rf "$tmp"' EXIT
slreset() { rm -f "$sl/count" "$sl/max" "$sl"/release-*; : >"$sl/log"; }
# 鍵は渡さない（worktree ごとの既定の鍵）。ANDON_BIN: 並べる前に mise install を打たないように（受け入れ条件 10 の場面だけ外す）
slbase=(env -u ANDON_TEST_LOCK -u ANDON_BIN -u KANBAN_BIN ANDON_TEST_SLOTS="$sl/slots" SL_DIR="$sl" ANDON_TEST_JOBS=6 GITHUB_ACTIONS=false)
slenv=("${slbase[@]}" ANDON_BIN=unused)
slgo() { # slgo <worktree> <出力> <環境…> -- <tests/run の引数…>: 裏で回し、pid を spid に置いて slbg に積む
  local w=$1 out=$2 e=()
  shift 2
  while [ "$1" != -- ]; do e+=("$1"); shift; done
  shift
  (cd "$w" && exec "${slenv[@]}" "${e[@]}" bash tests/run "$@") >"$out" 2>&1 </dev/null &
  spid=$!
  slbg+=("$spid")
}

# 1. 別々の worktree の 2 つの回は、枠が空いていれば互いを待たない
slreset
slgo "$w1" "$sl/a.out" SL_ID=a SL_HOLD=1 -- tests/p.sh
pa=$spid
waitfor grep -qsx 'start a p.sh' "$sl/log" || die "slots: 1本目の回が検査を起動しない: $(cat "$sl/a.out")"
slgo "$w2" "$sl/b.out" SL_ID=b SL_HOLD=1 -- tests/p.sh
pb=$spid
waitfor grep -qsx 'start b p.sh' "$sl/log" || die "slots: 別の worktree の回が、1本目の検査が走っている間に検査を始めない（回どうしで待つ）: $(cat "$sl/b.out")"
if grep -qx 'end a p.sh' "$sl/log"; then die "slots: 前提が崩れた: 2本目が始まる前に1本目の検査が終わった: $(cat "$sl/log")"; fi
touch "$sl/release-a" "$sl/release-b"
wait "$pa" || die "slots: 1本目の回が 0 で終わらない: $(cat "$sl/a.out")"
wait "$pb" || die "slots: 2本目の回が 0 で終わらない: $(cat "$sl/b.out")"
ok "slots: 別々の worktree の 2 つの回は、枠が空いていれば互いを待たず、1本目の検査が走っている間に2本目の検査が始まる（受け入れ条件 1）"

# 2. 枠の数を 2 にして検査 1 本の回を 3 つ打つと、3 つ目は前のどちらかが終わるまで始まらず、待つ理由を1度だけ出し、空けば 10 秒以内に始まる
slreset
slgo "$w1" "$sl/a.out" ANDON_TEST_SLOT_MAX=2 SL_ID=a SL_HOLD=1 -- tests/p.sh
pa=$spid
slgo "$w2" "$sl/b.out" ANDON_TEST_SLOT_MAX=2 SL_ID=b SL_HOLD=1 -- tests/p.sh
pb=$spid
waitfor grep -qsx 'start a p.sh' "$sl/log" && waitfor grep -qsx 'start b p.sh' "$sl/log" || die "slots: 枠 2 で 2 つの回が検査を始めない: $(cat "$sl/log")"
slgo "$w3" "$sl/c.out" ANDON_TEST_SLOT_MAX=2 SL_ID=c SL_HOLD=1 -- tests/p.sh
pc=$spid
waitfor grep -qsF "tests/run: セルの検査の枠（2 本。$sl/slots）が埋まっている。空くまで tests/p.sh を待たせる" "$sl/c.out" \
  || die "slots: 枠が埋まっているのに 3 つ目の回が待つ理由を出さない: $(cat "$sl/c.out")"
sleep 1.5
if grep -qx 'start c p.sh' "$sl/log"; then die "slots: 枠 2 が埋まっている間に 3 つ目の検査が始まった: $(cat "$sl/log")"; fi
[ "$(grep -c '空くまで' "$sl/c.out")" = 1 ] || die "slots: 待つ間の 3 つ目の回が理由を1行だけ出していない: $(cat "$sl/c.out")"
touch "$sl/release-a"
waitfor grep -qsx 'start c p.sh' "$sl/log" || die "slots: 枠が空いても 3 つ目の検査が 10 秒以内に始まらない: $(cat "$sl/log")"
touch "$sl/release-b" "$sl/release-c"
wait "$pa" && wait "$pb" && wait "$pc" || die "slots: 枠 2 の 3 つの回のどれかが 0 で終わらない: $(cat "$sl/a.out" "$sl/b.out" "$sl/c.out")"
[ "$(grep -c '空くまで' "$sl/c.out")" = 1 ] || die "slots: 待つ理由を1度だけ出さない: $(cat "$sl/c.out")"
ok "slots: 枠 2 で検査 1 本の回を 3 つ打つと、3 つ目は理由を1度だけ出して待ち、枠が空くと 10 秒以内に始まる（受け入れ条件 2）"

# 3. 枠の数を 2 にして検査 3 本の回を 2 つ打つと、同時に走っている検査は、どの時点でも 2 本以下
slreset
slgo "$w1" "$sl/a.out" ANDON_TEST_SLOT_MAX=2 SL_ID=a SL_SLEEP=0.5 -- tests/p.sh tests/q.sh tests/r.sh
pa=$spid
slgo "$w2" "$sl/b.out" ANDON_TEST_SLOT_MAX=2 SL_ID=b SL_SLEEP=0.5 -- tests/p.sh tests/q.sh tests/r.sh
pb=$spid
wait "$pa" && wait "$pb" || die "slots: 枠 2 の検査 3 本の回が 0 で終わらない: $(cat "$sl/a.out" "$sl/b.out")"
[ "$(grep -c '^start ' "$sl/log")" = 6 ] || die "slots: 2 つの回の検査 6 本が全部走っていない: $(cat "$sl/log")"
[ "$(cat "$sl/max")" -le 2 ] || die "slots: 枠 2 なのに同時に走った検査が $(cat "$sl/max") 本: $(cat "$sl/log")"
[ "$(cat "$sl/max")" = 2 ] || die "slots: 前提が崩れた: 検査が 2 本並ばない（数えの照らしが何も見ていない）: $(cat "$sl/max")"
ok "slots: 枠 2 で検査 3 本の回を 2 つ打つと、同時に走っている検査はどの時点でも 2 本以下（受け入れ条件 3）"

# 4. 検査が裏に残したプロセスが生きていても、その検査が終われば、枠はほかの検査が取れる
slreset
(cd "$w1" && exec "${slenv[@]}" ANDON_TEST_SLOT_MAX=1 SL_ID=a SL_DAEMON=1 bash tests/run tests/p.sh) >"$sl/a.out" 2>&1 </dev/null \
  || die "slots: 裏にプロセスを残す検査の回が 0 で終わらない: $(cat "$sl/a.out")"
kill -0 "$(tail -n1 "$sl/daemons")" || die "slots: 前提が崩れた: 検査が裏に残したプロセスが生きていない"
(cd "$w2" && exec timeout 10 "${slenv[@]}" ANDON_TEST_SLOT_MAX=1 SL_ID=b bash tests/run tests/p.sh) >"$sl/b.out" 2>&1 </dev/null \
  || die "slots: 検査が裏に残したプロセスが枠を持ち続け、枠 1 の次の回が 10 秒で終わらない: $(cat "$sl/b.out")"
if grep -q '検査の枠' "$sl/b.out"; then die "slots: 検査が終わったのに次の回が枠を待った: $(cat "$sl/b.out")"; fi
ok "slots: 検査が裏に残したプロセスが生きていても、その検査が終われば枠はほかの検査が取れる（受け入れ条件 4）"

# 5. 枠を持つ回を kill -9 で落とし、その検査も終わると、枠はほかの回が取れる
slreset
slgo "$w1" "$sl/a.out" ANDON_TEST_SLOT_MAX=1 SL_ID=a SL_HOLD=1 -- tests/p.sh
pa=$spid
waitfor grep -qsx 'start a p.sh' "$sl/log" || die "slots: 落とす回が検査を起動しない: $(cat "$sl/a.out")"
kill -9 "$pa"
wait "$pa" 2>/dev/null || true
touch "$sl/release-a"
waitfor grep -qsx 'end a p.sh' "$sl/log" || die "slots: 前提が崩れた: 落とした回の検査が終わらない"
(cd "$w2" && exec timeout 10 "${slenv[@]}" ANDON_TEST_SLOT_MAX=1 SL_ID=b bash tests/run tests/p.sh) >"$sl/b.out" 2>&1 </dev/null \
  || die "slots: kill -9 で落とした回の枠が外れず、枠 1 の次の回が 10 秒で終わらない: $(cat "$sl/b.out")"
grep -qx 'start b p.sh' "$sl/log" || die "slots: 落とした回のあとの回が検査を走らせない: $(cat "$sl/log")"
ok "slots: 枠を持つ回を kill -9 で落とし、その検査も終わると、枠はほかの回が取れる（受け入れ条件 5）"

# 6. 同じ worktree の 2 本目の回は、今と同じ1行を出して 1 本目が終わるまで待つ。鍵は worktree の git の置き場の下に取り、
#    「pid <pid> <PWD>」を書き、andon-tests-run-lock に鍵の場所を残す
slreset
slgo "$w1" "$sl/a.out" SL_ID=a SL_HOLD=1 -- tests/p.sh
pa=$spid
waitfor grep -qsx 'start a p.sh' "$sl/log" || die "slots: 鍵の回が検査を起動しない: $(cat "$sl/a.out")"
lk=$(git -C "$w1" rev-parse --absolute-git-dir)/andon-tests-run.lock
[ "$(cat "$lk" 2>/dev/null)" = "pid $pa $w1" ] || die "slots: ANDON_TEST_LOCK を渡さない回が、worktree の git の置き場の下（$lk）に鍵の控えを書かない: $(cat "$lk" 2>/dev/null)"
grep -qxF "$lk" "$(git -C "$w1" rev-parse --absolute-git-dir)/andon-tests-run-lock" || die "slots: andon-tests-run-lock に既定の鍵の場所を残さない"
slgo "$w1" "$sl/b.out" SL_ID=b SL_HOLD=1 -- tests/q.sh
pb=$spid
waitfor grep -qs '走っている。終わるまで待つ' "$sl/b.out" || die "slots: 同じ worktree の 2 本目の回が待つ理由を出さない: $(cat "$sl/b.out")"
sleep 0.3
if grep -qx 'start b q.sh' "$sl/log"; then die "slots: 同じ worktree の 1 本目が走っている間に 2 本目の検査が走った: $(cat "$sl/log")"; fi
[ "$(cat "$sl/b.out")" = "tests/run: ほかの tests/run（pid $pa $w1）が走っている。終わるまで待つ" ] || die "slots: 同じ worktree の 2 本目の回の待つ理由が今の1行でない: $(cat "$sl/b.out")"
touch "$sl/release-a"
wait "$pa" || die "slots: 鍵の 1 本目の回が 0 で終わらない: $(cat "$sl/a.out")"
waitfor grep -qsx 'start b q.sh' "$sl/log" || die "slots: 1 本目が終わっても同じ worktree の 2 本目が走らない: $(cat "$sl/log")"
touch "$sl/release-b"
wait "$pb" || die "slots: 鍵の 2 本目の回が 0 で終わらない: $(cat "$sl/b.out")"
ok "slots: 同じ worktree の 2 本目は今と同じ1行を出して待つ。既定の鍵は worktree の git の置き場の下で、控えと鍵の場所を残す（受け入れ条件 6）"

# 7. 枠の数を 1 にして、検査の中から ANDON_TEST_SLOTS を渡さずに tests/run の写しを打つと、中の回は枠を待たずに終わる
slreset
printf '%s\n' 'cd "$SL_INNER" && SL_ID=inner timeout 20 bash tests/run tests/p.sh >"$SL_DIR/inner.out" 2>&1 </dev/null' 'echo "inner exit $?" >>"$SL_DIR/log"' >"$w1/tests/o.sh"
lines=$(grep -c . "$sl/slots/runs.jsonl")
(cd "$w1" && exec "${slenv[@]}" ANDON_TEST_SLOT_MAX=1 SL_INNER="$w2" SL_ID=outer bash tests/run tests/o.sh) >"$sl/a.out" 2>&1 </dev/null \
  || die "slots: 中で tests/run を打つ検査の回が 0 で終わらない: $(cat "$sl/a.out")"
grep -qx 'inner exit 0' "$sl/log" || die "slots: 枠 1 を持つ検査の中から打った回が枠を待って終わらない: $(cat "$sl/log")／$(cat "$sl/inner.out")"
grep -qx 'start inner p.sh' "$sl/log" || die "slots: 中の回が検査を走らせない: $(cat "$sl/inner.out")"
if grep -q '検査の枠' "$sl/inner.out"; then die "slots: 中の回が枠を待った: $(cat "$sl/inner.out")"; fi
[ "$(grep -c . "$sl/slots/runs.jsonl")" = $((lines + 1)) ] || die "slots: 枠の記録が外の回の1行だけ増えない（中の回が渡されていない置き場の記録を書いた）"
# 中の回が、印を見ずにセルの既定の置き場の枠を取る形も落とす。run-tests.sh を、渡された枠の置き場を控えるだけの偽物にした写しを
# 検査の中から打ち、置き場が渡らないことを見る（セルの本物の置き場には触れない）
slw w4
printf '%s\n' 'echo "slots=[${ANDON_TEST_RUN_SLOTS-unset}]" >"$SL_DIR/fake-runtests"' >"$sl/w4/tests/lib/run-tests.sh"
printf '%s\n' 'cd "$SL_FAKE" && bash tests/run tests/p.sh </dev/null' >"$w1/tests/o.sh"
rm -f "$sl/fake-runtests"
(cd "$w1" && exec "${slenv[@]}" ANDON_TEST_SLOT_MAX=1 SL_FAKE="$sl/w4" SL_ID=outer bash tests/run tests/o.sh) >"$sl/a.out" 2>&1 </dev/null \
  || die "slots: 偽の run-tests.sh の写しを打つ検査の回が 0 で終わらない: $(cat "$sl/a.out")"
[ "$(cat "$sl/fake-runtests" 2>/dev/null)" = 'slots=[unset]' ] || die "slots: 検査の中から ANDON_TEST_SLOTS を渡さずに打った tests/run が、run-tests.sh に枠の置き場を渡した: $(cat "$sl/fake-runtests" 2>/dev/null)"
# 照らしが当たる場合があること: 印の無い所で打てば、偽の run-tests.sh は既定の置き場を受け取る
(cd "$sl/w4" && exec env -u ANDON_TEST_INSIDE -u ANDON_TEST_SLOTS -u ANDON_TEST_LOCK SL_DIR="$sl" bash tests/run tests/p.sh) >/dev/null 2>&1 </dev/null
[ "$(cat "$sl/fake-runtests")" = 'slots=[/tmp/andon-tests-slots]' ] || die "slots: 前提が崩れた: 印の無い回が既定の置き場を渡さない: $(cat "$sl/fake-runtests")"
rm "$w1/tests/o.sh"
ok "slots: 枠 1 を持つ検査の中から ANDON_TEST_SLOTS を渡さずに打った tests/run は、枠を待たずに終わる（受け入れ条件 7）"

# 8. 枠の置き場の枠が全部持たれていても、run-tests.sh を直に呼んだ回は待たずに走る（ANDON_TEST_SLOTS が環境にあっても）
slreset
exec {h1}>>"$sl/slots/slot.1" {h2}>>"$sl/slots/slot.2"
flock -n "$h1" && flock -n "$h2" || die "slots: 前提が崩れた: 一時の置き場の枠を取れない"
set +e
out=$(cd "$w1" && timeout 10 env ANDON_TEST_SLOTS="$sl/slots" ANDON_TEST_SLOT_MAX=2 SL_DIR="$sl" SL_ID=d ANDON_BIN=unused GITHUB_ACTIONS=false \
  bash tests/lib/run-tests.sh tests/p.sh 2>&1 </dev/null {h1}>&- {h2}>&-)
st=$?
set -e
exec {h1}>&- {h2}>&-
[ "$st" = 0 ] || die "slots: 枠が全部持たれている間に直に呼んだ run-tests.sh が 10 秒で 0 で終わらない（exit $st）: $out"
grep -qF '| tests/p.sh | ok |' <<<"$out" || die "slots: 直に呼んだ run-tests.sh が検査を走らせない: $out"
if grep -q '検査の枠' <<<"$out"; then die "slots: 直に呼んだ run-tests.sh が枠を待った: $out"; fi
ok "slots: 枠が全部持たれていても、run-tests.sh を直に呼んだ回は待たずに走る（受け入れ条件 8）"
# 枠のファイルが1つも開けない置き場では、待ち続けずに理由を1行出して 2 で終わり、検査を走らせない
mkdir -p "$sl/bad/slot.1"
slreset
set +e
out=$(cd "$w1" && timeout 10 "${slenv[@]}" ANDON_TEST_SLOTS="$sl/bad" ANDON_TEST_SLOT_MAX=1 SL_ID=g bash tests/run tests/p.sh 2>&1 </dev/null)
st=$?
set -e
[ "$st" = 2 ] || die "slots: 枠のファイルを開けない置き場で 2 で終わらない（exit $st）: $out"
grep -qF "tests/run: 検査の枠のファイル（$sl/bad/slot.1 から slot.1）を1つも開けない" <<<"$out" || die "slots: 枠を開けない理由を出さない: $out"
if grep -qx 'start g p.sh' "$sl/log"; then die "slots: 枠を開けないのに検査を走らせた"; fi
ok "slots: 枠のファイルを1つも開けない置き場では、待ち続けずに理由を出して 2 で終わる"

# 9. 枠を 2 秒待たせた回: 表の秒は待ちを含まず、runs.jsonl に 8 つの欄の1行が足され、stalled_secs が 1 以上。待たなかった回は 0。
#    表の形と終了コードは今のまま（落ちた検査の回は 1 で終わり、記録の exit も 1）
slreset
exec {h1}>>"$sl/slots/slot.1"
flock -n "$h1" || die "slots: 前提が崩れた: 一時の置き場の枠を取れない"
lines=$(grep -c . "$sl/slots/runs.jsonl")
(exec {h1}>&- && cd "$w1" && exec "${slenv[@]}" ANDON_TEST_SLOT_MAX=1 SL_ID=e bash tests/run tests/p.sh) >"$sl/e.out" 2>&1 </dev/null &
pe=$!
slbg+=("$pe")
waitfor grep -qsF '検査の枠（1 本' "$sl/e.out" || die "slots: 枠を持たれた回が待つ理由を出さない: $(cat "$sl/e.out")"
sleep 2
exec {h1}>&-
wait "$pe" || die "slots: 枠を待った回が 0 で終わらない: $(cat "$sl/e.out")"
grep -qF '| tests/p.sh | ok | 0 |' "$sl/e.out" || die "slots: 表の検査の秒に枠の待ちが入った: $(cat "$sl/e.out")"
grep -qE '^検査の枠を待った: 検査ごとの和 [0-9]+ 秒（自分の検査が1本も走っていなかった [0-9]+ 秒）$' "$sl/e.out" || die "slots: 枠を待った回が待った秒の行を出さない: $(cat "$sl/e.out")"
[ "$(grep -c . "$sl/slots/runs.jsonl")" = $((lines + 1)) ] || die "slots: 枠を取った回が runs.jsonl に1行足さない"
keys='["at","exit","mode","slot_wait_secs","stalled_secs","tests","wall_secs","worktree"]'
tail -n1 "$sl/slots/runs.jsonl" | jq -e --arg w "$w1" --argjson k "$keys" 'keys == $k and .worktree == $w and .mode == "files" and .tests == 1
  and .exit == 0 and .stalled_secs >= 1 and .slot_wait_secs >= 1 and .wall_secs >= 2 and (.at | test("^[0-9]{4}-[0-9]{2}-[0-9]{2}T[0-9]{2}:[0-9]{2}:[0-9]{2}Z$"))' >/dev/null \
  || die "slots: 枠を待った回の記録の行が決めた 8 つの欄の形でないか、stalled_secs が 1 未満: $(tail -n1 "$sl/slots/runs.jsonl")"
set +e
(cd "$w1" && exec "${slenv[@]}" ANDON_TEST_SLOT_MAX=1 SL_ID=f SL_EXIT=3 bash tests/run tests/p.sh) >"$sl/f.out" 2>&1 </dev/null
st=$?
set -e
[ "$st" = 1 ] || die "slots: 落ちた検査の回が run-tests の終了コード 1 で終わらない（exit $st）: $(cat "$sl/f.out")"
grep -qF '| tests/p.sh | FAIL(3) |' "$sl/f.out" || die "slots: 落ちた検査の表の行が今の形でない: $(cat "$sl/f.out")"
if grep -q '検査の枠' "$sl/f.out"; then die "slots: 待たなかった回が待った秒の行を出した: $(cat "$sl/f.out")"; fi
tail -n1 "$sl/slots/runs.jsonl" | jq -e --argjson k "$keys" 'keys == $k and .stalled_secs == 0 and .exit == 1' >/dev/null \
  || die "slots: 待たなかった回の記録の stalled_secs が 0 でないか、exit が 1 でない: $(tail -n1 "$sl/slots/runs.jsonl")"
ok "slots: 枠を待った秒は表に入らず、回ごとに runs.jsonl に 8 つの欄の1行（待った回は stalled_secs が 1 以上、待たなかった回は 0）を足す（受け入れ条件 9）"

# 10. go が PATH に無く偽の mise がある所で 2 つの回を同時に打つと、偽の mise の install は重ならずに 1 本ずつ走る
#     （PATH は上の 3d の、go と mise を除いた $p2）
slreset
mkdir -p "$sl/mise-bin"
printf '%s\n' '#!/usr/bin/env bash' '[ "$1" = install ] || exit 0' 'echo "start $$" >>"$SL_DIR/mise.log"' 'sleep 1' 'echo "end $$" >>"$SL_DIR/mise.log"' >"$sl/mise-bin/mise"
chmod +x "$sl/mise-bin/mise"
rm -f "$sl/mise.log"
(cd "$w1" && exec "${slbase[@]}" PATH="$sl/mise-bin:$p2" SL_ID=a bash tests/run tests/p.sh) >"$sl/a.out" 2>&1 </dev/null &
pa=$!
slbg+=("$pa")
(cd "$w2" && exec "${slbase[@]}" PATH="$sl/mise-bin:$p2" SL_ID=b bash tests/run tests/p.sh) >"$sl/b.out" 2>&1 </dev/null &
pb=$!
slbg+=("$pb")
wait "$pa" && wait "$pb" || die "slots: go が無く偽の mise がある 2 つの回が 0 で終わらない: $(cat "$sl/a.out" "$sl/b.out")"
[ "$(grep -c '^start ' "$sl/mise.log")" = 2 ] || die "slots: 2 つの回が mise install を1回ずつ打たない: $(cat "$sl/mise.log" 2>/dev/null)"
[ "$(sed 's/ .*//' "$sl/mise.log" | tr '\n' ' ')" = 'start end start end ' ] || die "slots: 2 つの回の mise install が重なった: $(cat "$sl/mise.log")"
ok "slots: go が PATH に無いとき、重なって走る回の mise install はセルの全体で 1 本ずつ（受け入れ条件 10）"

# 待った行と記録の秒は、実際に待った（1 秒置いた）ときだけ。自分の終わった検査が枠を持ったままの所で次の検査が枠を試すと、
# 前は片付ける前に待つ理由と「和 0 秒」の待った行を出した。試すだけの数ミリ秒も検査の本数ぶん積んで、待たない回の
# slot_wait_secs が 1 になった。決まり: 待った行が出るなら和は 1 秒以上、出ないなら待つ理由の行も無く、記録の 2 つの秒は 0。
# 形: <枠の数> <並べる数> <検査の本数> <ほかの回が持つ枠の数>。すぐ終わる検査を、それぞれ 3 回打つ
sl_waits() {
  local max=$1 jobs=$2 k=$3 held=$4 w=$sl/wv i fd hs=() out line rec
  rm -rf "$w" "$sl/vslots"
  mkdir -p "$w/tests/lib" "$sl/vslots"
  cp tests/run "$w/tests/run"
  cp tests/lib/run-tests.sh tests/lib/cpus.sh "$w/tests/lib/"
  git init -q "$w"
  for i in $(seq "$k"); do echo ':' >"$w/tests/t$i.sh"; done
  for i in $(seq "$held"); do
    exec {fd}>>"$sl/vslots/slot.$i"
    flock -n "$fd" || die "slots: 前提が崩れた: 写しの枠を取れない"
    hs+=("$fd")
  done
  for i in 1 2 3; do
    out=$(cd "$w" && env -u ANDON_TEST_LOCK ANDON_TEST_SLOTS="$sl/vslots" ANDON_TEST_SLOT_MAX="$max" ANDON_TEST_JOBS="$jobs" ANDON_BIN=unused GITHUB_ACTIONS=false \
      bash tests/run 2>&1 </dev/null) || die "slots: 待ちの数えの回（$*）が 0 で終わらない: $out"
    rec=$(tail -n1 "$sl/vslots/runs.jsonl")
    if line=$(grep '^検査の枠を待った: ' <<<"$out"); then
      if grep -q '検査ごとの和 0 秒' <<<"$line"; then die "slots: 待っていないのに待った行を出した（$*）: $line"; fi
    else
      if grep -q '空くまで' <<<"$out"; then die "slots: 待った行が無いのに待つ理由の行を出した（$*）: $out"; fi
      jq -e '.slot_wait_secs == 0 and .stalled_secs == 0' <<<"$rec" >/dev/null || die "slots: 待たなかった回の記録の秒が 0 でない（$*）: $rec"
    fi
  done
  for fd in "${hs[@]+"${hs[@]}"}"; do exec {fd}>&-; done
}
sl_waits 2 6 3 0
sl_waits 6 6 6 1
sl_waits 1 6 2 0
sl_waits 6 1 100 5
ok "slots: 待った行と記録の秒は実際に待ったときだけ。自分の終わった検査の枠は先に片付けて返し、試すだけの秒は積まない"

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
