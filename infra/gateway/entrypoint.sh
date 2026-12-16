#!/bin/sh
set -eu

# The protected profiles create the marker before starting the gateway.
# Never switch to public access when Authelia is unreachable.
mode=base
if [ -f /run/tavern/protected ] || [ -f /tmp/tavern.crt ]; then
    mode=auth
    openssl req -x509 -newkey rsa:2048 -nodes -days 30 \
        -subj '/CN=tavern.localhost' -addext 'subjectAltName=DNS:tavern.localhost' \
        -keyout /tmp/tavern.key -out /tmp/tavern.crt 2>/dev/null
fi
echo "gateway: $mode"
cp "/etc/nginx/templates-custom/$mode.conf" /etc/nginx/conf.d/default.conf
exec nginx -g "daemon off;"
