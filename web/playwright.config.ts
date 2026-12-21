import { defineConfig } from '@playwright/test'

export default defineConfig({
  testDir: './tests',
  timeout: 120_000,
  workers: 1,
  expect: { timeout: 10_000 },
  use: {
    browserName: 'chromium',
    locale: 'en-US',
    actionTimeout: 12_000,
    baseURL: process.env.PLANEE_TEST_ORIGIN || 'http://127.0.0.1:4300',
    launchOptions: { executablePath: process.env.PLANEE_TEST_CHROMIUM },
    trace: 'retain-on-failure',
  },
})
