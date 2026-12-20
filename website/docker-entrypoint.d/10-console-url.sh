#!/bin/sh
set -eu

SENTINEL="https://console-url.invalid"
MARKER='<meta name="console" content="off">'

url="${CONSOLE_URL:-}"
url="${url%/}"

if [ -z "$url" ]; then
  find /srv -type f -name '*.html' ! -exec grep -q 'name="console"' {} \; \
    -exec sed -i "s|<head>|<head>${MARKER}|" {} +
  find /srv -type f \( -name '*.md' -o -name '*.txt' \) \
    -exec sed -i -e "\|${SENTINEL}|d" -e '\|/.well-known/api-catalog|d' {} +
  rm -f /srv/.well-known/api-catalog
  sed -i 's|, </.well-known/api-catalog>; rel="api-catalog"||' /etc/nginx/conf.d/default.conf
  echo "10-console-url.sh: CONSOLE_URL not set, console links hidden"
  exit 0
fi

find /srv -type f \( -name '*.html' -o -name '*.js' -o -name '*.json' -o -name '*.md' -o -name '*.txt' -o -name 'api-catalog' \) \
  -exec sed -i "s|${SENTINEL}|${url}|g" {} +

if grep -rql "$SENTINEL" /srv 2>/dev/null; then
  echo "10-console-url.sh: $SENTINEL still present in /srv after substitution" >&2
  exit 1
fi

echo "10-console-url.sh: console links point at ${url}"
