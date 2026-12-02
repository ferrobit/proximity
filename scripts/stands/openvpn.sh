#!/usr/bin/env bash
# External OpenVPN client of the stands: the stock openvpn binary in a stand_box container
# (scripts/stands mounted at /stands), driven through its management interface, so the
# one-time code is given the way a person types it into the static challenge.
# Usage (inside the container):
#   bash /stands/openvpn.sh connect <config> <user> <password> <code> <mode> [timeout]
#       mode: challenge (SCRV1 answer to static-challenge), append (code after the password,
#       static-challenge removed from the config), plain (password only), none (no
#       user name and password); prints "connected <device> <address>" or "failed: <reason>"
#   bash /stands/openvpn.sh disconnect
#   bash /stands/openvpn.sh get <address> [port]   HTTP GET, prints the answer of the server
#   bash /stands/openvpn.sh log
set -uo pipefail
work=/tmp/openvpn
management=7505
failures='AUTH_FAILED|TLS Error|VERIFY ERROR|tls-crypt unwrap error|Exiting due to fatal error'
failures="$failures|Options error"

running() {
    local process
    process="$(cat "$work/openvpn.pid" 2> /dev/null)" && kill -0 "$process" 2> /dev/null
}

disconnect() {
    local process
    if process="$(cat "$work/openvpn.pid" 2> /dev/null)"; then
        kill "$process" 2> /dev/null
        for attempt in $(seq 50); do
            kill -0 "$process" 2> /dev/null || break
            sleep 0.1
        done
        rm -f "$work/openvpn.pid"
    fi
}

# NOTE: A line of the log starts with the date and the time.
reason() {
    local line
    line="$(grep -E "$failures" "$work/openvpn.log" | tail -n 1 | cut -d ' ' -f 3-)"
    if [ -z "$line" ]; then
        line="$(grep -v MANAGEMENT "$work/openvpn.log" | tail -n 1 | cut -d ' ' -f 3-)"
        line="no connection in $1 s, last line: $line"
    fi
    echo "$line"
}

answer() {
    local user="$1" password="$2" code="$3" mode="$4" secret="$2"
    if [ "$mode" = challenge ]; then
        secret="SCRV1:$(printf %s "$password" | base64 -w 0):$(printf %s "$code" | base64 -w 0)"
    elif [ "$mode" = append ]; then
        secret="$password$code"
    fi
    printf 'username "Auth" "%s"\npassword "Auth" "%s"\n' "$user" "$secret" >&3
}

connect() {
    local config="$1" user="$2" password="$3" code="$4" mode="$5" timeout="${6:-30}"
    local deadline=$((SECONDS + timeout)) answered=0 line=""
    disconnect
    mkdir -p "$work"
    if [ "$mode" = challenge ]; then
        cp "$config" "$work/client.conf"
    else
        grep -v '^static-challenge' "$config" > "$work/client.conf"
    fi
    : > "$work/openvpn.log"
    openvpn --config "$work/client.conf" --management 127.0.0.1 "$management" \
        --management-hold --management-query-passwords --writepid "$work/openvpn.pid" \
        --log "$work/openvpn.log" --daemon || {
        echo "failed: openvpn did not start: $(tail -n 1 "$work/openvpn.log")"
        return 1
    }
    until exec 3<> "/dev/tcp/127.0.0.1/$management"; do
        if [ "$SECONDS" -ge "$deadline" ]; then
            echo "failed: no management interface"
            disconnect
            return 1
        fi
        sleep 0.2
    done 2> /dev/null
    while [ "$SECONDS" -lt "$deadline" ]; do
        if grep -q 'Initialization Sequence Completed' "$work/openvpn.log"; then
            exec 3>&-
            local device
            device="$(grep -o 'TUN/TAP device [^ ]* opened' "$work/openvpn.log" | tail -n 1 |
                cut -d ' ' -f 3)"
            echo "connected $device $(ip -4 -o addr show dev "$device" | awk '{print $4}')"
            return 0
        fi
        if ! IFS= read -r -t 0.5 line <&3; then
            running || break
            continue
        fi
        line="${line%$'\r'}"
        case "$line" in
        '>HOLD:'*)
            printf 'hold release\n' >&3
            ;;
        ">PASSWORD:Need 'Auth'"*)
            if [ "$answered" = 1 ]; then
                break
            fi
            answered=1
            answer "$user" "$password" "$code" "$mode"
            ;;
        '>PASSWORD:Verification Failed'*)
            sleep 0.5
            break
            ;;
        esac
    done
    exec 3>&-
    echo "failed: $(reason "$timeout")"
    disconnect
    return 1
}

get() {
    timeout 5 bash -c 'exec 3<> "/dev/tcp/$0/$1" &&
        printf "GET / HTTP/1.0\r\nHost: %s\r\n\r\n" "$0" >&3 && tail -n 1 <&3' "$1" "${2:-80}" ||
        echo "error: no answer from $1"
}

case "${1:-}" in
connect)
    shift
    connect "$@"
    ;;
disconnect)
    disconnect
    ;;
get)
    get "$2" "${3:-80}"
    ;;
log)
    cat "$work/openvpn.log"
    ;;
*)
    echo "usage: $0 connect | disconnect | get | log" >&2
    exit 1
    ;;
esac
