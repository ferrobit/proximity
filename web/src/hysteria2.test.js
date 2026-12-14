import { test } from 'node:test'
import assert from 'node:assert/strict'
import { describeHysteria2, idFrom, parseHysteria2, portsPattern } from './hysteria2.js'

test('parseHysteria2 reads a full link', () => {
  const result = parseHysteria2('hy2://p%40ss@hy.example.com:443/?sni=cdn.example.com&obfs=salamander&obfs-password=mask&insecure=1#My%20server')
  assert.equal(result.name, 'My server')
  assert.deepEqual(result.options, {
    server: 'hy.example.com', port: 443, ports: '', password: 'p@ss', obfs: 'salamander', obfs_password: 'mask',
    sni: 'cdn.example.com', skip_cert_verify: true, up: 0, down: 0
  })
})

test('parseHysteria2 takes port ranges from the host part or mport', () => {
  const ranged = parseHysteria2('hysteria2://secret@192.0.2.1:443,20000-30000?insecure=0')
  assert.equal(ranged.options.port, 443)
  assert.equal(ranged.options.ports, '443,20000-30000')
  assert.equal(ranged.options.skip_cert_verify, false)
  assert.equal(ranged.name, '')
  const mport = parseHysteria2('HY2://secret@[2001:db8::1]:8443/?mport=20000-30000&upmbps=30&downmbps=200%20Mbps')
  assert.equal(mport.options.server, '2001:db8::1')
  assert.equal(mport.options.port, 8443)
  assert.equal(mport.options.ports, '20000-30000')
  assert.deepEqual([mport.options.up, mport.options.down], [30, 200])
  assert.equal(describeHysteria2(mport.options), '[2001:db8::1]:20000-30000')
})

test('parseHysteria2 defaults and refusals', () => {
  const plain = parseHysteria2(' hy2://host.example.com ')
  assert.equal(plain.options.port, 443)
  assert.equal(plain.options.password, '')
  assert.equal(parseHysteria2('hy2://a:b@h.test:1?obfs=none').options.obfs, '')
  assert.equal(parseHysteria2('hy2://user:pass@h.test:1').options.password, 'user:pass')
  assert.throws(() => parseHysteria2('vless://x@h.test:443'), /hy2:\/\/ link expected/)
  assert.throws(() => parseHysteria2('hy2://x@h.test:70000'), /Invalid port/)
  assert.throws(() => parseHysteria2('hy2://x@h.test:443?obfs=xor'), /Unsupported obfuscation 'xor'/)
})

test('portsPattern and idFrom', () => {
  for (const good of ['', '443', '443, 20000-30000', '1-2,3']) assert.ok(portsPattern.test(good), good)
  for (const bad of ['443-', 'a', '1,,2']) assert.ok(!portsPattern.test(bad), bad)
  assert.equal(idFrom('🇩🇪 Germany #1 (fast)'), 'Germany 1 fast')
  assert.equal(idFrom('x'.repeat(60)).length, 48)
  assert.equal(idFrom(''), '')
  assert.equal(describeHysteria2({ server: 'h.test', port: 443, ports: '', obfs: 'salamander' }), 'h.test:443 (Salamander)')
  assert.equal(describeHysteria2(null), '')
})
