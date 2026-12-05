// Checks of the stand "latency": curl directly and through the router, then the stages of
// Tools → Latency by stage, printed as a benchmark.
import { pathToFileURL } from 'node:url'

const { check, docker, finish, signIn, stateOf, waitFor } = await import(pathToFileURL(process.env.STAND_LIB).href)
const [container, address, socksAddress] = process.argv.slice(2)
const runs = Number(process.env.LATENCY_RUNS || 10)
const limit = Number(process.env.LATENCY_LIMIT || 15)
const socksDelay = Number(process.env.LATENCY_SOCKS_DELAY || 40)
const serverDelay = 50
const format = '%{time_namelookup} %{time_connect} %{time_appconnect} %{time_starttransfer} %{time_total} %{http_code}\\n'
const stages = ['connect', 'tls', 'wait', 'transfer']

function median(values) {
  const sorted = [...values].sort((left, right) => left - right)
  const middle = Math.floor(sorted.length / 2)
  return sorted.length % 2 ? sorted[middle] : (sorted[middle - 1] + sorted[middle]) / 2
}

function ms(value) {
  return `${value.toFixed(1)} ms`.padStart(10)
}

// NOTE: Through a proxy curl counts its connection to the proxy as "connect" and the CONNECT
// with the TLS handshake as "appconnect": only the first byte and the total compare directly.
function curl(url, proxy) {
  const command = `for index in $(seq ${runs}); do curl -s -o /dev/null --cacert /secrets/cert.pem ` +
    `${proxy ? `--noproxy '' -x http://${proxy} ` : "--noproxy '*' "}-w '${format}' ${url}; done`
  const output = docker('run', '--rm', '--network', 'proximity-stand', '-v', `${process.env.STAND_SECRETS}:/secrets:ro`,
    '--entrypoint', 'sh', process.env.STAND_CURL_IMAGE || 'curlimages/curl', '-c', command)
  const rows = output.trim().split('\n').map((line) => line.trim().split(' ')).filter((fields) => fields.length === 6)
  const good = rows.filter((fields) => fields[5] === '200').map((fields) => fields.slice(0, 5).map((value) => Number(value) * 1000))
  if (!good.length) return { ok: false, output }
  return { ok: good.length === rows.length && rows.length === runs, dns: median(good.map((row) => row[0])),
    connect: median(good.map((row) => row[1] - row[0])), tls: median(good.map((row) => row[2] ? row[2] - row[1] : 0)),
    firstByte: median(good.map((row) => row[3])), total: median(good.map((row) => row[4])) }
}

function summary(list) {
  const good = list.filter((run) => !run.error)
  const result = { ok: good.length === list.length && good.length > 0, total: median(good.map((run) => run.total)),
    dialed: good.every((run) => run.dialed), status: good[0]?.status, size: good[0]?.size, error: list.find((run) => run.error)?.error }
  for (const stage of stages) result[stage] = median(good.map((run) => run[stage]))
  return result
}

function print(title, rows) {
  console.log(`\n${title}`)
  console.log(`${'way'.padEnd(22)}${stages.map((stage) => stage.padStart(10)).join('')}${'total'.padStart(10)}`)
  for (const [label, row] of rows) {
    console.log(`${label.padEnd(22)}${stages.map((stage) => ms(row[stage] || 0)).join('')}${ms(row.total || 0)}`)
  }
  console.log('')
}

async function prepare() {
  const client = await signIn(container)
  await client.call('POST', '/api/outbounds', { type: 'socks5', enabled: true, autostart: true,
    socks5: { server: socksAddress, port: 1080 } })
  await client.call('POST', '/api/routes', { id: 'Slow', directive: 'DOMAIN-SUFFIX', target: 'SOCKS5 1', enabled: true,
    params: ['slow.latency.test'] })
  check('outbound is up', Boolean(await waitFor(async () => (await stateOf(client, 'outbounds', 'SOCKS5 1')).state === 'up', 60)))
  check('route is applied', Boolean(await waitFor(async () =>
    (await client.call('GET', '/api/router/config')).config.includes('slow.latency.test'), 20)))
  return client
}

async function timing(client, url, count = 5) {
  return client.call('POST', '/api/tools/timing', { url, count })
}

function way(result, id) {
  return summary(result.outbounds.find((item) => item.id === id)?.runs || [])
}

async function checkCurl() {
  const url = `https://web.latency.test:8443/delay/${serverDelay}`
  const direct = curl(url)
  const proxied = curl(url, `${address}:7899`)
  check('curl directly', direct.ok, direct.output)
  check('curl through the router', proxied.ok, proxied.output)
  if (!direct.ok || !proxied.ok) return null
  console.log(`\ncurl ${url}, median of ${runs}`)
  console.log(`${''.padEnd(22)}${'dns'.padStart(10)}${'connect'.padStart(10)}${'tls'.padStart(10)}${'first byte'.padStart(12)}` +
    `${'total'.padStart(10)}`)
  for (const [label, row] of [['directly', direct], ['through Proximity', proxied]]) {
    console.log(`${label.padEnd(22)}${ms(row.dns)}${ms(row.connect)}${ms(row.tls)}${ms(row.firstByte).padStart(12)}${ms(row.total)}`)
  }
  const overhead = proxied.total - direct.total
  check(`router adds less than ${limit} ms`, overhead < limit, `${overhead.toFixed(1)} ms`)
  check('server delay is in the first byte', direct.firstByte >= serverDelay && proxied.firstByte >= serverDelay)
  return proxied
}

async function checkTiming(client, proxied) {
  const web = await timing(client, `https://web.latency.test:8443/delay/${serverDelay}`)
  const route = summary(web.route.runs)
  const direct = way(web, 'DIRECT')
  const socks = way(web, 'SOCKS5 1')
  print(`Latency by stage: ${web.url}, median of ${web.count}`, [[`route ${web.route.name}`, route], ['DIRECT', direct],
    ['SOCKS5 1', socks]])
  check('router DNS answer', web.addresses.length > 0 && !web.problem, JSON.stringify(web.addresses))
  check('default route goes direct', web.route.name === 'Everything else' && web.route.chain.join() === 'DIRECT',
    JSON.stringify(web.route.chain))
  check('every way answers', route.ok && direct.ok && socks.ok, route.error || direct.error || socks.error)
  check('router reports its connections', route.dialed && direct.dialed && socks.dialed)
  check('server delay is in the wait', route.wait >= serverDelay && route.wait < serverDelay + limit, ms(route.wait))
  check('TLS handshake is apart', route.tls > 0 && route.tls < limit, ms(route.tls))
  check('direct connect is quick', direct.connect < limit, ms(direct.connect))
  check('far proxy delay is in the connect', socks.connect >= socksDelay && socks.connect < socksDelay + limit, ms(socks.connect))
  check('stages add up', Math.abs(route.connect + route.tls + route.wait + route.transfer - route.total) < 2, ms(route.total))
  if (proxied) {
    check('tool agrees with curl', Math.abs(route.total - proxied.total) < limit, `${ms(route.total)} vs ${ms(proxied.total)}`)
  }

  const slow = await timing(client, `https://slow.latency.test:8443/delay/${serverDelay}`, 3)
  const slowRoute = summary(slow.route.runs)
  print(`Latency by stage: ${slow.url}, median of ${slow.count}`, [[`route ${slow.route.name}`, slowRoute]])
  check('route "Slow" goes through SOCKS5 1', slow.route.name === 'Slow' && slow.route.chain.join() === 'SOCKS5 1',
    JSON.stringify(slow.route))
  check('route pays the far proxy delay', slowRoute.ok && slowRoute.connect >= socksDelay, ms(slowRoute.connect || 0))

  const foreign = await timing(client, `https://other.latency.test:8443/delay/${serverDelay}`, 1)
  const noted = foreign.outbounds.find((item) => item.id === 'DIRECT')?.runs[0]
  check('trusted certificate has no note', web.route.runs.every((run) => run.untrusted === ''), web.route.runs[0]?.untrusted)
  check('certificate of another name is a note, the run is measured', Boolean(noted) && !noted.error && noted.status === 200 &&
    noted.wait >= serverDelay && /not other\.latency\.test$/.test(noted.untrusted), JSON.stringify(noted))

  const size = 4000000
  const bulk = await timing(client, `http://web.latency.test:8080/bytes/${size}`, 3)
  const bulkRoute = summary(bulk.route.runs)
  check('plain HTTP: no TLS stage, whole body', bulkRoute.ok && bulkRoute.tls === 0 && bulkRoute.size === size &&
    bulkRoute.transfer > 0, JSON.stringify(bulkRoute))

  const closed = await timing(client, 'http://web.latency.test:8081/', 1)
  check('closed port is reported', closed.route.runs[0]?.error !== '' && closed.outbounds.every((item) => item.runs[0]?.error),
    closed.route.runs[0]?.error)
  let refused = ''
  try {
    await timing(client, 'ftp://web.latency.test/', 1)
  } catch (error) {
    refused = error.message
  }
  check('only HTTP and HTTPS', /\(400\).*unexpected scheme 'ftp'/.test(refused), refused)
}

const client = await prepare()
const proxied = await checkCurl()
await checkTiming(client, proxied)
finish()
