// Checks of the stand "latency-paths": times of HTTP requests through the inbounds, routes and
// outbounds of Proximity against the same request without Proximity.
import { spawnSync } from 'node:child_process'
import { writeFileSync } from 'node:fs'
import path from 'node:path'
import { fileURLToPath } from 'node:url'
import { check, docker, finish, signIn, stateOf, waitFor } from '../lib.mjs'

const [main, exit, plain, udp, tcp] = process.argv.slice(2)
const stands = path.dirname(path.dirname(fileURLToPath(import.meta.url)))
const samples = Number(process.env.PATHS_SAMPLES || 20)
const limit = Number(process.env.PATHS_LIMIT || 50)
const image = process.env.STAND_NODE_IMAGE || 'node:22-alpine'
const targets = [['DIRECT', '1.1.1.1'], ['SOCKS5 out', '1.1.1.2'], ['OpenVPN out', '1.1.1.3']]
const user = { enabled: true, name: 'alice', password: 'wonderland' }

const addressOf = (container) => docker('inspect', '-f', '{{range .NetworkSettings.Networks}}{{.IPAddress}}{{end}}', container).trim()

function put(container, file, text) {
  spawnSync('docker', ['exec', '-i', container, 'sh', '-c', `cat > ${file}`], { input: text })
  return file
}

function measure(box, paths) {
  const output = docker('run', '--rm', '--network', `container:${box}`, '-v', `${stands}:/stands:ro`, image,
    'node', '/stands/latency-paths/measure.mjs', JSON.stringify(paths), String(samples))
  try {
    return JSON.parse(output.trim().split('\n').pop())
  } catch {
    throw new Error(`measurement in ${box} failed: ${output.trim()}`)
  }
}

function percentile(values, share) {
  const sorted = [...values].sort((first, second) => first - second)
  return sorted.length ? sorted[Math.min(sorted.length - 1, Math.floor(share * sorted.length))] : NaN
}

function inbound(id, type, port, block) {
  return { id, type, enabled: true, autostart: true, statistics: true, port, outbound: '@router',
    anonymous: type === 'socks5', users: type === 'socks5' ? [] : [user], [type]: block }
}

async function run() {
  const near = await signIn(main)
  const far = await signIn(exit)
  for (const side of [near, far]) {
    const settings = await side.call('GET', '/api/settings')
    await side.call('PUT', '/api/settings', { ...settings, probe_target: '1.1.1.1:80' })
  }
  await far.call('POST', '/api/inbounds', { ...inbound('Exit', 'socks5', 7800, { listen: '0.0.0.0', udp: true }), outbound: '@host' })
  await far.call('POST', '/api/inbounds', { ...inbound('VPN', 'openvpn', 7801, { server: addressOf(exit), protocol: 'udp', otp: false }), outbound: '@host' })
  await near.call('POST', '/api/inbounds', inbound('SOCKS', 'socks5', 7800, { listen: '0.0.0.0', udp: true }))
  for (const [id, port, protocol, network] of [['UDP', 7801, 'udp', '10.66.1.0/24'], ['TCP', 7802, 'tcp', '10.66.2.0/24']]) {
    await near.call('POST', '/api/inbounds', inbound(id, 'openvpn', port, { server: addressOf(main), protocol, network,
      otp: false, routes: ['1.1.1.0/24'] }))
  }
  check('inbounds start', Boolean(await waitFor(async () => {
    const states = await Promise.all([[far, 'Exit'], [far, 'VPN'], [near, 'SOCKS'], [near, 'UDP'], [near, 'TCP']]
      .map(([side, id]) => stateOf(side, 'inbounds', id)))
    return states.every((status) => status.state === 'up')
  }, 90)))
  await near.call('POST', '/api/outbounds', { id: 'SOCKS5 out', type: 'socks5', enabled: true, autostart: true,
    statistics: true, socks5: { server: addressOf(exit), port: 7800, udp: true } })
  await near.call('POST', '/api/outbounds', { id: 'OpenVPN out', type: 'openvpn', enabled: true, autostart: true,
    attempts: 3, reconnect_timeout: 3, statistics: true,
    openvpn: { config: (await far.call('GET', '/api/inbounds/VPN/config?user=alice')).config, username: user.name,
      password: user.password, use_dns: false, use_routes: false },
    monitoring: { enabled: false, interval: 30, timeout: 5, retries: 3, target: '1.1.1.3:80' } })
  await near.call('POST', '/api/routes', { directive: 'IP-CIDR', target: 'SOCKS5 out', enabled: true, params: ['1.1.1.2/32'] })
  await near.call('POST', '/api/routes', { directive: 'IP-CIDR', target: 'OpenVPN out', enabled: true, params: ['1.1.1.3/32'] })
  check('OpenVPN outbound connects', Boolean(await waitFor(async () => (await stateOf(near, 'outbounds', 'OpenVPN out')).state === 'up', 90)))
  for (const [box, id] of [[udp, 'UDP'], [tcp, 'TCP']]) {
    const file = put(box, '/tmp/client.conf', (await near.call('GET', `/api/inbounds/${id}/config?user=alice`)).config)
    const result = docker('exec', box, 'bash', '/stands/openvpn.sh', 'connect', file, user.name, user.password, '', 'plain').trim()
    check(`stock OpenVPN client connects to the ${id} inbound`, result.startsWith('connected'), result)
  }

  const proxy = (port) => `${addressOf(main)}:${port}`
  const groups = [
    [plain, [{ name: 'no Proximity', inbound: 'none', target: 'DIRECT', host: '1.1.1.1', via: 'direct' },
      ...targets.map(([target, host]) => ({ name: `HTTP proxy -> ${target}`, inbound: 'HTTP proxy', target, host, via: 'http', proxy: proxy(7899) })),
      ...targets.map(([target, host]) => ({ name: `SOCKS5 in -> ${target}`, inbound: 'SOCKS5 in', target, host, via: 'socks5', proxy: proxy(7800) }))]],
    [udp, targets.map(([target, host]) => ({ name: `OpenVPN UDP in -> ${target}`, inbound: 'OpenVPN UDP in', target, host, via: 'direct' }))],
    [tcp, targets.map(([target, host]) => ({ name: `OpenVPN TCP in -> ${target}`, inbound: 'OpenVPN TCP in', target, host, via: 'direct' }))]
  ]
  const results = {}
  const paths = groups.flatMap(([box, list]) => {
    Object.assign(results, measure(box, list))
    return list
  })
  const base = percentile(results['no Proximity'].times.map((time) => time.total), 0.5)
  const rows = paths.map((item) => {
    const { times, errors } = results[item.name]
    const median = percentile(times.map((time) => time.total), 0.5)
    return { ...item, times, errors, median, p90: percentile(times.map((time) => time.total), 0.9),
      connect: percentile(times.map((time) => time.connect), 0.5), first: percentile(times.map((time) => time.first), 0.5),
      overhead: median - base }
  })
  const format = (value) => Number.isFinite(value) ? value.toFixed(1).padStart(7) : '      -'
  console.log(`\n${'path'.padEnd(34)} median     p90  connect   first  overhead  (ms, ${samples} requests, delay ${process.env.PATHS_DELAY || 0} ms)`)
  for (const row of rows) {
    console.log(`${row.name.padEnd(34)}${format(row.median)} ${format(row.p90)} ${format(row.connect)} ${format(row.first)}  ${format(row.overhead)}`)
  }
  console.log('')
  if (process.env.PATHS_REPORT) writeFileSync(process.env.PATHS_REPORT, JSON.stringify(rows, null, 2))
  const exits = { DIRECT: addressOf(main), 'SOCKS5 out': addressOf(exit), 'OpenVPN out': addressOf(exit) }
  for (const row of rows) {
    const expected = row.inbound === 'none' ? addressOf(plain) : exits[row.target]
    const wrong = row.times.filter((time) => time.exit !== expected).length
    check(`${row.name}: all requests pass and leave from the expected exit`, row.errors.length === 0 && wrong === 0 && row.times.length === samples,
      row.errors[0] || (wrong ? `${wrong} from another exit` : `${row.times.length} requests`))
    if (row.inbound !== 'none') {
      check(`${row.name}: median overhead below ${limit} ms`, row.overhead < limit, `${row.overhead.toFixed(1)} ms`)
    }
  }
  finish()
}

run().catch((error) => {
  console.error(`FAIL  ${error.message}`)
  process.exit(1)
})
