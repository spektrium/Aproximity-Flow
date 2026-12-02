import { expect, test } from '@playwright/test'

const source = `version: 1
stages: [build, test]
defaults:
  image: alpine:3.22
jobs:
  build:
    stage: build
    steps: [{run: echo build}]
  test:
    stage: test
    needs: []
    steps: [{run: echo test}]
`

test.beforeEach(async ({ page }) => {
  await page.addInitScript(() => {
    localStorage.setItem('aflow.locale', 'en')
    localStorage.setItem('aflow.theme', 'light')
  })
  await page.setViewportSize({ width: 1440, height: 900 })
})

test('validate and store a pipeline snapshot', async ({ page }) => {
  await page.goto('/login')
  await page.getByLabel('Username').fill('ada')
  await page.getByLabel('Password').fill('correct horse battery')
  await page.getByRole('button', { name: 'Sign in' }).click()
  await expect(page.getByRole('heading', { level: 1 })).toHaveText('System status', { timeout: 20_000 })

  await page.goto('/configuration')
  await expect(page.getByRole('heading', { level: 1 })).toHaveText('Configuration')
  await page.locator('#pipeline-project').selectOption({ label: 'Platform / flow' })
  await page.locator('#pipeline-source').fill(source)
  await page.getByRole('button', { name: 'Validate' }).click()
  await expect(page.getByRole('article').filter({ hasText: 'build' })).toBeVisible()
  await expect(page.getByRole('article').filter({ hasText: 'test' })).toBeVisible()
  await page.screenshot({ path: '../artifacts/screenshots/phase-03/configuration-light-1440.png' })

  await page.getByRole('button', { name: 'Save' }).click()
  await page.getByRole('button', { name: 'Save' }).last().click()
  await expect(page.getByText('Snapshot stored.')).toBeVisible()

  await page.getByRole('button', { name: 'Dark' }).click()
  await expect(page.locator('html')).toHaveAttribute('data-theme', 'dark')
  await page.screenshot({ path: '../artifacts/screenshots/phase-03/configuration-dark-1440.png' })
  await page.getByRole('button', { name: 'RU' }).click()
  await expect(page.getByRole('heading', { level: 1 })).toHaveText('Конфигурация')
  await page.setViewportSize({ width: 1366, height: 768 })
  await page.screenshot({ path: '../artifacts/screenshots/phase-03/configuration-dark-ru-1366.png' })

  await page.goto('/pipelines')
  await expect(page.getByRole('heading', { level: 1 })).toHaveText('Not in this build')
})
