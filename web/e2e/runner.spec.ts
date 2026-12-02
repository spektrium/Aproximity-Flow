import { expect, test } from '@playwright/test'

test.beforeEach(async ({ page }) => {
  await page.addInitScript(() => {
    localStorage.setItem('aflow.locale', 'en')
    localStorage.setItem('aflow.theme', 'light')
  })
  await page.setViewportSize({ width: 1440, height: 900 })
})

test('enroll a runner and revoke the token', async ({ page }) => {
  await page.goto('/login')
  await page.getByLabel('Username').fill('ada')
  await page.getByLabel('Password').fill('correct horse battery')
  await page.getByRole('button', { name: 'Sign in' }).click()
  await expect(page.getByRole('heading', { level: 1 })).toHaveText('System status', { timeout: 20_000 })
  await page.goto('/runners/new')
  await page.getByLabel('Name').fill('slot-e2e')
  await page.getByLabel('Tags').fill('linux')
  await page.getByRole('button', { name: 'Generate token' }).click()
  await expect(page.locator('#enrollment-token')).toBeVisible()
  await expect(page.locator('pre').first()).toContainText('aproximity-runner enroll')
  await expect(page.locator('pre').first()).toContainText('aproximity-runner run --config runner.json')
  await page.screenshot({ path: '../artifacts/screenshots/phase-05/runner-light-1440.png' })
  await page.getByRole('button', { name: 'Dark' }).click()
  await page.screenshot({ path: '../artifacts/screenshots/phase-05/runner-dark-1440.png' })
  await page.getByRole('button', { name: 'RU' }).click()
  await expect(page.getByRole('heading', { level: 1 })).toHaveText('Новый раннер')
  await page.setViewportSize({ width: 1366, height: 768 })
  await page.screenshot({ path: '../artifacts/screenshots/phase-05/runner-dark-ru-1366.png' })
  await page.getByRole('button', { name: 'Отозвать' }).click()
  await page.getByRole('button', { name: 'Отозвать' }).last().click()
  await expect(page.getByLabel('Имя')).toBeVisible()
})
