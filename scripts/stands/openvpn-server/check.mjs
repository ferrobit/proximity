// Checks of the stand "openvpn-server": OpenVPN outbounds of Proximity against a stock OpenVPN
// server with certificates, tls-crypt, password and one-time code.
import { createPrivateKey } from 'node:crypto'
import { spawnSync } from 'node:child_process'
import { check, docker, finish, logOf, signIn, stateOf, waitFor } from '../lib.mjs'
import { exitOf } from '../net.mjs'

const [client, server] = process.argv.slice(2)
const target = '1.1.1.5'
const user = { name: 'alice', password: 'wonderland' }

const addressOf = (container) => docker('inspect', '-f', '{{range .NetworkSettings.Networks}}{{.IPAddress}}{{end}}', container).trim()
const proxy = () => docker('port', client, '7899/tcp').split('\n')[0].trim()

function put(path, text) {
  spawnSync('docker', ['exec', '-i', server, 'sh', '-c', `cat > ${path}`], { input: text })
}

function makeConfig(material, { protocol = 'udp', port = 1194, challenge = true, key = material.client_key } = {}) {
  const block = (name, value) => `<${name}>\n${value.trim()}\n</${name}>`
  return ['client', 'dev tun', `proto ${protocol === 'tcp' ? 'tcp-client' : 'udp'}`, `remote ${addressOf(server)} ${port}`,
    'nobind', 'remote-cert-tls server', 'auth-user-pass', ...(challenge ? ['static-challenge "Enter the one-time code" 1'] : []),
    'verb 3', block('ca', material.ca_certificate), block('cert', material.client_certificate), block('key', key),
    block('tls-crypt', material.tls_crypt), ''].join('\n')
}

function makeOutbound(id, config, openvpn = {}) {
  return {
    id, type: 'openvpn', enabled: true, autostart: true, attempts: 2, reconnect_timeout: 2, statistics: true,
    recovery: { enabled: false, delay: 60, attempts: 0 },
    openvpn: { config, username: user.name, password: user.password, otp_key: '', otp_mode: 'challenge',
      use_dns: false, use_routes: true, ...openvpn },
    monitoring: { enabled: false, interval: 30, timeout: 5, retries: 3, target: `${target}:80` }
  }
}

async function connects(near, name, outbound) {
  await near.call('POST', '/api/outbounds', outbound)
  const up = await waitFor(async () => (await stateOf(near, 'outbounds', outbound.id)).state === 'up', 60)
  const status = await stateOf(near, 'outbounds', outbound.id)
  check(`${name}: connects`, Boolean(up), up ? status.device : `${status.state}: ${status.message}`)
  if (up) {
    const route = await waitFor(async () => (await near.call('GET', '/api/routes')).routes
      .find((item) => item.provided === outbound.id && item.enabled), 20)
    check(`${name}: pushed route 1.1.1.0/24 is received`, Boolean(route) && route.params.includes('1.1.1.0/24'))
    const answer = await exitOf({ host: target, via: 'http', proxy: proxy() })
    check(`${name}: traffic leaves through the server`, answer === addressOf(server), answer)
  }
  await near.call('DELETE', `/api/outbounds/${encodeURIComponent(outbound.id)}`)
}

// NOTE: A server that drops the packets of a foreign tls-crypt key looks like a dead server:
// the attempt ends only when the TLS handshake times out (60 s).
async function fails(near, name, outbound, expected) {
  await near.call('POST', '/api/outbounds', { ...outbound, attempts: 1 })
  const failed = await waitFor(async () => (await stateOf(near, 'outbounds', outbound.id)).state === 'failed', 150)
  const status = await stateOf(near, 'outbounds', outbound.id)
  const log = await logOf(near, 'outbounds', outbound.id)
  check(`${name}: ends as failed`, Boolean(failed) && expected.test(`${status.message}\n${log}`), `${status.state}: ${status.message}`)
  await near.call('DELETE', `/api/outbounds/${encodeURIComponent(outbound.id)}`)
}

async function run() {
  const near = await signIn(client)
  const settings = await near.call('GET', '/api/settings')
  await near.call('PUT', '/api/settings', { ...settings, probe_target: '1.1.1.1:80' })
  const material = await near.call('POST', '/api/inbounds/generate', { kind: 'all' })
  const foreign = await near.call('POST', '/api/inbounds/generate', { kind: 'all' })
  const key = (await near.call('POST', '/api/inbounds/generate', { kind: 'otp_key' })).otp_key
  docker('exec', server, 'mkdir', '-p', '/tmp/server')
  put('/tmp/server/ca.crt', material.ca_certificate)
  put('/tmp/server/server.crt', material.certificate)
  put('/tmp/server/server.key', material.key)
  put('/tmp/server/tls-crypt.key', material.tls_crypt)
  put('/tmp/server/otp.key', key)
  put('/tmp/server/users', `${user.name} ${user.password}\n`)
  const started = docker('exec', server, 'bash', '/stands/openvpn-server/server.sh')
  check('external servers start (UDP, TCP, dynamic challenge)', Boolean(await waitFor(() => ['udp', 'tcp', 'dynamic']
    .every((name) => docker('exec', server, 'cat', `/tmp/server/${name}.log`).includes('Initialization Sequence Completed')), 20)), started.trim())

  await connects(near, 'UDP, static challenge', makeOutbound('Static', makeConfig(material), { otp_key: key }))
  await connects(near, 'UDP, code after the password', makeOutbound('Append', makeConfig(material, { challenge: false }),
    { otp_key: key, otp_mode: 'append' }))
  await connects(near, 'TCP, static challenge', makeOutbound('TCP', makeConfig(material, { protocol: 'tcp' }), { otp_key: key }))
  await connects(near, 'UDP, dynamic challenge', makeOutbound('Dynamic', makeConfig(material, { port: 1195, challenge: false }),
    { otp_key: key }))
  const encrypted = createPrivateKey(material.client_key).export({ type: 'pkcs8', format: 'pem', cipher: 'aes-256-cbc', passphrase: 'key-secret' })
  await connects(near, 'encrypted client key', makeOutbound('Encrypted', makeConfig(material, { key: encrypted }),
    { otp_key: key, key_password: 'key-secret' }))

  await fails(near, 'wrong password', makeOutbound('Password', makeConfig(material), { otp_key: key, password: 'wrong' }), /authentication failed/i)
  await fails(near, 'wrong one-time key', makeOutbound('Code', makeConfig(material), { otp_key: foreign.otp_key || 'JBSWY3DPEHPK3PXP' }),
    /authentication failed/i)
  await fails(near, 'wrong key password', makeOutbound('KeyPassword', makeConfig(material, { key: encrypted }),
    { otp_key: key, key_password: 'wrong' }), /./)
  await fails(near, 'server of a foreign CA', makeOutbound('ForeignCA', makeConfig({ ...material, ca_certificate: foreign.ca_certificate }),
    { otp_key: key }), /./)
  await fails(near, 'foreign tls-crypt key', makeOutbound('ForeignCrypt', makeConfig({ ...material, tls_crypt: foreign.tls_crypt }),
    { otp_key: key }), /timed out/)
  const refusals = ['udp', 'dynamic'].map((name) => docker('exec', server, 'cat', `/tmp/server/${name}.log`)).join('\n')
  check('server refused the wrong password and the wrong code', refusals.includes('verify: alice: wrong password') &&
    refusals.includes('verify: alice: wrong code'))
  finish()
}

run().catch((error) => {
  console.error(`FAIL  ${error.message}`)
  process.exit(1)
})
