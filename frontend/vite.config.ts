/// <reference types="vitest/config" />
import { fileURLToPath } from 'node:url'
import { cloudflare } from '@cloudflare/vite-plugin'
import tailwindcss from '@tailwindcss/vite'
import react from '@vitejs/plugin-react'
import { defineConfig } from 'vite'

export default defineConfig({
  // cloudflare(): the build becomes the Workers Static Assets upload for `cf deploy` (cloudflare.config.ts).
  plugins: [react(), tailwindcss(), cloudflare()],
  resolve: {
    alias: { '@': fileURLToPath(new URL('./src', import.meta.url)) },
  },
  // /api goes to the Go backend (backend/README.md; VITE_API_MOCKS=on uses the fake API instead). changeOrigin: false keeps the Host
  // header (Vite's string shorthand rewrites it), so office.localhost:5173 reaches the staff routes.
  server: { proxy: { '/api': { target: 'http://localhost:8080', changeOrigin: false } } },
  test: {
    environment: 'jsdom',
    setupFiles: ['./src/test/setup.ts'],
  },
})
