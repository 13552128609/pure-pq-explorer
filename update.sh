#!/usr/bin/env bash
# Update the explorer program of an install made by install.sh, keeping all
# data: databases, verified sources, settings, keys, node data and logs are
# not touched.
#
#   ./update.sh              ask for the install directory (default ~/pqexplorer)
#   ./update.sh DIR          update the install in DIR
#   ./update.sh -y [DIR]     no questions
#
# It pulls this repo, rebuilds pqexplorer (web UI included), then for every
# network under DIR refreshes the control script and restarts the explorers
# that were running. Archive nodes keep running and are not changed; run
# install.sh to update pqnode or change settings. The previous binary is kept
# as bin/pqexplorer.old and put back automatically if the new one fails to
# start.
set -euo pipefail

SRC="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
say()  { printf '\033[1;32m==>\033[0m %s\n' "$*"; }
warn() { printf '\033[1;33m警告:\033[0m %s\n' "$*" >&2; }
die()  { printf '\033[1;31m错误:\033[0m %s\n' "$*" >&2; exit 1; }

ASSUME_YES=0
if [[ "${1:-}" == "-y" || "${1:-}" == "--yes" ]]; then ASSUME_YES=1; shift; fi
ARG_DIR="${1:-}"

# ---------------------------------------------------------------- self-update
# Pull this repo first (fast-forward only); if that brought new commits,
# restart with the new update.sh.
if [[ -z "${PQX_SELF_UPDATED:-}" && -d "$SRC/.git" ]] && command -v git >/dev/null; then
  if git -C "$SRC" rev-parse --abbrev-ref '@{u}' >/dev/null 2>&1; then
    say "更新 pure-pq-explorer 源码 ($SRC)"
    before="$(git -C "$SRC" rev-parse HEAD)"
    if git -C "$SRC" pull --ff-only; then
      if [[ "$(git -C "$SRC" rev-parse HEAD)" != "$before" ]]; then
        say "已更新到 $(git -C "$SRC" log --oneline -1)，用新的 update.sh 重新开始"
        args=(); (( ASSUME_YES )) && args+=(-y); [[ -n "$ARG_DIR" ]] && args+=("$ARG_DIR")
        PQX_SELF_UPDATED=1 exec bash "$SRC/update.sh" "${args[@]}"
      fi
    else
      warn "git pull 失败 (本地有改动或和远端分叉)，按现有代码更新"
    fi
  else
    warn "$SRC 当前分支没有上游分支，跳过 git pull"
  fi
fi

# ---------------------------------------------------------------- directory
DIR="${ARG_DIR:-${PQX_DIR:-$HOME/pqexplorer}}"
if [[ -z "$ARG_DIR" ]] && (( ! ASSUME_YES )); then
  read -r -p "安装目录 [$DIR]: " ans || true
  DIR="${ans:-$DIR}"
fi
DIR="${DIR/#\~/$HOME}"; [[ "$DIR" == /* ]] || DIR="$PWD/$DIR"
[[ -x "$DIR/bin/pqexplorer" ]] || die "$DIR 里没有 install.sh 装的浏览器 (缺 bin/pqexplorer)；先运行 ./install.sh"
INSTS=()
for env in "$DIR"/*/config/explorer.env; do
  [[ -f "$env" ]] && INSTS+=("$(dirname "$(dirname "$env")")")
done
(( ${#INSTS[@]} )) || die "$DIR 下没有找到任何网络 (<网络>/config/explorer.env)；先运行 ./install.sh"

command -v go   >/dev/null || die "找不到 go (编译 pqexplorer 需要 Go)"
command -v npm  >/dev/null || die "找不到 npm (构建网页界面需要 Node.js 18 或更新)"
command -v make >/dev/null || die "找不到 make"

running() { [[ -f "$1/run/pqexplorer.pid" ]] && kill -0 "$(cat "$1/run/pqexplorer.pid")" 2>/dev/null; }

# ---------------------------------------------------------------- build
# Build before stopping anything, so a failed build leaves the old version up.
say "编译 pqexplorer ($(git -C "$SRC" log --oneline -1 2>/dev/null || echo "$SRC"))"
make -C "$SRC" ui build

# ---------------------------------------------------------------- install
WAS=()
for inst in "${INSTS[@]}"; do
  # the new control script reads the same pid files; it is installed first
  # so "stop explorer" leaves the node running
  install -m 755 "$SRC/deploy/pqexplorer.sh" "$inst/pqexplorer.sh"
  if running "$inst"; then
    WAS+=("$inst")
    say "停止 $(basename "$inst") 的浏览器 (节点不动)"
    "$inst/pqexplorer.sh" stop explorer >/dev/null
  fi
done

cp -p "$DIR/bin/pqexplorer" "$DIR/bin/pqexplorer.old"
install -m 755 "$SRC/bin/pqexplorer" "$DIR/bin/pqexplorer"

if [[ -d "$DIR/verifier" ]]; then
  if ! cmp -s "$SRC/verifier/package-lock.json" "$DIR/verifier/package-lock.json" || [[ ! -d "$DIR/verifier/node_modules" ]]; then
    say "更新合约验证编译器 (solc-js)"
    cp "$SRC/verifier/package.json" "$SRC/verifier/package-lock.json" "$DIR/verifier/"
    (cd "$DIR/verifier" && npm ci --no-audit --no-fund --silent)
  fi
  cp "$SRC/verifier/compile.mjs" "$DIR/verifier/"
fi

# ---------------------------------------------------------------- restart
failed=()
for inst in "${WAS[@]}"; do
  say "启动 $(basename "$inst") 的浏览器"
  "$inst/pqexplorer.sh" start explorer || failed+=("$inst")
done
if (( ${#failed[@]} )); then
  warn "新版浏览器启动失败，恢复旧版本"
  cp -p "$DIR/bin/pqexplorer.old" "$DIR/bin/pqexplorer"
  for inst in "${failed[@]}"; do "$inst/pqexplorer.sh" start explorer || true; done
  die "更新失败，已换回旧版。看日志: ${failed[0]}/logs/pqexplorer.log"
fi

echo
for inst in "${INSTS[@]}"; do "$inst/pqexplorer.sh" status || true; done
echo
echo "更新完成：$(git -C "$SRC" log --oneline -1 2>/dev/null || true)"
echo "数据、设置和节点都没动；旧程序留在 $DIR/bin/pqexplorer.old。"
skipped=()
for inst in "${INSTS[@]}"; do running "$inst" || skipped+=("$(basename "$inst")"); done
(( ${#skipped[@]} )) && echo "没有运行的网络 (${skipped[*]}) 下次 start 时用新版。"
exit 0
