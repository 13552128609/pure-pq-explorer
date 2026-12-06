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
# Chain binaries (pqnode, pqwallet, doublesign) go to CB; they are reused when
# present (PQ_REBUILD_CHAIN=1 rebuilds them from $CHAIN). pqnode must support
# pq_getValidators(epoch).
CB=${PQCHAIN_BIN:-$ROOT/tests/.work/chain-bin}
if [ -n "${PQ_REBUILD_CHAIN:-}" ] || [ ! -x "$CB/pqnode" ] || [ ! -x "$CB/pqwallet" ] || [ ! -x "$CB/doublesign" ]; then
  mkdir -p "$CB"; (cd "$CHAIN" && go build -o "$CB/" ./cmd/pqnode ./cmd/pqwallet ./tests/tools/doublesign) >>"$LOG" 2>&1
fi
say "chain binaries in $CB built $(ls -l --time-style=+%F_%T "$CB/pqnode" | awk '{print $6}')"
(cd "$ROOT" && go build -o bin/ ./cmd/pqexplorer) >>"$LOG" 2>&1
W=$CB/pqwallet
check "web UI is built (make ui)" test -f "$ROOT/web/dist/index.html"
check "verifier dependencies installed (cd verifier && npm install)" test -d "$ROOT/verifier/node_modules/solc"

step "start a 1-validator devnet (1 s blocks)"
rm -rf "$WORK"; mkdir -p "$WORK"; D=$WORK/net
run "$W" devnet --out "$D" --validators 1 --accounts 2 --period 1 --epoch 10 --bond 100 --epoch-reward 1 >/dev/null
"$CB/pqnode" --datadir "$D/v0" --genesis "$D/genesis.json" --validator-key "$(ls "$D"/validator0/UTC*)" \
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
"$ROOT/bin/pqexplorer" --rpc $R --db "$WORK/explorer.db" --http $EXP_HTTP --solc-cmd "node $ROOT/verifier/compile.mjs" > "$WORK/explorer.log" 2>&1 &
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
run get /api/blocks/$B 'dict(number=d["block"]["number"], txs=[t["hash"] for t in d["txs"]], commit=d["commit"], parentSigners=d["parentSigners"])'
expect_eq "block contains the token transfer" "$(get /api/blocks/$B "\"$TX3\" in [t['hash'] for t in d['txs']]")" True
expect_eq "commit signers come from the child header" "$(get /api/blocks/$B 'd["commit"]["source"]')" childHeader
expect_eq "commit signer indexes" "$(get /api/blocks/$B '[x["index"] for x in d["commit"]["signers"]]')" "[0]"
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
expect_eq "receiver tx count (native transfer + token transfer it received)" "$(get /api/addresses/$A1 'd["txCount"]')" 2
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

step "phase 2: ERC-20 index"
expect_eq "token listed" "$(get /api/tokens 'd["tokens"][0]["symbol"]')" EXT
expect_eq "token count" "$(get /api/tokens 'd["total"]')" 1
expect_eq "token decimals" "$(get /api/tokens/$TOK 'd["token"]["decimals"]')" 18
expect_eq "token total supply (live)" "$(get /api/tokens/$TOK 'd["totalSupply"]')" 1000000000000000000000
expect_eq "token transfers (mint + transfer)" "$(get /api/tokens/$TOK 'd["token"]["transferCount"]')" 2
expect_eq "holders" "$(get /api/tokens/$TOK 'd["token"]["holderCount"]')" 2
expect_eq "top holder balance (1000 - 7)" "$(get /api/tokens/$TOK/holders 'd["holders"][0]["balance"]')" 993000000000000000000
expect_eq "receiver holding" "$(get /api/addresses/$A1 '[h["balance"] for h in d["holdings"] if h["symbol"]=="EXT"][0]')" 7000000000000000000
expect_eq "holder balance matches balanceOf on the node" "$(get /api/addresses/$A1 '[h["balance"] for h in d["holdings"]][0]')" "$(rpc eth_call "[{\"to\":\"$TOK\",\"data\":\"0x70a08231000000000000000000000000${A1#0x}\"},\"latest\"]" | python3 -c 'import json,sys;print(int(json.load(sys.stdin),16))')"
expect_eq "tx page decodes the token transfer" "$(get /api/txs/$TX3 'd["tokenTransfers"][0]["amount"]+" "+d["tokenTransfers"][0]["symbol"]')" "7000000000000000000 EXT"
expect_eq "receiver sees the token transfer" "$(get /api/addresses/$A1/transfers 'd["transfers"][0]["txHash"]')" "$TX3"
expect_eq "mint is from the zero address" "$(get "/api/tokens/$TOK/transfers" 'd["transfers"][-1]["from"]')" 0x0000000000000000000000000000000000000000

step "phase 2: validator sets, epoch settlement and slashing"
VAL=$(get /api/stats 'd["validators"]["validators"][0]["address"].lower()')
check "node answers pq_getValidators(epoch)" bash -c "curl -s -X POST -H 'content-type: application/json' --data '{\"jsonrpc\":\"2.0\",\"id\":1,\"method\":\"pq_getValidators\",\"params\":[\"0x0\"]}' $R | grep -qi '$VAL'"
check "two epochs settled and indexed (block 21)" wait_for 60 bash -c "[ \$(curl -s $E/api/stats | python3 -c 'import json,sys;print(json.load(sys.stdin)[\"indexedHeight\"])') -ge 21 ]"
run get /api/epochs/1
expect_eq "epoch 1 settled at block 20" "$(get /api/epochs/1 'd["settlement"]["endBlock"]')" 20
expect_eq "epoch 1 valset recorded" "$(get /api/epochs/1 'd["valset"]["validators"][0]["address"]')" "$VAL"
expect_eq "full participation counted (participation = blocks = 10)" "$(get /api/epochs/1 'str(d["rewards"][0]["participation"])+"/"+str(d["rewards"][0]["blocks"])')" 10/10
expect_ge "epoch 1 reward >= 1 PQC minted per epoch (in 1e15)" "$(get /api/epochs/1 'int(d["rewards"][0]["reward"])//10**15')" 1000
expect_eq "settled epoch is immutable" "$(header_of /api/epochs/1 Cache-Control)" "public, max-age=31536000, immutable"
expect_eq "bond in settlement (100 PQC)" "$(get /api/epochs/1 'd["rewards"][0]["bond"]')" 100000000000000000000
expect_eq "status passes big integers as exact strings" "$(get /api/validators 'd["status"]["validators"][0]["bond"]')" 100000000000000000000
expect_eq "block signers carry validator addresses" "$(get /api/blocks/15 'd["commit"]["signers"][0]["address"]')" "$VAL"
expect_eq "epoch-end block is an anchor with its full certificate" "$(get /api/blocks/20 'str(d["commit"]["anchor"])+" "+str(d["commit"].get("stored"))')" "True True"
expect_eq "ordinary block's certificate pruned" "$(get /api/blocks/15 'str(d["commit"]["anchor"])+" "+str(d["commit"].get("stored", False))')" "False False"
H0=$(rpc eth_blockNumber | python3 -c 'import json,sys;print(int(json.load(sys.stdin),16))')
run "$CB/doublesign" --key "$(ls "$D"/validator0/UTC*)" --password-file "$D/password.txt" --chainid "$(python3 -c "import json;print(json.load(open('$D/genesis.json'))['chainId'])" 2>/dev/null || echo 7777)" --height $((H0-1)) --out "$WORK/evidence.json"
run "$W" evidence-submit --rpc $R --file "$WORK/evidence.json" --key "$K0" --password-file "$D/password.txt"
check "slash event indexed" wait_for 30 bash -c "curl -s $E/api/validators | python3 -c 'import json,sys;e=json.load(sys.stdin)[\"events\"];sys.exit(0 if any(x[\"kind\"]==\"slash\" for x in e) else 1)'"
expect_eq "slashed validator" "$(get /api/validators/$VAL '[e["validator"] for e in d["events"] if e["kind"]=="slash"][0]')" "$VAL"
expect_eq "bond after the 10% slash (live)" "$(get /api/validators/$VAL 'd["status"]["bond"]')" 90000000000000000000
expect_eq "jailed (live)" "$(get /api/validators/$VAL 'd["status"]["jailedThroughEpoch"] is not None')" True
NEXTEND=$(( (H0/10 + 2) * 10 ))
check "next settlement indexed (block $NEXTEND)" wait_for 60 bash -c "[ \$(curl -s $E/api/stats | python3 -c 'import json,sys;print(json.load(sys.stdin)[\"indexedHeight\"])') -ge $NEXTEND ]"
EJ=$(( NEXTEND/10 - 1 ))
expect_eq "jailed validator gets nothing in epoch $EJ" "$(get /api/epochs/$EJ 'd["rewards"][0]["reward"]+" jailed="+str(d["rewards"][0]["jailed"])')" "0 jailed=True"
expect_eq "settled bond reflects the slash" "$(get /api/epochs/$EJ 'd["rewards"][0]["bond"]')" 90000000000000000000

step "phase 2: Turnstile session gate (fake siteverify)"
cat > "$WORK/fakeverify.py" <<'PY'
import http.server, urllib.parse, json
class H(http.server.BaseHTTPRequestHandler):
    def do_POST(self):
        f = urllib.parse.parse_qs(self.rfile.read(int(self.headers['Content-Length'])).decode())
        ok = f.get('secret') == ['test-secret'] and f.get('response') == ['pass']
        self.send_response(200); self.end_headers(); self.wfile.write(json.dumps({'success': ok}).encode())
    def log_message(self, *a): pass
http.server.HTTPServer(('127.0.0.1', 18890), H).serve_forever()
PY
python3 "$WORK/fakeverify.py" & PIDS+=($!)
echo test-secret > "$WORK/ts-secret"; echo 0123456789abcdef0123456789abcdef > "$WORK/session-key"
"$ROOT/bin/pqexplorer" --no-index --rpc $R --db "$WORK/explorer.db" --http 127.0.0.1:18881 --turnstile-sitekey site-key \
  --turnstile-secret-file "$WORK/ts-secret" --session-key-file "$WORK/session-key" --turnstile-verify-url http://127.0.0.1:18890/ >> "$WORK/explorer-gated.log" 2>&1 &
PIDS+=($!)
G=http://127.0.0.1:18881
check "gated instance up" wait_for 20 curl -sf $G/api/health
expect_eq "config announces the gate" "$(curl -s $G/api/config | python3 -c 'import json,sys;d=json.load(sys.stdin);print(d["turnstile"], d["siteKey"])')" "True site-key"
expect_eq "API without session -> 401" "$(curl -s -o /dev/null -w '%{http_code}' $G/api/blocks)" 401
expect_eq "health stays open" "$(curl -s -o /dev/null -w '%{http_code}' $G/api/health)" 200
expect_eq "pages stay open" "$(curl -s -o /dev/null -w '%{http_code}' $G/)" 200
expect_eq "wrong token -> 403" "$(curl -s -o /dev/null -w '%{http_code}' -X POST --data '{"token":"fail"}' $G/api/session)" 403
check "good token sets an HttpOnly cookie" bash -c "curl -s -c '$WORK/cj' -X POST --data '{\"token\":\"pass\"}' $G/api/session | grep -q '\"ok\":true' && grep -q pqx_session '$WORK/cj' && grep -q '#HttpOnly' '$WORK/cj'"
expect_eq "API with the cookie -> 200" "$(curl -s -b "$WORK/cj" -o /dev/null -w '%{http_code}' $G/api/blocks)" 200

step "phase 3: contract source verification (solc-js 0.8.28)"
mk_verify() { python3 - "$CHAIN/contracts/src/PQToken.sol" "$1" "$2" > "$WORK/verify-$1-$2.json" <<'PY'
import json, sys
print(json.dumps({"sources": {"PQToken.sol": open(sys.argv[1]).read()}, "contract": "PQToken",
                  "optimizer": {"enabled": sys.argv[2] == "on", "runs": int(sys.argv[3])}, "evmVersion": "cancun"}))
PY
}
mk_verify off 200; mk_verify on 200
expect_eq "unverified contract -> 404" "$(status_of /api/contracts/$TOK)" 404
code=$(curl -s -o "$WORK/v1.out" -w '%{http_code}' -X POST --data @"$WORK/verify-off-200.json" $E/api/contracts/$TOK/verify); cat "$WORK/v1.out" >> "$LOG"; echo >> "$LOG"
expect_eq "wrong optimizer setting is rejected (bytecode differs)" "$code" 422
code=$(curl -s -o "$WORK/v2.out" -w '%{http_code}' -X POST --data @"$WORK/verify-on-200.json" $E/api/contracts/$TOK/verify); cat "$WORK/v2.out" >> "$LOG"; echo >> "$LOG"
expect_eq "matching source and settings verify" "$code" 200
expect_eq "full match (metadata hash identical)" "$(python3 -c "import json;print(json.load(open('$WORK/v2.out'))['match'])")" full
expect_eq "verified contract served with its ABI" "$(get /api/contracts/$TOK '[f["name"] for f in d["abi"] if f.get("name")=="totalSupply"][0]')" totalSupply
expect_eq "address page shows the verified name" "$(get /api/addresses/$TOK 'd["verified"]["name"]')" PQToken
expect_eq "read call through the explorer (totalSupply)" "$(curl -s -X POST --data '{"data":"0x18160ddd"}' $E/api/contracts/$TOK/call | python3 -c 'import json,sys;print(int(json.load(sys.stdin)["result"],16))')" 1000000000000000000000
expect_eq "read call refused for an unverified address" "$(curl -s -o /dev/null -w '%{http_code}' -X POST --data '{"data":"0x18160ddd"}' $E/api/contracts/$A1/call)" 404
expect_eq "verify needs contract code" "$(curl -s -o /dev/null -w '%{http_code}' -X POST --data @"$WORK/verify-on-200.json" $E/api/contracts/$A1/verify)" 400

step "phase 3: statistics"
run get '/api/charts?unit=hour' 'd["points"][-1]'
expect_eq "hourly tx counts add up to the tx total" "$(get '/api/charts?unit=hour&limit=1000' 'sum(p["txs"] for p in d["points"])')" "$(get /api/stats 'd["txsTotal"]')"
expect_eq "hourly block counts add up to the block total" "$(get '/api/charts?unit=hour&limit=1000' 'sum(p["blocks"] for p in d["points"])')" "$(get /api/stats 'd["blocksTotal"]')"
expect_eq "daily series aggregates the same blocks" "$(get '/api/charts?unit=day' 'sum(p["blocks"] for p in d["points"])')" "$(get '/api/charts?unit=hour&limit=1000' 'sum(p["blocks"] for p in d["points"])')"
expect_eq "token transfers counted" "$(get '/api/charts?unit=day' 'sum(p["tokenTransfers"] for p in d["points"])')" 2

step "restart: resumes from the stored height, no duplicates"
TXT=$(get /api/stats 'd["txsTotal"]'); H=$(get /api/stats 'd["indexedHeight"]')
kill -INT $EXP_PID; wait $EXP_PID 2>/dev/null || true
"$ROOT/bin/pqexplorer" --rpc $R --db "$WORK/explorer.db" --http $EXP_HTTP >> "$WORK/explorer.log" 2>&1 &
EXP_PID=$!; PIDS+=($EXP_PID)
check "/api/health ok after restart" wait_for 30 bash -c "curl -sf $E/api/health | grep -q '\"ok\":true'"
sleep 3
H2=$(get /api/stats 'd["indexedHeight"]')
expect_ge "index keeps growing" "$H2" "$((H+1))"
expect_eq "no duplicate blocks after restart (counter - height = 1)" "$(get /api/stats 'd["blocksTotal"]-d["indexedHeight"]')" 1
expect_eq "txs counter unchanged" "$(get /api/stats 'd["txsTotal"]')" "$TXT"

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
