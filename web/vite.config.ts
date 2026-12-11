import { defineConfig } from 'vitest/config'
import react from '@vitejs/plugin-react'

export default defineConfig({
  plugins: [react()],
  server: {
    port: 5173,
    host: true,
    allowedHosts: ['.opentunnel.xyz'],
    // Same-origin in dev too: no CORS needed.
    proxy: {
      '/api': 'http://localhost:8080',
      '/widget.js': 'http://localhost:8080',
    },
  },
  build: { outDir: 'dist', emptyOutDir: true },
  test: {
    environment: 'happy-dom',
  },
})
