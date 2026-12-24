import { defineConfig } from 'vite'
import solid from 'vite-plugin-solid'

// The interface is built into the Go program. During development Vite serves
// it and passes /api through to a running "gios -serve".
export default defineConfig({
  plugins: [solid()],
  server: { host: '127.0.0.1', port: 5173, strictPort: true, proxy: { '/api': 'http://127.0.0.1:4600' } },
  build: { target: 'es2023', chunkSizeWarningLimit: 1200, assetsInlineLimit: 0 },
})
