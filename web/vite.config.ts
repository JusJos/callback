import { defineConfig } from 'vite'
import react from '@vitejs/plugin-react'

// The build goes into the Go server, which embeds it. In development, `npm run dev` proxies the API to a server
// started with CALLBACK_ORIGIN=http://localhost:5173.
const server = 'http://127.0.0.1:8080'

export default defineConfig({
  plugins: [react()],
  server: { proxy: { '/api': server, '/logos': server, '/health': server } },
  build: { outDir: '../server/internal/web/dist', emptyOutDir: true, target: 'es2022', assetsInlineLimit: 0 },
})
