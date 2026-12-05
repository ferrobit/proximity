#!/usr/bin/env bash
# Stand "latency": a repeatable latency benchmark. A web server "web.latency.test" (also
# "slow.latency.test" and "other.latency.test", a name that its certificate does not have;
# HTTP 8080, HTTPS 8443 with an own CA, /delay/<ms>, /bytes/<count>), a
# SOCKS5 server that waits LATENCY_SOCKS_DELAY ms before it connects (a far proxy) and the
# checked instance with the outbound SOCKS5 1 and the route "Slow" (slow.latency.test) to it.
# Measures the same request with curl directly and through the proxy port of Proximity, then
# with Tools → Latency by stage (POST /api/tools/timing); prints both tables and checks the
# overhead of the router and the split of the stages.
# Usage: make stand-latency, or bash scripts/stands/latency/check.sh   (about 30 seconds)
# Variables: LATENCY_RUNS (10), LATENCY_LIMIT (overhead in ms, 15), LATENCY_SOCKS_DELAY (40),
# STAND_WEB_IMAGE, STAND_CURL_IMAGE and those of ../lib.sh.
source "$(dirname "$0")/../lib.sh"
stand_require docker node openssl
name="proximity-stand-latency"
web="proximity-stand-latency-web"
socks="proximity-stand-latency-socks"
folder="$(cd "$(dirname "$0")" && pwd)"
secrets="$(mktemp -d)"
openssl req -x509 -newkey rsa:2048 -nodes -days 2 -subj /CN=web.latency.test \
    -addext "subjectAltName=DNS:web.latency.test,DNS:slow.latency.test" \
    -keyout "$secrets/key.pem" -out "$secrets/cert.pem" 2> /dev/null
chmod 755 "$secrets"
chmod 644 "$secrets"/*.pem
image="$(stand_image)"
stand_down "$name" "$web" "$socks"
stand_network_up
docker run -d --name "$web" --network "$stand_network" --network-alias web.latency.test \
    --network-alias slow.latency.test --network-alias other.latency.test \
    -v "$folder:/stand:ro" -v "$secrets:/secrets:ro" \
    "${STAND_WEB_IMAGE:-python:3-alpine}" python3 /stand/target.py /secrets/cert.pem \
    /secrets/key.pem > /dev/null
docker run -d --name "$socks" --network "$stand_network" -v "$folder:/stand:ro" \
    "${STAND_WEB_IMAGE:-python:3-alpine}" python3 /stand/socks.py 1080 \
    "${LATENCY_SOCKS_DELAY:-40}" > /dev/null
stand_instance "$name" -v "$secrets:/secrets:ro" -e SSL_CERT_FILE=/secrets/cert.pem "$image"
if [ "${STAND_KEEP:-}" != 1 ]; then
    trap 'stand_down "$name" "$web" "$socks"; rm -rf "$secrets"' EXIT
fi
STAND_LIB="$stand_root/scripts/stands/lib.mjs" STAND_SECRETS="$secrets" \
    node "$folder/check.mjs" "$name" "$(stand_address "$name")" "$(stand_address "$socks")"
