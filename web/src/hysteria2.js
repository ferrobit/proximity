// NOTE: Hysteria2 share links: hysteria2://password@host:port/?sni=…&obfs=salamander&obfs-password=…
// &insecure=1#name, also hy2://. The port may be a list of ranges (port hopping), "443,20000-30000",
// or come apart in mport; some clients add upmbps and downmbps.
const linkPattern = /^(?:hysteria2|hy2):\/\/(?:([^@/?#]*)@)?(\[[^\]]+\]|[^:/?#@]+)(?::([0-9,-]*))?\/?(?:\?([^#]*))?(?:#(.*))?$/i

export const portsPattern = /^\s*$|^\s*\d+(\s*-\s*\d+)?(\s*,\s*\d+(\s*-\s*\d+)?)*\s*$/

const decode = (text) => {
  try {
    return decodeURIComponent(text.replace(/\+/g, ' '))
  } catch (error) {
    return text
  }
}

const speed = (text) => {
  const value = parseInt(text, 10)
  return Number.isFinite(value) && value > 0 ? value : 0
}

const isRange = (text) => /[,-]/.test(text)

export function parseHysteria2(text) {
  const found = String(text || '').trim().match(linkPattern)
  if (!found) throw new Error('hysteria2:// or hy2:// link expected')
  const [, auth, host, portText, query, fragment] = found
  const params = new URLSearchParams(query || '')
  const options = {
    server: host.replace(/^\[|\]$/g, ''), port: 443, ports: '', password: auth ? decode(auth) : '',
    obfs: '', obfs_password: '', sni: params.get('sni') || params.get('peer') || '',
    skip_cert_verify: ['1', 'true'].includes(String(params.get('insecure')).toLowerCase()),
    up: speed(params.get('upmbps') || params.get('up')), down: speed(params.get('downmbps') || params.get('down'))
  }
  if (portText && isRange(portText)) {
    options.ports = portText
    options.port = parseInt(portText, 10)
  } else if (portText) {
    options.port = parseInt(portText, 10)
  }
  const hopping = params.get('mport') || params.get('ports')
  if (hopping && portsPattern.test(hopping)) options.ports = hopping.replace(/\s/g, '')
  if (!options.port || options.port > 65535) throw new Error(`Invalid port '${portText}'`)
  const obfs = (params.get('obfs') || '').toLowerCase()
  if (obfs && obfs !== 'none') {
    if (obfs !== 'salamander') throw new Error(`Unsupported obfuscation '${obfs}'`)
    options.obfs = obfs
    options.obfs_password = params.get('obfs-password') || ''
  }
  return { name: fragment ? decode(fragment).trim() : '', options }
}

// An ID from the name of a link: only the characters an ID may hold, up to 48.
export function idFrom(name) {
  return String(name || '').replace(/[^A-Za-z0-9 _.-]+/g, ' ').replace(/\s+/g, ' ').trim()
    .replace(/^[^A-Za-z0-9]+/, '').slice(0, 48).replace(/[ ]+$/, '')
}

export function describeHysteria2(options) {
  if (!options) return ''
  const host = options.server.includes(':') ? `[${options.server}]` : options.server
  return `${host}:${options.ports || options.port}${options.obfs ? ' (Salamander)' : ''}`
}
