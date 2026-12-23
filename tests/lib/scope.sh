#!/usr/bin/env bash
# tests/lib/scope.sh [--heavy | --isolation] < 変更されたパス（repo からの相対・1行1つ）
#
# 手元で「変えたものに関係する検査だけ」を走らせるとき（tests/run --changed）と CI の文書だけの PR で、走らせる tests/*.sh を
# 1行1つで出す。安く全体を見るもの（public・public-selftest・smoke・ci・words・words-selftest・agents-md・verify-andon・shell-and・shell-sigpipe・shell-lint・readme・tracked-elf）はいつも。コードや package/ を
# 変えたら、重い検査（下の表）を除く全部と、変えたパスが「見る部分」に入る重い検査を足す。知らないパスは重い検査を含む全部。
# tests/image.sh は CI と同じ tests/lib/image-scope.sh が true のときだけ。表は docs/image.md の「手元は関係する検査だけ」。
#   --heavy  重い検査と見る部分の表を「<検査> <部分>」で1行ずつ出す（tests/ci.sh が Go の import と突き合わせる）
#   --isolation  CI の job isolation が tests/isolation に渡す tests/*.sh を出す（下の --isolation の段）
set -euo pipefail
cd "$(dirname "$0")/../.."
# 知らない引数は断る（消した --isolation-verify などを渡して、黙って既定の選び方に落ちない）
if [ $# -gt 1 ] || { [ $# = 1 ] && [ "$1" != --heavy ] && [ "$1" != --isolation ]; }; then
  echo "tests/lib/scope.sh: 引数は --heavy か --isolation か無し: $*" >&2
  exit 2
fi

# 重い検査と、その検査が見る部分（ADR-0032 決めたこと 4）。「<dir>/」はその下の全部、それ以外はそのパス（* は同じ段の中だけ）。
# Go の package は、検査が打つ command の package と、それが import する package（go list -deps）。embed.go は root の package で、
# init/ と process/states/issue.yaml と schema/ の直下の *.schema.json（書く前に照らす。internal/contract が読む）を埋め込む。cmd/andon と internal/cli は全部の command の入口で、どの検査の部分にも入る
# （import を辿ると全部の package になるので、tests/ci.sh は閉じているかの確かめから除く）。
go_issue='embed.go init/ process/states/issue.yaml schema/*.schema.json cmd/andon/ cmd/kanban/ internal/cli/
  internal/issue/ internal/dispatcher/ internal/gate/ internal/boot/ internal/chiefengineer/ internal/process/
  internal/triage/ internal/retro/ internal/ghpr/ internal/signal/ internal/launch/ internal/sessionlog/ internal/pkgversion/
  internal/ledger/ internal/flock/ internal/delegate/ internal/spawn/ internal/contract/ internal/redact/
  internal/waiting/ internal/board/ internal/otel/ internal/trace/ internal/tools/ internal/tray/ internal/agy/ internal/task/ internal/prartifact/ internal/fsglob/'
declare -A heavy=(
  # andon dispatcher・andon issue・andon issue gate・kanban を打つ。ANDON_HOME を package/ に向け、gate.json とフックを読む
  [tests/andon-dispatcher.sh]="$go_issue package/gate.json package/hooks/"
  # andon issue・andon design start・kanban を打つ。ANDON_HOME を package/ に向け、gate.json を読む（review: off の課題のレベル）
  [tests/andon-issue.sh]="$go_issue package/gate.json"
  # andon issue gate・andon delegation・andon issue・kanban を打つ。ANDON_HOME を package/ に向け、gate.json を読む
  [tests/andon-gate.sh]="$go_issue package/gate.json"
  # image/apply-main.sh を当て、焼いた andon の help・version と kanban --version を打つ
  [tests/apply-main.sh]="image/apply-main.sh cmd/andon/ cmd/kanban/ internal/cli/ internal/pkgversion/
    internal/ledger/ internal/delegate/ internal/spawn/ internal/contract/ internal/fsglob/ embed.go"
  # schema/ の直下と contract.md の例を検査器（andon schema。lint は schema_check.py）で見る。command の出力は emitters が
  # 写したものを読む（下で emitters も足す）
  [tests/schema.sh]="schema/*.schema.json schema/ledger/*.schema.json docs/contract.md package/lib/andon/schema_check.py
    cmd/andon/ internal/cli/ internal/schema/ internal/contract/ embed.go"
)

# parts <検査>: 見る部分を配列 parts に読む（* を今のファイルに広げない）
parts() { read -r -d '' -a parts <<<"${heavy[$1]}" || true; }

if [ "${1:-}" = --heavy ]; then
  for t in "${!heavy[@]}"; do parts "$t"; for part in "${parts[@]}"; do echo "$t $part"; done; done | sort
  exit 0
fi

# --isolation: CI の job isolation が tests/isolation に渡す tests/*.sh を1行ずつ出す。何も出さなければ job は回さない。
# tests/isolation は go test ./... を毎回回し、渡した検査を偽のセル（番兵）で回す。表は docs/image.md の「検査の隔離」。
#   検査の土台（tests/lib/ のうち判定の道具と image の道具を除くもの・tests/isolation・この job を書く tests.yml）: image.sh を除く全部
#   tests/ の検査と、その検査が読む置き場（tests/host/ など。host.sh は package/host/ も）: その検査。Go（cmd/・internal/・root の *.go・go.mod・go.sum）: smoke.sh
#   ほか（文書・package/・schema/・image/ など）: 足さない。image.sh は docker が要るので回さない（tests の job が回す）
# iso_base <パス>: 検査の土台か（判定の道具と pty-probe.py は土台に数えない。判定の道具は tests/ci.sh が見る）
iso_base() {
  case "$1" in
    tests/lib/pty-probe.py | tests/lib/scope.sh | tests/lib/docs-scope.sh | tests/lib/image-scope.sh) return 1 ;;
    tests/isolation | tests/lib/* | .github/workflows/tests.yml) return 0 ;;
  esac
  return 1
}
if [ "${1:-}" = --isolation ]; then
  declare -A iso=()
  full=false
  while IFS= read -r p; do # 入力は終わりまで読む（CI は pipefail で git diff から渡す）
    if iso_base "$p"; then full=true; continue; fi
    case "$p" in
      '' | tests/image.sh | tests/lib/pty-probe.py) ;;
      tests/lib/scope.sh | tests/lib/docs-scope.sh | tests/lib/image-scope.sh) ;; # 判定の道具は tests/ci.sh が見る
      # host.sh は tests/host/ の検査で package/host/ の plugin（HOME や上のフォルダの kanban を読む）を回す
      tests/host/* | package/host/*) iso[tests/host.sh]=1 ;;
      tests/kanban/*) iso[tests/kanban.sh]=1 ;;
      tests/package/*) iso[tests/package.sh]=1 ;;
      tests/process/*) iso[tests/process.sh]=1 ;;
      tests/adr-new) iso[tests/adr-new.sh]=1 ;;
      tests/*.sh) [ -f "$p" ] && iso[$p]=1 ;;
      cmd/* | internal/* | *.go | go.mod | go.sum) iso[tests/smoke.sh]=1 ;;
    esac
  done
  if [ "$full" = true ]; then
    for f in tests/*.sh; do iso[$f]=1; done
  fi
  # schema.sh は emitters が同じ回に写したものを読む（下の本体と同じ）
  if [ -n "${iso[tests/schema.sh]:-}" ]; then
    while IFS= read -r e; do iso[$e]=1; done < <(bash tests/schema.sh --emitters)
  fi
  unset 'iso[tests/image.sh]'
  for f in tests/*.sh; do [ -n "${iso[$f]:-}" ] && echo "$f"; done
  exit 0
fi

# sees <部分> <パス>: パスが部分に入るか
sees() {
  case "$1" in
    */) [[ "$2" == "$1"* ]] ;;
    *'*'*) [[ "$2" == $1 && "${2%/*}" == "${1%/*}" ]] ;; # shell-lint: ok 右辺は表の glob
    *) [ "$2" = "$1" ] ;;
  esac
}

# check_place <パス>: 検査の置き場（internal/gate/gate.go の CheckPlaces に model/ を足したもの）のうち、Markdown でないファイルか。
# adr-index.sh は、ここに書いた「ADR-NNNN 決めたこと N」を索引の行（在るか・「まだ実装していない」でないか）と照らす。注釈だけを変える PR でも落ちうるので、
# 置き場のファイルを変えたら adr-index.sh を足す。並びは CheckPlaces の写しで、tests/ci.sh が glob ごとに選ぶかを見る
check_place() {
  case "$1" in *.md) return 1 ;; esac
  case "$1" in
    # tray の台本のフォルダの名前は引用符で包む（workflow_test.go の trayProblems は、tray の語と、台本のフォルダの名前に / を続けた語が同じ行に在ると落とす）
    tests/* | .github/workflows/* | .claude/skills/verify-andon/* | *_test.go | model/* | tray/test/* | tray/browser/* | \
      tray/"scripts"/e2e.mjs | tray/"scripts"/image-check.mjs | tray/vitest.config.ts | tray/playwright.config.ts | tray/package.json) return 0 ;;
  esac
  return 1
}

# agents-md.sh は AGENTS.md の「決まり｜守らせるもの」の表を見る。AGENTS.md だけの PR でも走るよう、いつもの側に置く（ADR-0035 決めたこと 6）。
# verify-andon.sh は検証の skill の目次・地図・名指す command の実在を見る。名指す command を消すコードの PR でも、skill の文だけの PR でも
# 走るよう、いつもの側に置く（ADR-0035 決めたこと 5）。地図の形だけを見るので、数秒で終わる（ADR-0080 決めたこと 6）。
# shell-and.sh は tests/ の下のシェルの、set -e で止まらない A && B の判定を見る。検査の1本だけを書き換えた PR でも走るよう、いつもの側に置く
# shell-sigpipe.sh は tests/ の下のシェルの、pipefail の下の pipe の後ろの途中で抜ける読み手（head・grep -q）を見る。同じ理由でいつもの側に置く
# shell-lint.sh は repo のシェル（model/check など tests/ の外の台本も）の、手元と CI で結果が変わる書き方（[[ ]] の右辺・=~ の 0-9・
# awk -v の逃がし・空振りを受けない wait -n）を見る。どのシェルを変えた PR でも走るよう、いつもの側に置く
# readme.sh は 2 つの README の構成と、README が指す相対リンクの先が在ることを見る。README が指す文書を消す・動かす PR でも走るよう、
# いつもの側に置く（ADR-0046 決めたこと 10（言及））
# tracked-elf.sh は追跡したファイルに ELF（焼いた実行ファイル）が無いかを index から見る。実行ファイルを docs/ などに足した PR でも走るよう、
# いつもの側に置く
declare -A run=([tests/public.sh]=1 [tests/public-selftest.sh]=1 [tests/smoke.sh]=1 [tests/ci.sh]=1 [tests/words.sh]=1 [tests/words-selftest.sh]=1 [tests/agents-md.sh]=1 [tests/verify-andon.sh]=1 [tests/shell-and.sh]=1 [tests/shell-sigpipe.sh]=1 [tests/shell-lint.sh]=1 [tests/readme.sh]=1 [tests/tracked-elf.sh]=1)
light=false # 重い検査を除く全部
all=false   # 重い検査も含む全部（知らないパス）
paths=()
while IFS= read -r p; do
  [ -n "$p" ] || continue
  paths+=("$p")
  check_place "$p" && run[tests/adr-index.sh]=1
  # tests/ と .claude/skills/ の下は Markdown も。ADR の索引の「今の正」がそこの文書（tests/README.md・検証の skill の SKILL.md と地図など）を
  # 名指すので、消すか動かすだけの PR でも adr-index.sh が落ちうる
  case "$p" in tests/* | .claude/skills/*) run[tests/adr-index.sh]=1 ;; esac
  # package.sh の節 67（tests/package/letter-checks.py の readable）は、tests/package/ の下と tests/package.sh の字面の文を数え、tests/lib/ の下の
  # *.sh と台本（.py・.js・.mjs・.cjs・.ts）を、変数と関数を辿るために読む。消したときも数が変わるので選ぶ。tests/package/ の下は下の行が足す。
  # tests/ のほかの検査は節 67 が読まないので、ここでは選ばない（ADR-0093 決めたこと 3）
  case "$p" in tests/package.sh | tests/lib/*.sh | tests/lib/*.py | tests/lib/*.js | tests/lib/*.mjs | tests/lib/*.cjs | tests/lib/*.ts) run[tests/package.sh]=1 ;; esac
  # root の Go のテスト（workflow_test.go など。image に入らない）
  case "$p" in */*) ;; *_test.go) continue ;; esac
  # 重い検査は、変えたパスがその検査の見る部分に入るときだけ（Go のテストは go test ./... が見る）
  case "$p" in cmd/*_test.go | internal/*_test.go) ;; *)
    for t in "${!heavy[@]}"; do
      parts "$t"
      for part in "${parts[@]}"; do sees "$part" "$p" && run[$t]=1 && break; done
    done ;;
  esac
  # kanban.sh は schema/ledger・docs/ledger.md・cmd/kanban が指す docs/ の文書があるかを見る。消した・動かした文書で足す
  case "$p" in docs/*) [ -e "$p" ] || run[tests/kanban.sh]=1 ;; esac
  case "$p" in
    # contract.md は §4 の acceptance[] の行を skill と突き合わせる（package.sh）。例と schema は schema.sh（上の表）
    docs/contract.md) run[tests/package.sh]=1 ;;
    # design.md は §1.8 の文書の形と役の表を CE skill と突き合わせ、語の検査の範囲にも入る（package.sh）。
    # 日付つきで書いたオーナーの決定に、その日付の決定の記録があるかは adr-index.sh が見る
    docs/design.md) run[tests/package.sh]=1 run[tests/adr-index.sh]=1 ;;
    docs/ledger.md) run[tests/kanban.sh]=1 ;;
    # commands.md は andon の葉の表から作る一覧（ADR-0053 決めたこと 16（言及））。作り直しても変わらないかを commands.sh が見る
    docs/commands.md) run[tests/commands.sh]=1 ;;
    # adr-index.sh は ADR の索引・状態行（ADR-0033）、ADR ごとの決定の記録（docs/decisions/・decisions.md §14）、
    # docs/adr/README.md の一覧の見出しのバージョンと CHANGELOG.md の一番上のバージョン（ADR-0055）を突き合わせる
    docs/adr/*) run[tests/package.sh]=1 run[tests/adr-index.sh]=1 ;;
    docs/decisions.md | docs/decisions/* | CHANGELOG.md) run[tests/adr-index.sh]=1 ;;
    tests/kanban/*) run[tests/kanban.sh]=1 ;;
    # ADR の番号を取る command（ADR-0055 決めたこと 6（言及））。検査ではないので名前に .sh を付けない。打つのは adr-new.sh
    tests/adr-new) run[tests/adr-new.sh]=1 ;;
    # 検査を並べて走らせる入口。鍵に書く控えの形は、書き込みを断るフックの検査（tests-run-edit-hook.sh）が写して読む。
    # tests/isolation は写し終えると写しの中の台本へ移り、写したあとの書き込みをフックが断らないことを、同じ検査が回して見る。
    # 回し終えたときにその回の一時の置き場を持つプロセスを残さないことは isolation-reap.sh が見る
    tests/run) run[tests/tests-run-edit-hook.sh]=1 ;;
    tests/isolation) run[tests/tests-run-edit-hook.sh]=1 run[tests/isolation-reap.sh]=1 ;;
    # package.sh の節（1節1ファイル）。入口の tests/package.sh が順に読む
    tests/package/*) run[tests/package.sh]=1 ;;
    tests/host/*) run[tests/host.sh]=1 ;;
    # 流れと状態の定義（ADR-0017）。dispatcher.md §7.2 は once: true の移り方と突き合わせる。
    # process/states/issue.yaml は andon に埋め込む（embed.go）ので、軽い検査も全部（重い検査は上の表）
    process/states/issue.yaml) run[tests/process.sh]=1 light=true ;;
    process/* | schema/process/* | docs/process/* | tests/process/* | docs/dispatcher.md) run[tests/process.sh]=1 ;;
    tests/lib/pty-probe.py | tests/image.sh) ;; # image-scope が見る
    # セルに main の commit を当てる道具（ADR-0027）。image に入らない。apply-main.sh は上の表
    image/apply-main.sh) ;;
    # 判定の道具は tests/ci.sh（いつも）が見る。image-scope.sh は image.sh も（image-scope が見る）。検査の置き場なので adr-index.sh は上で足した
    tests/lib/scope.sh | tests/lib/docs-scope.sh | tests/lib/image-scope.sh) ;;
    tests/lib/*) all=true ;;
    tests/*.sh) [ -f "$p" ] && run[$p]=1 ;;
    # repo の中の skill の置き場（ADR-0035 決めたこと 4）。image にも andon にも入らない。形は verify-andon.sh、語は words.sh（どちらもいつもの分）。
    # 検証の skill の Markdown でないファイルは検査の置き場なので、adr-index.sh は上で足した
    .claude/skills/* | .agents/skills/*) ;;
    # 検査のシェルを Bash で書き換える呼び出しを断る、この repo の Claude Code のフック。image にも andon にも入らない。.claude/settings.json は知らないパスのまま
    .claude/hooks/test-shell-edit) run[tests/shell-edit-hook.sh]=1 ;;
    # 裏の tests/run が走っている間、同じ worktree への書き込みを断る、この repo の Claude Code のフック。image にも andon にも入らない
    .claude/hooks/tests-run-edit) run[tests/tests-run-edit-hook.sh]=1 ;;
    # yomiyasu の許可の一覧。image にも andon にも入らない。正との突き合わせは package.sh の節（tests/package/23-yomiyasu-words.sh）、語は words.sh（いつもの分）
    .yomiyasu-words/*) run[tests/package.sh]=1 ;;
    # tray（ADR-0064）。tests/*.sh は読まず、job tray が回す。いつもの分だけ（tray の検査の置き場は、adr-index.sh を上で足した）
    tray/*) ;;
    # Go のテスト（go test ./... が見る）・人用の文書は、いつもの分だけ（Go のテストと tests/ の Markdown でないファイルは、adr-index.sh を上で足した）
    # REVIEW.md は package.sh の節 60 が、製品の PR に検証の地図を触らせる決まりの語が無いかを見る。
    # AGENTS.md は、package.sh の節 18 が表の行を決めた文と比べる（ADR-0084 の事実 14）
    REVIEW.md | AGENTS.md) run[tests/package.sh]=1 ;;
    cmd/*_test.go | internal/*_test.go | docs/* | tests/* | README.md | README.ja.md | SECURITY.md | LICENSE) ;;
    # コード・andon に埋め込むもの・image に入るもの。重い検査は上の表で足した分だけ
    cmd/* | internal/* | package/* | schema/* | init/* | image/* | embed.go) light=true ;;
    # go.mod・go.sum・mise.toml・.dockerignore・.github/・model/ とまだ無いパス
    *) all=true ;;
  esac
done
if [ "$all" = true ]; then
  for f in tests/*.sh; do run[$f]=1; done
elif [ "$light" = true ]; then
  for f in tests/*.sh; do [ -n "${heavy[$f]:-}" ] || run[$f]=1; done
fi
# schema.sh は emitters が同じ回に写したものを読む。並べて走らせないと、schema.sh が自分の中で1本ずつ走らせて遅い
if [ -n "${run[tests/schema.sh]:-}" ]; then
  while IFS= read -r e; do run[$e]=1; done < <(bash tests/schema.sh --emitters)
fi
unset 'run[tests/image.sh]'
[ "$(printf '%s\n' "${paths[@]+"${paths[@]}"}" | bash tests/lib/image-scope.sh)" = true ] && run[tests/image.sh]=1
for f in tests/*.sh; do [ -n "${run[$f]:-}" ] && echo "$f"; done
exit 0
