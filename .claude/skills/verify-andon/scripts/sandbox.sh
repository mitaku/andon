# sandbox.sh: journeys/*.sh が source する。切り離した場所を作り、セルに入っている本物の andon・`kanban`・`/opt/andon` で動かす。
#   - drive.sh が渡す VERIFY_TMP の下だけに書く。HOME・kanban・git の設定・状態の置き場を一時へ向ける（tests/lib/isolate.sh）。
#   - andon と kanban は PATH にある本物（当てたもの）。ANDON_HOME は外すので、パッケージは既定の /opt/andon（当てたもの）。
#   - 偽の hc と gh を PATH の先頭に置く。本物の端末と GitHub には届かない。呼ばれた引数は $tmp/hc.calls・$tmp/gh.calls に残る。
#     偽の hc: get <addr> --json は $tmp/hc/<addr>.json を返す（無ければ 1）。ls は $tmp/hc/ls.json を返す（無ければ何も出さない）。ほかは記録して 0。
#     偽の gh: pr view <url> --json … -q … は、欄 headRefOid を $tmp/gh/head、欄 headRefName を $tmp/gh/branch（求めた欄のファイルが
#       無ければ 1）、欄 state を OPEN で答える。--json の欄と -q の式は並びに依らずに読み、求めた欄だけを切る（読みに欄を足しても直さない）。
#       知っている読みは、-q の式を持ち、欄 headRefOid・headRefName・state のどれかを求めるもの（ほかの欄を足しても答え、元に無い欄は null）。
#       PR のファイル（api --paginate --slurp repos/<owner>/<repo>/pulls/<n>/files）は $tmp/gh/files、
#       差分（pr diff <n> --repo <owner>/<repo>）は $tmp/gh/diff（どちらも無ければ 1）。ほかは記録して 99。
# 読んだあとに使えるもの: common.sh の分と $andon・$kanban・ledger_init <prefix>
. "$(dirname "${BASH_SOURCE[0]}")/common.sh"
andon=$(command -v andon) kanban=$(command -v kanban)
[ -n "$andon" ] && [ -n "$kanban" ] || { echo "FAIL andon か kanban が PATH に無い"; exit 1; }
. "${VERIFY_REPO:?}/tests/lib/isolate.sh"
unset ANDON_HOME
export HOME="$tmp/home" GIT_CONFIG_GLOBAL="$tmp/gitconfig" GIT_CONFIG_NOSYSTEM=1
export GIT_AUTHOR_NAME=verify GIT_AUTHOR_EMAIL=verify@example.com GIT_COMMITTER_NAME=verify GIT_COMMITTER_EMAIL=verify@example.com
mkdir -p "$HOME" "$tmp/bin" "$tmp/hc" "$tmp/gh"
cat >"$tmp/bin/hc" <<EOF
#!/bin/sh
echo "hc \$*" >>"$tmp/hc.calls"
if [ "\$1" = get ] && [ "\$3" = --json ]; then cat "$tmp/hc/\$2.json" 2>/dev/null || exit 1; fi
if [ "\$1" = ls ]; then cat "$tmp/hc/ls.json" 2>/dev/null; fi
exit 0
EOF
cat >"$tmp/bin/gh" <<EOF
#!/bin/sh
echo "gh \$*" >>"$tmp/gh.calls"
case "\$*" in
  "api --paginate --slurp repos/"*"/pulls/"*"/files") exec cat "$tmp/gh/files" ;;
  "pr diff "*" --repo "*) exec cat "$tmp/gh/diff" ;;
esac
f= q= p=
for a; do case \$p in --json) f=\$a ;; -q|--jq) q=\$a ;; esac; p=\$a; done
case "\$1 \$2 \$4:,\$f,:\$q" in   # -q で読み、欄 headRefOid・headRefName・state のどれかを求める読みだけ
  "pr view --json:"*,headRefOid,*:?*|"pr view --json:"*,headRefName,*:?*|"pr view --json:"*,state,*:?*) ;;
  *) echo "偽の gh: 知らない呼び出し \$*" >&2; exit 99 ;;
esac
case ",\$f," in *,headRefOid,*) h=\$(cat "$tmp/gh/head") || exit 1 ;; esac
case ",\$f," in *,headRefName,*) b=\$(cat "$tmp/gh/branch") || exit 1 ;; esac
jq -n --arg h "\${h:-}" --arg b "\${b:-}" '{headRefOid: \$h, headRefName: \$b, state: "OPEN"}' |
  jq -c --arg f "\$f" '. as \$v | reduce (\$f | split(","))[] as \$k ({}; .[\$k] = \$v[\$k])' | jq -r "\$q"
EOF
chmod +x "$tmp/bin/hc" "$tmp/bin/gh"
export PATH="$tmp/bin:$PATH"

# ledger_init <prefix>: $tmp/project に kanban を作り、KANBAN_ROOT を向ける。Chief of Staff は端末 tc
#   init に --root を渡し、KANBAN_ROOT を先に向ける。道が KANBAN_ROOT を受け継いでいると、--root 無しの init はそれを指し、
#   そこが空なら kanban を作る（kanban なら「already a ledger」で 0 を返し、道の kanban はできない）。
#   KANBAN_ROOT は cd したあとの $PWD にする（$tmp が相対のパスでも、kanban を $tmp/project の中に入れ子に作らない）。
#   init が落ちたら道を止める
ledger_init() {
  mkdir -p "$tmp/project" && cd "$tmp/project" || exit 1
  export KANBAN_ROOT=$PWD
  "$kanban" init --root "$KANBAN_ROOT" --prefix "$1" >/dev/null || { echo "FAIL $KANBAN_ROOT に kanban を作れない"; exit 1; }
  HC_TERMINAL_ID=tc "$kanban" config set chief_of_staff=tc >/dev/null
}
