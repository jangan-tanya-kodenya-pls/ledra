#!/usr/bin/env bash
# Terbitkan sertifikat Let's Encrypt pertama kali melalui webroot Nginx lalu aktifkan HTTPS (443).
set -euo pipefail
cd "$(dirname "$0")/.."

ENV_FILE="deployments/prod/.env.prod"
API_DOMAIN=""
CERTBOT_EMAIL=""
STAGING=0
FORCE_RENEWAL=0

usage() {
  cat <<'EOF'
Usage: scripts/init-certbot.sh [OPTIONS]

Menerbitkan sertifikat TLS Let's Encrypt untuk API Nginx (HTTP-01 webroot challenge)
lalu me-restart container nginx agar HTTPS di port 443 langsung aktif.

Options:
  --env-file PATH    Path file .env.prod (default: deployments/prod/.env.prod)
  --domain DOMAIN    Override API_DOMAIN dari .env.prod
  --email EMAIL      Override CERTBOT_EMAIL dari .env.prod
  --staging          Gunakan Let's Encrypt staging server (untuk uji coba tanpa rate-limit)
  --force-renewal    Paksa perpanjangan sertifikat (--force-renewal)
  -h, --help         Tampilkan bantuan ini

Example:
  ./scripts/init-certbot.sh
  ./scripts/init-certbot.sh --domain api.anggaran.go.id --email ops@anggaran.go.id --staging
EOF
}

while [ "$#" -gt 0 ]; do
  case "$1" in
    -h|--help)
      usage
      exit 0
      ;;
    --env-file)
      [ "$#" -ge 2 ] || { echo "ERROR: --env-file butuh nilai" >&2; exit 1; }
      ENV_FILE="$2"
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
    --staging)
      STAGING=1
      shift
      ;;
    --force-renewal)
      FORCE_RENEWAL=1
      shift
      ;;
    *)
      echo "ERROR: Opsi tidak dikenal: $1" >&2
      usage >&2
      exit 1
      ;;
  esac
done

if [ ! -f "$ENV_FILE" ]; then
  echo "ERROR: File env '$ENV_FILE' tidak ditemukan. Jalankan ./scripts/init-prod.sh terlebih dahulu." >&2
  exit 1
fi

read_env_var() {
  local key="$1"
  sed -n "s/^${key}=//p" "$ENV_FILE" | head -1 | tr -d '\r"' | xargs
}

[ -n "$API_DOMAIN" ] || API_DOMAIN="$(read_env_var API_DOMAIN)"
[ -n "$CERTBOT_EMAIL" ] || CERTBOT_EMAIL="$(read_env_var CERTBOT_EMAIL)"

API_DOMAIN="${API_DOMAIN#http://}"
API_DOMAIN="${API_DOMAIN#https://}"
API_DOMAIN="${API_DOMAIN%%/*}"
API_DOMAIN="${API_DOMAIN%%:*}"

if [ -z "$API_DOMAIN" ] || [ "$API_DOMAIN" = "localhost" ] || [ "$API_DOMAIN" = "127.0.0.1" ]; then
  echo "ERROR: API_DOMAIN='$API_DOMAIN' tidak valid untuk sertifikat Let's Encrypt. Isi domain publik yang mengarah ke VPS ini." >&2
  exit 1
fi

if [ -z "$CERTBOT_EMAIL" ]; then
  echo "ERROR: CERTBOT_EMAIL wajib diisi (melalui --email atau $ENV_FILE)." >&2
  exit 1
fi

COMPOSE=(docker compose -f docker-compose.prod.yml --env-file "$ENV_FILE")

echo "==> Memastikan container nginx aktif di port 80 untuk ACME challenge..."
"${COMPOSE[@]}" up -d nginx

CERTBOT_ARGS=(
  certonly
  --webroot
  -w /var/www/certbot
  --email "$CERTBOT_EMAIL"
  --agree-tos
  --no-eff-email
  -d "$API_DOMAIN"
  --non-interactive
)

if [ "$STAGING" -eq 1 ]; then
  echo "==> Menggunakan Let's Encrypt STAGING server (--staging)..."
  CERTBOT_ARGS+=(--staging)
fi

if [ "$FORCE_RENEWAL" -eq 1 ]; then
  CERTBOT_ARGS+=(--force-renewal)
fi

echo "==> Meminta sertifikat TLS untuk ${API_DOMAIN}..."
"${COMPOSE[@]}" run --rm --entrypoint certbot certbot "${CERTBOT_ARGS[@]}"

echo "==> Me-restart nginx untuk mengaktifkan port 443 HTTPS..."
"${COMPOSE[@]}" restart nginx

echo "✅ Sertifikat TLS untuk ${API_DOMAIN} berhasil diterbitkan dan nginx HTTPS (443) aktif."
