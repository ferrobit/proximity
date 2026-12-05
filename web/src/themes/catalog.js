import { designGroups, designThemes } from './design.js'
import { convertTheme, defaultPrimary, parseJsonc, raiseSider, resolveTheme } from './vscode.js'

export const standardThemes = [
  { file: 'light_modern.json', name: 'Light Modern', type: 'light' },
  { file: 'dark_modern.json', name: 'Dark Modern', type: 'dark' },
  { file: '2026-light.json', name: 'Light 2026', type: 'light' },
  { file: '2026-dark.json', name: 'Dark 2026', type: 'dark' },
  { file: 'light_plus.json', name: 'Light+', type: 'light' },
  { file: 'dark_plus.json', name: 'Dark+', type: 'dark' },
  { file: 'light_vs.json', name: 'Light (Visual Studio)', type: 'light' },
  { file: 'dark_vs.json', name: 'Dark (Visual Studio)', type: 'dark' },
  { file: 'hc_light.json', name: 'Light High Contrast', type: 'hcLight' },
  { file: 'hc_black.json', name: 'Dark High Contrast', type: 'hcDark' }
]

export const arcThemes = [
  { file: 'arc-plus.json', name: 'Arc+', type: 'dark' },
  { file: 'arc-plus-light.json', name: 'Arc+ (Light)', type: 'light' },
  { file: 'arc-dark-monochrome.json', name: 'Arc+ (Dark Monochrome)', type: 'dark' }
]

export const themeCategories = [
  { key: 'design', title: 'Design systems' },
  { key: 'community', title: 'Community palettes' },
  { key: 'social', title: 'Social networks' },
  { key: 'editor', title: 'Code editors' }
]

export const themeGroups = [
  { key: 'proximity', title: 'Proximity' },
  ...designGroups,
  { key: 'vscode', title: 'Visual Studio Code', category: 'editor', source: 'https://github.com/microsoft/vscode', license: 'MIT' },
  { key: 'arc-plus', title: 'Arc+', category: 'editor', source: 'https://github.com/phil-harmoniq/arc-plus', license: 'MIT' },
  { key: 'custom', title: 'Loaded' }
]

// NOTE: The page of the built-in dark theme is black; its side menu is a lighter shade of the header color.
const darkSider = raiseSider({
  sider: '#143543', layout: '#000000', text: '#ffffff', primary: defaultPrimary, border: '#265565', itemText: '#ffffffbf',
  hoverText: '#ffffff', selectedText: '#ffffff', selected: defaultPrimary, hover: '#ffffff17'
})

export const proximityThemes = [
  { id: 'system', name: 'System', group: 'proximity', system: true },
  { id: 'light', name: 'Light', group: 'proximity', dark: false, token: { colorPrimary: defaultPrimary }, components: {}, chrome: {}, syntax: {} },
  {
    id: 'dark', name: 'Dark', group: 'proximity', dark: true, token: { colorPrimary: defaultPrimary },
    components: { Menu: darkSider.menu, Layout: { colorBgHeader: darkSider.sider, colorBgTrigger: darkSider.sider } },
    chrome: {
      sider: darkSider.sider, siderBorder: darkSider.border, siderAccent: darkSider.accent, siderTrigger: darkSider.sider,
      siderTriggerText: darkSider.menu.colorItemText
    },
    syntax: {}
  }
]

export function bundledThemes(group, entries, texts) {
  const files = Object.fromEntries(Object.entries(texts).map(([name, text]) => [name.split('/').pop(), parseJsonc(text)]))
  return entries.map((entry) => {
    const source = resolveTheme(entry.file, files)
    return convertTheme({ ...source, type: source.type || entry.type }, { id: `${group}:${entry.file.replace(/\.json$/, '')}`, name: entry.name, group })
  })
}

export function loadCatalog() {
  const vscode = import.meta.glob('./vscode/*.json', { query: '?raw', import: 'default', eager: true })
  const arc = import.meta.glob('./arc-plus/*.json', { query: '?raw', import: 'default', eager: true })
  return [...proximityThemes, ...designThemes(), ...bundledThemes('vscode', standardThemes, vscode), ...bundledThemes('arc-plus', arcThemes, arc)]
}
