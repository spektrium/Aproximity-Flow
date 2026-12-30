import { defineConfig, devices } from '@playwright/test'
import { authState } from './e2e/auth-state'

const browserPath = process.env.AFLOW_E2E_CHROMIUM_PATH
const chromium = { ...devices['Desktop Chrome'], launchOptions: { executablePath: browserPath } }
const statusURL = process.env.AFLOW_E2E_BASE_URL ?? 'http://127.0.0.1:8080'

export default defineConfig({
  testDir: './e2e',
  timeout: 60_000,
  expect: { timeout: 10_000 },
  reporter: 'list',
  globalTeardown: process.env.AFLOW_UI_PROJECT ? undefined : './e2e/auth-state.ts',
  outputDir: process.env.AFLOW_UI_WORK ? process.env.AFLOW_UI_WORK + '/results' : 'test-results',
  webServer: process.env.AFLOW_UI_PROJECT ? undefined : {
    command: 'npm run build:preview && npm run preview:serve',
    url: 'http://127.0.0.1:4174/preview.html',
    reuseExistingServer: !process.env.CI,
    timeout: 180_000,
  },
  projects: process.env.AFLOW_UI_PROJECT ? [{
    name: 'dashboard-oci',
    testMatch: /dashboard-regression\.spec\.ts/,
    use: { ...chromium, baseURL: statusURL, ignoreHTTPSErrors: true },
  }] : [
    {
      name: 'preview',
      testMatch: /preview\.spec\.ts/,
      use: { ...chromium, baseURL: 'http://127.0.0.1:4174' },
    },
    {
      name: 'status',
      dependencies: ['identity'],
      testMatch: /status\.spec\.ts/,
      use: { ...chromium, baseURL: statusURL, storageState: authState },
    },
    {
      name: 'identity',
      testMatch: /identity\.spec\.ts/,
      use: { ...chromium, baseURL: statusURL },
    },
    {
      name: 'compiler',
      dependencies: ['identity'],
      testMatch: /compiler\.spec\.ts/,
      use: { ...chromium, baseURL: statusURL, storageState: authState },
    },
    {
      name: 'engine',
      dependencies: ['identity'],
      testMatch: /engine\.spec\.ts/,
      use: { ...chromium, baseURL: statusURL, storageState: authState },
    },
    {
      name: 'runner',
      dependencies: ['identity'],
      testMatch: /runner\.spec\.ts/,
      use: { ...chromium, baseURL: statusURL, storageState: authState },
    },
    {
      name: 'logs',
      dependencies: ['identity'],
      testMatch: /(?:logs|live-execution|approval)\.spec\.ts/,
      use: { ...chromium, baseURL: statusURL, storageState: authState },
    },
    {
      name: 'git',
      dependencies: ['identity'],
      testMatch: /git\.spec\.ts/,
      use: { ...chromium, baseURL: statusURL, storageState: authState },
    },
    {
      name: 'artifacts',
      dependencies: ['identity'],
      testMatch: /artifacts\.spec\.ts/,
      use: { ...chromium, baseURL: statusURL, storageState: authState, viewport: { width: 1440, height: 900 } },
    },
    {
      name: 'states',
      dependencies: ['identity'],
      testMatch: /(?:states|project-storage)\.spec\.ts/,
      use: { ...chromium, baseURL: statusURL, storageState: authState, viewport: { width: 1440, height: 900 } },
    },
    {
      name: 'redesign',
      dependencies: ['identity'],
      testMatch: /(?:redesign|ux|dashboard-regression)\.spec\.ts/,
      use: { ...chromium, baseURL: statusURL, storageState: authState, viewport: { width: 1440, height: 900 } },
    },
    {
      name: 'polish',
      testMatch: /workspace-polish\.spec\.ts/,
      use: { ...chromium, baseURL: statusURL, viewport: { width: 1440, height: 900 } },
    },
  ],
})
