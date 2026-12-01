import { computed, reactive } from 'vue'
import { loadCatalog } from './catalog.js'
import { addThemes, libraryThemes, readLibrary, readSelection, removeTheme, writeSelection } from './library.js'
import { readThemeFiles } from './vscode.js'

const media = window.matchMedia ? window.matchMedia('(prefers-color-scheme: dark)') : null
const catalog = loadCatalog()

export const themeState = reactive({
  selected: readSelection(window.localStorage),
  library: readLibrary(window.localStorage),
  systemDark: media ? media.matches : false
})

if (media) media.addEventListener('change', (event) => { themeState.systemDark = event.matches })

export const themes = computed(() => [...catalog, ...libraryThemes(themeState.library)])

export const activeTheme = computed(() => {
  const id = themeState.selected === 'system' ? (themeState.systemDark ? 'dark' : 'light') : themeState.selected
  return themes.value.find((item) => item.id === id && !item.system) || themes.value.find((item) => item.id === 'light')
})

export function selectTheme(id) {
  themeState.selected = id
  writeSelection(window.localStorage, id)
}

export async function loadThemeFiles(fileList) {
  const entries = await Promise.all(Array.from(fileList).map(async (file) => ({ name: file.name, text: await file.text() })))
  const sources = readThemeFiles(entries)
  const ids = addThemes(window.localStorage, sources)
  themeState.library = readLibrary(window.localStorage)
  selectTheme(ids[ids.length - 1])
  return sources.map((source) => source.name)
}

export function deleteTheme(id) {
  removeTheme(window.localStorage, id)
  themeState.library = readLibrary(window.localStorage)
  if (themeState.selected === id) selectTheme('system')
}
