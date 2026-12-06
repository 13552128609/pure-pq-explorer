#!/usr/bin/env bash
# End-to-end test: a 1-validator PQ-Chain devnet (1 s blocks) + pqexplorer.
# Sends a native transfer, deploys an ERC-20 and moves tokens, then checks the
# index, every API endpoint, search, paging, cache headers, the embedded UI and
# a restart. Evidence (commands, raw output, PASS/FAIL lines) goes to
# tests/evidence/<date>/e2e.log.
set -euo pipefail
ROOT=$(cd "$(dirname "$0")/.." && pwd)
CHAIN=${PQCHAIN:-$(cd "$ROOT/../pure-pq-chain" && pwd)}
WORK=$ROOT/tests/.work/e2e
EVIDENCE=${PQ_EVIDENCE:-$ROOT/tests/evidence/$(date +%F)}
LOG=$EVIDENCE/e2e.log
NODE_HTTP=127.0.0.1:18800; R=http://$NODE_HTTP
EXP_HTTP=127.0.0.1:18880; E=http://$EXP_HTTP
FAILS=0; PASSES=0
mkdir -p "$EVIDENCE"; : > "$LOG"

ts()   { date '+%H:%M:%S'; }
say()  { echo "[$(ts)] $*" | tee -a "$LOG"; }
step() { echo | tee -a "$LOG"; say "===== $* ====="; }
run()  { echo "[$(ts)] \$ $*" | tee -a "$LOG"; "$@" 2>&1 | tee -a "$LOG"; return "${PIPESTATUS[0]}"; }
pass() { say "PASS: $*"; PASSES=$((PASSES+1)); }
fail() { say "FAIL: $*"; FAILS=$((FAILS+1)); }
expect_eq() { if [ "$2" == "$3" ]; then pass "$1 ($2)"; else fail "$1: got '$2', want '$3'"; fi; }
expect_ge() { if [ "$2" -ge "$3" ]; then pass "$1 ($2 >= $3)"; else fail "$1: got $2, want >= $3"; fi; }
check() { local d=$1; shift; if "$@" >>"$LOG" 2>&1; then pass "$d"; else fail "$d"; fi; }

# get PATH [python-expr on d]  -> GET $E$PATH, print the expression (default: whole JSON)
get() { curl -s "$E$1" | python3 -c "import json,sys; d=json.load(sys.stdin); r=${2:-d}; print(json.dumps(r) if isinstance(r,(dict,list)) else r)"; }
status_of() { curl -s -o /dev/null -w '%{http_code}' "$E$1"; }
header_of() { curl -s -D - -o /dev/null "$E$1" | tr -d '\r' | awk -v h="$2" 'tolower($1)==tolower(h)":" {sub(/^[^:]*: /,""); print}'; }
rpc() { curl -s -X POST -H 'content-type: application/json' --data "{\"jsonrpc\":\"2.0\",\"id\":1,\"method\":\"$1\",\"params\":${2:-[]}}" $R |
  python3 -c 'import json,sys; print(json.dumps(json.load(sys.stdin).get("result")))'; }
wait_for() { local end=$(( $(date +%s) + $1 )); shift; while [ "$(date +%s)" -lt "$end" ]; do "$@" >/dev/null 2>&1 && return 0; sleep 1; done; return 1; }

PIDS=()
cleanup() { for p in "${PIDS[@]:-}"; do kill -INT "$p" 2>/dev/null || true; done; sleep 1; for p in "${PIDS[@]:-}"; do kill -9 "$p" 2>/dev/null || true; done; }
trap cleanup EXIT

step "build"
say "explorer $(git -C "$ROOT" rev-parse --short HEAD 2>/dev/null || echo '?')$(git -C "$ROOT" diff --quiet 2>/dev/null || echo ' (+ uncommitted changes)'), chain $(git -C "$CHAIN" rev-parse --short HEAD)"
say "machine: $(grep -m1 'model name' /proc/cpuinfo | cut -d: -f2 | xargs), $(nproc) CPUs, $(go version | cut -d' ' -f3)"
export GOTOOLCHAIN=local
# Reuse the chain's binaries when present (set PQ_REBUILD_CHAIN=1 to rebuild them).
if [ -n "${PQ_REBUILD_CHAIN:-}" ] || [ ! -x "$CHAIN/bin/pqnode" ] || [ ! -x "$CHAIN/bin/pqwallet" ]; then
  (cd "$CHAIN" && go build -o bin/ ./cmd/pqnode ./cmd/pqwallet) >>"$LOG" 2>&1
fi
say "chain binaries: $(ls -l --time-style=+%F_%T "$CHAIN/bin/pqnode" | awk '{print $6}')"
(cd "$ROOT" && go build -o bin/ ./cmd/pqexplorer) >>"$LOG" 2>&1
W=$CHAIN/bin/pqwallet
check "web UI is built (make ui)" test -f "$ROOT/web/dist/index.html"

step "start a 1-validator devnet (1 s blocks)"
rm -rf "$WORK"; mkdir -p "$WORK"; D=$WORK/net
run "$W" devnet --out "$D" --validators 1 --accounts 2 --period 1 >/dev/null
"$CHAIN/bin/pqnode" --datadir "$D/v0" --genesis "$D/genesis.json" --validator-key "$(ls "$D"/validator0/UTC*)" \
  --password-file "$D/password.txt" --nodekey "$D/validator0/nodekey" --psk-file "$D/psk.txt" \
  --p2p 127.0.0.1:31900 --http $NODE_HTTP > "$WORK/node.log" 2>&1 &
PIDS+=($!)
check "chain reaches height 3" wait_for 60 bash -c "[ \$(( \$(curl -s -X POST -H 'content-type: application/json' --data '{\"jsonrpc\":\"2.0\",\"id\":1,\"method\":\"eth_blockNumber\",\"params\":[]}' $R | python3 -c 'import json,sys;print(int(json.load(sys.stdin)[\"result\"],16))') )) -ge 3 ]"

step "generate traffic: native transfer, ERC-20 deploy, token transfer"
KS=($(ls "$D"/keystore/UTC*)); K0=${KS[0]}; K1=${KS[1]}
A0=$($W address --key "$K0" | tr 'A-F' 'a-f'); A1=$($W address --key "$K1" | tr 'A-F' 'a-f')
P=(--rpc $R --key "$K0" --password-file "$D/password.txt")
out=$(run "$W" transfer "${P[@]}" --to "$A1" --value 12.5 --wait)
TX1=$(grep -oE '0x[0-9a-fA-F]{64}' <<< "$out" | head -1 | tr 'A-F' 'a-f')
check "transfer hash returned" test -n "$TX1"
out=$(run "$W" token deploy "${P[@]}" --name "Explorer Test" --symbol EXT --supply 1000)
TOK=$(grep -o 'token: 0x[0-9a-fA-F]*' <<< "$out" | cut -d' ' -f2 | tr 'A-F' 'a-f')
check "token deployed" test -n "$TOK"
out=$(run "$W" token transfer "${P[@]}" --token "$TOK" --to "$A1" --amount 7)
TX3=$(grep -oE '0x[0-9a-fA-F]{64}' <<< "$out" | tail -1 | tr 'A-F' 'a-f')
check "token transfer hash returned" test -n "$TX3"
TX3BLK=$(rpc eth_getTransactionReceipt "[\"$TX3\"]" | python3 -c 'import json,sys;print(int(json.load(sys.stdin)["blockNumber"],16))')
say "transfer $TX1, token $TOK, token transfer $TX3 in block $TX3BLK"

step "start pqexplorer and wait for the index to catch up"
"$ROOT/bin/pqexplorer" --rpc $R --db "$WORK/explorer.db" --http $EXP_HTTP > "$WORK/explorer.log" 2>&1 &
EXP_PID=$!; PIDS+=($EXP_PID)
check "/api/health ok" wait_for 60 bash -c "curl -sf $E/api/health | grep -q '\"ok\":true'"
check "index reaches the token-transfer block + 1" wait_for 30 bash -c "[ \$(curl -s $E/api/stats | python3 -c 'import json,sys;print(json.load(sys.stdin)[\"indexedHeight\"])') -gt $TX3BLK ]"
run get /api/stats 'dict((k, d[k]) for k in ("indexedHeight","nodeHeight","blocksTotal","txsTotal","addressesTotal","avgBlockTime","tps") if k in d)'
H=$(get /api/stats 'd["indexedHeight"]')
expect_eq "blocks counter - indexed height = 1 (genesis included, one snapshot)" "$(get /api/stats 'd["blocksTotal"]-d["indexedHeight"]')" 1
expect_eq "txs counter" "$(get /api/stats 'd["txsTotal"]')" 3
expect_ge "average block time reported (x100)" "$(get /api/stats 'int(d["avgBlockTime"]*100)')" 90
expect_eq "validator set from the node" "$(get /api/stats 'len(d["validators"]["validators"])')" 1

step "transaction pages"
run get /api/txs/$TX1 'd["tx"]'
expect_eq "transfer kind" "$(get /api/txs/$TX1 'd["tx"]["kind"]')" transfer
expect_eq "transfer value (wei)" "$(get /api/txs/$TX1 'd["tx"]["value"]')" 12500000000000000000
expect_eq "signature algorithm" "$(get /api/txs/$TX1 'd["tx"]["sigAlg"]')" SLH-DSA-SHAKE-128s
expect_eq "signature size (FIPS 205 128s)" "$(get /api/txs/$TX1 'd["tx"]["sigSize"]')" 7856
expect_eq "public key size" "$(get /api/txs/$TX1 'd["tx"]["pubKeySize"]')" 32
expect_eq "status" "$(get /api/txs/$TX1 'd["tx"]["status"]')" 1
expect_eq "transfer gas used = 21000 + 3000 signature surcharge" "$(get /api/txs/$TX1 'd["tx"]["gasUsed"]')" 24000
DEPLOY=$(get /api/addresses/$TOK 'd["creatorTx"]')
expect_eq "deploy kind" "$(get /api/txs/$DEPLOY 'd["tx"]["kind"]')" create
expect_eq "deploy contract address" "$(get /api/txs/$DEPLOY 'd["tx"]["contractAddress"]')" "$TOK"
expect_eq "token transfer kind" "$(get /api/txs/$TX3 'd["tx"]["kind"]')" call
expect_eq "token transfer method selector (transfer)" "$(get /api/txs/$TX3 'd["tx"]["method"]')" 0xa9059cbb
expect_eq "token transfer logs read live from the node" "$(get /api/txs/$TX3 'len(d["logs"])')" 1
expect_eq "input read live from the node starts with the selector" "$(get /api/txs/$TX3 'd["input"][:10]')" 0xa9059cbb
expect_eq "unknown tx hash -> 404 (not syncing)" "$(status_of /api/txs/0x$(printf '%064d' 7))" 404
expect_eq "malformed tx hash -> 400" "$(status_of /api/txs/0x12)" 400

step "block pages"
B=$(get /api/txs/$TX3 'd["tx"]["block"]')
run get /api/blocks/$B 'dict(number=d["block"]["number"], txs=[t["hash"] for t in d["txs"]], commit=d["commit"], parentSigners=d["parentSignerIndexes"])'
expect_eq "block contains the token transfer" "$(get /api/blocks/$B "\"$TX3\" in [t['hash'] for t in d['txs']]")" True
expect_eq "commit signers come from the child header" "$(get /api/blocks/$B 'd["commit"]["source"]')" childHeader
expect_eq "commit signer indexes" "$(get /api/blocks/$B 'd["commit"]["signerIndexes"]')" "[0]"
BH=$(get /api/blocks/$B 'd["block"]["hash"]')
expect_eq "lookup by hash" "$(get /api/blocks/$BH 'd["block"]["number"]')" "$B"
expect_eq "hash matches the node" "$BH" "$(rpc eth_getBlockByNumber "[\"$(printf '0x%x' "$B")\",false]" | python3 -c 'import json,sys;print(json.load(sys.stdin)["hash"].lower())')"
expect_eq "genesis commit" "$(get /api/blocks/0 'd["commit"]["source"]')" genesis
expect_eq "finalized block is cacheable forever" "$(header_of /api/blocks/$B Cache-Control)" "public, max-age=31536000, immutable"
expect_eq "X-Indexed-Height header present" "$(header_of /api/blocks/$B X-Indexed-Height | grep -cE '^[0-9]+$')" 1
expect_eq "far-future block -> 404" "$(status_of /api/blocks/99999999)" 404
expect_eq "far-future block body is not 'syncing'" "$(get /api/blocks/99999999 'd.get("syncing", False)')" False

step "address pages"
run get /api/addresses/$A1
expect_eq "receiver balance = node balance (devnet prefund + 12.5 PQC)" "$(get /api/addresses/$A1 'd["balance"]')" "$(rpc eth_getBalance "[\"$A1\",\"latest\"]" | python3 -c 'import json,sys;print(int(json.load(sys.stdin),16))')"
expect_eq "receiver balance includes the 12.5 PQC" "$(get /api/addresses/$A1 'int(d["balance"]) % 10**21')" 12500000000000000000
# A token transfer's "to" is the token contract; recipients inside the call data are indexed in phase 2.
expect_eq "receiver tx count (the native transfer)" "$(get /api/addresses/$A1 'd["txCount"]')" 1
expect_eq "token contract tx count (deploy + token transfer)" "$(get /api/addresses/$TOK 'd["txCount"]')" 2
expect_eq "sender tx count" "$(get /api/addresses/$A0 'd["txCount"]')" 3
expect_eq "contract flagged" "$(get /api/addresses/$TOK 'd["isContract"]')" True
expect_ge "contract code size" "$(get /api/addresses/$TOK 'd["codeSize"]')" 1000
expect_eq "address txs newest first" "$(get /api/addresses/$A0/txs?limit=1 'd["txs"][0]["hash"]')" "$TX3"
N1=$(get /api/addresses/$A0/txs?limit=1 'd["next"]')
expect_eq "address txs page 2 via cursor" "$(get "/api/addresses/$A0/txs?limit=1&before=$N1" 'd["txs"][0]["hash"]')" "$DEPLOY"
VAL=$(get /api/stats 'd["validators"]["validators"][0]["address"].lower()')
expect_ge "validator's proposed blocks" "$(get /api/addresses/$VAL 'd["blocksProposed"]')" "$H"

step "paging"
P1=$(get '/api/blocks?limit=5' '[b["number"] for b in d["blocks"]]'); NX=$(get '/api/blocks?limit=5' 'd["next"]')
P2=$(get "/api/blocks?limit=5&before=$NX" '[b["number"] for b in d["blocks"]]')
say "page 1 $P1, page 2 $P2"
expect_eq "page 2 continues page 1 without gaps" "$(python3 -c "a=$P1;b=$P2;print(a[-1]-1==b[0] and len(b)==5)")" True
expect_eq "tx list newest first" "$(get '/api/txs?limit=3' '[t["hash"] for t in d["txs"]][0]')" "$TX3"
expect_eq "bad cursor -> 400" "$(status_of '/api/txs?before=zz')" 400

step "search"
expect_eq "block number" "$(get "/api/search?q=$B" 'd["type"]+":"+d["id"]')" "block:$B"
expect_eq "tx hash" "$(get "/api/search?q=$TX1" 'd["type"]')" tx
expect_eq "tx hash without 0x, upper case" "$(get "/api/search?q=$(echo ${TX1#0x} | tr a-f A-F)" 'd["id"]')" "$TX1"
expect_eq "block hash" "$(get "/api/search?q=$BH" 'd["type"]+":"+d["id"]')" "block:$B"
expect_eq "address" "$(get "/api/search?q=$A1" 'd["type"]')" address
expect_eq "garbage -> 404" "$(status_of '/api/search?q=hello')" 404

step "embedded web UI"
check "index page served" bash -c "curl -s $E/ | grep -q 'PQ-Chain'"
check "client-side route falls back to index.html" bash -c "curl -s $E/block/$B | grep -q '<div id=\"root\">'"
ASSET=$(curl -s $E/ | grep -oE '/assets/[^"]+\.js' | head -1)
expect_eq "hashed assets cached forever" "$(header_of "$ASSET" Cache-Control)" "public, max-age=31536000, immutable"
expect_eq "unknown API path -> 404 JSON" "$(status_of /api/nope)" 404

step "restart: resumes from the stored height, no duplicates"
kill -INT $EXP_PID; wait $EXP_PID 2>/dev/null || true
"$ROOT/bin/pqexplorer" --rpc $R --db "$WORK/explorer.db" --http $EXP_HTTP >> "$WORK/explorer.log" 2>&1 &
EXP_PID=$!; PIDS+=($EXP_PID)
check "/api/health ok after restart" wait_for 30 bash -c "curl -sf $E/api/health | grep -q '\"ok\":true'"
sleep 3
H2=$(get /api/stats 'd["indexedHeight"]')
expect_ge "index keeps growing" "$H2" "$((H+1))"
expect_eq "no duplicate blocks after restart (counter - height = 1)" "$(get /api/stats 'd["blocksTotal"]-d["indexedHeight"]')" 1
expect_eq "txs counter unchanged" "$(get /api/stats 'd["txsTotal"]')" 3

step "wrong chain is refused"
kill -INT $EXP_PID; wait $EXP_PID 2>/dev/null || true
python3 - "$WORK/explorer.db" <<'PY'
import sqlite3, sys
c = sqlite3.connect(sys.argv[1]); c.execute("UPDATE meta SET value='0xdead' WHERE key='genesis'"); c.commit()
PY
out=$(timeout 20 "$ROOT/bin/pqexplorer" --rpc $R --db "$WORK/explorer.db" --http $EXP_HTTP 2>&1 || true); echo "$out" | tail -2 >> "$LOG"
check "explorer exits with a genesis mismatch error" grep -q "genesis" <<< "$out"

check "no errors in explorer log" bash -c "! grep -E 'level=(ERROR)' '$WORK/explorer.log'"
cp "$WORK/node.log" "$WORK/explorer.log" "$EVIDENCE/" 2>/dev/null || true
echo | tee -a "$LOG"
if [ "$FAILS" -eq 0 ]; then say "RESULT: e2e PASSED ($PASSES checks)"; else say "RESULT: e2e FAILED ($FAILS failed, $PASSES passed)"; fi
exit "$FAILS"
