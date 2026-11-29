import { defineConfig } from '@playwright/test'

const api = 'http://127.0.0.1:18182'
const observer = 'http://127.0.0.1:15173'

export default defineConfig({
  testDir: './e2e',
  globalSetup: './e2e/seed.ts',
  workers: 1,
  use: {
    baseURL: observer,
    locale: 'zh-CN',
    viewport: { width: 1280, height: 800 },
    launchOptions: {
      // Use the software WebGL backend in both headless CI and local runs.
      args: ['--use-gl=angle', '--use-angle=swiftshader', '--enable-unsafe-swiftshader'],
    },
    screenshot: 'only-on-failure',
    trace: 'retain-on-failure',
  },
  webServer: [
    {
      command: 'sh e2e/start-world.sh',
      url: api + '/api/world',
      timeout: 120_000,
      reuseExistingServer: false,
      gracefulShutdown: { signal: 'SIGTERM', timeout: 5000 },
    },
    {
      command: 'pnpm --dir web dev --host 127.0.0.1 --port 15173 --strictPort',
      env: { VITE_DEV_API_TARGET: api, VITE_API_BASE_URL: '' },
      url: observer,
      timeout: 60_000,
      reuseExistingServer: false,
    },
  ],
})
