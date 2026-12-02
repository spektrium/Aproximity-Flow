import { expect, test, type Page } from '@playwright/test'

const sizes = [
  { width: 1440, height: 900, name: '1440' },
  { width: 1920, height: 1080, name: '1920' },
  { width: 1366, height: 768, name: '1366' },
]

async function expectNoOverflow(page: Page) {
  const overflow = await page.evaluate(() => document.documentElement.scrollWidth - document.documentElement.clientWidth)
  expect(overflow).toBeLessThanOrEqual(1)
}

test.beforeEach(async ({ page }) => {
  await page.addInitScript(() => {
    localStorage.setItem('aflow.locale', 'en')
    localStorage.setItem('aflow.theme', 'light')
    localStorage.setItem('aflow.sidebar', 'open')
  })
})

test('pipeline detail at three resolutions and both themes', async ({ page }) => {
  await page.goto('/preview.html#/pipelines/1487')
  await expect(page.getByRole('heading', { level: 1 })).toHaveText('Fix readiness probe timeout')
  await expect(page.locator('[data-build="aflow-preview-fixture"]')).toBeVisible()

  for (const size of sizes) {
    await page.setViewportSize({ width: size.width, height: size.height })
    await page.getByRole('button', { name: 'Light' }).click()
    await expect(page.locator('html')).toHaveAttribute('data-theme', 'light')
    await expectNoOverflow(page)
    await page.screenshot({ path: `../artifacts/screenshots/phase-01/pipeline-light-${size.name}.png` })
    await page.getByRole('button', { name: 'Dark' }).click()
    await expect(page.locator('html')).toHaveAttribute('data-theme', 'dark')
    await expectNoOverflow(page)
    await page.screenshot({ path: `../artifacts/screenshots/phase-01/pipeline-dark-${size.name}.png` })
  }
})

test('catalog screens, empty state, and a validated form', async ({ page }) => {
  await page.setViewportSize({ width: 1440, height: 900 })
  for (const path of ['/', '/projects', '/login', '/runners/new', '/admin/features', '/pipelines/templates', '/jobs/test', '/runners/local-1']) {
    await page.goto(`/preview.html#${path}`)
    await expect(page.getByRole('heading', { level: 1 })).toBeVisible()
  }

  await page.goto('/preview.html#/projects?view=empty')
  await expect(page.getByRole('heading', { name: 'Nothing to show yet' })).toBeVisible()
  await page.goto('/preview.html#/projects?view=error')
  await expect(page.getByRole('alert')).toBeVisible()

  await page.goto('/preview.html#/login')
  await page.getByRole('button', { name: 'Sign in' }).click()
  await expect(page.getByText('Required.').first()).toBeVisible()
  await page.getByLabel('Email').fill('ada@example.com')
  await page.getByLabel('Password').fill('wrong')
  await page.getByRole('button', { name: 'Sign in' }).click()
  await expect(page.getByText('The example password was not accepted.')).toBeVisible()
})

test('keyboard, permissions, and confirmation', async ({ page }) => {
  await page.setViewportSize({ width: 1440, height: 900 })
  await page.goto('/preview.html#/pipelines/1487')
  await page.keyboard.press('Tab')
  await expect(page.getByRole('link', { name: 'Skip to content' })).toBeFocused()
  await page.keyboard.press('Enter')
  await expect(page.locator('#content')).toBeFocused()

  await page.getByRole('tab', { name: 'Overview' }).focus()
  await page.keyboard.press('ArrowRight')
  await expect(page.getByRole('tab', { name: 'Jobs' })).toHaveAttribute('data-state', 'active')

  await page.getByRole('button', { name: 'Activity' }).click()
  await expect(page.getByRole('dialog')).toBeVisible()
  await page.keyboard.press('Escape')
  await expect(page.getByRole('dialog')).toHaveCount(0)

  await page.getByLabel('Role').selectOption('reader')
  await expect(page.getByRole('button', { name: 'Retry', exact: true })).toHaveCount(0)
  await page.getByLabel('Role').selectOption('operator')
  await expect(page.getByRole('button', { name: 'Retry', exact: true })).toBeVisible()

  await page.getByRole('button', { name: 'Cancel', exact: true }).click()
  await expect(page.getByRole('dialog')).toBeVisible()
  await page.keyboard.press('Escape')
  await expect(page.getByRole('dialog')).toHaveCount(0)
  await page.getByRole('button', { name: 'Cancel', exact: true }).click()
  await page.getByRole('button', { name: 'Cancel pipeline' }).click()
  await expect(page.getByText('Canceled').first()).toBeVisible()

  await page.getByRole('button', { name: 'RU', exact: true }).click()
  await expect(page.getByRole('button', { name: 'Активность' })).toBeVisible()
})
