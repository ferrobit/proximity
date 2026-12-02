#!/usr/bin/env bash
# Starts the external OpenVPN servers of the stand "openvpn-server" in their container
# (stock openvpn of the image). The keys, /tmp/server/users and /tmp/server/otp.key are
# written by check.mjs before. Servers (all push "route 1.1.1.0 255.255.255.0"):
#   udp      UDP 1194, network 10.70.1.0/24, code by static challenge or after the password
#   tcp      TCP 1194, network 10.70.2.0/24, the same
#   dynamic  UDP 1195, network 10.70.3.0/24, code by dynamic challenge (CRV1)
# Clients leave to the "Internet" of the stand with the address of this container.
set -euo pipefail
work=/tmp/server
start() {
    local name="$1" protocol="$2" port="$3" network="$4" mode="$5"
    cat > "$work/$name.conf" << CONFIG
port $port
proto $protocol
dev tun-$name
dev-type tun
topology subnet
server $network 255.255.255.0
dh none
ca $work/ca.crt
cert $work/server.crt
key $work/server.key
tls-crypt $work/tls-crypt.key
data-ciphers AES-256-GCM:AES-128-GCM:CHACHA20-POLY1305
keepalive 5 20
verify-client-cert require
script-security 2
auth-user-pass-verify "/bin/bash /stands/openvpn-server/verify.sh $mode" via-file
username-as-common-name
duplicate-cn
push "route 1.1.1.0 255.255.255.0"
writepid $work/$name.pid
log $work/$name.log
verb 3
CONFIG
    openvpn --config "$work/$name.conf" --daemon
}
start udp udp 1194 10.70.1.0 static
start tcp tcp-server 1194 10.70.2.0 static
start dynamic udp 1195 10.70.3.0 dynamic
iptables -t nat -A POSTROUTING -s 10.70.0.0/16 -o eth0 -j MASQUERADE
