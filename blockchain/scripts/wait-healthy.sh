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

echo "Waiting for all 3 validator nodes to report online..."
while [ "$SECONDS" -lt "$deadline" ]; do
  online_count=$(curl -sf "${API_URL}/api/v1/explorer/nodes" | python3 -c '
import sys, json
data = json.load(sys.stdin).get("data", [])
print(sum(1 for n in data if n.get("online")))
' 2>/dev/null || echo 0)
  if [ "${online_count}" -ge 3 ]; then
    echo "  [OK] All ${online_count} validator nodes are online"
    exit 0
  fi
  sleep 1
done

echo "  [FAIL] Timed out waiting for 3 online validator nodes" >&2
exit 1
