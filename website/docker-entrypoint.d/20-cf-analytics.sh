#!/bin/sh
set -eu

token="${CF_ANALYTICS_TOKEN:-}"

if [ -z "$token" ]; then
  echo "20-cf-analytics.sh: CF_ANALYTICS_TOKEN not set, analytics disabled"
  exit 0
fi

case "$token" in
  *[!A-Za-z0-9]*)
    echo "20-cf-analytics.sh: CF_ANALYTICS_TOKEN must be alphanumeric" >&2
    exit 1
    ;;
esac

CONF=/etc/nginx/conf.d/default.conf
BEACON="<script defer src=\"https://static.cloudflareinsights.com/beacon.min.js\" data-cf-beacon='{\"token\": \"${token}\"}'></script>"

find /srv -type f -name '*.html' ! -exec grep -q 'static.cloudflareinsights.com' {} \; \
  -exec sed -i "s|</head>|${BEACON}</head>|" {} +

if ! grep -q 'cloudflareinsights.com' "$CONF"; then
  sed -i "s|script-src 'self' 'unsafe-inline';|script-src 'self' 'unsafe-inline' https://static.cloudflareinsights.com; connect-src 'self' https://cloudflareinsights.com;|" "$CONF"
fi

if ! grep -q 'connect-src .*cloudflareinsights.com' "$CONF"; then
  echo "20-cf-analytics.sh: failed to allow cloudflareinsights.com in the CSP" >&2
  exit 1
fi

echo "20-cf-analytics.sh: cloudflare web analytics enabled"
