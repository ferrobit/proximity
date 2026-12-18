# Development

- [Project layout](#project-layout)
- [Prerequisites](#prerequisites)
- [Build](#build)
- [Run locally without Docker](#run-locally-without-docker)
- [UI development](#ui-development)
- [Screenshots](#screenshots)
- [Tests](#tests)
- [Test stands](#test-stands)
- [Code style](#code-style)
- [Updating bundled components](#updating-bundled-components)
- [Release checklist](#release-checklist)

## Project layout

```text
proximity/
├── cmd/proximity/          entry point (flags, env, `health` and `hook` subcommands)
├── internal/
│   ├── auth/               password hashing, session tokens, bootstrap administrator
│   ├── clock/              SNTP client, host clock check, Proximity's own time
│   ├── config/             model, validation, renames, JSON store, backup
│   ├── link/               outbound drivers, monitoring, routing tables, transparent capture
│   ├── router/             mihomo config generator, mihomo process, traffic tracker
│   ├── rules/              route parsing, normalization, consistency checks
│   ├── server/             HTTP API and control loop
│   ├── sites/              web server of static sites, file store, own CA
│   └── wgconf/             WireGuard / AmneziaWG config parser, vpn:// import
├── web/                    Vue 3 + Ant Design Vue UI (Vite); dist/ is built, embedded, not committed
├── scripts/
│   ├── proximity.sh        compose wrapper for Linux and macOS
│   ├── proximity.ps1       compose wrapper for Windows
│   ├── screenshots.sh      retakes the pictures of docs/images (make screenshots)
│   ├── screenshots/        its stand, sample data, headless browser script and npm packages list
│   ├── stands/             ready stands for end-to-end checks (see Test stands)
│   └── githooks/pre-commit make vet build before commit
├── docs/                   documentation and screenshots
├── AGENTS.md               notes for AI agents: what failed and what to do instead
├── Dockerfile              multi-stage image build
├── docker-compose.yml          Linux, host network, transparent capture
├── docker-compose.bridge.yml   macOS / Windows / Linux without capture
├── Makefile                    only includes makefile.mk
└── makefile.mk                 all make targets
```

## Prerequisites

| Tool | Version |
|---|---|
| Go | 1.27.4 (`toolchain` in `go.mod`; an older `go` downloads it itself) |
| Node.js | 22 |
| rsync | any, for `make` |
| Docker | with Compose v2, for the image |
| A Chromium-based browser | Chrome, Chromium, Brave, Thorium, Edge, Vivaldi or Yandex Browser, for `make screenshots` |
| `/dev/net/tun` for Docker | for `make screenshots`: the stand runs a VPN tunnel |
| For running tunnels locally | `ip` (iproute2), `ping`, `openvpn`, `amneziawg-go`, `awg`, `oathtool`, root or `CAP_NET_ADMIN` |

## Build

Everything `make` builds, downloads or caches goes to `../proximity-build` — a folder
next to the repository (override with `make BUILD=/path`). The repository itself is only
read: `make` copies it with `rsync` (without `.git`, `docs`, `bin`, `web/node_modules`,
`web/dist`) and works on the copy.

```
proximity-build/
├── source/          copy of the repository; web/node_modules and web/dist live here
├── bin/proximity    the binary
├── cache/           Go build and module caches, npm cache (GOCACHE, GOMODCACHE, npm_config_cache)
├── tmp/             TMPDIR / GOTMPDIR of builds and tests
├── screenshots/     node_modules of make screenshots
└── coverage.out     make cover
```

```bash
make web      # sync + npm ci (only when package-lock.json changed) + vite build
make build    # sync + CGO_ENABLED=0 go build → ../proximity-build/bin/proximity
make all      # both
make vet      # gofmt -l + go vet
make test     # go test ./...
make cover    # go test with coverage
make dev      # Vite dev server on the copy; edits are synced every second
make clean    # remove ../proximity-build
make image    # docker image only
make up       # build image and start the container
make logs     # follow container logs
make screenshots   # retake the pictures in docs/images
make screenshot <picture>   # retake one picture
make stand-security   # end-to-end checks of the OpenVPN inbound security
make stand-config     # end-to-end check of a start with a damaged configuration
make stand-capture    # end-to-end checks of TCP and ping of a host with transparent capture
make stand-dns        # end-to-end checks of DNS: which server is asked and where the query leaves
make stand-logs       # end-to-end checks of clearing the logs: the button and Start / Restart
make stand-hits       # end-to-end checks of the route hit counters and their chart
make stand-tools      # end-to-end checks of the page Tools (address check and ping)
make stand-latency    # latency benchmark: curl directly vs Proximity, stages per way
make stand-openvpn-client  # a stock OpenVPN client against the OpenVPN inbounds
make stand-openvpn-server  # OpenVPN outbounds against a stock OpenVPN server
make stand-latency-paths   # time of a request through every inbound, route and outbound
make stand-recovery        # loss and return of the far side of the outbounds
make down     # stop
```

`web/dist` is **not** committed: only the empty placeholder `web/dist/.gitkeep` is, so
`go build`, `go vet` and `go test` work without Node.js (also when run by hand or by the
IDE). Such a binary answers the web UI with *503 web UI is not built*; `make all` builds
one with the UI.

The Docker image does not use the local `web/dist` at all (`.dockerignore` excludes it):
the `web` stage of the `Dockerfile` runs `npm ci` and `vite build` inside the builder and
the `build` stage embeds the result. `docker compose build` / `make up` never change
files in the working tree.

`vite build` writes a gzip twin `name.gz` (level 9) next to every script, style and
picture of `dist/assets` larger than 1 KB. The server sends the twin with
`Content-Encoding: gzip` and `Vary: Accept-Encoding` when the browser accepts gzip, the
original file otherwise; nothing is compressed at run time. The main script is 1.6 MB,
0.46 MB over the wire.

### Docker Hub mirrors

The image is built from Docker Hub images (the `ARG *_IMAGE` lines of the `Dockerfile`).
When Docker Hub is slow or blocked, Docker can pull them through mirrors listed in
`registry-mirrors` of its `daemon.json`. `scripts/docker-mirrors.sh` (Linux) keeps that list
up to date:

```bash
scripts/docker-mirrors.sh                      # check every mirror, change nothing
scripts/docker-mirrors.sh --apply              # also write the list and restart Docker
LIMIT=15 scripts/docker-mirrors.sh             # longer speed test (seconds per mirror, 5)
scripts/docker-mirrors.sh https://mirror.example   # check only the mirrors given
```

| Step | What happens |
|---|---|
| Images | read from the `Dockerfile`, so a changed or new image is checked without editing the script |
| Check | all mirrors at once; a mirror that does not answer within 3 s is *unreachable*, one request takes at most `TIMEOUT` seconds (5) |
| Table | one column per image: `yes` when the mirror has it for this architecture |
| Speed | measured on the largest layer found, one mirror after another so they do not share the line |
| `--apply` | writes the mirrors that have at least one image: those with every image first, then the rest, fastest first in each group |

Docker tries the mirrors in this order and falls back to Docker Hub itself, so an image
missing from one mirror comes from the next. The old `daemon.json` is kept as
`daemon.json.bak.<date>`; `/etc/docker` (systemd), the snap package and Docker Desktop
are recognized. Mirrors come and go: run the script again when pulls get slow or fail, and
add new candidates to the `mirrors` list at the top of the script (one per line, with a
comment saying whose mirror it is). A mirror with a path (`cr.yandex/mirror`,
`public.ecr.aws/docker`) cannot be used in `registry-mirrors`, and registries that are not
Docker Hub mirrors (`quay.io`, Red Hat) do not have the images.

Optional pre-commit hook (`make vet build`; no UI build):

```bash
git config core.hooksPath scripts/githooks
```

## Run locally without Docker

The binary needs `mihomo` and, for tunnels, root privileges and the helper tools.

```bash
make all
sudo ../proximity-build/bin/proximity \
  --listen 127.0.0.1:8899 \
  --config /tmp/proximity/config \
  --run /tmp/proximity/run \
  --geodata /path/to/geodata \
  --mihomo /path/to/mihomo
```

Without `PROXIMITY_NETWORK=host` Proximity works in bridge mode: no transparent capture,
programs use the proxy port. Install `libfaketime` too (Debian/Ubuntu package
`libfaketime`): OpenVPN needs it when the host clock is wrong.

> [!NOTE]
> The screenshots in this repository are taken by `make screenshots` from a stand of two
> containers: real mihomo, a real OpenVPN tunnel, SOCKS5/HTTP proxies and generated
> traffic, see [Screenshots](#screenshots). Host names like `corp.example` are
> placeholders.

## UI development

```bash
make dev           # Vite dev server on http://localhost:5173; /api is proxied to http://127.0.0.1:8899
```

`make dev` runs Vite in `../proximity-build/source/web` and copies changed files from the
repository every second, so edits in `web/src` reload the page. Run the Go binary on port
8899 at the same time. Main files:

| File | Purpose |
|---|---|
| `src/App.vue` | layout, header statistics, navigation, sign-in and first-run dialogs, theme |
| `src/api.js` | fetch wrapper, session state, role helpers |
| `src/antd.js` | the Ant Design Vue components that the templates use; only these are registered and bundled. A new `<a-…>` tag needs its component here, `antd.test.js` checks both ways |
| `src/views/*.vue` | one view per section: `Dashboard.vue` has the Overview, Connection map, Outbounds and Unreachable routes tabs, `Routes.vue` shows `Fallbacks.vue` at the bottom, `Settings.vue` shows `Users.vue` as its third section; `OutboundDialog.vue`, `InboundDialog.vue`, `RouteDialog.vue` and `FallbackDialog.vue` are the editors, shared by the section pages and the connection map |
| `src/components/ConnectionMap.vue` | connection map: rendering, hover highlight, popups, edit dialogs, zoom, fit to screen and full screen |
| `src/components/RuleEditor.vue` | route parameters editor: highlighting overlay, line numbers, load, save and sort |
| `src/components/logSyntax.js` | log line parser for `LogView.vue`: time stamp, severity, IP addresses, quoted text, level words, links |
| `src/components/RulePreview.vue` | highlighted, numbered list of the generated router rules with **Copy** |
| `src/components/CodeEditor.vue`, `vpnSyntax.js` | text editor with line numbers and a highlighting overlay for OpenVPN configurations, AmneziaWG / WireGuard configurations, PEM keys and certificates and pushed routes; used in the outbound and inbound dialogs and the client configuration preview |
| `src/components/ConfigView.vue`, `configSyntax.js` | generated mihomo configuration: JSON and YAML (js-yaml) views with line-based highlighting (keys, strings, numbers, addresses, domains, targets, rules, secrets), **Hide passwords**, **Copy** and **Save** |
| `src/components/ruleSyntax.js` | tokenizers for route parameters and generated router rules, the sort used by the editor |
| `src/components/rule-colors.css`, `ruleTheme.js` | token colors for the light and dark themes shared by the editor and the preview |
| `src/clipboard.js` | copy to the clipboard with a fallback for plain HTTP (no secure context) |
| `src/states.js` | state colors shared by the connection map, state badges and tables: state → tone (`good`, `busy`, `warn`, `bad`, `off`), tone → theme token, row classes; `components/TonePalette.vue` publishes the tones as CSS variables `--tone-*` for the current theme |
| `src/components/topology.js` | builds the map graph from the API data and lays it out in columns (pure functions) |
| `src/components/TrafficChart.vue` | dependency-free SVG throughput chart |
| `src/components/ConnectionsChart.vue` | dependency-free SVG chart of active connections |
| `src/components/history.js` | shared `/api/history` loader for both Dashboard charts |
| `src/components/LogView.vue` | auto-refreshing, auto-scrolling log view |

## Screenshots

```bash
make screenshots                                    # all 30 pictures of the documentation
make screenshots ONLY=static                        # dialogs only, no traffic wait
make screenshot outbound-monitoring                 # one picture
make screenshot outbound-monitoring inbound-users   # some pictures
```

`make screenshot <picture> ...` takes the pictures named after the goal; a picture is
named as its file in `docs/images`, `.png` may be omitted, `static` and `live` name the
two groups. `make screenshots` takes all pictures or those of `ONLY`. Both run
`scripts/screenshots.sh` (it also works by itself, with the picture names as arguments).

The script builds the image `proximity-screenshots` from the working tree and starts a
throwaway stand in its own Docker network (`10.213.77.0/24`):

| Container | Role |
|---|---|
| `proximity-screenshots` | the instance in the pictures; the UI, the proxy port and the SOCKS5 inbound are published on free ports of `127.0.0.1` |
| `proximity-screenshots-peer` | a second instance that plays the far side: its SOCKS5 inbound is `de.proxy.example:1080`, its proxy port is `us.proxy.example:3128`, its OpenVPN inbound is `vpn.corp.example:1194`, its web UI is every site that the traffic goes to, and it answers for `1.1.1.1:443`, the target of the connectivity checks |

Both instances get the sample data of `scripts/screenshots/seed.json` through the API
(outbounds, a fallback, routes, inbounds, users; the keys of the far-side VPN are fixed
there, so the client configuration is the same in every run). `stand.mjs` sends traffic
through the proxy port and the SOCKS5 inbound to names that the routes send to different
outbounds; all names are aliases of the far side, so nothing leaves the stand. A headless
browser then opens every page and dialog. The stand is removed at the end; a running
Proximity and its settings are not touched.

Every picture is compared with the file in `docs/images` pixel by pixel. A file is written
only when the pixels changed (`updated`) or the file did not exist (`new`); the same
picture in other bytes (another browser version, added metadata) is left as it is
(`unchanged`), so Git sees only real changes. The pictures are 2x.

| Group | Pictures | Behaviour |
|---|---|---|
| `static` | `outbound-general`, `outbound-socks5`, `outbound-http`, `outbound-host`, `outbound-openvpn`, `outbound-openvpn-auth`, `outbound-monitoring`, `outbound-amneziawg`, `inbound-openvpn`, `inbound-users`, `inbound-export`, `route-dialog`, `route-editor-ip`, `fallback-dialog`, `router-config`, `static-dialog` | dialogs; the page behind is hidden, the same UI gives the same pixels on the same machine |
| `live` | `setup`, `dashboard`, `dashboard-dark`, `throughput`, `connection-map`, `connection-map-dark`, `connection-map-popover`, `outbounds`, `outbounds-dark`, `outbound-add-menu`, `outbound-log`, `routes`, `fallbacks`, `inbounds`, `statics`, `settings` | states, traffic, time and logs: differ in every run, so every run rewrites them |

Live pictures wait until the stand has 5 minutes of traffic (the charts show 5 minutes),
so a full run takes about 7 minutes; the static group takes about 1.5 minutes. Fonts
differ between machines, so the first run on another machine rewrites all pictures.
`logo-dark.png`, `logo-light.png`, `social-preview.png` and the `.svg` files are drawn by
hand and are not taken by the script.

The logo has two pictures: `logo-dark.svg` (dark tile, for light pages) and
`logo-light.svg` (light tile, for dark pages), each with a 500 px `.png`. Their colors are `logoColors` in `web/src/logo.js`: the header logo takes the light
picture in a dark theme, `web/public/favicon.svg` holds both and switches by
`prefers-color-scheme`, the README picks one with `<picture>`. `web/src/logo.test.js` checks
that the files and the colors agree.

A new picture is one line in the `shots` list of `scripts/screenshots/screenshots.mjs`
(its kind is one of the functions in `takers`) and, when it needs other data, an entry in
`seed.json`.

The browser is looked up by name in `PATH`, as `which` does: `google-chrome`, `chromium`,
`chromium-browser`, `brave-browser`, `brave`, `thorium-browser`, `microsoft-edge`, `vivaldi`,
`yandex-browser` and their `-stable` / `-beta` names, in this order (the full list is
`browsers` in `browser.mjs`). When none is in `PATH`, the usual install paths are tried
(`/opt/...`, `/snap/bin`, `/Applications` — the list `applications`). The script checks the
browser before the image build. Any other browser on the Chromium engine works through
`CHROME`.

| Variable | Meaning |
|---|---|
| `PROXIMITY_IMAGE` | use this ready image instead of building one |
| `CHROME` | name or path of the browser to use instead of the one found |
| `SCREENSHOT_TRAFFIC` | seconds of traffic before the live pictures (default 300) |
| `SCREENSHOT_SUBNET` | subnet of the stand (default `10.213.77.0/24`) |
| `SCREENSHOT_NETWORK` | use this existing Docker network instead of creating one |
| `SCREENSHOT_OUTPUT` | folder for the pictures (default `docs/images`) |
| `SCREENSHOT_TOOLS` | folder for `node_modules` (default `../proximity-build/screenshots`, `make` follows `BUILD`) |

> [!NOTE]
> A picture that must have changed because the code or the layout of its dialog changed
> may be replaced right away: there is no need to open the new picture and to compare it
> with the old one. Look at a picture only when it is not clear whether it had to change.

## Tests

```bash
make test     # go test ./...
make cover    # with coverage per package; profile in ../proximity-build/coverage.out
make coverage-docs    # the same, then scripts/coverage.sh writes the numbers into the documents
go test -race ./...   # by hand: uses the default Go caches
```

The header of `README.md` (two badges and a line), the first line of
[Project status](status.md) and the table below show the number of tests and the coverage. Run `make coverage-docs` after every
change of the Go code: it replaces these numbers and changes nothing else.

Current state (version 1.2.0): **237 tests, all passing, 94.1% total statement coverage.**

| Package | Coverage |
|---|---|
| `cmd/proximity` | 81.5% |
| `internal/auth` | 94.1% |
| `internal/clock` | 96.5% |
| `internal/config` | 96.8% |
| `internal/geoip` | 91.7% |
| `internal/link` | 91.6% |
| `internal/router` | 97.7% |
| `internal/rules` | 99.1% |
| `internal/server` | 93.0% |
| `internal/sites` | 89.8% |
| `internal/tools` | 90.3% |
| `internal/wgconf` | 97.8% |

Tests use fake tools (`ip`, `openvpn`, `iptables`, `ping` …) and a fake mihomo, so they run
without root and without network access. `TestManager_Inbounds` binds one free TCP port in
7800…7898 on the loopback address. Assertions use `testify/require`.

## Test stands

A stand is a ready environment for end-to-end checks: throwaway containers in their own
Docker network (`10.213.78.0/24`), started with one command and removed at the end. A
stand does not use the host network and does not touch a running Proximity.

```bash
make stand-security                     # stand "pair": 16 checks, about 1 minute
make stand-tunnel                       # stand "pair": 24 checks, about 20 seconds
make stand-reload                       # stand "reload": 10 checks, about 25 seconds, needs a browser
make stand-config                       # stand "broken-config": 17 checks, about 5 seconds
make stand-capture                      # stand "capture": 29 checks, about 45 seconds
make stand-dns                          # stand "dns": 40 checks, about 1.5 minutes
make stand-logs                         # stand "logs": 21 checks, about 40 seconds
make stand-hits                         # stand "hits": 14 checks, about 30 seconds
make stand-tools                        # stand "tools": 23 checks, about 40 seconds
make stand-latency                      # stand "latency": 23 checks, about 30 seconds
make stand-openvpn-client               # stand "openvpn-client": 23 checks, about 3 minutes
make stand-openvpn-server               # stand "openvpn-server": 22 checks, about 4 minutes
make stand-latency-paths                # stand "latency-paths": 29 checks, about 1.5 minutes
make stand-recovery                     # stand "recovery": 26 checks, about 6 minutes
bash scripts/stands/pair/stand.sh up    # only start the stand; "down" removes it
```

| Stand | What it is | Checks |
|---|---|---|
| `pair` | two linked instances: `proximity-stand-a` (client side) and `proximity-stand-b` (server side, also answers for `1.1.1.1:443`) | `make stand-security` (`security.sh`): single use of one-time codes, rejection of an old client certificate, ping of clients. `make stand-tunnel` (`tunnel.sh`): default network and MTU of a new inbound, the route of *Receive routes* (appears, follows the connection, can be moved, keeps its place after a restart), the token after a restart of the inbound, a disabled user, the instance mark |
| `reload` | one instance on the fixed port `127.0.0.1:18899` (`STAND_PORT`) and a headless browser with its page open; uses the browser and the node modules of the screenshots | `make stand-reload` (`check.sh`): after a restart of the container the page warns that unsaved changes are lost and reloads itself in 5 seconds, also with an open dialog; "Reload now" reloads at once |
| `broken-config` | one instance started with the damaged `config.json` of the stand | `make stand-config` (`check.sh`): what is dropped, what is kept, the copy of the file, the report and its dismissal |
| `capture` | a "host" (a network namespace with `rp_filter=1` and its default route via `proximity-stand-wan`), Proximity in its network with capture on (`PROXIMITY_NETWORK=host`), an exit instance with SOCKS5 and OpenVPN inbounds, an AmneziaWG server (`proximity-stand-awg`), a local time server and the "Internet" `proximity-stand-wan` that owns `1.1.1.1` (route `IP-CIDR` to SOCKS5), `1.1.1.2` (no route), `1.1.1.3` (route to OpenVPN) and `1.1.1.4` (route from the `AllowedIPs` of AmneziaWG) and counts the packets by source | `make stand-capture` (`check.sh`): TCP of each address leaves where its route says; ping of the SOCKS5 route does not leave and gets no false answer, ping without a route gets real answers, ping of the tunnel route goes through the tunnel; the AmneziaWG outbound connects with its obfuscation, *Receive routes* adds the networks of `AllowedIPs` first and switches the route off when the outbound stops, TCP and ping of that route go through the tunnel; the default target SOCKS5 drops ping, the default tunnel carries it and LAN ping stays on the LAN; *Keep ping of the host on its routes* off removes everything |
| `dns` | the "host" of `capture` like a systemd-resolved desktop (`nameserver 127.0.0.53` and the stub `stub.py` there, asking `1.1.1.1`), Proximity in its network with capture on (it sees the stub in `/etc/resolv.conf` and `1.1.1.1` in `/run/systemd/resolve/resolv.conf`), an exit instance with two SOCKS5 inbounds (with and without UDP) and an OpenVPN inbound, the "Internet" `proximity-stand-wan` with `1.1.1.1` (the resolver of the system), `1.1.1.53` (the DNS server given to the outbounds, also DoT and DoH with a certificate made by `openssl` and trusted through `SSL_CERT_FILE`), `1.1.1.2` and `1.1.1.80` (an HTTP proxy, `proxy.py`), and `proximity-stand-dns`: a DNS server on both addresses (`server.py`) that prints every query with the address and transport | `make stand-dns` (`check.sh`): outbounds whose servers are given by name (`exit.stand.test`, `vpn.stand.test`) connect, the `remote` is replaced by the real address, the server name of a proxy is never asked through the proxy (the pin in `nameserver-policy`), the time servers are resolved by the router, an application gets a placeholder address; the domain of a route is asked from the server of its outbound through the outbound (UDP, TCP for a proxy without UDP, the far side of a tunnel, the exit *Host*), the default servers of Settings and the DNS of the default target; a DNS server of the tunnel given by name is resolved through the tunnel into `hosts` and answers over TLS, DoT through SOCKS5, DoH through the HTTP proxy, keyword and regex routes, the health check of a fallback, a name through the tunnel to a Proximity inbound gets a real address and the inbound hijacks only `198.18.0.2:53`; the router asks `1.1.1.1` and never the stub, the tunnel resolves its `remote` again after a restart, the host's DNS queries reach the TUN through the DNAT chain `PROXIMITY-DNS` and the TUN of the capture hijacks only `198.18.0.2:53`; the answers pass `rp_filter=1`; no warnings |
| `logs` | one instance with a HOST outbound and a SOCKS5 inbound, and a headless browser (the tools of the screenshots) | `make stand-logs` (`check.sh`): Start and Restart empty the log with the setting on (default), keep it with the setting off; a Start of a running service changes nothing; the restart of the container keeps the logs; the button **Clear** of the log window of an outbound and of an inbound (with its confirmation) empties the window and the log on the server, and the log stays empty after a restart of the container; Settings show the saved value of the checkbox |
| `hits` | one instance with its proxy port `7899` published, and a headless browser (the tools of the screenshots) | `make stand-hits` (`check.sh`): requests through the HTTP proxy of the router to `one.test` (route *One*), `*.two.test` (route *Two*) and another name; the counts per route and for *Everything else*, the time of the last hit, the history samples, a reload of the router configuration neither loses nor repeats hits, the counts after a restart of the container, the chart on the dashboard, the chart and the **Hits** column of the Routes page, the reset |
| `tools` | a web server `web.tools.test:8080`, an exit instance with an anonymous SOCKS5 inbound, the checked instance with HOST 1 and SOCKS5 1 (to the exit, DNS `tcp://127.0.0.11` through it) and the route `tools.test` → SOCKS5 1, and a headless browser | `make stand-tools` (`check.sh`): the address check (route and rule, chain, router answer, every outbound connects, DNS of SOCKS5 1 through it, closed port closed by the far side, unknown name, URL, address without DNS), the ping (ICMP through DIRECT and HOST 1, TCP through SOCKS5 1, an absent address), a viewer is refused, the page (menu order, the path, the ping map) and the pictures `tools-lookup.png`, `tools-ping.png` |
| `latency` | a web server `web.latency.test` / `slow.latency.test` / `other.latency.test` (the last one is not in its certificate; HTTP `8080`, HTTPS `8443` with an own CA through `SSL_CERT_FILE`; `/delay/<ms>`, `/bytes/<count>`), a SOCKS5 server that waits `LATENCY_SOCKS_DELAY` ms (40) before it connects, the checked instance with SOCKS5 1 and the route *Slow* (`slow.latency.test`) to it, and `curl` in a container | `make stand-latency` (`check.sh`): the same HTTPS request `LATENCY_RUNS` times (10) with `curl` directly and through the proxy port (prints both, the router may add at most `LATENCY_LIMIT` ms, 15), then **Latency by stage**: route, chain, every way answers, the router reports its connections, the server delay lands in *wait*, the far proxy delay in *connect*, the stages add up, the tool agrees with `curl`, route *Slow* pays the proxy delay, a trusted certificate has no note and a certificate of another name is only a note (the run is measured), plain HTTP has no TLS stage and the whole body, a closed port, only HTTP and HTTPS; prints the stage tables as a benchmark |
| `openvpn-client` | the checked instance with OpenVPN inbounds UDP `7800` and TCP `7801` (users alice and bob, one-time codes, pushed route `1.1.1.0/24`), a SOCKS5 outbound to an exit instance (route `1.1.1.2/32`), a box with the stock `openvpn` of the image driven by `openvpn.sh` through its management interface, the echo "Internet" on `1.1.1.1` and `1.1.1.2` | `make stand-openvpn-client` (`check.sh`): the exported configuration has the static challenge and the keys; the client connects over UDP and TCP with the code typed into the static challenge and with the code after the password; the server lists it and counts its traffic; the pushed route leads into the tunnel; ping of the server end; traffic leaves DIRECT from the server or through the SOCKS5 exit; refused: wrong password, wrong code, password without a code, unknown and disabled user, a client certificate of a foreign CA, a foreign `tls-crypt` key, a server of a foreign CA |
| `openvpn-server` | the checked instance (proxy port `7899` published), a box with three stock OpenVPN servers (`server.sh`: UDP and TCP `1194`, UDP `1195` with a dynamic challenge; `verify.sh` checks the password and the code with `oathtool`; keys made by `POST /api/inbounds/generate`), the echo "Internet" on `1.1.1.1` and `1.1.1.5` | `make stand-openvpn-server` (`check.sh`): outbounds connect with the static challenge, the code after the password, TCP, the dynamic challenge and an encrypted client key; each gets the pushed route `1.1.1.0/24` and its traffic leaves through the server; wrong password, wrong one-time key, wrong key password, a server of a foreign CA and a foreign `tls-crypt` key end as `failed` |
| `latency-paths` | the checked instance with SOCKS5, OpenVPN UDP and TCP inbounds and SOCKS5 and OpenVPN outbounds to an exit instance (routes `1.1.1.2` and `1.1.1.3`, the rest DIRECT), boxes with stock OpenVPN clients, the echo "Internet"; the requests come from `measure.mjs` in a `node:22-alpine` container in the network of a box | `make stand-latency-paths` (`check.sh`): every path (none, HTTP proxy, SOCKS5 in, OpenVPN UDP / TCP in × DIRECT, SOCKS5 out, OpenVPN out) passes all requests and leaves from the expected exit, its median overhead stays below `PATHS_LIMIT` (50 ms); prints median, p90, connect and first byte. `PATHS_SAMPLES`, `PATHS_DELAY` (netem delay of the "Internet"), `PATHS_REPORT` (JSON) |
| `recovery` | the checked instance (proxy port `7899` published) with outbounds Proxy (SOCKS5), Monitored (OpenVPN with monitoring) and Keepalive (OpenVPN, keepalive 2 / 10 s) to an exit instance, 2 attempts 2 s apart, recovery series every 5 s; the echo "Internet" | `make stand-recovery` (`check.sh`): the link is cut silently and restored, the far side restarts, the far side freezes (`docker pause`), the router restarts; every outbound notices the loss, comes back and carries traffic again; prints the times. 10 checks fail until the OpenVPN and proxy issues of `TODO.md` are fixed |
| screenshots | two linked instances with sample data and traffic, see [Screenshots](#screenshots) | — |

`scripts/stands/lib.sh` holds the common parts (image, network, instance, removal, the
echo "Internet" `stand_wan` that answers with the address of the client, `stand_box`),
`lib.mjs` the helpers of the check scripts (API client, `docker`, `PASS` / `FAIL` lines;
the exit code is 0 only when all checks passed). Variables: `PROXIMITY_IMAGE` (use a
ready image instead of building `proximity-stand`), `STAND_SUBNET`, `STAND_KEEP=1` (leave
the stand running, the UI addresses are printed), `STAND_OFFLINE=1` (no Internet: a small
time server, `time/server.py`, answers for the default NTP servers, because OpenVPN
starts only with checked time). A new kind of check gets its own stand in
`scripts/stands/<stand>/` and a line in `AGENTS.md`.

## Code style

- `gofmt` only; no other formatters.
- Errors are wrapped at every level: `fmt.Errorf("failed to <verb> <object> '%v': %w", name, err)`.
- Full-word identifiers (`index`, `outbound`, `result`), no single-letter names.
- No comments except `// NOTE:` and `// TODO:` where the reason is not obvious.
- Tests: `Test<API>_<Case>`, `require` from testify, sub-cases as plain `{ … }` blocks.

## Updating bundled components

Versions are build arguments in the `Dockerfile`:

| Argument | Current |
|---|---|
| `MIHOMO_IMAGE` | `metacubex/mihomo:v1.19.34` |
| `AWG_GO_VERSION` | `v3.1.20260828` |
| `AWG_TOOLS_VERSION` | `v3.1.20260812` |
| `GO_IMAGE` | `golang:1.27.4-bookworm` |
| `NODE_IMAGE` | `node:22-bookworm-slim` |
| `BASE_IMAGE` | `debian:bookworm-slim` |

Override without editing the file:

```bash
docker compose build --build-arg MIHOMO_IMAGE=metacubex/mihomo:v1.19.35
```

GeoIP/GeoSite databases come from the mihomo image and are copied into the settings folder
only if missing; delete `mihomo/geoip.metadb` and `mihomo/geosite.dat` there to pick up
new ones after an upgrade.

## Release checklist

1. `make vet test` — clean.
2. `make all` — the UI and the binary build without errors.
3. Bump `VERSION` in `makefile.mk`, `Dockerfile` and the default `PROXIMITY_VERSION` in the
   compose files.
4. Update [Project status](status.md) and screenshots if the UI changed
   (`make screenshots` retakes them).
5. `make up` on a clean settings folder: first-run dialog, one outbound of each type,
   transparent mode on Linux.
6. Tag the release.
