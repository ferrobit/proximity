#!/usr/bin/env bash
# Checks which Docker Hub mirrors have the images of the Dockerfile, measures their speed and
# optionally writes them to the daemon.json of Docker ("registry-mirrors").
# Order written: mirrors with every image first, then mirrors with a part of them, fastest first
# inside each group. Docker tries the mirrors in this order and falls back to Docker Hub itself,
# so an image missing from one mirror is taken from the next one.
# All mirrors are checked at once; then the speed of each one is measured for LIMIT seconds.
# Usage: scripts/docker-mirrors.sh [--apply] [mirror ...]
# Environment: LIMIT (seconds of the speed test, 5), TIMEOUT (seconds of one request, 5).
set -euo pipefail

root=$(cd "$(dirname "$0")/.." && pwd)
limit=${LIMIT:-5}
timeout=${TIMEOUT:-5}
fast=(--connect-timeout 3 --max-time "$timeout")
apply=0
mirrors=()
for arg in "$@"; do
	case $arg in
	--apply) apply=1 ;;
	*) mirrors+=("${arg%/}") ;;
	esac
done
if [ ${#mirrors[@]} -eq 0 ]; then
	mirrors=(
		https://registry-1.docker.io # Docker Hub itself, the baseline; never written to daemon.json
		https://mirror.gcr.io # Google: cache of popular Docker Hub images
		https://dockerhub.timeweb.cloud # Timeweb (Russia): Docker Hub proxy
		https://dockerhub1.beget.com # Beget (Russia): Docker Hub proxy
		https://noohub.ru # Noosoft (Russia): Docker Hub proxy
		https://huecker.io # Huecker (Russia): Docker Hub proxy
		https://docker.m.daocloud.io # DaoCloud (China): Docker Hub proxy
		https://hub-mirror.c.163.com # NetEase (China): Docker Hub proxy
	)
fi
# NOTE: The images are the default values of the "ARG *_IMAGE=" lines of the Dockerfile.
mapfile -t images < <(sed -n 's/^ARG [A-Z_]*IMAGE=\(.*\)$/\1/p' "$root/Dockerfile")
[ ${#images[@]} -eq 0 ] && { echo "No images found in $root/Dockerfile" >&2; exit 1; }
accept='application/vnd.oci.image.index.v1+json,application/vnd.docker.distribution.manifest.list.v2+json,'
accept+='application/vnd.oci.image.manifest.v1+json,application/vnd.docker.distribution.manifest.v2+json'
arch=$(uname -m)
case $arch in x86_64) arch=amd64 ;; aarch64) arch=arm64 ;; esac

json() { python3 -c "import json,sys; data=json.load(sys.stdin); $1"; }

# Prints "repository tag" of an image reference of Docker Hub.
split_image() {
	local name=${1%%:*} tag=latest
	[[ $1 == *:* ]] && tag=${1##*:}
	[[ $name == */* ]] || name=library/$name
	echo "$name $tag"
}

token_for() {
	local header=$1 repo=$2 realm service
	case $header in
	Bearer*) ;;
	*) return 0 ;;
	esac
	realm=$(sed -n 's/.*realm="\([^"]*\)".*/\1/p' <<<"$header")
	service=$(sed -n 's/.*service="\([^"]*\)".*/\1/p' <<<"$header")
	curl -fsS "${fast[@]}" "$realm?service=$service&scope=repository:$repo:pull" |
		json 'print(data.get("token") or data.get("access_token") or "")'
}

# Prints "token layer size" for the largest layer of the image for this architecture.
find_layer() {
	local host=$1 header=$2 repo=$3 tag=$4 token manifest digest auth=()
	token=$(token_for "$header" "$repo") || return 1
	[ -n "$token" ] && auth=(-H "Authorization: Bearer $token")
	manifest=$(curl -fsSL "${fast[@]}" "${auth[@]}" -H "Accept: $accept" "$host/v2/$repo/manifests/$tag") || return 1
	digest=$(json "print(next((m['digest'] for m in data.get('manifests', [])
		if m.get('platform', {}).get('architecture') == '$arch'), ''))" <<<"$manifest")
	if [ -n "$digest" ]; then
		manifest=$(curl -fsSL "${fast[@]}" "${auth[@]}" -H "Accept: $accept" "$host/v2/$repo/manifests/$digest") ||
			return 1
	fi
	json "layer = max(data['layers'], key=lambda l: l['size']); print('${token:--}', layer['digest'], layer['size'])" \
		<<<"$manifest"
}

daemon_config() {
	if [ -d /var/snap/docker/current/config ]; then
		echo "/var/snap/docker/current/config/daemon.json snap"
	elif docker context inspect 2>/dev/null | grep -q 'desktop-linux'; then
		echo "$HOME/.docker/daemon.json desktop"
	else
		echo "/etc/docker/daemon.json systemd"
	fi
}

# Prints "found marks|probe|reason" for one mirror.
check_mirror() {
	local mirror=$1 header found=0 marks='' probe='' reason='' image repo tag layer errors
	if ! header=$(curl -sSI "${fast[@]}" "$mirror/v2/" 2>&1); then
		for image in "${images[@]}"; do marks+=$(printf ' %-8s' -); done
		echo "0 $marks|-|unreachable: $(grep '^curl:' <<<"$header" | tail -n 1 | sed 's/^curl: ([0-9]*) //')"
		return
	fi
	header=$(tr -d '\r' <<<"$header" | sed -n 's/^[Ww]ww-[Aa]uthenticate: //p' | tail -n 1)
	errors=$(mktemp)
	for image in "${images[@]}"; do
		read -r repo tag < <(split_image "$image")
		if layer=$(find_layer "$mirror" "$header" "$repo" "$tag" 2>"$errors"); then
			found=$((found + 1))
			marks+=$(printf ' %-8s' yes)
			# NOTE: The speed is measured on the largest layer among the images found.
			if [ -z "$probe" ] || [ "${layer##* }" -gt "${probe##* }" ]; then
				probe="$repo $layer"
			fi
		else
			marks+=$(printf ' %-8s' no)
			reason=$(tail -n 1 "$errors" | sed 's/^curl: ([0-9]*) //')
		fi
	done
	rm -f "$errors"
	echo "$found $marks|${probe:--}|$reason"
}

work=$(mktemp -d)
trap 'rm -rf "$work"' EXIT
results=()
header=$(printf '%-34s %10s' MIRROR SPEED)
for image in "${images[@]}"; do
	name=${image%%:*}
	header+=$(printf ' %-8s' "${name##*/}")
done
echo "Images of the Dockerfile ($arch): ${images[*]}"
echo "Checking ${#mirrors[@]} mirrors at once, then ${limit}s of speed test each..."
for index in "${!mirrors[@]}"; do
	check_mirror "${mirrors[index]}" >"$work/$index" &
done
wait
echo "$header"
for index in "${!mirrors[@]}"; do
	mirror=${mirrors[index]}
	IFS='|' read -r counts probe reason <"$work/$index"
	found=${counts%% *}
	marks=${counts#* }
	speed=0
	if [ "$probe" != - ]; then
		read -r repo token layer size <<<"$probe"
		auth=()
		[ "$token" != - ] && auth=(-H "Authorization: Bearer $token")
		# NOTE: curl exits with 28 at the time limit, the speed of the part received still counts.
		speed=$(curl -sSL --connect-timeout 3 --max-time "$limit" "${auth[@]}" -o /dev/null \
			-w '%{speed_download}' "$mirror/v2/$repo/blobs/$layer" 2>/dev/null || true)
		speed=${speed:-0}
	fi
	mbps=$(awk -v s="$speed" 'BEGIN { if (s > 0) printf "%.2f MB/s", s / 1048576; else print "-" }')
	printf '%-34s %10s%s' "$mirror" "$mbps" "$marks"
	[ "$found" -eq 0 ] && printf ' (%s)' "$reason"
	echo
	[ "$found" -gt 0 ] && results+=("$found $speed $mirror")
done
[ ${#results[@]} -eq 0 ] && { echo "No mirror answered" >&2; exit 1; }
ranked=$(printf '%s\n' "${results[@]}" | sort -k1,1nr -k2,2gr | awk '{ print $3 }' |
	grep -v '^https://registry-1\.docker\.io$' || true)
echo
echo "Order for daemon.json (all images first, then fastest): $(tr '\n' ' ' <<<"$ranked")"
if [ $apply -eq 0 ]; then
	echo "Run with --apply to write it to daemon.json and restart Docker."
	exit 0
fi
[ -z "$ranked" ] && { echo "No mirror has the images, nothing to write" >&2; exit 1; }
read -r config kind < <(daemon_config)
run=(sudo)
[ "$kind" = desktop ] && run=()
"${run[@]}" mkdir -p "$(dirname "$config")"
if [ -s "$config" ]; then
	"${run[@]}" cp "$config" "$config.bak.$(date +%Y%m%d%H%M%S)"
fi
{ "${run[@]}" cat "$config" 2>/dev/null || true; } | MIRRORS="$ranked" python3 -c '
import json, os, sys
text = sys.stdin.read().strip()
data = json.loads(text) if text else {}
data["registry-mirrors"] = os.environ["MIRRORS"].split()
print(json.dumps(data, indent=2))' | "${run[@]}" tee "$config.new" >/dev/null
"${run[@]}" mv "$config.new" "$config"
echo "Written: $config"
case $kind in
snap) sudo snap restart docker ;;
desktop) echo "Restart Docker Desktop to apply the mirrors." ;;
*) sudo systemctl restart docker ;;
esac
docker info 2>/dev/null | sed -n '/Registry Mirrors/,/^ [A-Z]/p'
