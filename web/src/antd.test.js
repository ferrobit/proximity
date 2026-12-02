import { test } from 'node:test'
import assert from 'node:assert/strict'
import { readdirSync, readFileSync } from 'node:fs'
import { components } from './antd.js'

const source = new URL('.', import.meta.url)

function registered(list) {
  const names = new Set()
  const app = {
    component(name) { names.add(name); return app },
    directive() { return app },
    use() { return app },
    provide() { return app },
    config: { globalProperties: {} }
  }
  for (const component of list) component.install(app)
  return names
}

function tags() {
  const result = new Set()
  for (const path of readdirSync(source, { recursive: true })) {
    if (!path.endsWith('.vue')) continue
    for (const [, tag] of readFileSync(new URL(path, source), 'utf8').matchAll(/<a-([a-z-]+)/g)) {
      result.add('A' + tag.split('-').map((part) => part[0].toUpperCase() + part.slice(1)).join(''))
    }
  }
  return result
}

test('every Ant Design tag of the templates has its component registered', () => {
  const names = registered(components)
  const used = tags()
  assert.ok(used.size > 40)
  assert.deepEqual([...used].filter((name) => !names.has(name)), [])
})

test('every registered Ant Design component is used by a template', () => {
  const used = tags()
  const unused = components.filter((component) => ![...registered([component])].some((name) => used.has(name)))
  assert.deepEqual(unused.map((component) => component.name), [])
})
