#!/usr/bin/env bash
set -euo pipefail

ROOT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
cd "$ROOT_DIR"

if [ ! -f .env ]; then
  echo "Error: file .env tidak ditemukan. Jalankan 'cp .env.example .env' lalu isi DOMAIN, CERTBOT_EMAIL, dan API_URL." >&2
  exit 1
fi

set -a
# shellcheck disable=SC1091
source .env
set +a

DOMAIN="${DOMAIN:-}"
CERTBOT_EMAIL="${CERTBOT_EMAIL:-}"
CERTBOT_STAGING="${CERTBOT_STAGING:-0}"

if [ -z "$DOMAIN" ] || [ "$DOMAIN" = "localhost" ] || [ "$DOMAIN" = "app.domainanda.id" ]; then
  echo "Error: DOMAIN di .env harus diisi dengan domain produksi yang valid (bukan '$DOMAIN')." >&2
  exit 1
fi

if [ -z "$CERTBOT_EMAIL" ] || [ "$CERTBOT_EMAIL" = "admin@domainanda.id" ]; then
  echo "Error: CERTBOT_EMAIL di .env harus diisi dengan alamat email yang valid (bukan '$CERTBOT_EMAIL')." >&2
  exit 1
fi

echo "==> Membangun dan menjalankan frontend serta nginx (mode HTTP awal)..."
docker compose up -d --build frontend nginx

STAGING_ARG=()
if [ "$CERTBOT_STAGING" = "1" ]; then
  echo "==> Mode staging Let's Encrypt aktif (CERTBOT_STAGING=1)."
  STAGING_ARG+=(--staging)
fi

echo "==> Meminta sertifikat TLS Let's Encrypt untuk ${DOMAIN}..."
docker compose run --rm --entrypoint certbot certbot certonly \
  --webroot -w /var/www/certbot \
  --email "$CERTBOT_EMAIL" \
  --agree-tos \
  --no-eff-email \
  --non-interactive \
  --keep-until-expiring \
  "${STAGING_ARG[@]}" \
  -d "$DOMAIN"

echo "==> Memperbarui konfigurasi Nginx ke mode HTTPS dan memuat ulang..."
docker compose exec nginx /usr/local/bin/render-nginx-conf.sh
docker compose exec nginx nginx -t
docker compose exec nginx nginx -s reload

echo "==> Menyalakan service auto-renewal Certbot..."
docker compose up -d certbot

echo "Selesai! Frontend aktif di https://${DOMAIN} dengan pembaruan sertifikat otomatis."
