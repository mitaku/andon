#!/usr/bin/env bash
set -euo pipefail
cd "$(dirname "$0")/.."

# Go のバージョンは mise.toml の go に揃える（docker が無くても見る）: go.mod の go と、image/Dockerfile の段 bin（kanban・andon を焼く golang）
mise_go=$(sed -n 's/^go = "\(.*\)"$/\1/p' mise.toml)
mod_go=$(sed -n 's/^go \([0-9.]*\)$/\1/p' go.mod)
img_go=$(sed -n 's/^FROM golang:\([0-9.]*\)-.* AS bin$/\1/p' image/Dockerfile)
[ -n "$mise_go" ] || { echo "FAIL image: mise.toml に go のバージョンが無い" >&2; exit 1; }
if [ "$mod_go" != "$mise_go" ]; then
  echo "FAIL image: go.mod の go（${mod_go:-<無い>}）が mise.toml の go（$mise_go）と違う" >&2
  exit 1
fi
if [ "$img_go" != "$mise_go" ]; then
  echo "FAIL image: image/Dockerfile の golang（${img_go:-<無い>}）が mise.toml の go（$mise_go）と違う" >&2
  exit 1
fi

# image は mise の既定の go の設定を持たない（ADR-0063 決めたこと 2・9）: 注釈でない行に、既定のバージョンの ARG と
# ~/.config/mise/config.toml を書く行が無い。当たる場合があることを、消した形の行と注釈の行で先に確かめる
default_go_lines() { grep -vE '^[[:space:]]*#' | grep -E 'DEFAULT_GO_VERSION|\.config/mise/config\.toml' || true; }
probe=$(printf '%s\n' '# 注釈の DEFAULT_GO_VERSION は当たらない' 'ARG DEFAULT_GO_VERSION=1.27.3' \
  " && printf '[tools]\\ngo = \"%s\"\\n' \"\${DEFAULT}\" >\"\${HOME}/.config/mise/config.toml\"" | default_go_lines)
if [ "$(wc -l <<<"$probe")" != 2 ] || [[ "$probe" == *注釈* ]]; then
  printf '%s\n' "$probe" >&2
  echo "FAIL image: 既定の go の行を探す検査が、消した形の 2 行に当たらない（か、注釈に当たる）" >&2
  exit 1
fi
hits=$(default_go_lines <image/Dockerfile)
if [ -n "$hits" ]; then
  printf '%s\n' "$hits" >&2
  echo "FAIL image: image/Dockerfile が mise の既定の go を持つ（言語の道具のバージョンの正は案件の repo の mise.toml）" >&2
  exit 1
fi
echo 'ok   image: image/Dockerfile に mise の既定の go（DEFAULT_GO_VERSION・~/.config/mise/config.toml）が無い（消した形の 2 行には当たる）'

# 外から取る curl は、一時的な 403・618 を取り直す（docker が無くても見る）。aqua の入れ手が中で打つ curl
# （--retry 5 --fail -L）は、curl の既定では 403・618 を取り直さず、image の build が落ちていた。
# (1) image/Dockerfile で外から取る命令は、curl を打つ RUN だけで、どれも次の形で始まる:
#   RUN --mount=type=bind,source=image/curlrc,target=/tmp/andon-curl/.curlrc \
#       export CURL_HOME=/tmp/andon-curl \
#    && …
# 続きの行（\ のあとの空白も）と RUN の heredoc を1つの命令に繋げ、命令の語は大文字と小文字を区別しない。
# curl は打つ位置（命令の頭・&&・;・| などのあと）にあるものだけを数える（apt の顔ぶれの curl は数えない）。
# 決まった形でない RUN・設定を読ませない打ち方（-q・-K・env -・unset CURL_HOME）・wget・ADD の URL・exec 形式は当てる。
# 字面で見るので、変数や別の言語で curl を打つ形は見ない
fetch_runs_unguarded() {
  local line first='' body='' delim='' cont=0
  local heredoc='(^|[^<])<<-?["'\'']?([A-Za-z_][A-Za-z0123456789_]*)' blank='^[[:space:]]*(#|$)'
  while IFS= read -r line || [ -n "$line" ]; do
    if [ -n "$delim" ]; then
      if [[ "$line" =~ ^[[:space:]]*"$delim"[[:space:]]*$ ]]; then
        delim=''
        fetch_check "$first" "$body"
      else
        body+="; $line"
      fi
      continue
    fi
    if [ "$cont" = 0 ]; then
      if [[ "$line" =~ $blank ]]; then continue; fi
      first=$line body=''
    elif [[ "$line" =~ ^[[:space:]]*# ]]; then
      continue
    fi
    if [[ "$line" =~ \\[[:space:]]*$ ]]; then
      body+=" ${line%\\*}" cont=1
      continue
    fi
    body+=" $line" cont=0
    if [[ "$body" =~ $heredoc ]]; then
      delim=${BASH_REMATCH[2]}
      continue
    fi
    fetch_check "$first" "$body"
  done
}
fetch_check() { # fetch_check <命令の1行目> <繋げた命令>。当たれば「1行目 ← 理由」を出す
  local first=$1 b=$2 kw flags='' n
  local mount='--mount=type=bind,source=image/curlrc,target=/tmp/andon-curl/.curlrc'
  local at='(^|&&|\|\||[;|({`!]|\$\(|[[:space:]](then|do|else|exec|time|command|xargs|sudo|env([[:space:]]+-[^[:space:]]+)*))[[:space:]]*([A-Za-z_][A-Za-z0123456789_]*=[^[:space:]]*[[:space:]]+)*'
  b=${b#"${b%%[![:space:]]*}"}
  kw=${b%%[[:space:]]*} kw=${kw^^}
  b=${b#*[[:space:]]}
  if [ "$kw" = ADD ] && [[ "$b" =~ https?:// ]]; then echo "$first ← ADD で URL を取る"; return 0; fi
  [ "$kw" = RUN ] || return 0
  while [[ "$b" =~ ^[[:space:]]*(--[^[:space:]]+)(.*)$ ]]; do flags+=" ${BASH_REMATCH[1]}" b=${BASH_REMATCH[2]}; done
  b=${b#"${b%%[![:space:]]*}"}
  if [[ "$b" == \[* ]]; then
    if [[ "$b" =~ \"(curl|wget)\" ]]; then echo "$first ← exec 形式で取る（CURL_HOME を渡せない）"; fi
    return 0
  fi
  if [[ "$b" =~ ${at}wget([[:space:]]|$) ]]; then echo "$first ← wget で取る"; return 0; fi
  [[ "$b" =~ ${at}curl([[:space:]]|$) ]] || return 0
  if [[ " $flags " != *" $mount "* ]]; then echo "$first ← image/curlrc を bind mount しない"; return 0; fi
  if ! [[ "$b" =~ ^export[[:space:]]+CURL_HOME=/tmp/andon-curl[[:space:]]+\&\& ]]; then
    echo "$first ← 頭で export CURL_HOME=/tmp/andon-curl を打たない"
    return 0
  fi
  n=${b//CURL_HOME/}
  if [ $(((${#b} - ${#n}) / 9)) != 1 ]; then echo "$first ← CURL_HOME を頭のほかでも触る"; return 0; fi
  local norc='curl[[:space:]]+(-q|--disable)|curl[[:space:]][^;&|]*[[:space:]](-K|--config)([[:space:]=]|$)|(^|[^[:alnum:]_-])env[[:space:]]+-'
  if [[ "$b" =~ $norc ]]; then
    echo "$first ← curl に設定を読ませない打ち方がある"
  fi
  return 0
}
# 当たる場合と当たらない場合を写しで先に確かめる（=== bad は1つ当たり、=== good は当たらない）
fetch_cases=$(cat <<'CASES'
=== good
RUN apt-get install -y ca-certificates curl git
=== good
# RUN curl -fsSL https://example.com/x
=== good
RUN --mount=type=bind,source=image/curlrc,target=/tmp/andon-curl/.curlrc \
    export CURL_HOME=/tmp/andon-curl \
 && curl -fsSL -o /tmp/x "https://example.com/x" \
 && echo ok | sha256sum -c - || true
=== bad
RUN echo x \
 && curl -fsSL -o /tmp/y https://example.com/y
=== bad
RUN --mount=type=bind,source=image/curlrc,target=/tmp/andon-curl/.curlrc \
 curl -fsSL https://example.com/z
=== bad
RUN curl https://example.com/x -o /tmp/x
=== bad
RUN <<SH
curl -fsSL https://example.com/x
SH
=== bad
RUN echo x \
 && curl -fsSL https://example.com/x
=== bad
RUN --mount=type=bind,source=image/curlrc,target=/tmp/andon-curl/.curlrc \
    export CURL_HOME=/tmp/andon-curlX \
 && curl -fsSL https://example.com/x
=== bad
RUN --mount=type=bind,source=image/curlrc,target=/tmp/andon-curl/.curlrc \
    curl -fsSL https://example.com/x && export CURL_HOME=/tmp/andon-curl
=== bad
RUN --mount=type=bind,source=image/curlrc,target=/tmp/andon-curl/.curlrc \
    ( export CURL_HOME=/tmp/andon-curl ) && curl -fsSL https://example.com/x
=== bad
RUN --mount=type=bind,source=image/curlrc,target=/tmp/andon-curl/.curlrc \
    export CURL_HOME=/tmp/andon-curl \
 && curl -q -fsSL https://example.com/x
=== bad
RUN --mount=type=bind,source=image/curlrc,target=/tmp/andon-curl/.curlrc \
    export CURL_HOME=/tmp/andon-curl \
 && curl -fsSL -K /dev/null https://example.com/x
=== bad
RUN --mount=type=bind,source=image/curlrc,target=/tmp/andon-curl/.curlrc \
    export CURL_HOME=/tmp/andon-curl \
 && env -i PATH=/usr/bin curl -fsSL https://example.com/x
=== bad
RUN --mount=type=bind,source=image/curlrc,target=/tmp/andon-curl/.curlrc \
    export CURL_HOME=/tmp/andon-curl \
 && unset CURL_HOME && curl -fsSL https://example.com/x
=== bad
run curl -fsSL https://example.com/x
=== bad
RUN wget https://example.com/x
=== bad
ADD https://example.com/x /tmp/x
=== bad
RUN ["curl", "-fsSL", "https://example.com/x"]
=== bad
RUN grep -q x <<<"$y" && curl -fsSL https://example.com/x
CASES
)
case_run() { # case_run <bad|good> <写し>
  local hit
  hit=$(fetch_runs_unguarded <<<"$2")
  if { [ "$1" = bad ] && [ "$(grep -c . <<<"$hit" || true)" != 1 ]; } || { [ "$1" = good ] && [ -n "$hit" ]; }; then
    printf '%s\n--- 当たったもの:\n%s\n' "$2" "$hit" >&2
    echo "FAIL image: 外から取る命令の検査が、写しの $1 の場合を見分けない" >&2
    exit 1
  fi
}
kind='' text='' ncase=0
while IFS= read -r line; do
  if [[ "$line" =~ ^===\ (bad|good)$ ]]; then
    if [ -n "$kind" ]; then case_run "$kind" "$text"; ncase=$((ncase + 1)); fi
    kind=${BASH_REMATCH[1]} text=''
  else
    text+="$line"$'\n'
  fi
done <<<"$fetch_cases"
case_run "$kind" "$text"
ncase=$((ncase + 1))
if [ "$ncase" != 20 ]; then
  echo "FAIL image: 外から取る命令の検査の写しが 20 でない（$ncase）" >&2
  exit 1
fi
hits=$(fetch_runs_unguarded <image/Dockerfile)
if [ -n "$hits" ]; then
  printf '%s\n' "$hits" >&2
  echo "FAIL image: image/Dockerfile で外から取る命令が image/curlrc を読ませない（一時的な 403・618 で build が落ちる）" >&2
  exit 1
fi
# aqua の本体と道具は aqua が Go で取り（curlrc が効かない）、429・5xx しか取り直さないので、入れ手と aqua install --all は
# 打ち直しの輪（for i in 1 2 3; do <命令> && break; …）の中で打つ。当たる場合を、輪の外で打つ写しで先に確かめる
aqua_unretried() {
  local line prev='' n=0
  while IFS= read -r line || [ -n "$line" ]; do
    n=$((n + 1))
    if [[ "$line" =~ ^[[:space:]]*# ]]; then continue; fi
    # 打つ形の aqua install（オプションか行の終わりが続く）だけを数え、知らせの文（echo "aqua install が…"）は数えない
    if [[ "$line" =~ (bash[[:space:]]+/tmp/aqua-installer|aqua[[:space:]]+(install|i)([[:space:]]+-|[[:space:]]*(\&\&|\\|$))) ]]; then
      if ! [[ "$prev" =~ for[[:space:]]+i[[:space:]]+in[[:space:]]+1[[:space:]]+2[[:space:]]+3\;[[:space:]]+do[[:space:]]*\\$ ]] \
        || ! [[ "$line" =~ ^[[:space:]]*(bash[[:space:]]+/tmp/aqua-installer|aqua[[:space:]]+(install|i))[^\;\&\|]*\&\&[[:space:]]+break\;[[:space:]]*\\$ ]]; then
        echo "$n: $line"
      fi
    fi
    prev=$line
  done
}
probe=$(printf '%s\n' 'RUN aqua install --all \' ' && bash /tmp/aqua-installer -v x \' 'RUN for i in 1 2 3; do \' \
  '      aqua install --all; break; \' 'RUN for i in 1 2 3; do \' '      aqua install --all && break; \' '# aqua install は注釈' \
  '      echo "aqua install が落ちた" >&2; \' 'RUN aqua i -a \' | aqua_unretried)
if [ "$(grep -c . <<<"$probe" || true)" != 4 ] || [[ "$probe" == *"6:"* ]] || [[ "$probe" == *注釈* ]]; then
  printf '%s\n' "$probe" >&2
  echo "FAIL image: 輪の外の aqua を探す検査が、写しの輪の外の 4 行に当たらない（か、輪の中・注釈に当たる）" >&2
  exit 1
fi
hits=$(aqua_unretried <image/Dockerfile)
want_aqua=$(grep -cE '^[^#]*(bash /tmp/aqua-installer|aqua install --all)' image/Dockerfile || true)
if [ -n "$hits" ] || [ "$want_aqua" -lt 2 ]; then
  printf '%s\n' "$hits" >&2
  echo "FAIL image: image/Dockerfile の aqua の入れ手か aqua install が打ち直しの輪の外にある（か見つからない。$want_aqua 件）" >&2
  exit 1
fi
echo "ok   image: image/Dockerfile の aqua の入れ手と aqua install（${want_aqua} 件）は、打ち直しの輪の中で打つ（輪の外の写し 4 には当たる）"
want_curl=$(grep -c 'curl -fsSL' image/Dockerfile || true)
if [ "$want_curl" -lt 2 ]; then
  echo "FAIL image: image/Dockerfile に curl の取得が見つからない（検査が何も見ていない。$want_curl 件）" >&2
  exit 1
fi
echo "ok   image: image/Dockerfile の curl を打つ RUN（curl ${want_curl} 件）は、どれも image/curlrc を CURL_HOME で読ませる（読ませない写し 17 には当たり、読ませる写し 3 には当たらない）"

# (2) 入れ手と同じ curl の打ち方（--retry 5 --fail -L）で、618・403 を返してから 200 を返す取得先を取る。
# curlrc を読ませないと落ち、image/curlrc を読ませると取り直して取れる。
# 取得先は答える前に記録する（答えたあとに書くと、curl が終わってすぐの kill に負けて、最後の 200 の行が欠けることがある）
if command -v python3 >/dev/null && command -v curl >/dev/null; then
  ctmp=$(mktemp -d)
  mkdir "$ctmp/none" "$ctmp/rc"
  cp image/curlrc "$ctmp/rc/.curlrc"
  python3 -c '
import http.server, sys
seen = {}
class H(http.server.BaseHTTPRequestHandler):
    def do_GET(self):
        n = seen[self.path] = seen.get(self.path, 0) + 1
        code = {1: 618, 2: 403}.get(n, 200)
        body = b"aqua\n" if code == 200 else b"no\n"
        with open(sys.argv[2], "a") as f:
            f.write("%s %d\n" % (self.path, code))
        self.send_response(code)
        self.send_header("Content-Length", str(len(body)))
        self.end_headers()
        self.wfile.write(body)
    def log_message(self, *a):
        pass
s = http.server.HTTPServer(("127.0.0.1", 0), H)
open(sys.argv[1] + ".tmp", "w").write(str(s.server_address[1]))
__import__("os").rename(sys.argv[1] + ".tmp", sys.argv[1])
s.serve_forever()
' "$ctmp/port" "$ctmp/seen" &
  csrv=$!
  for _ in $(seq 50); do [ -s "$ctmp/port" ] && break; sleep 0.1; done
  cport=$(cat "$ctmp/port" 2>/dev/null || true)
  fetch() { # fetch <CURL_HOME> <path>。HOME と XDG_CONFIG_HOME も空のフォルダへ向け、手元の .curlrc を読まない
    env HOME="$ctmp/none" XDG_CONFIG_HOME="$ctmp/none" CURL_HOME="$1" \
      curl --retry 5 --fail -L -s -o "$ctmp/out-${2#/}" "http://127.0.0.1:$cport$2"
  }
  set +e
  fetch "$ctmp/none" /before; before=$?
  fetch "$ctmp/rc" /after; after=$?
  set -e
  kill "$csrv" 2>/dev/null || true
  wait "$csrv" 2>/dev/null || true
  seen=$(cat "$ctmp/seen" 2>/dev/null || true)
  got=$(cat "$ctmp/out-after" 2>/dev/null || true)
  rm -rf "$ctmp"
  if [ -z "$cport" ]; then
    echo "FAIL image: 取り直しを確かめる取得先が立たない" >&2
    exit 1
  fi
  if [ "$before" = 0 ] || [ "$(grep '^/before ' <<<"$seen" || true)" != '/before 618' ]; then
    printf '%s\n' "$seen" >&2
    echo "FAIL image: curlrc を読ませない curl が 618 で落ちない（終了コード $before。検査が取り直しの差を見ていない）" >&2
    exit 1
  fi
  if [ "$after" != 0 ] || [ "$got" != aqua ] \
    || [ "$(grep '^/after ' <<<"$seen" || true)" != "$(printf '%s\n' '/after 618' '/after 403' '/after 200')" ]; then
    printf '%s\n' "$seen" >&2
    echo "FAIL image: image/curlrc を読ませた curl が 618・403 のあと取り直さない（終了コード $after）" >&2
    exit 1
  fi
  echo 'ok   image: image/curlrc を読ませた curl は 618・403 のあと取り直して取れる（読ませないと 618 で落ちる）'
elif [ "${CI:-false}" = true ]; then
  echo 'FAIL image: CI requires python3 and curl' >&2
  exit 1
fi

if ! command -v docker >/dev/null || ! docker info >/dev/null 2>&1; then
  if [ "${CI:-false}" = true ]; then
    echo 'FAIL image: CI requires Docker' >&2
    exit 1
  fi
  echo 'SKIP image: Docker is unavailable; build and runtime checks require CI'
  exit 0
fi
tmp=$(mktemp -d)
plant=$tmp/andon-imgtest
# セルの compose を片付ける。boot がコンテナの利用者で /workspace に書いたものは root でオーナーを戻してから消す
# compose の補間に要る値は bin/bootstrap と同じものを渡す
dc() { ANDON_IMAGE=andon-imgtest:local ANDON_SLUG=imgtest ANDON_ENTRY=1 docker compose --project-name andon-imgtest --project-directory "$plant" -f "$plant/.andon/compose.yaml" "$@"; }
cleanup() {
  if [ -f "$plant/.andon/compose.yaml" ]; then
    dc down -v --remove-orphans >/dev/null 2>&1 || true
  fi
  docker volume rm andon-imgtest_gh >/dev/null 2>&1 || true
  docker image rm andon-imgtest:local >/dev/null 2>&1 || true
  docker run --rm --user 0 -v "$tmp:/t" andon:test chown -R "$(id -u):$(id -g)" /t >/dev/null 2>&1 || true
  rm -rf "$tmp"
}
trap cleanup EXIT
# 焼くのは image/build.sh（CI とセルの bin/bootstrap rebuild --from も同じもの）。kanban・andon の go build も docker の中
bash image/build.sh . andon:test
rev=$(docker image inspect andon:test --format '{{index .Config.Labels "org.opencontainers.image.revision"}}')
want=$(git rev-parse HEAD 2>/dev/null || echo unknown)
case "$rev" in
  "$want" | "$want-dirty") ;;
  *) echo "FAIL image: label org.opencontainers.image.revision が checkout の commit でない（$rev / $want）" >&2; exit 1 ;;
esac
# andon version が焼いた commit を返す（ADR-0028 P0-1）。汚れた checkout から焼いたなら食い違いが立つ
ver=$(docker run --rm --network none andon:test andon version)
case "$rev" in *-dirty | unknown) drift=true ;; *) drift=false ;; esac
wantc=$want
[ "$want" != unknown ] || wantc=null
if [ "$(jq -r .commit <<<"$ver")" != "$wantc" ] || [ "$(jq -r .source <<<"$ver")" != image ] || [ "$(jq -r .drift <<<"$ver")" != "$drift" ]; then
  echo "FAIL image: andon version が焼いた commit（$want・食い違い $drift）を返さない: $ver" >&2
  exit 1
fi
# version.json に commit の時刻を焼く（ADR-0074 決めたこと 4。host-install が別のセルの置いた部品と新しい古いを比べる）
if [ "$want" != unknown ]; then
  wantt=$(git log -1 --format=%ct HEAD)
  vj=$(docker run --rm --network none andon:test cat /opt/andon/version.json)
  gott=$(jq -r .commit_time <<<"$vj")
  if [ "$gott" != "$wantt" ]; then
    echo "FAIL image: /opt/andon/version.json の commit_time が checkout の commit の時刻（$wantt）でない: $gott" >&2
    exit 1
  fi
fi
# seccomp はセルの compose（package/compose.yaml）と同じ unconfined。Chromium の sandbox は user namespace を作り、docker の既定の seccomp はそれを拒む
docker run --rm --network none --security-opt seccomp=unconfined andon:test bash -euc '
  test "$(id -un):$(id -u):$(id -g)" = andon:1000:1000
  ! getent passwd ubuntu
  kanban --version
  ! command -v deck >/dev/null || { echo "deck が残っている" >&2; exit 1; }
  test -d /opt/andon
  andon help | grep -q "andon <名詞> <動詞>"
  test "$(readlink -f /usr/local/bin/andon)" = /opt/andon/bin/andon
  test -f /opt/andon/environment.md
  test -f /opt/andon/compose.yaml
  test -x /opt/andon/host/andon-up
  printf "{\"commit\": \"%040d\"}\n" 0 > /tmp/report.json
  andon schema check report /tmp/report.json
  andon schema check /opt/andon/schema/report.schema.json /tmp/report.json
  test -d "$PLAYWRIGHT_BROWSERS_PATH"
  # apt の取得元は、build で mirror へ向けても（CI の ANDON_APT_MIRROR）image には元の archive・security が残る
  grep -qx "URIs: http://archive.ubuntu.com/ubuntu/" /etc/apt/sources.list.d/ubuntu.sources
  grep -qx "URIs: http://security.ubuntu.com/ubuntu/" /etc/apt/sources.list.d/ubuntu.sources
  test "$(grep -c "^URIs:" /etc/apt/sources.list.d/ubuntu.sources)" = 2
  test ! -e /etc/apt/ubuntu.sources.orig
  # playwright の依存を root で入れても、andon の HOME に root の持ち物を残さない
  test -z "$(find /opt/andon-home -user root -print -quit)"
  # 担当が画面を見て確かめる道具（ADR-0018 受け入れ条件 1・ADR-0018 決めたこと 1）: playwright-cli（`playwright cli` の wrapper）が PATH で引け、
  # 設定なしで Chromium を開き（~/.playwright/cli.config.json）、出力が worktree の git に出ない。/opt/andon-tools/bin は PATH に無いまま
  case ":$PATH:" in *:/opt/andon-tools/bin:*) echo "/opt/andon-tools/bin が PATH にある" >&2; exit 1 ;; esac
  test "$(command -v playwright-cli)" = /opt/andon-home/.local/bin/playwright-cli
  test "$(command -v playwright)" = /opt/andon-home/.local/bin/playwright
  # 出力は1度取ってから grep する（grep -q の早抜けで SIGPIPE になり、pipefail で偽になる）
  out=$(playwright-cli --version)
  grep -qx "Version [0-9.]*" <<<"$out"
  mkdir /tmp/site /tmp/wt
  echo "<h1>andon</h1><button>ok</button>" >/tmp/site/index.html
  (cd /tmp/site && exec python3 -m http.server 8765 --bind 127.0.0.1 >/dev/null 2>&1) &
  srv=$!
  for _ in $(seq 50); do curl -fs -o /dev/null http://127.0.0.1:8765/ && break; sleep 0.1; done
  git -C /tmp/wt init -q
  cd /tmp/wt
  playwright-cli open http://127.0.0.1:8765/ >/dev/null
  out=$(playwright-cli snapshot)
  grep -q "button \"ok\" \[ref=e[0-9]*\]" <<<"$out"
  playwright-cli screenshot >/dev/null
  playwright-cli close >/dev/null
  png=$(find /tmp/playwright-cli -name "*.png")
  test "$(wc -l <<<"$png")" = 1
  test "$(head -c 8 "$png" | od -An -tx1 | tr -d " ")" = 89504e470d0a1a0a
  test -z "$(git status --porcelain --ignored)"
  cd /workspace
  kill "$srv"
  hc --version
  node --version
  python3 --version
  claude --version
  codex --version
  portless --version
  rg --version
  fzf --version
  jq --version
  usage --version
  # 対話の bash（bash -ic）に Tab 補完・履歴・プロンプト・fzf が入っていること。HISTFILE は volume（state）の下
  out=$(bash -ic "complete -p git gh hc andon kanban just mise; echo HISTFILE=\$HISTFILE; echo PS1=\$PS1; (bind -X; bind -s) | grep -c fzf" 2>/dev/null)
  for c in git gh hc andon kanban just mise; do grep -q " $c\$" <<<"$out" || { echo "no completion for $c" >&2; exit 1; }; done
  grep -qx "HISTFILE=/opt/andon-home/.local/state/bash/history" <<<"$out"
  grep -q "PS1=.*__git_ps1" <<<"$out"
  test "$(tail -1 <<<"$out")" -gt 0
  # ログインシェル（ssh が起動する形）でも ~/.profile → ~/.bashrc で同じものが読まれること
  login=$(bash -lic "complete -p hc; echo HISTFILE=\$HISTFILE" 2>/dev/null)
  grep -q " hc\$" <<<"$login"
  grep -qx "HISTFILE=/opt/andon-home/.local/state/bash/history" <<<"$login"
'
# ~/.bashrc を読まない非対話のシェル（担当・レビュアーの道具の呼び出し）でも、repo の mise.toml の go が PATH で引ける（ENV の PATH の mise の shims）。
# shims が aqua の bin/mise（argv[0] で道具を選ぶ proxy）を指すと go を aqua の道具として探して落ちるので、その形も落ちる。
# network none なので go は取らず、バージョンを名乗るだけの go を mise link で mise.toml のバージョンに登録する。
# mise.toml の無い所では、image に既定が無いので go が引けず、MISE_SYSTEM_CONFIG_FILE に mise.toml を渡すと同じ go が引ける
# （役の端末と gate の検査が repo の外で道具を引く形。ADR-0063 決めたこと 3・9・10・受け入れ条件 12）
docker run --rm --network none \
  --mount "type=bind,source=$PWD/mise.toml,target=/tmp/proj/mise.toml,readonly" \
  -e MISE_GO="$mise_go" andon:test bash -euc '
    mkdir -p /tmp/fakego/bin
    printf "#!/bin/sh\necho go version go%s linux/fake\n" "$MISE_GO" >/tmp/fakego/bin/go
    chmod 755 /tmp/fakego/bin/go
    mise link "go@$MISE_GO" /tmp/fakego
    mise trust /tmp/proj/mise.toml
    mise reshim
    out=$(bash --norc --noprofile -c "cd /tmp/proj && go version") || { echo "FAIL image: 非対話のシェルで mise.toml の go が引けない" >&2; exit 1; }
    test "$out" = "go version go$MISE_GO linux/fake" || { echo "FAIL image: 非対話のシェルの go が mise.toml のバージョンでない（$out）" >&2; exit 1; }
    # mise.toml の無い所（一時の置き場・repo の外へ展開した検査）。image は既定の go を持たないので、そのままでは引けない
    bare=$(mktemp -d)
    if out=$(bash --norc --noprofile -c "cd \"$bare\" && go version" 2>&1); then
      echo "FAIL image: mise.toml の無い所で既定の go が引けた（image が mise の既定の go を持つ。$out）" >&2; exit 1
    fi
    out=$(MISE_SYSTEM_CONFIG_FILE=/tmp/proj/mise.toml bash --norc --noprofile -c "cd \"$bare\" && go version") ||
      { echo "FAIL image: mise.toml の無い所で、MISE_SYSTEM_CONFIG_FILE に渡した mise.toml の go が引けない" >&2; exit 1; }
    test "$out" = "go version go$MISE_GO linux/fake" ||
      { echo "FAIL image: MISE_SYSTEM_CONFIG_FILE で引いた go が mise.toml のバージョンでない（$out）" >&2; exit 1; }
    echo "ok   image: 非対話のシェルで mise.toml の go が引け、mise.toml の無い所では MISE_SYSTEM_CONFIG_FILE で同じ go が引ける（既定は無い）"
  '
# .github/workflows/ の全部を image の中の actionlint・ghalint・pinact に通す（ADR-0034 決めたこと 8）。
# ファイルの名前は書かない（workflow を足せば、その workflow も見る）。actionlint は git の repo の外では
# 引数が無いと何も見ないので、ファイルを集めて渡す。ghalint と pinact は .github/workflows/ を自分で探す。
# 見たファイルを「ok workflow <path>」で1行ずつ出す
docker run --rm --network none \
  --mount "type=bind,source=$PWD/.github/workflows,target=/workspace/.github/workflows,readonly" \
  andon:test bash -euc '
    shopt -s nullglob
    files=(.github/workflows/*.yml .github/workflows/*.yaml)
    test "${#files[@]}" -gt 0
    actionlint "${files[@]}"
    ghalint run
    pinact run --fix=false --no-api
    printf "ok workflow %s\n" "${files[@]}"
  '

# セルを立てる道（docs/operate.md の 2・3・5）: ホストへ andon を取り出す → andon cell init → bin/bootstrap up → boot の生成物
docker run --rm --network none andon:test cat /opt/andon/bin/andon >"$tmp/andon"
chmod 755 "$tmp/andon"
"$tmp/andon" cell init imgtest --dir "$plant" --image andon:test --owner owner@example.com
free_port() { python3 -c 'import socket; s=socket.socket(); s.bind(("127.0.0.1", 0)); print(s.getsockname()[1])'; }
printf 'SSH_PORT=%s\nPORTLESS_PORT=%s\nTRAY_PORT=%s\n' "$(free_port)" "$(free_port)" "$(free_port)" >"$plant/.env"
# セルの repo は uid 1000 の持ち物（WSL・cloud-init の既定の利用者。runner は 1000 とは限らないので root で渡す）。
# 公開鍵は docs/operate.md の SSH の節のとおり 700 の .ssh・600 の authorized_keys。.andon/ は bootstrap（runner）が書く
mkdir "$plant/.andon"
docker run --rm --network none --user 0 -v "$plant:/p" andon:test bash -euc '
  mkdir -m 700 /p/.ssh
  ssh-keygen -q -t ed25519 -N "" -C imgtest -f /p/.ssh/id_test
  cp /p/.ssh/id_test.pub /p/.ssh/authorized_keys
  chmod 600 /p/.ssh/authorized_keys
  chown -R 1000:1000 /p
  chmod 777 /p/.andon
'
# andon が uid 1001 だったバージョンの image で作った volume（中身は 1001 の持ち物）。boot が作り直さずに andon へ渡すこと
docker volume create --label com.docker.compose.project=andon-imgtest --label com.docker.compose.volume=gh andon-imgtest_gh >/dev/null
docker run --rm --network none --user 0 -v andon-imgtest_gh:/v andon:test bash -euc 'echo old >/v/hosts.yml; chown -R 1001:1001 /v'
# セルの image は FROM andon:test。docker-container の builder（CI の setup-buildx）は手元の image を見ないので、docker の builder で焼く
# ホストのシェルの TZ はセルに入らない（.env の CELL_TZ が無ければ Asia/Tokyo。下の (a1t) が見る）
# bin/bootstrap は薄い入口: image（andon-imgtest:local）が無いので焼いてから本体を取り出し、本体が ANDON_ENTRY を渡して起動する（ADR-0048）
TZ=UTC BUILDX_BUILDER=default "$plant/bin/bootstrap" up
# (e0) 取り出した本体は image の /opt/andon/host/bootstrap と同じで、image の andon cell init --print bin/bootstrap はセルの bin/bootstrap と同じ（受け入れ条件 11）
docker run --rm --network none andon-imgtest:local cat /opt/andon/host/bootstrap >"$tmp/image-body"
docker run --rm --network none andon-imgtest:local andon cell init --print bin/bootstrap >"$tmp/printed-entry"
if ! cmp -s "$plant/.andon/bootstrap" "$tmp/image-body" || ! cmp -s "$tmp/printed-entry" "$plant/bin/bootstrap" || ! grep -q '^host_install()' "$tmp/image-body"; then
  echo 'FAIL image: .andon/bootstrap が image の本体と違うか、image の andon cell init --print bin/bootstrap がセルの bin/bootstrap と違う' >&2
  exit 1
fi
left=$(find "$plant/.andon" -name 'bootstrap.*' -o -name 'compose.yaml.?*')
if [ -n "$left" ]; then
  printf '%s\n' "$left" >&2
  echo 'FAIL image: 本体か compose.yaml を取り出した一時のファイルが .andon/ に残った' >&2
  exit 1
fi
echo 'ok   image: 薄い入口から起動し、.andon/bootstrap は image の本体と同じで、andon cell init --print bin/bootstrap はセルの入口と同じ（受け入れ条件 11）'
# ログは1度取ってから grep する（dc logs | grep -q だと grep の早抜けで SIGPIPE になり、pipefail で偽になる）
boot_log=$(dc logs dev 2>&1) || true
if ! grep -q '\[andon boot\] ready' <<<"$boot_log" || ! grep -q 'sshd を起動した' <<<"$boot_log" ||
  ! grep -qF '置き場のオーナーを直した: /opt/andon-home/.config/gh（uid 1001 → 1000）' <<<"$boot_log"; then
  printf '%s\n' "$boot_log" >&2
  echo 'FAIL image: compose の起動で andon boot が ready まで走らない（sshd・volume のオーナーの行も見る）' >&2
  exit 1
fi
# (e) 分ける前の入口（ADR-0048 決めたこと 10・15。受け入れ条件 10）: 古い入口が渡すのと同じ ANDON_IMAGE・ANDON_SLUG だけの docker compose は、
# どの sub-command も 0 でない終了で、入口を置き換える 1 行（image の名前入り）を出す。その 1 行をそのまま打つと薄い入口が出る。
# 動いているコンテナは、その前後で ID が変わらず動いたまま。ANDON_ENTRY=1 を足した dc は通る（cid0・cid1 を取る dc ps）。
# exec は補間の誤りで止まらない（CI の本物の docker で確かめた）。古い入口の sh・herdr は exec の前に ps -q と up -d を打ち、そこで止まる
old_dc() { ANDON_IMAGE=andon-imgtest:local ANDON_SLUG=imgtest docker compose --project-name andon-imgtest --project-directory "$plant" -f "$plant/.andon/compose.yaml" "$@"; }
paste_line='docker run --rm andon-imgtest:local andon cell init --print bin/bootstrap > bin/bootstrap.new && install -m 755 bin/bootstrap.new bin/bootstrap && rm bin/bootstrap.new'
cid0=$(dc ps -q dev)
for args in 'up -d' 'up -d --force-recreate' 'down' 'ps' 'ps -q dev' 'logs dev'; do
  read -r -a argv <<<"$args"
  if out=$(old_dc "${argv[@]}" 2>&1); then
    printf '%s\n' "$out" >&2
    echo "FAIL image: 古い入口の docker compose $args が通った（ANDON_ENTRY が無くても止まらない）" >&2
    exit 1
  fi
  # Compose の補間の文は改行を持てないので、置き換える 1 行は案内の行の最後の「: 」のあとに出る（行の末尾がそのまま打てる 1 行）
  line=$(grep -F 'セルの入口 bin/bootstrap が古い' <<<"$out" | sed -n 1p)
  if [[ "$line" != *": $paste_line" ]]; then
    printf '%s\n' "$out" >&2
    echo "FAIL image: 古い入口の docker compose $args が、入口を置き換える 1 行（image の名前入り）を案内の行の最後に出さない" >&2
    exit 1
  fi
done
echo "ok   image: 古い入口の docker compose が出す案内（up -d の例）:"
out=$(old_dc up -d 2>&1) || true
printf '%s\n' "$out" | sed 's/^/       /'
paste_dir=$tmp/paste
mkdir -p "$paste_dir/bin"
(cd "$paste_dir" && bash -c "$paste_line")
if ! cmp -s "$paste_dir/bin/bootstrap" "$plant/bin/bootstrap" || [ "$(stat -c %a "$paste_dir/bin/bootstrap")" != 755 ] || [ -e "$paste_dir/bin/bootstrap.new" ]; then
  echo 'FAIL image: 案内の 1 行をそのまま打って出た bin/bootstrap が、セルの bin/bootstrap と違う（か実行できない・一時のファイルが残る）' >&2
  exit 1
fi
cid1=$(dc ps -q dev)
if [ -z "$cid0" ] || [ "$cid0" != "$cid1" ] || [ "$(docker inspect -f '{{.State.Running}}' "$cid1")" != true ]; then
  echo "FAIL image: 古い入口の docker compose の前後で、動いているコンテナが変わったか止まった（$cid0 / $cid1）" >&2
  exit 1
fi
echo 'ok   image: 古い入口の docker compose は up・down・ps・logs のどれも止まって入口を置き換える 1 行を出し、その 1 行で薄い入口が出て、動いているコンテナはそのまま（ANDON_ENTRY=1 なら通る）'
dc exec -T dev bash -euc '
  andon help >/dev/null
  python3 -c "import json,sys; a,b=(json.load(open(p)) for p in sys.argv[1:]); sys.exit(a!=b)" \
    /opt/andon/settings.json /etc/claude-code/managed-settings.json
  for t in claude claude-medium sonnet fable codex codex-review claude-review chief-of-staff chief-engineer; do
    test -s "$HOME/.config/herdr-core/templates/$t.md"
  done
  test "$(cat "$CLAUDE_CONFIG_DIR/CLAUDE.md")" = "$(printf "@/opt/andon/environment.md\n@/opt/andon/writing.md\n@/workspace/AGENTS.local.md")"
  test -s /opt/andon/environment.md
  test -s /opt/andon/writing.md
  grep -qF "$(head -1 /opt/andon/writing.md)" "$HOME/.codex/AGENTS.md"
  test -s /workspace/AGENTS.local.md
  test "$(readlink "$HOME/.agents/skills/andon-worker")" = /opt/andon/skills/worker
  test "$(stat -c %u:%g "$HOME/.config/gh" "$HOME/.config/gh/hosts.yml" | sort -u)" = 1000:1000
  test "$(cat "$HOME/.config/gh/hosts.yml")" = old
  # ダイジェストのトークンの置き場（ADR-0044 受け入れ条件 15）は volume で、andon だけが読める
  test "$(stat -c %u:%g:%a "$HOME/.config/andon/digest")" = 1000:1000:700 ||
    { echo "FAIL image: ダイジェストのトークンの置き場のオーナーか mode が違う" >&2; exit 1; }
  grep -qF " $HOME/.config/andon/digest " /proc/self/mountinfo ||
    { echo "FAIL image: ダイジェストのトークンの置き場が volume でない" >&2; exit 1; }
  echo "ok   image: ダイジェストのトークンの置き場が volume で、andon の持ち物（mode 700）"
  # agy（ADR-0070 受け入れ条件 16。ADR-0070 決めたこと 10・25・26）: 固定したバージョンが入り、サインインと記録の 2 つの置き場が volume で andon の持ち物。
  # ~/.config/antigravity は agy が作るときと同じ 0700
  out=$(agy --version) || { echo "FAIL image: agy --version が落ちる（$out）" >&2; exit 1; }
  test "$out" = 1.5.21 || { echo "FAIL image: agy --version が 1.5.21 でない（$out）" >&2; exit 1; }
  test "$(stat -c %u:%g "$HOME/.gemini" "$HOME/.config/antigravity" | sort -u)" = 1000:1000 ||
    { echo "FAIL image: agy の置き場が andon の持ち物でない" >&2; exit 1; }
  test "$(stat -c %a "$HOME/.config/antigravity")" = 700 ||
    { echo "FAIL image: ~/.config/antigravity の mode が 700 でない" >&2; exit 1; }
  for d in .gemini .config/antigravity; do
    grep -qF " $HOME/$d " /proc/self/mountinfo || { echo "FAIL image: ~/$d が volume でない" >&2; exit 1; }
  done
  echo "ok   image: agy --version が 1.5.21 で、~/.gemini と ~/.config/antigravity（mode 700）が volume で andon の持ち物"
  test -d /workspace/files
  # Codex の承認・sandbox・rules（docs/image.md の「Codex の承認と sandbox」）。モデルは呼ばない:
  # prompt-input は実効の設定から組んだ permissions の文を出す（承認 never・sandbox なし・network あり＝確認の画面を出さない）。
  # rules は boot が置いたファイルを Codex 自身の execpolicy で引く（gh pr merge・comment・review は forbidden、git push・kanban への書き込みは当たらない）
  cmp /opt/andon/codex.rules "$HOME/.codex/rules/andon.rules"
  pi=$(cd /workspace && codex debug prompt-input x 2>/dev/null)
  for want in "No filesystem sandboxing" "Network access is enabled" "Approval policy is currently never"; do
    grep -qF "$want" <<<"$pi" || { echo "FAIL image: Codex の実効の設定に「$want」が無い" >&2; exit 1; }
  done
  # 実行時と同じく、絶対パスの program も basename の rule で引く
  rules="--resolve-host-executables $(ls "$HOME"/.codex/rules/*.rules | sed "s/^/-r /")"
  # 拒む形: 直接と、引数を取らない wrapper。Codex は `bash -lc` の平らな script を割ってから1つずつ引くので、割ったあとの argv で確かめる
  for c in "gh pr merge 1 --squash" "/usr/bin/gh pr merge 1" "env gh pr merge 1" "command gh pr merge 1" "exec gh pr merge 1" \
    "nohup gh pr merge 1" "nice gh pr merge 1" "sudo gh pr merge 1" "xargs gh pr merge"; do
    test "$(codex execpolicy check $rules $c | jq -r .decision)" = forbidden || { echo "FAIL image: Codex の rules が「$c」を拒まない" >&2; exit 1; }
  done
  # PR の会話欄に書く頭（ADR-0058 決めたこと 4・受け入れ条件 2）。本文を書き直す形と読む形は当たらない
  for c in "gh pr comment 1 --body x" "gh pr review 1 --comment --body x" "env gh pr comment 1 --body x" "env gh pr review 1 --comment --body x" \
    "command gh pr comment 1 --body x" "command gh pr review 1 --comment --body x" "/usr/bin/gh pr comment 1" "xargs gh pr review"; do
    test "$(codex execpolicy check $rules $c | jq -r .decision)" = forbidden || { echo "FAIL image: Codex の rules が「$c」を拒まない" >&2; exit 1; }
  done
  for c in "gh pr view 1" "gh pr edit 1 --attach a.png" "gh pr create --title t"; do
    test "$(codex execpolicy check $rules $c | jq -c .matchedRules)" = "[]" || { echo "FAIL image: 「$c」が rules に当たる（PR の本文を書く形と読む形は通す）" >&2; exit 1; }
  done
  echo "ok   image: Codex の rules が gh pr comment・gh pr review を拒み、gh pr view・edit・create は通す（ADR-0058）"
  # フックが断る pgrep -f・pkill -f（package/hooks/pre-tool-use の cmds）。-f の無い形は当たらない
  for c in "pgrep -f x" "pkill -f x" "pgrep -af x" "pkill --full x" "/usr/bin/pgrep -fl x" "pgrep -fn x" "pkill -of x" "pkill -9 -f x" "pgrep -c -f x" "sudo pkill -TERM --full x" "env pkill -f x" "sudo pkill -f x" "xargs pgrep -f"; do
    test "$(codex execpolicy check $rules $c | jq -r .decision)" = forbidden || { echo "FAIL image: Codex の rules が「$c」を拒まない" >&2; exit 1; }
  done
  for c in "pgrep -x hc" "pkill -TERM -x gopls" "pkill -9 gopls"; do
    test "$(codex execpolicy check $rules $c | jq -c .matchedRules)" = "[]" || { echo "FAIL image: 「$c」が rules に当たる（-f の無い pgrep・pkill は通す）" >&2; exit 1; }
  done
  echo "ok   image: Codex の rules が pgrep -f・pkill -f を拒み、-f の無い pgrep・pkill は通す"
  # 拒めないことが分かっている形（docs/image.md）。rules は token の頭の一致なので、引数を取る wrapper・先頭の代入・$( ) の中・-f の前に引数を取る option か2つ以上の option を置く形は当たらない。
  # 代入・置換・ループを含む script は Codex が割らないので、script ごと1つの argv（bash -lc …）として引かれる。拒めるようになったらここを直す
  for c in "timeout 30 gh pr merge 1" "env FOO=bar gh pr merge 1" "pkill -s KILL -f x" "pgrep -c -x -f x" "pgrep -afl x"; do
    test "$(codex execpolicy check $rules $c | jq -c .matchedRules)" = "[]" || { echo "FAIL image: 拒めないはずの「$c」が rules に当たる（docs と tests を直す）" >&2; exit 1; }
  done
  for c in "FOO=bar gh pr merge 1" "echo \"\$(gh pr merge 1)\"" "while pgrep -f x; do sleep 1; done"; do
    test "$(codex execpolicy check $rules bash -lc "$c" | jq -c .matchedRules)" = "[]" || { echo "FAIL image: 拒めないはずの「$c」が rules に当たる（docs と tests を直す）" >&2; exit 1; }
  done
  # 担当・レビュアーが kanban（projects/<slug>/kanban とその .lock）に書くもの。sandbox なしなので writable_roots は要らない
  for c in "git push -u origin HEAD" "kanban report A-0001" "kanban review A-0001" "tee /workspace/projects/p/kanban/issues/A-0001-r1/library/findings.json"; do
    test "$(codex execpolicy check $rules $c | jq -c .matchedRules)" = "[]"
  done
  test "$(ssh -i /workspace/.ssh/id_test -o BatchMode=yes -o StrictHostKeyChecking=no -o UserKnownHostsFile=/dev/null \
    -o LogLevel=ERROR andon@127.0.0.1 hostname)" = imgtest
'
# (c) boot がセルの repo（/workspace）を信頼済みにしたので、セルの claude と codex を /workspace の下の新しい dir で
# 起動しても信頼の画面が出ない。対照に、信頼の根の外の新しい repo（/tmp）では出ることも見る（画面を読めていることの確かめ）。
# 本物のセルの repo は git なので、ここでも git にしてから起動する（andon cell init の直後は git でない）。最初の画面だけ読んで止める。
# claude は onboarding を済ませた形に、codex は偽の鍵の auth.json を置く（どちらも信頼の画面の前に出る画面を飛ばすため。
# 外へは何も送らない。偽の鍵は見たあと消す）
dc exec -T dev bash -c 'cat >/tmp/pty-probe.py' <tests/lib/pty-probe.py
trust_out=$(dc exec -T dev bash -euc '
  [ -d /workspace/.git ] || git -C /workspace init -q
  python3 -c "import json,sys; p=sys.argv[1]; c=json.load(open(p)); c[\"hasCompletedOnboarding\"]=True; json.dump(c, open(p, \"w\"))" "$CLAUDE_CONFIG_DIR/.claude.json"
  printf "{\"OPENAI_API_KEY\":\"sk-test-not-a-key\"}" >"$HOME/.codex/auth.json"
  mkdir -p /workspace/trust-probe/sub /tmp/untrusted-probe
  git -C /tmp/untrusted-probe init -q
  for t in claude codex; do
    echo "== $t new"; python3 /tmp/pty-probe.py 15 /workspace/trust-probe/sub "$t"
    echo "== $t control"; python3 /tmp/pty-probe.py 15 /tmp/untrusted-probe "$t"
  done
  rm -f "$HOME/.codex/auth.json"
  rm -rf /workspace/trust-probe /tmp/untrusted-probe
' 2>&1) || true
probe() { awk -v h="== $1" '/^== /{on = ($0 == h); next} on' <<<"$trust_out"; }
c_new=$(probe 'claude new') c_ctl=$(probe 'claude control') x_new=$(probe 'codex new') x_ctl=$(probe 'codex control')
if [[ $c_new == *'trust this folder'* || $c_new != *'Not logged in'* || $c_ctl != *'trust this folder'* ||
  $x_new == *'Trust this folder'* || $x_new != *'Ask Codex'* || $x_ctl != *'Trust this folder'* ]]; then
  printf '%s\n' "$trust_out" >&2
  echo 'FAIL image: セルの claude・codex が /workspace の下の新しい dir で信頼の画面を出す（か、対照の /tmp で出ない）' >&2
  exit 1
fi
# (a0) ~/.gitconfig が消えた状態（作り直しの後）でも、gh がログイン済みなら boot が credential helper を gh にする。
# 偽のログイン状態: 受けた引数を控え、auth status だけ 0 を返し、auth setup-git だけを本物へ（ホストを指定して）渡す gh を PATH の先頭に置く。
# gh skill は控えて 0 で返す（本物へ渡さず、別の命令に化けさせない。ADR-0018・ADR-0038 決めたこと 18）。install は本物と同じく
# エージェントの置き場に skill のディレクトリと出所を書いた SKILL.md を作る（boot は出所が一覧の repo と同じ skill だけを
# 置き場ごとの update に渡す）。知らない引数は 1。
# hosts.yml はこの前の検査で壊れた中身なので GH_CONFIG_DIR を外す
dc exec -T dev bash -euc '
  real=$(command -v gh)
  d=$(mktemp -d)
  cat >"$d/gh" <<GH
#!/bin/sh
echo "\$*" >>"$d/gh-args"
case "\$*" in
"auth status") exit 0 ;;
"auth setup-git") exec "$real" auth setup-git --hostname github.com --force 2>/tmp/gh-err ;;
"skill install "*)
  case "\$6" in claude-code) s="\$CLAUDE_CONFIG_DIR/skills" ;; codex) s="\$HOME/.agents/skills" ;; *) exit 2 ;; esac
  mkdir -p "\$s/\$(basename "\$4")" "$d/made" && echo "\$s/\$(basename "\$4")" >>"$d/made/dirs"
  printf -- "---\nmetadata:\n    github-repo: https://github.com/%s\n---\n" "\$3" >"\$s/\$(basename "\$4")/SKILL.md"
  exit 0 ;;
"skill "*) exit 0 ;;
esac
exit 1
GH
  chmod +x "$d/gh"
  rm -f "$HOME/.gitconfig"
  GH_CONFIG_DIR="$d/cfg" PATH="$d:$PATH" andon boot >"$d/boot.log" 2>&1 || true
  helpers=$(git config --global --get-all credential.https://github.com.helper || true)
  if ! grep -q "gh auth git-credential" <<<"$helpers"; then
    cat "$d/boot.log" "$d/gh-args" /tmp/gh-err >&2 || true
    echo "FAIL image: gitconfig が消えた後の boot が credential helper を gh にしない" >&2
    exit 1
  fi
  # パッケージの既定の外の skill（yomiyasu）を、エージェントごとの gh skill install で入れ、置き場ごとに --dir と名前を渡した update --all で上げる。
  # 控えの行はどれも boot が打つ形で、別の命令に化けていない（ADR-0038 受け入れ条件 2）
  args=$(cat "$d/gh-args")
  for want in "skill install nanaism/yomiyasu yomiyasu --agent claude-code --scope user" \
    "skill install nanaism/yomiyasu yomiyasu --agent codex --scope user" "auth setup-git" \
    "skill update --all --dir $CLAUDE_CONFIG_DIR/skills yomiyasu" "skill update --all --dir $HOME/.agents/skills yomiyasu"; do
    if ! grep -qxF "$want" <<<"$args"; then
      printf "%s\n" "$args" >&2; cat "$d/boot.log" >&2
      echo "FAIL image: 偽の gh が「$want」を受けていない" >&2
      exit 1
    fi
  done
  odd=$(grep -vxE "auth status|auth setup-git|skill install [^ ]+ [^ ]+ --agent (claude-code|codex) --scope user|skill update --all --dir [^ ]+( [^ -][^ ]*)+" <<<"$args" || true)
  if [ -n "$odd" ]; then
    printf "%s\n" "$odd" >&2
    echo "FAIL image: boot が gh に知らない形の引数を渡した" >&2
    exit 1
  fi
  xargs rm -rf <"$d/made/dirs"
  rm -rf "$d" "$HOME/.gitconfig"
'
# (a0q) boot が済んだあと、jq と gh を引くと ~/.local/bin のリンクから aqua の proxy でない本物に行き着き、その本物は aqua which の答えと同じ
#   （ADR-0079 決めたこと 3・受け入れ条件 3）。proxy の実体の名前（aqua-proxy）を先に引いて、名前で見分ける確かめが何かを見ていることを確かめる
aqua_links=$(dc exec -T dev bash -euc '
  proxy=$(readlink -f "$(aqua root-dir)/bin/jq")
  echo "proxy $proxy"
  test "${proxy##*/}" = aqua-proxy
  for t in jq gh; do
    p=$(command -v "$t"); r=$(readlink -f "$p"); w=$(aqua which "$t")
    echo "$t $p -> $r (aqua which $w)"
    test "$p" = "$HOME/.local/bin/$t" && test -L "$p"
    test "${r##*/}" != aqua-proxy && test "$r" = "$(readlink -f "$w")"
  done
  jq --version; gh --version | sed -n 1p
' 2>&1) || {
  printf '%s\n' "$aqua_links" >&2
  echo 'FAIL image: boot のあと jq か gh が ~/.local/bin のリンクから aqua の本物に行き着かない（aqua の proxy を通る）' >&2
  exit 1
}
printf '%s\n' "$aqua_links"
echo 'ok   image: boot のあと jq と gh は ~/.local/bin のリンクから aqua の proxy でない本物に行き着く'
# (a) ssh のセッション（非対話）に image の環境が渡ること。Herdr App の herdr-core serve もこの形で起きる
ssh_dev() { dc exec -T dev ssh -i /workspace/.ssh/id_test -o BatchMode=yes -o StrictHostKeyChecking=no \
  -o UserKnownHostsFile=/dev/null -o LogLevel=ERROR andon@127.0.0.1 "$@"; }
ssh_tools=$(ssh_dev 'command -v claude hc gh aqua') || {
  printf '%s\n' "$ssh_tools" >&2
  echo 'FAIL image: ssh のセッションに claude・hc・gh・aqua が見えない' >&2
  exit 1
}
if [ "$(sed -n 2p <<<"$ssh_tools")" != /opt/andon-home/.local/bin/hc ]; then
  printf '%s\n' "$ssh_tools" >&2
  echo 'FAIL image: ssh のセッションの hc が ~/.local/bin のものでない' >&2
  exit 1
fi
ssh_env=$(ssh_dev env)
exec_env=$(dc exec -T dev env)
for k in $(sed -n 's/^SetEnv //p' image/sshd_config.d/andon.conf | tr ' ' '\n' | cut -d= -f1); do
  a=$(grep "^$k=" <<<"$ssh_env" || true)
  b=$(grep "^$k=" <<<"$exec_env" || true)
  if [ -z "$b" ] || [ "$a" != "$b" ]; then
    echo "FAIL image: ssh のセッションの $k がコンテナの環境と違う（ssh: ${a:-<無い>} / exec: ${b:-<無い>}）" >&2
    exit 1
  fi
done
# (a0a) agy の自動更新を止める変数（ADR-0070 決めたこと 24・受け入れ条件 16）は、ssh のセッションとコンテナの環境の両方で true。
# 上の照合は SetEnv に在る変数しか比べないので、SetEnv と ENV の両方から落ちた形を拾えない。値をじかに見る
for pair in "ssh:$ssh_env" "exec:$exec_env"; do
  if ! grep -qx 'AGY_CLI_DISABLE_AUTO_UPDATE=true' <<<"${pair#*:}"; then
    echo "FAIL image: ${pair%%:*} の環境の AGY_CLI_DISABLE_AUTO_UPDATE が true でない" >&2
    exit 1
  fi
done
echo 'ok   image: AGY_CLI_DISABLE_AUTO_UPDATE は ssh のセッションとコンテナの環境の両方で true'
# (a0t) ssh のセッションとコンテナのシェルで、"$TMPDIR/<名前>" に書ける。TMPDIR が空だと / の直下を指し、andon には書けない。
# 根拠の形（空の TMPDIR）で同じ打ち方が断られることを先に確かめる
tmp_probe='[ -n "$TMPDIR" ] && f="$TMPDIR/andon-tmpdir-check.$$" && : >"$f" && rm -f "$f" && echo "$f"'
if dc exec -T -e TMPDIR= dev bash -c ': >"$TMPDIR/andon-tmpdir-check.$$"' 2>/dev/null; then
  echo 'FAIL image: 空の TMPDIR で "$TMPDIR/<名前>" に書けた（/ の直下に書けると、TMPDIR の検査が何も見ていない）' >&2
  exit 1
fi
tmp_ssh=$(ssh_dev "$tmp_probe" || true)
tmp_exec=$(dc exec -T dev bash -c "$tmp_probe" || true)
for pair in "ssh:$tmp_ssh" "exec:$tmp_exec"; do
  if [[ "${pair#*:}" != /?*/andon-tmpdir-check.* ]]; then
    echo "FAIL image: ${pair%%:*} のシェルで \"\$TMPDIR/<名前>\" に書けない（${pair#*:}）" >&2
    exit 1
  fi
done
# (a1) ssh のセッションのシェルは /bin/bash（SetEnv の SHELL。無いと Herdr App の端末が /bin/sh で起きて補完が効かない）
if [ "$(ssh_dev 'echo $SHELL')" != /bin/bash ]; then
  echo 'FAIL image: ssh のセッションの SHELL が /bin/bash でない' >&2
  exit 1
fi
# (a1t) 時刻はセルの TZ（.env の CELL_TZ。無ければ Asia/Tokyo。ホストの TZ=UTC は入らない）で出る。ssh のセッションには sshd が自分の TZ を渡す
# （SetEnv には書かない。書くと .env の値でなく焼いた値になる）
exec_tz=$(dc exec -T dev bash -c 'echo "TZ=${TZ-<無い>}"; date +%Z')
ssh_tz=$(ssh_dev 'echo "TZ=${TZ-<無い>}"; date +%Z')
if [ "$exec_tz" != "$(printf 'TZ=Asia/Tokyo\nJST')" ] || [ "$ssh_tz" != "$exec_tz" ]; then
  echo "FAIL image: 時刻が JST で出ない（exec: $exec_tz / ssh: $ssh_tz）" >&2
  exit 1
fi
# (a1u) .env の CELL_TZ がセルの TZ になる（ホストの TZ より先）。起動し直さずに compose の補間だけを見る。
# セルの置き場は uid 1000 の持ち物で runner は書けないので、.env の写しに足したものを --env-file で渡す（.env の代わりに読まれる）
{ cat "$plant/.env"; echo 'CELL_TZ=Europe/Paris'; } >"$tmp/cell.env"
cell_tz=$(TZ=UTC dc --env-file "$tmp/cell.env" config --format json | jq -r .services.dev.environment.TZ)
if [ "$cell_tz" != Europe/Paris ]; then
  echo "FAIL image: .env の CELL_TZ がセルの TZ にならない（$cell_tz）" >&2
  exit 1
fi
if [ "$(dc exec -T dev getent passwd andon | cut -d: -f7)" != /bin/bash ]; then
  echo 'FAIL image: andon のログインシェルが /bin/bash でない' >&2
  exit 1
fi
# (a2) ssh の対話ログインシェルでも補完が出る（sshd → ~/.profile → ~/.bashrc）。履歴の置き場は volume
ssh_login=$(ssh_dev 'bash -lic "complete -p gh hc; echo HISTFILE=\$HISTFILE" 2>/dev/null') || true
if ! grep -q ' hc$' <<<"$ssh_login" || ! grep -q ' gh$' <<<"$ssh_login" ||
  ! grep -qx 'HISTFILE=/opt/andon-home/.local/state/bash/history' <<<"$ssh_login"; then
  printf '%s\n' "$ssh_login" >&2
  echo 'FAIL image: ssh の対話ログインシェルに補完・HISTFILE が効いていない' >&2
  exit 1
fi
# (b) ~/.local/bin/herdr-core が実ファイル（Herdr App が置いたもの）なら、boot し直しても触らず、hc も core もそれを使う
dc exec -T dev bash -euc '
  seed=$(readlink -f "$HOME/.local/bin/herdr-core")
  test "$seed" != "$HOME/.local/bin/herdr-core"
  test "$(readlink "$HOME/.local/bin/hc")" = herdr-core
  rm "$HOME/.local/bin/herdr-core"
  cp "$seed" "$HOME/.local/bin/herdr-core"
'
app_sum=$(dc exec -T dev sha256sum /opt/andon-home/.local/bin/herdr-core)
dc restart dev >/dev/null
for _ in $(seq 90); do
  boot_log=$(dc logs dev 2>&1) || true
  [ "$(grep -c '\[andon boot\] ready' <<<"$boot_log" || true)" -ge 2 ] && break
  sleep 1
done
if [ "$(grep -c '\[andon boot\] ready' <<<"$boot_log" || true)" -lt 2 ]; then
  printf '%s\n' "$boot_log" >&2
  echo 'FAIL image: restart のあと andon boot が ready まで走らない' >&2
  exit 1
fi
if [ "$(dc exec -T dev sha256sum /opt/andon-home/.local/bin/herdr-core)" != "$app_sum" ] ||
  ! dc exec -T dev bash -euc '
    core="$HOME/.local/bin/herdr-core"
    test -f "$core" && ! test -L "$core"
    test "$(readlink "$HOME/.local/bin/hc")" = herdr-core
    test "$(command -v hc)" = "$HOME/.local/bin/hc"
    st=$(hc server status --json)
    pids=$(jq -r ".pid, .holders[].pid" <<<"$st")
    test -n "$pids"
    for p in $pids; do
      test "$(readlink "/proc/$p/exe")" = "$core" || { echo "pid $p: $(readlink "/proc/$p/exe")" >&2; exit 1; }
    done
  '; then
  echo 'FAIL image: ~/.local/bin/herdr-core（実ファイル）を boot が触った、または hc・core がそれを使っていない' >&2
  exit 1
fi
# ホスト鍵は volume に残り、container を作り直しても sshd が同じ鍵を出すこと（手元の known_hosts が壊れない）
hostkey_fp() { dc exec -T dev bash -euc 'ssh-keyscan -t ed25519 127.0.0.1 2>/dev/null | ssh-keygen -lf - | cut -d" " -f2'; }
fp1=$(hostkey_fp)
vol_fp=$(dc exec -T dev ssh-keygen -lf /opt/andon-home/.ssh/ssh_host_ed25519_key.pub | cut -d' ' -f2)
# 道具の volume（ADR-0063 決めたこと 4・5・受け入れ条件 13）: ~/.local/share/mise は volume で andon の持ち物。volume の中（installs/ の下）に
# 本体を置いた偽の go を、作り直しのあとも非対話のシェルから引ける。mise link（volume の外への symlink）は使わない。
# mise.toml は作り直しで残るセルの repo（/workspace）の下に置く
dc exec -T -e MISE_GO="$mise_go" dev bash -euc '
  d="$HOME/.local/share/mise"
  test "$(stat -c %u:%g "$d")" = 1000:1000 || { echo "FAIL image: ~/.local/share/mise が andon の持ち物でない（$(stat -c %u:%g "$d")）" >&2; exit 1; }
  grep -qF " $d " /proc/self/mountinfo || { echo "FAIL image: ~/.local/share/mise が volume でない" >&2; exit 1; }
  mkdir -p "$d/installs/go/$MISE_GO/bin" /workspace/mise-probe
  printf "#!/bin/sh\necho go version go%s linux/fake\n" "$MISE_GO" >"$d/installs/go/$MISE_GO/bin/go"
  chmod 755 "$d/installs/go/$MISE_GO/bin/go"
  printf "[tools]\ngo = \"%s\"\n" "$MISE_GO" >/workspace/mise-probe/mise.toml
  mise trust /workspace/mise-probe/mise.toml
  mise reshim
'
# 起動し直しの指定（ADR-0090 決めたこと 4・受け入れ条件 1）: コンテナの最初のプロセスが落ちると、docker が同じコンテナを起動し直し、
# boot がもう 1 回走る。docker kill と docker stop は手で止めた扱いになり、起動し直されないので、中から PID 1 を落とす。
# bin/bootstrap down のあとは、止まったコンテナも残らない
cid=$(dc ps -q dev)
policy=$(docker inspect -f '{{.HostConfig.RestartPolicy.Name}}' "$cid")
restarts0=$(docker inspect -f '{{.RestartCount}}' "$cid")
boot_log=$(dc logs dev 2>&1)
ready0=$(grep -c '\[andon boot\] ready' <<<"$boot_log" || true)
dc exec -T --user 0 dev bash -c 'kill -TERM 1' || true # 落ちるコンテナの中なので、exec の終了コードは決まらない
ready1=$ready0
for _ in $(seq 90); do
  boot_log=$(dc logs dev 2>&1) || true
  ready1=$(grep -c '\[andon boot\] ready' <<<"$boot_log" || true)
  [ "$ready1" -gt "$ready0" ] && break
  sleep 1
done
state=$(docker inspect -f '{{.State.Running}} {{.RestartCount}}' "$cid")
if [ "$ready1" -le "$ready0" ] || [ "$state" != "true $((restarts0 + 1))" ] || [ "$policy" != unless-stopped ]; then
  printf '%s\n' "$boot_log" >&2
  echo "FAIL image: 最初のプロセスが落ちたあと、docker がコンテナを起動し直して boot がもう 1 回走らない（restart の指定 ${policy:-<無い>}、動いているかと起動し直した回数 $state〈前は $restarts0 回〉、ready の数 $ready0 → $ready1）" >&2
  exit 1
fi
"$plant/bin/bootstrap" down
left=$(docker ps -aq --filter label=com.docker.compose.project=andon-imgtest)
if [ -n "$left" ]; then
  echo "FAIL image: bin/bootstrap down のあとにコンテナが残っている（$left）" >&2
  exit 1
fi
echo "ok   image: 最初のプロセスが落ちると docker がコンテナを起動し直して boot がもう 1 回走り（ready の数 $ready0 → $ready1）、bin/bootstrap down のあとはコンテナが無い"
BUILDX_BUILDER=default "$plant/bin/bootstrap" up
fp2=$(hostkey_fp)
if [ -z "$fp1" ] || [ "$fp1" != "$vol_fp" ] || [ "$fp1" != "$fp2" ]; then
  echo "FAIL image: sshd のホスト鍵が volume のものでない、または作り直しで変わった（$fp1 / $vol_fp / $fp2）" >&2
  exit 1
fi
mise_out=$(dc exec -T dev bash --norc --noprofile -c 'cd /workspace/mise-probe && go version' 2>&1) || true
if [ "$mise_out" != "go version go$mise_go linux/fake" ]; then
  printf '%s\n' "$mise_out" >&2
  echo 'FAIL image: 作り直しのあと、volume mise に置いた go が非対話のシェルから引けない' >&2
  exit 1
fi
echo 'ok   image: ~/.local/share/mise は andon の持ち物の volume で、中に置いた go が作り直しのあとも非対話のシェルから引ける'
echo 'ok   image: build, offline runtime, workflow policy checks and plant boot (init → bootstrap up → boot → ssh env → herdr-core in ~/.local/bin)'
