import react from '@vitejs/plugin-react'
import { defineConfig } from 'vitest/config'

import { API_PATH } from './src/api/api.constants.ts'

/** The gateway the dev server forwards API requests and event streams to, with the /api prefix taken off. */
const GATEWAY_URL = process.env.GATEWAY_URL ?? 'http://localhost:3000'

export default defineConfig({
  plugins: [react()],
  server: {
    port: 5173,
    proxy: {
      [API_PATH]: {
        target: GATEWAY_URL,
        changeOrigin: false,
        rewrite: (path) => path.slice(API_PATH.length) || '/'
      }
    }
  },
  test: {
    environment: 'jsdom',
    setupFiles: ['src/testing/setup.ts'],
    include: ['src/**/*.spec.{ts,tsx}'],
    restoreMocks: true,
    coverage: {
      provider: 'v8',
      include: ['src/**/*.{ts,tsx}'],
      exclude: ['src/main.tsx', 'src/api/generated/**', 'src/testing/**', 'src/**/*.spec.{ts,tsx}'],
      reporter: ['text', 'text-summary', 'lcov'],
      reportsDirectory: 'coverage',
      thresholds: {
        branches: 90,
        functions: 90,
        lines: 90,
        statements: 90
      }
    }
  }
})
