/// <reference types="vitest/config" />
import tailwindcss from '@tailwindcss/vite'
import react from '@vitejs/plugin-react'
import { writeFileSync } from 'node:fs'
import { resolve } from 'node:path'
import { defineConfig, type Plugin } from 'vite'

// Backend address for the dev proxy (go run ./cmd/server listens here).
const backend = process.env.BACKEND_URL ?? 'http://127.0.0.1:8080'

const outDir = resolve(import.meta.dirname, '../backend/web/dist')

// emptyOutDir deletes the committed .gitkeep that lets go:embed compile
// before the first frontend build; put it back.
function keepGitkeep(): Plugin {
  return {
    name: 'keep-gitkeep',
    apply: 'build',
    closeBundle() {
      writeFileSync(resolve(outDir, '.gitkeep'), '')
    },
  }
}

// https://vite.dev/config/
export default defineConfig({
  plugins: [react(), tailwindcss(), keepGitkeep()],
  server: {
    // Same origin from the browser's view → no CORS. SSE (/api/stream) passes
    // through the proxy unbuffered.
    proxy: {
      '/api': { target: backend, changeOrigin: false },
      '/healthz': { target: backend, changeOrigin: false },
    },
  },
  build: {
    // Embedded into the Go binary via //go:embed all:dist.
    outDir,
    emptyOutDir: true,
  },
  test: {
    environment: 'node',
  },
})
