# common.sh: journeys/*.sh が（sandbox.sh・cell.sh から）source する。drive.sh が渡す値と、証拠を出す関数。
# 読んだあとに使えるもの: $tmp（一時の置き場。drive.sh が片付ける）・$run（跡の印）・ok・fail・$fails・step <説明> <command…>
tmp=${VERIFY_TMP:?drive.sh から呼ぶ}
run=${VERIFY_RUN:?drive.sh から呼ぶ}
fails=0
ok() { echo "ok   $*"; }
fail() { echo "FAIL $*"; fails=$((fails + 1)); }
# step <説明> <command…>: 打った command と終了コードと出力を証拠に出す。出力は $tmp/step.out にも残る。終了コードを返す
step() {
  local what=$1 rc=0; shift
  echo "-- $what"
  echo "\$ $*"
  "$@" >"$tmp/step.out" 2>&1 || rc=$?
  sed 's/^/  | /' "$tmp/step.out"
  echo "  終了コード $rc"
  return "$rc"
}
# step_json [<ファイル>]: step の出力（既定は $tmp/step.out）から、最初の JSON の文書だけを出す。1 行の文書（{ で始まり } で終わる行）ならその行、
# 字下げした文書なら { だけの行から、次の行頭の } の行まで。step は標準エラーを標準出力と一緒に step.out に書くので、command が JSON の
# 前か後に { で始まらない警告の行を出しても、jq で同じに読める（Andon の command は JSON を 1 つ、末尾に改行を付けて出す）
step_json() { sed -n -e '/^{.*}[[:space:]]*$/{p;q}' -e '/^{/,/^}/{p;/^}/q}' "${1:-$tmp/step.out}"; }
