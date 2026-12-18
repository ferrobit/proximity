import { test } from 'node:test'
import assert from 'node:assert/strict'
import { describeHosts, hostPattern, isText, normalizeHost, normalizeHosts, normalizePath, putFile, routeState, siteProblem, sortFiles, totalSize, uploadPath } from './sites.js'

test('normalizeHost drops scheme, port, path and trailing dot like the server', () => {
  const cases = { 'Example.test': 'example.test', 'http://a.test/path': 'a.test', 'a.test:80': 'a.test', '[::1]:443': '::1', '*.A.test.': '*.a.test', ' * ': '*', '': '' }
  for (const [source, expected] of Object.entries(cases)) assert.equal(normalizeHost(source), expected, source)
  assert.deepEqual(normalizeHosts(['A.test', 'a.test:8080', '', 'b.test']), ['a.test', 'b.test'])
  assert.deepEqual(normalizeHosts(undefined), [])
  assert.ok(hostPattern.test('*.a.test'))
  assert.ok(!hostPattern.test('bad host'))
})

test('normalizePath cleans like path.Clean and keeps the trailing slash', () => {
  const cases = { 'a/b': '/a/b', '/a//b/': '/a/b/', '/': '/', '*': '*', '/../x': '/x', '': '', './a/./b': '/a/b' }
  for (const [source, expected] of Object.entries(cases)) assert.equal(normalizePath(source), expected, source)
})

test('uploadPath keeps the place inside a picked folder', () => {
  assert.equal(uploadPath({ name: 'index.html', webkitRelativePath: '' }), '/index.html')
  assert.equal(uploadPath({ name: 'app.js', webkitRelativePath: 'site/js/app.js' }), '/js/app.js')
  assert.equal(uploadPath({ name: 'a.txt' }), '/a.txt')
  assert.equal(uploadPath({ name: 'logo.png' }, 'assets/img'), '/assets/img/logo.png')
  assert.equal(uploadPath({ name: 'app.js', webkitRelativePath: 'site/js/app.js' }, '/static/'), '/static/js/app.js')
  assert.equal(uploadPath({ name: 'a.txt' }, ' * '), '/a.txt')
})

test('putFile replaces the same path and keeps "*" last', () => {
  const files = [{ path: '*', hash: 'z' }, { path: '/b', hash: 'b' }]
  assert.deepEqual(putFile(files, { path: '/a', hash: 'a' }).map((item) => item.path), ['/a', '/b', '*'])
  assert.deepEqual(putFile(files, { path: '/b', hash: 'c' }), [{ path: '/b', hash: 'c' }, { path: '*', hash: 'z' }])
  assert.deepEqual(sortFiles([{ path: '*' }, { path: '/' }]).map((item) => item.path), ['/', '*'])
})

test('siteProblem reports what the server would refuse', () => {
  const sites = [
    { hosts: ['a.test'], files: [{ path: '/' }] },
    { hosts: [], files: [] },
    { hosts: ['bad host'], files: [] },
    { hosts: ['c.test'], files: [{ path: 'x' }] },
    { hosts: ['d.test'], files: [{ path: '/' }, { path: '/' }] }
  ]
  assert.deepEqual(sites.map((site) => siteProblem(site)), [
    '', '', "Invalid host 'bad host'", "Invalid path 'x'", "Duplicate path '/'"
  ])
})

test('describeHosts lists the first hosts', () => {
  assert.equal(describeHosts([]), 'no hosts')
  assert.equal(describeHosts(undefined), 'no hosts')
  assert.equal(describeHosts(['a.test', '*.a.test', 'b.test', 'c.test']), 'a.test, *.a.test, b.test +1')
  assert.equal(describeHosts(['a.test']), 'a.test')
})

test('totalSize and routeState summarize a site', () => {
  assert.equal(totalSize([{ size: 10 }, { size: 5 }, {}]), 15)
  assert.equal(totalSize(undefined), 0)
  assert.equal(routeState({}), 'none')
  assert.equal(routeState({ route: { off: true, enabled: false } }), 'off')
  assert.equal(routeState({ route: { enabled: true } }), 'on')
  assert.equal(routeState({ route: { enabled: false } }), 'waiting')
})

test('isText tells text from binary bodies', () => {
  assert.ok(isText(new TextEncoder().encode('<h1>Привет</h1>').buffer))
  assert.ok(!isText(new Uint8Array([0x89, 0x50, 0x4e, 0x47, 0, 1]).buffer))
  assert.ok(!isText(new Uint8Array([0xff, 0xfe, 0x41]).buffer))
})
