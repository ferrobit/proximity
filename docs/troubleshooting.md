# Troubleshooting

Start with five places in the UI — they answer most questions:

1. **Dashboard → Connection map**: red items are down or failed, gray ones are disabled or
   stopped. Hover over a route to see which outbound it really reaches (through a fallback,
   too) and whether traffic flows there.
2. **Outbounds → 📄 Connection log** of the outbound in question.
3. **Dashboard → Unreachable routes**: destination, reason, the outbound used and the rule
   that matched.
4. **Routes → Router configuration**: the rules exactly as mihomo received them.
5. **Tools → Address check**: a real connection to a name or address through the router —
   the route and rule that take it, the outbound it leaves through, and what every
   outbound gets for it (its DNS answers and a TCP connection). **Tools → Ping** does the
   same for ping. See the [user guide](user-guide.md#tools).

And the container log: **Settings → Miscellaneous → [Diagnostics] → System log** in the
browser (Operator or Administrator), or on the host:

```bash
scripts/proximity.sh logs -f --tail 200
```

To ask for help, press **Settings → Miscellaneous → [Diagnostics] → Create report** and send
the ZIP file: it holds the state, the logs, the configuration without passwords and keys, the
DNS checks and the network setup of the host ([what is inside](user-guide.md#miscellaneous)).

---

## The web UI does not open

- `scripts/proximity.sh ps` — is the container `running (healthy)`?
- Port 8899 may be taken by another program: `ss -ltnp | grep 8899`.
- In host mode the UI listens on `PROXIMITY_UI_BIND:8899` (default `0.0.0.0`); in bridge
  mode the port is published by Docker. Check that a firewall does not block it.

## I forgot the administrator password

There is no reset button by design. Stop the container, remove the users from the settings
file and start again — the **Create Administrator Account** dialog will appear:

```bash
scripts/proximity.sh down
cp ~/.config/proximity/proximity.json ~/proximity.json.bak
jq '.users = []' ~/proximity.json.bak > ~/.config/proximity/proximity.json
scripts/proximity.sh up -d
```

Alternatively set `PROXIMITY_ADMIN_USER` / `PROXIMITY_ADMIN_PASSWORD` before starting —
they are used only when there are no users.

## Start over with a clean configuration

As Administrator: **Settings → Service → [Backup and Restore] → Clear configuration**. It
keeps the user accounts and resets everything else at once, while Proximity runs.

To delete the settings folder as well (users included), stop the container first: a
running Proximity keeps the configuration in memory and writes `proximity.json`,
`state.json`, `services.json`, `router.json` and the logs back on the next change or at
shutdown. The files belong to root, so delete them with `sudo`; `proximity.env` keeps the
start variables of `scripts/proximity.sh`:

```bash
scripts/proximity.sh down
sudo find ~/.config/proximity -mindepth 1 ! -name proximity.env -delete
scripts/proximity.sh up -d
```

Do not delete and create the folder again while the container runs: the container keeps
writing into the deleted folder until it is recreated.

## An outbound is `failed`

| Message in the log / status | What to do |
|---|---|
| `authentication failed` (OpenVPN) | Check user name and password. Without an OTP key Proximity does not retry, to avoid locking the account; with a key it uses the *Connection attempts* once. *Restore lost connections* never repeats a rejected login |
| `OTP key is required by server` | Fill in *OTP key* (base32 secret) and choose *OTP code usage*: answer the `CHALLENGE` prompt or append the code to the password |
| `… is required by server` | The server asked for something not configured (user name, password, private key password). The outbound fails at once and is not retried |
| `invalid private key password` (OpenVPN) | The client key in the configuration is encrypted and *Private key password* does not open it |
| `server certificate is rejected: …` (OpenVPN) | The certificate of the server does not pass the check against `<ca>` of the configuration (wrong or old CA, expired certificate, another server name); the text is the reason printed by OpenVPN. Not retried |
| `tunnel address '…' overlaps network '…' of inbound device 'proximity_i<N>'` (OpenVPN) | The VPN server gave an address from the *VPN network* of one of your OpenVPN inbounds, so the kernel drops the tunnel packets. Typical for two Proximity instances connected to each other when their inbounds still have the old default `10.77.<N>.0/24` (a new inbound gets `10.<X>.<N>.0/24` with its own `<X>` per installation). Change *VPN network* of the inbound on one side. An outbound connected to an inbound of the same instance always fails this way |
| `device 'proximity_a<N>' is not ready` (AmneziaWG) | `amneziawg-go` did not create its interface and control socket within 10 s; see the log for its own error |
| `connection timed out` (OpenVPN) | The server is not reachable or the configuration is wrong; OpenVPN did not finish within 60 s |
| `monitoring failed after N attempts: failed to ping gateway …` | The tunnel is up but the gateway does not answer ping. Some servers block ICMP — disable *Enable monitoring* for this outbound |
| `WireGuard configuration has AmneziaWG keys (…)` | The configuration is for AmneziaWG (it has `Jc`, `S1`, `H1`…): add it as an **AmneziaWG** outbound |
| `failed to run 'awg setconf …'` (AmneziaWG) | Check the configuration: keys and the Amnezia parameters (`Jc`, `S1`, `H1`…) must match the server |
| HOST outbound `failed` | *Probe target* (Settings, default `1.1.1.1:443`) is not reachable through this uplink. Change it to a host your network allows |

With *Restore lost connections* (the **Monitoring** tab, on by default) a tunnel that
lost its server stays `reconnecting` with the message `recovery attempt N: …` and comes
back by itself; a `failed` HOST outbound keeps being checked and returns to `good`. A
tunnel is `failed` when recovery is off, when *Recovery attempts* are used up (the log
says `recovery is stopped after N attempts`) or when the error needs your action. It then
waits for **Start**, **Restart** or a configuration change — also after a container
restart; its log keeps the lines of the failed attempt.

## Which outbound does a name need?

**Tools → Address check** with the name (or `name:port`): the table shows every outbound
side by side. An outbound whose DNS servers know the name (no *name does not exist*) and
whose TCP connection succeeds is the one to route it to; an orange address means the
outbound gets another answer than the router. For an address, **Tools → Ping** shows
through which outbounds it answers and how fast.

## Traffic goes through the wrong outbound

1. **Tools → Address check** shows the route, the rule and the chain of the connection
   right away. For past connections look at **Dashboard → Unreachable routes** or the
   router log: the *Matched rule* column shows which rule caught the connection.
2. Routes are checked **top to bottom**; a broader route above wins. The warning at the
   top of the Routes page lists rules that can never match.
3. `DOMAIN-KEYWORD` matches substrings: `ads` also matches `downloads.example.org`.
4. A disabled outbound or fallback makes its routes inactive (*Some routes are not
   active*). A disabled default target falls back to `DIRECT`.
5. In transparent mode a connection made by IP address matches DOMAIN rules only if the
   domain can be sniffed (TLS SNI, HTTP Host, QUIC). Otherwise use `IP-CIDR` rules.

## Intranet names do not resolve

- On the VPN outbound enable **Use DNS servers pushed by VPN** (OpenVPN) or **Use DNS
  servers from configuration** (AmneziaWG). The route's domains are then resolved through
  the tunnel.
- In bridge mode programs must send the *name* to the proxy, not an IP they resolved
  themselves: use `socks5h://` in curl, "proxy DNS when using SOCKS" in Firefox, or the
  HTTP proxy.
- A VPN that gives no DNS servers: write the address of the DNS server of the intranet on
  the **DNS** tab of the outbound.

## The DNS queries leave past the route

- Look at **Dashboard → Router configuration**, `dns.nameserver-policy`: which servers a
  domain gets, and through which exit (`server#exit`). The outbounds table shows the
  servers of an outbound as `DNS …`.
- Every domain route (`DOMAIN`, `DOMAIN-SUFFIX`, `DOMAIN-KEYWORD`, `DOMAIN-WILDCARD`,
  `DOMAIN-REGEX`, `GEOSITE`) binds its names to the DNS servers of its outbound; IP and
  port routes do not. An outbound without servers on its **DNS** tab uses the default
  servers of **Settings → Router → DNS**. The whole rule: [DNS](dns.md).
- A warning *DNS server … is skipped: … does not carry UDP*: the outbound is a SOCKS5
  proxy without UDP or an HTTP proxy. Use `tcp://`, `tls://` or `https://`, or choose
  another exit in *Send the queries through*.
- An HTTP proxy often opens only port 443: plain DNS over TCP (port 53) is refused, use
  `https://…`.

## Nothing resolves while the host is captured (Linux)

Every name fails, addresses work, **Tools** shows `198.18.…` as the answer of the router or
`connect: network is unreachable`, a VPN does not come back (`has only placeholder (fake-IP)
addresses`), and a restart of the container helps for a while.

- Versions before the fix asked the local resolver of the host (systemd-resolved,
  `127.0.0.53`), which forwards the query back into Proximity: see
  [The resolver of the host](dns.md#the-resolver-of-the-host). Update, and recreate the
  container with the current `docker-compose.yml` (it mounts `/run/systemd/resolve`):
  `scripts/proximity.sh up -d --build`.
- The DNS servers of the host changed after the container started (another Wi-Fi, a VPN
  of the host, a wake-up, the network came up after Docker), and the container still asks
  the old ones: Docker copies `/etc/resolv.conf` of the host only at the start. Proximity
  reads the live list of NetworkManager and systemd-resolved from the folders that
  `docker-compose.yml` mounts; recreate the container after an update so that the mounts
  are there (`scripts/proximity.sh up -d --build`). Without NetworkManager and
  systemd-resolved: `docker restart proximity` after the network of the host changes.
- The container log says `DNS servers of the host: … (from <file>)`: `from /etc/resolv.conf`
  is the copy made when the container started, the folders `/run/NetworkManager` and
  `/run/systemd/resolve` follow the host. `none` or the Dashboard warning
  *DNS servers of the host are not found* means `1.1.1.1` and `8.8.8.8` answer. Fill in the
  default servers in **Settings → Router → DNS** (exit *Host*) to choose them yourself; the
  same is the workaround for an old version.
- The Dashboard warns *DNS servers of the host do not answer (…)*: the servers that the
  container found are gone or do not let it in. Check the list in the container and on the
  host, then restart the container:
  `docker exec proximity cat /etc/resolv.conf; cat /etc/resolv.conf; docker restart proximity`.
  The log line `DNS servers of the host do not answer …` gives the reason for each server.

## An outbound cannot resolve its server (`failed to resolve …`)

- The name of a proxy server, of an OpenVPN `remote` or of a WireGuard or AmneziaWG `Endpoint` is
  resolved by the router, through the DNS servers of the route that takes its domain. When
  that outbound is down, the name is not resolved: route the name elsewhere (a `DOMAIN`
  route to `DIRECT` above) or write the address.
- `name '…' has only placeholder (fake-IP) addresses (198.18.…)`: the DNS server answered
  with a placeholder address, typically the resolver `198.18.0.2` of another Proximity
  behind a tunnel to its OpenVPN inbound. Ask a server of your own through the tunnel (the
  **DNS** tab of the outbound), or fill in real **DNS servers** in that inbound; see
  [OpenVPN inbounds and DNS](dns.md#openvpn-inbounds-and-dns).

## A DNS server given by name does not answer

- `https://dns.corp.example/dns-query` on the **DNS** tab: the name of the server is
  resolved through the servers of the same outbound given by address (pushed by the VPN,
  or written by address). Without one the default servers resolve it and may not know it:
  add the address of a server of the VPN to the tab, or write the server by address.
- The container log shows `DNS server name '…' is resolved to …` or
  `… is not resolved: …`; **Routes → Router configuration** shows the result in `hosts`.
- **Tools → Address check** asks every server separately and shows its error (TLS,
  certificate, *name does not exist*).

## A route never matches (Hits stay at 0)

- The **Hits** column of the Routes page counts the connections that the route matched
  since the counters were reset. A route stuck at 0 while you use the site is covered by a
  route above it (see the warnings), or the connection goes past Proximity (a program
  with its own proxy, a connection by IP in transparent mode that cannot be sniffed for
  DOMAIN routes).
- **Tools → Address check** names the route that takes the address now.

## Transparent mode is not active (Linux)

The header shows **transparent** when capture is working. If it does not:

- you are using the bridge compose file (`PROXIMITY_NETWORK=bridge`), or
- **Settings → Route all outgoing connections of the host through Proximity** is off, or
- the TUN device could not be created — check `/dev/net/tun` and `NET_ADMIN`.

On the host:

```bash
ip rule show | grep -E '^51[5-7]0'     # capture rules 5150–5170
ip route show table 51000              # default dev proximity_tun
ip link show proximity_tun
```

## Ping of the host does not answer (Linux)

With capture on, ping cannot pass a proxy. **Settings → Keep ping of the host on its
routes** (on by default) lets a ping out directly only to addresses whose route or the
default target is **DIRECT** or a **HOST** outbound, sends it through the tunnel for an
OpenVPN or AmneziaWG outbound (the tunnel must be up), and other addresses (proxies,
fallbacks, REJECT) do not answer. Check such an address with TCP (`curl`) instead, or
switch the option off: then every ping leaves directly, past the routes. A GEOIP route is
checked by the networks of its country (an `ipset`); ping of a GEOIP route to a tunnel
gets the mark of the tunnel table in `mangle`. A route that cannot be checked by address (IP-ASN, a source or a process, or GEOIP
when the GeoIP database or `ipset` is missing) with a target that is not direct stops ping
to every address that no earlier route allows.

```bash
sudo iptables -S PROXIMITY-PING           # RETURN: ping may go out directly, DROP: it may not
sudo ipset list -t | grep -A6 proximity-ping   # networks of the GEOIP routes
sudo iptables -t mangle -L PROXIMITY-PING-MARK -v -n   # GEOIP ping into tunnels
ip rule show | grep -E '^516[56]'         # ping into tunnels: lookup <table of the outbound>
sudo iptables -t nat -S POSTROUTING | grep 198.18   # source of ping into tunnels
```

## No internet on the host after a crash

When the container stops normally, Proximity removes its rules. If the process was killed,
the TUN device disappears and traffic returns to the normal path automatically. If you
still need to clean up by hand:

```bash
for p in 5150 5155 5160 5170; do while sudo ip rule del priority $p 2>/dev/null; do :; done; done
sudo ip route flush table 51000
```

## An inbound is `failed`

Hover the state or open the inbound log (📄).

| Message | What to do |
|---|---|
| `outbound '…' is disabled` / `does not exist` | Enable the outbound or select another one in the inbound. Proximity does not fall back to another exit on its own |
| `anonymous connections are not allowed and enabled users do not exist` | Add an enabled user or allow anonymous connections |
| `router does not listen on port (…)` | SOCKS5: the port is taken by another program on the host (host mode), or the router is not running — see the header badge |
| `Options error: …` | OpenVPN rejected the configuration; the text names the directive |
| `failed to enable IP forwarding` | Host mode: run `sudo sysctl -w net.ipv4.ip_forward=1` (Docker normally sets it) |

## An OpenVPN client connects but nothing opens

1. The inbound log must contain `client traffic is attached to router device
   'proximity_tun'`. If not, the router is not running.
2. Host mode: forwarded packets must pass the host firewall. Proximity inserts
   `FORWARD -i/-o proximity_i<N> -j ACCEPT` with the tool from `PROXIMITY_IPTABLES`; the
   log line `forwarding rules are not installed` shows a failure. Hosts with the legacy
   backend need `PROXIMITY_IPTABLES=iptables-legacy`; firewalld and ufw may need their own
   rule that allows forwarding from `proximity_i+`.
3. The client must reach the *Public address* and port (UDP by default) from outside:
   check port forwarding on your router for 7800–7898.
4. IPv6 is not tunnelled: a dual-stack client keeps using its own IPv6 route.
5. `ping` from a client to another host answers *Packet filtered*: the router carries
   only TCP and UDP, a ping could not follow the routes, so the server rejects it. Check
   with TCP (`curl`) instead; `ping` of the server's tunnel address works, and so does
   any `ping` when the inbound's *Outbound* is **Host**.

## An OpenVPN client gets `AUTH_FAILED`

The inbound log shows the reason printed by the check: `unexpected user`, `invalid
password`, `invalid one-time code` (the clocks of the server and the phone must agree
within 30 seconds), `anonymous connections are not allowed`. Export the configuration
again after regenerating keys or the TOTP key.

`one-time code of user '…' is already used`: a code works once; another user or another
address must use the next code (wait up to 30 seconds). A Proximity outbound waits by
itself: its log says `waiting … for a new one-time code`.

## An OpenVPN client stopped connecting after *Regenerate*

The inbound accepts only its current client certificate. The inbound log shows
`client certificate is rejected: it is not the current client certificate of this
inbound`; the client waits and reports a TLS handshake timeout. Export the client
configuration again and give it to the client.

## "Proximity started with a damaged configuration"

`proximity.json` had blocks that could not be read or checked (edited by hand, damaged
disk, a file of another version). Proximity dropped only those blocks and started with
the rest; the message and the container log (`configuration problem: …`) list them with
the reasons. The file as it was is kept beside it as `proximity.invalid-<time>.json`:
take the lost blocks from there, fix them and add them again in the UI (a route or an
inbound that pointed to a dropped outbound works again when the outbound is back under
the same ID). A file that is not JSON at all gives an empty configuration and the
first-run dialog. Close the message as Administrator when you are done.

## Inbound traffic counters stay at zero

SOCKS5 counters need `iptables` inside the container (included in the image) and the
`NET_ADMIN` capability. Counters include IP and TCP headers. OpenVPN counters are read from
the server device and need no extra tools.

## "Router configuration is not applied"

mihomo rejected the generated configuration (`mihomo -t` failed). The message shows the
reason. Typical causes: an unknown GEOSITE category, a regular expression mihomo does not
accept, a missing GeoIP database file. Fix or disable the route; the previous working
configuration stays active meanwhile.

## The log file lags behind the log window

Log lines are written to `logs/*.log` once a second (at once when 256 lines wait, and on
shutdown), so a file read from the disk may miss the last second; the log window of the
UI is always current. **Clear** empties both.

## The charts have a gap after a restart

By design: the chart history (1 hour, 5-second samples of throughput and route hits) is
saved to `state.json` at most once a minute, so up to the last minute before a stop is
missing and the time Proximity was down is a gap. Totals in the *Traffic* column are saved
every 30 seconds and survive restarts.

## Replies from a tunnel are dropped (`rp_filter`)

Proximity adds a rule by tunnel source address, so strict reverse path filtering
(`rp_filter=1`) works. The DNS rule of transparent capture has a source for the same
reason: the answers of DNS servers to the router pass the filter. The bridge compose file additionally sets `rp_filter=2` and
`src_valid_mark=1` inside the container. If you run a custom setup, apply the same sysctls.

## Time is not synchronized after a boot

*Settings → Time synchronization* shows the reason after the colon, the system log has
every change (`time: …`).
- `failed to resolve NTP server …`: neither the DNS servers of the host nor the router
  answer. Check the files of the DNS servers of the host (`DNS servers of the host: …` in the
  log) or put IP addresses of NTP servers into the settings (*Synchronize automatically*
  off).
- `failed to read response of NTP server …`: UDP port 123 is blocked.
- `host clock is set … forward, checking again`: the NTP daemon of the host stepped the
  clock; Proximity follows by itself.
- When the host clock is surely right and nothing helps, turn *Check the time* off.

## Reporting a problem

Please include:

- OS, Docker version, compose file used (host or bridge);
- `scripts/proximity.sh logs --tail 300`;
- the connection log of the affected outbound (passwords are not printed there, but
  check before posting);
- **Routes → Router configuration** saved with *Hide passwords* on.
