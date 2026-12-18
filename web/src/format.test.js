import { test } from 'node:test'
import assert from 'node:assert/strict'
import { aliveMember, builtinTarget, memberOptions, targetLabel, targetOptions } from './format.js'

const targets = [
  { id: 'DIRECT', kind: 'builtin', enabled: true, state: 'up' },
  { id: 'REJECT', kind: 'builtin', enabled: true, state: 'up' },
  { id: 'HOST 1', kind: 'outbound', enabled: true, state: 'up' },
  { id: 'SOCKS5 1', kind: 'outbound', enabled: false, state: 'disabled' },
  { id: 'Fallback 1', kind: 'fallback', enabled: true, state: 'up' },
  { id: 'Site 1', kind: 'static', enabled: true, state: 'up' }
]

test('memberOptions offers built-in targets and outbounds like the default target picker', () => {
  const [builtin, outbounds] = targetOptions(targets)
  assert.deepEqual(memberOptions(targets, []), [builtin, outbounds])
  assert.deepEqual(memberOptions(targets, []).map((group) => group.label), ['Built-in', 'Outbounds'])
  assert.deepEqual(builtin.options, [
    { value: 'DIRECT', label: 'DIRECT (host default routing)' },
    { value: 'REJECT', label: 'REJECT (block)' }
  ])
  assert.deepEqual(outbounds.options, [
    { value: 'HOST 1', label: 'HOST 1' },
    { value: 'SOCKS5 1', label: 'SOCKS5 1 (disabled)' }
  ])
})

test('targetOptions offers static sites as route targets', () => {
  assert.deepEqual(targetOptions(targets).map((group) => group.label), ['Built-in', 'Outbounds', 'Fallbacks', 'Statics'])
  assert.deepEqual(targetOptions(targets)[3].options, [{ value: 'Site 1', label: 'Site 1' }])
})

test('memberOptions hides chosen members and empty groups', () => {
  assert.deepEqual(memberOptions(targets, ['DIRECT', 'HOST 1']), [
    { label: 'Built-in', options: [{ value: 'REJECT', label: 'REJECT (block)' }] },
    { label: 'Outbounds', options: [{ value: 'SOCKS5 1', label: 'SOCKS5 1 (disabled)' }] }
  ])
  assert.deepEqual(memberOptions(targets, ['DIRECT', 'REJECT', 'HOST 1', 'SOCKS5 1']), [])
  assert.deepEqual(memberOptions([], []), [])
})

test('targetLabel and builtinTarget describe built-in members', () => {
  assert.equal(targetLabel('DIRECT'), 'DIRECT (host default routing)')
  assert.equal(targetLabel('REJECT'), 'REJECT (block)')
  assert.equal(targetLabel('HOST 1'), 'HOST 1')
  assert.equal(builtinTarget('DIRECT'), true)
  assert.equal(builtinTarget('REJECT'), true)
  assert.equal(builtinTarget('direct'), false)
  assert.equal(builtinTarget('HOST 1'), false)
})

test('aliveMember picks the first member in use', () => {
  const tones = { 'HOST 1': 'good', 'SOCKS5 1': 'bad' }
  const tone = (member) => tones[member]
  assert.equal(aliveMember({ outbounds: ['SOCKS5 1', 'HOST 1'] }, tone), 'HOST 1')
  assert.equal(aliveMember({ outbounds: ['SOCKS5 1', 'DIRECT', 'HOST 1'] }, tone), 'DIRECT')
  assert.equal(aliveMember({ outbounds: ['SOCKS5 1', 'REJECT'] }, tone), 'REJECT')
  assert.equal(aliveMember({ outbounds: ['REJECT', 'HOST 1'], health_check: true }, tone), 'HOST 1')
  assert.equal(aliveMember({ outbounds: ['SOCKS5 1', 'REJECT'], health_check: true }, tone), undefined)
  assert.equal(aliveMember({ outbounds: [] }, tone), undefined)
})
