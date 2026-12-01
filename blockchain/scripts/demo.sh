#!/usr/bin/env bash
set -euo pipefail

API_URL="${API_URL:-http://localhost:8080}"
MOCKBANK_URL="${MOCKBANK_URL:-http://localhost:8090}"
FIXTURES_DIR="$(cd "$(dirname "$0")/fixtures" && pwd)"

if ! command -v jq >/dev/null 2>&1; then
  echo "ERROR: jq is required for demo.sh" >&2
  exit 1
fi

step() {
  echo
  echo "========================================================================"
  echo "▶ $1"
  echo "========================================================================"
}

wait_payment_status() {
  local pay_id="$1"
  local want="$2"
  local max_sec="${3:-25}"
  local i=0
  while [ "$i" -lt "$max_sec" ]; do
    local st
    st=$(curl -sf "${API_URL}/api/v1/payments/${pay_id}" | jq -r '.data.status')
    if [ "$st" = "$want" ]; then
      echo "  Payment ${pay_id:0:12}... reached status: ${st}"
      return 0
    fi
    sleep 1
    i=$((i + 1))
  done
  echo "  ERROR: Payment ${pay_id} did not reach ${want} within ${max_sec}s" >&2
  curl -s "${API_URL}/api/v1/payments/${pay_id}" | jq .
  return 1
}

step "0. Verifikasi seluruh service healthy"
"$(dirname "$0")/wait-healthy.sh"
curl -sf -X POST "${MOCKBANK_URL}/v1/_debug/reset" >/dev/null

step "1. Login sebagai ADMIN dan AUDITOR"
ADMIN_TOKEN=$(curl -sf -X POST "${API_URL}/api/v1/auth/login" \
  -H 'Content-Type: application/json' \
  -d '{"username":"admin","password":"admin123"}' | jq -r '.data.token')
AUDITOR_TOKEN=$(curl -sf -X POST "${API_URL}/api/v1/auth/login" \
  -H 'Content-Type: application/json' \
  -d '{"username":"auditor","password":"auditor123"}' | jq -r '.data.token')
echo "  Admin & Auditor berhasil login (JWT HS256)."

step "2. Buat proyek PRJ-001 (Pembangunan Jembatan Desa Sukamaju - Pagu Rp1,5 M)"
PRJ1_ID=$(curl -sf -X POST "${API_URL}/api/v1/projects?wait=true" \
  -H "Authorization: Bearer ${ADMIN_TOKEN}" \
  -H 'Content-Type: application/json' \
  -d '{
    "code": "PRJ-001",
    "name": "Pembangunan Jembatan Desa Sukamaju",
    "agency": "Dinas PUPR Kabupaten Contoh",
    "location": "Desa Sukamaju",
    "fiscal_year": 2026,
    "budget_ceiling": 1500000000,
    "contractor": {"name": "CV Maju Jaya", "bank_code": "002", "account_number": "1234567000", "account_name": "CV MAJU JAYA"},
    "milestones": [
      {"milestone_id": "M1", "seq": 1, "name": "Pondasi", "amount": 450000000, "required_progress": 30},
      {"milestone_id": "M2", "seq": 2, "name": "Struktur", "amount": 600000000, "required_progress": 70},
      {"milestone_id": "M3", "seq": 3, "name": "Finishing & serah terima", "amount": 450000000, "required_progress": 100}
    ]
  }' | jq -r '.data.project_id')
echo "  PRJ-001 created on-chain: ${PRJ1_ID}"

step "3. Upload 3 dokumen syarat Termin M1 (INVOICE, PROGRESS_REPORT, PROGRESS_PHOTO) & verifikasi hash"
INV_SHA=$(curl -sf -X POST "${API_URL}/api/v1/projects/${PRJ1_ID}/documents?wait=true" \
  -H "Authorization: Bearer ${ADMIN_TOKEN}" \
  -F "milestone_id=M1" -F "doc_type=INVOICE" -F "file=@${FIXTURES_DIR}/invoice.pdf" | jq -r '.data.sha256')
REP_SHA=$(curl -sf -X POST "${API_URL}/api/v1/projects/${PRJ1_ID}/documents?wait=true" \
  -H "Authorization: Bearer ${ADMIN_TOKEN}" \
  -F "milestone_id=M1" -F "doc_type=PROGRESS_REPORT" -F "file=@${FIXTURES_DIR}/progress_report.pdf" | jq -r '.data.sha256')
PHO_SHA=$(curl -sf -X POST "${API_URL}/api/v1/projects/${PRJ1_ID}/documents?wait=true" \
  -H "Authorization: Bearer ${ADMIN_TOKEN}" \
  -F "milestone_id=M1" -F "doc_type=PROGRESS_PHOTO" -F "file=@${FIXTURES_DIR}/progress_photo.png" | jq -r '.data.sha256')
echo "  INVOICE SHA-256        : ${INV_SHA}"
echo "  PROGRESS_REPORT SHA-256: ${REP_SHA}"
echo "  PROGRESS_PHOTO SHA-256 : ${PHO_SHA}"

echo "  Verifikasi publik dokumen asli:"
curl -sf -X POST "${API_URL}/api/v1/documents/verify" -F "file=@${FIXTURES_DIR}/invoice.pdf" | jq '.data'

step "4. Uji Smart Contract menolak pencairan saat progress belum cukup (0% < 30%)"
curl -sf -X POST "${API_URL}/api/v1/projects/${PRJ1_ID}/disbursements?wait=true" \
  -H "Authorization: Bearer ${ADMIN_TOKEN}" \
  -H "Idempotency-Key: demo-reject-early-$(date +%s)" \
  -H 'Content-Type: application/json' \
  -d "{
    \"milestone_id\": \"M1\",
    \"amount\": 450000000,
    \"invoice_number\": \"INV/DEMO/EARLY\",
    \"beneficiary\": {\"bank_code\": \"002\", \"account_number\": \"1234567000\", \"account_name\": \"CV MAJU JAYA\"},
    \"document_hashes\": [\"${INV_SHA}\", \"${REP_SHA}\", \"${PHO_SHA}\"]
  }" | jq '.data'

step "5. Update progress M1 -> 30% dan ajukan pencairan sah Rp450 jt (Happy Path)"
curl -sf -X POST "${API_URL}/api/v1/projects/${PRJ1_ID}/milestones/M1/progress?wait=true" \
  -H "Authorization: Bearer ${ADMIN_TOKEN}" \
  -H 'Content-Type: application/json' \
  -d '{"progress": 30, "note": "Pondasi jembatan selesai 30%", "evidence_hashes": []}' | jq '.data'

PAY1_ID=$(curl -sf -X POST "${API_URL}/api/v1/projects/${PRJ1_ID}/disbursements?wait=true" \
  -H "Authorization: Bearer ${ADMIN_TOKEN}" \
  -H "Idempotency-Key: demo-m1-ok-$(date +%s)" \
  -H 'Content-Type: application/json' \
  -d "{
    \"milestone_id\": \"M1\",
    \"amount\": 450000000,
    \"invoice_number\": \"INV/2026/001\",
    \"beneficiary\": {\"bank_code\": \"002\", \"account_number\": \"1234567000\", \"account_name\": \"CV MAJU JAYA\"},
    \"document_hashes\": [\"${INV_SHA}\", \"${REP_SHA}\", \"${PHO_SHA}\"]
  }" | jq -r '.data.payment_id')
echo "  Pencairan disetujui smart contract (PAYMENT_AUTHORIZED): ${PAY1_ID}"
wait_payment_status "${PAY1_ID}" "PAID" 15
curl -sf "${API_URL}/api/v1/payments/${PAY1_ID}" | jq '.data | {payment_id, status, bank_reference, amount, beneficiary}'

step "6. Uji anti-duplikasi pencairan M1 dengan invoice sama"
curl -sf -X POST "${API_URL}/api/v1/projects/${PRJ1_ID}/disbursements?wait=true" \
  -H "Authorization: Bearer ${ADMIN_TOKEN}" \
  -H "Idempotency-Key: demo-dup-$(date +%s)" \
  -H 'Content-Type: application/json' \
  -d "{
    \"milestone_id\": \"M1\",
    \"amount\": 450000000,
    \"invoice_number\": \"INV/2026/001\",
    \"beneficiary\": {\"bank_code\": \"002\", \"account_number\": \"1234567000\", \"account_name\": \"CV MAJU JAYA\"},
    \"document_hashes\": [\"${INV_SHA}\", \"${REP_SHA}\", \"${PHO_SHA}\"]
  }" | jq '.data'

step "7. Auditor membekukan proyek (Freeze) -> pencairan ditolak; lalu Unfreeze"
curl -sf -X POST "${API_URL}/api/v1/projects/${PRJ1_ID}/freeze?wait=true" \
  -H "Authorization: Bearer ${AUDITOR_TOKEN}" \
  -H 'Content-Type: application/json' \
  -d '{"reason": "Audit investigatif sementara"}' | jq '.data'

curl -sf -X POST "${API_URL}/api/v1/projects/${PRJ1_ID}/disbursements?wait=true" \
  -H "Authorization: Bearer ${ADMIN_TOKEN}" \
  -H "Idempotency-Key: demo-frozen-$(date +%s)" \
  -H 'Content-Type: application/json' \
  -d "{
    \"milestone_id\": \"M2\",
    \"amount\": 600000000,
    \"invoice_number\": \"INV/2026/002\",
    \"beneficiary\": {\"bank_code\": \"002\", \"account_number\": \"1234567000\", \"account_name\": \"CV MAJU JAYA\"},
    \"document_hashes\": []
  }" | jq '.data'

curl -sf -X POST "${API_URL}/api/v1/projects/${PRJ1_ID}/unfreeze?wait=true" \
  -H "Authorization: Bearer ${AUDITOR_TOKEN}" \
  -H 'Content-Type: application/json' \
  -d '{"reason": "Audit selesai, proyek dilanjutkan"}' | jq '.data'

step "8. Skenario Bank FAILED (PRJ-002 rekening ...111 -> Committed kembali 0)"
PRJ2_ID=$(curl -sf -X POST "${API_URL}/api/v1/projects?wait=true" \
  -H "Authorization: Bearer ${ADMIN_TOKEN}" \
  -H 'Content-Type: application/json' \
  -d '{
    "code": "PRJ-002",
    "name": "Rehabilitasi Puskesmas Kecamatan",
    "agency": "Dinas Kesehatan",
    "location": "Kecamatan Contoh",
    "fiscal_year": 2026,
    "budget_ceiling": 800000000,
    "contractor": {"name": "PT Medika Karya", "bank_code": "008", "account_number": "9876543111", "account_name": "PT MEDIKA KARYA"},
    "milestones": [
      {"milestone_id": "M1", "seq": 1, "name": "Tahap 1", "amount": 400000000, "required_progress": 50},
      {"milestone_id": "M2", "seq": 2, "name": "Tahap 2", "amount": 400000000, "required_progress": 100}
    ]
  }' | jq -r '.data.project_id')
curl -sf -X POST "${API_URL}/api/v1/projects/${PRJ2_ID}/milestones/M1/progress?wait=true" \
  -H "Authorization: Bearer ${ADMIN_TOKEN}" -H 'Content-Type: application/json' \
  -d '{"progress": 50, "note": "Tahap 1 50%", "evidence_hashes": []}' >/dev/null
P2_INV=$(curl -sf -X POST "${API_URL}/api/v1/projects/${PRJ2_ID}/documents?wait=true" \
  -H "Authorization: Bearer ${ADMIN_TOKEN}" -F "milestone_id=M1" -F "doc_type=INVOICE" -F "file=@${FIXTURES_DIR}/invoice.pdf" | jq -r '.data.sha256')
P2_REP=$(curl -sf -X POST "${API_URL}/api/v1/projects/${PRJ2_ID}/documents?wait=true" \
  -H "Authorization: Bearer ${ADMIN_TOKEN}" -F "milestone_id=M1" -F "doc_type=PROGRESS_REPORT" -F "file=@${FIXTURES_DIR}/progress_report.pdf" | jq -r '.data.sha256')
P2_PHO=$(curl -sf -X POST "${API_URL}/api/v1/projects/${PRJ2_ID}/documents?wait=true" \
  -H "Authorization: Bearer ${ADMIN_TOKEN}" -F "milestone_id=M1" -F "doc_type=PROGRESS_PHOTO" -F "file=@${FIXTURES_DIR}/progress_photo.png" | jq -r '.data.sha256')
PAY2_ID=$(curl -sf -X POST "${API_URL}/api/v1/projects/${PRJ2_ID}/disbursements?wait=true" \
  -H "Authorization: Bearer ${ADMIN_TOKEN}" -H "Idempotency-Key: demo-p2-$(date +%s)" -H 'Content-Type: application/json' \
  -d "{\"milestone_id\":\"M1\",\"amount\":400000000,\"invoice_number\":\"INV/P2/001\",\"beneficiary\":{\"bank_code\":\"008\",\"account_number\":\"9876543111\",\"account_name\":\"PT MEDIKA KARYA\"},\"document_hashes\":[\"${P2_INV}\",\"${P2_REP}\",\"${P2_PHO}\"]}" | jq -r '.data.payment_id')
wait_payment_status "${PAY2_ID}" "FAILED" 15
curl -sf "${API_URL}/api/v1/projects/${PRJ2_ID}" | jq '.data | {code, budget_ceiling, committed, paid}'

step "9. Laporan Warga + QR Code + Ringkasan Publik (tanpa PII & rekening dimasking)"
curl -sf -X POST "${API_URL}/api/v1/reports?wait=true" \
  -F "project_id=${PRJ1_ID}" \
  -F "category=QUALITY" \
  -F "description=Pemasangan beton pondasi terlihat rapi dan sesuai jadwal" \
  -F "contact=081234567890" \
  -F "photo=@${FIXTURES_DIR}/progress_photo.png" | jq '.data'
QR_BYTES=$(curl -sf "${API_URL}/api/v1/projects/${PRJ1_ID}/qr.png" | wc -c | tr -d ' ')
echo "  QR Code PNG size: ${QR_BYTES} bytes"
curl -sf "${API_URL}/api/v1/public/projects/${PRJ1_ID}" | jq '.data | {project: {code: .project.code, committed: .project.committed, paid: .project.paid, contractor_account: .project.contractor.account_number}, total_reports}'

step "10. Explorer Nodes, Verifikasi Integritas Chain, dan Audit Rejections"
curl -sf "${API_URL}/api/v1/explorer/nodes" | jq '.data'
curl -sf "${API_URL}/api/v1/explorer/verify?node=node1" | jq '.data'
curl -sf "${API_URL}/api/v1/audit/rejections?project_id=${PRJ1_ID}" \
  -H "Authorization: Bearer ${AUDITOR_TOKEN}" | jq '.data | length as $n | {rejections_recorded_on_chain: $n}'

echo
echo "✅ Demo selesai tanpa error!"
