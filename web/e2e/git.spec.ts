import { expect, test } from '@playwright/test'

test.beforeEach(async ({ page }) => {
  await page.addInitScript(() => {
    localStorage.setItem('aflow.locale', 'en')
    localStorage.setItem('aflow.theme', 'light')
  })
  await page.setViewportSize({ width: 1440, height: 900 })
})

test('shows an empty git connection list', async ({ page }) => {
  await page.goto('/login')
  await page.getByLabel('Username').fill('ada')
  await page.getByLabel('Password').fill('correct horse battery')
  await page.getByRole('button', { name: 'Sign in' }).click()
  await expect(page.getByRole('heading', { level: 1 })).toHaveText('System status', { timeout: 20_000 })
  await page.goto('/admin/integrations')
  await expect(page.getByRole('heading', { level: 1 })).toHaveText('Git integrations')
  await expect(page.getByText('No Git connections in this organization.')).toBeVisible()
  await page.screenshot({ path: '../artifacts/screenshots/phase-07/git-light-1440.png' })
  await page.getByRole('button', { name: 'Dark' }).click()
  await page.screenshot({ path: '../artifacts/screenshots/phase-07/git-dark-1440.png' })
  await page.getByRole('button', { name: 'RU' }).click()
  await page.setViewportSize({ width: 1366, height: 768 })
  await expect(page.getByRole('heading', { level: 1 })).toHaveText('Git-подключения')
  await page.screenshot({ path: '../artifacts/screenshots/phase-07/git-dark-ru-1366.png' })
  await page.getByRole('link', { name: 'Добавить подключение' }).click()
  await expect(page.getByRole('heading', { level: 1 })).toHaveText('Новое Git-подключение')
  await expect(page.getByLabel('Токен')).toHaveAttribute('type', 'password')
})
