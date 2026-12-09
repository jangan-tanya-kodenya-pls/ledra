#!/usr/bin/env bash
# Run this machine as a validator from scratch: build, create an identity, start the node,
# wait until it is synced, then apply on-chain. The existing validators must still vote ADD
# (the commands are printed at the end).
#
#   PEERS=node1=http://192.168.137.88:9001,node2=http://192.168.137.88:9002,node3=http://192.168.137.88:9003 \
#   NODE_ID=device-b ./scripts/join-validator.sh [up|status|stop]
#
# PEERS must list every current validator: genesis validators have no URL on-chain, so this node can
# only send and receive votes with the ones it knows here.
set -euo pipefail
cd "$(dirname "$0")/.."

CMD="${1:-up}"
: "${PEERS:?set PEERS=id=url,... (every current validator)}"
: "${NODE_ID:?set NODE_ID (letters, digits, . _ - ; max 64 chars)}"
NODE_API_KEY="${NODE_API_KEY:-dev-node-key}"
GENESIS_FILE="${GENESIS_FILE:-deployments/genesis.json}"
HTTP_PORT="${HTTP_PORT:-9000}"
DATA_DIR="${DATA_DIR:-data/validator-$NODE_ID}"
ORGANIZATION="${ORGANIZATION:-$NODE_ID}"
SYNC_TIMEOUT_SECS="${SYNC_TIMEOUT_SECS:-180}"
case "$DATA_DIR" in /*) ;; *) DATA_DIR="$PWD/$DATA_DIR" ;; esac
NO_APPLY="${NO_APPLY:-0}"

lan_ip() { ipconfig getifaddr en0 2>/dev/null || hostname -I 2>/dev/null | awk '{print $1}' || true; }
PUBLIC_URL="${PUBLIC_URL:-http://$(lan_ip):$HTTP_PORT}"
export NODE_ID PUBLIC_URL ORGANIZATION

K="X-Node-Key: $NODE_API_KEY"
LOCAL="http://127.0.0.1:$HTTP_PORT"
PID_FILE="$DATA_DIR/node.pid"

die() { echo "ERROR: $*" >&2; exit 1; }
say() { echo "==> $*"; }
get() { curl -sf -m 5 -H "$K" "$1"; }
# jget '<python expr over d>' reads the "data" object of a node response from stdin.
jget() { python3 -c "import sys,json,os; d=json.load(sys.stdin)['data']; print($1)"; }
running() { [ -f "$PID_FILE" ] && kill -0 "$(cat "$PID_FILE")" 2>/dev/null; }
status_of_me() { # prints: member | applied | none
  get "$LOCAL/p2p/validators" | jget "'member' if any(v['id']==os.environ['NODE_ID'] for v in d['validators']) else ('applied' if any(a['id']==os.environ['NODE_ID'] for a in d['applications']) else 'none')"
}

[[ "$NODE_ID" =~ ^[A-Za-z0-9._-]{1,64}$ ]] || die "NODE_ID must match [A-Za-z0-9._-]{1,64}"
[[ "$PUBLIC_URL" =~ ^https?://[^/:]+(:[0-9]+)?$ ]] || die "PUBLIC_URL '$PUBLIC_URL' is not valid; set PUBLIC_URL=http://<this-machine-ip>:$HTTP_PORT"

case "$CMD" in
stop)
  if running; then kill "$(cat "$PID_FILE")" && rm -f "$PID_FILE" && say "node stopped"; else say "node is not running"; fi
  exit 0
  ;;
status)
  running || die "node is not running (start it with: $0 up)"
  echo "local : $(get "$LOCAL/p2p/head" | jget "'height=%s hash=%s fork=%s' % (d['height'], d['hash'][:12], d['fork_detected'])")"
  echo "me    : $(status_of_me)"
  get "$LOCAL/p2p/validators" | jget "'validators=%s quorum=%s applications=%s votes=%s' % ([v['id'] for v in d['validators']], d['quorum'], [a['id'] for a in d['applications']], d['votes'])"
  exit 0
  ;;
up) ;;
*) die "usage: $0 [up|status|stop]" ;;
esac

command -v go >/dev/null || die "go is required to build the node"
command -v python3 >/dev/null || die "python3 is required"
[ -f "$GENESIS_FILE" ] || die "genesis file not found: $GENESIS_FILE (copy the network's genesis.json)"
[ "$NODE_API_KEY" != dev-node-key ] || echo "WARN: using the dev NODE_API_KEY; fine only on a trusted dev LAN" >&2

say "checking peers"
target=0
IFS=',' read -ra ENTRIES <<<"$PEERS"
for e in "${ENTRIES[@]}"; do
  [[ "$e" == *=http* ]] || die "bad PEERS entry '$e' (expected id=http://host:port)"
  if h=$(get "${e#*=}/p2p/head" | jget "d['height']" 2>/dev/null); then
    echo "    ${e%%=*} ${e#*=} reachable, height $h"
    [ "$h" -gt "$target" ] && target=$h
    reachable=1
  else
    echo "    ${e%%=*} ${e#*=} NOT reachable (check IP, port, firewall, NODE_API_KEY)" >&2
  fi
done
[ "${reachable:-0}" = 1 ] || die "no peer is reachable"

say "building node and keygen"
mkdir -p bin "$DATA_DIR/blocks"
go build -o bin/ ./cmd/node ./cmd/keygen

ID_FILE="$DATA_DIR/identity.env"
if [ ! -s "$ID_FILE" ]; then
  say "creating identity $NODE_ID (kept in $ID_FILE; back it up, never share it)"
  key=$(bin/keygen -node "$NODE_ID" | grep '^NODE_PRIVATE_KEY=') || die "keygen did not print a key"
  (umask 077; printf '%s\n' "$key" >"$ID_FILE")
fi

chain_id=$(python3 -c "import json,sys; print(json.load(open(sys.argv[1]))['chain_id'])" "$GENESIS_FILE")
case "$GENESIS_FILE" in /*) genesis_abs="$GENESIS_FILE" ;; *) genesis_abs="$PWD/$GENESIS_FILE" ;; esac
(
  umask 077
  cat >"$DATA_DIR/node.env" <<EOF
HTTP_ADDR=:$HTTP_PORT
BLOCKS_DIR=$DATA_DIR/blocks
GENESIS_FILE=$genesis_abs
CHAIN_ID=$chain_id
NODE_API_KEY=$NODE_API_KEY
NODE_ID=$NODE_ID
PUBLIC_URL=$PUBLIC_URL
PEERS=$PEERS
$(cat "$ID_FILE")
EOF
)

if running; then
  say "node already running (pid $(cat "$PID_FILE"))"
else
  say "starting node (log: $DATA_DIR/node.log)"
  (set -a; . "$DATA_DIR/node.env"; set +a; nohup bin/node >>"$DATA_DIR/node.log" 2>&1 & echo $! >"$PID_FILE")
fi

deadline=$((SECONDS + 60))
until [ "$(get "$LOCAL/p2p/head" 2>/dev/null | jget "d['node_id']" 2>/dev/null || true)" = "$NODE_ID" ]; do
  running || { tail -5 "$DATA_DIR/node.log" >&2; die "node exited; see $DATA_DIR/node.log"; }
  [ "$SECONDS" -lt "$deadline" ] || die "node did not answer on $LOCAL (is port $HTTP_PORT used by something else?)"
  sleep 1
done

say "syncing to height >= $target"
deadline=$((SECONDS + SYNC_TIMEOUT_SECS))
while :; do
  lh=$(get "$LOCAL/p2p/head" | jget "d['height']")
  [ "$lh" -ge "$target" ] && break
  [ "$SECONDS" -lt "$deadline" ] || die "sync timeout at height $lh (peers at $target). Wrong genesis, or peers unreachable; see $DATA_DIR/node.log"
  sleep 1
done
get "$LOCAL/internal/chain/verify" | jget "d['valid']" | grep -qx True || die "local chain failed verification"
say "synced: height $lh, chain verified"

curl -sf -m 5 "$PUBLIC_URL/healthz" >/dev/null || echo "WARN: $PUBLIC_URL is not reachable from this machine; other validators must be able to reach it" >&2

me=$(status_of_me)
if [ "$me" = member ]; then
  say "$NODE_ID is already a validator"
elif [ "$NO_APPLY" = 1 ]; then
  say "NO_APPLY=1: running as observer, not applying"
elif [ "$me" = applied ]; then
  say "application already on-chain; waiting for votes"
else
  say "applying for a validator seat (url $PUBLIC_URL)"
  body=$(python3 -c 'import json,os; print(json.dumps({"url": os.environ["PUBLIC_URL"], "organization": os.environ["ORGANIZATION"]}))')
  hash=$(curl -sf -m 10 -H "$K" -H 'Content-Type: application/json' -X POST "$LOCAL/internal/validators/apply" -d "$body" | jget "d['tx_hash']") || die "apply request failed"
  deadline=$((SECONDS + 30))
  while :; do
    if r=$(get "$LOCAL/internal/tx/$hash" 2>/dev/null | jget "d['status'] + ' ' + (d['receipt'] or {}).get('status','') + ' ' + ','.join((d['receipt'] or {}).get('codes') or [])" 2>/dev/null) && [[ "$r" == COMMITTED* ]]; then
      echo "    tx $hash: $r"
      [[ "$r" == *ACCEPTED* ]] || die "application rejected on-chain (see code above; docs/join-network.md has the list)"
      break
    fi
    [ "$SECONDS" -lt "$deadline" ] || die "application tx $hash not in a block after 30s; is this node connected to the validators?"
    sleep 1
  done
fi

me=$(status_of_me)
if [ "$me" != member ]; then
  needed=$(get "$LOCAL/p2p/validators" | jget "len(d['validators'])//2+1")
  cat <<EOF

Next: the current validators must approve $NODE_ID; ADD needs $needed votes.
Each validator operator runs, against their own node:

  curl -s -H 'X-Node-Key: <their NODE_API_KEY>' -H 'Content-Type: application/json' \\
    -X POST <their-node-url>/internal/validators/vote -d '{"candidate_id":"$NODE_ID","action":"ADD"}'

Check progress with: PEERS=... NODE_ID=$NODE_ID $0 status
EOF
else
  say "done: $NODE_ID is a validator and will propose and vote in its turn"
fi
