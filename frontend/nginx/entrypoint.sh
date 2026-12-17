#!/bin/sh
set -eu

/usr/local/bin/render-nginx-conf.sh

(
    while :; do
        sleep 6h &
        wait $!
        /usr/local/bin/render-nginx-conf.sh && nginx -t && nginx -s reload
    done
) &

exec nginx -g "daemon off;"
