import { defineConfig } from 'vitest/config'
import type { Plugin } from 'vite'
import solid from 'vite-plugin-solid'

// satellite.js also ships a multi-threaded WebAssembly build. GIOS needs only
// its plain functions, so the rest stays out of the program.
const slim: Plugin = {
  name: 'satellite-without-wasm',
  enforce: 'pre',
  resolveId: (id, from) => (id === './wasm/index.js' && from?.includes('satellite.js') ? '\0none' : null),
  load: (id) => (id === '\0none' ? 'export {}' : null),
}

// The interface is built into the Go program. During development Vite serves
// it and passes /api through to a running "gios -serve".
export default defineConfig({
  plugins: [slim, solid()],
  server: { host: '127.0.0.1', port: 5173, strictPort: true, proxy: { '/api': 'http://127.0.0.1:4600' } },
  build: { target: 'es2023', chunkSizeWarningLimit: 1200, assetsInlineLimit: 0 },
  // The tests cover rules and arithmetic, so they need no imitation browser.
  test: { environment: 'node', include: ['test/**/*.test.ts'] },
  resolve: { conditions: process.env.VITEST ? ['browser', 'development'] : undefined },
})
