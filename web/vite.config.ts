import { readFileSync } from 'node:fs'
import { defineConfig } from 'vitest/config'
import type { Plugin } from 'vite'
import solid from 'vite-plugin-solid'
import { remote, repository } from './repository.ts'

// satellite.js also ships a multi-threaded WebAssembly build. GIOS needs only
// its plain functions, so the rest stays out of the program.
const slim: Plugin = {
  name: 'satellite-without-wasm',
  enforce: 'pre',
  resolveId: (id, from) => (id === './wasm/index.js' && from?.includes('satellite.js') ? '\0none' : null),
  load: (id) => (id === '\0none' ? 'export {}' : null),
}

// The licences of everything inside travel with the program, and the About page links to them.
const licences: Plugin = {
  name: 'licences',
  generateBundle() {
    const read = (f: string) => readFileSync(new URL(`../${f}`, import.meta.url), 'utf8')
    this.emitFile({ type: 'asset', fileName: 'licences.txt', source: `${read('LICENSE')}\n\n${read('THIRD-PARTY-NOTICES.txt')}` })
  },
}

// The interface is built into the Go program. During development Vite serves
// it and passes /api through to a running "gios -serve".
export default defineConfig({
  plugins: [slim, solid(), licences],
  define: { __REPO__: JSON.stringify(repository(process.env, remote)) },
  server: { host: '127.0.0.1', port: 5173, strictPort: true, proxy: { '/api': 'http://127.0.0.1:4600' } },
  build: { target: 'es2023', chunkSizeWarningLimit: 1200, assetsInlineLimit: 0 },
  // The tests cover rules and arithmetic, so they need no imitation browser.
  test: { environment: 'node', include: ['test/**/*.test.{ts,mjs}'], setupFiles: ['test/setup.ts'] },
  resolve: { conditions: process.env.VITEST ? ['browser', 'development'] : undefined },
})
