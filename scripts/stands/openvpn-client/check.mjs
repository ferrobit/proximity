// Checks of the stand "openvpn-client": a stock OpenVPN client against the OpenVPN inbounds of
// Proximity with certificates, tls-crypt, password and one-time code.
import { spawnSync } from 'node:child_process'
import { check, docker, finish, logOf, signIn, sleep, stateOf, waitFor } from '../lib.mjs'
import { freshPeriod, totp } from '../net.mjs'

const [server, exit, client] = process.argv.slice(2)
const users = [{ enabled: true, name: 'alice', password: 'wonderland' }, { enabled: true, name: 'bob', password: 'builder-1' }]
const direct = '1.1.1.1'
const routed = '1.1.1.2'

const addressOf = (container) => docker('inspect', '-f', '{{range .NetworkSettings.Networks}}{{.IPAddress}}{{end}}', container).trim()
const inClient = (...command) => docker('exec', client, ...command)
const openvpn = (...parameters) => inClient('bash', '/stands/openvpn.sh', ...parameters).trim()

function put(path, text) {
  spawnSync('docker', ['exec', '-i', client, 'sh', '-c', `cat > ${path}`], { input: text })
  return path
}

function makeInbound(id, port, protocol, network) {
  return {
    id, type: 'openvpn', enabled: true, autostart: true, statistics: true, port, outbound: '@router',
    anonymous: false, users, openvpn: { server: addressOf(server), protocol, network, otp: true, routes: ['1.1.1.0/24'] }
  }
}

function replaceBlock(config, name, value) {
  return config.replace(new RegExp(`<${name}>[\\s\\S]*?</${name}>`), `<${name}>\n${value.trim()}\n</${name}>`)
}

// NOTE: A code is accepted once; only the same user from the same address may use it again.
async function nextPeriod() {
  await sleep((30 - (Date.now() / 1000) % 30 + 1) * 1000)
}

async function refused(far, name, file, user, password, code, mode, expected, marker) {
  const result = openvpn('connect', file, user, password, code, mode, '20')
  const found = marker ? Boolean(await waitFor(async () => (await logOf(far, 'inbounds', 'UDP')).includes(marker), 10)) : true
  check(name, result.startsWith('failed') && expected.test(result) && found, result)
}

async function run() {
  const far = await signIn(server)
  const exitSide = await signIn(exit)
  const settings = await far.call('GET', '/api/settings')
  await far.call('PUT', '/api/settings', { ...settings, probe_target: `${direct}:80` })
  await exitSide.call('POST', '/api/inbounds', { id: 'Exit', type: 'socks5', enabled: true, autostart: true,
    statistics: true, port: 7800, outbound: '@host', anonymous: true, users: [], socks5: { listen: '0.0.0.0', udp: true } })
  await far.call('POST', '/api/outbounds', { id: 'Exit', type: 'socks5', enabled: true, autostart: true,
    statistics: true, socks5: { server: addressOf(exit), port: 7800, udp: true } })
  await far.call('POST', '/api/routes', { directive: 'IP-CIDR', target: 'Exit', enabled: true, params: [`${routed}/32`] })
  const udp = await far.call('POST', '/api/inbounds', makeInbound('UDP', 7800, 'udp', '10.66.1.0/24'))
  await far.call('POST', '/api/inbounds', makeInbound('TCP', 7801, 'tcp', '10.66.2.0/24'))
  check('OpenVPN inbounds start (UDP and TCP)', Boolean(await waitFor(async () => (await stateOf(far, 'inbounds', 'UDP')).state === 'up' &&
    (await stateOf(far, 'inbounds', 'TCP')).state === 'up', 90)))
  check('SOCKS5 exit starts', Boolean(await waitFor(async () => (await stateOf(exitSide, 'inbounds', 'Exit')).state === 'up', 30)))
  const key = udp.openvpn.otp_key
  const tcpKey = (await far.call('GET', '/api/inbounds')).inbounds.find((item) => item.id === 'TCP').openvpn.otp_key
  const exported = async (id, user) => (await far.call('GET', `/api/inbounds/${id}/config?user=${user}`)).config
  const alice = await exported('UDP', 'alice')
  check('exported configuration has the static challenge and the keys', alice.includes('static-challenge') &&
    ['ca', 'cert', 'key', 'tls-crypt'].every((name) => alice.includes(`<${name}>`)))
  const aliceFile = put('/tmp/alice.conf', alice)

  // Static challenge over UDP: the code is typed as the answer.
  await freshPeriod()
  let result = openvpn('connect', aliceFile, 'alice', 'wonderland', totp(key), 'challenge')
  check('UDP: client connects with the static challenge', result.startsWith('connected'), result)
  const [, device] = result.split(' ')
  const clients = await waitFor(async () => {
    const list = (await stateOf(far, 'inbounds', 'UDP')).clients || []
    return list.some((item) => item.name === 'alice') ? list : null
  }, 15)
  check('server lists the client by its user name', Boolean(clients), JSON.stringify(clients))
  check('pushed route leads 1.1.1.0/24 into the tunnel', inClient('ip', 'route', 'get', direct).includes(`dev ${device}`))
  const ping = inClient('ping', '-c', '2', '-W', '2', '10.66.1.1')
  check('ping of the server end of the tunnel works', ping.includes(' 0% packet loss'))
  let answer = openvpn('get', direct)
  check('traffic leaves DIRECT from the server', answer === addressOf(server), answer)
  answer = openvpn('get', routed)
  check('traffic of the SOCKS5 route leaves from the exit', answer === addressOf(exit), answer)
  const traffic = await stateOf(far, 'inbounds', 'UDP')
  check('server counts the traffic of the client', (traffic.clients || []).some((item) => item.download > 0 && item.upload > 0))
  openvpn('disconnect')
  check('server notices the client leaving', Boolean(await waitFor(async () => ((await stateOf(far, 'inbounds', 'UDP')).clients || []).length === 0, 15)))

  // TCP.
  const tcpFile = put('/tmp/tcp.conf', await exported('TCP', 'alice'))
  await freshPeriod()
  result = openvpn('connect', tcpFile, 'alice', 'wonderland', totp(tcpKey), 'challenge')
  check('TCP: client connects with the static challenge', result.startsWith('connected'), result)
  answer = openvpn('get', routed)
  check('TCP: traffic of the SOCKS5 route leaves from the exit', answer === addressOf(exit), answer)
  openvpn('disconnect')

  // Refusals. None of them uses up a code.
  await refused(far, 'wrong password is refused', aliceFile, 'alice', 'wrong', totp(key), 'challenge', /AUTH_FAILED/, "invalid password of user 'alice'")
  await refused(far, 'wrong one-time code is refused', aliceFile, 'alice', 'wonderland', totp(key, Date.now() + 300000), 'challenge',
    /AUTH_FAILED/, "invalid one-time code of user 'alice'")
  await refused(far, 'password without a code is refused', aliceFile, 'alice', 'wonderland', '', 'append', /AUTH_FAILED/)
  await refused(far, 'unknown user is refused', aliceFile, 'mallory', 'wonderland', totp(key), 'challenge', /AUTH_FAILED/, "unexpected user 'mallory'")
  const foreign = await far.call('POST', '/api/inbounds/generate', { kind: 'all' })
  const foreignClient = put('/tmp/foreign-client.conf', replaceBlock(replaceBlock(alice, 'cert', foreign.client_certificate), 'key', foreign.client_key))
  await refused(far, 'client certificate of a foreign CA is refused', foreignClient, 'alice', 'wonderland', totp(key), 'challenge', /./)
  const foreignCrypt = put('/tmp/foreign-crypt.conf', replaceBlock(alice, 'tls-crypt', foreign.tls_crypt))
  await refused(far, 'foreign tls-crypt key is refused', foreignCrypt, 'alice', 'wonderland', totp(key), 'challenge', /./)
  const foreignServer = put('/tmp/foreign-ca.conf', replaceBlock(alice, 'ca', foreign.ca_certificate))
  await refused(far, 'server certificate of a foreign CA is refused by the client', foreignServer, 'alice', 'wonderland', totp(key),
    'challenge', /VERIFY ERROR|TLS Error/)

  // The code after the password (append mode) and a disabled user; a new period, because a
  // code used by alice is refused to bob.
  const bobFile = put('/tmp/bob.conf', await exported('UDP', 'bob'))
  await nextPeriod()
  result = openvpn('connect', bobFile, 'bob', 'builder-1', totp(key), 'append')
  check('UDP: client connects with the code after the password', result.startsWith('connected'), result)
  answer = openvpn('get', direct)
  check('traffic of the second user leaves DIRECT from the server', answer === addressOf(server), answer)
  openvpn('disconnect')
  const inbound = (await far.call('GET', '/api/inbounds')).inbounds.find((item) => item.id === 'UDP')
  await far.call('PUT', '/api/inbounds/UDP', { ...inbound, users: [inbound.users[0], { ...inbound.users[1], enabled: false }] })
  await waitFor(async () => (await stateOf(far, 'inbounds', 'UDP')).state === 'up', 60)
  await nextPeriod()
  await refused(far, 'disabled user is refused', bobFile, 'bob', 'builder-1', totp(key), 'append', /AUTH_FAILED/, "unexpected user 'bob'")
  finish()
}

run().catch((error) => {
  console.error(`FAIL  ${error.message}`)
  process.exit(1)
})
