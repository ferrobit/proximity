import { test } from 'node:test'
import assert from 'node:assert/strict'
import { certificateNote, median, quicNote, stageSum, summarize, timingRows } from './timing.js'

const run = (connect, tls, wait, transfer, extra = {}) => ({ connect, tls, wait, transfer, total: connect + tls + wait + transfer,
  dialed: true, status: 200, size: 5, error: '', ...extra })

test('median takes the middle value or the mean of the two middle values', () => {
  assert.equal(median([]), 0)
  assert.equal(median([5, 1, 3]), 3)
  assert.equal(median([4, 1, 3, 2]), 2.5)
})

test('summarize gives the median of every stage and keeps the first error', () => {
  const summary = summarize([run(10, 20, 30, 1), run(12, 22, 32, 1), { error: 'reset', total: 3 }])
  assert.equal(summary.ok, true)
  assert.equal(summary.runs, 3)
  assert.equal(summary.failed, 1)
  assert.equal(summary.error, 'reset')
  assert.equal(summary.connect, 11)
  assert.equal(summary.wait, 31)
  assert.equal(summary.total, 64)
  assert.equal(summary.min, 61)
  assert.equal(summary.max, 67)
  assert.equal(summary.dialed, true)
  assert.equal(summary.untrusted, '')
  assert.equal(summarize([run(1, 0, 1, 1), run(1, 0, 1, 1, { dialed: false })]).dialed, false)
  assert.equal(summarize([run(1, 1, 1, 1), run(1, 1, 1, 1, { untrusted: 'issuer' }), { error: 'reset', untrusted: 'lost' }]).untrusted, 'issuer')
  assert.deepEqual(summarize([{ error: 'refused' }]), { ok: false, runs: 1, failed: 1, error: 'refused' })
  assert.deepEqual(summarize([], 'not active'), { ok: false, runs: 0, failed: 0, error: 'not active' })
  assert.deepEqual(summarize(undefined), { ok: false, runs: 0, failed: 0, error: 'no runs' })
})

test('timingRows puts the route first and marks the outbounds of its chain', () => {
  const rows = timingRows({
    route: { name: 'Route 1', rule: 'DomainSuffix(a.test)', chain: ['Fallback 1', 'SOCKS5 1'], runs: [run(1, 2, 3, 4)] },
    outbounds: [{ id: 'DIRECT', type: 'direct', state: 'up', runs: [run(1, 1, 1, 1)] },
      { id: 'SOCKS5 1', type: 'socks5', state: 'up', runs: [], error: 'not active' }]
  })
  assert.deepEqual(rows.map((row) => [row.key, row.id, Boolean(row.chosen), row.ok]),
    [['route', 'Route 1', false, true], ['outbound-DIRECT', 'DIRECT', false, true], ['outbound-SOCKS5 1', 'SOCKS5 1', true, false]])
  assert.equal(rows[2].error, 'not active')
  assert.equal(stageSum(rows[0]), 10)
  assert.equal(timingRows({ route: { name: '', chain: [], runs: [] }, outbounds: [] })[0].id, 'Route')
  assert.deepEqual(timingRows(null), [])
})

test('the notes on a certificate and on QUIC name the reason and say that the request is fine', () => {
  assert.match(certificateNote("the issuer 'Test Root' of the certificate is not known"),
    /^The container does not vouch for the certificate of the server: the issuer 'Test Root' of the certificate is not known\. The times are measured/)
  assert.match(quicNote('no UDP'), /^No QUIC answer through this outbound: no UDP\. .*the TCP connection is what counts\.$/)
  assert.match(quicNote("failed to start QUIC with 'a.test:443': context deadline exceeded"),
    /^No QUIC answer through this outbound: the target did not answer in time\. Many sites/)
})
