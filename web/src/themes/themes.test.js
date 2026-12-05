import { test } from 'node:test'
import assert from 'node:assert/strict'
import { readFileSync, readdirSync } from 'node:fs'
import { arcThemes, bundledThemes, proximityThemes, standardThemes, themeCategories, themeGroups } from './catalog.js'
import { designGroups, designPalettes, designTheme, designThemes, readable, syntaxAccents } from './design.js'
import { addThemes, customId, libraryKey, libraryThemes, readLibrary, readSelection, removeTheme, selectionKey, writeSelection } from './library.js'
import {
  baseName, blend, contrast, convertTheme, defaultPrimary, distinct, formatColor, mixColors, parseColor, parseJsonc, pickPrimary,
  raiseSider, readThemeFiles, resolveTheme, saturation, scopeColor, syntaxColors, syntaxScopes
} from './vscode.js'

const folder = new URL('.', import.meta.url).pathname

function texts(group) {
  return Object.fromEntries(readdirSync(folder + group).filter((name) => name.endsWith('.json'))
    .map((name) => [name, readFileSync(`${folder}${group}/${name}`, 'utf8')]))
}

function ratio(first, second) {
  return contrast(parseColor(first), parseColor(second))
}

// NOTE: The limits are those of raiseSider; a color is rounded to a byte, so a hair is allowed.
function assertRaisedSider(theme, layout, name) {
  const menu = theme.components.Menu
  assert.equal(menu.colorItemBg, theme.chrome.sider, name)
  assert.equal(menu.colorSubItemBg, theme.chrome.sider, name)
  assert.equal(theme.chrome.siderTrigger, theme.chrome.sider, name)
  assert.equal(theme.chrome.siderTriggerText, menu.colorItemText, name)
  assert.ok(ratio(theme.chrome.sider, layout) >= 1.2, `${name} side bar`)
  assert.ok(ratio(theme.chrome.siderBorder, theme.chrome.sider) >= 1.28, `${name} side bar border`)
  assert.ok(ratio(menu.colorItemBgSelected, theme.chrome.sider) >= 1.28, `${name} selected item`)
  assert.ok(ratio(menu.colorItemBgHover, theme.chrome.sider) >= 1.08, `${name} hovered item`)
  assert.ok(ratio(menu.colorItemText, theme.chrome.sider) >= 4.4, `${name} item text`)
  assert.ok(ratio(menu.colorItemTextHover, theme.chrome.sider) >= 4.4, `${name} hovered item text`)
  assert.ok(ratio(menu.colorItemTextSelected, menu.colorItemBgSelected) >= 2.95, `${name} selected item text`)
  assert.ok(ratio(theme.chrome.siderAccent, menu.colorItemBgSelected) >= 2.95, `${name} accent`)
}

function memoryStorage(failWrite) {
  const items = {}
  return {
    items,
    getItem: (key) => (key in items ? items[key] : null),
    setItem: (key, value) => {
      if (failWrite) throw new Error('quota exceeded')
      items[key] = String(value)
    }
  }
}

const hex = /^#[0-9a-f]{6}$/

test('parseJsonc reads comments, trailing commas and strings', () => {
  assert.deepEqual(parseJsonc('\uFEFF{ // note\n "a": "x // y /* z */", /* block */ "b": [1, 2,], "c": "q\\"//",\n}'),
    { a: 'x // y /* z */', b: [1, 2], c: 'q"//' })
  assert.deepEqual(parseJsonc('[{"a": 1,}, ]'), [{ a: 1 }])
  assert.throws(() => parseJsonc('{ /* open'), /unterminated comment/)
  assert.throws(() => parseJsonc('{ "open'), /unterminated string/)
  assert.throws(() => parseJsonc('{ a: 1 }'), SyntaxError)
})

test('baseName drops folders of both kinds', () => {
  assert.equal(baseName('./themes/dark_plus.json'), 'dark_plus.json')
  assert.equal(baseName('C:\\themes\\x.json'), 'x.json')
})

test('resolveTheme merges the include chain', () => {
  const files = {
    'base.json': { name: 'Base', type: 'dark', colors: { a: '#000000', b: '#111111' }, tokenColors: [{ scope: 'comment', settings: { foreground: '#222222' } }] },
    'top.json': { include: './base.json', colors: { b: '#333333' }, tokenColors: [{ scope: 'string', settings: { foreground: '#444444' } }] }
  }
  const result = resolveTheme('top.json', files)
  assert.equal(result.name, 'Base')
  assert.equal(result.type, 'dark')
  assert.deepEqual(result.colors, { a: '#000000', b: '#333333' })
  assert.deepEqual(result.tokenColors.map((item) => item.scope), ['comment', 'string'])
  assert.equal(resolveTheme('plain.json', { 'plain.json': { colors: { a: '#000' }, tokenColors: 'x.tmTheme' } }).name, 'plain')
  assert.throws(() => resolveTheme('top.json', { 'top.json': files['top.json'] }), /'top.json' includes 'base.json', which is not loaded/)
  assert.throws(() => resolveTheme('none.json', {}), /file 'none.json' is not loaded/)
  assert.throws(() => resolveTheme('a.json', { 'a.json': { include: 'b.json' }, 'b.json': { include: 'a.json' } }), /include loop at 'a.json'/)
  assert.throws(() => resolveTheme('a.json', { 'a.json': [] }), /'a.json' is not a color theme/)
  assert.throws(() => resolveTheme('a.json', { 'a.json': { name: 'Empty' } }), /'a.json' has neither colors nor tokenColors/)
})

test('readThemeFiles finds root themes and package.json labels', () => {
  const base = { name: 'base.json', text: '{ "type": "light", "colors": { "editor.background": "#ffffff" } }' }
  const top = { name: 'top.json', text: '{ "name": "Top", "include": "base.json", "colors": {} }' }
  assert.deepEqual(readThemeFiles([base, top]).map((item) => item.name), ['Top'])
  const manifest = { name: 'package.json', text: JSON.stringify({ contributes: { themes: [
    { label: 'Pretty', uiTheme: 'vs-dark', path: './themes/top.json' },
    { label: '%localized%', uiTheme: 'hc-black', path: './themes/base.json' },
    { label: 'Missing', path: './themes/missing.json' }
  ] } }) }
  const result = readThemeFiles([manifest, base, top])
  assert.deepEqual(result.map((item) => [item.name, item.type]), [['Pretty', 'light'], ['base', 'light']])
  const untyped = { name: 'u.json', text: '{ "colors": { "a": "#000000" } }' }
  const typed = { name: 'package.json', text: '{ "contributes": { "themes": [{ "label": "U", "uiTheme": "hc-light", "path": "u.json" }] } }' }
  assert.equal(readThemeFiles([typed, untyped])[0].type, 'hcLight')
  assert.throws(() => readThemeFiles([{ name: 'package.json', text: '{ "contributes": { "themes": [] } }' }]), /package.json names no color theme/)
  assert.throws(() => readThemeFiles([{ name: 'bad.json', text: '{' }]), /cannot parse 'bad.json'/)
  assert.throws(() => readThemeFiles([]), /no color theme among the loaded files/)
})

test('colors parse, blend and compare', () => {
  assert.deepEqual(parseColor('#abc'), { r: 170, g: 187, b: 204, a: 1 })
  assert.deepEqual(parseColor('#ffffff80'), { r: 255, g: 255, b: 255, a: 128 / 255 })
  assert.equal(parseColor('red'), null)
  assert.equal(parseColor(undefined), null)
  assert.equal(formatColor(blend('#ffffff80', '#000000')), '#808080')
  assert.equal(formatColor(blend('#12345680', null)), '#123456')
  assert.equal(blend('nope', '#000000'), null)
  assert.equal(Math.round(contrast(parseColor('#ffffff'), parseColor('#000000'))), 21)
  assert.equal(saturation(parseColor('#808080')), 0)
  assert.equal(saturation(parseColor('#ff0000')), 1)
})

test('scopeColor takes the most specific simple selector', () => {
  const tokenColors = [
    { scope: 'string', settings: { foreground: '#111111' } },
    { scope: 'string.regexp, keyword', settings: { foreground: '#222222' } },
    { scope: ['source.go string.regexp'], settings: { foreground: '#333333' } },
    { scope: 'string', settings: { foreground: '#444444' } },
    { scope: 'comment', settings: { fontStyle: 'italic' } },
    { settings: { foreground: '#555555' } }
  ]
  assert.equal(scopeColor(tokenColors, 'string.regexp'), '#222222')
  assert.equal(scopeColor(tokenColors, 'string.quoted'), '#444444')
  assert.equal(scopeColor(tokenColors, 'keyword.control'), '#222222')
  assert.equal(scopeColor(tokenColors, 'comment'), null)
  assert.equal(scopeColor(tokenColors, 'stringy'), null)
  const syntax = syntaxColors(tokenColors, parseColor('#000000'))
  assert.equal(syntax.regex, '#222222')
  assert.equal(syntax.domain, '#444444')
  assert.equal(syntax.comment, undefined)
})

test('pickPrimary prefers vivid colors, then visible ones', () => {
  const background = parseColor('#202020')
  assert.equal(pickPrimary({ 'button.background': '#404040', 'statusBar.background': '#0277bd' }, background), '#0277bd')
  assert.equal(pickPrimary({ 'button.background': '#2a2a2a', 'activityBarBadge.background': '#d0d0d0' }, background), '#d0d0d0')
  assert.equal(pickPrimary({ 'button.background': '#252525' }, background), defaultPrimary)
})

test('convertTheme maps a dark theme', () => {
  const theme = convertTheme({
    name: 'Sample', type: 'dark',
    colors: {
      'editor.background': '#1e1e1e', foreground: '#cccccc', 'button.background': '#0e639c', 'sideBar.background': '#252526',
      'list.activeSelectionBackground': '#252526', 'list.inactiveSelectionBackground': '#37373d', 'list.hoverBackground': '#2a2d2e',
      'input.background': '#3c3c3c', 'titleBar.activeBackground': '#3c3c3c', 'titleBar.activeForeground': '#cccccc',
      'editorError.foreground': '#f14c4c', 'dropdown.border': '#ffffff20'
    },
    tokenColors: [{ scope: 'comment', settings: { foreground: '#6a9955' } }]
  }, { id: 'x', group: 'custom' })
  assert.equal(theme.dark, true)
  assert.equal(theme.name, 'Sample')
  assert.equal(theme.token.colorPrimary, '#0e639c')
  assert.equal(theme.token.colorBgContainer, '#1e1e1e')
  assert.equal(theme.token.colorBgLayout, '#252526')
  assert.equal(theme.token.colorError, '#f14c4c')
  assert.equal(theme.token.colorBorder, '#ffffff20')
  assert.equal(theme.token.colorTextLightSolid, undefined)
  assert.equal(theme.components.Input.colorBgContainer, '#3c3c3c')
  assertRaisedSider(theme, '#252526', 'Sample')
  assert.equal(theme.components.Menu.colorItemBgHover, '#2a2d2e')
  assert.equal(theme.components.Layout.colorBgHeader, theme.chrome.sider)
  assert.equal(theme.chrome.header, '#3c3c3c')
  assert.equal(theme.syntax.comment, '#6a9955')
})

test('convertTheme guesses the type and fills gaps', () => {
  const light = convertTheme({ name: 'Bare', colors: { 'editor.background': '#fafafa' }, tokenColors: [] })
  assert.equal(light.dark, false)
  assert.equal(light.token.colorPrimary, defaultPrimary)
  assert.match(light.components.Menu.colorItemBgSelected, /^#0e9f97[0-9a-f]{2}$/)
  assert.deepEqual(light.components.Input, {})
  assert.equal(light.chrome.sider, '#fafafa')
  assert.equal(light.chrome.siderBorder, undefined)
  assert.equal(light.chrome.siderAccent, undefined)
  const dark = convertTheme({ name: 'Night', colors: { 'editor.background': '#101010' } })
  assert.equal(dark.dark, true)
  assert.deepEqual(dark.syntax, {})
  assertRaisedSider(dark, '#101010', 'Night')
  assert.equal(dark.chrome.header, '#101010')
  const empty = convertTheme({ name: 'Empty', type: 'dark', colors: {} })
  assert.equal(empty.token.colorBgContainer, '#1e1e1e')
  const contrastDark = convertTheme({ name: 'HC', type: 'hcDark', colors: { 'editor.background': '#000000' } })
  assert.equal(contrastDark.token.colorPrimary, '#f38518')
  assert.equal(contrastDark.token.colorBorder, '#6fc3df')
  assert.equal(contrastDark.chrome.sider, '#000000')
  assert.equal(contrastDark.chrome.siderBorder, '#6fc3df')
  assert.equal(contrastDark.chrome.siderAccent, undefined)
  const pale = convertTheme({ name: 'Pale', type: 'dark', colors: { 'editor.background': '#21252b', 'activityBarBadge.background': '#d7dae0' } })
  assert.equal(pale.token.colorPrimary, '#d7dae0')
  assert.equal(pale.token.colorTextLightSolid, '#21252b')
})

test('bundled themes convert completely', () => {
  const standard = bundledThemes('vscode', standardThemes, texts('vscode'))
  const arc = bundledThemes('arc-plus', arcThemes, texts('arc-plus'))
  const all = [...standard, ...arc]
  assert.equal(all.length, 13)
  assert.equal(new Set([...proximityThemes, ...all].map((item) => item.id)).size, 16)
  for (const [index, entry] of [...standardThemes, ...arcThemes].entries()) {
    const theme = all[index]
    assert.equal(theme.name, entry.name)
    assert.equal(theme.dark, /dark/i.test(entry.type), entry.name)
    for (const name of ['colorPrimary', 'colorBgContainer', 'colorBgLayout', 'colorBgElevated', 'colorTextBase']) {
      assert.match(theme.token[name], hex, `${entry.name} ${name}`)
    }
    for (const value of Object.values(theme.chrome)) assert.match(value, hex, entry.name)
    if (entry.type === 'dark') assertRaisedSider(theme, theme.token.colorBgLayout, entry.name)
    else assert.equal(theme.chrome.siderAccent, undefined, entry.name)
    assert.ok(Object.keys(theme.syntax).length >= 15, entry.name)
    for (const name of Object.keys(theme.syntax)) assert.ok(name in syntaxScopes)
  }
  const byName = Object.fromEntries(all.map((item) => [item.name, item]))
  assert.equal(byName['Arc+'].token.colorPrimary, '#0277bd')
  assert.equal(byName['Arc+ (Light)'].token.colorPrimary, '#0277bd')
  assert.equal(byName['Dark Modern'].token.colorPrimary, '#0078d4')
  assert.equal(byName['Dark High Contrast'].token.colorPrimary, '#f38518')
  assert.equal(byName['Dark+'].syntax.comment, '#6a9955')
})

test('library stores, replaces and removes loaded themes', () => {
  const storage = memoryStorage(false)
  assert.equal(readSelection(storage), 'system')
  assert.equal(writeSelection(storage, 'dark'), true)
  assert.equal(readSelection(storage), 'dark')
  assert.equal(storage.items[selectionKey], 'dark')
  const source = { name: 'My Theme!', type: 'dark', colors: { 'editor.background': '#000000' }, tokenColors: [], extra: 1 }
  assert.deepEqual(addThemes(storage, [source]), ['custom:my-theme'])
  assert.deepEqual(addThemes(storage, [{ ...source, type: 'light' }, { ...source, name: 'Other' }]), ['custom:my-theme', 'custom:other'])
  const items = readLibrary(storage)
  assert.deepEqual(items.map((item) => [item.id, item.source.type]), [['custom:my-theme', 'light'], ['custom:other', 'dark']])
  assert.equal(items[0].source.extra, undefined)
  const themes = libraryThemes([...items, { id: 'custom:broken', name: 'Broken', source: { colors: null, get type() { throw new Error('x') } } }])
  assert.deepEqual(themes.map((item) => [item.id, item.group]), [['custom:my-theme', 'custom'], ['custom:other', 'custom']])
  removeTheme(storage, 'custom:my-theme')
  assert.deepEqual(readLibrary(storage).map((item) => item.id), ['custom:other'])
  assert.equal(customId('  Ünïcode -- Name  '), 'custom:n-code-name')
})

test('library survives broken storage', () => {
  const storage = memoryStorage(true)
  storage.items[libraryKey] = '{ broken'
  assert.deepEqual(readLibrary(storage), [])
  storage.items[libraryKey] = '{"a": 1}'
  assert.deepEqual(readLibrary(storage), [])
  storage.items[libraryKey] = '[null, {"id": "x"}, {"id": "y", "source": {}}]'
  assert.deepEqual(readLibrary(storage).map((item) => item.id), ['y'])
  assert.equal(writeSelection(storage, 'dark'), false)
  assert.throws(() => addThemes(storage, [{ name: 'A', colors: {} }]), /cannot store themes in the browser: quota exceeded/)
  const failing = { getItem: () => { throw new Error('denied') } }
  assert.equal(readSelection(failing), 'system')
  assert.deepEqual(readLibrary(failing), [])
})

test('design palettes convert to complete readable themes', () => {
  const themes = designThemes()
  assert.equal(themes.length, designPalettes.length)
  assert.equal(new Set(themes.map((item) => item.id)).size, themes.length)
  const groups = new Set(designGroups.map((group) => group.key))
  const categories = new Set(themeCategories.map((category) => category.key))
  for (const group of designGroups) {
    assert.ok(categories.has(group.category), group.key)
    assert.ok(themes.some((item) => item.group === group.key), group.key)
  }
  for (const theme of themes) {
    assert.ok(groups.has(theme.group), theme.id)
    for (const [name, value] of Object.entries(theme.token)) {
      if (name.startsWith('color')) assert.match(value, hex, `${theme.id} ${name}`)
    }
    for (const name of ['header', 'headerText', 'headerMuted', 'sider', 'siderTrigger', 'siderTriggerText']) {
      assert.match(theme.chrome[name], hex, `${theme.id} ${name}`)
    }
    if (theme.dark) assertRaisedSider(theme, theme.token.colorBgLayout, theme.id)
    else assert.deepEqual([theme.chrome.siderBorder, theme.chrome.siderAccent, theme.chrome.siderTrigger], ['transparent', 'transparent', theme.chrome.header], theme.id)
    assert.deepEqual(Object.keys(theme.syntax).sort(), Object.keys(syntaxAccents).sort())
    const background = parseColor(theme.token.colorBgContainer)
    const text = parseColor(theme.token.colorTextBase)
    assert.equal(theme.dark, luminanceOf(background) < 0.2, theme.id)
    assert.ok(contrast(text, background) >= 4.5, `${theme.id} text contrast`)
    assert.ok(contrast(parseColor(theme.chrome.headerText), parseColor(theme.chrome.header)) >= 4.5, `${theme.id} header contrast`)
    const solid = parseColor(theme.token.colorTextLightSolid || '#ffffff')
    assert.ok(contrast(solid, parseColor(theme.token.colorPrimary)) >= 3, `${theme.id} primary contrast`)
    for (const [name, value] of Object.entries(theme.syntax)) {
      assert.match(value, hex)
      assert.ok(contrast(parseColor(value), background) >= (syntaxAccents[name] === 'comment' ? 2.4 : 3) - 0.01, `${theme.id} ${name}`)
    }
  }
  assert.ok(themeGroups.findIndex((group) => group.key === 'primer') < themeGroups.findIndex((group) => group.key === 'vscode'))
})

test('designTheme maps palette options', () => {
  const base = designPalettes.find((item) => item.group === 'x' && item.key === 'dim')
  const theme = designTheme(base)
  assert.equal(theme.id, 'x:dim')
  assert.equal(theme.components.Button.borderRadius, 999)
  assert.equal(theme.components.Menu.radiusItem, 20)
  assert.notEqual(theme.chrome.sider, '#15202b')
  assert.equal(theme.chrome.headerBorder, '#38444d')
  const day = designTheme(designPalettes.find((item) => item.group === 'x' && item.key === 'default'))
  assert.equal(day.chrome.sider, '#ffffff')
  assert.equal(day.components.Menu.colorItemBgSelected, formatColor(blend('#0f14191a', parseColor('#ffffff'))))
  const apple = designTheme(designPalettes.find((item) => item.group === 'apple' && item.dark))
  assert.equal(apple.chrome.sider, '#1c1c1e')
  assert.equal(apple.components.Menu.colorItemBgSelected, '#0a84ff')
  assert.equal(apple.components.Menu.colorItemTextSelected, '#ffffff')
  const plain = designTheme({ ...base, key: 'plain', font: '', buttonRadius: 0, menuRadius: 0, headerBorder: '', headerMuted: '', accents: null, primary: '#ffffff', onPrimary: '' })
  assert.deepEqual(plain.components.Button, {})
  assert.equal(plain.components.Menu.radiusItem, undefined)
  assert.equal(plain.token.fontFamily, undefined)
  assert.equal(plain.chrome.headerBorder, 'transparent')
  assert.equal(plain.chrome.headerMuted, plain.chrome.headerText)
  assert.equal(plain.token.colorTextLightSolid, '#15202b')
  assert.deepEqual(plain.syntax, {})
  const nord = designTheme({ ...designPalettes.find((item) => item.group === 'nord' && !item.dark), info: '', link: '' })
  assert.equal(nord.token.colorInfo, nord.token.colorPrimary)
  assert.equal(nord.token.colorLink, nord.token.colorPrimary)
})

test('built-in themes: the dark one has a raised side bar', () => {
  const [system, light, dark] = proximityThemes
  assert.deepEqual([system.id, light.id, dark.id], ['system', 'light', 'dark'])
  assert.equal(system.system, true)
  assert.deepEqual([light.components, light.chrome], [{}, {}])
  assert.equal(dark.dark, true)
  assertRaisedSider(dark, '#000000', 'Dark')
  assert.ok(ratio(dark.chrome.sider, '#000000') >= 1.5, 'the side bar stands out on the black page')
  assert.ok(ratio(dark.chrome.sider, '#0b1f2a') >= 1.2, 'the side bar differs from the header')
  assert.equal(dark.components.Menu.colorItemBgSelected, defaultPrimary)
  assert.equal(dark.components.Menu.colorItemTextSelected, '#ffffff')
  assert.equal(dark.components.Layout.colorBgHeader, dark.chrome.sider)
  assert.equal(dark.components.Layout.colorBgTrigger, dark.chrome.sider)
  for (const value of Object.values(dark.chrome)) assert.match(value, hex)
})

test('raiseSider lifts the side bar of a dark theme off the page', () => {
  assert.deepEqual(mixColors(parseColor('#000000'), parseColor('#ffffff'), 0.5), { r: 127.5, g: 127.5, b: 127.5, a: 1 })
  const page = parseColor('#101010')
  assert.deepEqual(distinct(parseColor('#404040'), page, parseColor('#ffffff'), 1.2), parseColor('#404040'))
  assert.ok(contrast(distinct(page, page, parseColor('#ffffff'), 1.2), page) >= 1.2)
  assert.deepEqual(distinct(page, page, page, 1.2), page)
  const bare = raiseSider({ sider: '#101010', layout: '#101010', text: '#e0e0e0', primary: '#3080ff' })
  const theme = { chrome: { sider: bare.sider, siderBorder: bare.border, siderAccent: bare.accent, siderTrigger: bare.sider,
    siderTriggerText: bare.menu.colorItemText }, components: { Menu: bare.menu } }
  assertRaisedSider(theme, '#101010', 'bare')
  assert.equal(bare.menu.colorItemText, '#e0e0e0')
  const tint = parseColor(bare.sider)
  assert.ok(tint.b > tint.r, 'the side bar takes a hint of the primary color')
  const kept = raiseSider({
    sider: '#303038', layout: '#101010', text: '#e0e0e0', primary: '#3080ff', border: '#ffffff40', itemText: '#555560',
    hoverText: '#ffffff', selectedText: '#101010', selected: '#3080ff', hover: '#ffffff20'
  })
  assert.equal(kept.sider, '#303038')
  assert.equal(kept.border, formatColor(blend('#ffffff40', '#303038')))
  assert.equal(kept.menu.colorItemBgSelected, '#3080ff')
  assert.equal(kept.menu.colorItemTextSelected, '#101010')
  assert.equal(kept.menu.colorItemTextHover, '#ffffff')
  assert.equal(kept.menu.colorItemBgHover, formatColor(blend('#ffffff20', '#303038')))
  assert.notEqual(kept.menu.colorItemText, '#555560')
  assert.ok(ratio(kept.menu.colorItemText, kept.sider) >= 4.4)
})

test('readable darkens faint accents toward the text color', () => {
  assert.equal(readable('#000000', '#ffffff', '#000000', 3), '#000000')
  const faint = readable('#ebcb8b', '#ffffff', '#2e3440', 3)
  assert.ok(contrast(parseColor(faint), parseColor('#ffffff')) >= 3)
  assert.notEqual(faint, '#ebcb8b')
  assert.equal(readable('bad', '#ffffff', '#000000', 3), null)
  assert.equal(readable('#ffffff', '#ffffff', '#ffffff', 3), '#ffffff')
})

function luminanceOf(color) {
  const linear = (channel) => {
    const value = channel / 255
    return value <= 0.03928 ? value / 12.92 : ((value + 0.055) / 1.055) ** 2.4
  }
  return 0.2126 * linear(color.r) + 0.7152 * linear(color.g) + 0.0722 * linear(color.b)
}
