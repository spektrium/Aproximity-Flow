import { expect, test } from '@playwright/test'

test.beforeEach(async ({ page }) => {
  await page.addInitScript(() => {
    localStorage.setItem('aflow.locale', 'en')
    localStorage.setItem('aflow.theme', 'light')
  })
})

test('system status light and dark', async ({ page }) => {
  await page.setViewportSize({ width: 1440, height: 900 })
  await page.goto('/')
  await expect(page.getByRole('heading', { level: 1 })).toHaveText('System status')
  await expect(page.getByTestId('check-database')).toContainText('Up')
  await expect(page.getByTestId('check-schema')).toContainText('00')
  await page.screenshot({
    path: '../artifacts/screenshots/phase-00/status-light-1440.png',
    fullPage: true,
  })

  await page.getByRole('button', { name: 'Dark' }).click()
  await expect(page.locator('html')).toHaveAttribute('data-theme', 'dark')
  await page.screenshot({
    path: '../artifacts/screenshots/phase-00/status-dark-1440.png',
    fullPage: true,
  })

  await page.setViewportSize({ width: 1366, height: 768 })
  await page.screenshot({
    path: '../artifacts/screenshots/phase-00/status-dark-1366.png',
    fullPage: true,
  })

  await page.getByRole('button', { name: 'RU' }).click()
  await expect(page.locator('html')).toHaveAttribute('lang', 'ru')
  await expect(page.getByRole('heading', { level: 1 })).toHaveText('Состояние системы')
  await page.screenshot({
    path: '../artifacts/screenshots/phase-00/status-dark-ru-1366.png',
    fullPage: true,
  })

  await page.addInitScript(() => {
    localStorage.setItem('aflow.locale', 'ru')
    localStorage.setItem('aflow.theme', 'dark')
  })
  await page.reload()
  await expect(page.getByRole('heading', { level: 1 })).toHaveText('Состояние системы')
  await page.keyboard.press('Tab')
  await expect(page.getByRole('link', { name: 'Перейти к содержимому' })).toBeFocused()
  await page.keyboard.press('Enter')
  await expect(page.locator('#content')).toBeFocused()
})
