import { readdirSync, readFileSync, statSync, writeFileSync } from 'node:fs'
import { join } from 'node:path'
import { fileURLToPath } from 'node:url'
import { gzipSync } from 'node:zlib'
import { defineConfig } from 'vite'
import vue from '@vitejs/plugin-vue'

const dist = fileURLToPath(new URL('./dist', import.meta.url))
const placeholder = join(dist, '.gitkeep')
const compressible = /\.(js|css|svg|json|html)$/

// NOTE: The server sends "name.gz" to a browser that accepts gzip, so every compressible asset gets a
// compressed twin here. A file whose twin is not smaller is left alone.
function compressAssets() {
  const assets = join(dist, 'assets')
  for (const name of readdirSync(assets)) {
    const path = join(assets, name)
    if (!compressible.test(name) || statSync(path).size < 1024) continue
    const data = readFileSync(path)
    const packed = gzipSync(data, { level: 9 })
    if (packed.length < data.length) writeFileSync(path + '.gz', packed)
  }
}

export default defineConfig({
  plugins: [vue(), {
    name: 'finish-dist',
    closeBundle: () => {
      compressAssets()
      writeFileSync(placeholder, '')
    }
  }],
  build: { outDir: 'dist', emptyOutDir: true, chunkSizeWarningLimit: 2500 },
  server: { proxy: { '/api': 'http://127.0.0.1:8899' } }
})
