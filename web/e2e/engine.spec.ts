import { expect, test } from '@playwright/test'

test.beforeEach(async ({ page }) => {
  await page.addInitScript(() => {
    localStorage.setItem('aflow.locale', 'en')
    localStorage.setItem('aflow.theme', 'light')
  })
  await page.setViewportSize({ width: 1440, height: 900 })
})

test('run a saved snapshot and cancel it', async ({ page }) => {
  await page.goto('/login')
  await page.getByLabel('Username').fill('ada')
  await page.getByLabel('Password').fill('correct horse battery')
  await page.getByRole('button', { name: 'Sign in' }).click()
  await expect(page.getByRole('heading', { level: 1 })).toHaveText('System status', { timeout: 20_000 })
  await page.goto('/pipelines')
  await page.locator('#run-project').selectOption({ label: 'Platform / flow' })
  await page.getByRole('button', { name: 'Run' }).click()
  await expect(page.getByRole('link', { name: '1' }).or(page.getByRole('link', { name: '2' })).or(page.getByRole('link', { name: '3' }))).toBeVisible()
  await page.getByRole('link').filter({ hasText: /^[0-9]+$/ }).first().click()
  await expect(page.getByRole('heading', { level: 1 })).toContainText('Run')
  await expect(page.getByText('Queued').first()).toBeVisible()
  await page.screenshot({ path: '../artifacts/screenshots/phase-04/pipeline-light-1440.png' })
  await page.getByRole('button', { name: 'Dark' }).click()
  await page.screenshot({ path: '../artifacts/screenshots/phase-04/pipeline-dark-1440.png' })
  await page.getByRole('button', { name: 'RU' }).click()
  await expect(page.getByRole('heading', { level: 1 })).toContainText('Запуск')
  await page.setViewportSize({ width: 1366, height: 768 })
  await page.screenshot({ path: '../artifacts/screenshots/phase-04/pipeline-dark-ru-1366.png' })
  await page.getByRole('button', { name: 'Отменить' }).click()
  await page.getByRole('button', { name: 'Отменить' }).last().click()
  await expect(page.getByText('Отменён').first()).toBeVisible()
})
