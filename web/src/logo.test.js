import { test } from 'node:test'
import assert from 'node:assert/strict'
import { readFileSync } from 'node:fs'
import { logoColors, logoTone } from './logo.js'

const read = (path) => readFileSync(new URL(path, import.meta.url), 'utf8')
const colorsOf = (text) => [...new Set(text.match(/#[0-9a-f]{6}/g))].sort()

test('logoTone gives a light picture to a dark theme and a dark picture to a light theme', () => {
  assert.equal(logoTone(true), 'light')
  assert.equal(logoTone(false), 'dark')
  assert.equal(logoTone(undefined), 'dark')
})

test('logo pictures of the documents use the colors of the header logo', () => {
  for (const tone of ['dark', 'light']) {
    assert.deepEqual(colorsOf(read(`../../docs/images/logo-${tone}.svg`)), Object.values(logoColors[tone]).sort())
  }
})

test('logo pictures differ only in colors', () => {
  const shape = (name) => read(`../../docs/images/${name}.svg`).match(/<(rect|path|circle)[^>]*>/g).join('\n').replace(/#[0-9a-f]{6}/g, '#')
  assert.equal(shape('logo-light'), shape('logo-dark'))
  assert.equal(shape('logo-dark').split('\n').length, 5)
})

test('favicon holds both pictures and switches by the color scheme of the browser', () => {
  const [base, scheme] = read('../public/favicon.svg').split('@media (prefers-color-scheme: dark)')
  assert.deepEqual(colorsOf(base), Object.values(logoColors.dark).sort())
  assert.deepEqual(colorsOf(scheme), Object.values(logoColors.light).sort())
})
