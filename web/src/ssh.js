const keyTypePattern = /^(ssh-|ecdsa-|sk-)/

// The first line that is not a host key, or ''. A line of ssh-keyscan or known_hosts starts with
// the host: the key type is the first or the second word, the key follows it.
export function hostKeyProblem(text) {
  const wrong = String(text || '').split('\n').map((line) => line.trim().split(/\s+/)).filter((fields) => fields[0])
    .find((fields) => !(keyTypePattern.test(fields[0]) && fields[1]) && !(keyTypePattern.test(fields[1] || '') && fields[2]))
  return wrong ? `'${wrong.join(' ').slice(0, 40)}': a key like ssh-ed25519 AAAA… expected` : ''
}

export function describeSSH(options, pinned) {
  if (!options) return ''
  const host = options.server.includes(':') ? `[${options.server}]` : options.server
  return `${options.username}@${host}:${options.port}${pinned && options.host_key ? ' (host key pinned)' : ''}`
}
