import { test } from 'node:test'
import assert from 'node:assert/strict'
import { amneziaKeys, endpointOf } from './wireguard.js'

test('amneziaKeys finds the keys of AmneziaWG once', () => {
  assert.deepEqual(amneziaKeys(''), [])
  assert.deepEqual(amneziaKeys(undefined), [])
  assert.deepEqual(amneziaKeys('[Interface]\nPrivateKey = x\nJc = 4\njc=5\nJmin=1\nH4 = 9\nS3 = 1\nI5 = <b 0x01>\n# H1 = 1\nMTU = 1380 ; S1 = 2\nIdle = 1\n'),
    ['Jc', 'Jmin', 'H4', 'S3', 'I5'])
})

test('endpointOf', () => {
  assert.equal(endpointOf('[Peer]\nPublicKey = x\nendpoint = wg.test:51820 # home\n[Peer]\nEndpoint = b:1'), 'wg.test:51820')
  assert.equal(endpointOf('[Peer]\nEndpoint=[2001:db8::1]:443'), '[2001:db8::1]:443')
  assert.equal(endpointOf('[Interface]'), '')
  assert.equal(endpointOf(null), '')
})
