import react from '@vitejs/plugin-react'
import { defineConfig } from 'vite'

// The built viewer is embedded into the Go binary (internal/webui).
// In development, `npm run dev` proxies the API to the local server.
const server = process.env.TODO_SERVER ?? 'http://127.0.0.1:47821'

export default defineConfig({
  plugins: [react()],
  build: {
    outDir: '../../internal/webui/static/app',
    emptyOutDir: true,
  },
  server: {
    port: 5173,
    proxy: {
      // changeOrigin makes the Host header match the server, so its
      // DNS-rebinding check passes.
      '/api': { target: server, changeOrigin: true },
      '/auth': { target: server, changeOrigin: true },
    },
  },
})
