#!/usr/bin/env bash
# One-step installer for the PQ-Chain block explorer.
#
#   ./install.sh        ask for every setting (Enter keeps the default)
#   ./install.sh -y     take all defaults without asking
#
# Everything (binary, verifier, config, database, logs) goes into one
# directory, default ~/pqexplorer. The explorer runs as the current user; no
# system users, no systemd. Run it again to upgrade or change settings: the
# database and keys are kept, the current answers become the defaults.
#
# Defaults can be preset with PQX_DIR, PQX_RPC and PQX_HTTP.
set -euo pipefail

SRC="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
ASSUME_YES=0
[[ "${1:-}" == "-y" || "${1:-}" == "--yes" ]] && ASSUME_YES=1

say()  { printf '\033[1;32m==>\033[0m %s\n' "$*"; }
warn() { printf '\033[1;33m警告:\033[0m %s\n' "$*" >&2; }
die()  { printf '\033[1;31m错误:\033[0m %s\n' "$*" >&2; exit 1; }

# ask VAR "prompt" default   — free text
ask() {
  local __v="$1" prompt="$2" def="$3" ans=""
  if (( ! ASSUME_YES )); then read -r -p "$prompt [$def]: " ans || true; fi
  printf -v "$__v" '%s' "${ans:-$def}"
}
# yesno "prompt" y|n  — returns 0 for yes
yesno() {
  local prompt="$1" def="$2" ans="" hint="y/N"
  [[ "$def" == y ]] && hint="Y/n"
  if (( ! ASSUME_YES )); then read -r -p "$prompt [$hint]: " ans || true; fi
  ans="${ans:-$def}"
  [[ "$ans" =~ ^[Yy] ]]
}

# ---------------------------------------------------------------- directory
echo "PQ-Chain 区块浏览器安装"
echo "------------------------"
ask DIR "安装目录" "${PQX_DIR:-$HOME/pqexplorer}"
DIR="${DIR/#\~/$HOME}"
[[ "$DIR" == /* ]] || DIR="$PWD/$DIR"
[[ "$DIR" =~ [[:space:]] ]] && die "安装目录不能包含空格: $DIR"
CONF="$DIR/config/explorer.env"

# Earlier answers become the defaults on a re-run.
RPC="" HTTP="" MAX_LAG=10 LOG_LEVEL=info VERIFY=1 TURNSTILE_SITEKEY="" EXTRA_ARGS=""
if [[ -f "$CONF" ]]; then
  say "发现已有安装，沿用 $CONF 中的设置作为默认值"
  # shellcheck disable=SC1090
  source "$CONF"
fi

# ---------------------------------------------------------------- settings
ask RPC  "归档节点 RPC 地址" "${PQX_RPC:-${RPC:-http://127.0.0.1:8545}}"
ask HTTP "浏览器监听地址 (只在本机访问填 127.0.0.1:8080)" "${PQX_HTTP:-${HTTP:-0.0.0.0:8080}}"

TS_DEF=n; [[ -n "$TURNSTILE_SITEKEY" ]] && TS_DEF=y
TS_SECRET=""
if yesno "启用 Cloudflare Turnstile 人机验证 (需要先在 Cloudflare 创建站点)" "$TS_DEF"; then
  ask TURNSTILE_SITEKEY "Turnstile Site Key" "${TURNSTILE_SITEKEY:-}"
  [[ -n "$TURNSTILE_SITEKEY" ]] || die "启用 Turnstile 需要 Site Key"
  if [[ -s "$DIR/config/turnstile-secret" ]]; then
    (( ASSUME_YES )) || read -r -s -p "Turnstile Secret Key (回车保留已保存的): " TS_SECRET || true; echo
  else
    (( ASSUME_YES )) && die "-y 模式下无法输入 Turnstile Secret Key；请交互运行"
    read -r -s -p "Turnstile Secret Key: " TS_SECRET || true; echo
    [[ -n "$TS_SECRET" ]] || die "启用 Turnstile 需要 Secret Key"
  fi
else
  TURNSTILE_SITEKEY=""
fi

VERIFY_DEF=y; [[ "$VERIFY" == 0 ]] && VERIFY_DEF=n
if yesno "启用合约源码验证 (需要 Node.js)" "$VERIFY_DEF"; then VERIFY=1; else VERIFY=0; fi

CRON=n
if command -v crontab >/dev/null && crontab -l 2>/dev/null | grep -qF "$DIR/pqexplorer.sh"; then CRON=y; fi
AUTOSTART=0
if command -v crontab >/dev/null && yesno "开机自动启动 (写入当前用户的 crontab @reboot)" "$CRON"; then AUTOSTART=1; fi

echo
echo "  安装目录   $DIR"
echo "  节点 RPC   $RPC"
echo "  监听地址   $HTTP"
echo "  人机验证   $([[ -n "$TURNSTILE_SITEKEY" ]] && echo "开启 ($TURNSTILE_SITEKEY)" || echo 关闭)"
echo "  合约验证   $([[ "$VERIFY" == 1 ]] && echo 开启 || echo 关闭)"
echo "  开机自启   $([[ "$AUTOSTART" == 1 ]] && echo 是 || echo 否)"
echo
yesno "开始安装" y || exit 0

# ---------------------------------------------------------------- prerequisites
command -v go   >/dev/null || die "找不到 go (需要 Go 1.25 或更新)"
command -v npm  >/dev/null || die "找不到 npm (构建网页界面需要 Node.js 18 或更新)"
command -v curl >/dev/null || die "找不到 curl"
NODE_BIN="$(command -v node)"

say "检查节点 $RPC"
if out=$(curl -s -m 5 -H 'Content-Type: application/json' \
      -d '{"jsonrpc":"2.0","id":1,"method":"eth_blockNumber","params":[]}' "$RPC") \
   && [[ "$out" == *'"result"'* ]]; then
  height=$(sed -E 's/.*"result":"(0x[0-9a-fA-F]+)".*/\1/' <<<"$out")
  echo "    节点在线，当前高度 $((height))"
else
  warn "连不上 $RPC 。浏览器启动时节点必须在线 (归档模式 pqnode --mode archive)。"
  yesno "仍然继续安装" n || exit 1
fi

# ---------------------------------------------------------------- build
say "构建 (网页界面 + 浏览器程序)"
make -C "$SRC" ui build

# ---------------------------------------------------------------- install
mkdir -p "$DIR"/{bin,config,data,logs,run}
chmod 700 "$DIR/config"

if [[ -f "$DIR/run/pqexplorer.pid" ]] && kill -0 "$(cat "$DIR/run/pqexplorer.pid")" 2>/dev/null; then
  say "停止正在运行的浏览器"
  "$DIR/pqexplorer.sh" stop || true
fi

install -m 755 "$SRC/bin/pqexplorer" "$DIR/bin/pqexplorer"

if [[ "$VERIFY" == 1 ]]; then
  say "安装合约验证编译器 (solc-js)"
  mkdir -p "$DIR/verifier"
  cp "$SRC/verifier/compile.mjs" "$SRC/verifier/package.json" "$SRC/verifier/package-lock.json" "$DIR/verifier/"
  (cd "$DIR/verifier" && npm ci --no-audit --no-fund --silent)
fi

if [[ -n "$TURNSTILE_SITEKEY" ]]; then
  ( umask 077
    [[ -n "$TS_SECRET" ]] && printf '%s' "$TS_SECRET" > "$DIR/config/turnstile-secret"
    [[ -s "$DIR/config/session-key" ]] || head -c 32 /dev/urandom | base64 > "$DIR/config/session-key" )
fi

( umask 077
cat > "$CONF" <<EOF
# pqexplorer settings, read by pqexplorer.sh at every start.
# Edit and run "$DIR/pqexplorer.sh restart", or run install.sh again.
RPC="$RPC"
HTTP="$HTTP"
# /api/health returns 503 when the index is more than this many blocks behind
MAX_LAG=$MAX_LAG
LOG_LEVEL=$LOG_LEVEL
# 1 = contract source verification on
VERIFY=$VERIFY
NODE_BIN="$NODE_BIN"
# empty = Turnstile gate off; the secret is in config/turnstile-secret
TURNSTILE_SITEKEY="$TURNSTILE_SITEKEY"
# any other pqexplorer flags, e.g. "--session-ttl 1h"
EXTRA_ARGS="$EXTRA_ARGS"
EOF
)

cat > "$DIR/pqexplorer.sh" <<'EOF'
#!/usr/bin/env bash
# Control script for the explorer: start | stop | restart | status | log
set -euo pipefail
DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
PID="$DIR/run/pqexplorer.pid"
LOG="$DIR/logs/pqexplorer.log"
# shellcheck disable=SC1091
source "$DIR/config/explorer.env"

running() { [[ -f "$PID" ]] && kill -0 "$(cat "$PID")" 2>/dev/null; }

start() {
  if running; then echo "已在运行 (pid $(cat "$PID"))"; return 0; fi
  local args=(--rpc "$RPC" --db "$DIR/data/explorer.db" --http "$HTTP"
              --max-lag "$MAX_LAG" --log-level "$LOG_LEVEL"
              --verified-dir "$DIR/data/verified")
  if [[ "$VERIFY" == 1 ]]; then
    args+=(--solc-cmd "$NODE_BIN $DIR/verifier/compile.mjs")
  else
    args+=(--solc-cmd "")
  fi
  if [[ -n "$TURNSTILE_SITEKEY" ]]; then
    args+=(--turnstile-sitekey "$TURNSTILE_SITEKEY"
           --turnstile-secret-file "$DIR/config/turnstile-secret"
           --session-key-file "$DIR/config/session-key")
  fi
  # keep one old log; a new one starts once the current passes 100 MB
  if [[ -f "$LOG" && $(stat -c %s "$LOG") -gt 104857600 ]]; then mv "$LOG" "$LOG.1"; fi
  cd "$DIR"
  # shellcheck disable=SC2086
  nohup "$DIR/bin/pqexplorer" "${args[@]}" $EXTRA_ARGS >>"$LOG" 2>&1 &
  echo $! > "$PID"
  sleep 2
  if running; then
    echo "已启动 (pid $(cat "$PID"))，日志 $LOG"
  else
    echo "启动失败，日志末尾:"; tail -n 5 "$LOG"; rm -f "$PID"; return 1
  fi
}

stop() {
  if ! running; then echo "未运行"; rm -f "$PID"; return 0; fi
  local p; p=$(cat "$PID"); kill "$p"
  for _ in $(seq 1 50); do kill -0 "$p" 2>/dev/null || break; sleep 0.2; done
  kill -0 "$p" 2>/dev/null && kill -9 "$p"
  rm -f "$PID"; echo "已停止"
}

status() {
  if running; then echo "运行中 (pid $(cat "$PID"))"; else echo "未运行"; return 1; fi
  local host="${HTTP%:*}"; [[ -z "$host" || "$host" == 0.0.0.0 ]] && host=127.0.0.1
  curl -s -m 3 "http://$host:${HTTP##*:}/api/health" && echo || echo "健康检查无响应"
}

case "${1:-}" in
  start) start ;;
  stop) stop ;;
  restart) stop; start ;;
  status) status ;;
  log) tail -n 50 -f "$LOG" ;;
  *) echo "用法: $0 {start|stop|restart|status|log}"; exit 2 ;;
esac
EOF
chmod 755 "$DIR/pqexplorer.sh"

if command -v crontab >/dev/null; then
  others=$(crontab -l 2>/dev/null | grep -vF "$DIR/pqexplorer.sh" || true)
  if [[ "$AUTOSTART" == 1 ]]; then
    { [[ -n "$others" ]] && printf '%s\n' "$others"; echo "@reboot $DIR/pqexplorer.sh start"; } | crontab -
  elif crontab -l 2>/dev/null | grep -qF "$DIR/pqexplorer.sh"; then
    printf '%s\n' "$others" | crontab -
  fi
fi

# ---------------------------------------------------------------- start
say "启动浏览器"
"$DIR/pqexplorer.sh" start
sleep 1
"$DIR/pqexplorer.sh" status || true

port="${HTTP##*:}"
cat <<EOF

安装完成。
  网页        http://<本机地址>:$port/
  管理命令    $DIR/pqexplorer.sh {start|stop|restart|status|log}
  设置文件    $CONF
  数据库      $DIR/data/explorer.db
首次启动会从创世块开始索引，status 输出的 lag 降到 0 即同步完成。
EOF
