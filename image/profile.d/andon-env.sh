# ログインのシェルに、コンテナの環境（image の ENV と compose の environment。PID 1 の環境）のうち、まだ無い変数を足す。/etc/profile が読む。
# herdr-core（hc）は 0.1.23 から、hc の command が自分で起動した core と、落ちたあとに起き直した core を、ログインのシェルの環境
# （HOME・USER・PATH などだけを種にした "$SHELL" -l）から起動し、端末にはその環境を渡す。ここで足さないと、役の端末に CLAUDE_CONFIG_DIR・
# AQUA_GLOBAL_CONFIG・TZ などが届かない。
# 既にある変数は上書きしない。Codex は毎回の command を bash -lc で打ち、Claude Code もシェルの snapshot をログインのシェルで取るので、
# 呼び手が渡した値（Codex が PATH の先頭に置く置き場・検査が切り離した CLAUDE_CONFIG_DIR など）を消さないため。PATH だけは、PID 1 の
# PATH の置き場のうち無いものを、PID 1 の並びのまま前に足す（種の PATH はシステムの置き場だけで、~/.local/bin と aqua が後ろに回る）。
# ログインのシェルの土台（HOME・USER・LOGNAME・TERM）と、PID 1 に固有のもの（HOSTNAME・PWD・OLDPWD・SHLVL・_）は足さない。
# NUL で区切って読むので bash だけで読む（セルの SHELL は /bin/bash）。sh -l も /etc/profile を読むので、sh で読める字面で書く。ANDON_ENV_SOURCE は検査が読む元を差し替える口（tests/sshd-env.sh）。
if [ -n "${BASH_VERSION:-}" ] && [ -r "${ANDON_ENV_SOURCE:-/proc/1/environ}" ]; then
  while IFS= read -r -d '' _andon_kv; do
    case $_andon_kv in *=*) ;; *) continue ;; esac
    _andon_k=${_andon_kv%%=*}
    case $_andon_k in
      '' | [0-9]* | *[!A-Za-z0-9_]* | HOME | USER | LOGNAME | TERM | HOSTNAME | PWD | OLDPWD | SHLVL | _) continue ;;
      PATH)
        _andon_add= _andon_p=${_andon_kv#PATH=}:
        while [ -n "$_andon_p" ]; do
          _andon_d=${_andon_p%%:*} _andon_p=${_andon_p#*:}
          [ -n "$_andon_d" ] || continue
          case ":$PATH:$_andon_add" in *":$_andon_d:"*) continue ;; esac
          _andon_add=$_andon_add$_andon_d:
        done
        PATH=$_andon_add$PATH
        export PATH
        continue ;;
    esac
    eval "[ -n \"\${$_andon_k+x}\" ]" || export "$_andon_kv"
  done <"${ANDON_ENV_SOURCE:-/proc/1/environ}"
  unset _andon_kv _andon_k _andon_add _andon_d _andon_p
fi
