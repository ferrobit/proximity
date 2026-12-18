# HTTP API

The web UI talks to Proximity through a small JSON API on the same port (8899). You can
use it for scripting: provisioning outbounds, toggling routes, exporting backups.

- [Conventions](#conventions)
- [Authentication](#authentication)
- [API endpoints reference](#api-endpoints-reference)
- [Examples](#examples)

## Conventions

- Request and response bodies are JSON (`Content-Type: application/json`).
- **Every request other than `GET` must have the header `X-Requested-With`** (any value).
  Without it the server answers `403 request header does not exist`. This protects against
  cross-site requests.
- Errors: HTTP status `4xx` and `{"error": "message"}`.
- IDs in paths are URL-encoded: `OpenVPN 1` → `OpenVPN%201`.
- Each response carries `X-Proximity-Time` — server processing time in milliseconds.
- Each response carries `X-Proximity-Instance` — a mark of the running process, new after
  every start. The web UI compares it with the first value it saw and reloads the page
  when it changes (after an update or a restart).

## Authentication

Sign in with `POST /api/login`; the server sets the `proximity_session` cookie (HTTP-only,
7 days; `Secure` when the UI is served over HTTPS, see `PROXIMITY_TLS` in
[Getting started](getting-started.md)). Send the cookie with later requests.

Failed logins are limited per client address and per user name: after 5 failures both are
locked for 1 minute, every next failure doubles the lock up to 1 hour, a successful login
clears the count. A locked login answers `429` with `too many failed logins, try again in …`
before the password is checked.

Access levels:

| Level | Role |
|---|---|
| 0 | anyone (anonymous) |
| 1 | User |
| 2 | Operator |
| 3 | Administrator |

A request below the required level gets `401` (not signed in) or `403` (role too low).

## API endpoints reference

> [!NOTE]
> Earlier releases called the resources `endpoints` and `filters`. Configuration
> files and backups with these keys are still read and converted on load.

### Session and accounts

| Method and path | Level | Body / query | Description |
|---|---|---|---|
| `GET /api/session` | 0 | — | Current user, role, version, `setup` (no users yet), `host_network` |
| `POST /api/setup` | 0 | `{username, password, confirm}` | Create the first administrator (only when no users exist) |
| `POST /api/login` | 0 | `{username, password}` | Sign in, sets the cookie |
| `POST /api/logout` | 0 | — | Sign out |
| `POST /api/password` | 1 | `{current, password, confirm}` | Change own password |
| `GET /api/users` | 3 | — | List users |
| `POST /api/users` | 3 | `{name, role, password, confirm}` | Add a user (`administrator`, `operator`, `user`) |
| `PUT /api/users/{name}` | 3 | `{role, password, confirm}` | Change role and/or password (empty password keeps it) |
| `DELETE /api/users/{name}` | 3 | — | Delete a user |

### Dashboard

| Method and path | Level | Description |
|---|---|---|
| `GET /api/dashboard` | 0* | Counts, totals, router state, outbounds with status and traffic, fallbacks, unreachable routes, warnings |
| `GET /api/history?since=<unix>` | 0* | Throughput and connection count samples newer than `since` (5 s step, up to 1 hour); `hits` of a sample: new matches per route key, `default` and `inbound:<id>` in that step |
| `DELETE /api/refused` | 2 | Clear the unreachable routes list |

\* Level 0 only when *Anonymous users can view the dashboard* is on; otherwise 1.

### Outbounds

| Method and path | Level | Description |
|---|---|---|
| `GET /api/outbounds` | 1 | List with status and traffic (secrets removed for level 1) |
| `POST /api/outbounds` | 2 | Add an outbound |
| `PUT /api/outbounds/{id}` | 2 | Replace an outbound (rename by changing `id`) |
| `DELETE /api/outbounds/{id}` | 2 | Delete |
| `POST /api/outbounds/{id}/move` | 2 | `{delta}` — move by `delta` positions (negative is up), clamped to the list; `0` is an error |
| `POST /api/outbounds/{id}/start` | 2 | Start an outbound |
| `POST /api/outbounds/{id}/stop` | 2 | Stop an outbound; it stays stopped after restarts |
| `POST /api/outbounds/{id}/restart` | 2 | Reconnect; starts a stopped or failed outbound |
| `GET /api/outbounds/{id}/log` | 2 | Connection log (last `log_lines` lines, `verbose_log_lines` when `verbose` is on; kept across restarts) |
| `DELETE /api/outbounds/{id}/log` | 2 | Clears the connection log (memory and file); 404 for an unknown outbound |
| `POST /api/import/amneziawg` | 2 | `{text: "vpn://…"}` → `{config: "<.conf text>"}` |
| `GET /api/interfaces` | 1 | Host network interfaces (for HOST outbounds) |
| `GET /api/targets` | 1 | Route targets: `[{id, kind, enabled, state}]`. `kind` is `builtin`, `outbound` or `fallback`; `state` is the outbound state (`disabled` when it is off), `up` / `down` for a fallback (`up` when one of its outbounds is up, a `DIRECT` member or a `REJECT` member without health check counts as up), `up` for `DIRECT` and `REJECT` |

Outbound object (fields depend on `type`):

```json
{
  "id": "SOCKS5 1",
  "type": "socks5",
  "enabled": true,
  "autostart": true,
  "attempts": 3,
  "reconnect_timeout": 10,
  "recovery": {"enabled": true, "delay": 60, "attempts": 0},
  "statistics": true,
  "verbose": false,
  "socks5": {"server": "proxy.ams.example.net", "port": 1080,
             "username": "alice", "password": "secret",
             "tls": false, "skip_cert_verify": false, "udp": true}
}
```

| `type` | Options object |
|---|---|
| `host` | `host: {mode: "default" \| "interface", interface, gateway}` |
| `socks5` | `socks5: {server, port, username, password, tls, skip_cert_verify, udp}` |
| `http` | `http: {server, port, single, https_server, https_port, ftp_server, ftp_port, username, password, tls, skip_cert_verify}` |
| `hysteria2` | `hysteria2: {server, port, ports, hop_interval, password, obfs: "" \| "salamander", obfs_password, sni, skip_cert_verify, up, down}` |
| `ssh` | `ssh: {server, port, username, password, private_key, private_key_passphrase, host_key}` |
| `openvpn` | `openvpn: {config, username, password, otp_key, otp_mode: "challenge" \| "append", key_password, use_dns, use_routes}` |
| `wireguard` | `wireguard: {config, use_dns}` |
| `amneziawg` | `amneziawg: {config, use_dns, use_routes}` |

Hysteria2: `ports` is optional port hopping (`20000-30000`, `443,20000-30000`; spaces are
dropped), it overrides `port` and its first port is taken when `port` is 0; `hop_interval`
is 5…3600 seconds (0: 30, mihomo's default; dropped without `ports`). `password` is required,
`obfs_password` too with `obfs: "salamander"` (dropped without it). `up` and `down` are
Mbit/s, 0…100000 (0: not set, BBR). Like other passwords, `password` and `obfs_password`
are empty for users below administrator.

SSH: `port` 0 means 22. `username` is required, and `password` or `private_key` (the text of
the key, `-----BEGIN … PRIVATE KEY-----`; a path is refused) or both; the key is parsed with
`private_key_passphrase` (dropped without a key) and a wrong one is an error. `host_key`
holds the pinned server keys one per line (`ssh-ed25519 AAAA…`, a leading host name as in
`ssh-keyscan` output is dropped); empty accepts any key. `password`, `private_key` and
`private_key_passphrase` are empty for users below administrator.

WireGuard: `config` is a WireGuard configuration: `[Interface]` with `PrivateKey` and
`Address`, one or more `[Peer]` with `PublicKey` and `Endpoint`; with two and more peers each
needs `AllowedIPs`. `PresharedKey`, `MTU` (576…65535) and `PersistentKeepalive` (0…65535 or
`off`) are checked too. A configuration with AmneziaWG keys (`Jc`, `S1`, `H1`, `I1`…) is
refused with an error that names them. `use_dns` (default `true`) asks the `DNS =` servers
for the domains routed to the outbound. `config` is empty for users below administrator.
`POST /api/import/amneziawg` converts a `vpn://` key or checks a pasted configuration for
both types.

### Statics

A static site is `{id, enabled, https, hosts, files}`: hosts (`example.com`,
`*.example.com`, `*`; a URL or a port is cut off; a host belongs to one site), `https`
(false: a TLS handshake is refused) and files: `path` (`/…` or `*` for every other path),
`type` (empty: by the extension), `status` (100…599, default 200), `hash` (SHA-256 of the
body, as `POST /api/static/files` returns it) and `size` (taken from the store). A body that
the store does not have is an error: upload it first. The ID shares one namespace with
outbounds and fallbacks: a site is a route target. Saving a site keeps its provided route
(`provided` = the site ID, `DOMAIN-WILDCARD` of the hosts without `*`) at the top of the
routes.

| Method and path | Level | Description |
|---|---|---|
| `GET /api/statics` | 1 | `{statics}`; every site carries `statistics` (`requests`, `errors` — 4xx/5xx answers, `bytes` sent, `refused` — TLS handshakes refused with HTTPS off, `last` — Unix time of the last request; in memory, from zero after a restart) and `route` (its provided route or `null`) |
| `POST /api/statics` | 2 | Add; empty `id` → `Site <N>`, `enabled` defaults to `true` |
| `PUT /api/statics/{id}` | 2 | Replace; `id` may change (routes follow), empty keeps it |
| `DELETE /api/statics/{id}` | 2 | Delete the site and its route |
| `POST /api/statics/{id}/move` | 2 | `{delta}` |
| `DELETE /api/statics/{id}/statistics` | 2 | Reset the counters of the site; 404 for an unknown site |
| `POST /api/static/files` | 2 | Store a file body: the request body as it is (any `Content-Type`, up to 64 MB) → `{hash, size}` |
| `GET /api/static/files/{hash}` | 2 | The stored body (`application/octet-stream`) |
| `GET /api/static/ca` | 1 | The CA certificate of HTTPS of the static sites (PEM, `proximity-static-ca.crt`) |

Tunnels also take `monitoring: {enabled, interval, timeout, retries, target}`. `use_dns`
is `true` when omitted, as in the dialog; an explicit `false` is kept.

Every outbound takes `dns: {servers: [...], exit}` — the DNS servers for the domains
routed to it. A server is `8.8.8.8`, `8.8.8.8:5353`, `udp://`, `tcp://` (address only),
`tls://`, `https://host/path` or `quic://` (address or name), up to 8. `exit` is `""`
(through this outbound), `"@host"` (directly), `"@router"` (the routes decide) or the ID
of another outbound or fallback. A view of `GET /api/outbounds` has `resolvers`: the
servers in effect as the router gets them, for example `["tcp://8.8.8.8#SOCKS5 1"]`.

Common fields of outbounds and inbounds: `autostart` (default `true` when omitted) — start
when the router starts; `attempts` (1…100, default 3) — failed attempts in a row before
the state becomes `failed`; `reconnect_timeout` (1…3600 s, default 10) — pause between
attempts; `recovery: {enabled, delay, attempts}` (default `{true, 60, 0}` when omitted) —
after the attempts are exhausted wait `delay` seconds (1…86400) and start a new series,
at most `attempts` series in a row (0…1000, 0 — unlimited). While a tunnel or an inbound
is being restored its state is `reconnecting` and the message starts with `recovery
attempt N`; with `enabled: false`, after the last series or after an error that needs a
user action (also `authentication failed`) it is `failed` and waits for **Start** /
**Restart**. A failed HOST or proxy
outbound stays `failed` and is checked again every `delay` seconds.
Configurations before version 7 move `host.attempts` / `host.reconnect_timeout` and
`monitoring.reconnect_attempts + 1` / `monitoring.reconnect_delay` here.

Services are all outbounds and inbounds. Their state (`running`, `stopped` or `failed`) is
saved to `services.json` in the settings folder, and their logs to `logs/`. When the router
starts (with the container or by **Start**), a service is started only if `autostart` is
on and it was running before; a stopped or failed service keeps its state and message.
A failed service is started again when its settings change. Status `stopped` means
stopped by a user, by the router stop, or not started because `autostart` is off (see
`message`).

### Inbounds

| Method and path | Level | Description |
|---|---|---|
| `GET /api/inbounds` | 1 | `{inbounds, ports: [7800, 7898]}`; every inbound carries `status` (`state`, `message`, `device`, `address`, `clients`), `traffic` and `outdated` (old defaults of an OpenVPN inbound: `network` for `10.77.<N>.0/24`, `mtu` for 1500). Level 1 gets passwords and private keys removed (`redacted: true`) |
| `POST /api/inbounds` | 2 | Add (see below); empty `id` → `SOCKS5 <N>` / `OpenVPN <N>`, `port: 0` → the first free port. Returns the stored inbound with generated keys |
| `PUT /api/inbounds/{id}` | 2 | Replace; `type` cannot change, `id` may |
| `DELETE /api/inbounds/{id}` | 2 | Delete |
| `POST /api/inbounds/{id}/move` | 2 | `{delta}` |
| `POST /api/inbounds/{id}/start` | 2 | Start the listener or the VPN server |
| `POST /api/inbounds/{id}/stop` | 2 | Stop it; it stays stopped after restarts |
| `POST /api/inbounds/{id}/restart` | 2 | Restart; starts a stopped or failed inbound |
| `GET /api/inbounds/{id}/log` | 2 | `{lines}` — last `log_lines` log lines (`verbose_log_lines` when `verbose` is on), kept across restarts |
| `DELETE /api/inbounds/{id}/log` | 2 | Clears the inbound log (memory and file); 404 for an unknown inbound |
| `GET /api/inbounds/{id}/config?user=&embed=&host=` | 2 | OpenVPN client configuration → `{config, file}`; `file` is `<ID>-<username>.conf`. Empty `user` = anonymous, `embed=true` writes the credentials into the file, `host` is used when the inbound has no public address |
| `POST /api/inbounds/generate` | 2 | `{kind, ca_certificate, ca_key}` → new key material. `kind`: `all`, `pki` (CA + server + client), `server`, `client` (both signed by the given CA), `tls_crypt`, `otp_key`, `tls` (self-signed certificate for SOCKS5) |

Inbound object: `{id, type, enabled, autostart, attempts, reconnect_timeout, recovery,
statistics, verbose, port, outbound, anonymous,
users: [{enabled, name, password}]}` plus one block by `type`. `outbound` is `@router`
(routes decide), `@host` (host network connection) or an outbound ID.

| Type | Block |
|---|---|
| `socks5` | `socks5: {listen, udp, tls, certificate, key}` |
| `openvpn` | `openvpn: {server, public_port, listen, protocol: "udp" \| "tcp", network, redirect_gateway, routes: [...], dns: [...], client_to_client, max_clients, keepalive_interval, keepalive_timeout, renegotiation, mtu, ciphers, digest, tls_version, verbosity, otp, otp_key, ca_certificate, ca_key, certificate, key, client_certificate, client_key, tls_crypt}` |

Empty key and certificate fields are generated on save.

### Fallbacks

| Method and path | Level | Description |
|---|---|---|
| `GET /api/fallbacks` | 1 | List |
| `POST /api/fallbacks` | 2 | `{id, enabled, outbounds: [...], health_check, url, interval}`; `outbounds` holds outbound IDs and the built-in `DIRECT` and `REJECT` |
| `PUT /api/fallbacks/{id}` | 2 | Replace |
| `DELETE /api/fallbacks/{id}` | 2 | Delete |
| `POST /api/fallbacks/{id}/move` | 2 | `{delta}` |

### Routes

| Method and path | Level | Description |
|---|---|---|
| `GET /api/routes` | 1 | `{routes, directives, default_target, warnings, failure, hits, shadowed}`; `hits` maps a route key, `default` (everything else) or `inbound:<id>` to `{count, last}` (total matches, Unix time of the last one); `shadowed` maps the key of a route that can never be hit (every rule of it is a rule of an earlier route, which mihomo matches first) to the key of that earlier route |
| `DELETE /api/routes/hits` | 2 | Reset the hit counters and their history |
| `POST /api/routes` | 2 | `{id, directive, target, params: [...], enabled}` |
| `POST /api/routes/preview` | 1 | Same body → `{params, lines}` (normalized parameters and mihomo rules) or an error with the line number |
| `PUT /api/routes/default` | 2 | `{target}` — target for everything else |
| `PUT /api/routes/{key}` | 2 | Replace (routes are addressed by their internal `key`). A *provided* route (`provided` holds the ID of its VPN outbound or static site) takes only `enabled` and ignores the other fields: `false` sets `off` (the route stays off whatever the connection does), `true` clears it and the route follows the state of the connection again. It exists while `use_routes` of the outbound is on |
| `DELETE /api/routes/{key}` | 2 | Delete |
| `POST /api/routes/{key}/move` | 2 | `{delta}` |
| `GET /api/router/config` | 2 | `{config}` — current mihomo configuration |
| `POST /api/router/start` | 2 | Start the router (mihomo, inbounds, host traffic capture) |
| `POST /api/router/stop` | 2 | Stop the router |
| `POST /api/router/restart` | 2 | Restart the mihomo process; starts a stopped router |

Router actions wait until the change is applied (up to 30 s) and return
`{router, failure, completed}`: `router` is the router state from the dashboard,
`failure` is the error of the last configuration apply, `completed` is `false` when the
wait timed out. The requested state is saved to `router.json` in the settings folder.
The dashboard `router` object has `running` and `stopped` (stopped on request, not by a
failure).

### Tools

Level 2. Both answer `409 router is not running` while the router is stopped. `host`
accepts a name, an address, `host:port` or a URL; `port` overrides it (default 443).

| Method and path | Level | Description |
|---|---|---|
| `POST /api/tools/lookup` | 2 | `{host, port}` → `{host, port, route, addresses, problem, outbounds}`. `route`: `{rule, key, name, target, chain, latency, proxied, error}` of a real connection through the proxy port (through a SOCKS5 or HTTP exit ports 80 and 443 get an HTTP `HEAD` request or a TLS handshake and `latency` runs until the target answers; on other ports `proxied` is true: the proxy accepted and kept the connection 5 s; `key` is the route key or `default`); `addresses` / `problem`: the answer of the router DNS; `outbounds`: `DIRECT` and every active outbound with `resolvers` (`{server, addresses, latency, error}` per DNS server, asked through the outbound; a plain server and `quic://` go over UDP) and `connect` (`{latency, proxied, error}`); for port 443 also `quic` (`{latency, error}` of a QUIC handshake with the target, over UDP through the outbound), otherwise `null`. Times in milliseconds |
| `POST /api/tools/timing` | 2 | `{url, count}` (`http` or `https`, no scheme is `https`; count 1–10, default 3) → `{url, host, count, addresses, dns, problem, route, outbounds}`. `addresses`, `dns`, `problem`: the answer of the router DNS and its time; `route`: `{rule, key, name, target, chain, runs}` of requests through the proxy port; `outbounds`: `DIRECT` and every active outbound with `{id, type, state, runs, error}`. A run is `{connect, dialed, tls, wait, transfer, total, status, size, untrusted, error}`: `connect` ends when the router has its connection to the target (`dialed` false: not reported, counted in the next stage), `wait` ends with the first byte of the answer; `untrusted` is empty or says why the certificate of the server does not pass the check of the container (the run is measured all the same). Times in milliseconds |
| `POST /api/tools/ping` | 2 | `{host, count, port}` (count 1–20, default 5) → `{host, address, port, count, system, blocked, capture, fake, outbounds}`; every outbound has `method` (`icmp` or `tcp` for proxies), `path` (`{mark, device, proxy}`), `sent`, `replies` (`{sequence, time}`) and `error`. `system` is the outbound that carries a client's ping to the address while the host is captured, `blocked` when nobody answers it, `fake` when `host` is a name and the host is captured: a client gets fake-IP for it, and mihomo answers that ping itself |

### Settings and backup

| Method and path | Level | Description |
|---|---|---|
| `GET /api/settings` | 1 | Settings |
| `PUT /api/settings` | 3 | Replace settings |
| `GET /api/time` | 1 | Time synchronization state (see below) |
| `POST /api/time/check` | 2 | Check the time now → the new state |
| `GET /api/log` | 2 | The system log: the log of the server and of mihomo since the start, the last 10000 lines → `{lines: ["2006-01-02 15:04:05 message"]}` |
| `DELETE /api/log` | 2 | Clear the system log (the output of the container stays) |
| `GET /api/report` | 2 | The diagnostic report as a ZIP file (`Content-Type: application/zip`, `Content-Disposition: attachment; filename="proximity-report-<date>-<time>.zip"`): `summary.txt`, `status.json`, `checks.txt`, `config.json` and `router.json` with secrets replaced by `<redacted>`, `network.txt`, `host-files.txt`, `storage.txt`, `logs/system.log`, `logs/outbound-<id>.log`, `logs/inbound-<id>.log` |
| `GET /api/problems` | 1 | Problems found in the settings file at start: `{time, backup, items: [{kind, id, reason, kept}]}`. `kind` is `file`, `settings`, `user`, `outbound`, `fallback`, `route` or `inbound`; `kept: false` — the element was dropped, `kept: true` — a route or an inbound that stays but points to a dropped element; `backup` is the name of the copy of the damaged file in the settings folder. Empty `items` — no problems |
| `DELETE /api/problems` | 3 | Dismiss the report (the copy of the file stays) |
| `GET /api/backup` | 2 | Export the configuration (without users); `files` holds the bodies of the static sites (`{hash: base64}`) |
| `POST /api/backup` | 2 | Import (up to 512 MB); an Operator's import keeps the current settings; a body of `files` whose hash does not match is an error |
| `DELETE /api/configuration` | 3 | Clear the configuration: everything except users and the session secret returns to the defaults; traffic counters, unreachable routes, route hits and chart samples are reset, the problem report is removed → `{ok: true}` |

Settings object:

```json
{
  "mixed_port": 7899, "bind_address": "*", "default_target": "DIRECT",
  "log_level": "warning", "ipv6": false, "anonymous_dashboard": true,
  "connectivity_checks": true, "probe_target": "1.1.1.1:443",
  "check_interval": 30, "capture": true, "ping_filter": true,
  "unreachable_limit": 100, "unreachable_lifetime": 86400, "autostart": true,
  "log_lines": 300, "verbose_log_lines": 3000, "clear_log_on_restart": true,
  "time_manual": false,
  "time_servers": ["time.cloudflare.com", "time.google.com", "pool.ntp.org"],
  "time_tolerance": 1, "time_interval": 3600, "time_wait": 60, "time_check_off": false,
  "dns": {"servers": [], "exit": "@host"}
}
```

`dns` — the default DNS servers (the same forms as for an outbound; empty — the resolver
of the system) and their exit: `"@host"`, `"@router"` or the ID of an outbound or fallback.
A request without `dns` resets it. Configurations and backups older than version 10 get
the empty value.

`autostart` — start the router when the container starts, but only if it was running
when the container stopped. When it is `false`, the router always stays stopped after a
restart. Configurations and backups older than version 5 get `true`.

`unreachable_limit` (1…10000) and `unreachable_lifetime` (seconds, 60…31536000) bound the
*Unreachable routes* list; omitted or zero values mean the defaults.

`log_lines` and `verbose_log_lines` (10…100000) — lines kept in the log of an outbound or
inbound with `verbose` off and on; omitted or zero values mean 300 and 3000.

`clear_log_on_restart` (default `true`) — `start` and `restart` of an outbound or inbound
empty its log before the new start; a `start` of a running service changes nothing.
Configurations and backups older than version 11 get `true`.

`time_manual` — `false` (default): NTP servers, tolerance and interval are the defaults
shown above; `true`: `time_servers` (1…10 `host` or `host:port`), `time_tolerance`
(seconds, 1…600) and `time_interval` (seconds, 60…86400) are used. `time_wait` (seconds,
5…600) is always used: how long an OpenVPN client or server waits for synchronized time
before it fails. Omitted or zero values mean the defaults. `time_check_off` (default
`false`) turns the time check off: no NTP requests, the host clock is used as it is and
OpenVPN does not wait (state `disabled`).

Time state:

```json
{
  "state": "corrected", "offset": -150000, "applied": -150000, "server": "time.google.com",
  "host_synchronized": false, "checked": 1794958709, "servers": 3, "answered": 3,
  "message": "host clock is -2m30s off 'time.google.com', Proximity uses its own time"
}
```

`state`: `checking`, `host` (the host clock is used), `corrected` (Proximity's own time is
used), `unsynchronized`, `disabled` (the check is off, the host clock is used). When no
server answers, `message` ends with the error of the first server in the list. `offset` is the measured difference to the NTP servers and
`applied` the offset Proximity uses, both in milliseconds; `host_synchronized` is the
synchronization flag of the host kernel.

## Examples

```bash
P=http://localhost:8899
H='X-Requested-With: cli'

# sign in and keep the cookie
curl -s -c jar -H "$H" -d '{"username":"admin","password":"…"}' $P/api/login

# list outbounds with their state
curl -s -b jar $P/api/outbounds | jq -r '.outbounds[] | "\(.id)\t\(.status.state)"'

# add a SOCKS5 outbound
curl -s -b jar -H "$H" -X POST $P/api/outbounds -d '{
  "id": "SOCKS5 3", "type": "socks5", "enabled": true, "statistics": true,
  "socks5": {"server": "10.0.0.5", "port": 1080, "udp": true}}'

# check how a route will be normalized
curl -s -b jar -H "$H" $P/api/routes/preview -d '{
  "directive": "IP-CIDR", "target": "DIRECT", "params": ["1.2.3.4:443", "2001:db8::1"]}'
# {"lines":["AND,((IP-CIDR,1.2.3.4/32),(DST-PORT,443)),DIRECT","IP-CIDR6,2001:db8::1/128,DIRECT"],
#  "params":["1.2.3.4/32:443","2001:db8::1/128"]}

# add an OpenVPN inbound for two users and save bob's client configuration
curl -s -b jar -H "$H" -X POST $P/api/inbounds -d '{
  "type": "openvpn", "enabled": true, "statistics": true, "outbound": "@router",
  "users": [{"enabled": true, "name": "bob", "password": "builder"},
            {"enabled": true, "name": "eve", "password": "listener"}],
  "openvpn": {"server": "vpn.example.com", "redirect_gateway": true}}'
curl -s -b jar "$P/api/inbounds/OpenVPN%201/config?user=bob" | jq -r .config > "OpenVPN 1-bob.conf"

# nightly backup
curl -s -b jar $P/api/backup > proximity-$(date +%F).json
```
