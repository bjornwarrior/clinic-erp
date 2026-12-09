import { defineConfig, devices } from '@playwright/test'

/**
 * Playwright configuration for HR end-to-end checks.
 *
 * The Go API and the Vite dev server are expected to be running already
 * (docker compose: erp_backend on :8080 and erp_frontend on :5173).
 * `reuseExistingServer` keeps the config usable both in CI and on a dev box.
 */
export default defineConfig({
  testDir: './e2e',
  timeout: 90_000,
  expect: { timeout: 15_000 },
  fullyParallel: false,
  workers: 1,
  retries: 0,
  reporter: [['list']],
  use: {
    baseURL: process.env.E2E_BASE_URL || 'http://localhost:5173',
    trace: 'retain-on-failure',
    screenshot: 'only-on-failure',
    ...devices['Desktop Chrome'],
  },
  webServer: {
    command: 'npm run dev -- --host 127.0.0.1 --port 5173',
    url: 'http://localhost:5173',
    reuseExistingServer: true,
    timeout: 120_000,
  },
})
