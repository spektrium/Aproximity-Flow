import { expect, test } from '@playwright/test'
import { preference, screenshot, signIn } from './support'

test.beforeEach(async ({ page }) => {
  await page.addInitScript(() => {
    localStorage.setItem('aflow.locale', 'en')
    localStorage.setItem('aflow.theme', 'light')
    localStorage.setItem('aflow.sidebar', 'open')
  })
  await page.setViewportSize({ width: 1440, height: 900 })
})

test('lists project artifacts and keeps an empty project empty', async ({ page }) => {
  await signIn(page)
  await page.getByRole('link', { name: 'Artifacts', exact: true }).click()
  await expect(page.getByRole('heading', { level: 1 })).toHaveText('Artifacts')
  const project = page.getByRole('combobox', { name: 'Project', exact: true })
  await expect(project).toHaveValue('')
  await expect(page.getByText('No artifacts')).toHaveCount(0)
  await project.selectOption({ label: 'Platform / flow' })
  await expect(page.getByText('No artifacts')).toBeVisible()
  await screenshot(page, 'artifacts-light-1440.png')
  await preference(page, 'Dark')
  await screenshot(page, 'artifacts-dark-1440.png')
  await preference(page, 'RU')
  await expect(page.getByRole('heading', { level: 1 })).toHaveText('Артефакты')
  await expect(page.getByText('Артефактов нет')).toBeVisible()
  await screenshot(page, 'artifacts-dark-ru-1440.png')
})
