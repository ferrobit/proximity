export const defaultPrimary = '#0e9f97'

export const syntaxScopes = {
  comment: ['comment'],
  ip: ['constant.language', 'constant.numeric'],
  mask: ['keyword.other.unit', 'keyword.operator', 'constant.numeric'],
  port: ['constant.numeric'],
  domain: ['string'],
  subdomain: ['entity.other.attribute-name', 'string'],
  wildcard: ['keyword.operator', 'keyword'],
  keyword: ['keyword.control', 'keyword'],
  regex: ['string.regexp', 'string'],
  number: ['constant.numeric'],
  option: ['variable.parameter', 'variable'],
  punctuation: ['punctuation', 'comment'],
  muted: ['comment'],
  error: ['invalid'],
  directive: ['storage.type', 'storage', 'keyword'],
  logic: ['keyword.operator.logical', 'keyword.operator', 'keyword'],
  target: ['entity.name.function', 'support.function'],
  key: ['support.type.property-name', 'meta.object-literal.key', 'variable'],
  string: ['string'],
  secret: ['markup.deleted', 'invalid'],
  tag: ['entity.name.tag'],
  pem: ['entity.name.type', 'support.class'],
  base64: ['constant.other', 'comment']
}

const uiTypes = { vs: 'light', 'vs-dark': 'dark', 'hc-black': 'hcDark', 'hc-light': 'hcLight' }
const contrastDefaults = {
  hcDark: { contrastBorder: '#6fc3df', contrastActiveBorder: '#f38518' },
  hcLight: { contrastBorder: '#0f4a85', contrastActiveBorder: '#006bbd' }
}
const includeDepth = 16
const mixSteps = 50
const siderTint = 0.5
const siderContrast = { surface: 1.22, border: 1.3, selected: 1.3, hover: 1.1, text: 4.5, selectedText: 3 }

export function parseJsonc(text) {
  const source = String(text).replace(/^﻿/, '')
  let result = ''
  let index = 0
  while (index < source.length) {
    const char = source[index]
    if (char === '"') {
      const end = stringEnd(source, index)
      result += source.slice(index, end)
      index = end
    } else if (char === '/' && source[index + 1] === '/') {
      while (index < source.length && source[index] !== '\n') index++
    } else if (char === '/' && source[index + 1] === '*') {
      const end = source.indexOf('*/', index + 2)
      if (end < 0) throw new Error('unterminated comment')
      index = end + 2
    } else if (char === '}' || char === ']') {
      result = result.replace(/,(\s*)$/, '$1') + char
      index++
    } else {
      result += char
      index++
    }
  }
  return JSON.parse(result)
}

function stringEnd(source, start) {
  let index = start + 1
  while (index < source.length) {
    if (source[index] === '\\') index += 2
    else if (source[index] === '"') return index + 1
    else index++
  }
  throw new Error('unterminated string')
}

export function baseName(path) {
  return String(path).split(/[\\/]/).pop()
}

export function resolveTheme(fileName, files) {
  const chain = []
  let current = baseName(fileName)
  while (current) {
    if (chain.length >= includeDepth || chain.some((item) => item.file === current)) {
      throw new Error(`include loop at '${current}'`)
    }
    if (!(current in files)) {
      throw new Error(chain.length ? `'${chain[chain.length - 1].file}' includes '${current}', which is not loaded` : `file '${current}' is not loaded`)
    }
    const document = files[current]
    if (!document || typeof document !== 'object' || Array.isArray(document)) {
      throw new Error(`'${current}' is not a color theme`)
    }
    chain.push({ file: current, document })
    current = document.include ? baseName(document.include) : ''
  }
  const result = { name: '', type: '', colors: {}, tokenColors: [] }
  for (const { document } of chain.reverse()) {
    result.name = typeof document.name === 'string' && document.name ? document.name : result.name
    result.type = typeof document.type === 'string' && document.type ? document.type : result.type
    Object.assign(result.colors, document.colors && typeof document.colors === 'object' ? document.colors : {})
    result.tokenColors.push(...(Array.isArray(document.tokenColors) ? document.tokenColors : []))
  }
  if (!Object.keys(result.colors).length && !result.tokenColors.length) {
    throw new Error(`'${baseName(fileName)}' has neither colors nor tokenColors`)
  }
  result.name = result.name || baseName(fileName).replace(/\.jsonc?$/i, '')
  return result
}

export function readThemeFiles(entries) {
  const files = {}
  for (const entry of entries) {
    try {
      files[baseName(entry.name)] = parseJsonc(entry.text)
    } catch (error) {
      throw new Error(`cannot parse '${baseName(entry.name)}': ${error.message}`)
    }
  }
  const manifest = files['package.json']
  const contributed = manifest && manifest.contributes && Array.isArray(manifest.contributes.themes) ? manifest.contributes.themes : null
  if (contributed) {
    const result = contributed.filter((item) => item && item.path && baseName(item.path) in files).map((item) => {
      const theme = resolveTheme(item.path, files)
      return { ...theme, name: item.label && !item.label.startsWith('%') ? item.label : theme.name, type: theme.type || uiTypes[item.uiTheme] || '' }
    })
    if (!result.length) throw new Error('package.json names no color theme among the loaded files')
    return result
  }
  const included = new Set(Object.values(files).filter((item) => item && item.include).map((item) => baseName(item.include)))
  const roots = Object.keys(files).filter((name) => name !== 'package.json' && !included.has(name))
  if (!roots.length) throw new Error('no color theme among the loaded files')
  return roots.map((name) => resolveTheme(name, files))
}

export function parseColor(value) {
  const match = /^#([0-9a-f]{3,4}|[0-9a-f]{6}|[0-9a-f]{8})$/i.exec(String(value || '').trim())
  if (!match) return null
  let digits = match[1]
  if (digits.length <= 4) digits = digits.split('').map((digit) => digit + digit).join('')
  const channel = (offset) => parseInt(digits.slice(offset, offset + 2), 16)
  return { r: channel(0), g: channel(2), b: channel(4), a: digits.length === 8 ? channel(6) / 255 : 1 }
}

export function formatColor(color) {
  return '#' + [color.r, color.g, color.b].map((channel) => Math.round(channel).toString(16).padStart(2, '0')).join('')
}

export function blend(color, base) {
  const top = typeof color === 'string' ? parseColor(color) : color
  const bottom = typeof base === 'string' ? parseColor(base) : base
  if (!top) return null
  if (!bottom || top.a >= 1) return { ...top, a: 1 }
  const mix = (name) => top[name] * top.a + bottom[name] * (1 - top.a)
  return { r: mix('r'), g: mix('g'), b: mix('b'), a: 1 }
}

export function luminance(color) {
  const linear = (channel) => {
    const value = channel / 255
    return value <= 0.03928 ? value / 12.92 : ((value + 0.055) / 1.055) ** 2.4
  }
  return 0.2126 * linear(color.r) + 0.7152 * linear(color.g) + 0.0722 * linear(color.b)
}

export function contrast(first, second) {
  const [light, dark] = [luminance(first), luminance(second)].sort((left, right) => right - left)
  return (light + 0.05) / (dark + 0.05)
}

export function saturation(color) {
  const channels = [color.r, color.g, color.b].map((channel) => channel / 255)
  const high = Math.max(...channels)
  const low = Math.min(...channels)
  const lightness = (high + low) / 2
  if (high === low) return 0
  return (high - low) / (1 - Math.abs(2 * lightness - 1))
}

export function mixColors(first, second, amount) {
  const mix = (name) => first[name] * (1 - amount) + second[name] * amount
  return { r: mix('r'), g: mix('g'), b: mix('b'), a: 1 }
}

export function distinct(color, base, ink, minimum) {
  let result = color
  for (let step = 1; step <= mixSteps && contrast(result, base) < minimum; step++) result = mixColors(color, ink, step / mixSteps)
  return result
}

// NOTE: A dark theme often paints the side bar with the color of the page. The side bar is lifted
// to a surface of its own with a hint of the primary color, gets a border, and its marks follow it.
export function raiseSider(source) {
  const layout = parseColor(source.layout)
  const text = parseColor(source.text)
  const primary = parseColor(source.primary)
  const sider = distinct(parseColor(source.sider), layout, mixColors(text, primary, siderTint), siderContrast.surface)
  const over = (value, fallback) => blend(value, sider) || fallback
  const selected = distinct(over(source.selected, sider), sider, primary, siderContrast.selected)
  const label = (value, background, minimum) => formatColor(distinct(over(value, text), background, text, minimum))
  return {
    sider: formatColor(sider),
    border: formatColor(distinct(over(source.border, sider), sider, text, siderContrast.border)),
    accent: formatColor(distinct(primary, selected, text, siderContrast.selectedText)),
    menu: {
      colorItemBg: formatColor(sider),
      colorSubItemBg: formatColor(sider),
      colorItemText: label(source.itemText, sider, siderContrast.text),
      colorItemTextHover: label(source.hoverText || source.itemText, sider, siderContrast.text),
      colorItemTextSelected: label(source.selectedText || source.primary, selected, siderContrast.selectedText),
      colorItemBgSelected: formatColor(selected),
      colorItemBgHover: formatColor(distinct(over(source.hover, sider), sider, text, siderContrast.hover))
    }
  }
}

function sameColor(first, second) {
  return Math.abs(first.r - second.r) + Math.abs(first.g - second.g) + Math.abs(first.b - second.b) < 12
}

function matchScope(selector, scope) {
  return scope === selector || scope.startsWith(selector + '.')
}

export function scopeColor(tokenColors, scope) {
  let result = null
  let weight = 0
  for (const entry of tokenColors) {
    const foreground = entry && entry.settings && entry.settings.foreground
    if (!foreground || !entry.scope) continue
    const selectors = (Array.isArray(entry.scope) ? entry.scope : String(entry.scope).split(','))
      .map((selector) => String(selector).trim()).filter((selector) => selector && !/\s/.test(selector))
    for (const selector of selectors) {
      const specificity = selector.split('.').length
      if (matchScope(selector, scope) && specificity >= weight) {
        result = foreground
        weight = specificity
      }
    }
  }
  return result
}

export function syntaxColors(tokenColors, background) {
  const result = {}
  for (const [name, scopes] of Object.entries(syntaxScopes)) {
    for (const scope of scopes) {
      const color = blend(scopeColor(tokenColors, scope), background)
      if (color) {
        result[name] = formatColor(color)
        break
      }
    }
  }
  return result
}

export function convertTheme(source, options = {}) {
  const type = source.type || ''
  const colors = { ...contrastDefaults[type], ...source.colors }
  const pick = (...names) => names.map((name) => colors[name]).find((value) => parseColor(value)) || null
  const editor = blend(pick('editor.background'), null)
  const dark = /^(dark|hcDark|hc-black|vs-dark)$/i.test(type) || (!/^(light|hcLight|hc-light|vs)$/i.test(type) && !!editor && luminance(editor) < 0.2)
  const background = editor || parseColor(dark ? '#1e1e1e' : '#ffffff')
  const opaque = (...names) => {
    const color = blend(pick(...names), background)
    return color ? formatColor(color) : null
  }
  const layout = opaque('panel.background', 'sideBar.background', 'editorGroupHeader.tabsBackground') || formatColor(background)
  const text = opaque('foreground', 'editor.foreground') || (dark ? '#cccccc' : '#333333')
  const primary = pickPrimary(colors, background)
  const flat = opaque('sideBar.background', 'activityBar.background') || layout
  const siderColor = parseColor(flat)
  const selection = ['list.activeSelectionBackground', 'list.inactiveSelectionBackground', 'editor.background']
    .map((name) => blend(colors[name], siderColor)).find((color) => color && !sameColor(color, siderColor))
  const raised = dark && !colors.contrastBorder ? raiseSider({
    sider: flat, layout, text, primary, border: pick('sideBar.border', 'panel.border', 'editorGroup.border'),
    itemText: pick('sideBar.foreground', 'foreground'), hoverText: pick('list.hoverForeground'),
    selectedText: pick('list.activeSelectionForeground', 'sideBar.foreground', 'foreground') || text,
    selected: selection ? formatColor(selection) : hexAlpha(primary, 0.25), hover: pick('list.hoverBackground')
  }) : null
  const sider = raised ? raised.sider : flat
  const header = opaque('titleBar.activeBackground', 'activityBar.background') || flat
  const headerText = opaque('titleBar.activeForeground', 'activityBar.foreground', 'foreground') || text
  const token = {
    colorPrimary: primary,
    colorBgBase: formatColor(background),
    colorTextBase: text,
    colorBgContainer: formatColor(background),
    colorBgLayout: layout,
    colorBgElevated: opaque('editorWidget.background', 'dropdown.background', 'menu.background') || formatColor(background)
  }
  const optional = {
    colorBorder: pick('contrastBorder', 'input.border', 'dropdown.border', 'panel.border'),
    colorBorderSecondary: pick('contrastBorder', 'editorGroup.border', 'panel.border', 'sideBar.border'),
    colorLink: pick('textLink.foreground'),
    colorError: pick('errorForeground', 'editorError.foreground'),
    colorWarning: pick('editorWarning.foreground', 'list.warningForeground'),
    colorInfo: pick('editorInfo.foreground'),
    colorSuccess: pick('testing.iconPassed', 'gitDecoration.addedResourceForeground', 'terminal.ansiGreen')
  }
  for (const [name, value] of Object.entries(optional)) {
    if (value) token[name] = name.startsWith('colorBorder') ? value : formatColor(blend(value, background))
  }
  const solid = [parseColor('#ffffff'), background, parseColor(text)]
    .sort((left, right) => contrast(right, parseColor(primary)) - contrast(left, parseColor(primary)))[0]
  if (contrast(parseColor('#ffffff'), parseColor(primary)) < 3) token.colorTextLightSolid = formatColor(solid)
  const input = opaque('input.background')
  const field = input ? { colorBgContainer: input } : {}
  const menu = raised ? raised.menu : {
    colorItemBg: sider,
    colorSubItemBg: sider,
    colorItemText: opaque('sideBar.foreground', 'foreground') || text,
    colorItemTextHover: opaque('list.hoverForeground', 'sideBar.foreground', 'foreground') || text,
    colorItemTextSelected: opaque('list.activeSelectionForeground', 'sideBar.foreground', 'foreground') || text,
    colorItemBgSelected: selection ? formatColor(selection) : hexAlpha(primary, 0.25)
  }
  const hover = opaque('list.hoverBackground')
  if (hover && !raised) menu.colorItemBgHover = hover
  const chrome = {
    header,
    headerText,
    headerStrong: headerText,
    headerMuted: opaque('titleBar.inactiveForeground', 'descriptionForeground') || headerText,
    sider,
    siderTrigger: raised ? sider : opaque('sideBarSectionHeader.background', 'activityBar.background') || header,
    siderTriggerText: raised ? menu.colorItemText : opaque('sideBarSectionHeader.foreground', 'activityBar.foreground', 'foreground') || text
  }
  const siderBorder = raised ? raised.border : dark ? opaque('contrastBorder') : null
  if (siderBorder) chrome.siderBorder = siderBorder
  if (raised) chrome.siderAccent = raised.accent
  return {
    id: options.id || '',
    name: options.name || source.name,
    group: options.group || '',
    dark,
    token,
    components: { Input: field, InputNumber: field, Select: field, Menu: menu, Layout: { colorBgHeader: sider, colorBgBody: layout, colorBgTrigger: header } },
    chrome,
    syntax: syntaxColors(source.tokenColors || [], background)
  }
}

function hexAlpha(color, alpha) {
  return color + Math.round(alpha * 255).toString(16).padStart(2, '0')
}

export function pickPrimary(colors, background) {
  const candidates = ['button.background', 'focusBorder', 'activityBarBadge.background', 'statusBar.background',
    'progressBar.background', 'textLink.foreground', 'activityBar.activeBorder', 'tab.activeBorderTop', 'contrastActiveBorder']
    .map((name) => blend(colors[name], background)).filter(Boolean)
  const vivid = candidates.find((color) => saturation(color) >= 0.3 && contrast(color, background) >= 1.6)
  if (vivid) return formatColor(vivid)
  const visible = candidates.find((color) => contrast(color, background) >= 2.5)
  return visible ? formatColor(visible) : defaultPrimary
}
