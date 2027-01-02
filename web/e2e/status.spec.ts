import { preference } from './support'
import { expect, test } from '@playwright/test'

test.beforeAll(async ({ request }) => {
  try {
    const response = await request.get('/healthz', { timeout: 2000 })
    if (!response.ok()) test.skip()
  } catch {
    test.skip()
  }
})

test.beforeEach(async ({ page }) => {
  await page.addInitScript(() => {
    localStorage.setItem('aflow.locale', 'en')
    localStorage.setItem('aflow.theme', 'light')
  })
})

test('system status light and dark', async ({ page }) => {
  await page.setViewportSize({ width: 1440, height: 900 })
  await page.goto('/system')
  await expect(page.getByRole('heading', { level: 1 })).toHaveText('System status')
  await expect(page.getByTestId('check-database')).toContainText('Up')
  const schema = page.getByTestId('check-schema')
  for (const label of ['Schema version', 'Required schema']) {
    const metric = schema.locator('.metric').filter({ has: page.getByText(label, { exact: true }) })
    await expect(metric.locator('dd')).toHaveText('38')
  }

  await preference(page, 'Dark')
  await expect(page.locator('html')).toHaveAttribute('data-theme', 'dark')
  await page.setViewportSize({ width: 1366, height: 768 })

  await preference(page, 'RU')
  await expect(page.locator('html')).toHaveAttribute('lang', 'ru')
  await expect(page.getByRole('heading', { level: 1 })).toHaveText('Состояние системы')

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
