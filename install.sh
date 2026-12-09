#!/usr/bin/env bash
# One-step installer for the PQ-Chain block explorer and, optionally, the
# archive node that feeds it.
#
#   ./install.sh        ask for every setting (Enter keeps the default)
#   ./install.sh -y     take all defaults without asking
#
# Everything goes into one directory, default ~/pqexplorer: the binaries and
# the verifier are shared, and each network (devnet / testnet / mainnet, i.e.
# each chain ID) gets its own subdirectory with its own config, node data,
# database, logs and control script, so data of different chains never mix
# and several networks can run side by side. Both programs run as the current
# user; no system users, no systemd. Run it again to upgrade or change
# settings: node data, database and keys are kept, the current answers become
# the defaults.
#
# Defaults can be preset with PQX_DIR, PQX_NETWORK, PQX_NODE (1/0), PQX_PQNODE (git URL,
# pure-pq-chain source dir, pqnode binary or "keep"), PQX_CHAIN_REPO (URL
# cloned to ../pure-pq-chain when there is no checkout), PQX_GENESIS,
# PQX_PEERS, PQX_RPC and PQX_HTTP.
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
# ---------------------------------------------------------------- self-update
# Pull this repo first (fast-forward only). If that brought new commits,
# restart with the new install.sh so the rest runs on the updated code.
if [[ -z "${PQX_SELF_UPDATED:-}" && -d "$SRC/.git" ]] && command -v git >/dev/null; then
  if git -C "$SRC" rev-parse --abbrev-ref '@{u}' >/dev/null 2>&1; then
    say "更新 pure-pq-explorer 源码 ($SRC)"
    before="$(git -C "$SRC" rev-parse HEAD)"
    if git -C "$SRC" pull --ff-only; then
      if [[ "$(git -C "$SRC" rev-parse HEAD)" != "$before" ]]; then
        say "已更新到 $(git -C "$SRC" log --oneline -1)，用新的 install.sh 重新开始"
        PQX_SELF_UPDATED=1 exec bash "$SRC/install.sh" "$@"
      fi
    else
      warn "git pull 失败 (本地有改动或和远端分叉)，按现有代码安装"
    fi
  else
    warn "$SRC 当前分支没有上游分支，跳过 git pull"
  fi
fi

abspath() { local p="${1/#\~/$HOME}"; [[ "$p" == /* ]] || p="$PWD/$p"; printf '%s' "$p"; }
rpc_up()  { curl -s -m 3 -H 'Content-Type: application/json' \
              -d '{"jsonrpc":"2.0","id":1,"method":"eth_blockNumber","params":[]}' "$1" 2>/dev/null; }

# ---------------------------------------------------------------- directory
echo "PQ-Chain 区块浏览器安装"
echo "------------------------"
ask DIR "安装目录" "${PQX_DIR:-$HOME/pqexplorer}"
DIR="$(abspath "$DIR")"
[[ "$DIR" =~ [[:space:]] ]] && die "安装目录不能包含空格: $DIR"
if [[ -f "$DIR/config/explorer.env" ]]; then
  die "$DIR 是旧版的单网络目录结构。请换一个安装目录，或者停止旧程序 ($DIR/pqexplorer.sh stop) 后删除它"
fi

# ---------------------------------------------------------------- network
# Each network has a fixed chain ID; its data lives in $DIR/<network>.
declare -A CHAIN_IDS=([devnet]=7777 [testnet]=9999 [mainnet]=8888)
declare -A PORT_OFFSET=([devnet]=0 [testnet]=1 [mainnet]=2)
NET_DEF="${PQX_NETWORK:-}"
[[ -z "$NET_DEF" && -f "$DIR/.last-network" ]] && NET_DEF="$(cat "$DIR/.last-network")"
ask NETWORK "网络: devnet (chainId 7777) / testnet (9999) / mainnet (8888)" "${NET_DEF:-devnet}"
NETWORK="${NETWORK,,}"
[[ -n "${CHAIN_IDS[$NETWORK]:-}" ]] || die "未知网络 $NETWORK，只能是 devnet、testnet 或 mainnet"
CHAIN_ID="${CHAIN_IDS[$NETWORK]}"
INST="$DIR/$NETWORK"
CONF="$INST/config/explorer.env"

# Earlier answers for this network become the defaults on a re-run. Ports
# differ per network by default so several networks can run at once.
off="${PORT_OFFSET[$NETWORK]}"
RPC="" HTTP="0.0.0.0:$((8080 + off))" MAX_LAG=10 LOG_LEVEL=info VERIFY=1 TURNSTILE_SITEKEY="" EXTRA_ARGS=""
NODE="" NODE_RPC_PORT=$((18545 + off)) NODE_P2P_PORT=$((32333 + off)) NODE_PEERS="" NODE_EXTRA_ARGS=""
if [[ -f "$CONF" ]]; then
  say "发现 $NETWORK 的已有安装，沿用 $CONF 中的设置作为默认值"
  # shellcheck disable=SC1090
  source "$CONF"
fi
genesis_chain_id() { sed -nE 's/.*"chainId"[[:space:]]*:[[:space:]]*([0-9]+).*/\1/p' "$1" | head -n 1; }
supports_network() { "$1" -h 2>&1 | grep -q -- '-network'; }

# ---------------------------------------------------------------- node
NODE_DEF=y; [[ "${PQX_NODE:-$NODE}" == 0 ]] && NODE_DEF=n
PQNODE_FROM="" CLONE_URL=""
CHAIN_DIR="$(dirname "$SRC")/pure-pq-chain"
CHAIN_REPO="${PQX_CHAIN_REPO:-https://github.com/13552128609/pure-pq-chain.git}"
if yesno "在本机安装并运行归档节点 pqnode (已有节点就选 n)" "$NODE_DEF"; then
  NODE=1
  # Without a local checkout the default is to clone pure-pq-chain next to
  # this repo (../pure-pq-chain) and build pqnode from it.
  if [[ -n "${PQX_PQNODE:-}" ]]; then def="$PQX_PQNODE"
  elif [[ -f "$CHAIN_DIR/go.mod" ]]; then def="$CHAIN_DIR"
  else def="$CHAIN_REPO"
  fi
  echo "pqnode 来源，可以是:"
  echo "  - pure-pq-chain 的 git 地址: 克隆到 $CHAIN_DIR 后编译"
  echo "  - pure-pq-chain 源码目录: 直接编译"
  echo "  - 编译好的 pqnode 程序路径"
  echo "  - keep: 保留安装目录里已有的 pqnode"
  ask PQNODE_FROM "pqnode 来源" "$def"
  if [[ "$PQNODE_FROM" == keep ]]; then
    [[ -x "$DIR/bin/pqnode" ]] || die "安装目录里还没有 pqnode，请给出源码目录或程序路径"
    supports_network "$DIR/bin/pqnode" || die "已安装的 pqnode 版本太旧，不支持 --network，请从源码重新编译"
  elif [[ "$PQNODE_FROM" =~ ^(https?://|ssh://|git@) ]]; then
    if [[ -e "$CHAIN_DIR" ]]; then
      [[ -f "$CHAIN_DIR/go.mod" ]] || die "$CHAIN_DIR 已存在但不是 pure-pq-chain 源码目录"
      say "$CHAIN_DIR 已存在，直接使用，不再克隆"
    else
      CLONE_URL="$PQNODE_FROM"
      command -v git >/dev/null || die "克隆 pure-pq-chain 需要 git"
    fi
    PQNODE_FROM="$CHAIN_DIR"
  else
    [[ -n "$PQNODE_FROM" ]] || die "需要 pqnode 的来源"
    PQNODE_FROM="$(abspath "$PQNODE_FROM")"
    [[ -f "$PQNODE_FROM/go.mod" || -x "$PQNODE_FROM" ]] || die "$PQNODE_FROM 既不是 pure-pq-chain 源码目录，也不是可执行的 pqnode"
    if [[ ! -f "$PQNODE_FROM/go.mod" ]]; then
      supports_network "$PQNODE_FROM" || die "$PQNODE_FROM 版本太旧，不支持 --network，请用新版 pqnode 或源码目录"
    fi
  fi

  GEN_DEF="${PQX_GENESIS:-}"
  [[ -z "$GEN_DEF" && -f "$INST/node/genesis.json" ]] && GEN_DEF="$INST/node/genesis.json"
  ask GENESIS "$NETWORK 的创世文件 genesis.json (由链的运营方提供)" "$GEN_DEF"
  [[ -n "$GENESIS" ]] || die "需要创世文件 (-y 模式下用 PQX_GENESIS 指定)"
  GENESIS="$(abspath "$GENESIS")"
  [[ -f "$GENESIS" ]] || die "找不到创世文件 $GENESIS"
  gid="$(genesis_chain_id "$GENESIS")"
  [[ "$gid" == "$CHAIN_ID" ]] || die "创世文件的 chainId 是 ${gid:-未知}，不是 $NETWORK ($CHAIN_ID)。请选对网络或换创世文件"
  if [[ -d "$INST/node/data/chaindata" && -f "$INST/node/genesis.json" ]] && ! cmp -s "$GENESIS" "$INST/node/genesis.json"; then
    die "创世文件和 $NETWORK 已有的节点数据不一致。确实要重建这个网络，先停止并删除 $INST/node/data 和 $INST/data/explorer.db*"
  fi

  ask NODE_PEERS "种子节点, host:port, 多个用逗号分隔 (由链的运营方提供)" "${PQX_PEERS:-$NODE_PEERS}"
  [[ -n "$NODE_PEERS" ]] || warn "没有种子节点，节点无法从网络同步"
  ask NODE_RPC_PORT "节点 RPC 端口 (只监听 127.0.0.1)" "$NODE_RPC_PORT"
  ask NODE_P2P_PORT "节点 P2P 端口" "$NODE_P2P_PORT"
  RPC="http://127.0.0.1:$NODE_RPC_PORT"
else
  NODE=0
  ask RPC "$NETWORK 归档节点 RPC 地址" "${PQX_RPC:-${RPC:-http://127.0.0.1:8545}}"
fi

# ---------------------------------------------------------------- explorer
ask HTTP "浏览器监听地址 (只在本机访问填 127.0.0.1:端口；只填端口表示 0.0.0.0:端口)" "${PQX_HTTP:-${HTTP:-0.0.0.0:8080}}"
# accept "8081" and ":8081" as 0.0.0.0:8081
[[ "$HTTP" =~ ^:?[0-9]+$ ]] && HTTP="0.0.0.0:${HTTP#:}"
[[ "$HTTP" =~ ^[^:]+:[0-9]+$ ]] || die "监听地址 $HTTP 格式不对，应该是 地址:端口，例如 0.0.0.0:8080"

TS_DEF=n; [[ -n "$TURNSTILE_SITEKEY" ]] && TS_DEF=y
TS_SECRET=""
if yesno "启用 Cloudflare Turnstile 人机验证 (需要先在 Cloudflare 创建站点)" "$TS_DEF"; then
  ask TURNSTILE_SITEKEY "Turnstile Site Key" "${TURNSTILE_SITEKEY:-}"
  [[ -n "$TURNSTILE_SITEKEY" ]] || die "启用 Turnstile 需要 Site Key"
  if [[ -s "$INST/config/turnstile-secret" ]]; then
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
if command -v crontab >/dev/null && crontab -l 2>/dev/null | grep -qF "$INST/pqexplorer.sh"; then CRON=y; fi
AUTOSTART=0
if command -v crontab >/dev/null && yesno "开机自动启动 (写入当前用户的 crontab @reboot)" "$CRON"; then AUTOSTART=1; fi

echo
echo "  安装目录   $DIR"
echo "  网络       $NETWORK (chainId $CHAIN_ID)，数据目录 $INST"
if [[ "$NODE" == 1 ]]; then
  if [[ -n "$CLONE_URL" ]]; then
    echo "  归档节点   本机安装 (克隆 $CLONE_URL 到 $PQNODE_FROM 后编译)"
  else
    echo "  归档节点   本机安装 (来源 $PQNODE_FROM)"
    [[ -d "$PQNODE_FROM/.git" ]] && echo "    源码     编译前先 git pull 更新"
  fi
  echo "    创世文件 $GENESIS"
  echo "    种子节点 ${NODE_PEERS:-无}"
  echo "    端口     RPC 127.0.0.1:$NODE_RPC_PORT, P2P $NODE_P2P_PORT"
else
  echo "  节点 RPC   $RPC (已有节点)"
fi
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

running() { [[ -f "$INST/run/$1.pid" ]] && kill -0 "$(cat "$INST/run/$1.pid")" 2>/dev/null; }
rpc_chain_id() { curl -s -m 3 -H 'Content-Type: application/json' \
                   -d '{"jsonrpc":"2.0","id":1,"method":"eth_chainId","params":[]}' "$1" 2>/dev/null \
                 | sed -nE 's/.*"result":"(0x[0-9a-fA-F]+)".*/\1/p'; }

# something else on the explorer's port would make it exit right after start
port_busy() { (exec 3<>"/dev/tcp/$1/$2") 2>/dev/null; }
hhost="${HTTP%:*}"; [[ "$hhost" == 0.0.0.0 ]] && hhost=127.0.0.1
if ! running pqexplorer && port_busy "$hhost" "${HTTP##*:}"; then
  die "端口 ${HTTP##*:} 已经被别的程序占用 (可以用 ss -ltnp | grep :${HTTP##*:} 查看)。重新运行 install.sh 换一个监听端口"
fi

if [[ "$NODE" == 1 ]]; then
  if ! running pqnode && [[ -n "$(rpc_up "$RPC")" ]]; then
    die "127.0.0.1:$NODE_RPC_PORT 已经有程序在监听 (可能是另一个节点)。换一个 RPC 端口，或者选择使用已有节点"
  fi
else
  say "检查节点 $RPC"
  out="$(rpc_up "$RPC")"
  if [[ "$out" == *'"result"'* ]]; then
    height=$(sed -E 's/.*"result":"(0x[0-9a-fA-F]+)".*/\1/' <<<"$out")
    echo "    节点在线，当前高度 $((height))"
    cid="$(rpc_chain_id "$RPC")"
    if [[ -n "$cid" && $((cid)) != "$CHAIN_ID" ]]; then
      die "这个节点的 chainId 是 $((cid))，不是 $NETWORK ($CHAIN_ID)。请选对网络或换节点"
    fi
  else
    warn "连不上 $RPC 。浏览器启动时节点必须在线 (归档模式 pqnode --mode archive)。"
    yesno "仍然继续安装" n || exit 1
  fi
fi

# ---------------------------------------------------------------- build
say "构建浏览器 (网页界面 + 程序)"
make -C "$SRC" ui build

if [[ -n "$CLONE_URL" ]]; then
  say "克隆 $CLONE_URL 到 $CHAIN_DIR"
  git clone "$CLONE_URL" "$CHAIN_DIR"
elif [[ "$NODE" == 1 && -d "$PQNODE_FROM/.git" ]]; then
  # Upgrade: bring the chain checkout up to date before building pqnode.
  # Fast-forward only, so local commits or edits are never overwritten.
  say "更新 pure-pq-chain 源码 ($PQNODE_FROM)"
  if ! git -C "$PQNODE_FROM" rev-parse --abbrev-ref '@{u}' >/dev/null 2>&1; then
    warn "$PQNODE_FROM 当前分支没有上游分支，跳过 git pull，按现有代码编译"
  elif ! git -C "$PQNODE_FROM" pull --ff-only; then
    warn "git pull 失败 (本地有改动或和远端分叉)，按现有代码编译"
    yesno "继续安装" y || exit 1
  fi
fi
if [[ "$NODE" == 1 && "$PQNODE_FROM" != keep && -f "$PQNODE_FROM/go.mod" ]]; then
  say "编译 pqnode ($PQNODE_FROM)"
  mkdir -p "$DIR/bin"
  (cd "$PQNODE_FROM" && GOPROXY="${GOPROXY:-https://goproxy.cn,direct}" go build -o "$DIR/bin/pqnode.new" ./cmd/pqnode)
  if ! supports_network "$DIR/bin/pqnode.new"; then
    rm -f "$DIR/bin/pqnode.new"
    die "$PQNODE_FROM 的 pqnode 不支持 --network (代码太旧)，请先更新 pure-pq-chain"
  fi
fi

# ---------------------------------------------------------------- install
mkdir -p "$DIR/bin" "$INST"/{config,data,logs,run}
chmod 700 "$INST/config"
echo "$NETWORK" > "$DIR/.last-network"

if [[ -x "$INST/pqexplorer.sh" ]] && { running pqexplorer || running pqnode; }; then
  say "停止 $NETWORK 正在运行的程序"
  "$INST/pqexplorer.sh" stop || true
fi

install -m 755 "$SRC/bin/pqexplorer" "$DIR/bin/pqexplorer"

if [[ "$NODE" == 1 ]]; then
  mkdir -p "$INST/node/data"
  if [[ -f "$DIR/bin/pqnode.new" ]]; then
    mv "$DIR/bin/pqnode.new" "$DIR/bin/pqnode"
  elif [[ "$PQNODE_FROM" != keep ]]; then
    install -m 755 "$PQNODE_FROM" "$DIR/bin/pqnode"
  fi
  [[ "$GENESIS" == "$INST/node/genesis.json" ]] || install -m 644 "$GENESIS" "$INST/node/genesis.json"
fi

if [[ "$VERIFY" == 1 ]]; then
  say "安装合约验证编译器 (solc-js)"
  mkdir -p "$DIR/verifier"
  cp "$SRC/verifier/compile.mjs" "$SRC/verifier/package.json" "$SRC/verifier/package-lock.json" "$DIR/verifier/"
  (cd "$DIR/verifier" && npm ci --no-audit --no-fund --silent)
fi

if [[ -n "$TURNSTILE_SITEKEY" ]]; then
  ( umask 077
    [[ -n "$TS_SECRET" ]] && printf '%s' "$TS_SECRET" > "$INST/config/turnstile-secret"
    [[ -s "$INST/config/session-key" ]] || head -c 32 /dev/urandom | base64 > "$INST/config/session-key" )
fi

( umask 077
cat > "$CONF" <<EOF
# Settings of the $NETWORK instance, read by pqexplorer.sh at every start.
# Edit and run "$INST/pqexplorer.sh restart", or run install.sh again.
NETWORK=$NETWORK

# ---- archive node (NODE=1: pqnode runs from this directory)
NODE=$NODE
NODE_RPC_PORT=$NODE_RPC_PORT
NODE_P2P_PORT=$NODE_P2P_PORT
# seed nodes, host:port, comma separated
NODE_PEERS="$NODE_PEERS"
# any other pqnode flags
NODE_EXTRA_ARGS="$NODE_EXTRA_ARGS"

# ---- explorer
# JSON-RPC of the archive node the explorer reads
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

cat > "$INST/pqexplorer.sh" <<'EOF'
#!/usr/bin/env bash
# Control script for one network's explorer and archive node.
#   start | stop | restart | status | log [node]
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
  start)   start_node; start_explorer ;;
  stop)    halt pqexplorer; halt pqnode; echo "已停止" ;;
  restart) halt pqexplorer; halt pqnode; start_node; start_explorer ;;
  status)  status ;;
  log)     if [[ "${2:-}" == node ]]; then tail -n 50 -f "$(logf pqnode)"; else tail -n 50 -f "$(logf pqexplorer)"; fi ;;
  *) echo "用法: $0 {start|stop|restart|status|log [node]}"; exit 2 ;;
esac
EOF
chmod 755 "$INST/pqexplorer.sh"

if command -v crontab >/dev/null; then
  others=$(crontab -l 2>/dev/null | grep -vF "$INST/pqexplorer.sh" || true)
  if [[ "$AUTOSTART" == 1 ]]; then
    { [[ -n "$others" ]] && printf '%s\n' "$others"; echo "@reboot $INST/pqexplorer.sh start"; } | crontab -
  elif crontab -l 2>/dev/null | grep -qF "$INST/pqexplorer.sh"; then
    printf '%s\n' "$others" | crontab -
  fi
fi

# ---------------------------------------------------------------- start
say "启动"
"$INST/pqexplorer.sh" start
sleep 1
"$INST/pqexplorer.sh" status || true

port="${HTTP##*:}"
cat <<EOF

$NETWORK 安装完成。
  网页        http://<本机地址>:$port/
  管理命令    $INST/pqexplorer.sh {start|stop|restart|status|log [node]}
  设置文件    $CONF
EOF
# Other networks keep running the old binaries until they are restarted.
for other in "$DIR"/*/pqexplorer.sh; do
  [[ -x "$other" && "$other" != "$INST/pqexplorer.sh" ]] || continue
  n="$(basename "$(dirname "$other")")"
  if ls "$DIR/$n"/run/*.pid >/dev/null 2>&1; then
    echo "提示: $n 还在用旧版程序运行，执行 $other restart 换成新版"
  fi
done
if [[ "$NODE" == 1 ]]; then
  echo "节点需要先从种子节点同步区块，浏览器随后跟着索引；status 里节点高度追上链、浏览器 lag 为 0 即同步完成。"
else
  echo "首次启动会从创世块开始索引，status 输出的 lag 降到 0 即同步完成。"
fi
