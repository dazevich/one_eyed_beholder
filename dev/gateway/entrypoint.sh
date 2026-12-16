#!/bin/sh
set -eu

# Detect whether the auth profile (Authelia) is active on the Docker network.
AUTH_ACTIVE=0
for _ in 1 2 3 4 5 6; do
    if getent hosts authelia >/dev/null 2>&1; then
        AUTH_ACTIVE=1
        break
    fi
    sleep 0.5
done

if [ "$AUTH_ACTIVE" -eq 1 ]; then
    echo "gateway: Authelia detected -> enabling protected mode (auth.conf)"
    cp /etc/nginx/templates-custom/auth.conf /etc/nginx/conf.d/default.conf
else
    echo "gateway: Authelia not detected -> enabling base mode (base.conf)"
    cp /etc/nginx/templates-custom/base.conf /etc/nginx/conf.d/default.conf
fi

exec nginx -g "daemon off;"
