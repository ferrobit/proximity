import { convertTheme } from './vscode.js'

export const selectionKey = 'proximity-theme'
export const libraryKey = 'proximity-themes'
export const defaultSelection = 'system'

export function customId(name) {
  return 'custom:' + String(name).trim().toLowerCase().replace(/[^a-z0-9]+/g, '-').replace(/^-|-$/g, '')
}

export function readSelection(storage) {
  try {
    return storage.getItem(selectionKey) || defaultSelection
  } catch (error) {
    return defaultSelection
  }
}

export function writeSelection(storage, id) {
  try {
    storage.setItem(selectionKey, id)
  } catch (error) {
    return false
  }
  return true
}

export function readLibrary(storage) {
  try {
    const items = JSON.parse(storage.getItem(libraryKey) || '[]')
    return Array.isArray(items) ? items.filter((item) => item && item.id && item.source && typeof item.source === 'object') : []
  } catch (error) {
    return []
  }
}

function writeLibrary(storage, items) {
  try {
    storage.setItem(libraryKey, JSON.stringify(items))
  } catch (error) {
    throw new Error(`cannot store themes in the browser: ${error.message}`)
  }
}

export function addThemes(storage, sources) {
  const items = readLibrary(storage)
  const added = sources.map((source) => ({
    id: customId(source.name),
    name: source.name,
    source: { name: source.name, type: source.type, colors: source.colors, tokenColors: source.tokenColors }
  }))
  const ids = new Set(added.map((item) => item.id))
  writeLibrary(storage, [...items.filter((item) => !ids.has(item.id)), ...added])
  return added.map((item) => item.id)
}

export function removeTheme(storage, id) {
  writeLibrary(storage, readLibrary(storage).filter((item) => item.id !== id))
}

export function libraryThemes(items) {
  const result = []
  for (const item of items) {
    try {
      result.push(convertTheme(item.source, { id: item.id, name: item.name, group: 'custom' }))
    } catch (error) {
      continue
    }
  }
  return result
}
