// Helpers of the static sites editor; the server checks the same rules (internal/config/static.go).

export const anyPath = '*'

// A host as a browser shows it: no scheme, port, path or trailing dot, lower case.
export function normalizeHost(text) {
  let host = String(text || '').trim().toLowerCase()
  const scheme = host.indexOf('://')
  if (scheme >= 0) host = host.slice(scheme + 3)
  host = host.split('/')[0]
  const bracket = /^\[([^\]]+)\](:\d+)?$/.exec(host)
  if (bracket) {
    host = bracket[1]
  } else if (/^[^:]+:\d+$/.test(host)) {
    host = host.split(':')[0]
  }
  return host.replace(/\.$/, '')
}

export function normalizeHosts(list) {
  const result = []
  for (const item of list || []) {
    const host = normalizeHost(item)
    if (host && !result.includes(host)) result.push(host)
  }
  return result
}

export const hostPattern = /^\*$|^(\*\.)?[a-z0-9_]([a-z0-9_.-]{0,251}[a-z0-9_])?$/

export function normalizePath(text) {
  const value = String(text || '').trim()
  if (value === anyPath || value === '') return value
  const trailing = value.endsWith('/')
  const parts = []
  for (const part of value.split('/')) {
    if (part === '..') parts.pop()
    else if (part && part !== '.') parts.push(part)
  }
  const result = '/' + parts.join('/')
  return trailing && result !== '/' ? result + '/' : result
}

// A file picked one by one lands in the target folder ("/" when empty); a file of a picked folder
// keeps its place inside the folder, without the folder name itself.
export function uploadPath(file, folder) {
  const relative = file.webkitRelativePath || ''
  const parts = relative.split('/').filter(Boolean)
  const base = normalizePath(folder) === anyPath ? '/' : normalizePath(folder) || '/'
  return normalizePath(`${base}/${parts.length > 1 ? parts.slice(1).join('/') : file.name}`)
}

export function putFile(files, entry) {
  const result = files.filter((item) => item.path !== entry.path)
  result.push(entry)
  return sortFiles(result)
}

// "*" goes last: it answers what the other paths do not.
export function sortFiles(files) {
  return [...files].sort((left, right) => (left.path === anyPath) - (right.path === anyPath) || left.path.localeCompare(right.path))
}

// A site without hosts is allowed: it answers the routes that point to it by hand. A host that
// another site has is reported by the server.
export function siteProblem(site) {
  for (const host of site.hosts) {
    if (!hostPattern.test(host)) return `Invalid host '${host}'`
  }
  const paths = new Set()
  for (const file of site.files) {
    if (file.path !== anyPath && !file.path.startsWith('/')) return `Invalid path '${file.path}'`
    if (paths.has(file.path)) return `Duplicate path '${file.path}'`
    paths.add(file.path)
  }
  return ''
}

export function describeHosts(hosts) {
  const list = hosts || []
  if (!list.length) return 'no hosts'
  const shown = list.slice(0, 3).join(', ')
  return list.length > 3 ? `${shown} +${list.length - 3}` : shown
}

export function totalSize(files) {
  return (files || []).reduce((sum, file) => sum + (Number(file.size) || 0), 0)
}

// The provided route of a site: on, switched off by hand, off with the site, or none for a site
// that has only "*" or no hosts.
export function routeState(site) {
  if (!site.route) return 'none'
  if (site.route.off) return 'off'
  return site.route.enabled ? 'on' : 'waiting'
}

// A body that decodes as UTF-8 without replacement characters and has no NUL is edited as text.
export function isText(buffer) {
  const bytes = new Uint8Array(buffer)
  if (bytes.includes(0)) return false
  try {
    new TextDecoder('utf-8', { fatal: true }).decode(bytes)
    return true
  } catch (error) {
    return false
  }
}

export function saveBlob(blob, name) {
  const link = document.createElement('a')
  link.href = URL.createObjectURL(blob)
  link.download = name
  link.click()
  URL.revokeObjectURL(link.href)
}
