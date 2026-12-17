#!/bin/sh
set -eu

DOMAIN="${DOMAIN:-localhost}"
CERT_DIR="/etc/letsencrypt/live/${DOMAIN}"

if [ -f "${CERT_DIR}/fullchain.pem" ] && [ -f "${CERT_DIR}/privkey.pem" ]; then
    TEMPLATE="/etc/nginx/custom-templates/https.conf.template"
else
    TEMPLATE="/etc/nginx/custom-templates/http.conf.template"
fi

export DOMAIN
envsubst '${DOMAIN}' < "$TEMPLATE" > /etc/nginx/conf.d/default.conf
