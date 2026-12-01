#!/usr/bin/env bash
set -euo pipefail

if [ "$#" -lt 2 ]; then
  echo "Usage: $0 <node_db: node1|node2|node3> <height> [old_value] [new_value]" >&2
  exit 1
fi

NODE_DB="$1"
HEIGHT="$2"
OLD_VAL="${3:-}"
NEW_VAL="${4:-}"

case "${NODE_DB}" in
  node1|node2|node3) ;;
  *)
    echo "Invalid node database '${NODE_DB}': must be node1, node2, or node3" >&2
    exit 1
    ;;
esac

if ! [[ "${HEIGHT}" =~ ^[0-9]+$ ]]; then
  echo "Invalid height '${HEIGHT}': must be a non-negative integer" >&2
  exit 1
fi

if [ -z "${OLD_VAL}" ] || [ -z "${NEW_VAL}" ]; then
  if [ "${HEIGHT}" -eq 0 ]; then
    OLD_VAL='"proposer":"genesis"'
    NEW_VAL='"proposer":"tamperd"'
  else
    OLD_VAL='"proposer":"node1"'
    NEW_VAL='"proposer":"evil1"'
  fi
fi

# Escape single quotes for SQL literal safety
SQL_OLD="${OLD_VAL//\'/\'\'}"
SQL_NEW="${NEW_VAL//\'/\'\'}"

echo "Tampering blocks table on ${NODE_DB} at height ${HEIGHT} (bypassing append-only trigger)..."
docker compose exec -T postgres psql -U chain -d "${NODE_DB}" -v ON_ERROR_STOP=1 <<SQL
ALTER TABLE blocks DISABLE TRIGGER blocks_append_only;
UPDATE blocks
   SET raw = convert_to(replace(convert_from(raw, 'UTF8'), '${SQL_OLD}', '${SQL_NEW}'), 'UTF8')
 WHERE height = ${HEIGHT};
ALTER TABLE blocks ENABLE TRIGGER blocks_append_only;
SQL
echo "Tamper complete on ${NODE_DB} height ${HEIGHT}. Trigger re-enabled."
