#!/usr/bin/env bash
# Control script for one network's explorer and archive node, installed as
# <dir>/<network>/pqexplorer.sh by install.sh and refreshed by update.sh.
#   start | stop | restart [explorer] | status | log [node]
# "explorer" limits start/stop/restart to the explorer; the node keeps running.
set -euo pipefail
DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"   # this network's directory
ROOT="$(dirname "$DIR")"                              # shared bin/ and verifier/
# shellcheck disable=SC1091
source "$DIR/config/explorer.env"
# accept a bare port ("8081") in a hand-edited explorer.env
if [[ "$HTTP" =~ ^:?[0-9]+$ ]]; then HTTP="0.0.0.0:${HTTP#:}"; fi

pidf()    { echo "$DIR/run/$1.pid"; }
logf()    { echo "$DIR/logs/$1.log"; }
running() { [[ -f "$(pidf "$1")" ]] && kill -0 "$(cat "$(pidf "$1")")" 2>/dev/null; }
height()  { curl -s -m 3 -H 'Content-Type: application/json' \
              -d '{"jsonrpc":"2.0","id":1,"method":"eth_blockNumber","params":[]}' "$RPC" 2>/dev/null \
            | sed -nE 's/.*"result":"(0x[0-9a-fA-F]+)".*/\1/p'; }

# launch NAME CMD...   — start in the background, check it is still up after 2s
launch() {
  local name="$1"; shift
  if running "$name"; then echo "$name 已在运行 (pid $(cat "$(pidf "$name")"))"; return 0; fi
  local log; log="$(logf "$name")"
  # keep one old log; a new one starts once the current passes 100 MB
  if [[ -f "$log" && $(stat -c %s "$log") -gt 104857600 ]]; then mv "$log" "$log.1"; fi
  cd "$DIR"
  nohup "$@" >>"$log" 2>&1 &
  echo $! > "$(pidf "$name")"
  sleep 2
  if running "$name"; then
    echo "$name 已启动 (pid $(cat "$(pidf "$name")"))，日志 $log"
  else
    echo "$name 启动失败，日志末尾:"; tail -n 5 "$log"; rm -f "$(pidf "$name")"; return 1
  fi
}

halt() {
  local name="$1"
  if ! running "$name"; then rm -f "$(pidf "$name")"; return 0; fi
  local p; p=$(cat "$(pidf "$name")"); kill "$p"
  for _ in $(seq 1 100); do kill -0 "$p" 2>/dev/null || break; sleep 0.2; done
  if kill -0 "$p" 2>/dev/null; then kill -9 "$p"; fi
  rm -f "$(pidf "$name")"; echo "$name 已停止"
}

start_node() {
  [[ "$NODE" == 1 ]] || return 0
  # a unix socket path must stay under ~108 bytes; skip IPC in very deep dirs
  local ipc=(); [[ ${#DIR} -gt 80 ]] && ipc=(--ipcdisable)
  # shellcheck disable=SC2086
  launch pqnode "$ROOT/bin/pqnode" --network "$NETWORK" \
    --datadir "$DIR/node/data" --genesis "$DIR/node/genesis.json" --mode archive --http "127.0.0.1:$NODE_RPC_PORT" --p2p "0.0.0.0:$NODE_P2P_PORT" \
    --peers "$NODE_PEERS" "${ipc[@]}" $NODE_EXTRA_ARGS
}

start_explorer() {
  # the explorer exits at startup if the node does not answer, so wait for it
  local i
  for i in $(seq 1 30); do [[ -n "$(height)" ]] && break; sleep 1; done
  if [[ -z "$(height)" ]]; then echo "节点 $RPC 没有响应，浏览器未启动"; return 1; fi
  local args=(--rpc "$RPC" --db "$DIR/data/explorer.db" --http "$HTTP"
              --max-lag "$MAX_LAG" --log-level "$LOG_LEVEL"
              --verified-dir "$DIR/data/verified")
  if [[ "$VERIFY" == 1 ]]; then
    args+=(--solc-cmd "$NODE_BIN $ROOT/verifier/compile.mjs")
  else
    args+=(--solc-cmd "")
  fi
  if [[ -n "$TURNSTILE_SITEKEY" ]]; then
    args+=(--turnstile-sitekey "$TURNSTILE_SITEKEY"
           --turnstile-secret-file "$DIR/config/turnstile-secret"
           --session-key-file "$DIR/config/session-key")
  fi
  # shellcheck disable=SC2086
  launch pqexplorer "$ROOT/bin/pqexplorer" "${args[@]}" $EXTRA_ARGS
}

status() {
  local rc=0 h
  echo "[$NETWORK]"
  if [[ "$NODE" == 1 ]]; then
    if running pqnode; then
      h="$(height)"
      echo "pqnode     运行中 (pid $(cat "$(pidf pqnode)"))，高度 $([[ -n "$h" ]] && echo $((h)) || echo 未知)"
    else echo "pqnode     未运行"; rc=1; fi
  fi
  if running pqexplorer; then
    echo -n "pqexplorer 运行中 (pid $(cat "$(pidf pqexplorer)")) "
    local host="${HTTP%:*}"; [[ -z "$host" || "$host" == 0.0.0.0 ]] && host=127.0.0.1
    curl -s -m 3 "http://$host:${HTTP##*:}/api/health" && echo || echo "健康检查无响应"
  else echo "pqexplorer 未运行"; rc=1; fi
  return $rc
}

case "${1:-}" in
  start)   if [[ "${2:-}" != explorer ]]; then start_node; fi; start_explorer ;;
  stop)    halt pqexplorer; if [[ "${2:-}" != explorer ]]; then halt pqnode; fi; echo "已停止" ;;
  restart) halt pqexplorer; if [[ "${2:-}" != explorer ]]; then halt pqnode; start_node; fi; start_explorer ;;
  status)  status ;;
  log)     if [[ "${2:-}" == node ]]; then tail -n 50 -f "$(logf pqnode)"; else tail -n 50 -f "$(logf pqexplorer)"; fi ;;
  *) echo "用法: $0 {start|stop|restart [explorer]|status|log [node]}"; exit 2 ;;
esac
