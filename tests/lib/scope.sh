#!/usr/bin/env bash
# tests/lib/scope.sh [--heavy | --isolation | --isolation-verify | --verify] < 変更されたパス（repo からの相対・1行1つ）
#
# 手元で「変えたものに関係する検査だけ」を走らせるとき（tests/run --changed）と CI の文書だけの PR で、走らせる tests/*.sh を
# 1行1つで出す。安く全体を見るもの（public・public-selftest・smoke・ci・words・words-selftest・agents-md・verify-andon・shell-and・shell-sigpipe・readme）はいつも。コードや package/ を
# 変えたら、重い検査（下の表）を除く全部と、変えたパスが「見る部分」に入る重い検査を足す。知らないパスは重い検査を含む全部。
# tests/image.sh は CI と同じ tests/lib/image-scope.sh が true のときだけ。表は docs/image.md の「手元は関係する検査だけ」。
#   --heavy  重い検査と見る部分の表を「<検査> <部分>」で1行ずつ出す（tests/ci.sh が Go の import と突き合わせる）
#   --isolation  CI の job isolation が tests/isolation に渡す tests/*.sh を出す（下の --isolation の段）
#   --isolation-verify  CI の job isolation が tests/verify-andon.sh の場面を全部回すか（all）、tests の job と同じに変えたものに
#            関係する場面だけを回すか（changed）を出す（下の --isolation-verify の段）
#   --verify  tests/run --changed が tests/verify-andon.sh を地図の形だけ（--shape）で回してよいかを shape / full で出す（下の --verify の段）
set -euo pipefail
cd "$(dirname "$0")/../.."

# 重い検査と、その検査が見る部分（ADR-0032 決めたこと 4）。「<dir>/」はその下の全部、それ以外はそのパス（* は同じ段の中だけ）。
# Go の package は、検査が打つ command の package と、それが import する package（go list -deps）。embed.go は root の package で、
# init/ と process/states/issue.yaml と schema/ の直下の *.schema.json（書く前に照らす。internal/contract が読む）を埋め込む。cmd/andon と internal/cli は全部の command の入口で、どの検査の部分にも入る
# （import を辿ると全部の package になるので、tests/ci.sh は閉じているかの確かめから除く）。
go_issue='embed.go init/ process/states/issue.yaml schema/*.schema.json cmd/andon/ cmd/kanban/ internal/cli/
  internal/issue/ internal/dispatcher/ internal/gate/ internal/boot/ internal/chiefengineer/ internal/process/
  internal/triage/ internal/retro/ internal/ghpr/ internal/signal/ internal/launch/ internal/sessionlog/ internal/pkgversion/
  internal/ledger/ internal/flock/ internal/delegate/ internal/spawn/ internal/contract/ internal/redact/
  internal/waiting/ internal/board/ internal/otel/ internal/trace/ internal/tools/ internal/tray/ internal/agy/ internal/task/'
declare -A heavy=(
  # andon dispatcher・andon issue・andon issue gate・kanban を打つ。ANDON_HOME を package/ に向け、gate.json とフックを読む
  [tests/andon-dispatcher.sh]="$go_issue package/gate.json package/hooks/"
  # andon issue・andon design start・kanban を打つ。ANDON_HOME を package/ に向け、gate.json を読む（review: off の課題のレベル）
  [tests/andon-issue.sh]="$go_issue package/gate.json"
  # andon issue gate・andon delegation・andon issue・kanban を打つ。ANDON_HOME を package/ に向け、gate.json を読む
  [tests/andon-gate.sh]="$go_issue package/gate.json"
  # image/apply-main.sh を当て、焼いた andon の help・version と kanban --version を打つ
  [tests/apply-main.sh]="image/apply-main.sh cmd/andon/ cmd/kanban/ internal/cli/ internal/pkgversion/
    internal/ledger/ internal/delegate/ internal/spawn/ internal/contract/ embed.go"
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
# --isolation-verify: job isolation で tests/verify-andon.sh の場面をどこまで回すかを1語で出す。検査の土台を変えたら all（番兵の作り方や
#   検査の環境が変わると、どの場面の隔離も変わりうる）。ほかは changed で、job は tests の job と同じ ANDON_VERIFY_CHANGED=1 と
#   ANDON_VERIFY_BASE を渡し、verify-andon.sh は変えたものに関係する場面だけを回す。全部の場面の隔離は週1回の点検 check-isolation が見る
if [ "${1:-}" = --isolation-verify ]; then
  depth=changed
  while IFS= read -r p; do # 入力は終わりまで読む（CI は pipefail で git diff から渡す）
    if iso_base "$p"; then depth=all; fi
  done
  echo "$depth"
  exit 0
fi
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

# --verify: tests/run --changed が verify-andon.sh を地図の形だけ（--shape。目次・節・見るファイル・名指し・手順が名指す command の実在）で
#   回してよければ shape、偽のセルの道と当たる場合を回すなら full を出す。tests/run は shape のとき ANDON_VERIFY_SHAPE=1 を渡し、full のとき
#   ANDON_VERIFY_CHANGED=1（変えたものに関係する場面だけ。PR の CI と同じ選び方）と ANDON_VERIFY_NOSELF=1（自分の確かめを回さない）を渡す。
#   full は、変えたものに地図の側（検証の skill の置き場・tests/verify-andon.sh・それが読む tests/lib/）が1つでも混ざるときだけ。
#   コード・文書・ほかの検査・知らないパスだけの回は shape で、既にある場面が落ちることは PR の CI か main の回で分かる（ADR-0078 決めたこと 11）。
#   変えたものが無ければ shape。tests/lib/ は全部を地図の側に数える（verify-andon.sh が読む andon.sh は isolate.sh などを読み、読む先が移っても漏らさない）。
#   CI はこの判定を使わない
if [ "${1:-}" = --verify ]; then
  depth=shape
  while IFS= read -r p; do # 入力は終わりまで読む（pipefail で渡されても前のコマンドを落とさない）
    case "$p" in
      .claude/skills/verify-andon | .claude/skills/verify-andon/* | .agents/skills/verify-andon | .agents/skills/verify-andon/*) depth=full ;;
      tests/verify-andon.sh | tests/lib/*) depth=full ;;
    esac
  done
  echo "$depth"
  exit 0
fi

# sees <部分> <パス>: パスが部分に入るか
sees() {
  case "$1" in
    */) [[ "$2" == "$1"* ]] ;;
    *'*'*) [[ "$2" == $1 && "${2%/*}" == "${1%/*}" ]] ;;
    *) [ "$2" = "$1" ] ;;
  esac
}

# agents-md.sh は AGENTS.md の「決まり｜守らせるもの」の表を見る。AGENTS.md だけの PR でも走るよう、いつもの側に置く（ADR-0035 決めたこと 6）。
# verify-andon.sh は検証の skill の目次・地図・名指す command の実在を見る。名指す command を消すコードの PR でも、skill の文だけの PR でも
# 走るよう、いつもの側に置く（ADR-0035 決めたこと 5）。tests/run --changed は、地図の側を変えていない回では形だけを回させる（上の --verify）。
# shell-and.sh は tests/ の下のシェルの、set -e で止まらない A && B の判定を見る。検査の1本だけを書き換えた PR でも走るよう、いつもの側に置く
# shell-sigpipe.sh は tests/ の下のシェルの、pipefail の下の pipe の後ろの途中で抜ける読み手（head・grep -q）を見る。同じ理由でいつもの側に置く
# readme.sh は 2 つの README の構成と、README が指す相対リンクの先が在ることを見る。README が指す文書を消す・動かす PR でも走るよう、
# いつもの側に置く（ADR-0046 決めたこと 10）
declare -A run=([tests/public.sh]=1 [tests/public-selftest.sh]=1 [tests/smoke.sh]=1 [tests/ci.sh]=1 [tests/words.sh]=1 [tests/words-selftest.sh]=1 [tests/agents-md.sh]=1 [tests/verify-andon.sh]=1 [tests/shell-and.sh]=1 [tests/shell-sigpipe.sh]=1 [tests/readme.sh]=1)
light=false # 重い検査を除く全部
all=false   # 重い検査も含む全部（知らないパス）
paths=()
while IFS= read -r p; do
  [ -n "$p" ] || continue
  paths+=("$p")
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
    # commands.md は andon の葉の表から作る一覧（ADR-0053 決めたこと 16）。作り直しても変わらないかを commands.sh が見る
    docs/commands.md) run[tests/commands.sh]=1 ;;
    # adr-index.sh は ADR の索引・状態行（ADR-0033）、ADR ごとの決定の記録（docs/decisions/・decisions.md §14）、
    # docs/adr/README.md の一覧の見出しのバージョンと CHANGELOG.md の一番上のバージョン（ADR-0055）を突き合わせる
    docs/adr/*) run[tests/package.sh]=1 run[tests/adr-index.sh]=1 ;;
    docs/decisions.md | docs/decisions/* | CHANGELOG.md) run[tests/adr-index.sh]=1 ;;
    tests/kanban/*) run[tests/kanban.sh]=1 ;;
    # ADR の番号を取る command（ADR-0055 決めたこと 6）。検査ではないので名前に .sh を付けない。打つのは adr-new.sh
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
    # 判定の道具は tests/ci.sh（いつも）が見る。image-scope.sh は image.sh も（image-scope が見る）
    tests/lib/scope.sh | tests/lib/docs-scope.sh | tests/lib/image-scope.sh) ;;
    tests/lib/*) all=true ;;
    tests/*.sh) [ -f "$p" ] && run[$p]=1 ;;
    # repo の中の skill の置き場（ADR-0035 決めたこと 4）。image にも andon にも入らない。形は verify-andon.sh、語は words.sh（どちらもいつもの分）
    .claude/skills/* | .agents/skills/*) ;;
    # 検査のシェルを Bash で書き換える呼び出しを断る、この repo の Claude Code のフック。image にも andon にも入らない。.claude/settings.json は知らないパスのまま
    .claude/hooks/test-shell-edit) run[tests/shell-edit-hook.sh]=1 ;;
    # 裏の tests/run が走っている間、同じ worktree への書き込みを断る、この repo の Claude Code のフック。image にも andon にも入らない
    .claude/hooks/tests-run-edit) run[tests/tests-run-edit-hook.sh]=1 ;;
    # yomiyasu の許可の一覧。image にも andon にも入らない。正との突き合わせは package.sh の節（tests/package/23-yomiyasu-words.sh）、語は words.sh（いつもの分）
    .yomiyasu-words/*) run[tests/package.sh]=1 ;;
    # tray（ADR-0064）。tests/*.sh は読まず、job tray が回す。いつもの分だけ
    tray/*) ;;
    # Go のテスト（go test ./... が見る）・人用の文書は、いつもの分だけ
    # REVIEW.md は package.sh の節 29 が項目（検証の道・照らす条件の表の行の広さ）の文と番号を skill と地図の目次に突き合わせる
    REVIEW.md) run[tests/package.sh]=1 ;;
    cmd/*_test.go | internal/*_test.go | docs/* | tests/* | README.md | README.ja.md | AGENTS.md | SECURITY.md | LICENSE) ;;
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
