import { defineConfig, devices } from '@playwright/test'

const statusURL = process.env.AFLOW_E2E_BASE_URL ?? 'http://127.0.0.1:8080'

export default defineConfig({
  testDir: './e2e',
  timeout: 60_000,
  expect: { timeout: 10_000 },
  reporter: 'list',
  webServer: {
    command: 'npm run build:preview && npm run preview:serve',
    url: 'http://127.0.0.1:4174/preview.html',
    reuseExistingServer: !process.env.CI,
    timeout: 180_000,
  },
  projects: [
    {
      name: 'preview',
      testMatch: /preview\.spec\.ts/,
      use: { ...devices['Desktop Chrome'], baseURL: 'http://127.0.0.1:4174' },
    },
    {
      name: 'status',
      testMatch: /status\.spec\.ts/,
      use: { ...devices['Desktop Chrome'], baseURL: statusURL },
    },
    {
      name: 'identity',
      testMatch: /identity\.spec\.ts/,
      use: { ...devices['Desktop Chrome'], baseURL: statusURL },
    },
    {
      name: 'compiler',
      testMatch: /compiler\.spec\.ts/,
      use: { ...devices['Desktop Chrome'], baseURL: statusURL },
    },
    {
      name: 'engine',
      testMatch: /engine\.spec\.ts/,
      use: { ...devices['Desktop Chrome'], baseURL: statusURL },
    },
    {
      name: 'runner',
      testMatch: /runner\.spec\.ts/,
      use: { ...devices['Desktop Chrome'], baseURL: statusURL },
    },
    {
      name: 'logs',
      testMatch: /logs\.spec\.ts/,
      use: { ...devices['Desktop Chrome'], baseURL: statusURL },
    },
    {
      name: 'git',
      testMatch: /git\.spec\.ts/,
      use: { ...devices['Desktop Chrome'], baseURL: statusURL },
    },
    {
      name: 'artifacts',
      testMatch: /artifacts\.spec\.ts/,
      use: { ...devices['Desktop Chrome'], baseURL: statusURL, viewport: { width: 1440, height: 900 } },
    },
    {
      name: 'redesign',
      testMatch: /redesign\.spec\.ts/,
      use: { ...devices['Desktop Chrome'], baseURL: statusURL, viewport: { width: 1440, height: 900 } },
    },
  ],
})
