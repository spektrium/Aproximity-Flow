import { expect, test } from '@playwright/test'

test.beforeEach(async ({ page }) => {
  await page.addInitScript(() => {
    localStorage.setItem('aflow.locale', 'en')
    localStorage.setItem('aflow.theme', 'light')
    localStorage.setItem('aflow.sidebar', 'open')
  })
  await page.setViewportSize({ width: 1440, height: 900 })
})

test('lists project artifacts and keeps an empty project empty', async ({ page }) => {
  await page.goto('/login')
  await page.getByLabel('Username').fill('ada')
  await page.getByLabel('Password').fill('correct horse battery')
  await page.getByRole('button', { name: 'Sign in' }).click()
  await expect(page.getByRole('heading', { level: 1 })).toHaveText('System status', { timeout: 20_000 })
  await page.getByRole('link', { name: 'Artifacts', exact: true }).click()
  await expect(page.getByRole('heading', { level: 1 })).toHaveText('Artifacts')
  await expect(page.getByText('No artifacts')).toBeVisible()
  await page.screenshot({ path: '../artifacts/screenshots/phase-09/artifacts-light-1440.png', fullPage: false })
  await page.getByRole('button', { name: 'Dark' }).click()
  await page.screenshot({ path: '../artifacts/screenshots/phase-09/artifacts-dark-1440.png', fullPage: false })
  await page.getByRole('button', { name: 'RU', exact: true }).click()
  await expect(page.getByRole('heading', { level: 1 })).toHaveText('Артефакты')
  await expect(page.getByText('Артефактов нет')).toBeVisible()
  await page.screenshot({ path: '../artifacts/screenshots/phase-09/artifacts-dark-ru-1440.png', fullPage: false })
})
