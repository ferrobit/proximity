#!/usr/bin/env bash
# Stand "recovery": the far side of the outbounds goes away and comes back; checks that
# Proximity notices it, keeps trying (attempts, then recovery series) and carries traffic
# again, and prints how long the detection and the recovery took.
#   proximity-stand-recovery       Proximity under test, its proxy port 7899 published on
#                                  127.0.0.1; outbounds "Monitored" (OpenVPN with monitoring
#                                  every 5 s), "Keepalive" (OpenVPN, only the keepalive of the
#                                  server: ping every 2 s, restart after 10 s) and "Proxy"
#                                  (SOCKS5, connectivity checks every 5 s), all with 2
#                                  attempts 2 s apart and recovery series every 5 s; routes
#                                  1.1.1.2 -> Proxy, 1.1.1.3 -> Monitored, 1.1.1.4 -> Keepalive
#   proximity-stand-recovery-exit  the far side: Proximity with SOCKS5 (7800) and OpenVPN
#                                  (7801) inbounds
#   proximity-stand-recovery-wan   the "Internet" (../echo/server.py) on 1.1.1.1-1.1.1.4
# Scenarios: the link is cut silently (iptables DROP on the far side) and restored, the far
# side restarts (docker restart), the far side freezes (docker pause) longer than the
# attempts, the router of Proximity restarts.
# Usage: make stand-recovery, or bash scripts/stands/recovery/check.sh   (about 4 minutes)
# Variables: those of ../lib.sh; STAND_OFFLINE is 1 by default (OpenVPN needs checked time).
source "$(dirname "$0")/../lib.sh"
stand_require docker node
main="proximity-stand-recovery"
exit_name="proximity-stand-recovery-exit"
wan="proximity-stand-recovery-wan"
export STAND_OFFLINE="${STAND_OFFLINE:-1}"
image="$(stand_image)"
stand_down "$main" "$exit_name" "$wan"
stand_network_up
if [ "${STAND_KEEP:-}" != 1 ]; then
    trap 'stand_down "$main" "$exit_name" "$wan"' EXIT
fi
stand_wan "$wan" 1.1.1.1 1.1.1.2 1.1.1.3 1.1.1.4
stand_instance "$main" -p 127.0.0.1::7899 "$image"
stand_instance "$exit_name" "$image"
for name in "$main" "$exit_name"; do
    docker exec "$name" ip route add 1.1.0.0/16 via "$(stand_address "$wan")"
done
node "$(dirname "$0")/check.mjs" "$main" "$exit_name" "$(stand_address "$wan")"
