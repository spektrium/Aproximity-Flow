import { expect, test } from '@playwright/test'
import { chooseAppOption, preference, screenshot, signIn } from './support'

test.beforeEach(async ({ page }) => {
  await page.addInitScript(() => {
    localStorage.setItem('aflow.locale', 'en')
    localStorage.setItem('aflow.theme', 'light')
  })
  await page.setViewportSize({ width: 1440, height: 900 })
})

test('shows an empty git connection list', async ({ page }) => {
  await signIn(page)
  await page.goto('/admin/integrations')
  await expect(page.getByRole('heading', { level: 1 })).toHaveText('Git integrations')
  const empty = page.getByText('No Git connections in this organization.')
  const picker = page.locator('#git-org')
  await expect(page.locator('.admin-page')).toHaveAttribute('aria-busy', 'false')
  await expect(picker.or(empty)).toBeVisible()
  if (await picker.isVisible()) await chooseAppOption(page, picker, 'label:Platform')
  await expect(empty).toBeVisible()
  await screenshot(page, 'git-light-1440.png')
  await preference(page, 'Dark')
  await screenshot(page, 'git-dark-1440.png')
  await preference(page, 'RU')
  await page.setViewportSize({ width: 1366, height: 768 })
  await expect(page.getByRole('heading', { level: 1 })).toHaveText('Git-подключения')
  await screenshot(page, 'git-dark-ru-1366.png')
  await page.getByRole('main').getByRole('link', { name: 'Добавить подключение' }).click()
  await expect(page.getByRole('heading', { level: 1 })).toHaveText('Новое Git-подключение')
  await expect(page.getByRole('textbox', { name: 'Токен', exact: true })).toHaveAttribute('type', 'password')
})
