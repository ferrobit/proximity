#!/usr/bin/env bash
# Stand "openvpn-server": OpenVPN outbounds of Proximity connect to a stock OpenVPN server
# (not Proximity) with full authentication: certificates, tls-crypt, user name and password,
# one-time code.
#   proximity-stand-oserver-client  Proximity under test; its proxy port 7899 is published
#                                   on 127.0.0.1, check.mjs sends HTTP through it
#   proximity-stand-oserver-server  the external server: openvpn of the image (server.sh),
#                                   UDP and TCP 1194 (static challenge or the code after the
#                                   password), UDP 1195 (dynamic challenge), verify.sh checks
#                                   the password and the code with oathtool, masquerade
#   proximity-stand-oserver-wan     the "Internet" (../echo/server.py) on 1.1.1.1 and 1.1.1.5:
#                                   answers with the address of the client (the exit point)
# Checks: UDP and TCP, static and dynamic challenge, code after the password, an encrypted
# client key; the pushed route 1.1.1.0/24 ("Receive routes") and the exit through the
# server; failure of a wrong password, wrong one-time key, wrong key password, server of a
# foreign CA and foreign tls-crypt key.
# Usage: make stand-openvpn-server, or bash scripts/stands/openvpn-server/check.sh (2 minutes)
# Variables: those of ../lib.sh; STAND_OFFLINE is 1 by default (OpenVPN needs checked time).
source "$(dirname "$0")/../lib.sh"
stand_require docker node
client="proximity-stand-oserver-client"
server="proximity-stand-oserver-server"
wan="proximity-stand-oserver-wan"
export STAND_OFFLINE="${STAND_OFFLINE:-1}"
image="$(stand_image)"
stand_down "$client" "$server" "$wan"
stand_network_up
if [ "${STAND_KEEP:-}" != 1 ]; then
    trap 'stand_down "$client" "$server" "$wan"' EXIT
fi
stand_wan "$wan" 1.1.1.1 1.1.1.5
stand_instance "$client" -p 127.0.0.1::7899 "$image"
stand_box "$server" --sysctl net.ipv4.ip_forward=1 -v "$stand_root/scripts/stands:/stands:ro" \
    "$image"
for name in "$client" "$server"; do
    docker exec "$name" ip route add 1.1.0.0/16 via "$(stand_address "$wan")"
done
node "$(dirname "$0")/check.mjs" "$client" "$server"
