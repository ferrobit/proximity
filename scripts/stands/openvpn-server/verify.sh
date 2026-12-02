#!/usr/bin/env bash
# auth-user-pass-verify script of the external OpenVPN server of the stand "openvpn-server".
# Accepts a user of /tmp/server/users ("name password" per line) with the one-time code of
# the key in /tmp/server/otp.key (previous, current or next 30 s period). The code comes as
# the static challenge answer (SCRV1:<password>:<code> in base64), after the password, or,
# when the server runs with the argument "dynamic", as the answer to a dynamic challenge
# (CRV1::<state>::<code>): the first login gets AUTH_FAILED,CRV1 with the question.
mode="${1:-static}"
credentials="${2:-}"
user="$(sed -n 1p "$credentials")"
password="$(sed -n 2p "$credentials")"
expected="$(grep "^$user " /tmp/server/users | cut -d ' ' -f 2-)"
codes() {
    oathtool --totp -b -w 2 --now "@$(($(date +%s) - 30))" "$(cat /tmp/server/otp.key)"
}
reject() {
    echo "verify: $user: $1" >&2
    exit 1
}
[ -n "$expected" ] || reject "unknown user"
if [ "$mode" = dynamic ]; then
    if [[ "$password" == CRV1::* ]]; then
        state="$(echo "$password" | cut -d : -f 3)"
        code="$(echo "$password" | cut -d : -f 5)"
        [ "$(cat "/tmp/server/state-$state" 2> /dev/null)" = "$user" ] || reject "unknown state"
        rm -f "/tmp/server/state-$state"
        codes | grep -qx "$code" || reject "wrong code"
        exit 0
    fi
    [ "$password" = "$expected" ] || reject "wrong password"
    state="$(head -c 12 /dev/urandom | base64 | tr '+/' '-_')"
    echo "$user" > "/tmp/server/state-$state"
    printf 'CRV1:R,E:%s:%s:Enter the one-time code' "$state" "$(printf %s "$user" | base64 -w 0)" \
        > "$auth_failed_reason_file"
    reject "challenge sent"
fi
if [[ "$password" == SCRV1:* ]]; then
    secret="$(echo "$password" | cut -d : -f 2 | base64 -d)"
    code="$(echo "$password" | cut -d : -f 3 | base64 -d)"
else
    secret="${password:0:${#password}-6}"
    code="${password:${#password}-6}"
fi
[ "$secret" = "$expected" ] || reject "wrong password"
codes | grep -qx "$code" || reject "wrong code"
