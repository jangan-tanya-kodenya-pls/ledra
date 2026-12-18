#!/usr/bin/env bash
# Generate random production keys, genesis.json, and hardened env files in deployments/prod/.
set -euo pipefail
cd "$(dirname "$0")/.."

OUT_DIR="deployments/prod"
API_DOMAIN="localhost"
CERTBOT_EMAIL=""
NGINX_HTTP_PORT="80"
NGINX_HTTPS_PORT="443"
CORS_ORIGINS=""
DNS_RESOLVER="host.docker.internal:15353"
CHAIN_ID="golang-blockchain-prod"
FORCE=0

usage() {
  cat <<'EOF'
Usage: scripts/init-prod.sh [OPTIONS]

Menyiapkan file konfigurasi produksi dengan kunci Ed25519 dan secret acak
(tidak pernah menimpa genesis.json yang sudah ada kecuali dengan --force).

Options:
  --out DIR             Direktori output (default: deployments/prod)
  --domain DOMAIN       Domain/host publik API (contoh: api.example.com, default: localhost)
  --email EMAIL         Email untuk pendaftaran sertifikat Let's Encrypt Certbot
  --http-port PORT      Port HTTP host untuk Nginx (default: 80)
  --https-port PORT     Port HTTPS host untuk Nginx (default: 443)
  --cors ORIGINS        CORS_ALLOWED_ORIGINS dipisah koma (contoh: https://app.example.com)
  --dns-resolver ADDR   DNS_RESOLVER untuk discovery node (default: host.docker.internal:15353)
  --chain-id ID         Chain ID untuk genesis baru (default: golang-blockchain-prod)
  --force               Timpa file produksi & genesis.json yang sudah ada
  -h, --help            Tampilkan bantuan ini

Example:
  ./scripts/init-prod.sh \
    --domain api.anggaran.go.id \
    --email ops@anggaran.go.id \
    --cors https://anggaran.go.id \
    --dns-resolver 10.0.1.10:15353
EOF
}

while [ "$#" -gt 0 ]; do
  case "$1" in
    -h|--help)
      usage
      exit 0
      ;;
    --out)
      [ "$#" -ge 2 ] || { echo "ERROR: --out butuh nilai" >&2; exit 1; }
      OUT_DIR="$2"
      shift 2
      ;;
    --domain)
      [ "$#" -ge 2 ] || { echo "ERROR: --domain butuh nilai" >&2; exit 1; }
      API_DOMAIN="$2"
      shift 2
      ;;
    --email)
      [ "$#" -ge 2 ] || { echo "ERROR: --email butuh nilai" >&2; exit 1; }
      CERTBOT_EMAIL="$2"
      shift 2
      ;;
    --http-port)
      [ "$#" -ge 2 ] || { echo "ERROR: --http-port butuh nilai" >&2; exit 1; }
      NGINX_HTTP_PORT="$2"
      shift 2
      ;;
    --https-port)
      [ "$#" -ge 2 ] || { echo "ERROR: --https-port butuh nilai" >&2; exit 1; }
      NGINX_HTTPS_PORT="$2"
      shift 2
      ;;
    --cors)
      [ "$#" -ge 2 ] || { echo "ERROR: --cors butuh nilai" >&2; exit 1; }
      CORS_ORIGINS="$2"
      shift 2
      ;;
    --dns-resolver)
      [ "$#" -ge 2 ] || { echo "ERROR: --dns-resolver butuh nilai" >&2; exit 1; }
      DNS_RESOLVER="$2"
      shift 2
      ;;
    --chain-id)
      [ "$#" -ge 2 ] || { echo "ERROR: --chain-id butuh nilai" >&2; exit 1; }
      CHAIN_ID="$2"
      shift 2
      ;;
    --force)
      FORCE=1
      shift
      ;;
    *)
      echo "ERROR: Opsi tidak dikenal: $1" >&2
      usage >&2
      exit 1
      ;;
  esac
done

for cmd in go openssl sed grep; do
  if ! command -v "$cmd" >/dev/null 2>&1; then
    echo "ERROR: '$cmd' wajib terpasang" >&2
    exit 1
  fi
done

if [ -f "${OUT_DIR}/genesis.json" ] && [ "$FORCE" -ne 1 ]; then
  echo "ERROR: ${OUT_DIR}/genesis.json sudah ada. Gunakan --force untuk menimpa." >&2
  exit 1
fi

RAW_DOMAIN="$API_DOMAIN"
API_DOMAIN="${API_DOMAIN#http://}"
API_DOMAIN="${API_DOMAIN#https://}"
API_DOMAIN="${API_DOMAIN%%/*}"
API_DOMAIN="${API_DOMAIN%%:*}"

if [[ "$RAW_DOMAIN" == http://* ]] || [[ "$RAW_DOMAIN" == https://* ]]; then
  PUBLIC_BASE_URL="${RAW_DOMAIN%/}"
elif [ "$API_DOMAIN" = "localhost" ] || [ "$API_DOMAIN" = "127.0.0.1" ]; then
  if [ "$NGINX_HTTP_PORT" = "80" ]; then
    PUBLIC_BASE_URL="http://${API_DOMAIN}"
  else
    PUBLIC_BASE_URL="http://${API_DOMAIN}:${NGINX_HTTP_PORT}"
  fi
else
  if [ "$NGINX_HTTPS_PORT" = "443" ]; then
    PUBLIC_BASE_URL="https://${API_DOMAIN}"
  else
    PUBLIC_BASE_URL="https://${API_DOMAIN}:${NGINX_HTTPS_PORT}"
  fi
fi

if [ -z "$CORS_ORIGINS" ]; then
  if [ "$API_DOMAIN" = "localhost" ] || [ "$API_DOMAIN" = "127.0.0.1" ]; then
    CORS_ORIGINS="http://localhost:3000"
  else
    CORS_ORIGINS="${PUBLIC_BASE_URL}"
  fi
fi

TMP_DIR=$(mktemp -d)
trap 'rm -rf "$TMP_DIR"' EXIT

GENESIS_TIME_MS="$(date +%s)000"
echo "==> Generating random Ed25519 keys & genesis (chain_id=${CHAIN_ID}, genesis_time_ms=${GENESIS_TIME_MS})..."
go run ./cmd/keygen -out "$TMP_DIR" -chain-id "$CHAIN_ID" -genesis-time-ms "$GENESIS_TIME_MS"

extract_env() {
  local file="$1" key="$2"
  sed -n "s/^${key}=//p" "$file" | head -1
}

NODE1_PRIV=$(extract_env "${TMP_DIR}/env/node1.env" NODE_PRIVATE_KEY)
NODE2_PRIV=$(extract_env "${TMP_DIR}/env/node2.env" NODE_PRIVATE_KEY)
NODE3_PRIV=$(extract_env "${TMP_DIR}/env/node3.env" NODE_PRIVATE_KEY)
API_PRIV=$(extract_env "${TMP_DIR}/env/api.env" SIGNER_PRIVATE_KEY)
WORKER_PRIV=$(extract_env "${TMP_DIR}/env/worker.env" SIGNER_PRIVATE_KEY)

POSTGRES_PASSWORD=$(openssl rand -hex 24)
NODE_API_KEY=$(openssl rand -hex 24)
JWT_SECRET=$(openssl rand -hex 32)
BANK_API_KEY=$(openssl rand -hex 24)
ADMIN_PASS=$(openssl rand -hex 12)
AUDITOR_PASS=$(openssl rand -hex 12)

mkdir -p "$OUT_DIR"
cp "${TMP_DIR}/genesis.json" "${OUT_DIR}/genesis.json"
chmod 644 "${OUT_DIR}/genesis.json"

GENESIS_REL="${OUT_DIR}/genesis.json"
case "$GENESIS_REL" in /*|./*) ;; *) GENESIS_REL="./${GENESIS_REL}" ;; esac

(
  umask 077

  cat >"${OUT_DIR}/.env.prod" <<EOF
API_DOMAIN=${API_DOMAIN}
CERTBOT_EMAIL=${CERTBOT_EMAIL}
NGINX_HTTP_PORT=${NGINX_HTTP_PORT}
NGINX_HTTPS_PORT=${NGINX_HTTPS_PORT}
POSTGRES_USER=chain
POSTGRES_PASSWORD=${POSTGRES_PASSWORD}
NODE_BIND=0.0.0.0
NODE1_PORT=9001
NODE2_PORT=9002
NODE3_PORT=9003
PROD_GENESIS_FILE=${GENESIS_REL}
EOF

  cat >"${OUT_DIR}/common.env" <<EOF
LOG_LEVEL=info
CHAIN_ID=${CHAIN_ID}
NODE_API_KEY=${NODE_API_KEY}
DNS_SEEDS=dnsseed.ledra.web.id
DNS_RESOLVER=${DNS_RESOLVER}
DNS_SEED_PORTS=9001,9002,9003
DISCOVERY_INTERVAL_MS=10000
P2P_PUBLIC=false
PEERS=node1=http://node1:9000,node2=http://node2:9000,node3=http://node3:9000
EOF

  cat >"${OUT_DIR}/api.env" <<EOF
HTTP_ADDR=:8080
DATABASE_URL=postgres://chain:${POSTGRES_PASSWORD}@postgres:5432/api?sslmode=disable
AUTO_MIGRATE=true
NODE_URLS=http://node1:9000,http://node2:9000,http://node3:9000
SIGNER_ID=api-gateway
SIGNER_PRIVATE_KEY=${API_PRIV}
JWT_SECRET=${JWT_SECRET}
JWT_TTL=8h
SEED_USERS=admin:${ADMIN_PASS}:ADMIN,auditor:${AUDITOR_PASS}:AUDITOR
UPLOAD_DIR=/data/uploads
MAX_UPLOAD_MB=10
PUBLIC_BASE_URL=${PUBLIC_BASE_URL}
CORS_ALLOWED_ORIGINS=${CORS_ORIGINS}
CITIZEN_RATE_PER_MIN=5
TX_WAIT_TIMEOUT_MS=10000
EOF

  cat >"${OUT_DIR}/worker.env" <<EOF
HTTP_ADDR=:8081
NODE_URLS=http://node1:9000,http://node2:9000,http://node3:9000
SIGNER_ID=payment-orchestrator
SIGNER_PRIVATE_KEY=${WORKER_PRIV}
BANK_BASE_URL=http://mockbank:8090
BANK_API_KEY=${BANK_API_KEY}
BANK_TIMEOUT_MS=3000
BANK_MAX_RETRIES=3
BANK_RETRY_BASE_MS=300
POLL_INTERVAL_MS=1000
RECONCILE_INTERVAL_MS=3000
EOF

  cat >"${OUT_DIR}/mockbank.env" <<EOF
HTTP_ADDR=:8090
BANK_API_KEY=${BANK_API_KEY}
PENDING_DELAY_MS=5000
TIMEOUT_DELAY_MS=5000
EOF

  for idx in 1 2 3; do
    case "$idx" in
      1) priv="$NODE1_PRIV" ;;
      2) priv="$NODE2_PRIV" ;;
      3) priv="$NODE3_PRIV" ;;
    esac
    cat >"${OUT_DIR}/node${idx}.env" <<EOF
HTTP_ADDR=:9000
BLOCKS_DIR=/data/blocks
GENESIS_FILE=/app/genesis.json
NODE_ID=node${idx}
NODE_PRIVATE_KEY=${priv}
BLOCK_INTERVAL_MS=1000
MAX_TX_PER_BLOCK=200
PROPOSE_TIMEOUT_MS=2000
SYNC_INTERVAL_MS=3000
ROUND_TIMEOUT_MS=3000
EOF
  done
)

echo "✅ Konfigurasi produksi berhasil dibuat di ${OUT_DIR}/ (izin secret: 600)."
echo "   Domain / API : ${API_DOMAIN} (HTTP=${NGINX_HTTP_PORT}, HTTPS=${NGINX_HTTPS_PORT}, PUBLIC_BASE_URL=${PUBLIC_BASE_URL})"
echo "   Certbot Email: ${CERTBOT_EMAIL:-<belum diset; wajib diisi sebelum ./scripts/init-certbot.sh>}"
echo "   CORS Origins : ${CORS_ORIGINS}"
echo "   DNS Resolver : ${DNS_RESOLVER}"
echo "   Akun awal    : admin / ${ADMIN_PASS}  |  auditor / ${AUDITOR_PASS}"
echo "   (Simpan kredensial di atas secara aman; jangan commit ${OUT_DIR}/*.env atau genesis.json.)"
