import { sveltekit } from '@sveltejs/kit/vite'
import tailwindcss from '@tailwindcss/vite'
import { defineConfig } from 'vitest/config'
import { selfHostOCR } from './ocr.config.js'

// In development, Vite serves the UI and forwards /api to the Go server (make dev).
export default defineConfig({
  plugins: [selfHostOCR(), tailwindcss(), sveltekit()],
  server: {
    proxy: {
      '/api': 'http://127.0.0.1:8080',
    },
  },
  test: {
    include: ['src/**/*.test.ts'],
  },
})
