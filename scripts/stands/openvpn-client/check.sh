#!/usr/bin/env bash
# Stand "openvpn-client": a stock OpenVPN client (not Proximity) connects to the OpenVPN
# inbounds of Proximity with full authentication: certificates, tls-crypt, user name and
# password, one-time code (static challenge and code after the password).
#   proximity-stand-oclient-server  Proximity under test: OpenVPN inbounds UDP (7800) and TCP
#                                   (7801) for alice and bob with one-time codes, pushed
#                                   route 1.1.1.0/24; a SOCKS5 outbound to the exit and the
#                                   route IP-CIDR 1.1.1.2/32 -> SOCKS5, the rest leaves DIRECT
#   proximity-stand-oclient-exit    Proximity with an anonymous SOCKS5 inbound (port 7800)
#   proximity-stand-oclient-client  the external client: openvpn of the image driven by
#                                   ../openvpn.sh through its management interface
#   proximity-stand-oclient-wan     the "Internet" (../echo/server.py) on 1.1.1.1 and 1.1.1.2:
#                                   answers with the address of the client, that is the exit
# Checks: connection over UDP and TCP, both ways to give the one-time code, traffic through
# the tunnel and its exit (DIRECT or the SOCKS5 outbound), ping of the server end of the
# tunnel; refusal of a wrong password, wrong or missing code, unknown or disabled user,
# foreign client certificate, foreign tls-crypt key and a server of a foreign CA.
# Usage: make stand-openvpn-client, or bash scripts/stands/openvpn-client/check.sh (3 minutes)
# Variables: those of ../lib.sh; STAND_OFFLINE is 1 by default (OpenVPN needs checked time).
source "$(dirname "$0")/../lib.sh"
stand_require docker node
server="proximity-stand-oclient-server"
exit_name="proximity-stand-oclient-exit"
client="proximity-stand-oclient-client"
wan="proximity-stand-oclient-wan"
export STAND_OFFLINE="${STAND_OFFLINE:-1}"
image="$(stand_image)"
stand_down "$server" "$exit_name" "$client" "$wan"
stand_network_up
if [ "${STAND_KEEP:-}" != 1 ]; then
    trap 'stand_down "$server" "$exit_name" "$client" "$wan"' EXIT
fi
stand_wan "$wan" 1.1.1.1 1.1.1.2
stand_instance "$server" "$image"
stand_instance "$exit_name" "$image"
stand_box "$client" -v "$stand_root/scripts/stands:/stands:ro" "$image"
for name in "$server" "$exit_name"; do
    docker exec "$name" ip route add 1.1.0.0/16 via "$(stand_address "$wan")"
done
node "$(dirname "$0")/check.mjs" "$server" "$exit_name" "$client"
