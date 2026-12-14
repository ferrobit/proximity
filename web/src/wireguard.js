const amneziaPattern = /^\s*(jc|jmin|jmax|s[1-4]|h[1-4]|i[1-5]|j[1-3]|itime)\s*=/i

// The keys of AmneziaWG in a configuration, as written: plain WireGuard does not know them.
export function amneziaKeys(text) {
  const result = []
  for (const line of String(text || '').split('\n')) {
    const found = line.replace(/[#;].*$/, '').match(amneziaPattern)
    if (found && !result.some((key) => key.toLowerCase() === found[1].toLowerCase())) result.push(found[1])
  }
  return result
}

// The Endpoint of the first peer, or ''.
export function endpointOf(text) {
  const found = String(text || '').match(/^\s*Endpoint\s*=\s*([^\s#;]+)/mi)
  return found ? found[1] : ''
}
