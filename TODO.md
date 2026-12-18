# TODO

## WireGuard

- [ ] **Stand `wireguard`: a real WireGuard server**
  - Checked on 2026-12-14 by unit tests and by `mihomo -t` (v1.19.35 on the user's machine,
    the image pins v1.19.34) on a generated config with one peer (PresharedKey, MTU,
    keepalive, IPv4 and IPv6) and with two peers; a broken key and a peer without
    `allowed-ips` fail that test, so mihomo really builds the proxies. Not checked: traffic
    through a real server (TCP, UDP, DNS of the configuration through the tunnel, a server
    given by name, two peers). A stand in `scripts/stands/wireguard/` with a userspace
    server (`wireguard-go` or `amneziawg-go` without the Amnezia keys, `awg setconf`) and
    curl through the proxy port.
- [ ] **WireGuard state check does not test the server**
  - The check only resolves the name of the first `Endpoint`: a dead server keeps the state
    `up`. A handshake of our own would take the session of mihomo over on the server (same
    key, the server switches to the newest session and endpoint). Test through mihomo
    instead: the probe listener (`router.Describe(...).Probe`) or `GET /proxies/<name>/delay`.
- [ ] **Picture `outbound-wireguard.png`**
  - The user guide section *WireGuard* has no picture (no Docker in the Remote Control shell
    for `make screenshot`); the add menu has nine types.
- [ ] **`make test-web` fails the two logo tests**
  - `sync` leaves `/docs` out of the build copy, and `web/src/logo.test.js` reads
    `docs/images/logo-*.svg`: *ENOENT*. `npm test` in `web/` of the tree passes. Found on
    2026-12-14.
- [ ] **`gofmt -l` lists `internal/server/server.go`**
  - The fields of `Server` after `lookupSystem` are not aligned at `90337b7`, so `make vet`
    prints the file. Found on 2026-12-14.
- [x] **WireGuard outbound**
  - Done 2026-12-14: new outbound type `wireguard` (UI *WireGuard*), a native mihomo proxy
    (`type: wireguard`, `udp: true`, no process, no interface) built from a WireGuard `.conf`
    (`config.WireGuardOptions.Setup`): `private-key`, the first IPv4 and IPv6 address of
    `Address` as `ip`/`ipv6`, `mtu`, `persistent-keepalive`; one peer in plain keys
    (`server`, `port`, `public-key`, `pre-shared-key`, `allowed-ips`), two and more as
    `peers` (each needs `AllowedIPs`). Every value mihomo reads is checked when saving; a
    configuration with AmneziaWG keys (`Jc`, `S1`…`S4`, `H1`…`H4`, `I1`…`I5`, …) is refused
    with a hint to the AmneziaWG outbound (`wgconf.AmneziaKeys`, also in the dialog).
    *Use DNS servers from configuration* as for AmneziaWG; no *Receive routes*. The dialog
    shares the AmneziaWG editor (upload, QR code, `vpn://`). The config is redacted below
    administrator, `PrivateKey`/`PresharedKey` masked in reports. State check: the name of
    the server is resolved (see above). Docs: user guide *WireGuard*, API, concepts,
    architecture, routes, DNS, troubleshooting, getting started, README. Tests:
    `TestAddOutbound_WireGuard`, `TestGenerate_WireGuard`, `TestManager_WireGuard`,
    `TestRedact_WireGuard`, `TestParse_PeersAndValues`, `web/src/wireguard.test.js`.

## SSH

- [ ] **Stand `ssh`: a real sshd in the Docker image**
  - Checked on 2026-12-14 only by unit tests (generated mihomo map, key and host key
    parsing) and in the UI of a local instance without mihomo. Not checked: mihomo 1.19.34
    against a real `sshd` (password, ed25519 and RSA keys, an encrypted key, a pinned and a
    wrong host key, `AllowTcpForwarding no`). A stand in `scripts/stands/ssh/` with
    `linuxserver/openssh-server` and curl through the proxy port.
- [ ] **SSH state check does not test the login**
  - The check is a TCP connection: a wrong password or key keeps the state `up`. An SSH
    handshake with the login (`golang.org/x/crypto/ssh`) would tell it, at the cost of one
    login in the server's log per check.
- [ ] **Picture `outbound-ssh.png`**
  - The user guide section *SSH* has no picture.
- [x] **SSH outbound**
  - Done 2026-12-14: new outbound type `ssh` (UI *SSH*), a plain mihomo proxy (`type: ssh`,
    TCP only: mihomo v1.19.34 `adapter/outbound/ssh.go` creates it with `UDP: false`):
    server, port (22), user name, password or private key (the text; mihomo would read any
    other value as a path) with passphrase, optional pinned host keys (`ssh-keyscan` lines
    accepted). The key, its passphrase and the host keys are parsed when saving
    (`golang.org/x/crypto/ssh`). Secrets are redacted below administrator and masked in
    reports. State check: TCP connection, like proxies. DNS of the outbound goes over TCP.
    Docs: user guide *SSH*, API, concepts, architecture, README. Tests: `TestAddOutbound_SSH`,
    `TestGenerate_SSH`, `TestManager_SSH`, `TestRedact_SSH`, `web/src/ssh.test.js`.

## Hysteria2

- [ ] **Stand `hysteria2`: a real server in the Docker image**
  - Checked on 2026-12-13 only by unit tests (generated mihomo map, a local QUIC server with
    and without Salamander for the state check). Not checked: mihomo 1.19.34 with the map
    against a real `apernet/hysteria` server (TCP and UDP through it, port hopping, BBR vs
    `up`/`down`, `sni`, `skip-cert-verify`), the dialog picture. A stand in
    `scripts/stands/hysteria2/`: server with password, a second one with Salamander, curl
    through the proxy port, a wrong password, a stopped server.
- [ ] **Hysteria2 state check does not test the password**
  - The check is a QUIC handshake (the password is asked after it, over HTTP/3): a wrong
    password keeps the state `up` and only connection errors show it. Test it through the
    probe listener of mihomo (`router.Describe(...).Probe`) or send the Hysteria2 auth
    request (`POST /auth`, `Hysteria-Auth`, answer 233) over HTTP/3 ourselves.
- [ ] **Picture `outbound-hysteria2.png`**
  - The user guide section *Hysteria2* has no picture.
- [x] **Hysteria2 outbound**
  - Done 2026-12-13: new outbound type `hysteria2` (UI *Hysteria2*), a plain mihomo proxy
    (`type: hysteria2`, `udp: true`, `alpn: [h3]`): server, port, port hopping (`ports`,
    `hop_interval`), password, Salamander obfuscation, SNI, skip certificate check, up/down
    Mbit/s (none: BBR). Passwords are redacted below administrator and masked in reports.
    The state check is a QUIC handshake with the server, wrapped in Salamander when on
    (`tools.Salamander`, BLAKE2b from `golang.org/x/crypto`, now a direct dependency). The
    dialog fills the fields from a `hysteria2://` / `hy2://` link (`web/src/hysteria2.js`).
    Docs: user guide *Hysteria2*, API, concepts, architecture, README. Tests:
    `TestAddOutbound_Hysteria2`, `TestGenerate_Hysteria2`, `TestManager_Hysteria2`,
    `TestSalamander_*`, `TestRedact_Hysteria2`, `TestMaskConfig_Secrets`,
    `web/src/hysteria2.test.js`.

## Static sites

- [ ] **Stand `static`: static sites in the Docker image**
  - Checked on 2026-12-13 and 2026-12-18 only outside a container (real mihomo 1.19.34,
    proxy port). Not checked: the image, transparent capture (fake-IP → site route →
    site), the connection map, a backup of a few MB through the UI. A stand in
    `scripts/stands/static/` with curl through the proxy port and through capture, HTTP
    with HTTPS off, HTTPS with the CA.
- [x] **Take `statics.png` and `static-dialog.png`**
  - Done 2026-12-18: the pictures are in `scripts/screenshots/screenshots.mjs`, the seed
    has two sites (`Docs` with HTTPS, `API stub` with a 503 JSON answer) and traffic to
    them; the user guide links them. Taken with `scripts/screenshots.sh` together with the
    other live pictures (`outbound-add-menu.png` now shows eight types).
- [x] **Statics: static sites as their own section**
  - Done 2026-12-18: sites left the outbounds and became the section *Statics* (next to
    Inbounds): `config.Statics` (`statics` in `proximity.json` and backups, version 12),
    `/api/statics` (list with statistics, add, update, delete, move,
    `DELETE /api/statics/{id}/statistics`). A table of sites (on/off, hosts, files,
    route state, requests, errors, refused TLS handshakes, bytes) and a dialog. Every
    site with hosts gets a provided route `Routes of <site>` (`DOMAIN-WILDCARD` of its
    hosts, target the site) at the top of Routes: movable, can be switched off, deleted
    with the site. HTTPS is a switch of the site, off by default: then the web server
    refuses TLS and the site answers plain HTTP only (a browser that tries `https://`
    first falls back to `http://`). Old `static` outbounds become sites on upgrade: the
    first site keeps the outbound ID, routes and the default target that pointed to it;
    fallbacks drop it. The static outbound type and the DNS exit to it are gone (closes
    the item about a DNS exit to a Static Sites outbound). mihomo gets one `http` proxy
    per site (user = site ID). Docs: user guide *Statics*, routes, API, concepts,
    architecture, README. Tests: `TestAddStatic_*`, `TestUpdateStatic_Route`,
    `TestOpen_StaticOutbounds`, `TestNormalizeStatic_Names`, `TestServer_Serves`,
    `TestServer_HTTPSOff`, `TestServer_Refuses`, `TestGenerate_Static`,
    `TestServer_Static`, `web/src/sites.test.js`, `web/src/format.test.js`.
  - Original task (voice): statics as a separate section like inbounds, outbounds and
    routes: a table of sites and the files bound to them, on/off, request statistics; an
    automatic route for each site at the top of Routes, movable; without a certificate
    the sites must work over HTTP, HTTPS optional.
- [x] **Static Sites outbound: Proximity serves files by host**
  - Superseded on 2026-12-18 by the section *Statics* (above).
  - Done 2026-12-13: new outbound type `static` (UI *Static Sites*): sites of hosts
    (`a.test`, `*.a.test`, `*`) with files (path, `*` for any other path, content type,
    status). mihomo gets an `http` proxy to the local web server of `internal/sites`
    (`127.0.0.1:<random>`, user `static<slot>`), which answers `CONNECT`, then serves the
    tunnel by `Host`/SNI: plain HTTP or TLS with certificates of an own CA (`static/ca.pem`,
    download on the tab or `GET /api/static/ca`). Bodies are kept by SHA-256 in
    `static/files/` (`POST /api/static/files`, up to 64 MB), the backup carries them
    (`files`), unused ones are removed after an hour. The dialog: hosts, files table, text
    editor, upload of files and of a folder (relative paths) into the folder of *Upload to*
    (`/assets/img/`). Docs: user guide *Static Sites*,
    API, concepts, architecture. Tests: `TestServer_Serves`, `TestServer_Refuses`,
    `TestServer_Store`, `TestAuthority_Kept`, `TestFindSite_Order`, `TestServer_Closed`,
    `TestAddOutbound_Static*`, `TestGenerate_Static`, `TestServer_Static`,
    `TestManager_Names` (driver), `web/src/sites.test.js`.
  - Original task (voice): a local HTTP server: a program resolves a host, the route sends
    it to Proximity, and every host gets its own static content; its config goes into
    mihomo so routing sends the traffic there; files cannot be a host folder (container).

## Fallbacks

- [x] **Built-in targets in a fallback**
  - Done: the outbound picker of the fallback dialog offers the same groups as
    *Everything else* without fallbacks: Built-in (`DIRECT`, `REJECT`) and Outbounds
    (`memberOptions` in `web/src/format.js`). `Fallback.validate` accepts `DIRECT` and
    `REJECT`; mihomo groups list them as they are. `GET /api/targets` counts `DIRECT` (and
    `REJECT` without health check) as an alive member; the connection map says "uses DIRECT".
    Tests: `TestAddFallback_BuiltinMembers`, `TestGenerate_BuiltinMembers`,
    `TestServer_Outbounds`, `web/src/format.test.js` (`make test-web`, 19).
- [x] **Retake `fallback-dialog.png` and `fallbacks.png`**
  - Done 2026-12-01 with `make screenshots`: the seed fallback "Streaming" ends with `DIRECT`
    (`scripts/screenshots/seed.json`), both pictures show it.

## UI themes

- [x] **Logo for light and dark themes**
  - Done: `docs/images/logo-dark.svg|png` (dark tile, replaces `logo.svg|png`) and
    `logo-light.svg|png` (light tile `#eaf7f6`, arcs `#0e9f97`, dot `#f59a23`). The header
    logo (`Logo.vue`, colors in `web/src/logo.js`) shows the light picture in dark themes;
    `favicon.svg` switches by `prefers-color-scheme`; the README uses `<picture>`.
    Tests: `web/src/logo.test.js` (`make test-web`, 23).
- [x] **Square icon-only buttons**
  - Done: small icon-only buttons were 24x30 (the width rule of Ant Design is more specific);
    the rules in `style.css` double `.ant-btn` and set `min-width`: 30x30 and 38x38.
- [x] **Drag and drop instead of ↑ ↓, outbound traffic, steady numbers, broken outbound badge**
  - Done: rows of Outbounds, Inbounds, Routes, Fallbacks and the outbound list of a fallback
    move by dragging the ⠿ handle (`web/src/rowDrag.js`); `move` accepts any non-zero
    `delta`, clamped (`config.moveItem`). Outbounds show traffic like Inbounds
    (`TrafficCell.vue`); traffic and rates use tabular digits with a fixed minimum width in
    tables, Dashboard and the header. The header badge turns red with ! when an enabled
    outbound is down or failed, yellow while one reconnects. Icon-only buttons in all themes
    are 30 px (small) and 38 px (default), with the icon centered.
- [x] **Retake the doc pictures with the theme menu button**
  - Done 2026-12-01: `make screenshots` retook all 31 pictures of the script (theme menu
    button, light logo in dark pictures, square buttons, Settings tabs).
- [x] **Retake `tools-*.png`; fix the "unknown name" check of stand `tools`**
  - Done 2026-12-01: a host captured by Proximity answered `nowhere.invalid` with fake-IP
    `198.18.0.82` through the Docker DNS; the checked instance now runs with
    `--dns <web container>`. `make stand-tools` retook both pictures.
- [ ] **Retake `themes.png` and `themes-menu.png` on a real stand**
  - Not taken by any script: they were taken in a sandbox (fake `ip` and `mihomo`, no traffic).
  - `themes.png` was taken again in the sandbox on 2026-12-03 (raised side menu of the dark
    themes, new logo); `themes-menu.png` is still the old one.
- [x] **Retake the pictures of the built-in dark theme**
  - Done 2026-12-05: `scripts/screenshots.sh dashboard-dark outbounds-dark connection-map-dark`
    in the sandbox took the three pictures with the new side menu (stand of two instances,
    300 s of traffic). The image was put together by hand on `ubuntu:24.04` without
    AmneziaWG (not needed: "AWG NL" is stopped in the pictures), see AGENTS.md "Sandbox".
- [x] **Built-in Dark: the side menu is nearly black on the black page**
  - Done 2026-12-05: the theme *Dark* (also behind *System*) was left out on 2026-12-03: its
    side menu `#001529` had contrast 1.14 against the page and looked black on a usual
    monitor. `proximityThemes` in `web/src/themes/catalog.js` gives it a side menu `#143543`
    (contrast 1.62 against the page, 1.30 against the header) through `raiseSider`, with the
    border and the mark of the other dark themes; the selected item keeps the primary color.
    `themes.png` taken again in the sandbox. Tests: `make test-web` (30).
- [x] **Dark themes: the side menu has the color of the page**
  - Done 2026-12-03: 19 of 23 bundled dark themes painted the side menu and the page alike
    (contrast 1.00), 2 more nearly alike (below 1.1). `raiseSider` in
    `web/src/themes/vscode.js` (used by `design.js` and by loaded VS Code themes) lifts the
    menu to contrast 1.22 against the page with a hint of the primary color, adds a border
    (`--sider-border`), a mark at the selected item (`--sider-accent`), and keeps the
    selected and hovered items and the texts readable on the new surface. Light themes, the
    built-in Dark and Human Interface Dark keep their colors; high contrast gets the border.
    Tests: `make test-web` (29).
- [x] **Themes of design systems and the theme menu**
  - Done: `web/src/themes/design.js` turns compact palettes into themes: Primer, Material 3,
    Fluent 2, Apple HIG, Atlassian, Geist, Catppuccin, Rosé Pine, Nord, Dracula, Tokyo Night,
    Facebook, X, LinkedIn (30 themes, light and dark). The menu groups them in submenus
    (Design systems, Community palettes, Social networks, Code editors). Syntax colors are
    darkened to contrast 3:1. `color-scheme: only light|dark` keeps Chrome forced dark away.
    Tests: `make test-web` (15).

## DNS

- [x] **Log where the DNS servers of the host come from**
  - Done: `link.HostServers` returns the file with the servers; the log says
    `DNS servers of the host: … (from <file>)` or `none (no usable server in …)` when the
    servers or the file change, and the Dashboard warning names the file too. So a log
    tells a stale copy of `/etc/resolv.conf` from a live list. Tests:
    `TestHostServers_Files`, `TestServer_SystemDNS`, `TestServer_HostCheck`. Docs: DNS,
    architecture, troubleshooting.
- [x] **Warn when the DNS servers of the host do not answer**
  - The user (2026-12-08): on a captured host DNS dies again and again, Tools shows DNS
    errors, the servers of the host are "lost"; only a new container helped. A stale server
    gave no warning: the Dashboard warned only when no server was found at all.
  - Done: while the host is captured and no default DNS servers are set, the server asks
    the servers of the host every 30 s through `DIRECT` (the routing mark of the router
    passes the capture; `watchHost`, `checkHost`, `tools.Ask`). When none of them answers
    within 5 s, the Dashboard warns *DNS servers of the host do not answer (…)*; the log
    gives the reason of each server. The warning goes away by itself at the first answer.
    Tests: `TestAsk_Answers`, `TestServer_HostCheck`. Docs: DNS, architecture,
    troubleshooting.
- [x] **Follow the DNS servers of a NetworkManager host**
  - Found 2026-12-08 (checked with Docker): a host mode container gets a copy of
    `/etc/resolv.conf` made when it starts. NetworkManager without systemd-resolved
    (Manjaro, Arch) writes the servers into that file itself, so after another Wi-Fi, a VPN
    of the host, a wake-up or a network that came up after Docker, Proximity kept asking
    the servers of the old network: every name failed until the container was recreated.
  - Done: `docker-compose.yml` mounts `/run/NetworkManager` (read-only); the host servers
    are taken from `/run/NetworkManager/no-stub-resolv.conf`, `/run/NetworkManager/resolv.conf`,
    `/etc/resolv.conf`, `/run/systemd/resolve/resolv.conf` — the first file with a usable
    server (`link.resolvConfs`; `PROXIMITY_RESOLV_CONF` goes first). Test:
    `TestDefaultTools_Environment`. Docs: DNS, architecture, troubleshooting.

- [x] **Stand `dns`: a host with a stub resolver on `127.0.0.53`**
  - The fix below was checked in network namespaces, not in the stand: the sandbox cannot
    build the image. Add a stub (`forwarder` to `1.1.1.1`) to `proximity-stand-host`, mount
    a resolved list into the capture container, check Tools and a VPN restart.
  - Done 2026-12-01: `proximity-stand-stub` (`stub.py`) answers on `127.0.0.53` of the host
    and asks `1.1.1.1`; the capture container sees the stub in `/etc/resolv.conf` and
    `1.1.1.1` in `/run/systemd/resolve/resolv.conf`. New checks: the router asks `1.1.1.1`
    and never `system`, the tunnel resolves its `remote` again after a restart, an
    application gets fake-IP through the stub, the DNAT chain `PROXIMITY-DNS`, the hijack of
    the capture TUN. The pin of the proxy server is `["1.1.1.1"]` now (it was `system`).
    First run: 39 of 40; the restart check counted the resolve lines, but a restart clears
    the log (`clear_log_on_restart`): it now waits for a new `since` and the line.
- [x] **Capture on a systemd-resolved host: the resolver `system` gets fake-IP from mihomo**
  - Done: while the host is captured the generator never writes `system`: the servers of the
    host stand in for it (`router.SystemServers`, `link.HostServers`): the first of
    `/etc/resolv.conf` and `/run/systemd/resolve/resolv.conf` (mounted by
    `docker-compose.yml`) with a usable address (not loopback, not fake-IP, no zone, up to
    3), else `1.1.1.1`, `8.8.8.8` and a warning. Used for `nameserver`, `default-nameserver`
    and the pins; the server rereads the files every 2 s and applies again on a change;
    **Tools** asks the same servers in place of `system`. Docs:
    [DNS](docs/dns.md#the-resolver-of-the-host), architecture, troubleshooting.
  - Cause (found 2026-12-01): in host mode the container copies the host `/etc/resolv.conf`
    (`nameserver 127.0.0.53`). mihomo `system` asked the stub, the stub asked its upstream,
    that query was captured (`dns-hijack any:53`) and mihomo answered it with fake-IP: every
    name failed, IP worked, a VPN could not resolve its `remote` again and stayed down until
    Proximity restarted.
  - Checked: unit tests (`TestHostServers_Files`, `TestGenerate_CaptureSystem`,
    `TestSystemServers_Capture`, `TestServer_SystemDNS`); the real binary with mihomo
    1.19.34 in two network namespaces with a stub on `127.0.0.53`: before — Tools got
    `198.18.0.7`; after — a real address, the list follows a changed
    `/run/systemd/resolve/resolv.conf` within 2 s, without it the fallback and the warning.

- [x] **DNS routing per outbound**
  - Done: every outbound has the tab **DNS**: its DNS servers (plain, `tcp://`, `tls://`,
    `https://`, `quic://`) and the exit of the queries (this outbound, Host, Router, another
    outbound or fallback). The domains of the `DOMAIN`, `DOMAIN-SUFFIX` and `GEOSITE` routes
    to an outbound are asked from its servers through it (`nameserver-policy`, `server#exit`),
    in the order of the routes. Default servers and their exit: **Settings → Router → DNS**;
    names without a route follow the DNS of the default target. Configuration version 10.
  - Classes: HOST, tunnels and SOCKS5 with UDP carry everything; SOCKS5 without UDP and HTTP
    carry no UDP (a server given by address is asked over TCP, `udp://` and `quic://` are
    skipped with a warning); an outbound that cannot carry DNS at all gets another exit.
  - mihomo mechanisms (checked with 1.19.34): `nameserver-policy` + the `#<proxy>` suffix are
    used, `#RULES` for the exit Router, `default-nameserver` for the names of DNS servers.
    `respect-rules`, `proxy-server-nameserver` and `direct-nameserver` are not needed: without
    them the names of proxy servers follow the policy, where the generator pins them.
  - Names of the configuration (a proxy server, an OpenVPN `remote`, an AmneziaWG `Endpoint`,
    a check target, a time server) are resolved by Proximity through the resolver of the
    router: they follow the same DNS routing, get a real address (an application gets
    fake-IP in transparent mode, before this a tunnel with a remote name could not connect
    there) and are never asked through their own outbound (the loop is cut by a pin).
  - Found on the way: with `rp_filter=1` the answers of DNS servers to the router were
    dropped (rule 5155 had no source); fixed.
  - Checked: unit tests and the stand `dns` (`make stand-dns`, 25 checks).
  - Original task:
  - Classify every outbound by DNS capability:
    - can carry UDP DNS (UDP-capable tunnels: WireGuard, OpenVPN, SOCKS5 with UDP ASSOCIATE, etc.);
    - TCP only (HTTP proxy, SOCKS5 without UDP) — needs DoH/DoT/DNS-over-TCP;
    - no DNS at all — must use another exit.
  - Define the DNS exit point for each DNS server: which outbound
    (Host, Router or a created outbound) a given upstream resolver is reached through.
  - Bind DNS routing to outbounds: queries for domains routed via outbound X
    should be resolved through X (or its configured fallback), so the resolver
    location matches the traffic exit (no DNS leaks, correct geo answers).
  - Check mihomo mechanisms and pick one:
    - `nameserver-policy` (per-domain/ruleset resolvers);
    - `#<proxy>` suffix on a nameserver URL (send the DNS query via a proxy);
    - `respect-rules` + `proxy-server-nameserver`;
    - `direct-nameserver`.
  - Decide how it fits with the existing fake-IP / DNS-hijack logic.
  - Expose it in the UI (Outbounds and/or Routes pages).


- [x] **Names of DNS servers follow the DNS routing**
  - `https://dns.corp.example/dns-query` on the DNS tab of a VPN outbound: the name of the
    server is resolved by the default servers (`default-nameserver`) or by the resolver of
    the system, not by the DNS of the VPN. Now: write the address. An idea: resolve such a
    name through the servers of the same outbound that are given by address and put it into
    `hosts` of the router.
  - Done: such a name is pinned to the servers of the same outbound given by address,
    resolved after every apply and written to `hosts` (mihomo takes the address of an
    upstream from there). Through a proxy mihomo hands the name to the proxy. Stand `dns`.

- [x] **A check target reached through a tunnel is resolved by the DNS of the tunnel**
  - The check target of AmneziaWG (and the health check URL of a fallback) given by name is
    resolved by the DNS of the route that takes its domain; without such a route by the
    default servers, though the connection goes through the tunnel.
  - Done: exact policy entries with the servers of the tunnel (of the first working member
    of a fallback). The health check of mihomo through a tunnel resolves through the tunnel
    by itself (stand `dns`).

- [x] **Placeholder answers of a Proximity OpenVPN inbound**
  - An OpenVPN inbound answers the DNS queries of its clients with fake-IP. A name of the
    configuration asked through a tunnel to another Proximity gets such an address and is
    refused (`has no usable address`). Decide: real answers for the names of the settings,
    or an option of the inbound.
  - Done: the cause was `dns-hijack: any:53` of the TUN of the inbound, which took also the
    queries to the servers of the client. Without capture the TUN takes only the queries to
    `198.18.0.2`; the DNS servers of the inbound give real answers. The error of a lookup
    names fake-IP and the fix, the inbound dialog explains it. Stand `dns`.

- [x] **DNS binding of keyword, wildcard and regex routes**
  - `DOMAIN-KEYWORD`, `DOMAIN-WILDCARD` and `DOMAIN-REGEX` routes do not bind their domains to
    the DNS of the outbound (a `nameserver-policy` key cannot express them): such names use
    the DNS of everything else.
  - Done: an inline rule set per route and the policy key `rule-set:proximity-dns-N`
    (checked with mihomo 1.19.34 and on the stand `dns`).

- [x] **DNS: check through a real DoH / DoT server and an HTTP proxy**
  - The stand `dns` checks plain DNS over UDP and TCP. `tls://`, `https://`, `quic://` and
    the exit through an HTTP proxy (port 443 through `ID~https`) are covered by unit tests
    and by `mihomo -t` only.
  - Done: the stand `dns` has DoT and DoH on `1.1.1.53` with its own certificate
    (`SSL_CERT_FILE`), an HTTP proxy with CONNECT (`proxy.py`), DoT through SOCKS5 and
    through a tunnel by name, DoH through the HTTP proxy (36 checks).

- [x] **Hosts of DNS server names are never refreshed**
  - A resolved name keeps its address until the next apply that answers differently; with
    the address in `hosts` mihomo answers from there, so a changed address of the server
    is seen only after a restart. Resolve through the policy without `hosts` (a query to
    the pinned servers through the probe listener) or refresh on a timer.
  - Done 2026-12-01: the names are asked again every 5 minutes (`refreshNames`), not only
    after an apply. `GET /dns/query` of mihomo asks the policy, not `hosts` (checked in the
    source of mihomo 1.19.34, `hub/route/dns.go` → `Resolver.ExchangeContext`), so a moved
    server is seen within 5 minutes after its TTL. Test `TestServer_RefreshNames`.

- [x] **Capture and an OpenVPN inbound together**
  - With host capture on, `dns-hijack: any:53` takes the queries of the inbound clients to
    their own servers too (mihomo cannot match a source in `fake-ip-filter`). Exclude the
    networks of the inbounds from the hijack, if mihomo gets a way.
  - Done 2026-12-01 without mihomo: the TUN always hijacks only `198.18.0.2:53`, capture
    sends the DNS queries of the host there by DNAT (`iptables -t nat` chain
    `PROXIMITY-DNS` in `OUTPUT`, source `198.18.0.0/30`, UDP and TCP; IPv6 to
    `[fdfe:dcba:9876::2]:53`). Checked with mihomo 1.19.34 in three network namespaces:
    before — a client of the inbound asking its own server got `198.18.0.4`; after — the
    real answer through the router (`10.77.1.2 --> 10.0.0.2:53 match DIRECT`), the host still
    gets fake-IP from any server over UDP and TCP, capture off removes the chain. Tests
    `TestManager_Capture`, `TestGenerate_Capture`.

## UI review 2026-11-19

From the screenshots of every page and dialog. Most important first.

- [ ] **Settings: two Save buttons lose edits**
  - *Router* and *Miscellaneous* have their own **Save settings**, each sends only its
    fields (`save`, `saveMisc` in `Settings.vue`): an edit in one block is silently lost
    when the other button is pressed. One sticky save bar for the page (with "unsaved
    changes" mark and a leave warning), or save each control on change.

- [ ] **Six icon buttons in every row**
  - Outbounds and inbounds show edit, start, stop, restart, log and delete as bare icons;
    start or stop is always grey (one of them can never be pressed). Keep one state button
    (▶ Start / ⏸ Stop by the state), **Log** with a label; restart and delete into a `⋯`
    menu; edit by a click on the name.

- [ ] **Enabled, Start/Stop and autostart are three switches for one idea**
  - A row can be *enabled* but *stopped* ("manual start"), *enabled* but *unused*, or
    *disabled*. Users read **Enabled** as "running". Proposal: the table shows one state
    (running / stopped / failed / off); **Enabled** moves into the dialog as "Use in the
    router", autostart stays next to it.

- [ ] **Reconnection settings are spread over two tabs**
  - *Connection attempts* and *Reconnection timeout* are on **General**, *Restore lost
    connections*, *Restore after*, *Recovery attempts* and the checks on **Monitoring**:
    seven numbers for one behaviour. One tab "Health and reconnect" with a preset (normal
    / fast / patient) and the numbers under **Advanced**.

- [ ] **Inbound dialog has seven tabs**
  - General, Server, Clients, Security, Keys and certificates, Users, Monitoring. Most users
    need address, port, users and the target. Keep **General** (incl. target), **Users**,
    **Clients**; put MTU, log verbosity, ciphers, keys and certificates under **Advanced**.
    *Log verbosity* (OpenVPN `verb`) duplicates the **Verbose** switch.

- [ ] **Routes page: the table is below the fold**
  - Warnings box (12 lines) and the **Route hits** chart push the routes down. Collapse
    the warnings into a badge "12 warnings" that opens them, and let the chart be folded
    (remember it per browser). Fallbacks at the very bottom are hard to find: a tab
    "Routes | Fallbacks".

- [ ] **Words that mean the same or nearly the same**
  - `good` (state) vs `up` (link) vs *enabled*; dashboard column *Status* holds
    enabled/unused while *Operation* holds the state; the target **Router** of an inbound
    vs the router service; `DIRECT` vs a HOST outbound (both "directly"); *Unreachable
    routes* lists failed connections, not routes. A short glossary and one word per idea:
    e.g. state *running* everywhere, target **Routes** for an inbound, tab **Failed
    connections**.

- [ ] **Small things in tables**
  - A column with a bar-chart icon and no header (= statistics on): unclear, move to a
    tooltip of the name or drop. Latency `0 ms` for proxies and HOST reads like an error:
    show `<1 ms`. "verbose log" under the name wraps into two lines in Inbounds. Up / down
    arrows of outbounds and inbounds change only the order of the list (not routing):
    say so in a tooltip, or replace them by sorting.

- [ ] **Header numbers without words**
  - `4/5`, `↑ 232 B/s`, `↓ 3.8 MB/s`, `⇋ 3` have only icons: tooltips "outbounds good of
    enabled", "connections now", and a click to the matching page.

- [ ] **Settings is one long page**
  - Router service, proxy, DNS, checks, unreachable list, time, logs, users, backup on one
    scroll (5700 px on the screenshot). Anchor menu on the side or tabs (Router, DNS,
    Logs and time, Users, Backup). *Router log level* sits in *Proxy*; it belongs to logs.

- [ ] **Connection map needs a key**
  - The numbered circles `1 2 3` on the edges of a fallback (priority) and the dashed
    lines (traffic) are explained nowhere on the map; add them to the legend. With 10+
    routes the map is dense: a filter "only routes with traffic".

- [ ] **First run: empty pages**
  - After the administrator is created every page is an empty table. A checklist on the
    dashboard ("1 add an outbound → 2 write a route → 3 choose the default target → 4
    check with Tools") until the steps are done.

- [ ] **Tools: two forms for one address**
  - Address check and Ping each have their own input: one address field with two buttons
    (**Check**, **Ping**), results below. *accepted by the proxy* needs the tooltip text
    visible (an info icon), users miss it.

- [ ] **DNS tab: show what is in effect**
  - The tab lists only the servers typed there; the servers pushed by the VPN and the
    default ones that apply when the list is empty are visible only in the table
    (`DNS …`). Show the effective list read-only under the field.

## Review 2026-11-19

Found by a review of the whole project (code, tests, build, security), not by a bug report.

- [x] **Login: no limit on attempts**
  - A wrong password waits 700 ms, but parallel requests are not limited: a password can be
    guessed with many connections at once. Add a growing delay or a lockout per address and
    per user name (for example 5 failures → 1 minute, doubling), shown in the server log.
  - Done: `loginGuard` counts failures per client address and per user name; the 5th failure
    locks both for 1 minute, every next one doubles it up to 1 hour, a success clears them.
    A locked login answers `429` before the password is checked; the lock is in the server
    log. Behind a reverse proxy all clients share its address.

- [x] **Web UI only over plain HTTP**
  - Port 8899 has no TLS (encrypted connection); the session cookie has no `Secure` flag, the
    password and the cookie cross the LAN in clear text. Add an optional TLS mode with a
    self-signed certificate (the SOCKS5 inbound already generates one) and `Secure` cookies
    in that mode.
  - Done: `PROXIMITY_TLS=on` (flag `-tls`) serves the UI over HTTPS with a self-signed
    certificate made once in `/config/tls/`, or with `PROXIMITY_TLS_CERT` /
    `PROXIMITY_TLS_KEY`; cookies get `Secure` on HTTPS requests; `proximity health` follows
    the mode. Compose files and `scripts/proximity.*` pass and remember the variables.

- [x] **Verbose logs write the file line by line**
  - `logBook.add` opens, writes and closes the file for every line: 3.1 µs per line
    against 0.04 µs in memory (measured, 78 times slower), under the lock of the book. A
    Verbose OpenVPN tunnel writes a line per packet. Hypothesis: this slows the reading of
    the OpenVPN output and the tunnel itself; measure iperf with Verbose on and off. Fix: a
    buffered writer flushed every second and on stop.
  - Done: lines wait in memory and go to the file once a second, at 256 waiting lines and
    on shutdown (`BenchmarkLogBook_Add`: 3.27 → 0.59 µs per line, 5.5 times faster, the
    rest is the time stamp). Still open: the iperf measurement of the hypothesis.

- [x] **Route hit counters and their chart**
  - Done: mihomo `GET /rules` (`extra.hitCount`) read every 2 s, summed per route by the
    origins of the generated rules; totals in `state.json`, matches per 5 s sample in
    `/api/history`; **Hits** column and **Route hits** chart on the Routes page; reset by
    `DELETE /api/routes/hits`. Stand `hits` (13 checks).
  - Done too: the chart on the Overview tab of the dashboard; after **Reset** the samples
    already loaded by the page are hidden (stand `hits`: 14 checks).

- [x] **Page Tools: address check and ping**
  - Done: `POST /api/tools/lookup` and `/api/tools/ping`, probe listener of mihomo with one
    user per outbound, own DNS client (`internal/tools`), page Tools with the route path,
    the table of outbounds and the ping map. Stand `tools` (23 checks).

- [x] **Tools: UDP and QUIC are not checked**
  - DNS servers `quic://` are skipped, plain UDP servers are asked over TCP (a server
    without TCP looks broken), there is no UDP connection check (QUIC sites, games).
    mihomo's probe listener accepts UDP: add a UDP DNS query through SOCKS5 UDP associate.
  - Done 2026-12-02: the probe listener takes UDP; SOCKS5 UDP carries no user, so every
    outbound owns 8 local ports from 61000 on (`SRC-PORT` rule, `Layout.Sources`). A plain
    server is asked over UDP (3 tries, 1.5 s), `quic://` over DNS over QUIC (RFC 9250,
    `golang.org/x/net/quic`); for port 443 the address check adds a QUIC handshake
    (HTTP/3) per outbound (column *QUIC (UDP)*). Tests `TestAssociate_Relay`,
    `TestLookup_Transports`, `TestServer_Inspect`, `TestGenerate_Probe`.
  - Left: the stand `tools` (needs Docker) does not check UDP yet.

- [x] **Tools: proxies answer before they connect**
  - Through SOCKS5 / HTTP the check waits 5 s for the far side to close; a slow target
    (a timeout longer than 5 s) still looks *accepted*. An HTTP request for ports 80 / 443
    (a real answer) would give a true result there.
  - Done 2026-12-02: through a SOCKS5 / HTTP exit port 80 gets `HEAD /`, port 443 a TLS
    handshake (no certificate check, a TLS alert is an answer too); the time runs until
    the target answers and there is no 5 s wait. Other ports keep the 5 s wait. Covers the
    address check, the route and TCP ping. Tests `TestAnswer_Requests`,
    `TestServer_Trial`, `TestServer_Inspect`.

- [x] **Tools: log stream lags after a reload**
  - The first check after a configuration reload often finds its connection only through
    `/connections` (200 ms steps), so its time is rounded. Reconnect the log stream at
    once after `PUT /configs`.
  - Done: a successful `PUT /configs` ends the `/logs` stream and `Watch` opens a new one at
    once (not after the 2 s retry delay); `TestApply_Lifecycle` checks the new stream.
    Still open: measure on a stand how often the first check still needs `/connections`.

- [x] **Hit history is lost on restart**
  - The chart keeps samples in memory only, like the throughput chart: after a restart of
    Proximity it starts empty while the totals stay. Store the last hour of samples in
    `state.json` (both charts).
  - Done 2026-12-02: `state.json` has `history` (the samples of both charts, the last
    hour); new samples alone are written at most once a minute (`historySave`), so an idle
    router does not rewrite the file every 30 s, and up to a minute may be lost on a stop.
    Test `TestSave_History`.

- [x] **Hits of rule sets and of one rule shared by routes**
  - A route that expands to many rules is summed correctly, but when two routes produce
    the same rule, mihomo counts only the first (the second never matches): the editor
    could show such routes as "never hit" with the reason. Also a rule list that does not
    match the origins (length differs) drops counts until the next reload.
  - Done 2026-12-02: the generator notes a route whose every condition (with its port; an
    earlier rule for any port covers all ports) an earlier route has (`Layout.Shadowed`,
    `shadowed` of `GET /api/routes`); the Hits column shows *never* with the name of the
    earlier route. A rule list that does not fit the origins no longer resets the counts:
    they are added on the next poll that fits (before, they were counted twice). Only
    identical conditions are found, not a wider one (a suffix that covers a domain). Tests
    `TestDescribe_Shadowed`, `TestRuleKeys_Variants`, `TestHits_Counters`,
    `TestServer_Hits`.

- [x] **UI is sent without compression**
  - One script of 1.95 MB, no gzip: 0.6 MB compressed (3.3 times less). Ant Design is
    imported whole (`app.use(Antd)`). Serve pre-compressed files and import only the used
    components.
  - Done 2026-12-02: `web/src/antd.js` registers only the 32 used components
    (`antd.test.js` checks the templates both ways); the QR decoder `jsqr` loads on the
    first image import. `vite build` writes `name.gz` twins, the server sends them to
    browsers that accept gzip (`TestStatic_Gzip`). The main script went from 2.18 MB
    (0.64 MB over the wire with gzip, none was used) to 1.60 MB, 0.46 MB over the wire:
    4.7 times less traffic than before.
  - Left: the views are not split into chunks loaded on demand (1.6 MB is still parsed
    at the first visit).

- [ ] **No CI**
  - Tests run only on the developer machine and in the pre-commit hook. A GitHub Actions
    workflow: `go vet`, `go test -race`, `staticcheck`, the image build, the stands that
    need no browser.

- [ ] **Version and change log**
  - The image is still `VERSION=1.2.0` after DNS per outbound, recovery, log clearing and
    configuration versions 10 and 11. Bump the version, add `CHANGELOG.md` and git tags.

- [ ] **Mutation testing of the DNS generator**
  - `router/dns.go` (`arrange`, `pins`) has full statement coverage, but the order rules are
    subtle: run go-mutesting / go-gremlins on `internal/router` and `internal/config/dns.go`
    and close the surviving mutants.

- [ ] **Small findings**
  - `staticcheck` SA4006: `server_test.go` does not check the code of
    `PUT /api/users/admin` (own role).
  - `govulncheck` cannot read Go 1.27 code yet (its parser is older): check again with a
    newer release. `npm audit`: 0 vulnerabilities.
  - JavaScript has no unit tests (`dns.js`, `format.js`, `states.js`); the stands cover the
    pages only end to end.
  - Passwords of inbound users and private keys are stored in `proximity.json` in clear text
    (known limitation of 1.2.0).

## Time

- [ ] **A running OpenVPN keeps its old offset**
  - `FAKETIME` is set when openvpn starts; when the offset changes later (a step of the host
    clock, a new check), a running client or server keeps the old one until its restart.
    Restart OpenVPN services whose offset differs by more than the tolerance.
- [x] **"Time is not synchronized" after a boot, only a container restart helps**
  - Done 2026-12-12: the names of NTP servers were resolved only through the router or the
    resolver of the system: with the host captured, fake-IP or DNS through an OpenVPN outbound
    that waits for time itself. Now `link.DirectResolve` asks the DNS servers of the host
    first with the capture mark. A step of the host clock (wall clock vs `CLOCK_BOOTTIME`,
    every 2 s) moves a `corrected` offset and checks again at once. The message of a failed
    check names the error of the first server; state changes go to the system log.
    *Check the time* (`time_check_off`) turns the check off. Tests: `TestClock_Step`,
    `TestClock_StepBack`, `TestClock_Disabled`, `TestDirectResolve`, `TestServer_Time`.

## Run script

- [x] **Remove the container without a build**
  - Done 2026-12-12: `scripts/proximity.sh rm` (or `remove`, also in `proximity.ps1`) runs
    `docker compose down --rmi all --remove-orphans`: container and image are deleted, the
    configuration folder stays. `docs/getting-started.md`.

## OpenVPN

All three tests use full auth: PKI (CA, server and client certificates
and keys), `tls-crypt` / `tls-auth` static key, user name + password
with TOTP (one-time code) as the second factor.

For every test verify:

- TLS handshake and TOTP auth succeed;
- wrong TOTP code, revoked or foreign certificate are rejected;
- traffic actually flows (ping, HTTP, DNS through the tunnel);
- traffic takes the expected route (selected outbound / exit point).

Automate the tests if possible (script or Go test with helper containers).

Results of the run on 2026-11-17 (bridge mode, one host) are in the project
document `proximity-openvpn-test-report.md`.

- [x] **Test 1: external client → Proximity OpenVPN inbound**
  - Done: 27 of 27 cases pass (16 password / TOTP, 11 certificate / key);
    HTTP, UDP, DNS and ping pass; the exit follows the selected outbound.
  - Bring up an OpenVPN server on Proximity (OpenVPN inbound).
  - Build a client config (`.ovpn` with embedded certs and keys).
  - Connect a real external OpenVPN client to the server.
  - Check that client traffic exits via the outbound selected for the inbound.

- [x] **Test 2: Proximity OpenVPN outbound → external server**
  - Done: append, static-challenge and dynamic-challenge TOTP, UDP and TCP,
    encrypted client key all connect and pass data; 9 of 9 negative cases
    end as `failed`.
  - Bring up an external OpenVPN server (separate container or host)
    with certificates and TOTP.
  - Create an OpenVPN outbound (client) in Proximity pointing to it.
  - Route traffic through this outbound and check it reaches
    the network behind the external server.

- [x] **Test 3: loopback — Proximity connected to itself**
  - Done: inside one instance the handshake (certificate + TOTP) succeeds,
    but data cannot pass: the kernel drops packets whose source address is
    local; such an outbound now fails with a clear message. Two linked
    instances (outbound of one → inbound of the other) work.
  - In one Proximity instance create both an OpenVPN inbound (server)
    and an OpenVPN outbound (client) that connects to that inbound.
  - Route test traffic into the outbound (e.g. via a SOCKS5 inbound
    or a route rule).
  - Probe the chain with external tools (`curl`, `ping`, `dig`, `tcpdump`)
    and check that traffic enters the client, passes the server
    and leaves via the server-side outbound.
  - Watch for routing loops: the outbound must not route
    its own tunnel packets back into itself.

### Open issues found by the tests

- [ ] **OpenVPN outbound stays `up` while openvpn reconnects inside**
  - Found by the stand `recovery` (2026-12-02): after `ping-restart` or a TLS error openvpn
    restarts inside the same process (`SIGUSR1[soft,...]`); Proximity does not see it, the
    state stays `up` for the whole outage (link cut 75 s, frozen far side 80 s), no
    `reconnecting`, no attempts and no recovery series. Watch the management `>STATE:` /
    the log for `SIGUSR1` and show `reconnecting`.

- [x] **OpenVPN outbound carries nothing after the server gives a new tunnel address**
  - Found by the stand `recovery`: after a long outage the server hands out another
    address (`10.110.2.3` -> `10.110.2.5`), openvpn logs *Pulled options changed on restart,
    will need to close and reopen TUN/TAP device*; the routing table of the outbound keeps
    only `blackhole default`, `ip rule from <old address>` stays. State `up`, all traffic
    of its routes ends with `502 Bad Gateway` until a manual restart. The `init` hook is
    called again: rebuild the table and the rules there.
  - Done: every *Initialization Sequence Completed* after the first one reads the hook
    environment again, rebuilds the routing table and its rules (the rule of the old
    address goes away) and refreshes the status (address, gateway, routes, DNS). The log
    says `tunnel is reopened with address '...', routes are installed again`. Test
    `TestManager_OpenVPNReopen`.

- [ ] **OpenVPN monitoring never fails without a pushed gateway**
  - `openvpnDriver.check` pings `route_vpn_gateway`, else `ifconfig_remote`; with
    `topology subnet` and no pushed route both are empty and the check returns success
    without a probe. `monitoring.target` is not used for OpenVPN. Stand `recovery`
    (outbound "Monitored"): the cut link is not noticed in 60 s.

- [ ] **Proxy outbound check is only a TCP connect**
  - A frozen proxy (`docker pause`: the kernel still accepts the connection) stays `up`
    and its routes hang. Check the protocol (SOCKS5 greeting, HTTP `CONNECT`) or the probe
    target through the proxy. Stand `recovery`, scenario "far side freezes".

- [ ] **Foreign tls-crypt key looks like a dead server**
  - The server drops the packets silently; the outbound fails only after 60 s with
    `connection timed out` (stand `openvpn-server`). Hint in the message: "no answer from
    the server: wrong address, port, protocol or tls-crypt key".

- [x] **TOTP code can be reused**
  - Done: a code works once. It is accepted again only from the same
    user at the same address (a quick reconnect); another user or
    another address is refused and uses the next code. A Proximity
    outbound whose code was refused waits for the next code itself.
  - Left as it is: a second login of the same user from the same
    address (behind one NAT) in the same 30 seconds is accepted.

- [x] **No certificate revocation**
  - Done: the server accepts only the current client certificate
    (`peer-fingerprint`). *Regenerate* of the client certificate revokes
    the old one; other certificates of the CA are rejected too.
  - All users of an inbound share one client certificate, so one user
    cannot be revoked by certificate: disable the user instead.

- [x] **ICMP bypasses outbounds**
  - Done for clients of an OpenVPN inbound: a ping to another host is
    rejected at once (*Packet filtered*) instead of leaving through the
    host connection; an inbound that goes straight to the host is not
    limited.

- [x] **ICMP of the host in transparent mode**
  - Done: **Settings → Keep ping of the host on its routes** (on by default,
    `ping_filter`, configuration version 9). The chain `PROXIMITY-PING`
    (`iptables` and `ip6tables`) lets the echo requests of mihomo
    (`fwmark 51000`) out only to addresses whose route or the default
    target is DIRECT or HOST; others are dropped, so ping shows no answer
    instead of leaving directly. Checked with the stand `capture`
    (`make stand-capture`, 12 checks).
  - Found on 2026-11-18: `ping` of an address routed to a proxy left
    directly from the address of the host: mihomo answers an echo request
    that came into `proximity_tun` with its own request sent directly,
    without the rules. `tun.disable-icmp-forwarding: true` was not taken:
    the gVisor stack then answers every ping itself, even for an absent
    address.

- [x] **ICMP through VPN outbounds**
  - Done: ping of an IP route or of the default target with an OpenVPN or
    AmneziaWG outbound goes through the tunnel: `ip rule` 5165 / 5166
    (`ipproto icmp … lookup <table>`) in the order of the routes, and
    `MASQUERADE` of the TUN source `198.18.0.0/30` on `proximity_o+` and
    `proximity_a+`. Checked with OpenVPN and AmneziaWG on the stand
    `capture` (`rp_filter=1`).
  - Found on the way: the kernel refuses `ip rule add … ipproto 1 lookup T`
    without `to` (*File exists*) when a rule with the same priority, table
    and `to` exists, so the default target has its own priority 5166.
  - Left: ping of a fallback whose members are tunnels is dropped (the
    member in use is chosen by mihomo).

- [x] **Ping filter: GEOIP and IP-ASN routes**
  - A GEOIP, IP-ASN, source or process route with a target that is not
    direct ends the filter with DROP: such a route cannot be checked by
    address, so ping of every later address is dropped. An `ipset` built
    from the GeoIP database would check GEOIP exactly.
  - Done: 2026-12-02 for GEOIP. New package `internal/geoip` reads the networks of a country
    from `geoip.metadb` of mihomo (cached until the file changes; `LAN` without the
    database). The filter puts them into an `ipset` (`hash:net`, one `ipset restore`) and
    matches `-m set --match-set ... dst` in the order of the routes; a GEOIP route to
    DIRECT now lets its ping out. Checked in a network namespace with the real `iptables`
    and `ipset`: counters RETURN / DROP / default as expected; the real database gives RU
    25 429 networks, US 270 870 (137 309 IPv4 load in 0.3 s). The image gets `ipset`.
  - Left: IP-ASN (no ASN database is bundled), source and process routes still end the
    filter with DROP.

- [x] **Ping of a GEOIP route to a tunnel goes nowhere**
  - An `ip rule` cannot match an `ipset`, so ping of a GEOIP route to an OpenVPN or
    AmneziaWG outbound is dropped instead of going through the tunnel. Idea: in `mangle
    OUTPUT` mark unmarked echo requests to the set with the table of the outbound (the
    rule 5100 `fwmark <table>` exists), with `-d <network> -j RETURN` for earlier IP
    routes to keep their order.
  - Done: 2026-12-02 as in the idea: chain `PROXIMITY-PING-MARK` in `mangle OUTPUT` (only
    when a GEOIP route goes to a tunnel), masquerade by the mark in `PROXIMITY-PING-NAT`.
    Checked in network namespaces with the real code, `iptables` and `ipset`: an address
    of the set answers through the tunnel, an earlier IP route keeps its way, removal
    leaves no rules and no sets.

- [x] **Ping of a name with fake-IP**
  - Not checked: `ping <name>` when the host resolves through the DNS of
    the capture (fake-IP `198.18.x.x`). Which address does mihomo ping,
    and does the filter see the route of the domain? The stand has no DNS
    server for this yet.
  - Done: 2026-12-02. mihomo pings nothing: an echo request to fake-IP is answered by mihomo
    itself (`skipPingForwardingByAddr`, *using fake ping echo* in its log), the filter never
    sees it. Checked with the real mihomo 1.19.34 in network namespaces: 0.3 ms replies with
    the upstream link down and for `nowhere.invalid`. The ping tool marks a name with `fake`
    and warns; the user guide explains it.
  - Left (hypothesis, not done): make such a ping honest, for example `REJECT` of echo
    requests to the fake range in `PROXIMITY-PING`. It would break scripts that use
    `ping <name>` as a connectivity check, so it needs a decision.

- [x] **`TestManager_OpenVPN` failed once**
  - Failed once in a full `go test -cover ./...` run on 2026-11-18 (0.98 s),
    passed alone and in four later full runs. The message was not saved;
    watch for it.
  - Done: 2026-12-02. Likely cause: the test writes stub scripts while other goroutines of
    the test process fork; the child keeps the new file open for writing until its exec,
    and running the stub fails with `ETXTBSY` (reproduced apart: 133 of 2000 runs). Also
    rewriting the `ping` stub while it runs fails the same way. `writeScript` now writes
    under `syscall.ForkLock` and renames the file into place; the test uses it for `ping`.
    No failure in 16 full runs of the package, 8 at a time.

- [x] **Lost reason when the OpenVPN server exits at once**
  - `openvpnAcceptor.start`: the goroutine with `command.Wait()` sends the exit to
    `finished` without waiting for the scanner goroutine, so `explain` may read an empty
    `reason`, and the message becomes `process '...' exited: exit status 1` instead of
    `Options error: ...`. Seen as a failure of `TestManager_Recovery`
    (`link_test.go`, "Options error: boom") in 1 of 24 full runs, 12 at a time.
  - Done: 2026-12-02. The `Wait` goroutine now waits for the scanner goroutine before it
    sends the exit. Checked with a 200 ms delay put into `output` for a moment: the test
    failed every time without the fix and passed with it. No failure in 24 full runs of the
    package, 12 at a time.

- [x] **Hint for inbounds with the old defaults**
  - Inbounds created earlier keep the network `10.77.<N>.0/24` and the
    MTU 1500. Show a hint in the inbound dialog, or offer to switch.
  - Measure the fragmentation on the wire (`tcpdump` on the stand
    `pair`) with 1420 and with 1500 and write the numbers down.
  - Done 2026-12-02: `GET /api/inbounds` gives `outdated` (`network` for a `/24` in
    `10.77.0.0/16` on an installation whose own base is not 77, `mtu` for 1500,
    `Config.OutdatedDefaults`); the **General** tab of the dialog shows *This inbound keeps
    old defaults* with **Use new defaults** (empty network, allocated on save, and MTU 1420).
    Checked in the browser: after saving `10.128.1.0/24`, 1420, no hint. Tests
    `TestOutdatedDefaults_Fields`, `TestServer_Inbounds`.
  - Left: the `tcpdump` measurement on the stand `pair` (needs Docker).

- [ ] **Slow or misleading connection errors through the router**
  - TCP `connect` always succeeds at once; a closed port is reported
    after about 2.1 s, an unreachable host after 5 s.
  - `connection timed out` hides `Connection refused` of a TCP server.
  - Cause found 2026-12-02 in the source of mihomo 1.19.34 and sing-tun 0.4.29, not in
    Proximity:
    - the TUN stack (`gvisor`, and the new default `mips` too) completes the TCP handshake
      with the client first (`TCPForwarder.Forward`: `r.Complete(false)`, then
      `handler.NewConnection`), so `connect` succeeds before the target is even dialed;
    - `tunnel.handleTCPConn` dials through `retry`: up to 10 attempts with a back-off of
      10 ms doubling to 1 s (`component/slowdown`); `shouldStopRetry` stops only on DNS and
      REJECT errors, so `connection refused` is retried — about 2 s in all, then the client
      connection is aborted (a reset, the real error stays in the mihomo log);
    - an unreachable host ends at `C.DefaultTCPTimeout` (5 s).
  - Proximity cannot change this through the configuration. Options: a patch to mihomo
    (`syscall.ECONNREFUSED` in `shouldStopRetry`; the image would build mihomo from source
    instead of `metacubex/mihomo`), or an issue upstream. **Tools → Address check** could
    show the error of mihomo for the connection in place of the reset (hypothesis: the log
    line `dial … error: … connection refused` is in the stream that Proximity already reads).

- [x] **Inbound log holds 300 lines**
  - Failed handshakes push real events out quickly.
  - Done 2026-12-02: a client with an old configuration (wrong `tls-crypt` key) or a scanner
    writes two lines every 3 s (checked with OpenVPN 2.6.19: `tls-crypt unwrap error: …` and
    `TLS Error: tls-crypt unwrapping failed from [AF_INET]<address>:<port>`), 300 lines in
    7.5 minutes. Now the first failure of an address is logged with a hint, the next ones are
    counted for a minute and summed up (`N more failed packets from <address> since <time>`);
    `peer info` lines except `IV_VER` and `IV_PLAT` (11 of 23 lines of a handshake) are left
    out. A verbose inbound logs everything. The size itself is
    **Settings → Log lines** (10–100000). Test `TestNoiseFilter_Pass`.

- [ ] **Not covered yet**
  - Repeat the three tests in host mode (transparent capture).
  - Done 2026-12-02: the lab is in the repository as the stands `openvpn-client`,
    `openvpn-server` and `recovery` (see "Test stands").
  - Not covered by the stands: DNS through the tunnel of a stock client (no `dig` in the
    image).

## VPN routes

- [x] **Take the routes of a VPN connection automatically**
  - Done: the switch "Receive routes" of an OpenVPN or AmneziaWG outbound
    (off by default). The route appears at the top, is on only while the
    connection is up and has given its routes, cannot be edited, switched
    or deleted, can be moved, keeps its place after a restart, and is
    removed when the switch is off. After an upgrade a provided route that
    was on keeps working, one that was off is removed.
  - Checked on the stand `pair` with OpenVPN (`make stand-tunnel`) and on
    the stand `capture` with AmneziaWG (`make stand-capture`).
  - Original task:
  - Add the checkbox "Receive routes" to a VPN outbound, right beside
    "Use DNS servers pushed by VPN". The routes are what the VPN server
    announces: networks and single IP addresses.
  - With the checkbox on, keep a route in the list of routes that cannot
    be deleted and is filled automatically with the routes of this VPN
    connection.
  - Follow the state of the connection:
    - the connection fails or stops: the route is switched off;
    - the connection is up: wait until the server has given its routes,
      update the route, then switch it on.
  - A new route of this kind is added at the top of the list, but the
    user can move it up and down like any other route.
  - The position is saved: after a restart the route is where the user
    left it.
  - With the checkbox off there is no such route.
- [x] **Switch off the routes received from a VPN by hand**
  - Done 2026-12-13: the **On** switch of a provided route works in the route list and on
    the connection map. Off (`off` in `config.json`) keeps the route off whatever the
    connection does, its place and networks stay; on gives it back to the connection
    (*waiting for VPN* while it is down). `PUT /api/routes/{key}` of a provided route takes
    only `enabled`. Proxies (SOCKS5, HTTP) give no routes, so the VPN outbounds (OpenVPN,
    AmneziaWG) are all there is; the flag sits on the route, so any future source gets it.
    Tests: `TestSetRoutes_Lifecycle`, `TestServer_ProvidedRoutes`.
  - Original task: any routing received through proxies, VPN and the rest must be
    switchable; it was locked.

## Configuration

- [x] **Clear configuration button**
  - Done: **Settings → Service → [Backup and Restore] → Clear configuration**
    (Administrator) asks for confirmation and calls `DELETE /api/configuration`: outbounds,
    inbounds, fallbacks, routes and settings return to the defaults (`Config.Reset`), users
    and the session secret stay; traffic counters, unreachable routes, route hits and chart
    samples are reset (`Tracker.Reset`), the problem report is removed. Tests:
    `TestReset_KeepsUsers`, `TestReset_State`, `TestServer_ClearConfiguration`. Docs:
    user guide, API, concepts, troubleshooting "Start over with a clean configuration".

- [x] **Defaults of a new outbound; every setting survives export, import and a restart**
  - Done: `use_dns` of OpenVPN and AmneziaWG is `true` when the field is absent (the API, a
    backup made by hand), as the dialog does; an explicit `false` is kept
    (`TestOutbound_DefaultDNS`).
  - Checked (`TestServer_Persistence`): every field of every outbound type, a fallback, a
    route, both inbound types and all settings set to values other than the defaults; then
    GET and PUT back of each element (what a switch in a list sends), export and import
    into a clean server, reading `proximity.json` again: the configuration is equal every
    time. Not in a backup by design: users and the session secret. Stopped services and the
    router state are kept in `/config` (`services.json`, `router.json`) and survive a
    restart of the container.

- [x] **Start with a partly invalid configuration**
  - Done: a block that cannot be read or checked is dropped, the rest
    starts. The message at the top of the page lists what was dropped
    and why; the file as it was is kept as
    `proximity.invalid-<time>.json`. A route or an inbound that points
    to a dropped element is kept and reported. Original task:
  - When Proximity starts and finds something wrong in the configuration,
    it must still start with what is valid.
  - A block of settings with incorrect data (an outbound, inbound, route,
    fallback, user or a group of settings) is dropped; the rest is applied.
  - After the start show a message at the top, in the header: Proximity
    started, but there were errors, with the list of the configuration
    elements that were dropped and the reason for each.
  - Decide: keep the dropped blocks in the file (so that they can be
    fixed) or remove them on the next save; what to do with references
    to a dropped element (routes, fallbacks, inbounds).

## Diagnostics

- [x] **Diagnostic report in one file**
  - The user (2026-12-08): Proximity runs on hosts in other offices; when it breaks there is
    no time to collect files and screenshots. One button must make a report with the logs,
    the state and the configuration without secrets.
  - Done: `GET /api/report` (Operator) returns a ZIP (`attachment`, the `handle` writes it
    as it is): `summary.txt`, `status.json`, `checks.txt` (DNS servers of the host asked
    through `DIRECT`, `example.com` through the router and the container), `config.json`
    and `router.json` (`maskConfig`, `maskRouter`: passwords, user names of proxies, keys,
    inline blocks of OpenVPN profiles, AmneziaWG keys → `<redacted>`), `network.txt` (`ip`,
    `iptables`, `ip6tables`, `ipset`), `host-files.txt`, `storage.txt`, `logs/`.
    **Settings → Miscellaneous → [Diagnostics] → Create report** downloads it
    (`api.download`). Tests: `TestMaskConfig_Secrets`, `TestMaskRouter_Secrets`,
    `TestServer_Report`. Docs: user guide, API, troubleshooting.
- [x] **System log in the web UI**
  - The user (2026-12-08): the log of the container is seen only from outside
    (`docker logs`); the hosts are in other offices, a log viewer in the browser is needed.
  - Done: the server keeps the last 10000 lines of its own log and of mihomo in memory
    (`serverJournal`, it wraps `Options.Logf`); `GET /api/log`, `DELETE /api/log`
    (Operator). **Settings → Miscellaneous → [Diagnostics] → System log** opens it in
    `LogView`, the window of the connection logs. Test: `TestServer_SystemLog`. Docs:
    user guide, API, troubleshooting.

## Web UI

- [x] **Tools: Latency by stage fails on sites that a browser opens**
  - Done: the request no longer checks the certificate before it measures; the check runs
    after the last mark and its reason goes to `untrusted` of the run. The page shows a grey
    ⓘ next to the status with the reason (issuer not known, other name, expired) and says
    that a browser has its own store. `TestCheckChain_Reasons`, `TestFetch_Stages`, stand
    `latency` (23: `other.latency.test` is measured with a note).
  - Original task (user, 2026-12-05): the tool needs certificates and does not reach some
    sites; a browser opens them. Telling a user that nothing works when it works scares him.
- [x] **Tools: a missing QUIC answer looks like a failure**
  - Done: the column *QUIC (UDP)* of the address check shows a grey *no QUIC* with the
    reason in a tooltip instead of a red error; a timeout reads "the target did not answer in
    time". Many sites have no HTTP/3, the TCP connection is what counts.

- [x] **Reload the open web UI when Proximity behind it was updated or restarted**
  - Done: every answer carries `X-Proximity-Instance`, a mark that is new
    after every start. When the mark changes, the page warns that unsaved
    changes, also in open dialogs, are lost and reloads itself in 5 seconds
    ("Reload now" at once): an update goes before the input of the user.
    Checked in a browser: `make stand-reload`.
  - Original task:
  - An open page keeps running the old JavaScript after the container was
    rebuilt (a new version) or just restarted; it must notice this and
    reload itself.
  - What to compare with the values remembered at page load:
    - the Proximity version (`version` of `GET /api/session`);
    - a unique ID of the running instance: a random value generated at
      every start of the process. There is no such ID in the API now;
      add it (for example `instance` in `GET /api/session` or in
      `GET /api/dashboard`, which the page already polls every 3 seconds).
  - Choose: the version alone misses a restart and a rebuild without a
    version bump; the instance ID alone covers both cases.
  - On a mismatch reload the page automatically. Decide what to do with
    an open dialog that has unsaved changes and with the time when the
    server does not answer (the container is still starting).

- [x] **Reload with unsaved input outside dialogs**
  - Done: dropped by the decision of 2026-11-18. An update is rare and goes
    before the input of the user: the page warns that unsaved changes, on
    forms and in dialogs, are lost and reloads itself in 5 seconds.
  - Original task: the automatic reload waits only for dialogs. Values typed on the
    Settings page (it is a form, not a dialog) are lost when Proximity
    restarts at that moment. Track changed forms and show the notice
    instead of reloading.

## Test stands

- [x] **Prepare ready stands for the usual tests**
  - Done 2026-12-02: `scripts/stands/openvpn-client` (a stock OpenVPN client against the
    inbounds: static challenge and code after the password, UDP and TCP, exit DIRECT or
    SOCKS5, 7 refusals; 23 checks), `scripts/stands/openvpn-server` (outbounds against a stock
    OpenVPN server with `verify.sh` + `oathtool`: static and dynamic challenge, append, TCP,
    encrypted key, pushed route, 5 failures; 22 checks), `scripts/stands/latency-paths` (an
    HTTP request through every inbound x route x outbound next to the direct one, table of
    median / p90 / connect / first byte; complements `stand-latency` of the stages),
    `scripts/stands/recovery` (link cut, restart, freeze of the far side, router restart;
    detection and recovery times). Shared: `stand_wan` (echo "Internet" that answers with
    the client address = exit point), `stand_box`, `openvpn.sh`, `net.mjs`.
  - Still open: the stand `recovery` fails 10 of 26 checks because of the OpenVPN and proxy
    issues above (section OpenVPN); move the stand of the screenshots under
    `scripts/stands/` or not (see below).
  - Done before: `scripts/stands/pair` (two linked instances: security
    checks of the OpenVPN inbound, checks of the link — routes, token,
    disabled user), `scripts/stands/reload` (an open page in a browser),
    `scripts/stands/broken-config` (start with a damaged configuration),
    the time server for a network without Internet (`STAND_OFFLINE=1`)
    and the stand of the screenshots.
  - A stand is a ready environment (containers, networks, sample data,
    helper scripts) that a test or a task starts with one command, so
    nobody has to work out again how it is built.
  - Make several stands for different tests and tasks, for example:
    - OpenVPN inbound with an external client (certificates, passwords,
      TOTP);
    - OpenVPN outbound to an external server;
    - two linked Proximity instances (client and server);
    - latency measurements through every inbound, route and outbound;
    - recovery of lost connections (a server that goes away and comes
      back);
    - a network without Internet and without NTP.
  - Keep them in `scripts/stands/<stand>/`, one folder per stand, with a
    start script and a short description of what the stand does.
  - Describe every stand briefly in `AGENTS.md`.
  - Rule for the future, written in `AGENTS.md`: a new kind of test gets
    its own ready stand in `scripts/stands/` and its line in `AGENTS.md`.
  - The stand of the screenshots (`scripts/screenshots.sh`) already
    exists; decide whether to move it under `scripts/stands/`.

- [x] **Stand with AmneziaWG**
  - Done: the stand `capture` has an AmneziaWG server
    (`proximity-stand-awg`: amneziawg-go from the image, Jc/S1/S2/H1-H4,
    masquerade). Checked: the outbound connects with the obfuscation, the
    route from `AllowedIPs` appears first and is on, TCP and ping of it go
    through the tunnel, the route is switched off when the outbound
    stops and ping then follows the default target (29 checks).
  - Original task: no stand had an AmneziaWG server: "Receive routes" of
    an AmneziaWG outbound (the networks of `AllowedIPs`) was covered only
    by unit tests.

## Build

- [ ] **`make test-web` fails the two logo tests**
  - Found 2026-12-05: `web/src/logo.test.js` reads `docs/images/logo-*.svg`, but `SYNC` in
    `makefile.mk` leaves `/docs` out of the build copy: `ENOENT`, 28 of 30 pass. `npm test` in
    `web/` of the working tree passes (30). Copy `docs/images/logo-*.svg` into the build copy
    or keep the two pictures next to the test.
- [x] **Two server tests depend on the machine**
  - Done 2026-12-13: `TestServer_Outbounds` gives the HOST outbound a local listener as
    probe target; `TestServer_Inspect` replaces the system resolver (`Server.lookupSystem`,
    used by Tools). Both pass on the captured machine; coverage recounted (94.0%).
  - Found 2026-12-05 on a machine captured by Proximity and without a route to `1.1.1.1`:
    `TestServer_Outbounds` expects `outbounds_up` 1 and gets 0, `TestServer_Inspect` expects
    the resolver `system` to fail on `good.test` and gets fake-IP `198.18.0.37`. Both pass in
    a clean sandbox. Give them a fake probe target and `Options.Resolve`.
- [x] **One Go version for the tests and the image**
  - Done: `go 1.27.0` and `toolchain go1.27.4` in `go.mod`, the image builds
    with `golang:1.27.4-bookworm`; an older local `go` downloads 1.27.4 itself.
  - `go.mod` says `go 1.24`, the image builds with `golang:1.25-bookworm`,
    the user's machine has Go 1.27, where `encoding/json` works on jsonv2
    and prints other error texts (found by `make test` on 2026-11-18).
  - Pin one version (`toolchain` in `go.mod` and `GO_IMAGE`), or run the
    tests with both versions in `make test`.

## Performance

- [ ] **Investigate high latency when routing traffic through Proximity**
  - Found and fixed: OpenVPN over TCP lacked `TCP_NODELAY` — 168 ms → 2 ms per HTTP request.
  - Done 2026-12-02: latency split by stage. Tools → **Latency by stage**
    (`POST /api/tools/timing`): router DNS, connect (until mihomo has its connection to the
    target: `start` of `/connections`), TLS, wait (first byte), transfer, total; through the
    route and through every outbound, median of 1–10 runs. Checked with mihomo 1.19.34: a
    SOCKS5 proxy that waits 40 ms shows 41–42 ms in *connect*, a server that waits 50 ms
    51–52 ms in *wait*, the totals agree with `curl -w`. Repeatable benchmark: stand
    `latency` (`make stand-latency`, curl directly vs the proxy port: +0.5 ms on loopback).
    Tests: `TestFetch_Stages`, `TestServer_Timing`, `TestSplitStages_Marks`,
    `TestTimingRequest_Normalize`, `web/src/timing.test.js`.
  - Found on the way: a Python test server without `TCP_NODELAY` answers over TLS ~40 ms
    late (Nagle + delayed ACK) — the same trap as OpenVPN; the stand server turns it off.
  - Still to do: run the stand through OpenVPN / AmneziaWG outbounds and an inbound, the
    "usual suspects" below on a real slow setup, `tcpdump` where the stages show a gap.
  - Measure baseline vs. Proximity: same request directly from the host
    and through each inbound / route / outbound (`curl -w` timings,
    `ping`, `mtr`, `dig`).
  - Split the latency by stage: DNS resolution (fake-IP, DNS hijack,
    upstream resolver), TCP/TLS connect, first byte, transfer.
  - Check the usual suspects:
    - DNS: slow or unreachable upstream, retries, timeouts, IPv6 (AAAA)
      lookups that time out, resolving via a distant outbound;
    - rule matching: GEOIP/GEOSITE lookups, rules that force DNS resolution,
      large rule sets;
    - outbound health checks, fallback / url-test switching, unreachable
      routes cache;
    - Docker networking: bridge vs. host mode, NAT, MTU / fragmentation
      (especially inside tunnels), TUN stack (gVisor vs. system);
    - CPU or memory pressure in the container, log verbosity.
  - Use mihomo tools: connection list and per-connection timings in the
    API, debug logs, `pprof` if available.
  - Capture traffic with `tcpdump` on the container interfaces to see
    where packets wait.
  - Write down findings and fixes; add a repeatable latency benchmark.
  - Benchmark of every path: `make stand-latency-paths` (2026-12-02), see "Test stands".
