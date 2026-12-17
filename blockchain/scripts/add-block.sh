#!/usr/bin/env bash
set -euo pipefail

API_URL="${API_URL:-http://localhost:8080}"
ADMIN_USER="${ADMIN_USER:-admin}"
ADMIN_PASS="${ADMIN_PASS:-admin123}"
AUDITOR_USER="${AUDITOR_USER:-auditor}"
AUDITOR_PASS="${AUDITOR_PASS:-auditor123}"

COUNT=1
MODE="project"
TX_PER_BLOCK=3
DELAY_SECS=0

usage() {
  cat <<'EOF'
Usage: scripts/add-block.sh [COUNT] [OPTIONS]

Menambahkan block baru ke blockchain untuk keperluan uji coba & visualisasi Explorer.

Arguments:
  COUNT                 Jumlah block/iterasi yang ingin ditambahkan (default: 1)

Options:
  -n, --count N         Jumlah block/iterasi (sama dengan positional COUNT)
  -m, --mode MODE       Mode transaksi:
                          project  Buat proyek baru per block (default, ACCEPTED)
                          mixed    Rotasi tipe tx (create, progress, reject, freeze, unfreeze)
                          reject   Buat tx pencairan yang ditolak smart contract (REJECTED)
                          burst    Kirim beberapa tx sekaligus agar masuk dalam 1 block
  -b, --tx-per-block K  Jumlah tx per burst pada mode 'burst' (default: 3)
  -d, --delay SECS      Jeda detik antar block/iterasi (default: 0)
  -u, --url API_URL     Override base URL API (default: http://localhost:8080)
  -h, --help            Tampilkan bantuan ini

Environment overrides:
  API_URL, ADMIN_USER, ADMIN_PASS, AUDITOR_USER, AUDITOR_PASS

Examples:
  ./scripts/add-block.sh
  ./scripts/add-block.sh 5 -d 2
  ./scripts/add-block.sh -n 6 -m mixed -d 1
  ./scripts/add-block.sh -n 2 -m burst -b 4
  ./scripts/add-block.sh -n 2 -m reject
EOF
}

is_pos_int() {
  [[ "${1:-}" =~ ^[1-9][0-9]*$ ]]
}

is_nonneg_num() {
  [[ "${1:-}" =~ ^[0-9]+([.][0-9]+)?$ ]]
}

COUNT_SET=0
while [ "$#" -gt 0 ]; do
  case "$1" in
    -h|--help)
      usage
      exit 0
      ;;
    -n|--count)
      [ "$#" -ge 2 ] || { echo "ERROR: $1 butuh argumen angka" >&2; exit 1; }
      COUNT="$2"
      COUNT_SET=1
      shift 2
      ;;
    -m|--mode)
      [ "$#" -ge 2 ] || { echo "ERROR: $1 butuh argumen mode" >&2; exit 1; }
      MODE="$2"
      shift 2
      ;;
    -b|--tx-per-block)
      [ "$#" -ge 2 ] || { echo "ERROR: $1 butuh argumen angka" >&2; exit 1; }
      TX_PER_BLOCK="$2"
      shift 2
      ;;
    -d|--delay)
      [ "$#" -ge 2 ] || { echo "ERROR: $1 butuh argumen angka" >&2; exit 1; }
      DELAY_SECS="$2"
      shift 2
      ;;
    -u|--url)
      [ "$#" -ge 2 ] || { echo "ERROR: $1 butuh argumen URL" >&2; exit 1; }
      API_URL="$2"
      shift 2
      ;;
    -*)
      echo "ERROR: Opsi tidak dikenal: $1" >&2
      usage >&2
      exit 1
      ;;
    *)
      if [ "$COUNT_SET" -eq 0 ]; then
        COUNT="$1"
        COUNT_SET=1
        shift
      else
        echo "ERROR: Argumen berlebih: $1" >&2
        usage >&2
        exit 1
      fi
      ;;
  esac
done

API_URL="${API_URL%/}"

if ! is_pos_int "$COUNT"; then
  echo "ERROR: COUNT harus integer positif (>= 1), dapat: '$COUNT'" >&2
  exit 1
fi
if ! is_pos_int "$TX_PER_BLOCK"; then
  echo "ERROR: --tx-per-block harus integer positif (>= 1), dapat: '$TX_PER_BLOCK'" >&2
  exit 1
fi
if ! is_nonneg_num "$DELAY_SECS"; then
  echo "ERROR: --delay harus angka >= 0, dapat: '$DELAY_SECS'" >&2
  exit 1
fi
case "$MODE" in
  project|mixed|reject|burst) ;;
  *)
    echo "ERROR: Mode tidak valid '$MODE' (pilih: project, mixed, reject, burst)" >&2
    exit 1
    ;;
esac

for cmd in curl jq; do
  if ! command -v "$cmd" >/dev/null 2>&1; then
    echo "ERROR: '$cmd' wajib terpasang" >&2
    exit 1
  fi
done

login_user() {
  local user="$1"
  local pass="$2"
  local resp
  resp=$(curl -sS -X POST "${API_URL}/api/v1/auth/login" \
    -H 'Content-Type: application/json' \
    -d "{\"username\":\"${user}\",\"password\":\"${pass}\"}")
  local token
  token=$(printf '%s' "$resp" | jq -r '.data.token // empty')
  if [ -z "$token" ]; then
    echo "ERROR: Login gagal untuk user '${user}': $resp" >&2
    exit 1
  fi
  printf '%s' "$token"
}

get_head_height() {
  curl -sf "${API_URL}/api/v1/explorer/blocks?limit=1&offset=0" | jq -r '.data.items[0].height // 0'
}

make_project_json() {
  local code="$1"
  local name="$2"
  cat <<EOF
{
  "code": "${code}",
  "name": "${name}",
  "agency": "Dinas PUPR Uji Coba",
  "location": "Kecamatan Contoh",
  "fiscal_year": 2026,
  "budget_ceiling": 1000000000,
  "contractor": {
    "name": "CV Uji Konstruksi",
    "bank_code": "002",
    "account_number": "1234567000",
    "account_name": "CV UJI KONSTRUKSI"
  },
  "milestones": [
    {
      "milestone_id": "M1",
      "seq": 1,
      "name": "Tahap Persiapan & Pondasi",
      "amount": 500000000,
      "required_progress": 50
    },
    {
      "milestone_id": "M2",
      "seq": 2,
      "name": "Tahap Penyelesaian",
      "amount": 500000000,
      "required_progress": 100
    }
  ]
}
EOF
}

submit_project() {
  local wait_flag="$1"
  local code="$2"
  local name="$3"
  local payload
  payload=$(make_project_json "$code" "$name")
  curl -sf -X POST "${API_URL}/api/v1/projects?wait=${wait_flag}" \
    -H "Authorization: Bearer ${ADMIN_TOKEN}" \
    -H 'Content-Type: application/json' \
    -d "$payload"
}

wait_tx_committed() {
  local tx_hash="$1"
  local max_tries=60
  local n=0
  while [ "$n" -lt "$max_tries" ]; do
    local resp st
    resp=$(curl -sf "${API_URL}/api/v1/explorer/tx/${tx_hash}")
    st=$(printf '%s' "$resp" | jq -r '.data.status // empty')
    if [ "$st" = "COMMITTED" ]; then
      printf '%s' "$resp"
      return 0
    fi
    sleep 0.25
    n=$((n + 1))
  done
  echo "ERROR: Timeout menunggu tx ${tx_hash} committed" >&2
  return 1
}

SUBMITTED_COUNT=0

print_tx_line() {
  local label="$1"
  local data_json="$2"
  local height status tx_hash reasons
  height=$(printf '%s' "$data_json" | jq -r '.data.block_height // "?"')
  status=$(printf '%s' "$data_json" | jq -r '.data.status // "?"')
  tx_hash=$(printf '%s' "$data_json" | jq -r '.data.tx_hash // "?"')
  reasons=$(printf '%s' "$data_json" | jq -r '(.data.reasons // []) | join(",")')
  if [ "$status" = "SUBMITTED" ]; then
    SUBMITTED_COUNT=$((SUBMITTED_COUNT + 1))
  fi
  if [ -n "$reasons" ]; then
    echo "  Block #${height} | ${label} | ${status} [${reasons}] | tx=${tx_hash:0:12}..."
  else
    echo "  Block #${height} | ${label} | ${status} | tx=${tx_hash:0:12}..."
  fi
}

echo "▶ Mengecek API di ${API_URL}..."
if ! curl -sf "${API_URL}/readyz" >/dev/null; then
  echo "ERROR: API di ${API_URL}/readyz belum siap. Pastikan stack berjalan (docker compose up -d)." >&2
  exit 1
fi

START_HEIGHT=$(get_head_height)
echo "▶ Height awal: #${START_HEIGHT} | Mode: ${MODE} | Target iterasi: ${COUNT}"

ADMIN_TOKEN=$(login_user "$ADMIN_USER" "$ADMIN_PASS")
AUDITOR_TOKEN=""
if [ "$MODE" = "mixed" ]; then
  AUDITOR_TOKEN=$(login_user "$AUDITOR_USER" "$AUDITOR_PASS")
fi

RUN_TAG="$(date +%s)-$$"

ensure_test_project() {
  local existing
  existing=$(curl -sf "${API_URL}/api/v1/projects?limit=1&offset=0" | jq -r '.data.items[0] | select(. != null and .frozen == false) | .project_id // empty')
  if [ -n "$existing" ]; then
    printf '%s' "$existing"
    return 0
  fi
  local resp pid
  resp=$(submit_project "true" "PRJ-BASE-${RUN_TAG}" "Proyek Uji Coba Blockchain")
  pid=$(printf '%s' "$resp" | jq -r '.data.project_id')
  print_tx_line "PROJECT_CREATED (setup)" "$resp" >&2
  printf '%s' "$pid"
}

ACTIVE_PRJ=""
PROGRESS_VAL=10
if [ "$MODE" = "reject" ]; then
  ACTIVE_PRJ=$(ensure_test_project)
fi

for i in $(seq 1 "$COUNT"); do
  case "$MODE" in
    project)
      RESP=$(submit_project "true" "PRJ-TST-${RUN_TAG}-${i}" "Proyek Uji Coba #${i} (${RUN_TAG})")
      print_tx_line "PROJECT_CREATED" "$RESP"
      ;;

    reject)
      RESP=$(curl -sf -X POST "${API_URL}/api/v1/projects/${ACTIVE_PRJ}/disbursements?wait=true" \
        -H "Authorization: Bearer ${ADMIN_TOKEN}" \
        -H "Idempotency-Key: test-reject-${RUN_TAG}-${i}" \
        -H 'Content-Type: application/json' \
        -d "{
          \"milestone_id\": \"M1\",
          \"amount\": 500000000,
          \"invoice_number\": \"INV/REJ/${RUN_TAG}/${i}\",
          \"beneficiary\": {
            \"bank_code\": \"002\",
            \"account_number\": \"1234567000\",
            \"account_name\": \"CV UJI KONSTRUKSI\"
          },
          \"document_hashes\": []
        }")
      print_tx_line "DISBURSEMENT_REQUESTED" "$RESP"
      ;;

    mixed)
      if [ -z "$ACTIVE_PRJ" ]; then
        RESP=$(submit_project "true" "PRJ-MIX-${RUN_TAG}-${i}" "Proyek Uji Mixed #${i}")
        ACTIVE_PRJ=$(printf '%s' "$RESP" | jq -r '.data.project_id')
        print_tx_line "PROJECT_CREATED" "$RESP"
      else
        STEP_IDX=$(( (i - 2) % 5 ))
        case "$STEP_IDX" in
          0)
            RESP=$(curl -sf -X POST "${API_URL}/api/v1/projects/${ACTIVE_PRJ}/milestones/M1/progress?wait=true" \
              -H "Authorization: Bearer ${ADMIN_TOKEN}" \
              -H 'Content-Type: application/json' \
              -d "{\"progress\": ${PROGRESS_VAL}, \"note\": \"Update uji coba #${i}\", \"evidence_hashes\": []}")
            print_tx_line "MILESTONE_PROGRESS_UPDATED" "$RESP"
            if [ "$PROGRESS_VAL" -lt 100 ]; then
              PROGRESS_VAL=$((PROGRESS_VAL + 10))
            fi
            ;;
          1)
            RESP=$(curl -sf -X POST "${API_URL}/api/v1/projects/${ACTIVE_PRJ}/disbursements?wait=true" \
              -H "Authorization: Bearer ${ADMIN_TOKEN}" \
              -H "Idempotency-Key: test-mixed-rej-${RUN_TAG}-${i}" \
              -H 'Content-Type: application/json' \
              -d "{
                \"milestone_id\": \"M1\",
                \"amount\": 500000000,
                \"invoice_number\": \"INV/MIX/${RUN_TAG}/${i}\",
                \"beneficiary\": {
                  \"bank_code\": \"002\",
                  \"account_number\": \"1234567000\",
                  \"account_name\": \"CV UJI KONSTRUKSI\"
                },
                \"document_hashes\": []
              }")
            print_tx_line "DISBURSEMENT_REQUESTED" "$RESP"
            ;;
          2)
            RESP=$(curl -sf -X POST "${API_URL}/api/v1/projects/${ACTIVE_PRJ}/freeze?wait=true" \
              -H "Authorization: Bearer ${AUDITOR_TOKEN}" \
              -H 'Content-Type: application/json' \
              -d "{\"reason\": \"Pembekuan uji coba iterasi #${i}\"}")
            print_tx_line "PROJECT_FROZEN" "$RESP"
            ;;
          3)
            RESP=$(curl -sf -X POST "${API_URL}/api/v1/projects/${ACTIVE_PRJ}/unfreeze?wait=true" \
              -H "Authorization: Bearer ${AUDITOR_TOKEN}" \
              -H 'Content-Type: application/json' \
              -d "{\"reason\": \"Pembukaan freeze uji coba iterasi #${i}\"}")
            print_tx_line "PROJECT_UNFROZEN" "$RESP"
            ;;
          4)
            RESP=$(submit_project "true" "PRJ-MIX-${RUN_TAG}-${i}" "Proyek Uji Mixed #${i}")
            ACTIVE_PRJ=$(printf '%s' "$RESP" | jq -r '.data.project_id')
            PROGRESS_VAL=10
            print_tx_line "PROJECT_CREATED" "$RESP"
            ;;
        esac
      fi
      ;;

    burst)
      LAST_HASH=""
      for j in $(seq 1 "$TX_PER_BLOCK"); do
        RESP=$(submit_project "false" "PRJ-BST-${RUN_TAG}-${i}-${j}" "Proyek Burst #${i}.${j}")
        LAST_HASH=$(printf '%s' "$RESP" | jq -r '.data.tx_hash')
      done
      TX_INFO=$(wait_tx_committed "$LAST_HASH")
      BLK_H=$(printf '%s' "$TX_INFO" | jq -r '.data.block_height')
      TX_CNT=$(curl -sf "${API_URL}/api/v1/explorer/blocks/${BLK_H}" | jq -r '.data.transactions | length')
      echo "  Block #${BLK_H} | BURST (${TX_CNT} tx di block) | last_tx=${LAST_HASH:0:12}..."
      ;;
  esac

  if [ "$i" -lt "$COUNT" ] && [ "$DELAY_SECS" != "0" ]; then
    sleep "$DELAY_SECS"
  fi
done

END_HEIGHT=$(get_head_height)
ADDED=$((END_HEIGHT - START_HEIGHT))
if [ "$SUBMITTED_COUNT" -gt 0 ]; then
  echo "⚠️  ${SUBMITTED_COUNT} transaksi masih berstatus SUBMITTED (belum ter-commit; height #${START_HEIGHT} -> #${END_HEIGHT}, +${ADDED} block)." >&2
  echo "   Pastikan minimal kuorum validator online & saling terhubung (jalankan dnsseed di host jika memakai common.env)." >&2
  exit 1
fi
echo "✅ Selesai: height #${START_HEIGHT} -> #${END_HEIGHT} (+${ADDED} block)."
