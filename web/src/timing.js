export const stages = [
  { key: 'connect', label: 'Connect', color: '#2a78d6', hint: 'the router reaches the target through the way out' },
  { key: 'tls', label: 'TLS', color: '#8f5bd6', hint: 'TLS handshake with the target' },
  { key: 'wait', label: 'Wait', color: '#eda100', hint: 'from the request to the first byte of the answer' },
  { key: 'transfer', label: 'Transfer', color: '#1baf7a', hint: 'the rest of the answer' }
]

export function median(values) {
  if (!values.length) return 0
  const sorted = [...values].sort((left, right) => left - right)
  const middle = Math.floor(sorted.length / 2)
  return sorted.length % 2 ? sorted[middle] : (sorted[middle - 1] + sorted[middle]) / 2
}

export function summarize(runs, error = '') {
  const good = (runs || []).filter((run) => !run.error)
  const failed = (runs || []).length - good.length
  if (!good.length) {
    return { ok: false, runs: (runs || []).length, failed, error: error || runs?.find((run) => run.error)?.error || 'no runs' }
  }
  const totals = good.map((run) => run.total)
  const result = {
    ok: true, runs: runs.length, failed, error: failed ? runs.find((run) => run.error).error : '',
    dialed: good.every((run) => run.dialed), status: good[good.length - 1].status, size: good[good.length - 1].size,
    untrusted: good.find((run) => run.untrusted)?.untrusted || '',
    total: median(totals), min: Math.min(...totals), max: Math.max(...totals)
  }
  for (const stage of stages) result[stage.key] = median(good.map((run) => run[stage.key]))
  return result
}

export function timingRows(result) {
  if (!result) return []
  const route = { key: 'route', id: result.route.name || 'Route', route: true, chain: result.route.chain, rule: result.route.rule,
    ...summarize(result.route.runs) }
  return [route, ...result.outbounds.map((item) => ({ key: `outbound-${item.id}`, id: item.id, type: item.type, state: item.state,
    chosen: result.route.chain.includes(item.id), ...summarize(item.runs, item.error) }))]
}

export function stageSum(row) {
  return stages.reduce((sum, stage) => sum + (row[stage.key] || 0), 0)
}

// NOTE: These are notes and not errors: the request itself went through.
export function certificateNote(reason) {
  return `The container does not vouch for the certificate of the server: ${reason}. The times are measured all the same; ` +
    'a browser has a store of its own and may trust it.'
}

export function quicNote(reason) {
  const text = /deadline exceeded$/.test(reason) ? 'the target did not answer in time' : reason
  return `No QUIC answer through this outbound: ${text}. Many sites have no HTTP/3, and a proxy without UDP carries no QUIC; ` +
    'the TCP connection is what counts.'
}
