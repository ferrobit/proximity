// Network helpers of the stands: one-time codes and HTTP requests to the "Internet" of a stand
// (echo/server.py answers with the address of its client) directly, through an HTTP proxy or
// through a SOCKS5 proxy, with the time of every stage. Used on the host and in a Node
// container of a stand (latency/measure.mjs).
import { createHmac } from 'node:crypto'
import net from 'node:net'

const alphabet = 'ABCDEFGHIJKLMNOPQRSTUVWXYZ234567'
const step = 30

export function totp(key, time = Date.now()) {
  const bits = key.toUpperCase().replace(/=+$/, '').split('').map((letter) => alphabet.indexOf(letter).toString(2).padStart(5, '0')).join('')
  const secret = Buffer.from(bits.match(/.{8}/g).map((byte) => parseInt(byte, 2)))
  const counter = Buffer.alloc(8)
  counter.writeBigUInt64BE(BigInt(Math.floor(time / 1000 / step)))
  const digest = createHmac('sha1', secret).update(counter).digest()
  const offset = digest[digest.length - 1] & 0x0f
  return String((digest.readUInt32BE(offset) & 0x7fffffff) % 1000000).padStart(6, '0')
}

// NOTE: Waits for the start of the next period when less than "margin" seconds are left.
export async function freshPeriod(margin = 5) {
  const left = step - (Date.now() / 1000) % step
  if (left < margin) await new Promise((resolve) => setTimeout(resolve, (left + 1) * 1000))
}

// request({host, port, via, proxy, timeout}): "via" is "direct", "http" or "socks5"; "proxy" is
// "address:port" of the proxy. Result: {body, connect, first, total} in milliseconds.
export function request({ host, port = 80, via = 'direct', proxy = '', timeout = 10000 }) {
  return new Promise((resolve, reject) => {
    const started = performance.now()
    const [proxyHost, proxyPort] = proxy.split(':')
    const socket = via === 'direct' ? net.connect(port, host) : net.connect(Number(proxyPort), proxyHost)
    const result = { body: '', connect: 0, first: 0, total: 0 }
    let stage = via === 'socks5' ? 'greeting' : 'response'
    let data = Buffer.alloc(0)
    const elapsed = () => Math.round((performance.now() - started) * 100) / 100
    const ask = () => {
      const target = via === 'http' ? `http://${host}:${port}/` : '/'
      socket.write(`GET ${target} HTTP/1.0\r\nHost: ${host}\r\n\r\n`)
    }
    socket.setNoDelay(true)
    socket.setTimeout(timeout, () => socket.destroy(new Error(`timed out after ${timeout} ms`)))
    socket.on('connect', () => {
      result.connect = elapsed()
      if (via === 'socks5') socket.write(Buffer.from([5, 1, 0]))
      else ask()
    })
    socket.on('data', (chunk) => {
      data = Buffer.concat([data, chunk])
      if (stage === 'greeting' && data.length >= 2) {
        if (data[1] !== 0) return socket.destroy(new Error(`SOCKS5 method refused (${data[1]})`))
        stage = 'connect'
        data = Buffer.alloc(0)
        const address = host.split('.').map(Number)
        socket.write(Buffer.from([5, 1, 0, 1, ...address, port >> 8, port & 0xff]))
      } else if (stage === 'connect' && data.length >= 10) {
        if (data[1] !== 0) return socket.destroy(new Error(`SOCKS5 connect refused (${data[1]})`))
        stage = 'response'
        data = data.subarray(10)
        ask()
      } else if (stage === 'response' && !result.first && data.length) {
        result.first = elapsed()
      }
    })
    socket.on('error', reject)
    socket.on('end', () => {
      result.total = elapsed()
      const text = data.toString()
      const status = text.split('\r\n')[0]
      if (!/^HTTP\/1\.[01] 200/.test(status)) return reject(new Error(`unexpected answer '${status}'`))
      result.body = text.split('\r\n\r\n').slice(1).join('\r\n\r\n').trim()
      resolve(result)
    })
  })
}

export async function exitOf(options) {
  try {
    return (await request(options)).body
  } catch (error) {
    return `error: ${error.message}`
  }
}
