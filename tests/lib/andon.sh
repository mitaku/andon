# tests/*.sh が source する: andon のバイナリを用意し、$andon に入れる。
#   ANDON_BIN があればそれを使う（CI が先に焼いたもの）。ファイルの名前（と symlink の実体の名前）が andon でなければ落とす。
#   symlink なら実体のパスを $andon にする。
#   無ければ go build で一時ディレクトリに焼く。
#   go が無ければ（mise があれば mise exec で）、どちらも無ければ skip して終わる（CI では落とす）。
# 呼ぶ側は $tmp（後片付けする一時ディレクトリ）を先に作っておく。
. "$(dirname "${BASH_SOURCE[0]}")/isolate.sh"
andon_root=$(cd "$(dirname "${BASH_SOURCE[0]}")/../.." && pwd)
if [ -n "${ANDON_BIN:-}" ]; then
  andon=$ANDON_BIN
else
  andon=$tmp/andon-bin/andon
  if command -v go >/dev/null; then
    (cd "$andon_root" && go build -o "$andon" ./cmd/andon) || { echo "FAIL go build" >&2; exit 1; }
  elif command -v mise >/dev/null; then
    (cd "$andon_root" && mise exec -- go build -o "$andon" ./cmd/andon) || { echo "FAIL go build" >&2; exit 1; }
  else
    if [ "${CI:-false}" = true ]; then echo 'FAIL CI requires go (or ANDON_BIN)' >&2; exit 1; fi
    echo "skip: go が無い（ANDON_BIN も無い）"; exit 0
  fi
fi
[ -x "$andon" ] || { echo "FAIL andon が無い: $andon" >&2; exit 1; }
# ANDON_BIN のファイルの名前と、symlink を辿った実体の名前は andon でなければならない。dispatcher は自分（os.Executable。
# 実体のパス）の名前が andon のときだけ見回り・端末を起動する（internal/otel の IsAndon）。名前が違うと場面が狙いと別の理由で
# 落ちるので、場面を回す前に落とす。焼くときは <フォルダ>/andon の名前で焼く。
if [ -n "${ANDON_BIN:-}" ]; then
  andon_real=$(readlink -f -- "$andon") || andon_real=
  if [ "$(basename -- "$andon")" != andon ] || [ "$(basename -- "${andon_real:-?}")" != andon ]; then
    echo "FAIL ANDON_BIN のファイルの名前が andon でない: $andon（実体 ${andon_real:-読めない}）。dispatcher は名前が andon のときだけ見回るので、<フォルダ>/andon の名前で焼いて渡す" >&2
    exit 1
  fi
  # $andon は実体のパスにする。dispatcher は自分を実体のパス（os.Executable）で起動し直すので、symlink のパスのままだと
  # 起動の形を $andon と比べる場面が別の理由で落ちる
  andon=$andon_real
fi
