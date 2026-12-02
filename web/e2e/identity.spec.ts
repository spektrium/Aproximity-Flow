import { expect, test } from '@playwright/test'

const password = 'correct horse battery'

test.beforeEach(async ({ page }) => {
  await page.addInitScript(() => {
    localStorage.setItem('aflow.locale', 'en')
    localStorage.setItem('aflow.theme', 'light')
  })
  await page.setViewportSize({ width: 1440, height: 900 })
})

test('first run, access screens, and both themes', async ({ page }) => {
  await page.goto('/setup')
  await expect(page.getByRole('heading', { name: 'First run' })).toBeVisible()
  const createAdmin = page.getByRole('button', { name: 'Create administrator' })
  const finished = page.getByText('Setup is already complete')
  await expect(createAdmin.or(finished)).toBeVisible()
  if (await createAdmin.isVisible()) {
    await expect(page.getByText('Git is not part of setup')).toBeVisible()
    await page.screenshot({ path: '../artifacts/screenshots/phase-02/setup-light-1440.png' })
    await page.getByLabel('Bootstrap token').fill('local-bootstrap-token')
    await page.getByLabel('Username').fill('ada')
    await page.getByLabel('Email').fill('ada@example.com')
    await page.getByLabel('Display name').fill('Ada Lovelace')
    await page.getByLabel('Password').fill(password)
    await createAdmin.click()
  } else {
    await page.screenshot({ path: '../artifacts/screenshots/phase-02/setup-light-1440.png' })
    await page.goto('/login')
    await page.getByLabel('Username').fill('ada')
    await page.getByLabel('Password').fill(password)
    await page.getByRole('button', { name: 'Sign in' }).click()
  }
  await expect(page.getByRole('heading', { level: 1 })).toHaveText('System status', { timeout: 20_000 })
  await expect(page.getByText('Ada Lovelace')).toBeVisible()

  await page.getByRole('link', { name: 'Organizations' }).click()
  const platform = page.getByRole('link', { name: 'Platform', exact: true })
  if (!(await platform.isVisible())) {
    await page.getByLabel('Name').fill('Platform')
    await page.getByRole('button', { name: 'Create organization' }).click()
  }
  await platform.click()
  const flow = page.getByRole('link', { name: 'flow', exact: true })
  if (!(await flow.isVisible())) {
    await page.locator('#project-name').fill('flow')
    await page.getByRole('button', { name: 'Create project' }).click()
  }
  await expect(flow).toBeVisible()
  await page.screenshot({ path: '../artifacts/screenshots/phase-02/organization-light-1440.png' })

  await page.getByRole('link', { name: 'Users' }).click()
  await expect(page.getByRole('cell', { name: 'ada', exact: true })).toBeVisible()
  const hopper = page.getByRole('cell', { name: 'hopper', exact: true })
  if (!(await hopper.isVisible())) {
    await page.getByRole('button', { name: 'Create user' }).click()
    await page.locator('#new-username').fill('hopper')
    await page.locator('#new-email').fill('hopper@example.com')
    await page.locator('#new-display').fill('Grace Hopper')
    await page.locator('#new-display').press('Enter')
    await expect(page.getByRole('heading', { name: 'Temporary password' })).toBeVisible()
    await page.getByRole('button', { name: 'Close' }).click()
  }
  await expect(hopper).toBeVisible()
  await page.screenshot({ path: '../artifacts/screenshots/phase-02/users-light-1440.png' })

  await page.getByRole('button', { name: 'Dark' }).click()
  await expect(page.locator('html')).toHaveAttribute('data-theme', 'dark')
  await page.screenshot({ path: '../artifacts/screenshots/phase-02/users-dark-1440.png' })
  await page.getByRole('button', { name: 'RU' }).click()
  await expect(page.getByRole('heading', { level: 1 })).toHaveText('Пользователи')
  await page.setViewportSize({ width: 1366, height: 768 })
  await page.screenshot({ path: '../artifacts/screenshots/phase-02/users-dark-ru-1366.png' })

  await page.getByRole('button', { name: 'Выход' }).click()
  await expect(page.getByRole('heading', { level: 1 })).toHaveText('Вход')
  await page.setViewportSize({ width: 1440, height: 900 })
  await page.getByRole('button', { name: 'EN' }).click()
  await page.getByRole('button', { name: 'Light' }).click()
  await expect(page.locator('html')).toHaveAttribute('data-theme', 'light')
  await page.getByLabel('Username').fill('ada')
  await page.getByLabel('Password').fill('wrong-password-1')
  await page.getByRole('button', { name: 'Sign in' }).click()
  await expect(page.getByRole('alert')).toContainText('username or password')
  await page.screenshot({ path: '../artifacts/screenshots/phase-02/login-light-1440.png' })

  await page.getByLabel('Password').fill(password)
  await page.getByRole('button', { name: 'Sign in' }).click()
  await expect(page.getByRole('heading', { level: 1 })).toHaveText('System status', { timeout: 20_000 })
  await page.goto('/pipelines')
  await expect(page.getByRole('heading', { level: 1 })).toHaveText('Not in this build')
  await page.keyboard.press('Tab')
  await expect(page.getByRole('link', { name: 'Skip to content' })).toBeFocused()
})
