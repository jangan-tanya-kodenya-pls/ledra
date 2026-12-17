#!/bin/sh
set -eu

TEMPLATE_DIR="/etc/nginx/templates-custom"
TARGET_CONF="/etc/nginx/conf.d/default.conf"

render_config() {
    if [ -n "${API_DOMAIN:-}" ] && \
       [ -s "/etc/letsencrypt/live/${API_DOMAIN}/fullchain.pem" ] && \
       [ -s "/etc/letsencrypt/live/${API_DOMAIN}/privkey.pem" ]; then
        echo "[nginx] SSL certificate found for ${API_DOMAIN}; enabling HTTPS (443)"
        export API_DOMAIN
        envsubst '${API_DOMAIN}' < "${TEMPLATE_DIR}/https.conf.template" > "${TARGET_CONF}"
    else
        echo "[nginx] No SSL certificate found for '${API_DOMAIN:-<unset>}'; running in HTTP-only mode (80)"
        cp "${TEMPLATE_DIR}/http.conf.template" "${TARGET_CONF}"
    fi
}

render_config

if [ "$#" -gt 0 ]; then
    exec "$@"
fi

(
    while :; do
        sleep 6h
        render_config
        nginx -s reload >/dev/null 2>&1 || true
    done
) &

exec nginx -g "daemon off;"
