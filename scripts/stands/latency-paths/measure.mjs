// Runs in a Node container that shares the network of a stand box: sends HTTP requests over
// the given paths and prints the times of every request as JSON.
// Usage: node measure.mjs '<paths as JSON>' <samples>
//   path: {name, host, via: "direct" | "http" | "socks5", proxy: "address:port"}
import { request } from '../net.mjs'

const paths = JSON.parse(process.argv[2])
const samples = Number(process.argv[3] || 20)
const warmup = 2
const result = {}
for (const path of paths) {
  const times = []
  const errors = []
  for (let index = 0; index < warmup + samples; index++) {
    try {
      const time = await request({ ...path, timeout: 5000 })
      if (index >= warmup) times.push({ ...time, body: undefined, exit: time.body })
    } catch (error) {
      if (index >= warmup) errors.push(error.message)
    }
  }
  result[path.name] = { times, errors }
}
console.log(JSON.stringify(result))
