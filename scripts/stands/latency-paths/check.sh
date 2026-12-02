#!/usr/bin/env bash
# Stand "latency-paths": the time of an HTTP request through every kind of inbound, route and
# outbound of Proximity next to the same request without Proximity.
#   proximity-stand-paths             Proximity under test: inbounds SOCKS5 (7800), OpenVPN
#                                     UDP (7801) and TCP (7802) without one-time codes, its
#                                     HTTP proxy port 7899; outbounds SOCKS5 and OpenVPN to the
#                                     exit; routes 1.1.1.2 -> SOCKS5, 1.1.1.3 -> OpenVPN, the
#                                     rest (1.1.1.1) leaves DIRECT
#   proximity-stand-paths-exit        Proximity with SOCKS5 (7800) and OpenVPN (7801) inbounds
#   proximity-stand-paths-wan         the "Internet" (../echo/server.py) on 1.1.1.1-1.1.1.3
#   proximity-stand-paths-plain       a box with a route to the "Internet": direct requests and
#                                     requests through the proxy ports
#   proximity-stand-paths-udp, -tcp boxes with a stock OpenVPN client of the UDP / TCP inbound
# The requests are made by measure.mjs in a Node container in the network of a box.
# Prints a table (median and 90th percentile of the whole request, of the connection and of
# the first byte, overhead against the direct request) and checks that every request passed
# and that the median overhead of every path stays below PATHS_LIMIT milliseconds.
# Usage: make stand-latency-paths, or bash scripts/stands/latency-paths/check.sh (1.5 minutes)
# Variables: those of ../lib.sh, and
#   PATHS_SAMPLES  requests per path (default 20, after 2 warm-up requests)
#   PATHS_LIMIT    allowed median overhead of a path, ms (default 50)
#   PATHS_DELAY    delay added to every packet leaving the "Internet", ms (tc netem;
#                  default 0), to see the cost of extra round trips
#   PATHS_REPORT   file to write the measured times to (JSON)
#   STAND_NODE_IMAGE image with Node for the measurements (default node:22-alpine)
source "$(dirname "$0")/../lib.sh"
stand_require docker node
main="proximity-stand-paths"
exit_name="proximity-stand-paths-exit"
wan="proximity-stand-paths-wan"
plain="proximity-stand-paths-plain"
udp="proximity-stand-paths-udp"
tcp="proximity-stand-paths-tcp"
all=("$main" "$exit_name" "$wan" "$plain" "$udp" "$tcp")
export STAND_OFFLINE="${STAND_OFFLINE:-1}"
image="$(stand_image)"
stand_down "${all[@]}"
stand_network_up
if [ "${STAND_KEEP:-}" != 1 ]; then
    trap 'stand_down "${all[@]}"' EXIT
fi
stand_wan "$wan" 1.1.1.1 1.1.1.2 1.1.1.3
if [ "${PATHS_DELAY:-0}" != 0 ]; then
    docker run --rm --network "container:$wan" --cap-add NET_ADMIN --entrypoint tc "$image" \
        qdisc add dev eth0 root netem delay "${PATHS_DELAY}ms"
fi
stand_instance "$main" "$image"
stand_instance "$exit_name" "$image"
for box in "$plain" "$udp" "$tcp"; do
    stand_box "$box" -v "$stand_root/scripts/stands:/stands:ro" "$image"
done
for name in "$main" "$exit_name" "$plain"; do
    docker exec "$name" ip route add 1.1.0.0/16 via "$(stand_address "$wan")"
done
export STAND_NODE_IMAGE="${STAND_NODE_IMAGE:-node:22-alpine}"
docker image inspect "$STAND_NODE_IMAGE" > /dev/null 2>&1 ||
    docker pull -q "$STAND_NODE_IMAGE" > /dev/null
node "$(dirname "$0")/check.mjs" "$main" "$exit_name" "$plain" "$udp" "$tcp"
