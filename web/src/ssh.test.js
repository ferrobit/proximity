import { test } from 'node:test'
import assert from 'node:assert/strict'
import { describeSSH, hostKeyProblem } from './ssh.js'

test('hostKeyProblem accepts keys and ssh-keyscan lines', () => {
  assert.equal(hostKeyProblem(''), '')
  assert.equal(hostKeyProblem(undefined), '')
  assert.equal(hostKeyProblem('ssh-ed25519 AAAAC3 comment\n\nvps.test ecdsa-sha2-nistp256 AAAAE2\n'), '')
  assert.equal(hostKeyProblem('ssh-ed25519'), "'ssh-ed25519': a key like ssh-ed25519 AAAA… expected")
  assert.match(hostKeyProblem('ssh-rsa AAAA\nSHA256:abcdef'), /^'SHA256:abcdef'/)
  assert.equal(hostKeyProblem('x'.repeat(60)).length, '\'\': a key like ssh-ed25519 AAAA… expected'.length + 40)
})

test('describeSSH', () => {
  const options = { server: 'vps.test', port: 22, username: 'root', host_key: 'ssh-ed25519 AAAA' }
  assert.equal(describeSSH(options), 'root@vps.test:22')
  assert.equal(describeSSH(options, true), 'root@vps.test:22 (host key pinned)')
  assert.equal(describeSSH({ ...options, server: '2001:db8::1', host_key: '' }, true), 'root@[2001:db8::1]:22')
  assert.equal(describeSSH(null), '')
})
