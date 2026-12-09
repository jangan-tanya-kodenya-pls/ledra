#!/usr/bin/env bash
set -euo pipefail

API_URL="${API_URL:-http://localhost:8080}"
MOCKBANK_URL="${MOCKBANK_URL:-http://localhost:8090}"
TIMEOUT_SECS="${WAIT_TIMEOUT_SECS:-90}"

deadline=$((SECONDS + TIMEOUT_SECS))

wait_url() {
  local name="$1"
  local url="$2"
  echo "Waiting for ${name} (${url})..."
  while [ "$SECONDS" -lt "$deadline" ]; do
    if curl -sf "${url}" >/dev/null 2>&1; then
      echo "  [OK] ${name} is healthy"
      return 0
    fi
    sleep 1
  done
  echo "  [FAIL] Timed out waiting for ${name} (${url})" >&2
  return 1
}

wait_url "mockbank" "${MOCKBANK_URL}/healthz"
wait_url "api readiness" "${API_URL}/readyz"

# The validator set is dynamic, so wait for a quorum (majority) of nodes instead of a fixed 3.
# Override with MIN_ONLINE_NODES, e.g. to run the demo while a node is deliberately down.
# Note: /explorer/nodes only lists the nodes in the API's NODE_URLS, so a validator outside that
# list does not count as online here.
quorum=$(curl -sf "${API_URL}/api/v1/explorer/validators" | python3 -c '
import sys, json
print(json.load(sys.stdin)["data"]["quorum"])
' 2>/dev/null || echo 2)
need="${MIN_ONLINE_NODES:-${quorum}}"

echo "Waiting for ${need} validator node(s) to report online..."
while [ "$SECONDS" -lt "$deadline" ]; do
  online_count=$(curl -sf "${API_URL}/api/v1/explorer/nodes" | python3 -c '
import sys, json
data = json.load(sys.stdin).get("data", [])
print(sum(1 for n in data if n.get("online")))
' 2>/dev/null || echo 0)
  if [ "${online_count}" -ge "${need}" ]; then
    echo "  [OK] ${online_count} validator node(s) online (need ${need})"
    exit 0
  fi
  sleep 1
done

echo "  [FAIL] Timed out waiting for ${need} online validator node(s)" >&2
exit 1
