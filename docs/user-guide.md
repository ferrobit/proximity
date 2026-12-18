# User guide

A tour of every page of the Proximity web UI (<http://localhost:8899>).

> Screenshots were taken from a running Proximity 1.2.0 instance with a live OpenVPN
> tunnel, SOCKS5 and HTTP proxies, an OpenVPN and a SOCKS5 inbound and generated traffic.
> Host names such as `corp.example` and `proxy.example` are placeholders.

- [Layout](#layout)
- [Dashboard](#dashboard)
  - [Connection map](#connection-map)
- [Outbounds](#outbounds)
  - [HOST Network](#host-network)
  - [SOCKS5 Proxy](#socks5-proxy)
  - [HTTP Proxy](#http-proxy)
  - [Hysteria2](#hysteria2)
  - [SSH](#ssh)
  - [OpenVPN](#openvpn)
  - [WireGuard](#wireguard)
  - [AmneziaWG](#amneziawg)
  - [Monitoring](#monitoring)
  - [Connection log](#connection-log)
- [Routes](#routes)
  - [Fallbacks](#fallbacks)
- [Inbounds](#inbounds)
- [Statics](#statics)
- [Settings](#settings)
- [Themes](#themes)

## Layout

| Area | Contents |
|---|---|
| **Header** | Logo (a light picture in dark themes, a dark one in light themes); outbounds in good state / enabled (a red badge with ! when an enabled outbound is down or failed, yellow while one reconnects; the tooltip names them, a click opens *Outbounds*); current upload and download rate; active connections; `transparent` when the host's traffic is captured; router state; theme switch; current user and role (menu: *Change password*, *Sign out*) |
| **Left column** | Dashboard, Outbounds, Routes, Inbounds, Statics, Tools, Settings — only the sections your role may open (Tools: Operator and Administrator). The column can be collapsed |
| **Center** | The selected section. The URL keeps the section (`#/routes`), so you can bookmark it |
| **Footer** | Version, copyright, page generation time (total and server) |

All lists refresh themselves; the **Refresh** buttons force an immediate reload. When
Proximity itself was updated or restarted, the open page notices it within 3 seconds and
reloads itself; with an open dialog it shows a notice with **Reload now** instead and
reloads when the dialog is closed, so typed values are not lost.

When the settings file was damaged at start, a yellow message *Proximity started with a
damaged configuration* stands above every section for signed-in users. Proximity starts
anyway with everything that is valid: a block that cannot be read or checked (an outbound,
a fallback, a route, an inbound, a user, the settings) is dropped, the rest works. The
message lists every dropped element with the reason, and the routes and inbounds that
are kept but point to a dropped element. The file as it was before the start is kept in
the settings folder as `proximity.invalid-<time>.json`. An Administrator closes the
message; until then it also survives restarts.

## Dashboard

![Dashboard](images/dashboard.png)

The dashboard has four tabs; the selected one is remembered in the browser:

| Tab | Contents |
|---|---|
| **Overview** | Summary cards, the throughput and connections charts, the route hits (signed-in users) |
| **Connection map** | A live diagram of sources, routes, fallbacks and outbounds, see [Connection map](#connection-map) (signed-in users) |
| **Outbounds** | State, latency and traffic of every outbound; the tab shows *good / total* |
| **Unreachable routes** | Connections that failed, with the reason and the matched rule (signed-in users); the tab shows their number |

**Overview** — **cards** at the top: outbounds (good / total, enabled), routes (and the number
of active router rules), total uploaded and downloaded bytes with the current rate, and
the router state with its uptime. The capture mode is shown in the header
(`transparent`).

**Throughput** — an interactive chart of the upload and download rate of every outbound
that collects statistics, plus a dashed **Total** line.

![Throughput chart with crosshair](images/throughput.png)

- *Down + Up* / *Download* / *Upload* — what to plot;
- *5m* / *15m* / *1h* — time window (samples every 5 seconds);
- click a legend item to hide or show a series;
- hover to see exact values at a moment in time;
- gaps in a line mean the outbound had no samples (for example, it was disabled).

**Connections** — to the right of the throughput chart (30% of the width): the number of
active connections over the same time window, with the current, peak and average values.
Hover to see the exact count at a moment in time. On narrow screens it moves below the
throughput chart.

**Route hits** — below them, for signed-in users: the same chart as on the
[Routes](#routes) page, matches per interval by route, with its own *5m* / *15m* / *1h*
and, for Operators and Administrators, **Reset**.

**Outbounds** tab — a table: status (enabled / disabled / unused — not referenced by any route or
fallback), operation state (`good`, `connecting`, `reconnecting`, `failed`), tunnel link
state and interface, latency, total traffic, current rates with the number of
connections, time since the last state change.

**Unreachable routes** tab (signed-in users) — connections that failed, grouped by destination:

| Column | Meaning |
|---|---|
| Destination | host and port |
| Reason | `refused`, `timeout`, `no route`, `unreachable`, `dns`, … |
| Via | the outbound or fallback that was used |
| Matched rule | the mihomo rule that sent the connection there (`Match/` = default target) |
| Count, Last seen | how often and how recently |

Operators can **Clear** the list.

When *Anonymous users can view the dashboard* is on, the Dashboard is visible without
signing in: only the **Overview** and **Outbounds** tabs, with secrets hidden.

### Connection map

![Connection map](images/connection-map.png)

A live picture of what is connected to what, from left to right:

| Column | Items |
|---|---|
| Sources | *Host applications* (transparent capture), the *Proxy port* and every inbound |
| Router | mihomo, which checks the routes |
| Routes | routes in priority order (`#1`, `#2` …) and *Everything else* (`MATCH`) |
| Outbounds | outbounds with the remote server, latency and rate, plus `DIRECT` and `REJECT` when used |
| Fallbacks and Internet | two framed groups in the last column: fallbacks on top, destination servers below |

An edge that skips a column (a route to a fallback, an inbound straight to an outbound) runs
through the gap between the cards of that column. A route that sends traffic to a fallback
leads to the *Fallbacks* group; purple numbered edges
go back from the fallback to its outbounds in priority order, the filled number is the outbound
in use. An inbound whose outbound is not *Router* is connected straight to its outbound (dotted
edge). The color of an item and of the edges that lead to it shows the state: green —
good, blue — connecting, amber — warning, red — down or failed, gray — disabled or
stopped. Moving dashes show the edges that carry traffic now; the edge from an outbound to
the Internet gets thicker with the rate.

- Hover over an item to highlight everything that leads to it and everything it leads to,
  and to see its details. The popup also has an **on/off** switch and, for outbounds,
  inbounds and the router, **Start**, **Stop** and **Restart**:

  ![Connection map popup](images/connection-map-popover.png)

- Click an outbound, inbound, route, fallback or *Everything else* to open its settings
  dialog (operators and administrators). Changes are applied at once and the map is
  redrawn. Click the router or a source to open Settings.
- **Show disabled** hides or shows disabled items.
- **Zoom**: turn the mouse wheel over the map (the point under the cursor stays in place),
  or use **−** / **+**; the percentage button returns to 100%. **Fit to screen** (on by
  default) scales the map so that it fits the window and keeps it fitted when the window
  is resized. A map larger than the window gets scroll bars; drag an empty place to move
  it, or hold **Shift** and turn the wheel to scroll sideways. The zoom is remembered in
  the browser.
- **Full screen** (the last button) spreads the map over the whole screen; dialogs and
  popups work there too. **Esc** or the same button returns to the dashboard.

Each item shows a colored icon of its type, the ID, a short description (remote server,
directive and first parameter, port) and a metric on the right: latency for outbounds,
`#N` for routes, the number of connected clients for OpenVPN inbounds. The map is redrawn
every 3 seconds.

## Outbounds

![Outbounds](images/outbounds.png)

An outbound is one outgoing connection. The table shows the order (drag a row by its ⠿ handle to move it), the *Enabled* switch,
ID (*manual start* when autostart is off), type, whether statistics are collected, state with latency, and connection details (server, interface and tunnel
address), traffic sent and received with the current rates (when statistics are on).

Rows are tinted by state with the colors of the connection map: blue while the outbound is
connecting or reconnecting, red when it is down or failed. Disabled and stopped rows are gray
with dimmed text (the switches and buttons stay clear). Rows in good state are not tinted. The same applies to the inbounds table, to the *Outbounds* tab
of the Dashboard, to routes and to fallbacks (see below).

Row actions: ✏️ **Edit**, ▶ **Start**, ⏸ **Stop** (with confirmation), 🔄 **Restart**,
📄 **Connection log**, 🗑️ **Delete**. A stopped HOST or proxy outbound is no longer checked
and is skipped by fallbacks; routes that name it directly still use it.

A stopped or failed outbound keeps its state after a container restart: it is not started
again until **Start** or **Restart** is pressed (or its settings change, for a failed one).
The log is kept too, so the reason of the last failure stays visible.

**Add outbound** opens a menu with the nine types:

![Add outbound menu](images/outbound-add-menu.png)

Every outbound dialog has a **General** tab:

![General tab](images/outbound-general.png)

| Field | Meaning |
|---|---|
| ID | Unique among outbounds *and* fallbacks; empty → `<Type> <N>`. Renaming updates all references and does not interrupt a tunnel |
| Enabled | Off: the outbound is stopped and its routes are skipped |
| Start automatically when the router starts | On by default. Off: after the router starts, the outbound stays stopped until **Start** |
| Connection attempts | Default 3. Failed attempts in a row before the connection is considered lost; what happens next is set by *Restore lost connections* on the **Monitoring** tab |
| Reconnection timeout, seconds | Default 10. Pause between attempts |
| Statistics | Count traffic and draw it on the chart |
| Verbose | Off by default. Writes detailed debug information to the [connection log](#connection-log) (see below) |

All fields are validated before saving. Changes are applied immediately.

**Verbose** is meant for finding problems. A verbose outbound is marked *verbose log* in the
table, and its log keeps more lines: 3000 instead of 300 by default, both numbers are set in
[Settings → Miscellaneous](#miscellaneous). It adds:

- `debug:` lines from Proximity: the settings in effect, every attempt and state change,
  every connectivity check with its time, the routing table and the command line of the
  tunnel process;
- every connection that goes through the outbound: source, target, matched route, chain and
  process, and when it closes, its duration and traffic (connections shorter than 0.5 s may
  be missed; at most 20 new connections are listed per second);
- maximum verbosity of the external program: OpenVPN runs with `--verb 6` instead of
  `--verb 3` (every packet is logged), AmneziaWG with `LOG_LEVEL=verbose` instead of
  `error`.

Switch it off when the problem is found: OpenVPN at `--verb 6` writes thousands of lines.

### HOST Network

![HOST outbound](images/outbound-host.png)

Your own uplink. *Outgoing connection*:

- **Default host routing** — whatever route the host uses;
- **Specific network interface** — pick an interface (`eth0`, `wlan0`, …); add a
  *Gateway* when that interface has no default route of its own.

### SOCKS5 Proxy

![SOCKS5 outbound](images/outbound-socks5.png)

Server (IP or host name), port (1080), optional user name and password, *TLS to server*
with *Skip certificate check*, and *UDP relay* for UDP traffic through the proxy.

### HTTP Proxy

![HTTP outbound](images/outbound-http.png)

Server and port (3128). *Use this proxy server for all protocols* is on by default; turn it
off to set separate **HTTPS** and **FTP** proxy servers (empty → the HTTP proxy is used).
Proxy credentials and *TLS to proxy (HTTPS proxy)* are optional.

### Hysteria2

A Hysteria2 server: a fast proxy protocol over QUIC (UDP) that keeps its speed on lossy and
distant links, where TCP proxies slow down. It is popular with self-hosted servers and with
providers that hand out `hy2://` links. It needs UDP to pass: where the ISP cuts or throttles
UDP, pick another outbound (OpenVPN over TCP, an HTTP or SOCKS5 proxy).

| Field | Meaning |
|---|---|
| Paste link | A `hysteria2://` or `hy2://` link; **Fill** puts its server, port (or port range), password, SNI, obfuscation and *insecure* into the fields, and its name into an empty ID. The link itself is not stored |
| Server, Port | Default port 443 |
| Port range for hopping | Optional, `20000-30000` or `443,20000-30000`: the client changes the port within the range every *Hop every* seconds (empty: 30), past blocks of one port. The server must listen on the whole range (usually a DNAT rule on it). Overrides the port |
| Password | The password (or `user:password`) set on the server |
| Obfuscation (Salamander) | On when the server has `obfs: salamander`; then its password. It hides that the packets are QUIC |
| Server name, SNI | Empty: the server name. Set it for a server given by IP address or one that serves another name |
| Skip certificate check | For a self-signed certificate (`insecure=1` in a link) |
| Upload, Download, Mbit/s | Empty: the BBR congestion control finds the speed. Given: Hysteria2 sends at that speed whatever the losses (Brutal); set them near the real speed of your link, too high hurts |

The state check is a QUIC handshake with the server (with the Salamander password when
obfuscation is on, on the first port of a range); the password is first checked by mihomo
when traffic goes through. UDP traffic is relayed too. A wrong password shows as connection
errors in the [connection log](#connection-log) while the state stays good.

### SSH

Any server you can log in to with SSH becomes an exit: a VPS you already rent, a machine at
home or at work. Nothing has to be installed or set up there, `sshd` is enough (it must allow
TCP forwarding, `AllowTcpForwarding yes`, the default). SSH carries TCP only: UDP (QUIC,
games, voice calls) does not go through it, and the speed is moderate because all
connections share one encrypted TCP connection.

| Field | Meaning |
|---|---|
| Server, Port | Default port 22 |
| User name | The account on the server; it does not need to be `root` |
| Sign in with | **Password**, or **Private key**: paste the text of the key file (`~/.ssh/id_ed25519`, from `-----BEGIN … PRIVATE KEY-----` to the end), not a path; its public key must be in `~/.ssh/authorized_keys` of the user. *Key passphrase* only for an encrypted key. The key and its passphrase are checked when saving |
| Server host key | Optional. Pins the key of the server, one per line, as `ssh-keyscan <server>` or `/etc/ssh/ssh_host_ed25519_key.pub` on the server prints it (a host name at the start of the line is dropped). Empty: any server key is accepted, so a machine in the middle could pose as the server |

The state check is a TCP connection to the server, like for a proxy; the login itself is
checked by mihomo when traffic goes through, so a wrong password or key shows as connection
errors in the [connection log](#connection-log).

### OpenVPN

![OpenVPN outbound](images/outbound-openvpn.png)

Tabs: **General**, **OpenVPN**, **Authentication**, **Monitoring**.

**OpenVPN** tab (above):

- **VPN configuration file** — *Upload .ovpn file* or paste/edit the text; inline
  `<ca>`, `<cert>`, `<key>`, `<tls-auth>` blocks are supported. The editor numbers the
  lines and highlights them: directives, protocols and other keywords, host names, IP
  addresses, netmasks and ports, comments, inline block tags, certificates; private keys,
  static keys and the password of `<auth-user-pass>` are shown in red.
- **Use DNS servers pushed by VPN** (on for a new outbound) — resolve the domains of routes
  that target this outbound through the VPN's DNS.
- **Receive routes** — keep a route with the networks announced by the VPN; it is on only
  while the connection is up and can be switched off in the route list (see [Routes provided by a VPN](routes.md#routes-provided-by-a-vpn)).
  AmneziaWG has the same switch: its networks are the `AllowedIPs`.

**Authentication** tab:

![OpenVPN outbound, Authentication tab](images/outbound-openvpn-auth.png)

- **User name / User password** — answered automatically when the server asks.
- **OTP key** — base32 TOTP secret; *OTP code usage* is either *Answer the CHALLENGE
  prompt* or *Append code to the password*.
- **Private key password** — if the client key is encrypted.

Directives that would break Proximity's control (`dev`, `up`, `script-security`, `daemon`,
`management` …) are removed automatically. With **Receive routes** on, the routes pushed by
the server appear in Routes as **Routes of OpenVPN N**.

### WireGuard

For a WireGuard server of your own, or for a home or office network that has one (a router
with WireGuard, a NAS, a VPS). It runs inside the router: no extra program and no network
interface, so it is lighter than AmneziaWG. If plain WireGuard does not connect from your
network (the server never answers), use an [AmneziaWG](#amneziawg) outbound with a server
that supports it.

- **Upload .conf file** or paste the configuration as the WireGuard app or the server gives
  it; **Scan QR code from image** and **Convert vpn:// key** work as for AmneziaWG. A
  configuration with AmneziaWG keys (`Jc`, `Jmin`, `Jmax`, `S1`–`S4`, `H1`–`H4`,
  `I1`–`I5`) is refused: put it into an AmneziaWG outbound.
- **Use DNS servers from configuration** (on for a new outbound) — the `DNS =` servers
  answer for the domains routed to this outbound, through the tunnel: names that exist only
  in the home or office network work.

From the configuration Proximity takes `PrivateKey`, the first IPv4 and the first IPv6
address of `Address`, `MTU` (default 1408) and, of every `[Peer]`, `PublicKey`,
`PresharedKey`, `Endpoint` (an address or a name), `AllowedIPs` and `PersistentKeepalive`
(the first one set applies to all peers). With one peer everything sent to this outbound
goes to it, whatever its `AllowedIPs`; with several peers each needs `AllowedIPs` and gets
those networks. Which traffic comes here is decided by the routes, as for any outbound:
there is no *Receive routes* switch. `Table`, `PostUp` and the other wg-quick commands are
ignored. Ping does not go through it, as through a proxy.

The state check only resolves the name of the server: a WireGuard server answers nothing
but a handshake with a known key, so a server that is down keeps the state good while
connections through it time out. A [fallback](#fallbacks) with a health check by URL
notices it.

### AmneziaWG

![AmneziaWG outbound](images/outbound-amneziawg.png)

- **Upload .conf file** or paste the configuration. The editor highlights sections, keys,
  addresses and masks, the endpoint, numbers of the obfuscation parameters (`Jc`, `Jmin`,
  `Jmax`, `S1`, `S2`, `H1`–`H4`) and shows `PrivateKey` and `PresharedKey` in red.
- **Scan QR code from image** — choose a screenshot/photo of the QR code from the Amnezia
  app; it is decoded in the browser.
- **Convert vpn:// key** — paste the `vpn://…` key exported by the Amnezia app and press
  the button: it is replaced with a normal configuration.
- **Use DNS servers from configuration** (on for a new outbound) — use the `DNS =` servers
  for the domains routed to this outbound.

### DNS

Every outbound has a **DNS** tab: the DNS servers for the domains of the routes that lead
to this outbound. The query then leaves where the traffic leaves, so the provider of the
host does not see the names, and the answer fits the exit (the nearest servers of a site,
names that exist only behind a VPN).

![DNS tab](images/outbound-dns.png)

| Field | Meaning |
|---|---|
| DNS servers | Up to 8, one per line. `8.8.8.8` or `8.8.8.8:5353` — plain DNS; `tcp://8.8.8.8` — DNS over TCP; `tls://1.1.1.1` — DNS over TLS; `https://dns.google/dns-query` — DNS over HTTPS; `quic://dns.adguard-dns.com` — DNS over QUIC. Empty: the default servers of [Settings](#router) |
| Send the queries through | **This outbound** (default); **Host** — directly; **Router** — the routes decide by the address of the server; another outbound or a fallback. Choose another exit for an outbound that cannot carry DNS |

What an outbound can carry:

| Outbound | DNS through it |
|---|---|
| HOST, OpenVPN, WireGuard, AmneziaWG, SOCKS5 with *UDP relay* | Everything: UDP and TCP |
| SOCKS5 without *UDP relay*, HTTP proxy | No UDP. A server given by address is asked over TCP (`8.8.8.8` works as `tcp://8.8.8.8`); `udp://` and `quic://` servers are skipped with a warning. Many HTTP proxies open only port 443: use DNS over HTTPS then |

- A VPN outbound asks the servers of the VPN (the switch on its *OpenVPN* / *WireGuard* /
  *AmneziaWG* tab) together with the servers of this tab. All servers of an outbound are asked at
  once, the first answer wins.
- The domains of a route to a **fallback** are asked where its first working outbound asks.
- A domain is bound by `DOMAIN`, `DOMAIN-SUFFIX`, `GEOSITE`, `DOMAIN-KEYWORD`,
  `DOMAIN-WILDCARD` and `DOMAIN-REGEX` routes, the first route that matches wins, as for
  the traffic.
- A server given by name (`https://dns.corp.example/dns-query`) is resolved through the
  servers of the same outbound given by address (the DNS of the VPN, or one written by
  address on this tab), so a name that exists only behind the VPN works. Without such a
  server the default servers resolve it. Through a SOCKS5 or HTTP proxy the proxy resolves
  the name itself.
- The check target of AmneziaWG and the health check URL of a fallback are resolved by
  the DNS of the tunnel, where their connection goes.
- The servers in effect are shown in the outbounds table (`DNS …`) and in
  **Dashboard → Router configuration** (`nameserver-policy`). The whole rule, with
  servers given by name and fake-IP, is in [DNS](dns.md).

**Names in the settings.** A proxy server, a `remote` of an OpenVPN configuration, an
`Endpoint` of WireGuard or AmneziaWG, a check target and a time server may be given by name. Proximity
resolves such a name itself, by the same rules: through the DNS servers of the route that
takes its domain, otherwise through the default servers. Two things are guaranteed:

- the address is real: in transparent mode applications get placeholder addresses
  (fake-IP), a tunnel cannot connect to one;
- an outbound never asks for its own server name through itself (or through an outbound
  that waits for it): the name of a VPN server would otherwise wait for the VPN to come up.
  Such a name is asked from the remaining servers, in the worst case from the resolver of
  the system.

A name in the address of a DNS server itself (`https://dns.google/…`) is resolved by the
default servers that are given by address, or by the resolver of the system; a proxy
resolves it by itself. Use an address for a DNS server that is known only inside a VPN.

### Monitoring

Every outbound and inbound has a **Monitoring** tab. It starts with the recovery settings:

| Field | Meaning |
|---|---|
| Restore lost connections | On by default. When all *Connection attempts* fail, Proximity waits and starts a new series of attempts; the state is `reconnecting` with the message `recovery attempt N: …`. Off: the service becomes `failed` and waits for **Start** / **Restart** |
| Restore after, seconds | Default 60 (1…86400). Pause before a new series of attempts |
| Recovery attempts | Default 0 — unlimited. Otherwise the number of series in a row (1…1000) after which the service becomes `failed`. The counter is reset when the connection works again |

Recovery covers everything that can pass by itself: an unreachable server, a timeout, a
failed monitoring check, time that is not synchronized yet, a busy port of an inbound.
Errors of a tunnel or inbound that need your action are not retried and end as `failed`
at once: `… is required by server`, `invalid private key password`, `server certificate
is rejected`, an overlapping tunnel network, a broken configuration. `authentication
failed` is never restored either, so that rejected credentials are not repeated without
an end: with an OTP key the attempts of the current series are used (each with a fresh
code), without it — one attempt. A HOST or proxy outbound stays `failed` between the checks and
returns to `good` by itself; for it *Restore after* is the interval of these checks.

Tunnels (OpenVPN, AmneziaWG) also have the checks of a working connection below. A failed
check is one of the signals that the connection is lost: it starts reconnection without
waiting for the tunnel itself to notice.

![Monitoring tab](images/outbound-monitoring.png)

| Field | Meaning |
|---|---|
| Enable monitoring | Turn the checks on |
| Check every, seconds | Interval between checks |
| Wait for response, seconds | Timeout of one check |
| If check fails, repeat it, times | Retries before the tunnel is reconnected (attempts and pause — on the **General** tab) |
| Check target (host:port) | AmneziaWG: TCP target reached through the tunnel |

OpenVPN is checked by pinging the VPN gateway through the tunnel.

### Connection log

![Connection log](images/outbound-log.png)

The live log of an outbound (last 300 lines, 3000 with *Verbose*; see
[Miscellaneous](#miscellaneous)): process output, answered prompts, applied
routes, check results, starts and stops. It is saved in `logs/` of the settings folder and
survives container restarts. It refreshes every 1.5 s; **Follow new lines** keeps it scrolled to
the bottom, **Copy** copies the whole log, **Download** saves it as
`outbound-<ID>-<date>-<time>.log` (`inbound-…` for inbounds, time in UTC), **Clear** deletes
all its lines, also from `logs/`, after a confirmation (Administrator and Operator).

The log of an OpenVPN inbound keeps repeated failed packets short: a client with an old
configuration (a wrong `tls-crypt` key) or a scanner fails every few seconds, so only the first
failure of an address is written, with a hint, and the next ones are summed up once a minute
(*N more failed packets from …*). Most `peer info` lines of a handshake are left out too. With
*Verbose* every line is written.

By default **Start** and **Restart** empty the log too, so it shows only the new start; switch
this off in [Settings](#miscellaneous) to keep the history. Automatic reconnections, the restart
of the router and changed settings never clear a log.

Lines are highlighted (the same in the inbound log):

| Look | Lines |
|---|---|
| gray date, bold time | the time stamp of every line |
| red text, red bar on the left | errors: *failed*, *refused*, *timeout*, *panic*, *fatal*, *AUTH_FAILED* … |
| amber text, amber bar | warnings: *warning*, *retry*, *reconnect*, OpenVPN *Note:* lines |
| green | success: *Initialization Sequence Completed*, *Peer Connection Initiated*, *VERIFY OK* |
| teal | Proximity's own events: *starting*, *stopped* |
| dimmed | debug details: `net_route_…`, `TLS:`, `Timers:` |

Inside a line, IP addresses (with mask and port) are blue, quoted text is teal, and level
words such as `level=warning` or `[ERROR]` become colored labels. Web links (`http://`,
`https://`) are clickable and open in a new browser tab. The counters next to the line
count show how many errors and warnings the log has.

## Routes

![Routes](images/routes.png)

Routes are checked from top to bottom; the first match wins. Drag a row by its ⠿ handle to
change the order. The table shows the order,
the *On* switch, ID, directive, parameters (comments dimmed), the target and **Hits**: how
many connections the route has matched and when the last one came. Rows with a ⚠ are
involved in a warning listed at the top. **Everything else (MATCH)** at the bottom sets the
default target and shows its hits.

**Route hits** above the table is a stacked bar chart: matches per interval (10 s, 30 s or
2 min for the 5m / 15m / 1h range) by route, the seven busiest routes by name and the rest
as *Other*. Hover a bar for its numbers, click a legend entry to hide it. The counts come
from mihomo itself (every rule counts its matches) and are read every 2 seconds; they
survive reloads of the router and restarts of Proximity, the chart keeps the last hour
(also over a restart, see [Troubleshooting](troubleshooting.md#the-charts-have-a-gap-after-a-restart)). **Reset** sets all counters to zero.
mihomo stops at the first matching rule: a route whose every rule an earlier route already
has gets *never* in the **Hits** column, the tooltip names that earlier route. When only some
rules are shared, their matches count for the earlier route.

A route row is tinted by the state of its target: red when the target outbound is down or
failed, the fallback has no alive outbound, or the target does not exist; blue while the
target is connecting or reconnecting; yellow when the route is involved in a warning; gray
when the route is off. The states refresh every 3 seconds.

- **Add route** / ✏️ — the editor with syntax highlighting, a toolbar (**Load from file**,
  **Save to file**, **Sort A–Z**) and a live preview of the generated router rules:

  ![Route editor](images/route-dialog.png)

  Domains, subdomains, wildcards, IP addresses, masks, ports, options and comments get
  their own colors; impossible values (an octet above 255, a mask above 32) are underlined
  in red. The expandable **Router rules** list below the editor is highlighted the same
  way, numbered, and has a **Copy** button. The colors are listed in
  [Routes](routes.md#fields-of-a-route).

- 🔒 **provided** routes come from a VPN outbound with *Receive routes* on; they are
  read-only (👁 to view) and switch themselves on and off with the connection, but can be
  moved and switched off by hand (then they stay off until switched on again).
- **site** routes come from a [static site](#statics): the same rules, but they follow the
  site (on while it is on) and hold its hosts.
- **Router configuration** — the complete generated mihomo configuration, read-only, with
  numbered lines and highlighting: keys, strings, numbers and `true` / `false`, IP addresses
  and masks, domains, ports, outbound and fallback names; the `rules` list is highlighted
  like the router rules preview. **JSON / YAML** switches the format (remembered by the
  browser): JSON is exactly what mihomo receives, YAML is the same data in the usual mihomo
  form. **Hide passwords** (on by default, remembered by the
  browser) replaces passwords and private keys with `"<hidden>"`; the toolbar shows how many
  values are hidden. **Copy** puts the configuration on the clipboard, **Save** downloads it as
  `mihomo-config-<date>-<time>.json` or `.yaml` (time in UTC); both take the configuration
  as shown, in the selected format, so
  with hidden passwords it can be shared but not used as is:

  ![Router configuration](images/router-config.png)

Routes, fallbacks and the default target can also be edited from the
[Connection map](#connection-map): click a route, a fallback or *Everything else*.

The full reference, with all directives, normalization rules and recipes, is in
[Routes](routes.md).

### Fallbacks

![Fallbacks](images/fallbacks.png)

The **Fallbacks** section at the bottom of the Routes page lists proxy groups. A fallback
is a group of outbounds that routes can target as one. Order matters: the
first usable member is used. The *Enabled* switch stands before the ID. A fallback row is
red when none of its outbounds is in good state.

![Fallback dialog](images/fallback-dialog.png)

| Field | Meaning |
|---|---|
| ID | Unique among outbounds and fallbacks; empty → `Fallback <N>` |
| Enabled | Off: the fallback and its routes are skipped |
| Outbounds (in priority order) | Add with *Add outbound…*, reorder by dragging the ⠿ handle, remove with ✕. The list offers the same targets as *Everything else*, except fallbacks: **Built-in** (`DIRECT`, `REJECT`) and **Outbounds** |
| Enable health check | **Off** (default): the first member that Proximity sees as good. **On**: mihomo requests *Health check URL* through every member each *Interval* seconds and uses the first that answers |

Built-in members are always usable: `DIRECT` as the last member sends traffic past the
proxies when all of them are down, `REJECT` blocks it instead of leaking it directly. With
the health check on, `REJECT` never answers the check, so it is chosen only when no other
member answers.

## Inbounds

![Inbounds](images/inbounds.png)

An inbound is an incoming connection point: clients connect to a port of Proximity and
their traffic leaves through the selected outbound. **Add inbound** offers two types:
**SOCKS5 Inbound** (a SOCKS5 proxy server) and **OpenVPN Inbound** (an OpenVPN server).
Changes are applied immediately: saving restarts only the affected inbound, and a change
of users does not interrupt other clients.

The table shows the *Enabled* switch before the ID, then the port, the outbound, the state, connected OpenVPN clients (hover the
counter for names and addresses), users and traffic. Actions: ▶ **Start**, ⏸ **Stop** (with
confirmation), 🔄 **Restart**, 📄 log (kept across restarts). A stopped or failed inbound
keeps its state after a container restart.

### General

| Field | Meaning |
|---|---|
| ID | Unique among inbounds; empty → `SOCKS5 <N>` / `OpenVPN <N>` |
| Enabled | Off: the port is closed |
| Start automatically when the router starts | On by default: the inbound starts with the router (unless it was stopped or failed) |
| Connection attempts | Default 3. Failed starts in a row before the inbound is considered lost; what happens next is set by *Restore lost connections* on the **Monitoring** tab (see [Monitoring](#monitoring)) |
| Reconnection timeout, seconds | Default 10. Pause between attempts |
| Statistics | Count upload and download traffic of the inbound |
| Verbose | Off by default. The inbound log gets `debug:` lines: settings, attempts, state changes, clients that connect and disconnect (OpenVPN), and every connection of its clients with its duration and traffic. The OpenVPN server runs with at least `verb 6`, and the log keeps more lines (3000 by default) |
| Port number | Unique, `7800…7898` (the range published by the Docker files); empty → the first free port |
| Outbound | **Router** — the routes decide, like for the proxy port; **Host** — the host network connection, routes are skipped; or one of the outbounds — everything goes there |

An inbound does not start (state *failed* with the reason) when its outbound is disabled
or deleted, or when anonymous connections are off and there is no enabled user.

### SOCKS5

| Field | Meaning |
|---|---|
| Listen address | `*` or an IPv4 address of the host |
| UDP relay | SOCKS5 `UDP ASSOCIATE` |
| TLS | SOCKS5 over TLS. The certificate and the key are generated (self-signed) when TLS is switched on; replace them or press **Regenerate** |

### OpenVPN

![OpenVPN inbound, Server tab](images/inbound-openvpn.png)

The OpenVPN inbound dialog has the tabs **General**, **Server**, **Clients**, **Security**,
**Keys and certificates** and **Users**. When a field is invalid, saving opens its tab.

| Tab | Fields |
|---|---|
| Server | *Public address* and *Public port* (what clients connect to; written to exported configurations), *Protocol* UDP/TCP, *Listen address*, *VPN network* (when empty: `10.<X>.<N>.0/24`, where `<X>` is 64–191 and fixed for this installation, so two installations rarely collide), *Maximum clients*, *Tunnel MTU* (1420 for a new inbound: packets of the tunnel fit a 1500-byte link without fragments), *Log verbosity* |
| Clients | *Route all client traffic through the VPN*, *Clients can reach each other*, *Additional routes* (one IPv4 network per line, up to 64; addresses and masks are highlighted, an invalid line is underlined in red and blocks saving), *DNS servers* (empty: the Proximity resolver `198.18.0.2`, which answers with placeholder addresses so that domain routes work for VPN clients; a client that asks another server gets a real answer. Another Proximity that uses this inbound as its tunnel resolves the names of its settings through the tunnel: give real servers here, or it reports *only placeholder (fake-IP) addresses*) |
| Security | *Data ciphers*, *HMAC digest*, *Minimum TLS version*, *Renegotiation*, *Keepalive*, *Require one-time code (TOTP)* with the *TOTP key* |
| Keys and certificates | CA certificate and key, server certificate and key, client certificate and key, TLS-crypt key. The fields highlight the `BEGIN` / `END` lines; the body of private and static keys is red |

An inbound made by an older version may keep the old defaults: the network `10.77.<N>.0/24`
(the same on every installation, so two linked instances overlap) and the MTU 1500 (the
packets on the wire grow over 1500 bytes and are fragmented). The **General** tab then shows
*This inbound keeps old defaults*; **Use new defaults** clears *VPN network* (a network of
this installation is allocated on save, clients reconnect with new addresses) and sets the
MTU to 1420. After an MTU change export the client configuration again.

Keys, certificates, the TLS-crypt key and the TOTP key are generated automatically when
the dialog opens. Every field can be edited (paste your own PEM text) or regenerated with
its **Regenerate** button; *Regenerate CA and all certificates* replaces the whole chain.
After regeneration clients need new configuration files.

The server accepts only the current client certificate. **Regenerate** of the client
certificate is therefore the way to take access away from everybody who has an old
configuration file: after **Save** the old certificate (and any other certificate of the
same CA) is rejected, the inbound log says `client certificate is rejected: it is not the
current client certificate of this inbound`. Export the configuration again for those
who stay.

All users of an inbound share the client certificate and the TOTP key; they differ by user
name and password. With TOTP on, clients are asked for the code together with the password
(`static-challenge`); a client that cannot show a prompt may append the code to the
password.

A one-time code works once. The same code is accepted again only from the same user at
the same address — that is a quick reconnect of the same client. Another user or
another address gets `AUTH_FAILED` (inbound log: `one-time code of user '…' is already
used`) and connects with the next code, at most 30 seconds later. A Proximity outbound
with an OTP key waits for the next code by itself.

After a login the client holds a token and is not asked for a code again: not when the
keys are renewed, and not after a restart of the inbound or of Proximity. The token is
tied to the server key and the TOTP key (regenerate one of them and every client enters
a new code), and a client with a token is still refused when its user is disabled or
deleted.

`ping` of clients: the router carries only TCP and UDP, so a ping to another host could
not follow the routes and would leave through the host connection. It is rejected at
once (*Packet filtered*); `ping` of the server's tunnel address works. An inbound whose
*Outbound* is **Host** sends everything straight to the host connection, and its clients
may ping.

### Users

![Inbound users](images/inbound-users.png)

| Element | Meaning |
|---|---|
| Allow anonymous connections | SOCKS5: no authentication at all, the list is not checked. OpenVPN: a client with the certificate connects without user name and password |
| User list | *Enabled*, *User name*, *Password* (⚡ generates a random one), delete |
| Export configuration (OpenVPN) | Saves the inbound and opens a read-only, highlighted preview of the client configuration with **Copy to clipboard** and **Export**. The file is named `<ID>-<username>.conf`. *Embed user name and password* writes the credentials into the file (OpenVPN 2.6 or newer) |

![Client configuration](images/inbound-export.png)

Disabling or deleting an OpenVPN user, or changing the password, disconnects the sessions
of that user at once: the client is told to stop and does not wait for its keepalive
timeout.

## Tools

Three checks for the questions "which outbound does this need?" and "where is the time
lost?". They are open to Operators and Administrators and need a running router; all make
real connections.

### Address check

![Address check](images/tools-lookup.png)

Type a name, `name:port`, an address or a URL (`https://host/path` takes port 443,
`http://` port 80; without a port 443) and press **Check**. The last six checks stay as
tags next to the button.

- **The path** — the connection is sent through the proxy port of the router, as an
  application would: the route that took it (with the matched rule, e.g.
  `DomainSuffix(corp.example)`), the fallback and the outbound that carried it, and the
  result: *connected in N ms* or the error of the router (refused, timeout, no DNS answer).
  A SOCKS5 or HTTP proxy says "connected" before it reaches the target, so through such
  an outbound the check asks the target itself: port 80 gets an HTTP `HEAD` request, port
  443 a TLS handshake, and the time runs until the target answers (any answer counts,
  the certificate is not checked). On other ports there is nothing to ask: the result is
  *accepted by the proxy*, the check keeps the connection open for 5 seconds and reports
  an error when the far side closes it in that time.
- **Router DNS answer** — what the router resolves the name to with its own DNS servers
  (the DNS of the route, see [DNS](architecture.md#dns)).
- **The table** — the same name and port through every active outbound and `DIRECT`:
  - **DNS of the outbound** — every DNS server that answers for the domains routed to it,
    asked through the outbound itself (`server#outbound`); an address that differs from
    the router answer is orange. A plain server is asked over UDP, `quic://` over QUIC
    (UDP too), `tcp://`, `tls://` and `https://` as usual, `system` is the resolver of the
    container.
  - **TCP connection** — the time to connect through the outbound, or the error.
  - **QUIC (UDP)** — for port 443 only: the time of a QUIC handshake (the transport of
    HTTP/3) with the target through the outbound, or a grey *no QUIC* with the reason in
    its tooltip. It tells that UDP passes the outbound, as QUIC sites, calls and games
    need. *no QUIC* is a note and not an error: many sites have no HTTP/3 and do not
    answer, a SOCKS5 outbound without *UDP relay* and an HTTP proxy carry no UDP; the
    site opens over the TCP connection all the same.
  - The row of the outbound that carries the route is green and marked ★ *route*.

### Ping

![Ping](images/tools-ping.png)

Type an address or a name (it is resolved by the router), choose the number of requests
and the TCP port for proxies, press **Ping**. The picture shows every way out: Proximity
on the left, the outbounds in the middle, the target on the right. An edge is green when
every request was answered, amber when some were lost, red and dashed when none; its label
gives the average time and the loss, or the error. The dots in an outbound show every
request (higher is slower, ✗ is lost). The table below has sent, received, loss and
min / average / max.

- **ICMP** through `DIRECT`, HOST outbounds and tunnels: `ping` with the routing mark of
  the outbound (its table) or its interface, so it leaves exactly where the outbound sends
  traffic.
- **TCP** through SOCKS5 and HTTP outbounds: a proxy does not carry ICMP, so every request
  is a timed TCP connection to the chosen port (on ports 80 and 443 until the target
  answers, on other ports *accepted by the proxy*, as above).
- With host capture on, the thick edge with *clients ↗* is the way a ping of a client to
  this address takes (by the IP routes); when the route of the address goes to a proxy,
  clients' pings to it are not answered.
- `ping <name>` on a captured host (or on a client of an inbound) gets fake-IP
  (`198.18.x.x`) from the DNS of the capture, and mihomo answers an echo request to fake-IP
  itself at once (*fake ping echo* in its log), past the rules: the reply comes in under a
  millisecond even when the target or the outbound is down, and even for a name that does
  not exist. Such a ping says nothing; ping the address, or use this tool, which resolves the
  name through the router and pings the real address. The tool shows this note when you
  type a name.

### Latency by stage

![Latency by stage](images/tools-timing.png)

Type a URL (without a scheme it is `https://`), choose the number of requests (1, 3, 5
or 10) and press **Measure**. A `GET` request goes through the proxy port as a client's
(the row *Route*, with the matched rule and the chain) and through `DIRECT` and every
active outbound; the requests of one way go one after another, the ways at the same time.

- **Router DNS answer** — the addresses and the time of the router DNS. It is asked first
  and stays in the cache of the router, so the requests below do not wait for DNS again.
- **Connect** — from the request to the moment the router has its connection to the target
  (the start of the connection in mihomo). Through a SOCKS5 or HTTP outbound this includes
  the far proxy reaching the target; through a tunnel, the way through the tunnel. *—*:
  the router did not report the connection and its time is in the next stage.
- **TLS** — the TLS handshake with the target (zero for `http://`).
- **Wait** — from the request to the first byte of the answer: the work of the server.
- **Transfer** — the rest of the answer (at most 64 MiB is read).
- **Total**, with min … max over the runs, and the answer: status, size, failed runs.

Every stage shows the median of the runs, the bar draws them to scale.

The certificate of the server does not have to pass the check: the tool measures time, so
the request goes on in any case. When the container does not vouch for the certificate, a
grey mark next to the status names the reason in its tooltip (the issuer is not known, the
name does not match, the certificate has expired). A browser may open the same site
without a warning: it has a store of certificates of its own (with those of a company or
of a country) and fetches an intermediate certificate that the server did not send, while
the container knows only the public list of Debian (`ca-certificates`) and the file of
`SSL_CERT_FILE`.

Reading it: a slow **Connect** on one outbound only is the way out (a far proxy, a
tunnel); a slow **Wait** everywhere is the server; the *Route* row much slower than the
outbound it uses points at the router itself. A repeatable benchmark against `curl`
is the stand `latency` ([development](development.md)).

## Statics

![Statics](images/statics.png)

A static site is answered by Proximity itself, as a web server: a program asks
`http://stub.example/`, the route of the site sends the connection here, and the page
comes from the files of the site whose host matches. Use it for stubs of internal services,
a local mirror of a few pages, a fixed JSON answer for a test, a page instead of a blocked
site.

| Column | Contents |
|---|---|
| **Enabled** | Switch: a disabled site answers nothing and its route is off |
| **ID** | Name of the site, also the route target; the tag shows **HTTP** or **HTTP + HTTPS** |
| **Hosts** | Names the site answers |
| **Files** | Number and total size; hover for the list |
| **Route** | *routed* — the route of the site sends its hosts here; *switched off* — off by hand in Routes; *site is off*; *no route* — the site has only `*` or no hosts |
| **Requests** | Requests since the start, time of the last one, answers with 4xx/5xx, TLS handshakes refused because HTTPS is off |
| **Sent** | Bytes of the answers |

Rows are dragged by the handle to change the order (it only orders the list). ✏️ edits a
site, 🧹 resets its counters, 🗑️ deletes it with its route. **CA certificate** downloads
the certificate of the Proximity CA (see HTTPS below).

**Add site** opens the dialog:

![Static site dialog](images/static-dialog.png)

1. **ID** — empty gives `Site N`.
2. **HTTPS** — off by default: the site speaks plain HTTP only.
3. **Hosts**: `example.com`, `*.example.com` (its subdomains) or `*` (any host that no
   other site has). A pasted URL is cut to its host. A host belongs to one site only. The
   exact host wins, then the nearest `*.` name, then `*`.
4. Files of the site:
   - **New text file** — path, content type (empty: by the extension), status (200 by
     default; 404, 503 and others for stubs) and the text;
   - **Upload to** — the folder of the site where uploads go, for example `/assets/img/`;
     empty: the root. It is not saved, only the paths of the files are;
   - **Upload files** — the picked files land in that folder (`/assets/img/logo.png`);
   - **Upload folder** — every file keeps its place inside the picked folder, under the
     *Upload to* folder (`site/js/app.js` → `/js/app.js`, or `/static/js/app.js` with
     `/static`); the name of the picked folder itself is dropped;
   - ✏️ edits a text file, ⬇ downloads a file, 🗑️ removes it; a path or a status is
     changed right in the table.

**The route.** Saving a site with hosts adds a route **Routes of &lt;site&gt;** at the
**top** of Routes (`DOMAIN-WILDCARD`, one line per host, `*` left out: a route for every
name would take all traffic). It is marked *site*, follows the hosts of the site, is on
while the site is on and can be moved and switched off in Routes like a route of a VPN. A
site is also a target of your own routes (for example `IP-CIDR` of an address): a request
whose host no site has gets the site the route points to.

Paths: `/` is the main page; a folder answers with its `index.html` with or without the
trailing slash (`/docs` and `/docs/` → `/docs/index.html`); `*` answers every path that the
site has no file for (a single-page application, or one stub for a whole API). Everything
else gets 404. A file is up to 64 MB.

**HTTPS.** Off, a TLS handshake to the site is refused at once: a browser that tries
`https://` first (Chrome *HTTPS Upgrades*, Firefox *HTTPS-First*) goes on with `http://`;
type `http://` in the address bar if it does not. The refusals are counted in *Requests*.
On, HTTPS works on any port (`443`, `8443`, …) with a certificate issued on the fly by the
**Proximity CA**: download it with **CA certificate** and add it to the trusted certificates
of the client once (the system store, a browser, `curl --cacert`), or the browser warns that
it cannot verify the site.

The files are not in `proximity.json`: they are kept in `static/files/` of the settings
folder, named by their SHA-256, and the backup carries them. A file that no site uses any
more is removed an hour after it was uploaded or last used. The counters live in memory and
start from zero after a restart.

> Upgrading from an earlier version: Static Sites used to be an outbound type. Every site
> of such an outbound becomes a site of its own (the first one keeps the ID of the
> outbound, so routes to it keep working), with HTTPS off, and gets its route at the top
> of Routes. The outbound is removed from fallbacks and DNS exits.

## Settings

![Settings](images/settings.png)

The page has tabs like the Dashboard: **Service** (the router service and the backup),
**Router**, **Users** (Administrator only) and **Miscellaneous**. The browser remembers the
open tab.

### Router service

The state of the router (mihomo) and the **Start**, **Stop** and **Restart** buttons
(Operator and Administrator). **Stop** asks for confirmation: the proxy port, the
inbounds and the tunnels (OpenVPN, AmneziaWG outbounds) stop, host traffic is no longer
captured (it goes directly); all outbounds stop. **Start** starts the outbounds and
inbounds that have *Start automatically* on and were running before. **Restart** starts a new mihomo process; it also starts a stopped
router.

*Start the router when the container starts* (Administrator, applied at once):

| Option | Router state before the container restart | After the restart |
|---|---|---|
| on | running | running |
| on | stopped | stopped |
| off | any | stopped |

The router state is saved to `router.json` in the settings folder.

### Backup and Restore

Administrator and Operator. *Export configuration* downloads one JSON file with outbounds
and inbounds (including passwords, VPN keys and certificates), fallbacks, routes and
settings; *Import configuration* replaces them after confirmation. The files of
[static sites](#static-sites) are inside the same file. A file written by a
version without inbounds keeps the current inbounds. User accounts are not included; an
Operator's import keeps the current settings.

*Clear configuration* (Administrator only) starts over: after a confirmation it deletes all
outbounds, inbounds (with their users, keys and certificates), fallbacks and routes, returns
every setting to its default and resets the traffic counters, unreachable routes, route
hits and the charts. User accounts and signed-in sessions stay. The data cannot be
restored, so export the configuration first if you may need it.

### Router

| Setting | Meaning |
|---|---|
| Proxy port (HTTP + SOCKS5) | mihomo mixed port, default 7899. In bridge mode it must match the port published by Docker |
| Bind address | `*` = all addresses. In host mode `PROXIMITY_PROXY_BIND` overrides it |
| Router log level | mihomo log level: `silent`, `error`, `warning`, `info`, `debug` |
| Route all outgoing connections of the host through Proximity | Transparent capture. Available only in host network mode (Linux, `docker-compose.yml`) |
| Keep ping of the host on its routes | On by default. Ping cannot pass a proxy: with this option a ping goes out directly only to addresses whose route (or the default target) is **DIRECT** or a **HOST** outbound, goes through the tunnel when the route is an OpenVPN or AmneziaWG outbound, and other addresses (proxies, fallbacks, REJECT) do not answer. A GEOIP route is checked by the networks of its country from the GeoIP database, also when it goes to a tunnel. Off: every ping of the host leaves directly, past the routes |
| IPv6 | Enable when the host has IPv6; otherwise IPv6 traffic bypasses the routes |
| Default DNS servers | For the domains that no outbound with its own [DNS servers](#dns) takes: routes to `DIRECT` and to outbounds without servers, and everything else unless the default target has its own servers. The same forms as on the DNS tab. Empty: the resolver of the system (`/etc/resolv.conf` of the container); while the host is captured, the real servers of the host ([The resolver of the host](dns.md#the-resolver-of-the-host)) |
| Send the queries through | **Host** — directly (default); **Router** — the routes decide by the address of the server; an outbound or a fallback — through it |
| Enable connectivity checks | Periodically check HOST outbounds and proxy servers |
| Probe target (host:port) | Target for HOST checks, default `1.1.1.1:443` |
| Check interval, seconds | How often |
| Unreachable routes: Maximum count | Size of the *Unreachable routes* list on the Dashboard, default 100. The oldest entries are removed first |
| Unreachable routes: Maximum lifetime | Entries that did not repeat for this time are removed, default 1 day |

Only an administrator can change these settings; other roles see them read-only.

### Users

Administrators manage accounts here: **Add user**, change role or password (leave the
password empty to keep it), delete. *Anonymous users can view the dashboard* is applied at
once. Roles:

| Role | Can |
|---|---|
| Administrator | everything, including users and settings |
| Operator | edit outbounds, inbounds, fallbacks and routes; export and import the configuration |
| User | view everything except secrets |

Every user can change their own password from the user menu in the header. A password
change signs the user out of all other sessions.

### Miscellaneous

**Time synchronization.** OpenVPN needs exact time: certificates have a validity period and
one-time codes (TOTP) change every 30 seconds. Proximity never changes the host clock.
Instead it compares the host clock with NTP servers:

| Result | State | What happens |
|---|---|---|
| The host clock differs by no more than the allowed deviation | 🟢 *Host clock is used* | Everything uses the host clock |
| The host clock is wrong | 🟡 *Proximity's own time is used* | OpenVPN clients and servers run with the measured offset (through `libfaketime`), one-time codes are generated and checked with the corrected time |
| NTP servers do not answer, but the host reports a synchronized clock (NTP daemon on the host) | 🟢 *Host clock is used* | As above |
| NTP servers do not answer and the host clock is not synchronized | 🔴 *Time is not synchronized* | OpenVPN does not start; the check is repeated every 10 s; the message ends with the error of the first server (a name that does not resolve, a blocked port) |
| *Check the time* is off | ⚪ *Time check is off* | No NTP requests; everything uses the host clock as it is and OpenVPN does not wait |

When the host clock is set (an NTP daemon of the host steps it after boot, a user changes
it), Proximity notices it within 2 s, moves its own offset by the step and checks again at
once. Every change of the state goes to the system log (`time: …`).

The state, the last result and **Check now** are shown at the top of the section.

| Field | Meaning |
|---|---|
| Check the time | On by default. Off: no time check at all, see above; for a host whose clock is surely right when nothing else helps |
| Synchronize automatically | On by default: NTP servers `time.cloudflare.com`, `time.google.com`, `pool.ntp.org`, allowed deviation 1 s, check every hour. Off: the fields below |
| NTP servers | 1…10 host names or IP addresses, optionally with `:port` (default port 123) |
| Allowed deviation, seconds | 1…600. A larger deviation of the host clock switches to Proximity's own time |
| Check interval, seconds | 60…86400 |
| Wait for synchronization, seconds | Default 60, 5…600, also in automatic mode. Every OpenVPN client and server waits for synchronized time before it starts; when the time is still not synchronized after this wait, the connection fails (*failed*) and is started again with **Start** / **Restart** |

UDP port 123 to the NTP servers must be open. When Proximity captures the host traffic, its
own NTP requests bypass the capture. The names of the NTP servers are asked from the DNS
servers of the host directly (past the router and the capture), then through the router.

**Event log** — how many lines the log of every outbound and inbound keeps, and when it is cleared:

| Field | Meaning |
|---|---|
| Lines to keep in normal mode | Default 300, 10…100000. For connections with *Verbose* off |
| Lines to keep in Verbose mode | Default 3000, 10…100000. For connections with *Verbose* on |
| Clear the log when a connection is started or restarted | On by default. **Start** and **Restart** of an outbound or inbound empty its log first. Automatic reconnections, the restart of the router and changed settings keep the log |

The limits apply at once to all logs, also of stopped connections: older lines are removed,
connections are not restarted. The log files in `logs/` are rewritten on the next line.

**Diagnostics** (Operator and Administrator). **System log** opens the log of Proximity
itself and of its router in the same window as the log of a connection (follow new lines,
copy, download, clear): starts and stops, applied configurations, the DNS servers of the
host, warnings and errors. It is the output of the container (`docker logs`), kept in
memory since the container started (the last 10000 lines), so it is there when the host is
far away.

**Create report** downloads one ZIP file to send to whoever helps you
(`proximity-report-<date>-<time>.zip`, ready in up to 10 seconds):

| File | What is inside |
|---|---|
| `summary.txt` | Version, uptime, host network and capture, router state and failure, warnings, problems of the settings file, DNS servers of the host and the file they came from, clock, every outbound and inbound with its state |
| `status.json` | The same and more for a program: states, traffic, unreachable routes |
| `checks.txt` | Every DNS server of the host asked right now (through `DIRECT` of the router when it runs), `example.com` through the router and through the resolver of the container |
| `config.json` | The configuration; passwords, user names of proxies and VPNs, keys, the inline blocks of OpenVPN profiles, `PrivateKey` and `PresharedKey` of WireGuard and AmneziaWG and password hashes are replaced with `<redacted>` |
| `router.json` | The configuration of mihomo with passwords, user names and secrets replaced |
| `network.txt` | `ip address`, `ip rule`, `ip route show table all` (IPv4 and IPv6), `iptables -S` and `ip6tables -S` of the tables filter, nat and mangle, `ipset list -t` |
| `host-files.txt` | The files with the DNS servers of the host (`/run/NetworkManager/…`, `/etc/resolv.conf`, `/run/systemd/resolve/resolv.conf`), `/etc/hosts`, `ip_forward` |
| `storage.txt` | The files in the settings and runtime folders: mode, time, size (no content) |
| `logs/` | The system log and the log of every outbound and inbound |

Addresses of servers, names of inbound users and certificates stay: they are needed to
understand the setup. Look through the file before you send it to a stranger.

## Themes

The 🎨 button in the header opens the theme menu; the choice is stored in the browser
(`proximity-theme`). *System* follows the light or dark setting of the operating system.

![Theme menu](images/themes-menu.png)

| Section | Themes | Source and license |
|---|---|---|
| **Proximity** | System, Light, Dark | built in |
| **Design systems** | Primer Light, Dark, Dark Dimmed | [Primer](https://primer.style/foundations/color) (GitHub), MIT |
| | Material 3 Light, Dark (baseline scheme) | [Material Design 3](https://m3.material.io/styles/color/roles), Apache-2.0 |
| | Fluent 2 Light, Dark | [Fluent 2](https://fluent2.microsoft.design/color-tokens), MIT |
| | Human Interface Light, Dark (system colors) | [Apple HIG](https://developer.apple.com/design/human-interface-guidelines/color) |
| | Atlassian Light, Dark | [Atlassian Design System](https://atlassian.design/foundations/color), Apache-2.0 |
| | Geist Light, Dark | [Geist](https://vercel.com/geist/colors) (Vercel) |
| **Community palettes** | Catppuccin Latte, Mocha | [catppuccin/palette](https://github.com/catppuccin/palette), MIT |
| | Rosé Pine Dawn, Rosé Pine | [Rosé Pine](https://rosepinetheme.com/palette), MIT |
| | Nord Light, Nord | [Nord](https://www.nordtheme.com/docs/colors-and-palettes), MIT |
| | Alucard, Dracula | [Dracula](https://draculatheme.com/spec), MIT |
| | Tokyo Night Day, Tokyo Night | [tokyonight.nvim](https://github.com/folke/tokyonight.nvim), Apache-2.0 |
| **Social networks** | Facebook Light, Dark; X Default, Dim, Lights out; LinkedIn Light, Dark | colors of the public web pages; no logos, no affiliation |
| **Code editors** | 10 Visual Studio Code themes, 3 Arc+ themes | MIT |

A theme sets the colors, the font family, the corner radius (pill buttons in Material 3,
X and LinkedIn), the header, the side menu and the colors of the rule and config editors.
Fonts are not downloaded: a missing font falls back to the system one.
In a dark theme the side menu never has the color of the page: where the palette paints both
alike, the menu gets a lighter surface with a hint of the primary color, a border on its
right edge and a colored mark at the selected item. The built-in *Dark* has a side menu in a
lighter shade of its header on the black page. High contrast themes keep their colors and
get the border only.
*Load VS Code theme…* adds a `.json` color theme of Visual Studio Code (several files of one
extension, with `include` and `package.json`, at once).

The page declares `color-scheme: only light` or `only dark`, so the forced dark mode of
Chrome (`chrome://flags/#enable-force-dark`) does not repaint the chosen theme.

![All bundled design themes on the Outbounds page](images/themes.png)

![Dark theme](images/dashboard-dark.png)

![Connection map in the dark theme](images/connection-map-dark.png)

![Outbounds in the dark theme](images/outbounds-dark.png)
