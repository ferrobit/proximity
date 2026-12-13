import { reactive } from 'vue'

export const metrics = reactive({ total: 0, server: 0 })
export const session = reactive({ user: '', role: 'anonymous', level: 0, version: '', anonymous_dashboard: true, setup: false, host_network: false, loaded: false })
export const events = { unauthorized: () => {}, restarted: () => {} }

let instance = ''

// NOTE: The server sends a new value after every start; a change means that the page is stale.
function checkInstance(response) {
  const current = response.headers.get('X-Proximity-Instance') || ''
  if (current && instance && current !== instance) {
    events.restarted()
  }
  instance = current || instance
}

async function request(method, path, body, quiet) {
  const started = performance.now()
  const options = { method, headers: { 'X-Requested-With': 'proximity' }, credentials: 'same-origin' }
  if (body instanceof Blob) {
    options.headers['Content-Type'] = 'application/octet-stream'
    options.body = body
  } else if (body !== undefined) {
    options.headers['Content-Type'] = 'application/json'
    options.body = JSON.stringify(body)
  }
  const response = await fetch(path, options)
  checkInstance(response)
  let data = null
  try {
    data = await response.json()
  } catch (error) {
    data = null
  }
  if (!quiet) {
    metrics.total = performance.now() - started
    metrics.server = Number(response.headers.get('X-Proximity-Time') || 0)
  }
  if (!response.ok) {
    if (response.status === 401 && path !== '/api/login') {
      events.unauthorized()
    }
    throw new Error((data && data.error) || `request failed (${response.status})`)
  }
  return data
}

// NOTE: A file from the server (the report) comes as it is, not as JSON; its name is in
// Content-Disposition.
async function download(path) {
  const response = await fetch(path, { headers: { 'X-Requested-With': 'proximity' }, credentials: 'same-origin' })
  checkInstance(response)
  if (!response.ok) {
    let data = null
    try {
      data = await response.json()
    } catch (error) {
      data = null
    }
    if (response.status === 401) {
      events.unauthorized()
    }
    throw new Error((data && data.error) || `request failed (${response.status})`)
  }
  const match = /filename="([^"]+)"/.exec(response.headers.get('Content-Disposition') || '')
  return { blob: await response.blob(), name: match ? match[1] : 'proximity-download' }
}

export const api = {
  get: (path, quiet) => request('GET', path, undefined, quiet),
  download,
  post: (path, body) => request('POST', path, body === undefined ? {} : body),
  // NOTE: A file goes as it is, not as JSON: the body of a static site (up to 64 MB).
  upload: (path, blob) => request('POST', path, blob),
  put: (path, body) => request('PUT', path, body),
  remove: (path) => request('DELETE', path)
}

export async function loadSession() {
  Object.assign(session, await api.get('/api/session', true), { loaded: true })
}

export const canEdit = () => session.level >= 2
export const isAdmin = () => session.level >= 3
export const id = (value) => encodeURIComponent(value)
