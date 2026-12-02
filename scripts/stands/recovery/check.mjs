// Checks of the stand "recovery": detection of a lost far side and recovery of the outbounds
// and their traffic, with the times of both.
import { check, docker, finish, signIn, sleep, stateOf, waitFor } from '../lib.mjs'
import { exitOf } from '../net.mjs'

const [main, exit, wan] = process.argv.slice(2)
const outbounds = { Proxy: '1.1.1.2', Monitored: '1.1.1.3', Keepalive: '1.1.1.4' }
const names = Object.keys(outbounds)
const policy = { attempts: 2, reconnect_timeout: 2, recovery: { enabled: true, delay: 5, attempts: 0 } }
const limits = { detect: { Proxy: 20, Monitored: 20, Keepalive: 30 }, recover: 45 }
const table = []

const addressOf = (container) => docker('inspect', '-f', '{{range .NetworkSettings.Networks}}{{.IPAddress}}{{end}}', container).trim()
const proxy = () => docker('port', main, '7899/tcp').split('\n')[0].trim()
const traffic = (name) => exitOf({ host: outbounds[name], via: 'http', proxy: proxy(), timeout: 5000 })
let near

function makeTunnel(id, config, monitoring) {
  return { id, type: 'openvpn', enabled: true, autostart: true, statistics: true, ...policy,
    openvpn: { config, username: 'alice', password: 'wonderland', use_dns: false, use_routes: false },
    monitoring: { enabled: monitoring, interval: 5, timeout: 2, retries: 1, target: `${outbounds[id]}:80` } }
}

async function states() {
  const list = (await near.call('GET', '/api/outbounds')).outbounds
  return Object.fromEntries(list.map((item) => [item.id, item.status]))
}

// NOTE: Polls the states twice a second; returns the seconds from the start until every
// outbound met the test once (null for one that did not), and the statuses seen.
async function track(test, timeout) {
  const started = Date.now()
  const result = Object.fromEntries(names.map((name) => [name, null]))
  const seen = Object.fromEntries(names.map((name) => [name, []]))
  while (Date.now() - started < timeout * 1000 && names.some((name) => result[name] === null)) {
    let current = {}
    try {
      current = await states()
    } catch {
      // NOTE: The API is away while Proximity restarts.
    }
    for (const name of names) {
      const status = current[name]
      if (!status) continue
      const label = `${status.state}${status.message ? `: ${status.message}` : ''}`
      if (seen[name].at(-1) !== label) seen[name].push(label)
      if (result[name] === null && test(status)) result[name] = Math.round((Date.now() - started) / 100) / 10
    }
    await sleep(500)
  }
  return { result, seen }
}

const down = (status) => status.state !== 'up'
const up = (status) => status.state === 'up'

async function trafficChecks(label) {
  for (const name of names) {
    const answer = await traffic(name)
    check(`${label}: traffic of ${name} flows`, answer === addressOf(exit), answer)
  }
}

async function trafficBack(timeout) {
  const started = Date.now()
  const result = Object.fromEntries(names.map((name) => [name, null]))
  while (Date.now() - started < timeout * 1000 && names.some((name) => result[name] === null)) {
    for (const name of names.filter((item) => result[item] === null)) {
      if (await traffic(name) === addressOf(exit)) result[name] = Math.round((Date.now() - started) / 100) / 10
    }
    await sleep(500)
  }
  return result
}

// NOTE: "detect" is false for a loss shorter than the checks (a restart of the far side):
// then only the return of the traffic counts.
async function scenario(label, cut, restore, { hold = 0, detect = true } = {}) {
  await cut()
  let lost = { result: {}, seen: Object.fromEntries(names.map((name) => [name, []])) }
  if (detect) {
    lost = await track(down, 60)
    for (const name of names) {
      check(`${label}: ${name} notices the loss`, lost.result[name] !== null && lost.result[name] <= limits.detect[name],
        lost.result[name] === null ? `not in 60 s: ${lost.seen[name].join(' > ')}` : `${lost.result[name]} s`)
    }
  }
  if (hold) await sleep(hold * 1000)
  const during = await states()
  await restore()
  const back = await track(up, 90)
  const flowing = await trafficBack(90)
  for (const name of names) {
    check(`${label}: ${name} is up and carries traffic again`, back.result[name] !== null && flowing[name] !== null &&
      flowing[name] <= limits.recover, flowing[name] === null ? `no traffic in 90 s: ${back.seen[name].join(' > ')}` : `${flowing[name]} s`)
    table.push({ label, name, detect: lost.result[name], recover: back.result[name], traffic: flowing[name],
      path: [...lost.seen[name], ...back.seen[name]].join(' > ') })
  }
  return during
}

async function run() {
  near = await signIn(main)
  const far = await signIn(exit)
  const settings = await near.call('GET', '/api/settings')
  await near.call('PUT', '/api/settings', { ...settings, probe_target: '1.1.1.1:80', check_interval: 5 })
  const farSettings = await far.call('GET', '/api/settings')
  await far.call('PUT', '/api/settings', { ...farSettings, probe_target: '1.1.1.1:80' })
  await far.call('POST', '/api/inbounds', { id: 'Exit', type: 'socks5', enabled: true, autostart: true,
    statistics: true, port: 7800, outbound: '@host', anonymous: true, users: [], socks5: { listen: '0.0.0.0', udp: true } })
  await far.call('POST', '/api/inbounds', { id: 'VPN', type: 'openvpn', enabled: true, autostart: true,
    statistics: true, port: 7801, outbound: '@host', anonymous: false,
    users: [{ enabled: true, name: 'alice', password: 'wonderland' }],
    openvpn: { server: addressOf(exit), protocol: 'udp', otp: false, keepalive_interval: 2, keepalive_timeout: 10 } })
  check('far side inbounds start', Boolean(await waitFor(async () => (await stateOf(far, 'inbounds', 'Exit')).state === 'up' &&
    (await stateOf(far, 'inbounds', 'VPN')).state === 'up', 90)))
  const config = (await far.call('GET', '/api/inbounds/VPN/config?user=alice')).config
  await near.call('POST', '/api/outbounds', { id: 'Proxy', type: 'socks5', enabled: true, autostart: true,
    statistics: true, ...policy, socks5: { server: addressOf(exit), port: 7800, udp: true } })
  await near.call('POST', '/api/outbounds', makeTunnel('Monitored', config, true))
  await near.call('POST', '/api/outbounds', makeTunnel('Keepalive', config, false))
  for (const name of names) {
    await near.call('POST', '/api/routes', { directive: 'IP-CIDR', target: name, enabled: true, params: [`${outbounds[name]}/32`] })
  }
  const ready = await track(up, 90)
  check('outbounds connect', names.every((name) => ready.result[name] !== null), JSON.stringify(ready.result))
  await trafficChecks('start')

  const block = (action) => {
    const address = addressOf(main)
    docker('exec', exit, 'iptables', action, 'INPUT', '-s', address, '-j', 'DROP')
    docker('exec', exit, 'iptables', action, 'OUTPUT', '-d', address, '-j', 'DROP')
  }
  const during = await scenario('link cut', () => block('-I'), () => block('-D'), { hold: 15 })
  check('link cut: tunnels go on with recovery series after the attempts',
    ['Monitored', 'Keepalive'].every((name) => /recovery attempt|reconnect attempt/.test(during[name].message || '')),
    names.map((name) => `${name}: ${during[name].state} ${during[name].message}`).join('; '))

  // NOTE: A restart loses the routes of the container: the route to the "Internet" comes back.
  const before = addressOf(exit)
  await scenario('far side restarts', async () => {
    docker('restart', '-t', '2', exit)
    docker('exec', exit, 'ip', 'route', 'replace', '1.1.0.0/16', 'via', wan)
  }, async () => {}, { detect: false })
  check('far side keeps its address after the restart', addressOf(exit) === before)

  await scenario('far side freezes', async () => docker('pause', exit), async () => docker('unpause', exit), { hold: 20 })

  const started = Date.now()
  await near.call('POST', '/api/router/restart')
  const restarted = await track(up, 60)
  check('router restart: outbounds are up', names.every((name) => restarted.result[name] !== null),
    `${Math.round((Date.now() - started) / 1000)} s`)
  await trafficChecks('router restart')

  const cell = (value, width) => String(value ?? '-').padStart(width)
  console.log(`\n${'scenario'.padEnd(20)}${'outbound'.padEnd(11)}detect, s  up, s  traffic, s  states`)
  for (const row of table) {
    console.log(`${row.label.padEnd(20)}${row.name.padEnd(11)}${cell(row.detect, 9)}  ${cell(row.recover, 5)}  ${cell(row.traffic, 10)}  ${row.path}`)
  }
  console.log('')
  finish()
}

run().catch((error) => {
  console.error(`FAIL  ${error.message}`)
  process.exit(1)
})
